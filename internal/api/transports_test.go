package api_test

// Whoever chooses how toys connect is told when no node serves that way.

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestCatalogSaysWhatNoNodeServes(t *testing.T) {
	w := newConsole(t, storetest.New(t))
	unserved := func() any {
		t.Helper()
		r := expect(t, w.boss.do("GET", "/catalog", nil), 200, "")
		list, _ := r.JSON["protocols"].([]any)
		for _, v := range list {
			p, _ := v.(map[string]any)
			if p["key"] == "xiaozhi" {
				return p["unserved_transports"]
			}
		}
		t.Fatal("no xiaozhi")
		return nil
	}
	require.Equal(t, []any{"mqtt"}, unserved())

	// Choosing it is allowed all the same: check-ins fall back to the WebSocket.
	id := w.product(body{"name": "Toy", "category": "ai_toy", "protocol": "xiaozhi",
		"protocol_config": body{"transport": "mqtt"}})
	require.NotEmpty(t, id)

	sub, err := w.e.Bus.Subscribe(downlink.ServesSubject("xiaozhi", "mqtt"), func(m *bus.Msg) { _ = m.Respond(nil) })
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Unsubscribe() })
	require.Nil(t, unserved())
}
