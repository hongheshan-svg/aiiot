package dtu

// The protocol_config of products and devices, specified in
// docs/protocol-dtu.md. A gateway's holds the settings of its link, a meter's its
// point table.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/modbus"
)

const (
	maxPoints   = 1000
	maxGroups   = 32
	maxPointID  = 128
	minInterval = 500 * time.Millisecond
	maxInterval = 24 * time.Hour
)

// duration is a time.Duration written like "500ms".
type duration time.Duration

func (d *duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New(`a duration is a string such as "500ms"`)
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("%q is not a duration such as 500ms", s)
	}
	*d = duration(v)
	return nil
}

type linkJSON struct {
	ResponseTimeout *duration `json:"response_timeout"`
	Retries         *int      `json:"retries"`
	QuietTime       *duration `json:"quiet_time"`
	RequestGap      *duration `json:"request_gap"`
	BackoffInitial  *duration `json:"backoff_initial"`
	BackoffMax      *duration `json:"backoff_max"`
}

// linkSettings are how a bus is polled.
type linkSettings struct {
	responseTimeout, quietTime, requestGap time.Duration
	backoffInitial, backoffMax             time.Duration
	retries                                int
}

// The defaults suit a mobile network, whose delay varies by seconds.
var defaultLink = linkSettings{
	responseTimeout: 2 * time.Second, retries: 1, quietTime: time.Second, requestGap: 50 * time.Millisecond,
	backoffInitial: 5 * time.Second, backoffMax: time.Minute,
}

// apply overrides the settings that l has.
func (l *linkJSON) apply(s linkSettings) (linkSettings, error) {
	if l == nil {
		return s, nil
	}
	for _, f := range []struct {
		name     string
		in       *duration
		out      *time.Duration
		min, max time.Duration
	}{
		{"response_timeout", l.ResponseTimeout, &s.responseTimeout, 50 * time.Millisecond, 30 * time.Second},
		{"quiet_time", l.QuietTime, &s.quietTime, 10 * time.Millisecond, 30 * time.Second},
		{"request_gap", l.RequestGap, &s.requestGap, 0, 5 * time.Second},
		{"backoff_initial", l.BackoffInitial, &s.backoffInitial, 100 * time.Millisecond, time.Hour},
		{"backoff_max", l.BackoffMax, &s.backoffMax, 100 * time.Millisecond, time.Hour},
	} {
		if f.in == nil {
			continue
		}
		v := time.Duration(*f.in)
		if v < f.min || v > f.max {
			return s, fmt.Errorf("link.%s: %s is not between %s and %s", f.name, v, f.min, f.max)
		}
		*f.out = v
	}
	if l.Retries != nil {
		if *l.Retries < 0 || *l.Retries > 5 {
			return s, fmt.Errorf("link.retries: %d is not between 0 and 5", *l.Retries)
		}
		s.retries = *l.Retries
	}
	s.backoffMax = max(s.backoffMax, s.backoffInitial)
	return s, nil
}

type pointJSON struct {
	ID            string   `json:"id"`
	Function      int      `json:"function"`
	Address       *int     `json:"address"`
	Type          string   `json:"type"`
	ByteOrder     string   `json:"byte_order"`
	WordOrder     string   `json:"word_order"`
	Scale         *float64 `json:"scale"`
	Offset        float64  `json:"offset"`
	Bit           *int     `json:"bit"`
	Access        string   `json:"access"`
	WriteFunction int      `json:"write_function"`
	Min           *float64 `json:"min"`
	Max           *float64 `json:"max"`
}

type groupJSON struct {
	Name     string   `json:"name"`
	Interval duration `json:"interval"`
	Points   []string `json:"points"`
}

type configJSON struct {
	Link         *linkJSON   `json:"link"`
	Points       []pointJSON `json:"points"`
	PollGroups   []groupJSON `json:"poll_groups"`
	MaxGap       int         `json:"max_gap"`
	MaxRegisters int         `json:"max_registers"`
}

