package device_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestCheckPropertyWrite(t *testing.T) {
	model := core.ThingModel{Properties: []core.Property{
		{ID: "level", Type: core.TypeInt, Access: core.AccessReadWrite, Min: "0", Max: "100", Step: "5"},
		{ID: "gain", Type: core.TypeFloat, Access: core.AccessReadWrite, Min: "0.1", Step: "0.1"},
		{ID: "on", Type: core.TypeBool, Access: core.AccessReadWrite},
		{ID: "name", Type: core.TypeString, Access: core.AccessReadWrite},
		{ID: "seen", Type: core.TypeInt, Access: "r"},
	}}
	for in, want := range map[string]string{
		`{"level":101}`:                   device.RefusedOutOfRange,
		`{"level":7}`:                     device.RefusedOutOfRange,
		`{"level":2.5}`:                   device.RefusedType,
		`{"gain":0.25}`:                   device.RefusedOutOfRange,
		`{"gain":0.30000000000000000001}`: device.RefusedOutOfRange,
		`{"on":1}`:                        device.RefusedType,
		`{"on":null}`:                     device.RefusedType,
		`{"name":"a\u0000b"}`:             device.RefusedType,
		`{"seen":1}`:                      device.RefusedReadOnly,
		`{"nothing":1}`:                   device.RefusedUnknown,
	} {
		var values map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(in), &values))
		out, refused := device.CheckPropertyWrite(model, values)
		require.Nil(t, out, in)
		require.Len(t, refused, 1, in)
		require.Equal(t, want, refused[0].Reason, in)
	}
	out, refused := device.CheckPropertyWrite(model, map[string]json.RawMessage{
		"level": json.RawMessage(`1e1`), "gain": json.RawMessage(`0.3`), "on": json.RawMessage(` true `),
	})
	require.Empty(t, refused)
	require.Equal(t, map[string]json.RawMessage{
		"level": json.RawMessage(`10`), "gain": json.RawMessage(`0.3`), "on": json.RawMessage(`true`),
	}, out)
}

func TestCheckServiceArguments(t *testing.T) {
	schema := func(s string) core.ServiceSpec { return core.ServiceSpec{ID: "s", InputSchema: json.RawMessage(s)} }
	require.NoError(t, device.CheckServiceArguments(schema(""), nil))
	require.NoError(t, device.CheckServiceArguments(schema(`{"type":"object"}`), json.RawMessage(`{"a":1}`)))
	for _, c := range []struct {
		spec              core.ServiceSpec
		arguments, reason string
	}{
		{schema(""), `{"a":1}`, device.RefusedOption},
		{schema("null"), `{"a":1}`, device.RefusedOption},
		{schema(`{"$ref":"file:///etc/hosts"}`), `{}`, device.RefusedOption},
		{schema(`{"type":"object"}`), `[]`, device.RefusedType},
		{schema(`{"type":"object"}`), `{"a":"\u0000"}`, device.RefusedType},
		{schema(`{"type":"object","required":["a"]}`), `{}`, device.RefusedRequired},
	} {
		err := device.CheckServiceArguments(c.spec, json.RawMessage(c.arguments))
		require.ErrorIs(t, err, device.ErrInvalid)
		var refused *device.ArgumentError
		require.ErrorAs(t, err, &refused)
		require.Equal(t, c.reason, refused.Reason, c.arguments)
	}
}

// doubling is a schema in which each level is two references to the next: it is
// small, and the time to check anything against it doubles with each level.
func doubling(levels int) string {
	var defs []string
	for i := range levels {
		defs = append(defs, fmt.Sprintf(`"l%d":{"allOf":[{"$ref":"#/$defs/l%d"},{"$ref":"#/$defs/l%d"}]}`, i, i+1, i+1))
	}
	defs = append(defs, fmt.Sprintf(`"l%d":{}`, levels))
	return `{"type":"object","$ref":"#/$defs/l0","$defs":{` + strings.Join(defs, ",") + `}}`
}

