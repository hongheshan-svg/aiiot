package main

// Commands for what the telemetry capability records.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	telemetrycap "github.com/hongheshan-svg/aiiot/internal/capability/telemetry"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

func (o *operator) openTSDB(ctx context.Context) (tsdb.Store, error) {
	log := slog.New(slog.NewTextHandler(o.errs, &slog.HandlerOptions{Level: slog.LevelWarn}))
	return tsdb.Open(ctx, o.cfg.TSDB, tsdb.Env{
		Env:   driver.Env{NodeID: o.cfg.Node.ID, DataDir: o.cfg.DataDir, Logger: log},
		Store: o.store,
	})
}

// rows prints one line per row, or with --json all of them.
func rows[T any](o *operator, list []T, line func(T) string) error {
	if o.json {
		if list == nil {
			list = []T{}
		}
		return o.print("", list)
	}
	for _, r := range list {
		if _, err := fmt.Fprintln(o.out, line(r)); err != nil {
			return err
		}
	}
	return nil
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z07:00") }

func number(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

func newDeviceDataCmd() *cobra.Command {
	o := &operator{}
	var property, from, to string
	var limit int
	var bucket time.Duration
	var cmd *cobra.Command
	cmd = o.tenantCommand("data <id or key>",
		"Show a device's latest values, or with --property the history of one: the newest --limit samples of the range",
		cobra.ExactArgs(1), func(ctx context.Context, args []string) error {
			var r tsdb.Range
			for _, f := range []struct {
				name, s string
				t       *time.Time
			}{{"from", from, &r.From}, {"to", to, &r.To}} {
				if f.s == "" {
					continue
				}
				t, err := time.Parse(time.RFC3339, f.s)
				if err != nil {
					return fmt.Errorf("--%s: %q is not a time such as 2026-01-31T08:00:00Z", f.name, f.s)
				}
				*f.t = t
			}
			d, err := findDevice(ctx, o.store.Client(ctx), args[0])
			if err != nil {
				return err
			}
			if property == "" {
				if from != "" || to != "" || cmd.Flags().Changed("bucket") || cmd.Flags().Changed("limit") {
					return errors.New("--from, --to, --limit and --bucket need --property")
				}
				latest, err := telemetry.Latest(ctx, o.store, d.ID)
				if err != nil {
					return err
				}
				if len(latest) == 0 {
					fmt.Fprintln(o.errs, "nothing has been recorded for this device")
				}
				return rows(o, latest, func(v telemetry.LatestValue) string {
					return fmt.Sprintf("%s\t%s\t%s\t%s", v.Property, v.Value, stamp(v.At), dash(string(v.Quality)))
				})
			}
			db, err := o.openTSDB(ctx)
			if err != nil {
				return err
			}
			defer db.Close()
			series := tsdb.Series{Device: d.ID, Property: property}
			if cmd.Flags().Changed("bucket") {
				if cmd.Flags().Changed("limit") {
					return errors.New("--limit does not apply to --bucket")
				}
				out, err := telemetry.Summary(ctx, db, series, r, bucket)
				if err != nil {
					return err
				}
				fmt.Fprintln(o.errs, "columns: start, count, bad, min, max, average, first, last")
				return rows(o, out, func(b telemetry.Interval) string {
					if b.Count == 0 {
						return fmt.Sprintf("%s\t0\t%d\t-\t-\t-\t-\t-", stamp(b.Start), b.Bad)
					}
					return fmt.Sprintf("%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s", stamp(b.Start), b.Count, b.Bad,
						number(*b.Min), number(*b.Max), number(*b.Avg), number(*b.First), number(*b.Last))
				})
			}
			points, err := telemetry.History(ctx, db, series, r, limit)
			if err != nil {
				return err
			}
			if len(points) == limit {
				fmt.Fprintf(o.errs, "showing the newest %d samples; there may be older ones\n", limit)
			}
			return rows(o, points, func(p telemetry.Point) string {
				value := "-"
				if p.Value != nil {
					b, _ := json.Marshal(p.Value) // a number or a string
					value = string(b)
				}
				return fmt.Sprintf("%s\t%s\t%s", stamp(p.At), value, dash(string(p.Quality)))
			})
		})
	f := cmd.Flags()
	f.StringVar(&property, "property", "", "property id")
	f.StringVar(&from, "from", "", "start of the range, such as 2026-01-31T08:00:00Z")
	f.StringVar(&to, "to", "", "end of the range, not included")
	f.IntVar(&limit, "limit", 100, "how many samples at most")
	f.DurationVar(&bucket, "bucket", 0, "summarise the range in intervals of this length, such as 15m; needs --from")
	return cmd
}

type ruleRow struct {
	ID        uuid.UUID  `json:"rule_id"`
	Product   uuid.UUID  `json:"product_id"`
	Device    *uuid.UUID `json:"device_id"`
	Property  string     `json:"property"`
	Op        string     `json:"op"`
	Threshold float64    `json:"threshold"`
	Clear     float64    `json:"clear_threshold"`
	Severity  string     `json:"severity"`
	Enabled   bool       `json:"enabled"`
}

func ruleRowOf(r *ent.AlarmRule) ruleRow {
	return ruleRow{ID: r.ID, Product: r.ProductID, Device: r.DeviceID, Property: r.Property,
		Op: telemetry.Sign(r.Comparison), Threshold: r.Threshold, Clear: r.ClearThreshold,
		Severity: string(r.Severity), Enabled: r.Enabled}
}

func idOrDash(id *uuid.UUID) string {
	if id == nil {
		return "-"
	}
	return id.String()
}

func newAlarmRuleCmd() *cobra.Command {
	return group("alarm-rule", "Manage threshold alarm rules", newAlarmRuleCreateCmd(), newAlarmRuleListCmd(), newAlarmRuleDeleteCmd())
}

func newAlarmRuleCreateCmd() *cobra.Command {
	o := &operator{}
	var in telemetry.Rule
	var product, deviceRef string
	var clear float64
	var cmd *cobra.Command
	cmd = o.tenantCommand("create", "Create an alarm rule; prints its id", cobra.NoArgs,
		func(ctx context.Context, _ []string) error {
			c := o.store.Client(ctx)
			p, err := c.Product.Query().Where(entproduct.Key(product)).Only(ctx)
			if ent.IsNotFound(err) {
				return fmt.Errorf("there is no product %q", product)
			}
			if err != nil {
				return fmt.Errorf("find the product: %w", err)
			}
			in.ProductID = p.ID
			if deviceRef != "" {
				d, err := findDevice(ctx, c, deviceRef)
				if err != nil {
					return fmt.Errorf("--device: %w", err)
				}
				in.DeviceID = &d.ID
			}
			if cmd.Flags().Changed("clear") {
				in.ClearThreshold = &clear
			}
			r, err := telemetry.CreateRule(ctx, o.store, in)
			if err != nil {
				return friendly("create the rule", err)
			}
			if !slices.Contains(p.Capabilities, telemetrycap.Name) {
				fmt.Fprintf(o.errs, "note: product %q does not list the capability %q: the rule only applies to its devices behind a gateway whose product does\n",
					p.Key, telemetrycap.Name)
			}
			return o.print(r.ID.String(), ruleRowOf(r))
		})
	f := cmd.Flags()
	f.StringVar(&product, "product", "", "product key")
	f.StringVar(&deviceRef, "device", "", "id or device key, to narrow the rule to one device")
	f.StringVar(&in.Property, "property", "", "property id")
	f.StringVar(&in.Comparison, "op", "", `when to raise: ">", ">=", "<" or "<=" (quote it)`)
	f.Float64Var(&in.Threshold, "threshold", 0, "value to compare with")
	f.Float64Var(&clear, "clear", 0, "the alarm ends when the value is past this; default: the threshold")
	f.StringVar(&in.Severity, "severity", "warning", "info, warning or critical")
	mustSet(cmd, "product", "property", "op", "threshold")
	return cmd
}

func newAlarmRuleListCmd() *cobra.Command {
	o := &operator{}
	return o.tenantCommand("list", "List alarm rules: id, product id, device id, property, condition, clear threshold, severity, enabled",
		cobra.NoArgs, func(ctx context.Context, _ []string) error {
			var out []ruleRow
			after := uuid.Nil
			for {
				page, err := telemetry.Rules(ctx, o.store, after, listPage)
				if err != nil {
					return fmt.Errorf("list rules: %w", err)
				}
				for _, r := range page {
					out = append(out, ruleRowOf(r))
					after = r.ID
				}
				if len(page) < listPage {
					break
				}
			}
			return rows(o, out, func(r ruleRow) string {
				return fmt.Sprintf("%s\t%s\t%s\t%s\t%s %s\t%s\t%s\t%t", r.ID, r.Product, idOrDash(r.Device), r.Property,
					r.Op, number(r.Threshold), number(r.Clear), r.Severity, r.Enabled)
			})
		})
}

func newAlarmRuleDeleteCmd() *cobra.Command {
	o := &operator{}
	return o.tenantCommand("delete <id>", "Delete an alarm rule; its alarms stay, the active ones are cleared",
		cobra.ExactArgs(1), func(ctx context.Context, args []string) error {
			id, err := uuid.Parse(args[0])
			if err != nil {
				return fmt.Errorf("%q is not an id", args[0])
			}
			err = telemetry.DeleteRule(ctx, o.store, id)
			if ent.IsNotFound(err) {
				return fmt.Errorf("there is no rule %s", id)
			}
			if err != nil {
				return friendly("delete the rule", err)
			}
			return o.print(id.String(), map[string]any{"rule_id": id})
		})
}

type alarmRow struct {
	ID             uuid.UUID  `json:"alarm_id"`
	Rule           *uuid.UUID `json:"rule_id"`
	Device         uuid.UUID  `json:"device_id"`
	Property       string     `json:"property"`
	Severity       string     `json:"severity"`
	Active         bool       `json:"active"`
	FirstAt        time.Time  `json:"first_at"`
	LastAt         time.Time  `json:"last_at"`
	Count          int        `json:"count"`
	Value          float64    `json:"value"`
	ClearedAt      *time.Time `json:"cleared_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	AcknowledgedBy string     `json:"acknowledged_by"`
}

func alarmRowOf(a *ent.Alarm) alarmRow {
	return alarmRow{ID: a.ID, Rule: a.RuleID, Device: a.DeviceID, Property: a.Property, Severity: string(a.Severity),
		Active: a.Active, FirstAt: a.FirstAt, LastAt: a.LastAt, Count: a.Count, Value: a.Value,
		ClearedAt: a.ClearedAt, AcknowledgedAt: a.AcknowledgedAt, AcknowledgedBy: a.AcknowledgedBy}
}

func (a alarmRow) String() string {
	state, ack := "cleared", "unacknowledged"
	if a.Active {
		state = "active"
	}
	if a.AcknowledgedAt != nil {
		ack = "acknowledged"
	}
	return fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d", a.ID, state, ack, a.Severity, a.Device, a.Property,
		number(a.Value), stamp(a.FirstAt), stamp(a.LastAt), a.Count)
}

func newAlarmCmd() *cobra.Command {
	o := &operator{}
	var activeOnly bool
	var limit int
	list := o.tenantCommand("list",
		"List alarms, newest first: id, state, acknowledgement, severity, device id, property, value, first, last, count",
		cobra.NoArgs, func(ctx context.Context, _ []string) error {
			if limit < 1 {
				return errors.New("--limit must be at least 1")
			}
			found, err := telemetry.Alarms(ctx, o.store, activeOnly, uuid.Nil, limit)
			if err != nil {
				return fmt.Errorf("list alarms: %w", err)
			}
			if len(found) == limit {
				fmt.Fprintf(o.errs, "showing the newest %d alarms; there may be older ones\n", limit)
			}
			out := make([]alarmRow, len(found))
			for i, a := range found {
				out[i] = alarmRowOf(a)
			}
			return rows(o, out, alarmRow.String)
		})
	list.Flags().BoolVar(&activeOnly, "active", false, "only those not cleared")
	list.Flags().IntVar(&limit, "limit", 100, "how many at most")

	ao := &operator{}
	var by string
	ack := ao.tenantCommand("ack <id>", "Acknowledge an alarm; the first acknowledgement stays", cobra.ExactArgs(1),
		func(ctx context.Context, args []string) error {
			id, err := uuid.Parse(args[0])
			if err != nil {
				return fmt.Errorf("%q is not an id", args[0])
			}
			a, err := telemetry.Acknowledge(ctx, ao.store, id, by)
			if ent.IsNotFound(err) {
				return fmt.Errorf("there is no alarm %s", id)
			}
			if err != nil {
				return fmt.Errorf("acknowledge the alarm: %w", err)
			}
			return ao.print(a.ID.String(), alarmRowOf(a))
		})
	ack.Flags().StringVar(&by, "by", "operator", "who acknowledges")
	return group("alarm", "List and acknowledge alarms", list, ack)
}
