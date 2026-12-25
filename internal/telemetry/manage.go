package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarmrule"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/telemetrystate"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
)

// LatestValue is the latest value of a property.
type LatestValue struct {
	Property string          `json:"property"`
	Value    json.RawMessage `json:"value"`
	At       time.Time       `json:"at"`
	Quality  core.Quality    `json:"quality,omitempty"`
	// Received is when the server got it.
	Received time.Time `json:"-"`
}

// Latest returns the latest values that the capability has recorded for a
// device, by property id.
func Latest(ctx context.Context, s *store.Store, device uuid.UUID) ([]LatestValue, error) {
	c := s.Client(ctx)
	state, err := c.TelemetryState.Query().Where(telemetrystate.DeviceID(device)).Only(ctx)
	if ent.IsNotFound(err) {
		return []LatestValue{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("telemetry: latest values: %w", err)
	}
	shadow, err := c.DeviceShadow.Query().Where(deviceshadow.DeviceID(device)).Only(ctx)
	if ent.IsNotFound(err) {
		return []LatestValue{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("telemetry: latest values: %w", err)
	}
	out := []LatestValue{}
	for id, p := range state.Properties {
		if v, ok := shadow.Reported[id]; ok {
			out = append(out, LatestValue{Property: id, Value: compact(v), At: time.UnixMilli(p.AtMs).UTC(), Quality: core.Quality(p.Quality),
				Received: time.UnixMilli(p.ReceivedMs).UTC()})
		}
	}
	slices.SortFunc(out, func(a, b LatestValue) int { return strings.Compare(a.Property, b.Property) })
	return out, nil
}

// LatestOf is Latest for several devices at once. A device without recorded
// values is not in the result.
func LatestOf(ctx context.Context, s *store.Store, devices []uuid.UUID) (map[uuid.UUID]map[string]LatestValue, error) {
	out := map[uuid.UUID]map[string]LatestValue{}
	if len(devices) == 0 {
		return out, nil
	}
	c := s.Client(ctx)
	states, err := c.TelemetryState.Query().Where(telemetrystate.DeviceIDIn(devices...)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("telemetry: latest values: %w", err)
	}
	shadows, err := c.DeviceShadow.Query().Where(deviceshadow.DeviceIDIn(devices...)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("telemetry: latest values: %w", err)
	}
	reported := map[uuid.UUID]map[string]json.RawMessage{}
	for _, sh := range shadows {
		reported[sh.DeviceID] = sh.Reported
	}
	for _, state := range states {
		values := map[string]LatestValue{}
		for id, p := range state.Properties {
			if v, ok := reported[state.DeviceID][id]; ok {
				values[id] = LatestValue{Property: id, Value: compact(v), At: time.UnixMilli(p.AtMs).UTC(), Quality: core.Quality(p.Quality),
					Received: time.UnixMilli(p.ReceivedMs).UTC()}
			}
		}
		out[state.DeviceID] = values
	}
	return out, nil
}

// Point is one sample of a property's history. Value is a number, a string, or
// nil where there is none.
type Point struct {
	At      time.Time    `json:"at"`
	Value   any          `json:"value"`
	Quality core.Quality `json:"quality,omitempty"`
}

// History returns the newest samples of a property in a range, at most limit of
// them, in the order of time.
func History(ctx context.Context, db tsdb.Store, series tsdb.Series, r tsdb.Range, limit int) ([]Point, error) {
	samples, err := db.Read(ctx, series, r, tsdb.NewestFirst, limit)
	if err != nil {
		return nil, err
	}
	slices.Reverse(samples)
	out := make([]Point, len(samples))
	for i, s := range samples {
		out[i] = Point{At: s.At, Quality: s.Quality}
		switch {
		case s.Value != nil:
			out[i].Value = *s.Value
		case s.Text != nil:
			out[i].Value = *s.Text
		}
	}
	return out, nil
}

// Bound narrows the range of a summary so that it covers at most limit samples,
// the newest: with more in the range, the older ones are left out, and truncated
// is set. It starts with a whole interval of width where one is left.
func Bound(ctx context.Context, db tsdb.Store, series tsdb.Series, r tsdb.Range, width time.Duration,
	limit int) (bounded tsdb.Range, truncated bool, err error) {
	// Back from the end, a read at a time, until limit samples are passed.
	older := r
	var oldest time.Time
	for left := limit; left > 0; {
		n := min(left, tsdb.MaxRead)
		samples, err := db.Read(ctx, series, older, tsdb.NewestFirst, n)
		if err != nil || len(samples) < n {
			return r, false, err
		}
		left -= n
		oldest = samples[n-1].At
		older.To = oldest
	}
	more, err := db.Read(ctx, series, older, tsdb.NewestFirst, 1)
	if err != nil || len(more) == 0 {
		return r, false, err
	}
	// Intervals start at multiples of the width since the Unix epoch.
	cut, w := oldest.UnixMilli(), width.Milliseconds()
	start := cut - ((cut%w)+w)%w
	if start < cut {
		start += w
	}
	if !time.UnixMilli(start).Before(r.To) {
		start = cut
	}
	r.From = time.UnixMilli(start).UTC()
	return r, true, nil
}

// Interval summarises a property over one interval of time. The numbers are nil
// when Count is zero.
type Interval struct {
	Start time.Time `json:"start"`
	Count int       `json:"count"`
	Bad   int       `json:"bad"`
	Min   *float64  `json:"min"`
	Max   *float64  `json:"max"`
	Avg   *float64  `json:"avg"`
	First *float64  `json:"first"`
	Last  *float64  `json:"last"`
}

// Summary summarises a range of a property in intervals of width; see
// tsdb.Store.Buckets. A zero end of the range is now.
func Summary(ctx context.Context, db tsdb.Store, series tsdb.Series, r tsdb.Range, width time.Duration) ([]Interval, error) {
	if r.To.IsZero() {
		r.To = time.Now()
	}
	buckets, err := db.Buckets(ctx, series, r, width)
	if err != nil {
		return nil, err
	}
	out := make([]Interval, len(buckets))
	for i, b := range buckets {
		out[i] = Interval{Start: b.Start, Count: b.Count, Bad: b.Bad}
		if b.Count > 0 {
			avg := b.Sum / float64(b.Count)
			out[i].Min, out[i].Max, out[i].Avg, out[i].First, out[i].Last = &b.Min, &b.Max, &avg, &b.First, &b.Last
		}
	}
	return out, nil
}

// ErrInvalidRule reports a rule that cannot work.
var ErrInvalidRule = errors.New("telemetry: invalid alarm rule")

// RuleError says which value of a rule is refused and why. It matches
// ErrInvalidRule.
type RuleError struct {
	// Field is the name in the API and Reason the code of a FieldError of it.
	Field, Reason string
	text          string
}

func (e *RuleError) Error() string { return ErrInvalidRule.Error() + ": " + e.text }

// Unwrap makes errors.Is find ErrInvalidRule.
func (e *RuleError) Unwrap() error { return ErrInvalidRule }

func invalidRule(field, reason, format string, a ...any) error {
	return &RuleError{field, reason, fmt.Sprintf(format, a...)}
}

// comparisons maps the signs to the stored names.
var comparisons = []struct {
	sign string
	name alarmrule.Comparison
}{
	{">", alarmrule.ComparisonGt}, {">=", alarmrule.ComparisonGte},
	{"<", alarmrule.ComparisonLt}, {"<=", alarmrule.ComparisonLte},
}

// Sign returns the sign of a stored comparison, such as ">=".
func Sign(c alarmrule.Comparison) string {
	for _, x := range comparisons {
		if x.name == c {
			return x.sign
		}
	}
	return string(c)
}

// Rule is what CreateRule takes.
type Rule struct {
	ProductID uuid.UUID
	// DeviceID, if set, narrows the rule to one device of the product.
	DeviceID *uuid.UUID
	Property string
	// Comparison is ">", ">=", "<" or "<=".
	Comparison string
	Threshold  float64
	// ClearThreshold is where the alarm ends again: at most Threshold for ">"
	// and ">=", at least it for "<" and "<=". Nil means Threshold.
	ClearThreshold *float64
	// Severity is "info", "warning" or "critical"; empty means warning.
	Severity string
	Disabled bool
}

// condition is the part of a rule that can be changed.
type condition struct {
	comparison       alarmrule.Comparison
	threshold, clear float64
	severity         alarmrule.Severity
}

func checkCondition(sign string, threshold float64, clearThreshold *float64, severity string) (condition, error) {
	out := condition{threshold: threshold, clear: threshold}
	for _, x := range comparisons {
		if x.sign == sign {
			out.comparison = x.name
		}
	}
	if out.comparison == "" {
		return out, invalidRule("comparison", "not_allowed", "%q is not one of >, >=, <, <=", sign)
	}
	if clearThreshold != nil {
		out.clear = *clearThreshold
	}
	for _, f := range []struct {
		name  string
		value float64
	}{{"threshold", threshold}, {"clear_threshold", out.clear}} {
		if math.IsNaN(f.value) || math.IsInf(f.value, 0) {
			return out, invalidRule(f.name, "out_of_range", "a threshold must be a finite number")
		}
	}
	high := out.comparison == alarmrule.ComparisonGt || out.comparison == alarmrule.ComparisonGte
	if high && out.clear > threshold || !high && out.clear < threshold {
		return out, invalidRule("clear_threshold", "out_of_range",
			"the clear threshold %v is on the wrong side of %v", out.clear, threshold)
	}
	if severity == "" {
		severity = string(alarmrule.SeverityWarning)
	}
	out.severity = alarmrule.Severity(severity)
	if err := alarmrule.SeverityValidator(out.severity); err != nil {
		return out, invalidRule("severity", "not_allowed", "severity %q is not info, warning or critical", severity)
	}
	return out, nil
}

// CreateRule checks a rule against the thing model of its product and stores it.
func CreateRule(ctx context.Context, s *store.Store, in Rule) (*ent.AlarmRule, error) {
	cond, err := checkCondition(in.Comparison, in.Threshold, in.ClearThreshold, in.Severity)
	if err != nil {
		return nil, err
	}

	c := s.Client(ctx)
	p, err := c.Product.Get(ctx, in.ProductID)
	if err != nil {
		return nil, fmt.Errorf("telemetry: find the product: %w", err)
	}
	model, err := core.ParseThingModel(p.ThingModel)
	if err != nil {
		return nil, err
	}
	prop, ok := model.Property(in.Property)
	if !ok {
		return nil, invalidRule("property", "unknown", "the product has no property %q", in.Property)
	}
	if prop.Type != core.TypeInt && prop.Type != core.TypeFloat && prop.Type != core.TypeBool {
		return nil, invalidRule("property", "not_allowed", "property %q is not a number", in.Property)
	}
	if in.DeviceID != nil {
		d, err := c.Device.Get(ctx, *in.DeviceID)
		if err != nil {
			return nil, fmt.Errorf("telemetry: find the device: %w", err)
		}
		if d.ProductID != p.ID {
			return nil, invalidRule("device_id", "not_allowed", "the device is of another product")
		}
	}
	return c.AlarmRule.Create().SetProductID(p.ID).SetNillableDeviceID(in.DeviceID).SetProperty(in.Property).
		SetComparison(cond.comparison).SetThreshold(cond.threshold).SetClearThreshold(cond.clear).
		SetSeverity(cond.severity).SetEnabled(!in.Disabled).Save(ctx)
}

// RuleChange is what can be changed about a rule; nil leaves it. A rule keeps
// its product, device and property.
type RuleChange struct {
	Comparison                *string
	Threshold, ClearThreshold *float64
	Severity                  *string
	Enabled                   *bool
}

// UpdateRule changes a rule. A clear threshold that is left stays as it is,
// unless it was equal to the threshold, which it then follows. Sessions see the
// change within the age of their cache; an active alarm keeps its severity and
// ends by the new condition. A rule that does not exist is an ent.NotFoundError.
func UpdateRule(ctx context.Context, s *store.Store, id uuid.UUID, in RuleChange) (out *ent.AlarmRule, err error) {
	err = s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		r, err := c.AlarmRule.Query().Where(alarmrule.ID(id)).Only(ctx)
		if err != nil {
			return err
		}
		sign, threshold, severity := Sign(r.Comparison), r.Threshold, string(r.Severity)
		if in.Comparison != nil {
			sign = *in.Comparison
		}
		if in.Threshold != nil {
			threshold = *in.Threshold
		}
		if in.Severity != nil {
			if *in.Severity == "" {
				return invalidRule("severity", "not_allowed", "severity is info, warning or critical")
			}
			severity = *in.Severity
		}
		clearThreshold := in.ClearThreshold
		if clearThreshold == nil && r.ClearThreshold != r.Threshold {
			clearThreshold = &r.ClearThreshold
		}
		cond, err := checkCondition(sign, threshold, clearThreshold, severity)
		if err != nil {
			return err
		}
		u := c.AlarmRule.UpdateOneID(id).SetComparison(cond.comparison).SetThreshold(cond.threshold).
			SetClearThreshold(cond.clear).SetSeverity(cond.severity)
		if in.Enabled != nil {
			u.SetEnabled(*in.Enabled)
		}
		out, err = u.Save(ctx)
		return err
	})
	return out, err
}

