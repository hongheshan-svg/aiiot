package device_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// preregister turns the world's product into one whose devices are entered.
func (w *world) preregister() {
	w.s.Client(w.ctx).Product.UpdateOneID(w.product).SetProvisioning(category.ProvisioningPreregistered).ExecX(w.ctx)
}

func (w *world) register(t *testing.T, key string) *ent.Device {
	t.Helper()
	d, err := w.r.Register(w.ctx, device.Registration{ProductID: w.product, Key: key})
	require.NoError(t, err)
	return d
}

func TestPreregisteredCheckIn(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		// The limit on new devices must not matter: none is created.
		w := newWorld(t, s, device.Options{RegistrationsPerHour: 1})
		w.preregister()
		c := s.Client(w.ctx)
		for _, key := range []string{"unknown-1", "unknown-2"} {
			rep := report(key)
			st := w.checkIn(t, rep)
			require.Equal(t, device.Status{State: device.StateUnregistered}, st)
			st, err := w.r.Lookup(w.ctx, w.product, rep.Key, rep.ClientID)
			require.ErrorIs(t, err, device.ErrNotRegistered)
			require.ErrorIs(t, err, device.ErrUnknownDevice)
			require.Equal(t, device.StateUnregistered, st.State)
		}
		require.Zero(t, c.Device.Query().CountX(w.ctx))
		require.Zero(t, c.ActivationCode.Query().CountX(w.ctx))

		// A registered one is left alone and gets no code either.
		d, err := w.r.Register(w.ctx, device.Registration{ProductID: w.product, Key: "meter", SerialNumber: "SN1",
			Name: "Meter", ProtocolConfig: json.RawMessage(`{"slave":1}`)})
		require.NoError(t, err)
		require.EqualValues(t, "inactive", d.Status)
		require.JSONEq(t, `{"slave":1}`, string(d.ProtocolConfig))
		rep := report("meter")
		st := w.checkIn(t, rep)
		require.Equal(t, device.StateRegistered, st.State)
		require.Nil(t, st.Activation)
		st, err = w.r.Lookup(w.ctx, w.product, "meter", rep.ClientID)
		require.NoError(t, err)
		require.Equal(t, device.StateRegistered, st.State)
		require.Nil(t, st.Activation)
		got := c.Device.GetX(w.ctx, d.ID)
		require.Empty(t, got.ClientID)
		require.Equal(t, "SN1", got.SerialNumber)
		require.Nil(t, got.LastSeenAt)
		require.Zero(t, c.ActivationCode.Query().CountX(w.ctx))

		// The first authenticated connection.
		active, err := w.r.Activate(w.ctx, d.ID, rep.ClientID)
		require.NoError(t, err)
		require.EqualValues(t, "active", active.Status)
		require.NotNil(t, active.ActivatedAt)
		require.Equal(t, rep.ClientID, active.ClientID)
		again, err := w.r.Activate(w.ctx, d.ID, "another")
		require.NoError(t, err)
		require.Equal(t, rep.ClientID, again.ClientID, "unchanged")
		require.Equal(t, active.ActivatedAt, again.ActivatedAt)
		require.Equal(t, device.StateActive, w.checkIn(t, rep).State)
		require.Equal(t, device.StateForeign, w.checkIn(t, report("meter")).State)

		c.Device.UpdateOneID(d.ID).SetStatus("disabled").ExecX(w.ctx)
		_, err = w.r.Activate(w.ctx, d.ID, "")
		require.ErrorIs(t, err, device.ErrDisabled)
		_, err = w.r.Activate(w.ctx, uuid.New(), "")
		require.ErrorIs(t, err, device.ErrUnknownDevice)
		_, err = w.r.Activate(storetest.Tenant(t, s), d.ID, "")
		require.ErrorIs(t, err, device.ErrUnknownDevice)
	})
}

// A code from before the product became preregistered activates nothing, and
// check-in devices can be neither entered nor activated by connecting.
func TestProvisioningSwitch(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, devicetest.Options())
		rep := report("toy")
		st := w.checkIn(t, rep)
		require.Equal(t, device.StatePending, st.State)
		_, err := w.r.Register(w.ctx, device.Registration{ProductID: w.product, Key: "other"})
		require.ErrorIs(t, err, device.ErrNotPreregistered)
		_, err = w.r.Activate(w.ctx, st.Device.ID, rep.ClientID)
		require.ErrorIs(t, err, device.ErrNotPreregistered)
		require.EqualValues(t, "inactive", s.Client(w.ctx).Device.GetX(w.ctx, st.Device.ID).Status)

		w.preregister()
		_, err = w.r.Confirm(w.ctx, st.Activation.Code, nil)
		require.ErrorIs(t, err, device.ErrCodeNotFound)
		require.Equal(t, device.StateRegistered, w.checkIn(t, rep).State)
	})
}

