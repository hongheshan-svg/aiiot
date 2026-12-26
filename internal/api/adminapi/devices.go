package adminapi

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/claimcode"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

type deviceBody struct {
	ID          uuid.UUID `json:"id"`
	ProductID   uuid.UUID `json:"product_id"`
	ProductKey  string    `json:"product_key"`
	ProductName string    `json:"product_name"`
	Category    string    `json:"category"`
	DeviceKey   string    `json:"device_key"`
	Serial      string    `json:"serial_number"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	// Online of a device behind a gateway means that the gateway says it
	// answers.
	Online     bool       `json:"online"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	Firmware   string     `json:"firmware_version"`
	BoardType  string     `json:"board_type"`
	IP         string     `json:"ip"`
	Language   string     `json:"language"`
	Activated  *time.Time `json:"activated_at"`
	GroupID    *uuid.UUID `json:"group_id"`
	ParentID   *uuid.UUID `json:"parent_id"`
	Address    string     `json:"address"`
	ChildCount int        `json:"child_count"`
	// ChildrenOnline is how many of the devices behind it answer.
	ChildrenOnline int `json:"children_online"`
	// LinkEncrypted says whether the current connection, which for a device
	// behind a gateway is the gateway's, is encrypted; null while offline.
	LinkEncrypted *bool `json:"link_encrypted"`
	// ActiveAlarms counts the alarms that are going on, and AlarmSeverity is the
	// worst of them.
	ActiveAlarms  int     `json:"active_alarms"`
	AlarmSeverity *string `json:"alarm_severity"`
	// Values are the latest values of the properties that the presentation of
	// the product puts into the list or marks as key figures.
	Values    []valueBody `json:"values"`
	CreatedAt time.Time   `json:"created_at"`
	// Bound: an app user is bound to the device, so that resetting or deleting
	// it deletes what is theirs and has to be confirmed.
	Bound bool `json:"bound"`
}

type deviceDetail struct {
	deviceBody
	Parent *parentBody `json:"parent"`
	// ClaimCode is what became of the latest claim code of the device; null if
	// none was ever made. The code itself is only in the answer that made it.
	ClaimCode      *claimState    `json:"claim_code"`
	ProtocolConfig jsontext.Value `json:"protocol_config"`
	// Services are those of the product together with the tools the device
	// reported, hidden ones included.
	Services          []deviceServiceBody `json:"services"`
	ToolsDiscoveredAt *time.Time          `json:"tools_discovered_at"`
}

// Where a service of a device comes from.
const (
	originDeclared   = "declared"
	originDiscovered = "discovered"
	originBoth       = "both"
)

type deviceServiceBody struct {
	serviceBody
	Origin string `json:"origin"`
}

func deviceServices(o device.Offer) []deviceServiceBody {
	found := core.ThingModel{Services: o.Discovered}
	out := []deviceServiceBody{}
	for _, s := range o.Model.Services {
		_, declared := o.Declared.Service(s.ID)
		_, discovered := found.Service(s.ID)
		b := deviceServiceBody{serviceBody: serviceView(s), Origin: originDeclared}
		switch {
		case declared && discovered:
			b.Origin = originBoth
		case discovered:
			b.Origin = originDiscovered
		}
		out = append(out, b)
	}
	return out
}

type parentBody struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Key    string    `json:"device_key"`
	Online bool      `json:"online"`
}

type deviceList struct {
	rest.List[deviceBody]
	// Total counts all devices that pass the filters.
	Total int `json:"total"`
}

var severities = []string{string(alarm.SeverityInfo), string(alarm.SeverityWarning), string(alarm.SeverityCritical)}

