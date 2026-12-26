package push

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/push/fake"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/push/jpush"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func TestSendersFollowTheSetUp(t *testing.T) {
	s := storetest.New(t)
	ctx := storetest.Tenant(t, s)
	dir := t.TempDir()
	resolve := Senders(s, func(*ent.ProviderCredential) (string, error) { return "secret", nil },
		channel.Env{DataDir: dir})

	none, err := resolve(ctx, channel.APNs)
	require.NoError(t, err)
	require.Nil(t, none)

	add := func(provider string, config map[string]any) {
		s.Client(ctx).ProviderCredential.Create().SetKind(providercredential.KindPush).SetProvider(provider).
			SetName(provider + uuid.NewString()).SetConfig(config).SetSecret([]byte("sealed")).SaveX(ctx)
	}
	add("jpush", map[string]any{"app_key": "k"})
	own, err := resolve(ctx, channel.JPush)
	require.NoError(t, err)
	require.NotNil(t, own)
	again, err := resolve(ctx, channel.JPush)
	require.NoError(t, err)
	require.Same(t, own, again, "opened once")
	none, err = resolve(ctx, channel.FCM)
	require.NoError(t, err)
	require.Nil(t, none, "one channel does not serve another")

	// The development sender serves what has no set-up of its own.
	add(fake.Name, map[string]any{})
	dev, err := resolve(ctx, channel.FCM)
	require.NoError(t, err)
	require.Equal(t, channel.Sent, dev.Send(context.Background(), channel.Message{Token: "planted-token", Title: "t",
		Data: map[string]string{"kind": "alarm"}, TTL: time.Hour}).Status)
	raw, err := os.ReadFile(filepath.Join(dir, fake.File))
	require.NoError(t, err)
	require.NotContains(t, string(raw), "planted")
	require.True(t, json.Valid(raw[:len(raw)-1]))

	// Another tenant without the platform's services has none.
	none, err = resolve(storetest.Tenant(t, s), channel.JPush)
	require.NoError(t, err)
	require.Nil(t, none)
	_, err = resolve(tenancy.Bypass(context.Background(), tenancy.Background), channel.JPush)
	require.Error(t, err)
}
