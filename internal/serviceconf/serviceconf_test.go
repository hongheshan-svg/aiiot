package serviceconf_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify/fake"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

type world struct {
	t    *testing.T
	s    *store.Store
	ctx  context.Context
	root context.Context
}

func newWorld(t *testing.T, s *store.Store) *world {
	return &world{t: t, s: s, ctx: storetest.Tenant(t, s), root: tenancy.Bypass(t.Context(), tenancy.PlatformAdmin)}
}

func (w *world) allow(yes bool) {
	id, _ := tenancy.Tenant(w.ctx)
	w.s.Client(w.root).Tenant.UpdateOneID(id).SetPlatformServices(yes).ExecX(w.root)
}

// add stores a set-up of the tenant ctx is bound to, or of the platform.
func (w *world) add(ctx context.Context, kind service.Kind, name string, enabled, isDefault bool) uuid.UUID {
	return w.s.Client(ctx).ProviderCredential.Create().SetKind(serviceconf.Kind(kind)).SetProvider("fake").SetName(name).
		SetConfig(map[string]any{}).SetEnabled(enabled).SetIsDefault(isDefault).SaveX(ctx).ID
}

// use is whose set-up the tenant uses for kind, and which.
func (w *world) use(kind service.Kind) (serviceconf.Source, uuid.UUID) {
	w.t.Helper()
	sets, err := serviceconf.Load(w.ctx, w.s, kind)
	require.NoError(w.t, err)
	var id uuid.UUID
	if r := sets[kind].Default(); r != nil {
		id = r.ID
	}
	return sets[kind].Source, id
}

func (w *world) requireUse(kind service.Kind, source serviceconf.Source, id uuid.UUID) {
	w.t.Helper()
	gotSource, gotID := w.use(kind)
	require.Equal(w.t, source, gotSource, "%s", kind)
	require.Equal(w.t, id, gotID, "%s", kind)
}

func TestPrecedence(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w, other := newWorld(t, s), newWorld(t, s)
		none := uuid.Nil
		w.requireUse(service.LLM, serviceconf.None, none)

		platform := w.add(w.root, service.LLM, "p", true, false)
		platformDefault := w.add(w.root, service.LLM, "p2", true, true)
		w.requireUse(service.LLM, serviceconf.None, none) // not allowed
		w.allow(true)
		w.requireUse(service.LLM, serviceconf.Platform, platformDefault)
		other.requireUse(service.LLM, serviceconf.None, none)
		w.requireUse(service.Vision, serviceconf.Platform, platformDefault)

		// The platform's rows are not the tenant's to see.
		require.Zero(t, s.Client(w.ctx).ProviderCredential.Query().CountX(w.ctx))
		require.Zero(t, s.Client(w.ctx).ProviderCredential.Query().
			Where(providercredential.ID(platform)).CountX(w.ctx))

		// The tenant's own comes first, for vision too.
		own := w.add(w.ctx, service.LLM, "p", true, false)
		w.requireUse(service.LLM, serviceconf.Own, own)
		w.requireUse(service.Vision, serviceconf.Own, own)
		other.requireUse(service.LLM, serviceconf.None, none)

		// A platform model that sees does not take over from an own language model.
		seeing := w.add(w.root, service.Vision, "v", true, true)
		w.requireUse(service.Vision, serviceconf.Own, own)
		ownSeeing := w.add(w.ctx, service.Vision, "v", true, true)
		w.requireUse(service.Vision, serviceconf.Own, ownSeeing)

		// Switched off it is still the tenant's: nothing falls back.
		s.Client(w.ctx).ProviderCredential.UpdateOneID(own).SetEnabled(false).ExecX(w.ctx)
		w.requireUse(service.LLM, serviceconf.Own, none)

		s.Client(w.ctx).ProviderCredential.DeleteOneID(own).ExecX(w.ctx)
		s.Client(w.ctx).ProviderCredential.DeleteOneID(ownSeeing).ExecX(w.ctx)
		w.requireUse(service.LLM, serviceconf.Platform, platformDefault)
		w.requireUse(service.Vision, serviceconf.Platform, seeing)
		w.allow(false)
		w.requireUse(service.LLM, serviceconf.None, none)

		_, err := serviceconf.Load(context.Background(), s, service.LLM)
		require.Error(t, err, "no tenant")
		_, err = serviceconf.Load(w.root, s, service.LLM)
		require.Error(t, err, "a bypass is not a tenant")
	})
}

func TestSender(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		dir := t.TempDir()
		sent := func() string {
			b, err := os.ReadFile(filepath.Join(dir, fake.File))
			if errors.Is(err, os.ErrNotExist) {
				return ""
			}
			require.NoError(t, err)
			return string(b)
		}
		var fallback recorder
		sender := &serviceconf.Sender{Store: s, Env: notify.Env{DataDir: dir}, FallbackSMS: &fallback}
		code := notify.Code{Phone: "+8613800138000", Code: "123456"}
		mail := notify.Mail{To: "a@example.com", Subject: "s", Text: "t"}

		require.True(t, sender.SMSAvailable(w.ctx))
		require.NoError(t, sender.SendCode(w.ctx, code))
		require.Equal(t, 1, fallback.n)
		require.ErrorIs(t, sender.Send(w.ctx, mail), serviceconf.ErrNotConfigured)

		w.add(w.root, service.SMS, "p", true, true)
		w.add(w.root, service.Email, "p", true, true)
		w.allow(true)
		require.NoError(t, sender.SendCode(w.ctx, code))
		require.NoError(t, sender.Send(w.ctx, mail))
		require.Equal(t, 1, fallback.n)
		require.Contains(t, sent(), "123456")
		require.Contains(t, sent(), "a@example.com")

		w.add(w.ctx, service.SMS, "own", false, false)
		require.False(t, sender.SMSAvailable(w.ctx))
		require.ErrorIs(t, sender.SendCode(w.ctx, code), serviceconf.ErrNotConfigured)
		require.Equal(t, 1, fallback.n)
	})
}

type recorder struct{ n int }

func (r *recorder) SendCode(context.Context, notify.Code) error { r.n++; return nil }
