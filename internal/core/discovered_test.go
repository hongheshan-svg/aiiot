package core_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

func TestWithDiscovered(t *testing.T) {
	m := core.ThingModel{Services: []core.ServiceSpec{
		{ID: "a", Name: "Mine", Source: "mcp", Hidden: true, UserOnly: true},
		{ID: "b", Source: "mcp"},
		{ID: "c", InputSchema: json.RawMessage(`{"declared":1}`)},
		{ID: "d"},
	}}
	got := m.WithDiscovered([]core.ServiceSpec{
		{ID: "new", Source: "mcp", UserOnly: true},
		{ID: "c", Name: "Theirs", Source: "mcp", UserOnly: true, InputSchema: json.RawMessage(`{}`)},
		{ID: "a", Name: "Theirs", Description: "D", Source: "mcp", InputSchema: json.RawMessage(`{}`)},
	})
	require.Equal(t, []core.ServiceSpec{
		{ID: "a", Name: "Mine", Description: "D", Source: "mcp", InputSchema: json.RawMessage(`{}`), Hidden: true, UserOnly: true},
		{ID: "c", Name: "Theirs", Source: "mcp", InputSchema: json.RawMessage(`{"declared":1}`), UserOnly: true},
		{ID: "d"},
		{ID: "new", Source: "mcp", UserOnly: true},
	}, got.Services)
	require.Len(t, m.Services, 4)
	require.Empty(t, m.Services[2].Name, "the declared model is not changed")
}

func TestPropertyBacking(t *testing.T) {
	for raw, want := range map[string]string{
		`"access":"rw","read":{"service":"s","path":"/a~1b/~0/0"},"write":{"service":"w","argument":"x"}`: "",
		`"access":"r","read":{"service":"s"}`:                   "",
		`"access":"r","read":{"path":"/a"}`:                     "no service",
		`"access":"r","read":{"service":"s","path":"a"}`:        "JSON Pointer",
		`"access":"r","read":{"service":"s","path":"/~2"}`:      "JSON Pointer",
		`"access":"r","read":{"service":"s","path":"/~"}`:       "JSON Pointer",
		`"access":"r","write":{"service":"w","argument":"x"}`:   "not writable",
		`"access":"rw","write":{"service":"w"}`:                 "an argument",
		`"access":"rw","write":{"service":"w","arguments":"x"}`: "arguments",
	} {
		_, err := core.ParseThingModelStrict(json.RawMessage(`{"properties":[{"id":"p","type":"int",` + raw + `}]}`))
		if want == "" {
			require.NoError(t, err, raw)
		} else {
			require.ErrorContains(t, err, want, raw)
		}
	}
}
