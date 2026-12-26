package push

// The phones of users and what they want.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushmute"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushphone"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushpreference"
)

const maxToken = 4096

var installationRE = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

// InstallationID reports whether s can name an installation of the app.
func InstallationID(s string) bool { return installationRE.MatchString(s) }

// Invalid names the fields of an input that are refused.
type Invalid []string

func (e Invalid) Error() string { return "push: invalid input" }

// Phone is one installation of the app.
type Phone struct {
	InstallationID, Platform, Channel, Token, Locale, Timezone string
	LastSeenAt                                                 time.Time
}

func validZone(s string) bool {
	if s == "" || s == "Local" {
		return false
	}
	_, err := time.LoadLocation(s)
	return err == nil
}

func (p Phone) check() error {
	var bad Invalid
	if !InstallationID(p.InstallationID) {
		bad = append(bad, "installation_id")
	}
	if p.Platform != "ios" && p.Platform != "android" {
		bad = append(bad, "platform")
	}
	// Apple's service reaches iPhones only.
	if !slices.Contains(channel.Channels(), p.Channel) || p.Channel == channel.APNs && p.Platform != "ios" {
		bad = append(bad, "channel")
	}
	if p.Token == "" || len(p.Token) > maxToken {
		bad = append(bad, "token")
	}
	if p.Locale == "" || core.ParseLanguage(p.Locale) != p.Locale {
		bad = append(bad, "locale")
	}
	if !validZone(p.Timezone) {
		bad = append(bad, "timezone")
	}
	if len(bad) > 0 {
		return bad
	}
	return nil
}

// Register notes a phone of a user, under the sign-in that registers it. The
// same installation or token under another account moves here.
func (s *Service) Register(ctx context.Context, userID, session uuid.UUID, p Phone) (Phone, error) {
	if err := p.check(); err != nil {
		return Phone{}, err
	}
	sum := sha256.Sum256([]byte(p.Token))
	hash := hex.EncodeToString(sum[:])
	p.LastSeenAt = s.clock()
	write := func(ctx context.Context, c *ent.Client) error {
		// Not for an account that is being deleted or disabled.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		// The row of this installation of this user stays, so that what was sent
		// to it is remembered; anyone else's with its id or token goes.
		own, err := c.PushPhone.Query().Where(pushphone.UserID(userID),
			pushphone.InstallationID(p.InstallationID)).Only(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return err
		}
		keep := uuid.Nil
		if own != nil {
			keep = own.ID
		}
		if _, err := c.PushPhone.Delete().Where(pushphone.IDNEQ(keep), pushphone.Or(
			pushphone.InstallationID(p.InstallationID),
			pushphone.And(pushphone.ChannelEQ(pushphone.Channel(p.Channel)), pushphone.TokenHash(hash)))).Exec(ctx); err != nil {
			return err
		}
		if own != nil {
			return c.PushPhone.UpdateOneID(keep).SetPlatform(pushphone.Platform(p.Platform)).
				SetChannel(pushphone.Channel(p.Channel)).SetToken(p.Token).SetTokenHash(hash).SetLocale(p.Locale).
				SetTimezone(p.Timezone).SetSessionID(session).SetLastSeenAt(p.LastSeenAt).Exec(ctx)
		}
		others, err := c.PushPhone.Query().Where(pushphone.UserID(userID)).
			Order(pushphone.ByLastSeenAt(), pushphone.ByID()).IDs(ctx)
		if err != nil {
			return err
		}
		if over := len(others) - s.cfg.MaxPhones + 1; over > 0 {
			if _, err := c.PushPhone.Delete().Where(pushphone.IDIn(others[:over]...)).Exec(ctx); err != nil {
				return err
			}
		}
		return c.PushPhone.Create().SetUserID(userID).SetInstallationID(p.InstallationID).
			SetPlatform(pushphone.Platform(p.Platform)).SetChannel(pushphone.Channel(p.Channel)).SetToken(p.Token).
			SetTokenHash(hash).SetLocale(p.Locale).SetTimezone(p.Timezone).SetSessionID(session).
			SetLastSeenAt(p.LastSeenAt).Exec(ctx)
	}
	err := s.store.WithTx(ctx, write)
	// Two registrations at once: the second finds the first.
	if store.IsDuplicate(err) {
		err = s.store.WithTx(ctx, write)
	}
	p.Token = ""
	return p, err
}

// Remove forgets an installation of a user; no error if there is none.
func (s *Service) Remove(ctx context.Context, userID uuid.UUID, installationID string) error {
	_, err := s.store.Client(ctx).PushPhone.Delete().Where(pushphone.UserID(userID),
		pushphone.InstallationID(installationID)).Exec(ctx)
	return err
}