type point struct {
	id       string
	span     modbus.Span
	format   modbus.Format
	writable bool
	write    modbus.Function
	min, max *float64
}

type group struct {
	interval time.Duration
	// blocks are the requests that read the group; the members of a block index
	// into points.
	points []*point
	blocks []modbus.Block
}

// table is a parsed product configuration.
type table struct {
	link   *linkJSON
	points []*point
	byID   map[string]*point
	groups []group // the shortest interval first
}

func decode(raw json.RawMessage) (configJSON, error) {
	var c configJSON
	if len(bytes.TrimSpace(raw)) == 0 {
		return c, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, errors.New(strings.TrimPrefix(err.Error(), "json: "))
	}
	if _, err := d.Token(); err != io.EOF {
		return c, errors.New("more than one JSON value")
	}
	return c, nil
}

// parseProduct checks the configuration of a product and prepares its requests.
func parseProduct(raw json.RawMessage) (*table, error) {
	c, err := decode(raw)
	if err != nil {
		return nil, err
	}
	t := &table{link: c.Link, byID: map[string]*point{}}
	if _, err := c.Link.apply(defaultLink); err != nil {
		return nil, err
	}
	switch {
	case c.Link != nil && (c.Points != nil || c.PollGroups != nil):
		return nil, errors.New("link belongs to a gateway's product, points and poll_groups to a meter's: not both")
	case len(c.Points) > maxPoints:
		return nil, fmt.Errorf("points: more than %d", maxPoints)
	case len(c.PollGroups) > maxGroups:
		return nil, fmt.Errorf("poll_groups: more than %d", maxGroups)
	case c.MaxGap < 0 || c.MaxGap > modbus.MaxReadRegisters:
		return nil, fmt.Errorf("max_gap: %d is not between 0 and %d", c.MaxGap, modbus.MaxReadRegisters)
	case c.MaxRegisters < 0 || c.MaxRegisters > modbus.MaxReadRegisters:
		return nil, fmt.Errorf("max_registers: %d is not between 1 and %d", c.MaxRegisters, modbus.MaxReadRegisters)
	}
	for i, in := range c.Points {
		p, err := parsePoint(in)
		if err == nil && t.byID[p.id] != nil {
			err = errors.New("the id is used twice")
		}
		if err == nil && c.MaxRegisters > 0 && int(p.span.Quantity) > c.MaxRegisters {
			err = fmt.Errorf("it is longer than max_registers %d", c.MaxRegisters)
		}
		if err != nil {
			return nil, fmt.Errorf("points[%d] %q: %w", i, in.ID, err)
		}
		t.points, t.byID[p.id] = append(t.points, p), p
	}
	names := map[string]bool{}
	for i, in := range c.PollGroups {
		fail := func(format string, a ...any) (*table, error) {
			return nil, fmt.Errorf("poll_groups[%d] %q: "+format, append([]any{i, in.Name}, a...)...)
		}
		g := group{interval: time.Duration(in.Interval)}
		switch {
		case in.Name == "" || names[in.Name]:
			return fail("needs a name of its own")
		case g.interval < minInterval || g.interval > maxInterval:
			return fail("interval %s is not between %s and %s", g.interval, minInterval, maxInterval)
		case len(in.Points) == 0:
			return fail("has no points")
		}
		names[in.Name] = true
		var spans []modbus.Span
		for _, id := range in.Points {
			p := t.byID[id]
			if p == nil {
				return fail("there is no point %q", id)
			}
			g.points = append(g.points, p)
			spans = append(spans, p.span)
		}
		g.blocks = modbus.Plan(spans, modbus.Limits{MaxGap: c.MaxGap, MaxRegisters: c.MaxRegisters})
		t.groups = append(t.groups, g)
	}
	slices.SortStableFunc(t.groups, func(a, b group) int { return int(a.interval - b.interval) })
	return t, nil
}

