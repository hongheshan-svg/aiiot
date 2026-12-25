package store_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/brand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/migrations"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// fixture is one tenant with a row in the tables the tests walk through.
type fixture struct {
	ctx     context.Context
	tenant  uuid.UUID
	user    *ent.EndUser
	agent   *ent.Agent
	product *ent.Product
	device  *ent.Device
	session *ent.ChatSession
}

func newFixture(t *testing.T, s *store.Store) fixture {
	t.Helper()
	ctx := storetest.Tenant(t, s)
	c := s.Client(ctx)
	f := fixture{ctx: ctx}
	f.tenant, _ = tenancy.Tenant(ctx)
	f.user = c.EndUser.Create().SetPhone("+8613800000000").SaveX(ctx)
	f.agent = c.Agent.Create().SetName("Bear").SetIsTemplate(true).SaveX(ctx)
	f.product = newProduct(c).SetDefaultAgent(f.agent).SaveX(ctx)
	f.device = c.Device.Create().SetProduct(f.product).SetDeviceKey(store.NewID().String()).SetAgent(f.agent).SaveX(ctx)
	c.DeviceBinding.Create().SetDevice(f.device).SetUser(f.user).SetRole(devicebinding.RoleOwner).ExecX(ctx)
	f.session = c.ChatSession.Create().SetDevice(f.device).SetAgent(f.agent).SetUser(f.user).SaveX(ctx)
	c.ChatMessage.Create().SetSession(f.session).SetRole("user").SetText("hi").ExecX(ctx)
	return f
}

func newProduct(c *ent.Client) *ent.ProductCreate {
	return c.Product.Create().SetKey(store.NewID().String()).SetName("Toy").
		SetCategory(product.CategoryAiToy).SetProtocol(product.ProtocolXiaozhi)
}

func bypass(t testing.TB) context.Context { return tenancy.Bypass(t.Context(), tenancy.Background) }

// entities calls fn for every entity client, so that new ones are covered.
func entities(t *testing.T, c *ent.Client, fn func(t *testing.T, name string, entity reflect.Value)) {
	t.Helper()
	v, n := reflect.ValueOf(c).Elem(), 0
	for i := range v.NumField() {
		if f := v.Type().Field(i); f.IsExported() && v.Field(i).Kind() == reflect.Pointer && v.Field(i).MethodByName("Query").IsValid() {
			n++
			fn(t, f.Name, v.Field(i))
		}
	}
	tables, err := migrations.Tables()
	require.NoError(t, err)
	require.Equal(t, len(tables), n, "number of entities")
}

// call invokes entity.builder().method(ctx) and returns the error.
func call(entity reflect.Value, builder, method string, ctx context.Context) error {
	b := entity.MethodByName(builder).Call(nil)[0]
	out := b.MethodByName(method).Call([]reflect.Value{reflect.ValueOf(ctx)})
	err, _ := out[len(out)-1].Interface().(error)
	return err
}

