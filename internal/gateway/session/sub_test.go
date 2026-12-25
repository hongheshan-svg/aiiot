package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// A call for a device behind a gateway reaches the gateway with its address,
// and the answer brings the address back.
func TestCallForSubDevice(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	holder := w.node(limits())
	client := downlink.NewClient(holder.bus)
	c := holder.dial()
	got := make(chan core.ServiceCall, 1)
	go func() { // the gateway
		for {
			m, err := c.Recv(w.ctx)
			if err != nil {
				return
			}
			if call, ok := m.(core.ServiceCall); ok {
				got <- call
				_ = c.Send(w.ctx, core.ServiceReply{ID: call.ID, Sub: call.Sub})
			}
		}
	}()
	r, err := client.Call(w.tctx(), w.device.ID, core.ServiceCall{Sub: "3", Service: "write"})
	require.NoError(t, err)
	require.Equal(t, "3", (<-got).Sub)
	require.Equal(t, "3", r.Sub)
}