func TestRegisterRefuses(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, devicetest.Options())
		w.preregister()
		gateway := w.register(t, "gw")
		missing := uuid.New()
		other := newWorld(t, s, devicetest.Options())
		other.preregister()
		foreign := other.register(t, "gw")
		foreignGroup := s.Client(other.ctx).DeviceGroup.Create().SetName("site").SaveX(other.ctx)

		for name, c := range map[string]struct {
			in   device.Registration
			want error
		}{
			"no key":             {device.Registration{}, device.ErrInvalid},
			"space in key":       {device.Registration{Key: " a"}, device.ErrInvalid},
			"long key":           {device.Registration{Key: strings.Repeat("a", 129)}, device.ErrInvalid},
			"bad serial":         {device.Registration{Key: "a", SerialNumber: "é"}, device.ErrInvalid},
			"parent, no address": {device.Registration{Key: "a", ParentID: &gateway.ID}, device.ErrInvalid},
			"address, no parent": {device.Registration{Key: "a", Address: "1"}, device.ErrInvalid},
			"same key":           {device.Registration{Key: "gw"}, device.ErrExists},
			"no such group":      {device.Registration{Key: "a", GroupID: &missing}, device.ErrNoGroup},
			"another's group":    {device.Registration{Key: "a", GroupID: &foreignGroup.ID}, device.ErrNoGroup},
			"no such parent":     {device.Registration{Key: "a", ParentID: &missing, Address: "1"}, device.ErrNoParent},
			"another's parent":   {device.Registration{Key: "a", ParentID: &foreign.ID, Address: "1"}, device.ErrNoParent},
			"another's product":  {device.Registration{ProductID: other.product, Key: "a"}, device.ErrNoProduct},
		} {
			if c.in.ProductID == uuid.Nil {
				c.in.ProductID = w.product
			}
			_, err := w.r.Register(w.ctx, c.in)
			require.ErrorIs(t, err, c.want, name)
		}
		for _, config := range []string{`[]`, `null`, `{`, `{"a":"` + strings.Repeat("x", 256<<10) + `"}`} {
			_, err := w.r.Register(w.ctx, device.Registration{ProductID: w.product, Key: "a", ProtocolConfig: json.RawMessage(config)})
			require.Error(t, err)
		}
		require.Equal(t, 1, s.Client(w.ctx).Device.Query().CountX(w.ctx))
	})
}

