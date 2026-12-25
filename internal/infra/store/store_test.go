package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/activationcode"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceproductsetting"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func TestOpenErrors(t *testing.T) {
	const secret = "hunter2"
	for _, c := range []config.Store{
		{Driver: "oracle"},
		{Driver: config.StoreSQLite},
		{Driver: config.StoreSQLite, DSN: ":memory:"},
		{Driver: config.StoreSQLite, DSN: "file:x.db?_pragma=foreign_keys(0)"},
		{Driver: config.StorePostgres, DSN: "postgres://u:" + secret + "@localhost:1/x?connect_timeout=1"},
		{Driver: config.StorePostgres, DSN: "postgres://u:" + secret + "@localhost:port/x"},
		{Driver: config.StorePostgres, DSN: "host=localhost password=" + secret + " port=x"},
	} {
		s, err := store.Open(t.Context(), c, driver.Env{})
		require.Error(t, err, c.DSN)
		require.Nil(t, s)
		require.NotContains(t, err.Error(), secret)
	}
}

func TestZeroStore(t *testing.T) {
	var s store.Store
	require.Error(t, s.Ping(t.Context()))
	require.NoError(t, s.Close())
}

func TestDefaultPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "odd ?#%41 name")
	s, err := store.Open(t.Context(), config.Store{Driver: config.StoreSQLite}, driver.Env{DataDir: dir})
	require.NoError(t, err)
	require.NoError(t, s.Ping(t.Context()))
	fi, err := os.Stat(filepath.Join(dir, "aiiot.db"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
	require.NoError(t, s.Close())
	require.Error(t, s.Ping(t.Context()))
}

func TestRoundTrip(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		c := s.Client(ctx)
		require.NoError(t, s.Ping(ctx))

		p := newProduct(c).SetCapabilities([]string{"voice", "ota"}).SetBoardTypes([]string{"esp-box"}).
			SetThingModel(json.RawMessage(`{"properties":[{"id":"volume","max":9007199254740993}]}`)).SaveX(ctx)
		require.EqualValues(t, 7, p.ID.Version())
		got := c.Product.GetX(ctx, p.ID)
		require.Equal(t, p.CreatedAt, got.CreatedAt)
		require.Equal(t, time.UTC, got.CreatedAt.Location())
		require.Equal(t, []string{"voice", "ota"}, got.Capabilities)
		require.JSONEq(t, string(p.ThingModel), string(got.ThingModel))
		require.Contains(t, string(got.ThingModel), "9007199254740993")

		d := c.Device.Create().SetProduct(p).SetDeviceKey("k").SetMetadata(map[string]any{"a": "b"}).SaveX(ctx)
		sh := c.DeviceShadow.Create().SetDevice(d).SetReported(map[string]json.RawMessage{"volume": json.RawMessage("60")}).SaveX(ctx)
		require.Equal(t, "60", string(c.DeviceShadow.GetX(ctx, sh.ID).Reported["volume"]))

		// Times from any zone compare as instants, at any precision.
		base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		east := time.FixedZone("east", 8*3600)
		for i, at := range []time.Time{base, base.Add(100 * time.Millisecond).In(east), base.Add(time.Second)} {
			c.Device.Create().SetProduct(p).SetDeviceKey(fmt.Sprint(i)).SetLastSeenAt(at).ExecX(ctx)
		}
		require.Equal(t, 1, c.Device.Query().Where(device.LastSeenAtLT(base.Add(time.Millisecond).In(east))).CountX(ctx))
		require.Equal(t, 2, c.Device.Query().Where(device.LastSeenAtLTE(base.Add(100*time.Millisecond))).CountX(ctx))
		require.True(t, base.Equal(*c.Device.Query().Where(device.DeviceKey("0")).OnlyX(ctx).LastSeenAt))
	})
}