// deviceViews renders devices, whose product must be loaded, and reads what
// else they show in batches.
func deviceViews(ctx context.Context, d *Deps, rows []*ent.Device) ([]deviceBody, error) {
	c := d.Infra.Store.Client(ctx)
	ids := make([]uuid.UUID, len(rows))
	var measured []uuid.UUID
	for i, r := range rows {
		ids[i] = r.ID
		for _, h := range r.Edges.Product.Presentation {
			if h.List || h.Key {
				measured = append(measured, r.ID)
				break
			}
		}
	}
	var children []struct {
		ParentID uuid.UUID `json:"parent_id"`
		Count    int       `json:"count"`
	}
	err := c.Device.Query().Where(entdevice.ParentIDIn(ids...)).GroupBy(entdevice.FieldParentID).
		Aggregate(ent.Count()).Scan(ctx, &children)
	if err != nil {
		return nil, err
	}
	var answering []struct {
		ParentID uuid.UUID `json:"parent_id"`
		Count    int       `json:"count"`
	}
	err = c.Device.Query().Where(entdevice.ParentIDIn(ids...), entdevice.Online(true)).GroupBy(entdevice.FieldParentID).
		Aggregate(ent.Count()).Scan(ctx, &answering)
	if err != nil {
		return nil, err
	}
	var alarms []struct {
		DeviceID uuid.UUID `json:"device_id"`
		Severity string    `json:"severity"`
		Count    int       `json:"count"`
	}
	err = c.Alarm.Query().Where(alarm.DeviceIDIn(ids...), alarm.Active(true)).
		GroupBy(alarm.FieldDeviceID, alarm.FieldSeverity).Aggregate(ent.Count()).Scan(ctx, &alarms)
	if err != nil {
		return nil, err
	}
	latest, err := telemetry.LatestOf(ctx, d.Infra.Store, measured)
	if err != nil {
		return nil, err
	}
	bound, err := c.DeviceBinding.Query().Where(devicebinding.DeviceIDIn(ids...)).
		Unique(true).Select(devicebinding.FieldDeviceID).Strings(ctx)
	if err != nil {
		return nil, err
	}
	isBound := make(map[string]bool, len(bound))
	for _, id := range bound {
		isBound[id] = true
	}
	childCount := map[uuid.UUID]int{}
	for _, r := range children {
		childCount[r.ParentID] = r.Count
	}
	childrenOnline := map[uuid.UUID]int{}
	for _, r := range answering {
		childrenOnline[r.ParentID] = r.Count
	}
	alarmCount, worst := map[uuid.UUID]int{}, map[uuid.UUID]int{}
	for _, r := range alarms {
		alarmCount[r.DeviceID] += r.Count
		for i, s := range severities {
			if s == r.Severity {
				worst[r.DeviceID] = max(worst[r.DeviceID], i+1)
			}
		}
	}

	out := make([]deviceBody, len(rows))
	for i, r := range rows {
		p := r.Edges.Product
		b := deviceBody{ID: r.ID, ProductID: r.ProductID, ProductKey: p.Key, ProductName: p.Name, Category: p.Category,
			DeviceKey: r.DeviceKey, Serial: r.SerialNumber, Name: r.Name, Status: string(r.Status), Online: r.Online,
			LastSeenAt: utc(r.LastSeenAt), Firmware: r.FirmwareVersion, BoardType: r.BoardType, IP: r.IP,
			Language: r.Language, Activated: utc(r.ActivatedAt), GroupID: r.GroupID, ParentID: r.ParentID, Address: r.Address,
			ChildCount: childCount[r.ID], ChildrenOnline: childrenOnline[r.ID], LinkEncrypted: linkEncrypted(r), ActiveAlarms: alarmCount[r.ID], Values: []valueBody{}, CreatedAt: r.CreatedAt.UTC(),
			Bound: isBound[r.ID.String()]}
		if n := worst[r.ID]; n > 0 {
			b.AlarmSeverity = &severities[n-1]
		}
		model, err := modelOf(p)
		if err != nil {
			return nil, err
		}
		for _, prop := range model.Properties {
			h := p.Presentation[prop.ID]
			if v, ok := latest[r.ID][prop.ID]; ok && (h.List || h.Key) {
				b.Values = append(b.Values, valueView(v))
			}
		}
		out[i] = b
	}
	return out, nil
}

// linkEncrypted is what is known about the connection of d: nothing while it is
// offline.
func linkEncrypted(d *ent.Device) *bool {
	if !d.Online {
		return nil
	}
	return &d.LinkEncrypted
}

// oneDevice is the answer about one device.
func oneDevice(ctx context.Context, d *Deps, id uuid.UUID) (deviceDetail, error) {
	var out deviceDetail
	r, err := findDevice(ctx, d, id)
	if err != nil {
		return out, err
	}
	views, err := deviceViews(ctx, d, []*ent.Device{r})
	if err != nil {
		return out, err
	}
	out.deviceBody = views[0]
	out.ProtocolConfig = deviceJSON(r.ProtocolConfig)
	if len(out.ProtocolConfig) == 0 {
		out.ProtocolConfig = jsontext.Value(`{}`)
	}
	if r.ParentID != nil {
		p, err := d.Infra.Store.Client(ctx).Device.Query().Where(entdevice.ID(*r.ParentID)).Only(ctx)
		if err != nil {
			return out, err
		}
		out.Parent = &parentBody{ID: p.ID, Name: p.Name, Key: p.DeviceKey, Online: p.Online}
	}
	if out.ClaimCode, err = latestClaim(ctx, d, r.ID); err != nil {
		return out, err
	}
	offer, err := device.Describe(ctx, d.Infra.Store, r)
	if err != nil {
		return out, err
	}
	out.Services = deviceServices(offer)
	if offer.Known() {
		out.ToolsDiscoveredAt = utc(&offer.DiscoveredAt)
	}
	return out, nil
}