func TestGateway(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, devicetest.Options())
		w.preregister()
		c := s.Client(w.ctx)
		one, two := w.register(t, "gw1"), w.register(t, "gw2")
		child := func(key, address string, parent uuid.UUID) (*ent.Device, error) {
			return w.r.Register(w.ctx, device.Registration{ProductID: w.product, Key: key, ParentID: &parent, Address: address})
		}
		second, err := child("m2", "2", one.ID)
		require.NoError(t, err)
		first, err := child("m1", "1", one.ID)
		require.NoError(t, err)

		list, err := w.r.Children(w.ctx, one.ID)
		require.NoError(t, err)
		require.Len(t, list, 2)
		require.Equal(t, []uuid.UUID{first.ID, second.ID}, []uuid.UUID{list[0].ID, list[1].ID})
		got, err := w.r.Child(w.ctx, one.ID, "2")
		require.NoError(t, err)
		require.Equal(t, second.ID, got.ID)
		_, err = w.r.Child(w.ctx, one.ID, "3")
		require.ErrorIs(t, err, device.ErrUnknownDevice)
		_, err = w.r.Child(storetest.Tenant(t, s), one.ID, "2")
		require.ErrorIs(t, err, device.ErrUnknownDevice)

		// Unique per gateway, not across them.
		_, err = child("m3", "1", one.ID)
		require.ErrorIs(t, err, device.ErrAddressTaken)
		other, err := child("m3", "1", two.ID)
		require.NoError(t, err)

		// One level.
		_, err = child("deep", "1", first.ID)
		require.ErrorIs(t, err, device.ErrNestedParent)
		require.ErrorIs(t, w.r.SetParent(w.ctx, two.ID, &first.ID, "9"), device.ErrNestedParent)
		require.ErrorIs(t, w.r.SetParent(w.ctx, one.ID, &two.ID, "9"), device.ErrHasChildren)
		require.ErrorIs(t, w.r.SetParent(w.ctx, one.ID, &one.ID, "9"), device.ErrInvalid)
		require.ErrorIs(t, w.r.SetParent(w.ctx, first.ID, &one.ID, ""), device.ErrInvalid)
		require.ErrorIs(t, w.r.SetParent(w.ctx, first.ID, nil, "1"), device.ErrInvalid)
		require.ErrorIs(t, w.r.SetParent(w.ctx, uuid.New(), &one.ID, "9"), device.ErrUnknownDevice)
		require.Nil(t, c.Device.GetX(w.ctx, one.ID).ParentID, "rolled back")

		// Moving.
		require.NoError(t, w.r.SetParent(w.ctx, first.ID, &one.ID, "1"), "where it is")
		require.ErrorIs(t, w.r.SetParent(w.ctx, first.ID, &two.ID, "1"), device.ErrAddressTaken)
		require.NoError(t, w.r.SetParent(w.ctx, first.ID, &two.ID, "5"))
		require.NoError(t, w.r.SetParent(w.ctx, other.ID, nil, ""))
		require.Empty(t, c.Device.GetX(w.ctx, other.ID).Address)

		// The database holds the rest.
		for name, err := range map[string]error{
			"address without parent": c.Device.UpdateOneID(other.ID).SetAddress("1").Exec(w.ctx),
			"parent without address": c.Device.UpdateOneID(other.ID).SetParentID(one.ID).Exec(w.ctx),
			"its own parent":         c.Device.UpdateOneID(other.ID).SetParentID(other.ID).SetAddress("1").Exec(w.ctx),
			"delete a gateway":       c.Device.DeleteOneID(two.ID).Exec(w.ctx),
		} {
			require.True(t, ent.IsConstraintError(err), "%s: %v", name, err)
		}
		c.Device.DeleteOneID(first.ID).ExecX(w.ctx)
		c.Device.DeleteOneID(two.ID).ExecX(w.ctx)
	})
}

// Two writers that would together build a second level: at most one wins.
func TestGatewayStaysFlat(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, devicetest.Options())
		w.preregister()
		c := s.Client(w.ctx)
		for i := range 20 {
			a, b, top := w.register(t, fmt.Sprintf("a%d", i)), w.register(t, fmt.Sprintf("b%d", i)), w.register(t, fmt.Sprintf("c%d", i))
			var wg sync.WaitGroup
			var lower, upper error
			wg.Go(func() { lower = w.r.SetParent(w.ctx, a.ID, &b.ID, "1") })
			wg.Go(func() { upper = w.r.SetParent(w.ctx, b.ID, &top.ID, "1") })
			wg.Wait()
			require.True(t, lower != nil || upper != nil, "round %d", i)
			chained := c.Device.GetX(w.ctx, a.ID).ParentID != nil && c.Device.GetX(w.ctx, b.ID).ParentID != nil
			require.False(t, chained, "round %d: %v, %v", i, lower, upper)
		}
	})
}

// Whoever holds the connection has reached the device at its old place only.
func TestMovedDeviceIsOffline(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, devicetest.Options())
		w.preregister()
		gw, d := w.register(t, "gw"), w.register(t, "m")
		online := func() bool {
			row := s.Client(w.ctx).Device.GetX(w.ctx, d.ID)
			require.Equal(t, row.Online, row.ConnectionID != nil)
			return row.Online
		}
		for _, to := range []struct {
			parent  *uuid.UUID
			address string
			online  bool
		}{{nil, "", true}, {&gw.ID, "1", false}, {&gw.ID, "1", true}, {&gw.ID, "2", false}, {nil, "", false}} {
			s.Client(w.ctx).Device.UpdateOneID(d.ID).SetOnline(true).SetConnectionID("c").ExecX(w.ctx)
			require.NoError(t, w.r.SetParent(w.ctx, d.ID, to.parent, to.address))
			require.Equal(t, to.online, online(), "%+v", to)
		}

		require.NoError(t, w.r.SetParent(w.ctx, d.ID, &gw.ID, "3"))
		roster, err := w.r.Roster(w.ctx, gw.ID)
		require.NoError(t, err)
		require.Len(t, roster, 1)
		require.Equal(t, []string{"m", "3"}, []string{roster[0].DeviceKey, roster[0].Address})
		require.NotEmpty(t, roster[0].Edges.Product.Key)
		require.NotEmpty(t, roster[0].TenantID)
	})
}
