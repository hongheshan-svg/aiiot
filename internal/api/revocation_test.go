package api_test

// What an administrator switches off is heard of by the connections at once.

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestSwitchingOffTellsTheConnections(t *testing.T) {
	w := newConsole(t, storetest.New(t))
	product := w.product(body{"name": "Toy", "category": "ai_toy", "protocol": "xiaozhi",
		"provisioning": "preregistered", "capabilities": []string{}})
	device := w.register(body{"product_id": product, "device_key": "a"})

	account(t, w.e, uuid.Nil, "root", iam.PlatformAdmin)
	root, _ := signIn(t, w.e, "root")

	var mu sync.Mutex
	var heard []string
	listen := func(subject string) {
		sub, err := w.e.Bus.Subscribe(subject, func(m *bus.Msg) {
			mu.Lock()
			defer mu.Unlock()
			heard = append(heard, string(m.Data))
		})
		require.NoError(t, err)
		t.Cleanup(func() { _ = sub.Unsubscribe() })
	}
	listen(downlink.Subject(w.f.id, uuid.MustParse(device)))
	listen(downlink.RecheckSubject)
	told := func(want any) {
		t.Helper()
		data, err := json.Marshal(want)
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			mu.Lock()
			defer mu.Unlock()
			for _, got := range heard {
				if got == string(data) {
					heard = nil
					return true
				}
			}
			return false
		}, 5*time.Second, 5*time.Millisecond, "%s", data)
	}

	expect(t, w.boss.do("PATCH", "/devices/"+device, body{"status": "disabled"}), 200, "")
	told(downlink.Request{Op: downlink.OpReplaced})

	expect(t, w.boss.do("PATCH", "/products/"+product, body{"status": "disabled"}), 200, "")
	told(downlink.Recheck{Tenant: w.f.id, Product: uuid.MustParse(product)})

	expect(t, root.do("PATCH", "/tenants/"+w.f.id.String(), body{"status": "suspended"}), 200, "")
	told(downlink.Recheck{Tenant: w.f.id})
}
