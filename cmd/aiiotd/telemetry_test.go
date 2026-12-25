package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/telemetry"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
)

// telemetrySession has what the telemetry capability uses of a session.
type telemetrySession struct {
	capability.Session
	device  core.DeviceRef
	product *core.Product
}

func (s telemetrySession) Device() core.DeviceRef { return s.device }
func (s telemetrySession) Product() *core.Product { return s.product }
func (s telemetrySession) Log() *slog.Logger      { return slog.New(slog.DiscardHandler) }

// recordReports stores reports as a connected device's session would.
func recordReports(t *testing.T, dir string, device uuid.UUID, reports ...core.PropertyReport) {
	t.Helper()
	s, err := store.Open(t.Context(), config.Store{Driver: config.StoreSQLite, DSN: config.DSN(filepath.Join(dir, "aiiot.db"))}, driver.Env{})
	require.NoError(t, err)
	defer func() { require.NoError(t, s.Close()) }()
	all := tenancy.Bypass(t.Context(), tenancy.Background)
	d := s.Client(all).Device.GetX(all, device)
	c, err := telemetry.New(telemetry.Deps{Store: s, TSDB: storetsdb.New(s), Metrics: prometheus.NewRegistry()})
	require.NoError(t, err)
	ctx, end := context.WithCancel(tenancy.WithTenant(t.Context(), d.TenantID))
	model, err := core.ParseThingModel(s.Client(all).Product.GetX(all, d.ProductID).ThingModel)
	require.NoError(t, err)
	h, err := c.Attach(ctx, telemetrySession{device: core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID, DeviceID: d.ID},
		product: &core.Product{ID: d.ProductID, Model: model}})
	require.NoError(t, err)
	for _, r := range reports {
		h.Handle(ctx, r)
	}
	end()
	h.Close()
}

func TestTelemetryCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AIIOT_DATA_DIR", dir)
	ok := func(args ...string) string {
		t.Helper()
		out, err := run(args...)
		require.NoError(t, err, "%s", out)
		return out
	}
	object := func(args ...string) map[string]any {
		t.Helper()
		out := ok(append(args, "--json")...)
		m := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(out[slices.Index([]byte(out), '{'):]), &m), "%s", out)
		return m
	}
	fails := func(want string, args ...string) {
		t.Helper()
		out, err := run(args...)
		require.ErrorContains(t, err, want, "%s", out)
	}

	ok("setup")
	ok("product", "create", "--name", "Meter", "--key", "meter", "--category", "generic",
		"--protocol", meterProtocol, "--provisioning", "preregistered", "--capability", "telemetry")
	file := filepath.Join(t.TempDir(), "model.json")
	write := func(model string) { require.NoError(t, os.WriteFile(file, []byte(model), 0o600)) }
	for bad, want := range map[string]string{
		`{"properties":[{"id":"volts","type":"real","access":"r"}]}`:              `"volts" has unknown type`,
		`{"properties":[{"id":"volts","type":"float"}]}`:                          `"volts" has unknown access`,
		`{"properties":[{"id":"volts","type":"float","access":"r","min":"low"}]}`: `properties[0] (id volts)`,
		`[]`:           "a JSON object",
		`{"properties`: "not JSON",
	} {
		write(bad)
		fails(want, "product", "set", "meter", "--model-file", file)
	}
	fails("no such file", "product", "set", "meter", "--model-file", file+".gone")
	write(`{"properties":[{"id":"v","type":"float","access":"r"}]}`)
	ok("product", "set", "meter", "--model-file", file)

	// Standard input, on create.
	cmd := newRootCmd()
	cmd.SetIn(strings.NewReader(`{"properties":[{"id":"w","type":"int","access":"r"}]}`))
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"product", "create", "--name", "Other", "--key", "other", "--category", "generic",
		"--protocol", meterProtocol, "--model-file", "-"})
	require.NoError(t, cmd.Execute())
	ok("alarm-rule", "create", "--product", "other", "--property", "w", "--op", ">", "--threshold", "1")
	ok("alarm-rule", "delete", strings.Fields(ok("alarm-rule", "list"))[0])
	id := object("device", "add", "--product", "meter", "--key", "m1")["device_id"].(string)

	require.Contains(t, ok("device", "data", "m1"), "nothing has been recorded")
	fails("no property", "alarm-rule", "create", "--product", "meter", "--property", "x", "--op", ">", "--threshold", "1")
	rule := object("alarm-rule", "create", "--product", "meter", "--device", "m1", "--property", "v", "--op", ">",
		"--threshold", "240", "--clear", "230", "--severity", "critical")["rule_id"].(string)
	require.Contains(t, ok("alarm-rule", "list"), rule)
	require.Contains(t, ok("alarm-rule", "list"), "> 240\t230\tcritical\ttrue")

	at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	var reports []core.PropertyReport
	for i, v := range []string{"220", "250", "251"} {
		reports = append(reports, core.PropertyReport{At: at.Add(time.Duration(i) * time.Minute),
			Values: map[string]json.RawMessage{"v": json.RawMessage(v)}})
	}
	reports = append(reports, core.PropertyReport{At: at.Add(3 * time.Minute), Quality: map[string]core.Quality{"v": core.QualityBad}})
	recordReports(t, dir, uuid.MustParse(id), reports...)

	require.Contains(t, ok("device", "data", id), "v\t251\t2026-01-02T03:02:00.000Z\t-")
	out := ok("device", "data", "m1", "--property", "v", "--limit", "2")
	require.Contains(t, out, "2026-01-02T03:02:00.000Z\t251\t-\n2026-01-02T03:03:00.000Z\t-\tbad\n")
	require.Contains(t, out, "showing the newest 2")
	out = ok("device", "data", "m1", "--property", "v", "--from", "2026-01-02T03:00:00Z", "--to", "2026-01-02T03:04:00Z", "--bucket", "2m")
	require.Contains(t, out, "2026-01-02T03:00:00.000Z\t2\t0\t220\t250\t235\t220\t250")
	require.Contains(t, out, "2026-01-02T03:02:00.000Z\t1\t1\t251\t251\t251\t251\t251")
	require.Contains(t, ok("device", "data", "m1", "--property", "v", "--json"), `"value":250`)
	require.Contains(t, ok("device", "data", "m1", "--property", "none", "--json"), `[]`)
	fails("need --property", "device", "data", "m1", "--from", "2026-01-02T03:00:00Z")
	fails("not a time", "device", "data", "m1", "--property", "v", "--from", "yesterday")
	fails("both ends", "device", "data", "m1", "--property", "v", "--bucket", "1m")

	alarms := ok("alarm", "list", "--active")
	require.Contains(t, alarms, "\tactive\tunacknowledged\tcritical\t"+id+"\tv\t250\t2026-01-02T03:01:00.000Z\t2026-01-02T03:02:00.000Z\t2")
	alarm := alarms[:36]
	require.Equal(t, "ann", object("alarm", "ack", alarm, "--by", "ann")["acknowledged_by"])
	require.Contains(t, ok("alarm", "list"), "\tactive\tacknowledged\t")
	fails("there is no alarm", "alarm", "ack", uuid.NewString())

	ok("alarm-rule", "delete", rule)
	fails("there is no rule", "alarm-rule", "delete", rule)
	require.Contains(t, ok("alarm", "list"), "\tcleared\t")
	require.NotContains(t, ok("alarm", "list", "--active"), alarm)
}
