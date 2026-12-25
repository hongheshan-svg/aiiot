package downlink

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func answer(t *testing.T, b bus.Bus, tenant, device uuid.UUID, rs ...Response) {
	t.Helper()
	i := 0
	sub, err := b.Subscribe(Subject(tenant, device), func(m *bus.Msg) {
		data, _ := json.Marshal(rs[min(i, len(rs)-1)])
		i++
		_ = m.Respond(data)
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Unsubscribe() })
}

func TestCodes(t *testing.T) {
	b := infratest.NewBus()
	c := NewClient(b)
	tenant := uuid.New()
	ctx := tenancy.WithTenant(t.Context(), tenant)
	for code, want := range map[Code]error{
		CodeOffline: ErrOffline, CodeLost: ErrOffline, CodeTimeout: ErrTimeout, CodeBusy: ErrBusy,
		CodeUnsupported: core.ErrUnsupported, CodeFailed: ErrFailed, "newer": ErrFailed,
	} {
		d := uuid.New()
		answer(t, b, tenant, d, Response{Code: code})
		require.ErrorIs(t, c.Send(ctx, d, core.Emotion{Name: "happy"}), want, code)
	}

	d := uuid.New()
	answer(t, b, tenant, d, Response{Code: CodeOffline}, Response{})
	require.NoError(t, c.Send(ctx, d, core.Emotion{Name: "happy"}), "retried")
	_, err := c.Call(ctx, d, core.ServiceCall{Service: "x"})
	require.ErrorIs(t, err, ErrFailed, "no reply in the answer")
}

func TestOfflineAndRetry(t *testing.T) {
	b := infratest.NewBus()
	c := NewClient(b)
	tenant, d := uuid.New(), uuid.New()
	ctx := tenancy.WithTenant(t.Context(), tenant)
	start := time.Now()
	require.ErrorIs(t, c.Send(ctx, d, core.Emotion{}), ErrOffline)
	require.Less(t, time.Since(start), 2*retryFor)

	time.AfterFunc(retryFirst, func() {
		_, _ = b.Subscribe(Subject(tenant, d), func(m *bus.Msg) { _ = m.Respond([]byte(`{}`)) })
	})
	require.NoError(t, c.Send(ctx, d, core.Emotion{}), "a device that connects meanwhile is reached")
}

func TestTimeoutAndCancel(t *testing.T) {
	b := infratest.NewBus()
	c := NewClient(b)
	tenant, d := uuid.New(), uuid.New()
	ctx := tenancy.WithTenant(t.Context(), tenant)
	got := make(chan Request, 2)
	_, err := b.Subscribe(Subject(tenant, d), func(m *bus.Msg) { // never answers
		var r Request
		_ = json.Unmarshal(m.Data, &r)
		got <- r
	})
	require.NoError(t, err)
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	_, err = c.Call(short, d, core.ServiceCall{Service: "x"})
	require.ErrorIs(t, err, ErrTimeout)
	r := <-got
	require.Equal(t, OpCall, r.Op)
	require.InDelta(t, 25, r.TimeoutMS, 25, "the node knows how long the caller waits")

	gone, stop := context.WithCancel(ctx)
	time.AfterFunc(20*time.Millisecond, stop)
	require.ErrorIs(t, c.Send(gone, d, core.Emotion{}), context.Canceled)
}

func TestNeedsTenantAndTravellingMessage(t *testing.T) {
	c := NewClient(infratest.NewBus())
	require.ErrorIs(t, c.Send(t.Context(), uuid.New(), core.Emotion{}), tenancy.ErrNoScope)
	require.ErrorIs(t, c.Send(tenancy.Bypass(t.Context(), tenancy.Background), uuid.New(), core.Emotion{}), tenancy.ErrNoScope)
	require.Error(t, c.Send(tenancy.WithTenant(t.Context(), uuid.New()), uuid.New(), core.MediaFrame{}))
}
