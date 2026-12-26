package appapi

// How a device is shown: the display settings of its product, the values of its
// home card and its alarms, read for a whole page at once.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/customcategory"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/product"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

type wordsBody struct {
	Thing  string `json:"thing"`
	Bind   string `json:"bind"`
	Unbind string `json:"unbind"`
}

type sectionBody struct {
	Title      string   `json:"title"`
	Properties []string `json:"properties"`
	Services   []string `json:"services"`
	Trend      bool     `json:"trend"`
}

type displayBody struct {
	Module      string          `json:"module"`
	Icon        string          `json:"icon"`
	AccentColor *string         `json:"accent_color"`
	Words       wordsBody       `json:"words"`
	Card        []thingProperty `json:"card"`
	// Sections are only given with a device's detail.
	Sections []sectionBody `json:"sections,omitzero"`
}

type latestValue struct {
	Property string         `json:"property"`
	Value    jsontext.Value `json:"value"`
	At       time.Time      `json:"at"`
	Quality  string         `json:"quality"`
}

// quality names the good quality, which is stored as none.
func quality(q core.Quality) string {
	if q == "" {
		return "good"
	}
	return string(q)
}

// titled gives the arguments of a schema their titles in the reader's
// language.
func titled(schema json.RawMessage, titles map[string]string) jsontext.Value {
	var object map[string]any
	d := json.NewDecoder(bytes.NewReader(schema))
	d.UseNumber() // numbers keep their digits
	if len(titles) == 0 || d.Decode(&object) != nil {
		return jsontext.Value(schema)
	}
	properties, _ := object["properties"].(map[string]any)
	for name, title := range titles {
		if p, ok := properties[name].(map[string]any); ok {
			p["title"] = title
		}
	}
	out, err := json.Marshal(object)
	if err != nil {
		return jsontext.Value(schema)
	}
	return out
}

// reader is the language the caller reads.
func (c *UserCall) reader() product.Reader {
	return product.Reader{AcceptLanguage: c.Header("Accept-Language"),
		Locales: []string{c.User.Locale, c.Brand.DefaultLocale}}
}

// shownDevice is a device as shown, and what its detail adds.
type shownDevice struct {
	deviceBody
	properties []thingProperty
	sections   []sectionBody
}

// severities are ordered from the least to the worst.
var severities = []string{string(alarm.SeverityInfo), string(alarm.SeverityWarning), string(alarm.SeverityCritical)}