func parsePoint(in pointJSON) (*point, error) {
	if in.ID == "" || len(in.ID) > maxPointID || !printable(in.ID) || strings.Contains(in.ID, "=") {
		return nil, fmt.Errorf("id: 1 to %d printable ASCII characters without '='", maxPointID)
	}
	f := modbus.Function(in.Function)
	if !f.IsRead() {
		return nil, fmt.Errorf("function: %d is not 1, 2, 3 or 4", in.Function)
	}
	typ := modbus.Type(in.Type)
	words := typ.Words()
	if words == 0 {
		return nil, fmt.Errorf("type: unknown %q", in.Type)
	}
	if in.Address == nil || *in.Address < 0 || *in.Address+words > 0x10000 {
		return nil, errors.New("address: required, from 0 to 65535, with room for the value")
	}
	p := &point{
		id:     in.ID,
		span:   modbus.Span{Function: f, Address: uint16(*in.Address), Quantity: uint16(words)},
		format: modbus.Format{Type: typ, ByteOrder: modbus.Order(in.ByteOrder), WordOrder: modbus.Order(in.WordOrder), Offset: in.Offset},
		min:    in.Min, max: in.Max,
	}
	for name, o := range map[string]string{"byte_order": in.ByteOrder, "word_order": in.WordOrder} {
		if o != "" && o != string(modbus.Big) && o != string(modbus.Little) {
			return nil, fmt.Errorf(`%s: %q is not "big" or "little"`, name, o)
		}
	}
	if in.Scale != nil {
		if *in.Scale == 0 || math.IsInf(*in.Scale, 0) {
			return nil, errors.New("scale: must not be 0")
		}
		p.format.Scale = *in.Scale
	}
	numberOnly := in.Scale != nil || in.Offset != 0 || in.Min != nil || in.Max != nil
	switch {
	case f.Bits() && (typ != modbus.Bool || in.Bit != nil || in.ByteOrder != "" || in.WordOrder != "" || numberOnly):
		return nil, fmt.Errorf("function %d reads single bits: type bool, without bit, orders, scale, offset or limits", f)
	case !f.Bits() && typ == modbus.Bool:
		if in.Bit == nil || *in.Bit < 0 || *in.Bit > 15 {
			return nil, errors.New("bit: a bool in a register needs one, from 0 to 15")
		}
		if numberOnly {
			return nil, errors.New("a bool takes no scale, offset or limits")
		}
		p.format.Bit = *in.Bit
	case in.Bit != nil:
		return nil, errors.New("bit: only for a bool")
	}
	switch in.Access {
	case "", "r":
		if in.WriteFunction != 0 || in.Min != nil || in.Max != nil {
			return nil, errors.New(`write_function, min and max need access "rw"`)
		}
		return p, nil
	case "rw":
		p.writable = true
	default:
		return nil, fmt.Errorf(`access: %q is not "r" or "rw"`, in.Access)
	}
	p.write = modbus.Function(in.WriteFunction)
	switch f {
	case modbus.ReadCoils:
		if p.write == 0 {
			p.write = modbus.WriteSingleCoil
		}
		if p.write != modbus.WriteSingleCoil && p.write != modbus.WriteMultipleCoils {
			return nil, fmt.Errorf("write_function: a coil is written with 5 or 15, not %d", p.write)
		}
	case modbus.ReadHoldingRegisters:
		if p.write == 0 {
			p.write = modbus.WriteSingleRegister
			if words > 1 {
				p.write = modbus.WriteMultipleRegisters
			}
		}
		if p.write != modbus.WriteMultipleRegisters && !(p.write == modbus.WriteSingleRegister && words == 1) {
			return nil, fmt.Errorf("write_function: %d registers are not written with %d", words, p.write)
		}
	default:
		return nil, fmt.Errorf(`access: function %d is read-only, so access must be "r"`, f)
	}
	if p.min != nil && p.max != nil && *p.min > *p.max {
		return nil, errors.New("min is greater than max")
	}
	return p, nil
}