// Rules returns up to limit rules with ids after after, in order of id.
func Rules(ctx context.Context, s *store.Store, after uuid.UUID, limit int) ([]*ent.AlarmRule, error) {
	return s.Client(ctx).AlarmRule.Query().Where(alarmrule.IDGT(after)).
		Order(ent.Asc(alarmrule.FieldID)).Limit(limit).All(ctx)
}

// DeleteRule removes a rule. Its alarms stay as history; those still active are
// cleared, since nothing would ever do it. also runs in the transaction of the
// deletion, for what must be stored with it. Do not call it inside a
// transaction, which could not be repeated.
func DeleteRule(ctx context.Context, s *store.Store, id uuid.UUID, also ...func(context.Context) error) error {
	var err error
	for range applyAttempts {
		err = s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
			err := c.Alarm.Update().Where(alarm.RuleID(id), alarm.Active(true)).
				SetActive(false).SetClearedAt(time.Now().UTC().Truncate(time.Millisecond)).Exec(ctx)
			if err != nil {
				return err
			}
			if err := c.Alarm.Update().Where(alarm.RuleID(id)).ClearRuleID().Exec(ctx); err != nil {
				return err
			}
			if err := c.AlarmRule.DeleteOneID(id).Exec(ctx); err != nil {
				return err
			}
			for _, f := range also {
				if err := f(ctx); err != nil {
					return err
				}
			}
			return nil
		})
		// A session may have raised an alarm in between.
		if !store.IsBadReference(err) {
			break
		}
	}
	return err
}