func TestFailsClosed(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		f := newFixture(t, s)
		scopes := map[error]context.Context{
			tenancy.ErrNoScope:      t.Context(),
			tenancy.ErrInvalidScope: tenancy.WithTenant(f.ctx, store.NewID()),
		}
		for want, ctx := range scopes {
			c := s.Client(ctx)
			entities(t, c, func(t *testing.T, name string, e reflect.Value) {
				for _, m := range []string{"All", "Count", "Exist", "IDs", "First", "Only"} {
					require.ErrorIs(t, call(e, "Query", m, ctx), want, "%s query %s", name, m)
				}
				require.ErrorIs(t, call(e, "Create", "Save", ctx), want, "%s create", name)
				require.ErrorIs(t, call(e, "Update", "Save", ctx), want, "%s update", name)
				require.ErrorIs(t, call(e, "Delete", "Exec", ctx), want, "%s delete", name)
			})
			_, err := c.Device.Get(ctx, f.device.ID)
			require.ErrorIs(t, err, want)
			_, err = c.Device.CreateBulk(c.Device.Create(), c.Device.Create()).Save(ctx)
			require.ErrorIs(t, err, want)
			_, err = c.Device.UpdateOneID(f.device.ID).SetName("x").Save(ctx)
			require.ErrorIs(t, err, want)
			require.ErrorIs(t, c.Device.DeleteOneID(f.device.ID).Exec(ctx), want)
			_, err = f.device.QueryProduct().Only(ctx)
			require.ErrorIs(t, err, want)
			_, err = c.Device.Query().GroupBy(device.FieldStatus).Strings(ctx)
			require.ErrorIs(t, err, want)
			_, err = c.Device.Query().Select(device.FieldName).Strings(ctx)
			require.ErrorIs(t, err, want)
			require.ErrorIs(t, s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
				return c.Device.Update().SetName("x").Exec(ctx)
			}), want)
		}
		require.Empty(t, s.Client(f.ctx).Device.GetX(f.ctx, f.device.ID).Name)
	})
}

// Every table but tenants must carry the mixin.
func TestEveryTableIsScoped(t *testing.T) {
	tables, err := migrations.Tables()
	require.NoError(t, err)
	for _, table := range tables {
		_, ok := table.Column("tenant_id")
		require.Equal(t, table.Name != "tenants", ok, table.Name)
		for _, fk := range table.ForeignKeys {
			if _, scoped := fk.RefTable.Column("tenant_id"); scoped {
				composite := len(fk.Columns) == 2 && fk.Columns[0].Name == "tenant_id"
				require.True(t, composite || table.Name == "admin_refresh_tokens", fk.Symbol)
			}
		}
	}
}

func TestReadsStayInTenant(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		a, b := newFixture(t, s), newFixture(t, s)
		c := s.Client(a.ctx)

		require.Equal(t, 2, c.Device.Query().CountX(bypass(t)))
		require.Equal(t, a.device.ID, c.Device.Query().OnlyIDX(a.ctx))
		require.Equal(t, 1, c.Device.Query().Where(device.Or(device.ID(b.device.ID), device.ID(a.device.ID))).CountX(a.ctx))
		_, err := c.Device.Get(a.ctx, b.device.ID)
		require.True(t, ent.IsNotFound(err), "%v", err)
		require.Equal(t, a.tenant, c.Tenant.Query().OnlyIDX(a.ctx))
		require.Equal(t, a.tenant, c.Device.Query().QueryTenant().OnlyIDX(a.ctx))

		// From an entity of the other tenant.
		require.Zero(t, b.device.QueryProduct().CountX(a.ctx))
		require.Zero(t, b.device.QueryBindings().CountX(a.ctx))
		require.Zero(t, c.Device.QueryProduct(b.device).CountX(a.ctx))
		require.Zero(t, b.session.QueryMessages().CountX(a.ctx))
		// Over several edges, starting from everything the tenant may see.
		require.Equal(t, []uuid.UUID{a.user.ID}, c.Product.Query().QueryDevices().QueryBindings().QueryUser().IDsX(a.ctx))

		p := c.Product.Query().WithDevices(func(q *ent.DeviceQuery) { q.WithBindings().WithAgent() }).OnlyX(a.ctx)
		require.Len(t, p.Edges.Devices, 1)
		require.Equal(t, a.device.ID, p.Edges.Devices[0].ID)
		require.Len(t, p.Edges.Devices[0].Edges.Bindings, 1)
		require.Equal(t, a.agent.ID, p.Edges.Devices[0].Edges.Agent.ID)

		require.Zero(t, c.Device.Query().Where(device.HasBindingsWith(devicebinding.UserID(b.user.ID))).CountX(a.ctx))
		require.Equal(t, 1, c.Device.Query().Where(device.HasBindingsWith(devicebinding.UserID(a.user.ID))).CountX(a.ctx))
	})
}