// Preferences are what a user wants to be pushed.
type Preferences struct {
	Enabled      bool
	MinSeverity  string
	QuietEnabled bool
	QuietStart   string
	QuietEnd     string
	// Timezone of the quiet hours; empty follows the phone seen last.
	Timezone string
}

func defaults() Preferences {
	return Preferences{Enabled: true, MinSeverity: "info", QuietEnabled: true, QuietStart: "22:00", QuietEnd: "08:00"}
}

// Preferences reads what a user wants.
func (s *Service) Preferences(ctx context.Context, userID uuid.UUID) (Preferences, error) {
	row, err := s.store.Client(ctx).PushPreference.Query().Where(pushpreference.UserID(userID)).Only(ctx)
	if ent.IsNotFound(err) {
		return defaults(), nil
	}
	if err != nil {
		return Preferences{}, err
	}
	return Preferences{Enabled: row.Enabled, MinSeverity: string(row.MinSeverity), QuietEnabled: row.QuietEnabled,
		QuietStart: row.QuietStart, QuietEnd: row.QuietEnd, Timezone: row.Timezone}, nil
}

// Change sets the members that are not nil.
type Change struct {
	Enabled      *bool
	MinSeverity  *string
	QuietEnabled *bool
	QuietStart   *string
	QuietEnd     *string
	Timezone     *string
}

func (c Change) check() error {
	var bad Invalid
	if c.MinSeverity != nil {
		if _, ok := ranks[*c.MinSeverity]; !ok {
			bad = append(bad, "min_severity")
		}
	}
	for field, v := range map[string]*string{"quiet_hours.start": c.QuietStart, "quiet_hours.end": c.QuietEnd} {
		if v != nil {
			if _, err := parseClock(*v); err != nil {
				bad = append(bad, field)
			}
		}
	}
	if c.Timezone != nil && *c.Timezone != "" && !validZone(*c.Timezone) {
		bad = append(bad, "timezone")
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return bad
	}
	return nil
}

// SetPreferences changes what a user wants and returns it.
func (s *Service) SetPreferences(ctx context.Context, userID uuid.UUID, in Change) (Preferences, error) {
	if err := in.check(); err != nil {
		return Preferences{}, err
	}
	write := func(ctx context.Context, c *ent.Client) error {
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		row, err := c.PushPreference.Query().Where(pushpreference.UserID(userID)).Only(ctx)
		if ent.IsNotFound(err) {
			row, err = c.PushPreference.Create().SetUserID(userID).Save(ctx)
		}
		if err != nil {
			return err
		}
		u := c.PushPreference.UpdateOneID(row.ID).SetNillableEnabled(in.Enabled).SetNillableQuietEnabled(in.QuietEnabled).
			SetNillableQuietStart(in.QuietStart).SetNillableQuietEnd(in.QuietEnd).SetNillableTimezone(in.Timezone)
		if in.MinSeverity != nil {
			u.SetMinSeverity(pushpreference.MinSeverity(*in.MinSeverity))
		}
		return u.Exec(ctx)
	}
	err := s.store.WithTx(ctx, write)
	if store.IsDuplicate(err) {
		err = s.store.WithTx(ctx, write)
	}
	if err != nil {
		return Preferences{}, err
	}
	return s.Preferences(ctx, userID)
}

// Mute silences a device for a user, or lets it be heard again. The caller has
// checked the user's access to it.
func (s *Service) Mute(ctx context.Context, userID, deviceID uuid.UUID, mute bool) error {
	write := func(ctx context.Context, c *ent.Client) error {
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		if _, err := c.PushMute.Delete().Where(pushmute.UserID(userID), pushmute.DeviceID(deviceID)).Exec(ctx); err != nil {
			return err
		}
		if !mute {
			return nil
		}
		return c.PushMute.Create().SetUserID(userID).SetDeviceID(deviceID).SetMutedAt(s.clock()).Exec(ctx)
	}
	err := s.store.WithTx(ctx, write)
	if store.IsDuplicate(err) {
		return nil
	}
	return err
}

// Muted lists the devices a user has silenced, of those given with the time
// since which they have had access: an older mute does not count.
func (s *Service) Muted(ctx context.Context, userID uuid.UUID, access map[uuid.UUID]time.Time) ([]uuid.UUID, error) {
	rows, err := s.store.Client(ctx).PushMute.Query().Where(pushmute.UserID(userID)).
		Order(pushmute.ByDeviceID()).All(ctx)
	if err != nil {
		return nil, err
	}
	out := []uuid.UUID{}
	for _, m := range rows {
		if since, ok := access[m.DeviceID]; ok && !m.MutedAt.Before(since) {
			out = append(out, m.DeviceID)
		}
	}
	return out, nil
}
