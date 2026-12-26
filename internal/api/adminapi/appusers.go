package adminapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/account"
	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/character"
	"github.com/hongheshan-svg/aiiot/internal/chat"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/devicecontrol"
	"github.com/hongheshan-svg/aiiot/internal/family"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/imagestore"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/voicelib"
)

const (
	appUserNotFound = "app_user.not_found"
	maxContact      = 254
)

type appUserBody struct {
	ID       uuid.UUID `json:"id"`
	Nickname string    `json:"nickname"`
	// Phone and Email are masked: the console never gets a whole contact.
	Phone       *string `json:"phone"`
	Email       *string `json:"email"`
	Status      string  `json:"status"`
	Locale      string  `json:"locale"`
	Country     string  `json:"country"`
	DeviceCount int     `json:"device_count"`
	// DisabledAt is since when the account is disabled.
	DisabledAt  *time.Time `json:"disabled_at"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// maskPhone shows the last four characters of a number, the last two of one
// shorter than eight, and nothing of one that would be shown whole.
func maskPhone(s string) string {
	r := []rune(s)
	shown := 4
	switch {
	case len(r) <= 2:
		shown = 0
	case len(r) < 8:
		shown = 2
	}
	return strings.Repeat("*", len(r)-shown) + string(r[len(r)-shown:])
}

// maskEmail keeps the domain and, of a local part longer than two characters,
// the first.
func maskEmail(s string) string {
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" {
		return "***"
	}
	first := ""
	if utf8.RuneCountInString(local) > 2 {
		_, n := utf8.DecodeRuneInString(local)
		first = local[:n]
	}
	return first + "***@" + domain
}

func masked(s *string, mask func(string) string) *string {
	if s == nil {
		return nil
	}
	m := mask(*s)
	return &m
}

// appUserViews renders users, counting their devices in one go.
func appUserViews(ctx context.Context, d *Deps, rows []*ent.EndUser) ([]appUserBody, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, u := range rows {
		ids[i] = u.ID
	}
	var counts []struct {
		UserID uuid.UUID `json:"user_id"`
		Count  int       `json:"count"`
	}
	err := d.Infra.Store.Client(ctx).DeviceBinding.Query().Where(devicebinding.UserIDIn(ids...)).
		GroupBy(devicebinding.FieldUserID).Aggregate(ent.Count()).Scan(ctx, &counts)
	if err != nil {
		return nil, err
	}
	devices := map[uuid.UUID]int{}
	for _, r := range counts {
		devices[r.UserID] = r.Count
	}
	out := make([]appUserBody, len(rows))
	for i, u := range rows {
		out[i] = appUserBody{ID: u.ID, Nickname: u.Nickname, Phone: masked(u.Phone, maskPhone),
			Email: masked(u.Email, maskEmail), Status: string(u.Status), Locale: u.Locale, Country: u.Country,
			DeviceCount: devices[u.ID], LastLoginAt: utc(u.LastLoginAt), DisabledAt: utc(u.DisabledAt), CreatedAt: u.CreatedAt.UTC()}
	}
	return out, nil
}

func oneAppUser(c *Call, d *Deps, u *ent.EndUser) (rest.Response, error) {
	views, err := appUserViews(c.Context(), d, []*ent.EndUser{u})
	if err != nil {
		return rest.Response{}, err
	}
	return rest.OK(views[0])
}

// appUser reads the user in the path.
func appUser(c *Call, d *Deps) (*ent.EndUser, error) {
	id, err := c.PathID("user_id", appUserNotFound)
	if err != nil {
		return nil, err
	}
	u, err := d.IAM.AppUser(c.Context(), id)
	if errors.Is(err, iam.ErrUserNotFound) {
		err = rest.E(http.StatusNotFound, appUserNotFound)
	}
	return u, err
}

type userStatus struct {
	Status *string `json:"status"`
}

func (b *userStatus) Validate(f *rest.Fields) {
	if f.Required("status", b.Status) && *b.Status != string(enduser.StatusActive) && *b.Status != string(enduser.StatusDisabled) {
		f.Add("status", iam.NotAllowed)
	}
}

type userLookup struct {
	Phone *string `json:"phone"`
	Email *string `json:"email"`
}

// Validate takes exactly one of the two. No refusal quotes a value.
func (b *userLookup) Validate(f *rest.Fields) {
	switch {
	case b.Phone == nil && b.Email == nil:
		f.Add("phone", iam.Required)
		f.Add("email", iam.Required)
	case b.Phone != nil && b.Email != nil:
		f.Add("phone", iam.NotAllowed)
		f.Add("email", iam.NotAllowed)
	case b.Phone != nil:
		f.Length("phone", *b.Phone, 1, maxContact)
	default:
		f.Length("email", *b.Email, 1, maxContact)
	}
}

type erasure struct {
	ConfirmUserID *string `json:"confirm_user_id"`
}

func (b *erasure) Validate(f *rest.Fields) { f.Required("confirm_user_id", b.ConfirmUserID) }

// accountDeletion is the deletion of the app's "delete my account", and what
// ends the connections of the devices it resets.
func accountDeletion(d *Deps) (*account.Deleter, *devicecontrol.Control) {
	inf := d.Infra
	log := inf.Log.With("component", "api")
	trash := blobtrash.Bin{Store: inf.Store, Blob: inf.Blob, Log: log}
	devices := device.New(inf.Store, inf.KV, device.Options{Now: d.Now})
	voices := voicelib.Library{Store: inf.Store, Trash: trash}
	deleter := &account.Deleter{Store: inf.Store, IAM: d.IAM, Devices: devices,
		Characters: &character.Service{Store: inf.Store, Voices: voices, Moderate: d.Moderator},
		Voices:     voices, Family: &family.Service{Store: inf.Store, Moderate: d.Moderator},
		Chats: &chat.Service{Store: inf.Store, Trash: trash}, Images: imagestore.New(inf.Store, inf.Blob, log, d.Now),
		Trash: trash}
	return deleter, devicecontrol.New(inf.Store, devices, inf.Bus, log, 0)
}

type userDevice struct {
	Role   string     `json:"role"`
	Device deviceBody `json:"device"`
}

func init() {
	register(func(rt *Routes, d *Deps) {
		deleter, control := accountDeletion(d)
		devices := device.New(d.Infra.Store, d.Infra.KV, device.Options{Now: d.Now})
		trash := blobtrash.Bin{Store: d.Infra.Store, Blob: d.Infra.Blob, Log: d.Infra.Log}

		rt.Tenant(http.MethodGet, "/app-users", iam.AppUserRead, func(c *Call) (rest.Response, error) {
			var filter iam.AppUserFilter
			err := parameters(func(f *rest.Fields) {
				filter.Status = queryOne(c, f, "status", string(enduser.StatusActive), string(enduser.StatusDisabled))
			})
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("app-users", filter.Status)
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.IAM.AppUsers(c.Context(), filter, page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			views, err := appUserViews(c.Context(), d, rows)
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, views, func(b appUserBody) uuid.UUID { return b.ID },
				func(b appUserBody) appUserBody { return b })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		// A POST, so that a contact is not part of an address, which proxies
		// and access logs keep. It changes nothing.
		rt.Tenant(http.MethodPost, "/app-users/lookup", iam.AppUserRead, func(c *Call) (rest.Response, error) {
			var in userLookup
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			filter := iam.AppUserFilter{Phone: value(in.Phone), Email: strings.ToLower(strings.TrimSpace(value(in.Email)))}
			// A blank value must not be taken for no filter.
			if filter.Phone == "" && filter.Email == "" {
				return rest.OK(rest.List[appUserBody]{Items: []appUserBody{}})
			}
			// A contact belongs to one account of a tenant at most.
			rows, err := d.IAM.AppUsers(c.Context(), filter, uuid.Nil, 1)
			if err != nil {
				return rest.Response{}, err
			}
			views, err := appUserViews(c.Context(), d, rows)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(rest.List[appUserBody]{Items: views})
		})

		rt.Tenant(http.MethodGet, "/app-users/{user_id}", iam.AppUserRead, func(c *Call) (rest.Response, error) {
			u, err := appUser(c, d)
			if err != nil {
				return rest.Response{}, err
			}
			return oneAppUser(c, d, u)
		})

		rt.Tenant(http.MethodPatch, "/app-users/{user_id}", iam.AppUserManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("user_id", appUserNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in userStatus
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			// Disabling deletes the wake word recordings of the account and ends its
			// consents, in the same transaction.
			var recordings []string
			u, err := d.IAM.SetAppUserStatus(c.Context(), c.Actor(), id, *in.Status == string(enduser.StatusActive),
				func(ctx context.Context) (err error) {
					recordings, err = devices.EndWakeConsentsOf(ctx, id)
					return err
				})
			if errors.Is(err, iam.ErrUserNotFound) {
				err = rest.E(http.StatusNotFound, appUserNotFound)
			}
			if err != nil {
				return rest.Response{}, err
			}
			trash.Empty(c.Context(), recordings...)
			return oneAppUser(c, d, u)
		})

		rt.Tenant(http.MethodPost, "/app-users/{user_id}/erase", iam.AppUserErase, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("user_id", appUserNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in erasure
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.Header("Idempotency-Key") == "" {
				return rest.Response{}, rest.Field("Idempotency-Key", iam.Required)
			}
			if *in.ConfirmUserID != id.String() {
				return rest.Response{}, rest.Field("confirm_user_id", iam.NotAllowed)
			}
			// The user is looked for inside, so that a repeated request gets the
			// first answer and not "not found".
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				e := iam.Event{ActorType: iam.ActorAdmin, ActorID: c.Account.ID, Action: "app_user.erase",
					TargetType: "end_user", TargetID: id, IP: c.Client().IP(),
					Detail: map[string]any{"reason": "user_request"}}
				reset, err := deleter.Erase(c.Context(), id, e)
				if errors.Is(err, iam.ErrUserNotFound) {
					err = rest.E(http.StatusNotFound, appUserNotFound)
				}
				if err != nil {
					return rest.Response{}, err
				}
				for _, device := range reset {
					control.Disconnect(c.Context(), device)
				}
				return rest.NoContent()
			})
		})

		rt.Tenant(http.MethodGet, "/app-users/{user_id}/devices", iam.AppUserRead, func(c *Call) (rest.Response, error) {
			u, err := appUser(c, d)
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("app-user-devices", u.ID.String())
			if err != nil {
				return rest.Response{}, err
			}
			q := d.Infra.Store.Client(c.Context()).DeviceBinding.Query().Where(devicebinding.UserID(u.ID)).
				Order(devicebinding.ByDeviceID()).Limit(page.Fetch()).
				WithDevice(func(q *ent.DeviceQuery) { q.WithProduct() })
			if page.After != uuid.Nil {
				q.Where(sql.FieldGT(devicebinding.FieldDeviceID, page.After))
			}
			bindings, err := q.All(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			devices := make([]*ent.Device, len(bindings))
			for i, b := range bindings {
				devices[i] = b.Edges.Device
			}
			views, err := deviceViews(c.Context(), d, devices)
			if err != nil {
				return rest.Response{}, err
			}
			rows := make([]userDevice, len(bindings))
			for i, b := range bindings {
				rows[i] = userDevice{Role: string(b.Role), Device: views[i]}
			}
			list, err := rest.Paginate(page, rows, func(r userDevice) uuid.UUID { return r.Device.ID },
				func(r userDevice) userDevice { return r })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})
	})
}