func TestSecretsDoNotPrint(t *testing.T) {
	s := storetest.New(t)
	ctx := storetest.Tenant(t, s)
	c := s.Client(ctx)
	const secret = "hunter2"
	u := c.EndUser.Create().SetPhone("1").SetPasswordHash(secret).SaveX(ctx)
	exp := time.Now()
	admin := c.AdminUser.Create().SetUsername("a").SetRole("viewer").SetPasswordHash(secret).SaveX(ctx)
	for _, v := range []any{
		u, admin,
		c.ProviderCredential.Create().SetKind("llm").SetProvider("p").SetName("n").SetSecret([]byte(secret)).SaveX(ctx),
		c.RefreshToken.Create().SetUser(u).SetTokenHash(secret).SetFamilyID(store.NewID()).SetExpiresAt(exp).SaveX(ctx),
		c.AdminRefreshToken.Create().SetAdminUser(admin).SetTokenHash(secret).SetFamilyID(store.NewID()).SetExpiresAt(exp).SaveX(ctx),
	} {
		b, err := json.Marshal(v)
		require.NoError(t, err)
		for _, out := range []string{fmt.Sprint(v), string(b)} {
			require.NotContains(t, out, secret)
			require.NotContains(t, out, "104 117 110") // as bytes
			require.NotContains(t, out, "aHVudGVy")    // as base64
		}
	}
}

func TestUniqueness(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		a, b := newFixture(t, s), newFixture(t, s)
		c, free := s.Client(a.ctx), bypass(t)
		dup := func(err error) {
			t.Helper()
			require.True(t, store.IsDuplicate(err), "%v", err)
			require.False(t, store.IsBadReference(err))
		}
		later := time.Now().Add(10 * time.Minute)

		// Global.
		c.Brand.Create().SetAppKey("app").SetName("A").SetCustomDomain("a.example").ExecX(a.ctx)
		c.Brand.Create().SetAppKey("app2").SetName("A").ExecX(a.ctx)
		c.Brand.Create().SetAppKey("app3").SetName("A").ExecX(a.ctx) // several without a domain
		dup(c.Brand.Create().SetAppKey("app").SetName("B").Exec(b.ctx))
		dup(c.Brand.Create().SetAppKey("app4").SetName("B").SetCustomDomain("a.example").Exec(b.ctx))
		dup(newProduct(c).SetKey(a.product.Key).Exec(b.ctx))
		c.AdminUser.Create().SetUsername("bob").SetPasswordHash("h").SetRole("viewer").ExecX(a.ctx)
		dup(c.AdminUser.Create().SetUsername("bob").SetPasswordHash("h").SetRole("viewer").Exec(b.ctx))
		dup(c.Tenant.Create().SetName("x").SetSlug(c.Tenant.GetX(free, a.tenant).Slug).Exec(free))

		// Per tenant. Both fixtures already share a phone number.
		dup(c.EndUser.Create().SetPhone(*a.user.Phone).Exec(a.ctx))
		c.EndUser.Create().SetEmail("x@example.com").ExecX(a.ctx)
		dup(c.EndUser.Create().SetEmail("x@example.com").Exec(a.ctx))
		c.EndUser.Create().SetEmail("x@example.com").ExecX(b.ctx)
		require.True(t, ent.IsValidationError(c.EndUser.Create().SetEmail("X@example.com").Exec(a.ctx)))
		require.True(t, ent.IsConstraintError(c.EndUser.Create().Exec(a.ctx)), "neither phone nor email")
		a.user.Update().SetStatus("deleted").ClearPhone().ExecX(a.ctx)
		c.EndUser.Create().SetPhone(*a.user.Phone).ExecX(a.ctx) // registering again

		// Per product.
		dup(c.Device.Create().SetProduct(a.product).SetDeviceKey(a.device.DeviceKey).Exec(a.ctx))
		p2 := newProduct(c).SetIsDefault(true).SaveX(a.ctx)
		c.Device.Create().SetProduct(p2).SetDeviceKey(a.device.DeviceKey).ExecX(a.ctx)
		dup(newProduct(c).SetIsDefault(true).Exec(a.ctx))
		newProduct(c).SetIsDefault(true).ExecX(b.ctx)

		// One owner per device, one binding per user.
		u := c.EndUser.Create().SetPhone("2").SaveX(a.ctx)
		dup(c.DeviceBinding.Create().SetDevice(a.device).SetUser(u).SetRole("owner").Exec(a.ctx))
		c.DeviceBinding.Create().SetDevice(a.device).SetUser(u).SetRole("member").ExecX(a.ctx)
		dup(c.DeviceBinding.Create().SetDevice(a.device).SetUser(u).SetRole("member").Exec(a.ctx))

		// Codes, while unused.
		code := func(ctx context.Context, d *ent.Device, code string) error {
			return c.ActivationCode.Create().SetDevice(d).SetCode(code).SetExpiresAt(later).Exec(ctx)
		}
		d2 := c.Device.Create().SetProduct(a.product).SetDeviceKey("d2").SaveX(a.ctx)
		require.NoError(t, code(a.ctx, a.device, "123456"))
		dup(code(a.ctx, d2, "123456"))
		dup(code(a.ctx, a.device, "654321"))
		require.NoError(t, code(b.ctx, b.device, "123456"))
		c.ActivationCode.Update().Where(activationcode.Code("123456")).SetUsedAt(time.Now()).SetUsedBy(u.ID).ExecX(a.ctx)
		require.NoError(t, code(a.ctx, d2, "123456"))

		cred := func(kind providercredential.Kind, name string, def bool) error {
			return c.ProviderCredential.Create().SetKind(kind).SetProvider("p").SetName(name).SetIsDefault(def).Exec(a.ctx)
		}
		require.NoError(t, cred("llm", "one", true))
		require.NoError(t, cred("llm", "two", false))
		require.NoError(t, cred("tts", "one", true))
		dup(cred("llm", "three", true))
		dup(cred("llm", "two", false))

		usage := func() error {
			return c.UsageRecord.Create().SetDeviceID(a.device.ID).SetDay("2026-12-25").Exec(a.ctx)
		}
		require.NoError(t, usage())
		dup(usage())
	})
}

