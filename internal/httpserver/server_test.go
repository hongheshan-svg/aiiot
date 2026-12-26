package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

type brokenKV struct{ *infratest.KV }

func (brokenKV) Ping(context.Context) error { return errors.New("dial 192.0.2.1: refused") }

func newTestServer(t *testing.T, logs io.Writer) (*Server, *infra.Infra) {
	t.Helper()
	cfg, err := config.Load("", config.WithEnviron([]string{"AIIOT_NODE__ID=n1", "AIIOT_NODE__REGION=eu", "AIIOT_HTTP__LISTEN=127.0.0.1:0"}))
	require.NoError(t, err)
	inf := &infra.Infra{
		Config: cfg,
		Log:    slog.New(slog.NewTextHandler(logs, nil)),
		Bus:    infratest.NewBus(),
		KV:     infratest.NewKV(),
		Blob:   infratest.NewBlob(""),
	}
	t.Cleanup(func() { require.NoError(t, inf.Close()) })
	s, err := New(inf)
	require.NoError(t, err)
	return s, inf
}

// handler gives tests one way to call either server.
func (l *listener) handler() http.Handler { return l.srv.Handler }

func get(s interface{ handler() http.Handler }, path string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if len(header) == 2 {
		r.Header.Set(header[0], header[1])
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}

func TestHealthAndReady(t *testing.T) {
	var logs bytes.Buffer
	s, inf := newTestServer(t, &logs)
	o := NewOps(inf, NewMetrics())
	for _, h := range []interface{ handler() http.Handler }{s, o} {
		for _, path := range []string{"/healthz", "/readyz"} {
			w := get(h, path)
			require.Equal(t, http.StatusOK, w.Code)
			require.JSONEq(t, `{"status":"ok"}`, w.Body.String())
		}
	}

	inf.KV = brokenKV{infratest.NewKV()}
	w := get(s, "/readyz")
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.Equal(t, "application/json", w.Header().Get("Content-Type"))
	require.JSONEq(t, `{"status":"unavailable"}`, w.Body.String(), "the public body has no details")
	w = get(o, "/readyz")
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.JSONEq(t, `{"status":"unavailable","failing":["kv"]}`, w.Body.String())
	require.Contains(t, logs.String(), "192.0.2.1", "the reason is logged, not returned")
	require.Equal(t, http.StatusOK, get(s, "/healthz").Code)
}

func TestOpsInfoAndMetrics(t *testing.T) {
	s, inf := newTestServer(t, io.Discard)
	o := NewOps(inf, NewMetrics())
	w := get(o, "/info")
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"version":"dev","commit":"unknown","mode":"standalone","roles":["all"],"node_id":"n1","region":"eu"}`, w.Body.String())
	w = get(o, "/metrics")
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "go_goroutines")
	require.Contains(t, w.Body.String(), "aiiot_build_info{")

	for _, path := range []string{"/metrics", "/info", "/api/v1/system/info"} {
		require.Equal(t, http.StatusNotFound, get(s, path).Code, "%s must not be public", path)
	}
}

func TestProfilerIsOffUnlessAsked(t *testing.T) {
	s, inf := newTestServer(t, io.Discard)
	require.Equal(t, http.StatusNotFound, get(NewOps(inf, NewMetrics()), "/debug/pprof/goroutine").Code)
	inf.Config.Ops.Pprof = true
	require.Equal(t, http.StatusOK, get(NewOps(inf, NewMetrics()), "/debug/pprof/goroutine?debug=1").Code)
	require.Equal(t, http.StatusNotFound, get(s, "/debug/pprof/goroutine").Code, "never on the public listener")
}

func TestOpenAPI(t *testing.T) {
	s, _ := newTestServer(t, io.Discard)
	huma.Get(s.API(), "/v1/ping", func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	require.Equal(t, http.StatusNoContent, get(s, "/api/v1/ping").Code)
	w := get(s, "/api/openapi.json")
	require.Equal(t, http.StatusOK, w.Code)
	var doc struct {
		Servers []struct{ URL string }
		Paths   map[string]any
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &doc))
	require.Equal(t, "/api", doc.Servers[0].URL)
	require.Contains(t, doc.Paths, "/v1/ping")
}

func TestBlobRoutes(t *testing.T) {
	s, inf := newTestServer(t, io.Discard)
	_, err := inf.Blob.Put(context.Background(), "a/b", strings.NewReader("x"), 1, blob.PutOptions{})
	require.NoError(t, err)
	u, err := inf.Blob.SignedURL(context.Background(), "a/b", time.Minute)
	require.NoError(t, err)
	w := get(s, u)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "x", w.Body.String())
}

func TestMiddleware(t *testing.T) {
	var logs bytes.Buffer
	s, _ := newTestServer(t, &logs)
	s.Router().Get("/panic", func(http.ResponseWriter, *http.Request) { panic("kaboom") })

	w := get(s, "/panic?token=hush", "X-Request-Id", "req-1")
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NotContains(t, w.Body.String(), "kaboom")
	require.Equal(t, "req-1", w.Header().Get("X-Request-Id"))
	require.Contains(t, logs.String(), "kaboom")
	require.Contains(t, logs.String(), "status=500")
	require.Contains(t, logs.String(), "request_id=req-1")
	require.NotContains(t, logs.String(), "hush")

	id := get(s, "/healthz", "X-Request-Id", "bad id\n").Header().Get("X-Request-Id")
	require.Regexp(t, requestIDPattern, id)
}

func TestStartStop(t *testing.T) {
	s, inf := newTestServer(t, io.Discard)
	entered, release := make(chan struct{}), make(chan struct{})
	s.Router().Get("/slow", func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "done")
	})
	require.NoError(t, s.Start(context.Background()))

	inf.Config.HTTP.Listen = s.Addr().String()
	second, err := New(inf)
	require.NoError(t, err)
	require.Error(t, second.Start(context.Background()), "a taken port fails Start")

	body := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + s.Addr().String() + "/slow")
		if err != nil {
			body <- err.Error()
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		body <- string(b)
	}()
	<-entered
	time.AfterFunc(50*time.Millisecond, func() { close(release) })
	require.NoError(t, s.Stop(context.Background()))
	require.Equal(t, "done", <-body, "Stop lets active requests finish")
	require.Empty(t, s.Failed())
}