// ValidateProductConfig implements protocol.ConfigValidator.
func (a *adapter) ValidateProductConfig(config json.RawMessage) error {
	_, err := parseProduct(config)
	return err
}

// ValidateDeviceConfig implements protocol.ConfigValidator. A device may only
// change the link settings of its gateway product: a meter's table is its
// product's, and its bus address is the device's address.
func (a *adapter) ValidateDeviceConfig(product, device json.RawMessage) error {
	t, err := parseProduct(product)
	if err != nil {
		return fmt.Errorf("the product's configuration: %w", err)
	}
	c, err := decode(device)
	if err != nil {
		return err
	}
	switch {
	case c.Points != nil || c.PollGroups != nil || c.MaxGap != 0 || c.MaxRegisters != 0:
		return errors.New("a device can only override link; the point table belongs to the product")
	case c.Link != nil && len(t.points) > 0:
		return errors.New("link: settings of the gateway, not of a meter")
	}
	_, err = linkOf(t, c.Link)
	return err
}

// ValidateProductModel implements protocol.ModelValidator: every point is a
// property of the thing model, of a type that can hold what the point reads, and
// a writable point's property is writable.
func (a *adapter) ValidateProductModel(config json.RawMessage, model core.ThingModel) error {
	t, err := parseProduct(config)
	if err != nil {
		return err
	}
	for i, p := range t.points {
		property, ok := model.Property(p.id)
		if !ok {
			return fmt.Errorf("points[%d] %q: the thing model has no property %q", i, p.id, p.id)
		}
		if !slices.Contains(p.propertyTypes(), property.Type) {
			return fmt.Errorf("points[%d] %q: it reads a value for a property of type %s, not %s",
				i, p.id, typeNames(p.propertyTypes()), property.Type)
		}
		if p.writable && property.Access != core.AccessReadWrite {
			return fmt.Errorf(`points[%d] %q: the point is writable, so the property needs access "rw"`, i, p.id)
		}
	}
	return nil
}

// propertyTypes are the types of property that can hold the value of a point. A
// whole number also serves as an int or as the value of an enum, such as a mode
// register.
func (p *point) propertyTypes() []core.PropertyType {
	whole := func(v float64) bool { return v == math.Trunc(v) }
	switch {
	case p.format.Type == modbus.Bool:
		return []core.PropertyType{core.TypeBool}
	case p.format.Type == modbus.Float32 || p.format.Type == modbus.Float64 ||
		!whole(p.format.Scale) || !whole(p.format.Offset):
		return []core.PropertyType{core.TypeFloat}
	}
	return []core.PropertyType{core.TypeFloat, core.TypeInt, core.TypeEnum}
}

func typeNames(types []core.PropertyType) string {
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = string(t)
	}
	return strings.Join(names, " or ")
}

// ValidateAddress implements protocol.AddressValidator: the address of a meter
// is its Modbus unit.
func (a *adapter) ValidateAddress(address string) error {
	_, err := parseUnit(address)
	return err
}

// parseUnit reads the address of a meter.
func parseUnit(address string) (uint8, error) {
	unit, err := strconv.ParseUint(address, 10, 8)
	if err != nil || unit < minUnit || unit > maxUnit || strconv.FormatUint(unit, 10) != address {
		return 0, fmt.Errorf("%q is not a Modbus unit from %d to %d", address, minUnit, maxUnit)
	}
	return uint8(unit), nil
}

// linkOf is the settings of a gateway: the defaults, its product's and its own.
func linkOf(product *table, device *linkJSON) (linkSettings, error) {
	s, err := product.link.apply(defaultLink)
	if err != nil {
		return s, err
	}
	return device.apply(s)
}