// The states of a claim code.
const (
	claimActive  = "active"
	claimExpired = "expired"
	claimUsed    = "used"
	claimRevoked = "revoked"
)

type claimState struct {
	State     string     `json:"state"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// latestClaim says what became of the latest claim code of a device.
func latestClaim(ctx context.Context, d *Deps, id uuid.UUID) (*claimState, error) {
	row, err := d.Infra.Store.Client(ctx).ClaimCode.Query().Where(claimcode.DeviceID(id)).
		Order(claimcode.ByID(sql.OrderDesc())).Select(claimcode.FieldExpiresAt, claimcode.FieldUsedAt,
		claimcode.FieldRevokedAt).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if d.Now != nil {
		now = d.Now()
	}
	out := &claimState{State: claimActive, ExpiresAt: utc(row.ExpiresAt)}
	switch {
	case row.UsedAt != nil:
		out.State = claimUsed
	case row.RevokedAt != nil:
		out.State = claimRevoked
	case row.ExpiresAt != nil && !now.Before(*row.ExpiresAt):
		out.State = claimExpired
	}
	return out, nil
}

// findDevice reads a device with its product.
func findDevice(ctx context.Context, d *Deps, id uuid.UUID) (*ent.Device, error) {
	r, err := d.Infra.Store.Client(ctx).Device.Query().Where(entdevice.ID(id)).WithProduct().Only(ctx)
	return r, rest.Visible(err, deviceNotFound)
}

// The orders of the device list.
var deviceOrders = map[string]func(...sql.OrderTermOption) entdevice.OrderOption{
	"created": entdevice.ByID,
	"name":    entdevice.ByName,
	"address": entdevice.ByAddress,
	"last_seen": func(o ...sql.OrderTermOption) entdevice.OrderOption {
		// Never seen comes last either way, on both databases.
		return entdevice.ByLastSeenAt(append(o, sql.OrderNullsLast())...)
	},
}

type deviceQuery struct {
	product, parent, group uuid.UUID
	categories             string
	status, search         string
	online, behind         *bool
	sort, order            string
	alarm                  string
	answering, ungrouped   *bool
	bound                  *bool
	subgroups              *bool
	// groups are the group and, when asked for, those within it.
	groups []uuid.UUID
}

// The values of the alarm filter: a severity, or one of these.
const (
	alarmAny            = "any"
	alarmNone           = "none"
	alarmUnacknowledged = "unacknowledged"
)

var alarmFilters = append([]string{alarmAny, alarmNone, alarmUnacknowledged}, severities...)

// withActiveAlarm keeps the devices with an alarm that is going on and passes
// more, or with without set those that have none.
func withActiveAlarm(without bool, more ...func(*sql.Selector) *sql.Predicate) predicate.Device {
	return func(s *sql.Selector) {
		a := sql.Table(alarm.Table)
		where := []*sql.Predicate{
			sql.ColumnsEQ(a.C(alarm.FieldTenantID), s.C(entdevice.FieldTenantID)),
			sql.ColumnsEQ(a.C(alarm.FieldDeviceID), s.C(entdevice.FieldID)),
			sql.EQ(a.C(alarm.FieldActive), true),
		}
		for _, m := range more {
			// The columns are those of the alarm table.
			where = append(where, m(sql.Select().From(a)))
		}
		found := sql.Select(a.C(alarm.FieldID)).From(a).Where(sql.And(where...))
		if without {
			s.Where(sql.NotExists(found))
		} else {
			s.Where(sql.Exists(found))
		}
	}
}

func alarmPredicate(filter string) predicate.Device {
	switch filter {
	case alarmAny:
		return withActiveAlarm(false)
	case alarmNone:
		return withActiveAlarm(true)
	case alarmUnacknowledged:
		return withActiveAlarm(false, func(a *sql.Selector) *sql.Predicate {
			return sql.IsNull(a.C(alarm.FieldAcknowledgedAt))
		})
	}
	return withActiveAlarm(false, func(a *sql.Selector) *sql.Predicate {
		return sql.EQ(a.C(alarm.FieldSeverity), filter)
	})
}

// notAnswering is a device behind a gateway that is online while the device is
// not: active, and heard of before.
func notAnswering() predicate.Device {
	return entdevice.And(entdevice.ParentIDNotNil(), entdevice.Online(false), entdevice.LastSeenAtNotNil(),
		entdevice.StatusEQ(entdevice.StatusActive), entdevice.HasParentWith(entdevice.Online(true)))
}

func (q *deviceQuery) predicates() []predicate.Device {
	var out []predicate.Device
	if q.product != uuid.Nil {
		out = append(out, entdevice.ProductID(q.product))
	}
	if q.categories != "" {
		out = append(out, entdevice.HasProductWith(entproduct.CategoryIn(strings.Split(q.categories, ",")...)))
	}
	if q.status != "" {
		out = append(out, entdevice.StatusEQ(entdevice.Status(q.status)))
	}
	if q.online != nil {
		out = append(out, entdevice.Online(*q.online))
	}
	if q.parent != uuid.Nil {
		out = append(out, entdevice.ParentID(q.parent))
	}
	if q.behind != nil {
		if *q.behind {
			out = append(out, entdevice.ParentIDNotNil())
		} else {
			out = append(out, entdevice.ParentIDIsNil())
		}
	}
	if q.group != uuid.Nil {
		// In parts, which the databases take more easily than one long list.
		var in []predicate.Device
		for part := range slices.Chunk(q.groups, 500) {
			in = append(in, entdevice.GroupIDIn(part...))
		}
		out = append(out, entdevice.Or(in...))
	}
	if q.ungrouped != nil {
		if *q.ungrouped {
			out = append(out, entdevice.GroupIDIsNil())
		} else {
			out = append(out, entdevice.GroupIDNotNil())
		}
	}
	if q.bound != nil {
		if *q.bound {
			out = append(out, entdevice.HasBindings())
		} else {
			out = append(out, entdevice.Not(entdevice.HasBindings()))
		}
	}
	if q.alarm != "" {
		out = append(out, alarmPredicate(q.alarm))
	}
	if q.answering != nil {
		if *q.answering {
			out = append(out, entdevice.ParentIDNotNil(), entdevice.Online(true),
				entdevice.HasParentWith(entdevice.Online(true)))
		} else {
			out = append(out, notAnswering())
		}
	}
	if q.search != "" {
		out = append(out, entdevice.Or(entdevice.NameContainsFold(q.search), entdevice.DeviceKeyContainsFold(q.search),
			entdevice.SerialNumberContainsFold(q.search)))
	}
	return out
}

type newDevice struct {
	ProductID      *string        `json:"product_id"`
	DeviceKey      *string        `json:"device_key"`
	Serial         *string        `json:"serial_number"`
	Name           *string        `json:"name"`
	GroupID        *string        `json:"group_id"`
	ParentID       *string        `json:"parent_id"`
	Address        *string        `json:"address"`
	ProtocolConfig jsontext.Value `json:"protocol_config"`

	product       uuid.UUID
	group, parent *uuid.UUID
}

func (b *newDevice) Validate(f *rest.Fields) {
	if f.Required("product_id", b.ProductID) {
		if id := bodyID(f, "product_id", b.ProductID); id != nil {
			b.product = *id
		} else if *b.ProductID == "" {
			f.Add("product_id", iam.Required)
		}
	}
	if f.Required("device_key", b.DeviceKey) {
		f.Length("device_key", *b.DeviceKey, 1, 128)
	}
	if v := value(b.Serial); v != "" && !device.ValidSerial(v) {
		f.Add("serial_number", iam.InvalidFormat)
	}
	checkName(f, "name", value(b.Name), 0)
	f.Length("address", value(b.Address), 0, 128)
	b.group = bodyID(f, "group_id", b.GroupID)
	b.parent = bodyID(f, "parent_id", b.ParentID)
	switch {
	case b.parent != nil && value(b.Address) == "":
		f.Add("address", iam.Required)
	case b.parent == nil && value(b.Address) != "":
		f.Add("parent_id", iam.Required)
	}
	object(f, "protocol_config", b.ProtocolConfig)
}

type deviceUpdate struct {
	Name           *string        `json:"name"`
	Status         *string        `json:"status"`
	GroupID        *string        `json:"group_id"`
	ProtocolConfig jsontext.Value `json:"protocol_config"`

	group *uuid.UUID
}

func (b *deviceUpdate) Validate(f *rest.Fields) {
	if b.Name != nil {
		checkName(f, "name", *b.Name, 0)
	}
	if b.Status != nil && *b.Status != "active" && *b.Status != "disabled" {
		f.Add("status", iam.NotAllowed)
	}
	b.group = bodyID(f, "group_id", b.GroupID)
	object(f, "protocol_config", b.ProtocolConfig)
}

type deviceMove struct {
	ParentID *string `json:"parent_id"`
	Address  *string `json:"address"`
	confirmation

	parent *uuid.UUID
}

func (b *deviceMove) Validate(f *rest.Fields) {
	f.Required("parent_id", b.ParentID)
	f.Required("address", b.Address)
	b.parent = bodyID(f, "parent_id", b.ParentID)
	if b.ParentID == nil || b.Address == nil {
		return
	}
	f.Length("address", *b.Address, 0, 128)
	b.confirmation.Validate(f)
	switch {
	case b.parent != nil && *b.Address == "":
		f.Add("address", iam.Required)
	case *b.ParentID == "" && *b.Address != "":
		f.Add("parent_id", iam.Required)
	}
}

// registry is the device registry without a key-value store, which what an
// operator does needs none of.
func registry(d *Deps) *device.Registry {
	return device.New(d.Infra.Store, nil, device.Options{Plugins: d.DevicePlugins, Now: d.Now})
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/devices", iam.DeviceRead, func(c *Call) (rest.Response, error) {
			var q deviceQuery
			err := parameters(func(f *rest.Fields) {
				q.product, q.parent, q.group = queryID(c, f, "product_id"), queryID(c, f, "parent_id"), queryID(c, f, "group_id")
				q.categories = queryText(c, f, "category")
				q.status = queryOne(c, f, "status", "inactive", "active", "disabled")
				q.online, q.behind = queryBool(c, f, "online"), queryBool(c, f, "behind_gateway")
				q.search = queryText(c, f, "q")
				q.sort = queryOne(c, f, "sort", "created", "name", "address", "last_seen")
				q.order = queryOne(c, f, "order", "asc", "desc")
				q.alarm = queryOne(c, f, "alarm", alarmFilters...)
				q.answering, q.ungrouped = queryBool(c, f, "answering"), queryBool(c, f, "ungrouped")
				q.subgroups = queryBool(c, f, "include_subgroups")
				q.bound = queryBool(c, f, "bound")
			})
			if err != nil {
				return rest.Response{}, err
			}
			filters := []string{}
			for _, name := range []string{"product_id", "parent_id", "group_id", "category", "status", "online",
				"behind_gateway", "q", "sort", "order", "alarm", "answering", "ungrouped", "include_subgroups", "bound"} {
				filters = append(filters, c.Query(name))
			}
			page, offset, err := c.OffsetPage("devices", filters...)
			if err != nil {
				return rest.Response{}, err
			}
			by, direction := deviceOrders["created"], sql.OrderAsc()
			if q.sort != "" {
				by = deviceOrders[q.sort]
			}
			if q.order == "desc" {
				direction = sql.OrderDesc()
			}
			if q.group != uuid.Nil {
				q.groups = []uuid.UUID{q.group}
				if set(q.subgroups) {
					if q.groups, err = device.Subtree(c.Context(), d.Infra.Store, q.group); err != nil {
						return rest.Response{}, err
					}
				}
			}
			client := d.Infra.Store.Client(c.Context())
			total, err := client.Device.Query().Where(q.predicates()...).Count(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := client.Device.Query().Where(q.predicates()...).WithProduct().
				Order(by(direction), entdevice.ByID(direction)).Offset(offset).Limit(page.Fetch()).All(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			// Only what is shown is loaded for.
			views, err := deviceViews(c.Context(), d, rows[:min(len(rows), page.Limit)])
			if err != nil {
				return rest.Response{}, err
			}
			if len(rows) > page.Limit {
				views = append(views, deviceBody{}) // says that another page follows
			}
			list, err := rest.PaginateOffset(page, offset, views, func(b deviceBody) deviceBody { return b })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(deviceList{List: list, Total: total})
		})

		rt.Tenant(http.MethodPost, "/devices", iam.DeviceManage, func(c *Call) (rest.Response, error) {
			var in newDevice
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				p, err := d.Infra.Store.Client(c.Context()).Product.Query().Where(entproduct.ID(in.product)).Only(c.Context())
				if ent.IsNotFound(err) {
					return rest.Response{}, rest.Field("product_id", iam.NotAllowed)
				}
				if err != nil {
					return rest.Response{}, err
				}
				reg := device.Registration{ProductID: p.ID, Key: *in.DeviceKey, SerialNumber: value(in.Serial),
					Name: value(in.Name), GroupID: in.group, ParentID: in.parent, Address: value(in.Address),
					ProtocolConfig: given(in.ProtocolConfig)}
				var made *ent.Device
				// Of two registrations of one key or address at once, the second
				// fails on the index; repeated, Register says which it was.
				err = retried(store.IsDuplicate, func() error {
					return change(c, d, "device.register", "device", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
						if made, err = registry(d).Register(ctx, reg); err != nil {
							return uuid.Nil, nil, err
						}
						return made.ID, map[string]any{"product_id": p.ID.String(), "device_key": made.DeviceKey}, nil
					})
				})
				if err != nil {
					return rest.Response{}, err
				}
				out, err := oneDevice(c.Context(), d, made.ID)
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(out)
			})
		})

		rt.Tenant(http.MethodGet, "/devices/{device_id}", iam.DeviceRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			out, err := oneDevice(c.Context(), d, id)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodPatch, "/devices/{device_id}", iam.DeviceManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in deviceUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			u := device.Change{Name: in.Name, Regroup: in.GroupID != nil, Group: in.group,
				ProtocolConfig: given(in.ProtocolConfig)}
			if in.Status != nil {
				disabled := *in.Status == "disabled"
				u.Disabled = &disabled
			}
			current, err := findDevice(c.Context(), d, id)
			if err != nil {
				return rest.Response{}, err
			}
			if u.ProtocolConfig != nil {
				if err := checker(d).CheckDeviceConfig(current.Edges.Product, u.ProtocolConfig); err != nil {
					return rest.Response{}, refuse(err)
				}
			}
			err = change(c, d, "device.update", "device", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
				_, err := registry(d).Update(ctx, id, u)
				return id, changedMembers(c), err
			})
			if err != nil {
				return rest.Response{}, err
			}
			if u.Disabled != nil && *u.Disabled {
				// Its connection ends now, not at its next renewal of presence.
				if err := d.Downlink.Disconnect(c.Context(), id); err != nil {
					d.Infra.Log.Warn("could not tell a session to end", "device", id.String(), "error", err)
				}
				if current.ParentID != nil {
					// It has no session of its own: its gateway is told.
					recheck(c.Context(), d, downlink.Recheck{Tenant: c.Tenant, Gateway: *current.ParentID})
				}
			}
			out, err := oneDevice(c.Context(), d, id)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodPut, "/devices/{device_id}/parent", iam.DeviceManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in deviceMove
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			row, err := findDevice(c.Context(), d, id)
			if err != nil {
				return rest.Response{}, err
			}
			// Taking a device from whoever holds it needs what a reset needs:
			// its permission and its key typed again.
			typed := value(in.Confirm)
			if typed != "" && typed != row.DeviceKey {
				return rest.Response{}, rest.Field("confirm", iam.NotAllowed)
			}
			allowed := iam.AccountAllows(c.Account, iam.DeviceReset)
			var moved device.Moved
			err = change(c, d, "device.move", "device", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
				var err error
				moved, err = registry(d).Move(ctx, id, in.parent, *in.Address, typed != "" && allowed)
				detail := map[string]any{"parent_id": *in.ParentID, "address": *in.Address}
				if moved.Taken {
					detail["taken_from_holder"] = true
				}
				return id, detail, err
			})
			switch {
			case errors.Is(err, device.ErrUnknownDevice):
				err = rest.E(http.StatusNotFound, deviceNotFound)
			case errors.Is(err, device.ErrBound) && typed != "" && !allowed:
				err = rest.E(http.StatusForbidden, "admin.permission_denied")
			case errors.Is(err, device.ErrBound):
				err = rest.E(http.StatusConflict, "device.bound")
			}
			if err != nil {
				return rest.Response{}, err
			}
			blobtrash.Bin{Store: d.Infra.Store, Blob: d.Infra.Blob, Log: d.Infra.Log}.Empty(context.WithoutCancel(c.Context()), moved.Discarded...)
			out, err := oneDevice(c.Context(), d, id)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})
	})
}