func TestDeletes(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		f := newFixture(t, s)
		c := s.Client(f.ctx)

		// A group with devices or child groups stays.
		child := c.DeviceGroup.Create().SetName("Room").SetParent(f.group).SaveX(f.ctx)
		require.True(t, store.IsBadReference(c.DeviceGroup.DeleteOne(f.group).Exec(f.ctx)))
		c.DeviceGroup.DeleteOne(child).ExecX(f.ctx)
		require.True(t, store.IsBadReference(c.DeviceGroup.DeleteOne(f.group).Exec(f.ctx)), "a device")

		// An agent in use cannot go until it is cleared everywhere.
		err := c.Agent.DeleteOne(f.agent).Exec(f.ctx)
		require.True(t, store.IsBadReference(err), "%v", err)
		require.NoError(t, s.WithTx(f.ctx, func(ctx context.Context, c *ent.Client) error {
			c.VoiceDeviceSetting.Update().Where(voicedevicesetting.AgentID(f.agent.ID)).ClearAgentID().ExecX(ctx)
			c.VoiceProductSetting.Update().Where(voiceproductsetting.DefaultAgentID(f.agent.ID)).ClearDefaultAgentID().ExecX(ctx)
			c.ChatSession.Update().Where(chatsession.AgentID(f.agent.ID)).ClearAgentID().ExecX(ctx)
			return c.Agent.DeleteOne(f.agent).Exec(ctx)
		}))
		err = c.Product.DeleteOne(f.product).Exec(f.ctx)
		require.True(t, store.IsBadReference(err), "%v", err)

		c.DeviceShadow.Create().SetDevice(f.device).ExecX(f.ctx)
		c.UsageRecord.Create().SetDeviceID(f.device.ID).SetDay("2026-12-25").SetTtsChars(5).ExecX(f.ctx)
		c.Device.DeleteOne(f.device).ExecX(f.ctx)
		require.Zero(t, c.ChatMessage.Query().CountX(f.ctx))
		require.Zero(t, c.DeviceBinding.Query().CountX(f.ctx))
		require.Zero(t, c.DeviceShadow.Query().CountX(f.ctx))
		require.Zero(t, c.VoiceDeviceSetting.Query().CountX(f.ctx))
		require.Zero(t, c.PendingCommand.Query().CountX(f.ctx))
		require.Equal(t, 1, c.UsageRecord.Query().CountX(f.ctx))

		// Now the group and the product are free, and take their settings along.
		c.DeviceGroup.DeleteOne(f.group).ExecX(f.ctx)
		require.Equal(t, 1, c.VoiceProductSetting.Query().CountX(f.ctx))
		c.Product.DeleteOne(f.product).ExecX(f.ctx)
		require.Zero(t, c.VoiceProductSetting.Query().CountX(f.ctx))
	})
}

