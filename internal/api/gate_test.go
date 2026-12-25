package api_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/product"

	// A capability that serves no device behind a gateway.
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice"
)

// The API checks what is entered about devices as the operator commands do.
func TestDeviceChecksThroughTheAPI(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsoleWith(t, s, apitest.Options{DevicePlugins: product.NewPlugins})
		gatewayProduct := w.product(body{"name": "Gateway", "category": "industrial_gateway"})
		meter := w.product(body{"name": "Meter", "category": "modbus_meter"})
		other := w.product(body{"name": "Other", "category": "generic", "protocol": "xiaozhi", "provisioning": "preregistered"})
		talking := w.product(body{"name": "Talking", "category": "modbus_meter", "capabilities": []string{"voice"}})
		gateway := w.register(body{"product_id": gatewayProduct, "device_key": "gw"})
		loose := func(productID, key string) string {
			return w.register(body{"product_id": productID, "device_key": key})
		}

		behind := func(productID, key, address string) body {
			return body{"product_id": productID, "device_key": key, "parent_id": gateway, "address": address}
		}
		move := func(id, address string) apitest.Response {
			return w.boss.do("PUT", "/devices/"+id+"/parent", body{"parent_id": gateway, "address": address})
		}
		for _, c := range []struct {
			name, product, address string
			keys                   [2]string
			status                 int
			code                   string
		}{
			{"address", meter, "nine", [2]string{"a", "b"}, 422, "request.validation_failed"},
			// The keys of xiaozhi devices are MAC addresses.
			{"protocol", other, "2", [2]string{"02:00:00:00:00:01", "02:00:00:00:00:02"}, 409, "device.protocol_mismatch"},
			{"capability", talking, "3", [2]string{"c", "d"}, 409, "device.not_behind_gateway"},
		} {
			registered := expect(t, w.boss.do("POST", "/devices", behind(c.product, c.keys[0], c.address)), c.status, c.code)
			// The same when a device that exists is moved there.
			moved := expect(t, move(loose(c.product, c.keys[1]), c.address), c.status, c.code)
			if c.status == 422 {
				require.Equal(t, "invalid_format", refusedFields(registered)["address"], "%s", registered.Raw)
				require.Equal(t, "invalid_format", refusedFields(moved)["address"], "%s", moved.Raw)
			}
		}
		require.Empty(t, entries(w.get("/devices?parent_id="+gateway)))
		expect(t, w.boss.do("POST", "/devices", behind(meter, "ok", "1")), 201, "")
		expect(t, move(loose(meter, "ok-loose"), "2"), 200, "")
	})
}

// A server that cannot check is at fault, not the client.
func TestRegistrationWithoutChecks(t *testing.T) {
	parallel(t)
	w := newConsoleWith(t, storetest.New(t), apitest.Options{
		DevicePlugins: func(product.Checker) device.Plugins { return nil },
	})
	meter := w.product(body{"name": "Meter", "category": "modbus_meter"})
	expect(t, w.boss.do("POST", "/devices", body{"product_id": meter, "device_key": "a"}), 500, "server.internal")
}

// The switch that allows control over unencrypted links, the state of a link,
// and a command refused for it.
func TestPlaintextControlThroughTheAPI(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		n := w.node()
		productID, d := w.thing("thing")
		productPath, devicePath := "/products/"+productID, "/devices/"+d

		require.Equal(t, true, w.get(productPath).JSON["allow_plaintext_control"])
		out := expect(t, w.ops.do("PATCH", productPath, body{"allow_plaintext_control": false}), 200, "")
		require.Equal(t, false, out.JSON["allow_plaintext_control"])
		entry := s.Client(w.f.ctx).AuditLog.Query().
			Where(auditlog.Action("product.update"), auditlog.TargetID(uuid.MustParse(productID).String())).OnlyX(w.f.ctx)
		require.Equal(t, false, entry.Detail["allow_plaintext_control"])
		expect(t, w.eye.do("PATCH", productPath, body{"allow_plaintext_control": true}), 403, "admin.permission_denied")
		made := expect(t, w.boss.do("POST", "/products", body{"name": "New", "category": "modbus_meter"}), 201, "")
		require.Equal(t, false, made.JSON["allow_plaintext_control"], "off unless asked for")

		require.Nil(t, w.get(devicePath).JSON["link_encrypted"], "nothing is known while offline")
		received := make(chan core.PropertySet, 4)
		n.connect(d, func(m core.Message) *core.ServiceReply {
			if set, ok := m.(core.PropertySet); ok {
				received <- set
				return &core.ServiceReply{}
			}
			return nil
		})
		require.Equal(t, false, w.get(devicePath).JSON["link_encrypted"])

		write := func(value int, key string) apitest.Response {
			return expect(t, w.ops.do("POST", devicePath+"/properties", body{"values": body{"limit": value}},
				"Idempotency-Key", key), 200, "")
		}
		refused := write(1, "plain-write-1")
		require.Equal(t, "refused", refused.JSON["outcome"], "%s", refused.Raw)
		require.Equal(t, core.CodeLinkNotEncrypted, refused.JSON["error_code"])
		require.Nil(t, refused.JSON["sent_at"])

		expect(t, w.ops.do("PATCH", productPath, body{"allow_plaintext_control": true}), 200, "")
		applied := write(2, "plain-write-2")
		require.Equal(t, "applied", applied.JSON["outcome"], "%s", applied.Raw)
		// The refused one is over: only the second has reached the device.
		require.JSONEq(t, "2", string((<-received).Values["limit"]))
		require.Empty(t, received)
		require.Equal(t, []any{"applied", "refused"}, field(entries(w.get(devicePath+"/commands")), "outcome"))
	})
}
