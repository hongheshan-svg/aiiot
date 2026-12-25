package rest

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func newServer(t *testing.T, log *bytes.Buffer) *Server {
	t.Helper()
	sealer, err := crypto.NewSealer(make([]byte, 32))
	require.NoError(t, err)
	s, err := NewServer(Options{Log: slog.New(slog.NewTextHandler(log, nil)), Secret: make([]byte, 32),
		KV: infratest.NewKV(), Sealer: sealer})
	require.NoError(t, err)
	return s
}

func get(s *Server, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

// What goes wrong inside is logged under the request id and never told.
func TestInternalFailures(t *testing.T) {
	var log bytes.Buffer
	s := newServer(t, &log)
	s.Handle(http.MethodGet, "/error", func(*Request) (Response, error) {
		return Response{}, errors.New("the table things is on fire")
	})
	s.Handle(http.MethodGet, "/panic", func(*Request) (Response, error) { panic("the wheel came off") })
	for path, inside := range map[string]string{"/error": "on fire", "/panic": "wheel came off"} {
		log.Reset()
		w := get(s, path)
		require.Equal(t, 500, w.Code)
		require.Equal(t, "application/problem+json", w.Header().Get("Content-Type"))
		require.Contains(t, w.Body.String(), `"code":"server.internal"`)
		require.NotContains(t, w.Body.String(), inside)
		require.Contains(t, log.String(), inside)
		require.Contains(t, log.String(), "request_id="+w.Header().Get("X-Request-Id"))
	}
}

// Not visible is not found: a row of another tenant, or of somebody else.
func TestVisible(t *testing.T) {
	s := storetest.New(t)
	a, b := storetest.Tenant(t, s), storetest.Tenant(t, s)
	u := s.Client(a).EndUser.Create().SetPhone("+8613800138000").SaveX(a)
	_, err := s.Client(b).EndUser.Get(b, u.ID)
	var e *Error
	require.ErrorAs(t, Visible(err, "member.not_found"), &e)
	require.Equal(t, 404, e.Status)
	require.Equal(t, "member.not_found", e.Code)
	other := errors.New("other")
	require.Equal(t, other, Visible(other, "member.not_found"))
	require.True(t, ent.IsNotFound(err))
}

func TestClientAddr(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, c := range []struct{ remote, forwarded, want string }{
		{"203.0.113.1:1", "198.51.100.1", "203.0.113.1"},
		{"10.0.0.1:1", "", "10.0.0.1"},
		{"10.0.0.1:1", "198.51.100.1, 203.0.113.7", "203.0.113.7"},
		{"10.0.0.1:1", "203.0.113.7, 10.0.0.2", "203.0.113.7"},
		{"10.0.0.1:1", "nonsense", "10.0.0.1"},
		{"[::ffff:10.0.0.1]:1", "2001:db8::1", "2001:db8::1"},
		{"garbage", "198.51.100.1", "invalid IP"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.remote
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		require.Equal(t, c.want, clientAddr(r, trusted).String(), "%s %q", c.remote, c.forwarded)
	}
}

func TestPaginate(t *testing.T) {
	var log bytes.Buffer
	s := newServer(t, &log)
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	s.Handle(http.MethodGet, "/things", func(r *Request) (Response, error) {
		p, err := r.Page("things", r.Query("kind"))
		if err != nil {
			return Response{}, err
		}
		rows := ids
		if p.After == ids[1] {
			rows = ids[2:]
		}
		list, err := Paginate(p, rows, func(id uuid.UUID) uuid.UUID { return id }, uuid.UUID.String)
		if err != nil {
			return Response{}, err
		}
		return OK(list)
	})
	first := get(s, "/things?limit=2&kind=a")
	require.Equal(t, 200, first.Code)
	var out List[string]
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &out))
	require.Len(t, out.Items, 2)
	last := get(s, "/things?limit=2&kind=a&cursor="+out.NextCursor)
	require.Contains(t, last.Body.String(), `"next_cursor":""`)
	// Not with other filters.
	require.Equal(t, 422, get(s, "/things?kind=b&cursor="+out.NextCursor).Code)
	require.Equal(t, 422, get(s, "/things?limit=x").Code)
}

// A request whose answer cannot be written has still been carried out: its
// repetition must not carry it out again.
func TestIdempotentAnswerThatCannotBeWritten(t *testing.T) {
	var log bytes.Buffer
	s := newServer(t, &log)
	done := 0
	s.Handle(http.MethodPost, "/things", func(r *Request) (Response, error) {
		return r.Idempotent("caller", func() (Response, error) {
			done++
			return OK(map[string]any{"value": func() {}})
		})
	})
	for range 2 {
		q := httptest.NewRequest(http.MethodPost, "/things", strings.NewReader(`{}`))
		q.Header.Set("Idempotency-Key", "once-only-1")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, q)
		require.Equal(t, 500, w.Code)
		require.Contains(t, w.Body.String(), `"code":"server.internal"`)
	}
	require.Equal(t, 1, done)
}