// AlarmFilter narrows a list of alarms; nil and zero fields take everything.
type AlarmFilter struct {
	Active, Acknowledged *bool
	Severity             string
	Device, Product      uuid.UUID
	// Categories keeps the alarms of devices whose product is of one of them.
	Categories []string
}

func (f AlarmFilter) predicates() []predicate.Alarm {
	var out []predicate.Alarm
	if f.Active != nil {
		out = append(out, alarm.Active(*f.Active))
	}
	if f.Acknowledged != nil {
		if *f.Acknowledged {
			out = append(out, alarm.AcknowledgedAtNotNil())
		} else {
			out = append(out, alarm.AcknowledgedAtIsNil())
		}
	}
	if f.Severity != "" {
		out = append(out, alarm.SeverityEQ(alarm.Severity(f.Severity)))
	}
	if f.Device != uuid.Nil {
		out = append(out, alarm.DeviceID(f.Device))
	}
	if f.Product != uuid.Nil {
		out = append(out, alarm.HasDeviceWith(device.ProductID(f.Product)))
	}
	if len(f.Categories) > 0 {
		out = append(out, alarm.HasDeviceWith(device.HasProductWith(product.CategoryIn(f.Categories...))))
	}
	return out
}

// FindAlarms returns up to limit alarms that pass the filter, newest first, with
// ids before before unless that is zero.
func FindAlarms(ctx context.Context, s *store.Store, f AlarmFilter, before uuid.UUID, limit int) ([]*ent.Alarm, error) {
	q := s.Client(ctx).Alarm.Query().Where(f.predicates()...).Order(ent.Desc(alarm.FieldID)).Limit(limit)
	if before != uuid.Nil {
		q.Where(alarm.IDLT(before))
	}
	return q.All(ctx)
}

// CountAlarms counts the alarms that pass the filter.
func CountAlarms(ctx context.Context, s *store.Store, f AlarmFilter) (int, error) {
	return s.Client(ctx).Alarm.Query().Where(f.predicates()...).Count(ctx)
}

// Alarms returns up to limit alarms, newest first, with ids before before
// unless that is zero.
func Alarms(ctx context.Context, s *store.Store, activeOnly bool, before uuid.UUID, limit int) ([]*ent.Alarm, error) {
	var f AlarmFilter
	if activeOnly {
		f.Active = &activeOnly
	}
	return FindAlarms(ctx, s, f, before, limit)
}

// Acknowledge records that somebody has seen an alarm, active or not. The first
// acknowledgement stays.
func Acknowledge(ctx context.Context, s *store.Store, id uuid.UUID, by string) (*ent.Alarm, error) {
	c := s.Client(ctx)
	err := c.Alarm.Update().Where(alarm.ID(id), alarm.AcknowledgedAtIsNil()).
		SetAcknowledgedAt(time.Now().UTC().Truncate(time.Millisecond)).SetAcknowledgedBy(by).Exec(ctx)
	if err != nil {
		return nil, err
	}
	return c.Alarm.Get(ctx, id)
}
