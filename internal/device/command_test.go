package device_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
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