func TestWritesStayInTenant(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		a, b := newFixture(t, s), newFixture(t, s)
		c := s.Client(a.ctx)

		_, err := c.Voice.Create().SetTenantID(b.tenant).SetProvider("p").SetProviderVoiceID("v").SetName("n").Save(a.ctx)
		require.ErrorIs(t, err, tenancy.ErrCrossTenant)
		_, err = c.EndUser.CreateBulk(
			c.EndUser.Create().SetPhone("1"),
			c.EndUser.Create().SetPhone("2").SetTenantID(b.tenant),
		).Save(a.ctx)
		require.ErrorIs(t, err, tenancy.ErrCrossTenant)
		require.Equal(t, 1, c.EndUser.Query().CountX(a.ctx))
		require.Equal(t, a.tenant, c.EndUser.Create().SetPhone("3").SetTenantID(a.tenant).SaveX(a.ctx).TenantID)

		err = c.Device.UpdateOneID(b.device.ID).SetName("stolen").Exec(a.ctx)
		require.True(t, ent.IsNotFound(err), "%v", err)
		err = b.device.Update().SetName("stolen").Exec(a.ctx)
		require.True(t, ent.IsNotFound(err), "%v", err)
		err = b.device.Update().ClearAgent().Exec(a.ctx)
		require.True(t, ent.IsNotFound(err), "%v", err)
		require.Zero(t, c.Device.Update().Where(device.ID(b.device.ID)).SetName("stolen").SaveX(a.ctx))
		require.Equal(t, 1, c.Device.Update().SetName("mine").SaveX(a.ctx))
		require.Equal(t, 1, c.Device.Update().Where(device.Or(device.NameNEQ("x"), device.ID(b.device.ID))).SetIP("1.1.1.1").SaveX(a.ctx))

		err = c.ChatSession.DeleteOneID(b.session.ID).Exec(a.ctx)
		require.True(t, ent.IsNotFound(err), "%v", err)
		err = c.ChatSession.DeleteOne(b.session).Exec(a.ctx)
		require.True(t, ent.IsNotFound(err), "%v", err)
		require.Zero(t, c.ChatMessage.Delete().Where().ExecX(tenancy.WithTenant(t.Context(), store.NewID())))
		require.Equal(t, 1, c.ChatMessage.Delete().ExecX(a.ctx))

		got := c.Device.GetX(b.ctx, b.device.ID)
		require.Empty(t, got.Name)
		require.Equal(t, b.agent.ID, *got.AgentID)
		require.Equal(t, 1, c.ChatMessage.Query().CountX(b.ctx))
		require.Equal(t, 1, c.ChatSession.Query().CountX(b.ctx))

		// Tenants are not for tenants to change.
		require.ErrorIs(t, c.Tenant.UpdateOneID(a.tenant).SetName("x").Exec(a.ctx), tenancy.ErrCrossTenant)
		require.ErrorIs(t, c.Tenant.Create().SetName("x").SetSlug("x").Exec(a.ctx), tenancy.ErrCrossTenant)
		_, err = c.Tenant.Delete().Exec(a.ctx)
		require.ErrorIs(t, err, tenancy.ErrCrossTenant)
	})
}

