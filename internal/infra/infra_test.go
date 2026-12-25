package infra

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
)

type spyBus struct {
	*infratest.Bus
	closed *[]string
	ping   func(context.Context) error
}

func (b spyBus) Close() error { *b.closed = append(*b.closed, "bus"); return b.Bus.Close() }
func (b spyBus) Ping(ctx context.Context) error {
	if b.ping != nil {
		return b.ping(ctx)
	}
	return b.Bus.Ping(ctx)
}

type spyKV struct {
	*infratest.KV
	closed *[]string
	ping   error
}

func (s spyKV) Close() error               { *s.closed = append(*s.closed, "kv"); return nil }
func (s spyKV) Ping(context.Context) error { return s.ping }

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Load("", config.WithEnviron([]string{"AIIOT_DATA_DIR=" + t.TempDir()}))
	require.NoError(t, err)
	require.NoError(t, cfg.Prepare())
	return cfg
}

func testOpeners(t *testing.T, closed *[]string) openers {
	return openers{
		store: func(_ context.Context, _ config.Store, env driver.Env) (*store.Store, error) {
			require.NotNil(t, env.Logger)
			require.NotEmpty(t, env.DataDir)
			return &store.Store{}, nil
		},
		bus: func(_ context.Context, _ config.Bus, env bus.Env) (bus.Bus, error) {
			require.NotNil(t, env.Logger)
			require.Len(t, env.SigningKey, 32)
			require.NotEmpty(t, env.NodeID)
			return spyBus{Bus: infratest.NewBus(), closed: closed}, nil
		},
		kv: func(context.Context, config.KV, kv.Env) (kv.Store, error) {
			return spyKV{KV: infratest.NewKV(), closed: closed}, nil
		},
		blob: func(context.Context, config.Blob, blob.Env) (blob.Store, error) {
			return infratest.NewBlob("http://x"), nil
		},
		tsdb: func(_ context.Context, _ config.TSDB, env tsdb.Env) (tsdb.Store, error) {
			require.NotNil(t, env.Store)
			return nil, nil
		},
	}
}

func TestOpenAndClose(t *testing.T) {
	var closed []string
	inf, err := open(context.Background(), testConfig(t), testOpeners(t, &closed))
	require.NoError(t, err)
	require.NotNil(t, inf.Sealer)
	require.NotNil(t, inf.Blob)
	require.Empty(t, closed)
	require.NoError(t, inf.Close())
	require.Equal(t, []string{"kv", "bus"}, closed)
}

func TestOpenRollsBack(t *testing.T) {
	var closed []string
	o := testOpeners(t, &closed)
	boom := errors.New("boom")
	o.blob = func(context.Context, config.Blob, blob.Env) (blob.Store, error) { return nil, boom }
	inf, err := open(context.Background(), testConfig(t), o)
	require.Nil(t, inf)
	require.ErrorIs(t, err, boom)
	require.ErrorContains(t, err, "open blob")
	require.Equal(t, []string{"kv", "bus"}, closed)
}

func TestReady(t *testing.T) {
	var closed []string
	b := spyBus{Bus: infratest.NewBus(), closed: &closed}
	inf := &Infra{Bus: b, KV: spyKV{KV: infratest.NewKV(), closed: &closed}, Blob: infratest.NewBlob("http://x")}
	require.NoError(t, inf.Ready(context.Background()))

	down := errors.New("down")
	stuck := make(chan struct{})
	defer close(stuck)
	b.ping = func(context.Context) error { <-stuck; return nil } // ignores ctx
	inf.Bus, inf.KV = b, spyKV{KV: infratest.NewKV(), closed: &closed, ping: down}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := inf.Ready(ctx)
	re, ok := errors.AsType[*ReadyError](err)
	require.True(t, ok)
	require.Equal(t, []string{"bus", "kv"}, re.Components())
	require.ErrorIs(t, err, down)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
