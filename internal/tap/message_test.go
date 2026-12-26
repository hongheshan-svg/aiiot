package tap

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

// The messages of package core, which protocols like the DTU's are shown by.
func TestMessageCleaning(t *testing.T) {
	const marker = "zqMARKERqz"
	model := core.ThingModel{
		Properties: []core.Property{{ID: "voltage", Type: "float"}, {ID: "wifi_password", Type: "string"}},
		Services:   []core.ServiceSpec{{ID: "set", InputSchema: json.RawMessage(`{"type":"object","properties":{"token":{"type":"string"}}}`)}},
	}
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	for _, plant := range []string{`"` + marker + `"`, `{"password":"` + marker + `"}`, `["` + marker + `"]`, `{"k":"` + marker, marker} {
		values := map[string]json.RawMessage{"voltage": raw(`230.1`), "wifi_password": raw(plant), "undeclared": raw(plant)}
		for _, m := range []core.Message{
			core.PropertyReport{Values: values},
			core.PropertySet{Values: values},
			core.Event{ID: "e", Params: raw(plant)},
			core.ServiceCall{Service: "set", Arguments: raw(`{"token":` + plant + `,"other":` + plant + `}`)},
			core.ServiceCall{Service: "none", Arguments: raw(plant)},
			core.ServiceReply{Result: raw(plant)},
			core.ServiceReply{Result: raw(`{"token":` + plant + `}`)},
			core.ServiceReply{Error: &core.ServiceError{Code: "x", Message: "password=" + marker}},
		} {
			e, ok := Message(m, model)
			require.True(t, ok)
			public, full := render(e.Body, true)
			require.NotContains(t, string(public), marker, "%T %s", m, plant)
			// What a device answers in words is content, not a secret: only who
			// may read conversations sees it.
			if r, ok := m.(core.ServiceReply); ok && len(r.Result) > 0 && string(r.Result) != `{"token":`+plant+`}` {
				continue
			}
			require.NotContains(t, string(full), marker, "%T %s", m, plant)
		}
	}
}