// References into another tenant are refused by the database, also when the
// writer runs under a bypass.
func TestReferencesStayInTenant(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		a, b := newFixture(t, s), newFixture(t, s)
		c, free := s.Client(a.ctx), bypass(t)
		for name, err := range map[string]error{
			"create by id":     c.Device.Create().SetProductID(b.product.ID).SetDeviceKey("k").Exec(a.ctx),
			"create by edge":   c.ChatSession.Create().SetDevice(b.device).Exec(a.ctx),
			"optional edge":    c.ChatSession.Create().SetDevice(a.device).SetAgent(b.agent).Exec(a.ctx),
			"update one":       a.device.Update().SetAgentID(b.agent.ID).Exec(a.ctx),
			"bulk update":      c.Device.Update().SetProductID(b.product.ID).Exec(a.ctx),
			"binding":          c.DeviceBinding.Create().SetDevice(a.device).SetUser(b.user).SetRole("member").Exec(a.ctx),
			"bypass create":    c.ChatMessage.Create().SetTenantID(a.tenant).SetSession(b.session).SetRole("user").Exec(free),
			"bypass update":    c.Device.UpdateOneID(a.device.ID).SetAgent(b.agent).Exec(free),
			"create bulk":      c.ChatMessage.CreateBulk(c.ChatMessage.Create().SetSession(b.session).SetRole("user")).Exec(a.ctx),
			"many from parent": c.ChatSession.Create().SetDevice(a.device).AddMessageIDs(b.session.QueryMessages().OnlyIDX(b.ctx)).Exec(a.ctx),
		} {
			require.True(t, ent.IsConstraintError(err), "%s: %v", name, err)
			if name != "many from parent" { // ent reports that one itself
				require.True(t, store.IsBadReference(err), "%s: %v", name, err)
			}
		}
		require.Equal(t, 1, c.ChatMessage.Query().CountX(b.ctx))
	})
}

func TestBypass(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		a, b := newFixture(t, s), newFixture(t, s)
		free := tenancy.Bypass(t.Context(), tenancy.DeviceBootstrap)
		c := s.Client(free)

		p := c.Product.Query().Where(product.Key(b.product.Key)).OnlyX(free)
		require.Equal(t, b.tenant, p.TenantID)
		c.Brand.Create().SetTenantID(a.tenant).SetAppKey("app-a").SetName("A").ExecX(free)
		require.Equal(t, a.tenant, c.Brand.Query().Where(brand.AppKey("app-a")).OnlyX(free).TenantID)

		// A bypass does not guess a tenant.
		err := c.Brand.Create().SetAppKey("app-x").SetName("X").Exec(free)
		require.True(t, ent.IsValidationError(err), "%v", err)
		// Narrowing.
		require.Equal(t, 1, c.Device.Query().CountX(tenancy.WithTenant(free, p.TenantID)))
	})
}

// Rows of the platform itself are invisible to tenants.
func TestPlatformRows(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx, free := storetest.Tenant(t, s), bypass(t)
		c := s.Client(ctx)
		root := c.AdminUser.Create().SetUsername("root").SetPasswordHash("h").SetRole("platform_admin").SaveX(free)
		require.Nil(t, root.TenantID)
		c.AdminRefreshToken.Create().SetAdminUser(root).SetTokenHash("r").SetFamilyID(store.NewID()).SetExpiresAt(root.CreatedAt).ExecX(free)
		c.AuditLog.Create().SetActorType("system").SetAction("boot").ExecX(free)

		staff := c.AdminUser.Create().SetUsername("staff").SetPasswordHash("h").SetRole("tenant_admin").SaveX(ctx)
		require.NotNil(t, staff.TenantID)
		require.Equal(t, staff.ID, c.AdminUser.Query().OnlyIDX(ctx))
		require.Zero(t, c.AuditLog.Query().CountX(ctx))
		require.Zero(t, c.AdminUser.Update().Where().SetStatus("disabled").SaveX(tenancy.WithTenant(t.Context(), store.NewID())))

		// A tenant cannot make itself a platform administrator.
		err := staff.Update().SetRole("platform_admin").Exec(ctx)
		require.True(t, ent.IsConstraintError(err), "%v", err)
		err = c.AdminUser.Create().SetUsername("evil").SetPasswordHash("h").SetRole("platform_admin").Exec(ctx)
		require.True(t, ent.IsConstraintError(err), "%v", err)

		c.AdminUser.DeleteOne(root).ExecX(free)
		require.Zero(t, c.AdminRefreshToken.Query().CountX(free))
	})
}