// deviceViews renders devices that the caller has access to. Whatever their
// number, it makes the same few queries.
func (d *Deps) deviceViews(c *UserCall, held []device.Access) ([]shownDevice, error) {
	ctx := c.Context()
	db := d.Infra.Store.Client(ctx)
	devices := make([]*ent.Device, len(held))
	ids := make([]uuid.UUID, len(held))
	for i, a := range held {
		devices[i], ids[i] = a.Device, a.Device.ID
	}
	agents, err := d.svc.characters.OfDevices(ctx, devices)
	if err != nil {
		return nil, err
	}
	offers, err := device.DescribeMany(ctx, d.Infra.Store, devices)
	if err != nil {
		return nil, err
	}
	latest, err := telemetry.LatestOf(ctx, d.Infra.Store, ids)
	if err != nil {
		return nil, err
	}
	var children []*ent.Device
	if len(ids) > 0 {
		children, err = db.Device.Query().Where(entdevice.ParentIDIn(ids...)).
			Select(entdevice.FieldID, entdevice.FieldParentID, entdevice.FieldHeldSince,
				entdevice.FieldParentSince, entdevice.FieldCarried).All(ctx)
		if err != nil {
			return nil, err
		}
	}
	// What a device has behind it is reached as the gateway is, from when it
	// was put there.
	reach := slices.Clone(held)
	for _, a := range held {
		for _, child := range children {
			if *child.ParentID == a.Device.ID {
				reach = append(reach, a.Behind(child))
			}
		}
	}
	alarms, err := activeAlarms(ctx, db, reach)
	if err != nil {
		return nil, err
	}

	categories, err := ownCategories(ctx, db, devices)
	if err != nil {
		return nil, err
	}

	// A lock reads off while the feature is off.
	var locks map[uuid.UUID]string
	if len(ids) > 0 && d.svc.voiceprints != nil && d.hasVoiceprint(ctx, c.Brand) {
		if locks, err = d.svc.voiceprints.VoiceLocks(ctx, ids); err != nil {
			return nil, err
		}
	}

	out := make([]shownDevice, len(held))
	for i, a := range held {
		dev, p, offer := a.Device, a.Device.Edges.Product, offers[a.Device.ID]
		name := dev.Name
		if name == "" {
			name = p.Name
		}
		capabilities := p.Capabilities
		if capabilities == nil {
			capabilities = []string{}
		}
		visible := slices.DeleteFunc(slices.Clone(offer.Model.Properties), func(pr core.Property) bool { return !offer.Backs(pr) })
		services := slices.DeleteFunc(slices.Clone(offer.Model.Services), func(s core.ServiceSpec) bool { return s.Hidden })
		look := product.LookOf(p, categories[p.Category], visible, services, c.reader())
		properties := []thingProperty{}
		byID := map[string]thingProperty{}
		for _, pr := range visible {
			v := propertyView(look.Property(pr))
			v.Widget, v.Confirm = p.Presentation[pr.ID].Widget, look.Confirm(pr)
			properties, byID[pr.ID] = append(properties, v), v
		}
		view := deviceBody{
			ID: dev.ID, Name: name, Status: string(dev.Status), Online: dev.Online, LastSeenAt: utc(dev.LastSeenAt),
			BindingRole: string(a.Role),
			Product:     productSummary{ID: p.ID, Name: p.Name, Category: p.Category, Capabilities: capabilities},
			VoiceLock:   cmp.Or(locks[dev.ID], lockOff), DeviceKey: nullable(dev.DeviceKey), SerialNumber: nullable(dev.SerialNumber),
			FirmwareVersion: nullable(dev.FirmwareVersion), BoardType: nullable(dev.BoardType),
			ActivatedAt: utc(dev.ActivatedAt), CreatedAt: dev.CreatedAt.UTC(),
			ParentID: dev.ParentID, Address: nullable(dev.Address),
			Display: displayBody{Module: look.Module, Icon: look.Icon, AccentColor: nullable(look.AccentColor),
				Words: wordsBody{look.Thing, look.Bind, look.Unbind}, Card: []thingProperty{}},
			Values: []latestValue{},
		}
		if agent := agents[dev.ID]; agent != nil {
			avatar, err := d.address(ctx, agent.AvatarURL)
			if err != nil {
				return nil, err
			}
			view.Agent = &agentSummary{ID: agent.ID, Name: agent.Name, AvatarURL: avatar}
		}
		for _, id := range look.Card {
			view.Display.Card = append(view.Display.Card, byID[id])
			if v, ok := latest[dev.ID][id]; ok && measuredDuring(a, v.Received) {
				view.Values = append(view.Values, latestValue{Property: id, Value: jsontext.Value(v.Value),
					At: v.At.UTC(), Quality: quality(v.Quality)})
			}
		}
		worst := alarms[dev.ID]
		for _, child := range children {
			if *child.ParentID == dev.ID {
				view.ChildCount++
				for s, n := range alarms[child.ID] {
					if worst == nil {
						worst = map[int]int{}
					}
					worst[s] += n
				}
			}
		}
		top := -1
		for s, n := range worst {
			view.ActiveAlarms += n
			top = max(top, s)
		}
		if top >= 0 {
			view.AlarmSeverity = &severities[top]
		}
		sections := []sectionBody{}
		for _, s := range look.Sections {
			sections = append(sections, sectionBody{Title: s.Title, Properties: s.Properties, Services: s.Services, Trend: s.Trend})
			if s.Properties == nil {
				sections[len(sections)-1].Properties = []string{}
			}
			if s.Services == nil {
				sections[len(sections)-1].Services = []string{}
			}
		}
		out[i] = shownDevice{deviceBody: view, properties: properties, sections: sections}
	}
	return out, nil
}

// ownCategories are the categories of the tenant that the products of these
// devices are of, by key.
func ownCategories(ctx context.Context, db *ent.Client, devices []*ent.Device) (map[string]*ent.CustomCategory, error) {
	var keys []string
	for _, d := range devices {
		if _, ok := category.Lookup(d.Edges.Product.Category); !ok {
			keys = append(keys, d.Edges.Product.Category)
		}
	}
	out := map[string]*ent.CustomCategory{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := db.CustomCategory.Query().Where(customcategory.KeyIn(keys...)).All(ctx)
	for _, r := range rows {
		out[r.Key] = r
	}
	return out, err
}

// measuredDuring reports whether the server received a value during an access:
// what it got before belongs to whoever had the device then. The device's own
// time of it says nothing about that.
func measuredDuring(a device.Access, received time.Time) bool {
	return !received.Before(a.Since)
}

// activeAlarms counts the alarms going on that the caller may see, by device and
// place of the severity.
func activeAlarms(ctx context.Context, db *ent.Client, reach []device.Access) (map[uuid.UUID]map[int]int, error) {
	out := map[uuid.UUID]map[int]int{}
	for _, visible := range visibleTo(reach) {
		var rows []struct {
			DeviceID uuid.UUID `json:"device_id"`
			Severity string    `json:"severity"`
			Count    int       `json:"count"`
		}
		err := db.Alarm.Query().Where(visible, alarm.Active(true)).
			GroupBy(alarm.FieldDeviceID, alarm.FieldSeverity).Aggregate(ent.Count()).Scan(ctx, &rows)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if out[r.DeviceID] == nil {
				out[r.DeviceID] = map[int]int{}
			}
			out[r.DeviceID][slices.Index(severities, r.Severity)] += r.Count
		}
	}
	return out, nil
}

func (d *Deps) deviceDetail(c *UserCall, a device.Access) (deviceDetail, error) {
	views, err := d.deviceViews(c, []device.Access{a})
	if err != nil {
		return deviceDetail{}, err
	}
	v := views[0]
	v.Display.Sections = v.sections
	return deviceDetail{deviceBody: v.deviceBody, Properties: v.properties}, nil
}