func TestWithTx(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		boom := errors.New("boom")
		add := func(ctx context.Context) error { return newProduct(s.Client(ctx)).Exec(ctx) }
		count := func() int { return s.Client(ctx).Product.Query().CountX(ctx) }

		require.NoError(t, s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
			require.NoError(t, add(ctx))
			require.Equal(t, 1, c.Product.Query().CountX(ctx), "sees its own writes")
			return s.WithTx(ctx, func(ctx context.Context, _ *ent.Client) error { return add(ctx) })
		}))
		require.Equal(t, 2, count())

		require.ErrorIs(t, s.WithTx(ctx, func(ctx context.Context, _ *ent.Client) error {
			return errors.Join(add(ctx), boom)
		}), boom)
		require.PanicsWithValue(t, "boom", func() {
			_ = s.WithTx(ctx, func(ctx context.Context, _ *ent.Client) error {
				require.NoError(t, add(ctx))
				panic("boom")
			})
		})
		require.ErrorContains(t, s.WithTx(ctx, func(ctx context.Context, _ *ent.Client) error {
			require.NoError(t, add(ctx))
			_ = s.WithTx(ctx, func(context.Context, *ent.Client) error { return boom })
			return nil
		}), "nested WithTx failed")
		require.Equal(t, 2, count())

		// The plain client inside a transaction would deadlock on SQLite.
		plain := s.Client(ctx)
		var leaked context.Context
		require.NoError(t, s.WithTx(ctx, func(ctx context.Context, _ *ent.Client) error {
			leaked = ctx
			require.ErrorContains(t, newProduct(plain).Exec(ctx), "plain client")
			_, err := plain.Product.Query().Count(ctx)
			require.ErrorContains(t, err, "plain client")
			_, err = plain.Tx(ctx)
			require.ErrorContains(t, err, "plain client")
			return nil
		}))
		require.Error(t, add(leaked), "transaction is over")
		require.Equal(t, 2, count())
	})
}

// hammer writes from many goroutines, some in read-modify-write transactions
// on one row, while others read.
func hammer(ctx context.Context, stores []*store.Store, shadow uuid.UUID, workers, rounds int) error {
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for w := range workers {
		s := stores[w%len(stores)]
		wg.Go(func() {
			for range rounds {
				err := s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
					sh, err := c.DeviceShadow.Get(ctx, shadow)
					if err != nil {
						return err
					}
					n, err := c.DeviceShadow.Update().Where(deviceshadow.ID(shadow), deviceshadow.Version(sh.Version)).SetVersion(sh.Version + 1).Save(ctx)
					if err == nil && n != 1 {
						err = errors.New("lost the write lock")
					}
					return err
				})
				if err == nil {
					err = newProduct(s.Client(ctx)).Exec(ctx)
				}
				if err == nil {
					_, err = s.Client(ctx).Product.Query().Count(ctx)
				}
				if err != nil {
					errs <- err
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	return <-errs
}

func TestSQLiteConcurrentWriters(t *testing.T) {
	s := storetest.New(t)
	f := newFixture(t, s)
	sh := s.Client(f.ctx).DeviceShadow.Create().SetDevice(f.device).SaveX(f.ctx)
	const workers, rounds = 32, 20
	require.NoError(t, hammer(f.ctx, []*store.Store{s}, sh.ID, workers, rounds))
	require.EqualValues(t, workers*rounds, s.Client(f.ctx).DeviceShadow.GetX(f.ctx, sh.ID).Version)
	require.Equal(t, 1+workers*rounds, s.Client(f.ctx).Product.Query().CountX(f.ctx))
}

// Several processes open an empty database at once and then write to it, as
// with a command line tool next to the server.
func TestSQLiteProcesses(t *testing.T) {
	const env = "AIIOT_TEST_SQLITE_CHILD"
	const processes, rounds = 4, 25
	open := func(path string) *store.Store {
		s, err := store.Open(t.Context(), config.Store{Driver: config.StoreSQLite, DSN: config.DSN(path)}, driver.Env{})
		require.NoError(t, err)
		return s
	}
	if path := os.Getenv(env); path != "" {
		s := open(path)
		ctx := storetest.Tenant(t, s)
		for range rounds {
			require.NoError(t, s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
				return newProduct(c).Exec(ctx)
			}))
		}
		require.NoError(t, s.Close())
		return
	}
	path := filepath.Join(t.TempDir(), "shared.db")
	var wg sync.WaitGroup
	for range processes {
		wg.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestSQLiteProcesses$")
			cmd.Env = append(os.Environ(), env+"="+path)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%v\n%s", err, out)
			}
		})
	}
	wg.Wait()
	s := open(path)
	defer s.Close()
	ctx := tenancy.Bypass(t.Context(), tenancy.Background)
	require.Equal(t, processes, s.Client(ctx).Tenant.Query().CountX(ctx))
	require.Equal(t, processes*rounds, s.Client(ctx).Product.Query().CountX(ctx))
}
