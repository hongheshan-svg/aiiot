package session_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// What is switched off behind a gateway is off at once, both ways: the product
// of a device there, or the device itself.
func TestSwitchedOffBehindAGateway(t *testing.T) {
	for _, what := range []string{"product", "device"} {
		t.Run(what, func(t *testing.T) {
			w := newWorld(t, storetest.New(t))
			one := w.child(w.device, "1")
			capture, got := watcher("first")
			n := w.node(limits(), capture)
			c := n.dial()
			n.online(c)
			down := n.answering(c)
			client := w.client()
			_, err := client.Call(w.tctx(), one.ID, core.ServiceCall{Service: "read"})
			require.NoError(t, err)
			next(t, down)
			require.NoError(t, c.Send(w.tctx(), core.Event{Sub: "1", ID: "before"}))
			next(t, got)

			tell := downlink.Recheck{Tenant: one.TenantID}
			if what == "product" {
				w.store.Client(w.ctx).Product.UpdateOneID(one.ProductID).SetStatus(product.StatusDisabled).ExecX(w.ctx)
				tell.Product = one.ProductID
			} else {
				w.store.Client(w.ctx).Device.UpdateOneID(one.ID).SetStatus(entdevice.StatusDisabled).ExecX(w.ctx)
				tell.Gateway = w.device.ID
			}
			// Downlink does not wait to be told.
			_, err = client.Call(w.tctx(), one.ID, core.ServiceCall{Service: "read"})
			require.Error(t, err)
			require.Error(t, client.Send(w.tctx(), one.ID, core.ServiceCall{Service: "fire"}))

			require.NoError(t, client.Recheck(w.tctx(), tell))
			time.Sleep(200 * time.Millisecond)
			require.NoError(t, c.Send(w.tctx(), core.Event{Sub: "1", ID: "after"}))
			require.NoError(t, c.Send(w.tctx(), core.Event{ID: "own"}))
			require.Equal(t, "own", next(t, got).Message.(core.Event).ID)
		})
	}
}
