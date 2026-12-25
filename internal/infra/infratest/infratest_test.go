package infratest_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

func TestFakeKV(t *testing.T) {
	infratest.KVSuite(t, func(*testing.T) kv.Store { return infratest.NewKV() })
}

func TestFakeBlob(t *testing.T) {
	infratest.BlobSuite(t, func(*testing.T) blob.Store { return infratest.NewBlob("http://x") })
}

func TestFakeBus(t *testing.T) {
	infratest.BusSuite(t, func(t *testing.T) bus.Bus {
		b := infratest.NewBus()
		t.Cleanup(func() { require.NoError(t, b.Close()) })
		return b
	})
}

func TestFakeBusStreamLimitsAndOverlap(t *testing.T) {
	ctx := context.Background()
	b := infratest.NewBus()
	defer func() { require.NoError(t, b.Close()) }()
	require.NoError(t, b.EnsureStream(ctx, bus.StreamConfig{Name: "S", Subjects: []string{"s.*"}, MaxBytes: 2}))
	require.Error(t, b.EnsureStream(ctx, bus.StreamConfig{Name: "T", Subjects: []string{"*.a"}}))
	for _, d := range []string{"1", "2", "3"} {
		require.NoError(t, b.PublishDurable(ctx, "s.a", []byte(d)))
	}
	got := make(chan string, 10)
	_, err := b.Consume(ctx, "S", "d", func(_ context.Context, m *bus.Msg) error { got <- string(m.Data); return nil })
	require.NoError(t, err)
	require.Equal(t, "2", <-got)
	require.Equal(t, "3", <-got)
}

func TestFakeBlobServesSignedURLs(t *testing.T) {
	ctx := context.Background()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := infratest.NewBlob(srv.URL + "/")
	mux.Handle(s.RoutePrefix(), s.Handler())
	_, err := s.Put(ctx, "fw/a", strings.NewReader("data"), 4, blob.PutOptions{})
	require.NoError(t, err)

	get := func(url string) (int, string) {
		resp, err := http.Get(url)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(b)
	}
	u, err := s.SignedURL(ctx, "fw/a", time.Minute)
	require.NoError(t, err)
	code, body := get(u)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "data", body)
	code, _ = get(u + "x")
	require.Equal(t, http.StatusForbidden, code)
	u, err = s.SignedURL(ctx, "fw/a", time.Nanosecond)
	require.NoError(t, err)
	time.Sleep(time.Millisecond)
	code, _ = get(u)
	require.Equal(t, http.StatusForbidden, code)
}
