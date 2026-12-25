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
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/telemetrystate"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
)

// LatestValue is the latest value of a property.
type LatestValue struct {
	Property string          `json:"property"`
	Value    json.RawMessage `json:"value"`
	At       time.Time       `json:"at"`
	Quality  core.Quality    `json:"quality,omitempty"`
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
			out = append(out, LatestValue{Property: id, Value: compact(v), At: time.UnixMilli(p.AtMs).UTC(), Quality: core.Quality(p.Quality)})
		}
	}
	slices.SortFunc(out, func(a, b LatestValue) int { return strings.Compare(a.Property, b.Property) })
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

// CreateRule checks a rule against the thing model of its product and stores it.
func CreateRule(ctx context.Context, s *store.Store, in Rule) (*ent.AlarmRule, error) {
	invalid := func(format string, a ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrInvalidRule}, a...)...)
	}
	var comparison alarmrule.Comparison
	for _, x := range comparisons {
		if x.sign == in.Comparison {
			comparison = x.name
		}
	}
	if comparison == "" {
		return nil, invalid("%q is not one of >, >=, <, <=", in.Comparison)
	}
	clear := in.Threshold
	if in.ClearThreshold != nil {
		clear = *in.ClearThreshold
	}
	for _, f := range []float64{in.Threshold, clear} {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, invalid("a threshold must be a finite number")
		}
	}
	high := comparison == alarmrule.ComparisonGt || comparison == alarmrule.ComparisonGte
	if high && clear > in.Threshold || !high && clear < in.Threshold {
		return nil, invalid("the clear threshold %v is on the wrong side of %v", clear, in.Threshold)
	}
	if in.Severity == "" {
		in.Severity = string(alarmrule.SeverityWarning)
	}
	if err := alarmrule.SeverityValidator(alarmrule.Severity(in.Severity)); err != nil {
		return nil, invalid("severity %q is not info, warning or critical", in.Severity)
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
		return nil, invalid("the product has no property %q", in.Property)
	}
	if prop.Type != core.TypeInt && prop.Type != core.TypeFloat && prop.Type != core.TypeBool {
		return nil, invalid("property %q is not a number", in.Property)
	}
	if in.DeviceID != nil {
		d, err := c.Device.Get(ctx, *in.DeviceID)
		if err != nil {
			return nil, fmt.Errorf("telemetry: find the device: %w", err)
		}
		if d.ProductID != p.ID {
			return nil, invalid("the device is of another product")
		}
	}
	return c.AlarmRule.Create().SetProductID(p.ID).SetNillableDeviceID(in.DeviceID).SetProperty(in.Property).
		SetComparison(comparison).SetThreshold(in.Threshold).SetClearThreshold(clear).
		SetSeverity(alarmrule.Severity(in.Severity)).SetEnabled(!in.Disabled).Save(ctx)
}

// Rules returns up to limit rules with ids after after, in order of id.
func Rules(ctx context.Context, s *store.Store, after uuid.UUID, limit int) ([]*ent.AlarmRule, error) {
	return s.Client(ctx).AlarmRule.Query().Where(alarmrule.IDGT(after)).
		Order(ent.Asc(alarmrule.FieldID)).Limit(limit).All(ctx)
}

// DeleteRule removes a rule. Its alarms stay as history; those still active are
// cleared, since nothing would ever do it.
func DeleteRule(ctx context.Context, s *store.Store, id uuid.UUID) error {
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
			return c.AlarmRule.DeleteOneID(id).Exec(ctx)
		})
		// A session may have raised an alarm in between.
		if !store.IsBadReference(err) {
			break
		}
	}
	return err
}

// Alarms returns up to limit alarms, newest first, with ids before before
// unless that is zero.
func Alarms(ctx context.Context, s *store.Store, activeOnly bool, before uuid.UUID, limit int) ([]*ent.Alarm, error) {
	q := s.Client(ctx).Alarm.Query().Order(ent.Desc(alarm.FieldID)).Limit(limit)
	if activeOnly {
		q.Where(alarm.Active(true))
	}
	if before != uuid.Nil {
		q.Where(alarm.IDLT(before))
	}
	return q.All(ctx)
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
