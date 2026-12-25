package device_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// strict has one capability that serves devices behind a gateway, numeric
// addresses and keys in lower case.
type strict struct{ devicetest.Permissive }

func (strict) NormalizeKey(_, key string) (string, error) { return strings.ToLower(key), nil }

func (strict) ValidateDeviceConfig(_ string, _, config json.RawMessage) error {
	if strings.Contains(string(config), "bad") {
		return errors.New("bad configuration")
	}
	return nil
}

func (strict) ValidateAddress(protocol, address string) error {
	if strings.Trim(address, "0123456789") != "" {
		return errors.New(protocol + " wants a number")
	}
	return nil
}

func (strict) ServesSubDevices(name string) (bool, error) {
	switch name {
	case "telemetry":
		return true, nil
	case "voice":
		return false, nil
	}
	return false, errors.New("unknown capability")
}

// What may sit behind a gateway is checked by the registry, in Register and in
// SetParent alike.
func TestBehindGateway(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{Plugins: strict{}})
		w.preregister()
		c := s.Client(w.ctx)
		product := func(protocol string, capabilities ...string) uuid.UUID {
			return c.Product.Create().SetKey("p-" + uuid.NewString()).SetName("P").SetCategory("generic").
				SetProtocol(protocol).SetProvisioning(category.ProvisioningPreregistered).
				SetCapabilities(capabilities).SaveX(w.ctx).ID
		}
		over := c.Product.GetX(w.ctx, w.product).Protocol
		fits, speaks, listens, unknown := product(over, "telemetry"), product("another", "telemetry"),
			product(over, "telemetry", "voice"), product(over, "mystery")
		gateway := w.register(t, "gw")

		behind := func(r *device.Registry, p uuid.UUID, key, address string) error {
			_, err := r.Register(w.ctx, device.Registration{ProductID: p, Key: key, ParentID: &gateway.ID, Address: address})
			return err
		}
		require.ErrorIs(t, behind(w.r, speaks, "a", "1"), device.ErrProtocolMismatch)
		require.ErrorIs(t, behind(w.r, listens, "a", "1"), device.ErrNotBehindGateway)
		require.ErrorContains(t, behind(w.r, unknown, "a", "1"), "unknown capability")
		err := behind(w.r, fits, "a", "one")
		require.ErrorIs(t, err, device.ErrInvalid)
		require.ErrorContains(t, err, over+" wants a number")
		_, err = w.r.Register(w.ctx, device.Registration{ProductID: fits, Key: "a", ProtocolConfig: json.RawMessage(`{"bad":1}`)})
		require.ErrorIs(t, err, device.ErrInvalid)
		blind := device.New(s, nil, device.Options{})
		require.ErrorIs(t, behind(blind, fits, "a", "1"), device.ErrNoPlugins)
		_, err = blind.Register(w.ctx, device.Registration{ProductID: fits, Key: "a"})
		require.ErrorIs(t, err, device.ErrNoPlugins, "nothing is skipped for a device of its own")
		require.Equal(t, 1, c.Device.Query().CountX(w.ctx), "nothing was stored")

		require.NoError(t, behind(w.r, fits, "METER", "1"))
		list, err := w.r.Children(w.ctx, gateway.ID)
		require.NoError(t, err)
		require.Equal(t, "meter", list[0].DeviceKey, "in the form of the protocol")

		add := func(p uuid.UUID, key string) uuid.UUID {
			d, err := w.r.Register(w.ctx, device.Registration{ProductID: p, Key: key})
			require.NoError(t, err)
			return d.ID
		}
		for want, id := range map[error]uuid.UUID{
			device.ErrProtocolMismatch: add(speaks, "s"), device.ErrNotBehindGateway: add(listens, "l"),
		} {
			require.ErrorIs(t, w.r.SetParent(w.ctx, id, &gateway.ID, "2"), want)
			require.Nil(t, c.Device.GetX(w.ctx, id).ParentID)
		}
		loose := add(fits, "f")
		require.ErrorIs(t, w.r.SetParent(w.ctx, loose, &gateway.ID, "two"), device.ErrInvalid)
		require.ErrorIs(t, blind.SetParent(w.ctx, loose, &gateway.ID, "2"), device.ErrNoPlugins)
		require.NoError(t, w.r.SetParent(w.ctx, loose, &gateway.ID, "2"))
		require.ErrorIs(t, w.r.SetParent(w.ctx, loose, &gateway.ID, "x"), device.ErrInvalid, "moving is checked too")
		require.NoError(t, blind.SetParent(w.ctx, loose, nil, ""), "taking out needs no checks")
	})
}