func TestCheckDeviceSchema(t *testing.T) {
	for _, s := range []string{
		``, `null`, `{}`, `{"type":"object"}`,
		`{"type":"object","properties":{"volume":{"type":"integer","minimum":0,"maximum":100}},"required":["volume"]}`,
	} {
		require.NoError(t, device.CheckDeviceSchema(json.RawMessage(s)), s)
	}
	start := time.Now()
	for s, want := range map[string]string{
		doubling(60): "not accepted",
		`{"type":"object","properties":{"a":{"$ref":"#"}}}`:          "$ref",
		`{"type":"object","\u0024ref":"#"}`:                          "$ref",
		`{"type":"object","properties":{"a":{"$dynamicRef":"#"}}}`:   "$dynamicRef",
		`{"type":"object","properties":{"a":{"$recursiveRef":"#"}}}`: "$recursiveRef",
		`{"type":"object","$defs":{}}`:                               "$defs",
		`{"type":"object","definitions":{}}`:                         "definitions",
		`{"type":"string"}`:                                          "not an object",
		`{"type":["object"]}`:                                        "not an object",
		`[]`:                                                         "not an object",
		`true`:                                                       "not an object",
		`{"type":"object","minProperties":1e999999}`:                 "out of range",
		`{"allOf":` + strings.Repeat(`[{"allOf":`, 9) + `[]` + strings.Repeat(`}]`, 9) + `}`: "deeper",
		`{"required":["a"` + strings.Repeat(`,"a"`, 600) + `]}`:                              "more than",
		`{"description":"` + strings.Repeat("a", 17<<10) + `"}`:                              "larger",
		`{"type":"object","properties":{"a":{"type":7}}}`:                                    "",
	} {
		require.ErrorContains(t, device.CheckDeviceSchema(json.RawMessage(s)), want, s)
	}
	require.Less(t, time.Since(start), 2*time.Second)
}

// A list from before the check, which only the database still has, is not used.
func TestStoredSchemaIsCheckedAgain(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		// The capability that asks devices for their tools.
		s.Client(w.ctx).Product.UpdateOneID(w.product).SetCapabilities([]string{"mcp"}).ExecX(w.ctx)
		d := s.Client(w.ctx).Device.Create().SetProductID(w.product).SetDeviceKey("aa").SaveX(w.ctx)
		require.NoError(t, device.SaveServices(w.ctx, s, d.ID, []core.ServiceSpec{
			{ID: "bomb", Source: core.SourceMCP, InputSchema: json.RawMessage(doubling(60))},
			{ID: "fine", Source: core.SourceMCP, InputSchema: json.RawMessage(`{"type":"object"}`)}}))
		d = s.Client(w.ctx).Device.Query().WithProduct().OnlyX(w.ctx)
		m, err := device.Model(w.ctx, s, d)
		require.NoError(t, err)
		require.Len(t, m.Services, 1)
		require.Equal(t, "fine", m.Services[0].ID)
		require.NoError(t, device.ForgetServices(w.ctx, s, d.ID))
		m, err = device.Model(w.ctx, s, d)
		require.NoError(t, err)
		require.Empty(t, m.Services)
	})
}

func TestArgumentLimits(t *testing.T) {
	spec := core.ServiceSpec{ID: "s", InputSchema: json.RawMessage(`{"type":"object"}`)}
	for arguments, reason := range map[string]string{
		`{"a":"` + strings.Repeat("a", 17<<10) + `"}`: device.RefusedTooLong,
		`{"a":1e999999}`: device.RefusedOutOfRange,
		`{"a":` + strings.Repeat("[", 70) + strings.Repeat("]", 70) + `}`: device.RefusedOutOfRange,
	} {
		var refused *device.ArgumentError
		require.ErrorAs(t, device.CheckServiceArguments(spec, json.RawMessage(arguments)), &refused)
		require.Equal(t, reason, refused.Reason)
	}
}

func TestDeviceJSON(t *testing.T) {
	got, err := device.CleanJSON(json.RawMessage(`{"a\u0000":["<\ud800>",1.50,null,true]}`))
	require.NoError(t, err)
	require.Equal(t, "{\"a\":[\"<\ufffd>\",1.50,null,true]}", string(got))
	for _, bad := range []string{``, `{`, `1 2`, `1e99999`, strings.Repeat("[", 70) + strings.Repeat("]", 70)} {
		_, err := device.CleanJSON(json.RawMessage(bad))
		require.Error(t, err, bad)
	}

	for in, want := range map[string]string{
		``: `{"type":"object","properties":{}}`, `{"required":["a"]}`: `{"type":"object","properties":{},"required":["a"]}`,
		`{"type":"object","properties":{"a":{}}}`: `{"type":"object","properties":{"a":{}}}`,
		`{"type":"string"}`:                       ``, `[]`: ``, `{"type":["object"]}`: ``,
	} {
		out, ok := device.ObjectSchema(json.RawMessage(in))
		require.Equal(t, want != "", ok, in)
		if ok {
			require.JSONEq(t, want, string(out))
		}
	}
}

func TestUnbindForgetsServices(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		c := s.Client(w.ctx)
		d := c.Device.Create().SetProductID(w.product).SetDeviceKey("aa").SetStatus("active").SaveX(w.ctx)
		u := c.EndUser.Create().SetEmail("a@example.com").SaveX(w.ctx)
		c.DeviceBinding.Create().SetDeviceID(d.ID).SetUserID(u.ID).SetRole("owner").ExecX(w.ctx)
		require.NoError(t, device.SaveServices(w.ctx, s, d.ID, []core.ServiceSpec{{ID: "x"}}))
		_, err := w.r.Unbind(w.ctx, u.ID, d.ID)
		require.NoError(t, err)
		require.Zero(t, c.DeviceManifest.Query().CountX(w.ctx))
	})
}
