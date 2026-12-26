package rest

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

// DefaultMaxBody bounds a request body unless an operation says otherwise.
const DefaultMaxBody = 64 << 10

// Options is what a Server needs.
type Options struct {
	Log *slog.Logger
	// TrustedProxies are the proxies whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
	// Secret is the decoded security.jwt_secret.
	Secret []byte
	// KV and Sealer keep the answers of idempotent operations.
	KV     kv.Store
	Sealer *crypto.Sealer
}

// Server routes the operations of one audience. Operations are added through
// the audience's own router, which authenticates; Handle does not.
type Server struct {
	mux     *chi.Mux
	log     *slog.Logger
	trusted []netip.Prefix
	kv      kv.Store
	sealer  *crypto.Sealer
	cursor  *crypto.Sealer
	bodyKey []byte
}

// NewServer builds an empty Server.
func NewServer(o Options) (*Server, error) {
	s := &Server{mux: chi.NewRouter(), log: o.Log, trusted: o.TrustedProxies, kv: o.KV, sealer: o.Sealer}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if o.KV == nil || o.Sealer == nil {
		return nil, errors.New("rest: needs a key-value store and a sealer")
	}
	cursorKey, err := crypto.DeriveKey(o.Secret, "aiiot/api-cursor/v1")
	if err != nil {
		return nil, err
	}
	if s.cursor, err = crypto.NewSealer(cursorKey); err != nil {
		return nil, err
	}
	if s.bodyKey, err = crypto.DeriveKey(o.Secret, "aiiot/api-idempotency/v1"); err != nil {
		return nil, err
	}
	s.mux.NotFound(s.fixed(E(http.StatusNotFound, "request.unknown_route")))
	s.mux.MethodNotAllowed(s.fixed(E(http.StatusMethodNotAllowed, "request.method_not_allowed")))
	return s, nil
}

// ServeHTTP implements http.Handler, with paths relative to where it is
// mounted.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// Routes lists what is mounted as "METHOD /path".
func (s *Server) Routes() ([]string, error) {
	var out []string
	err := chi.Walk(s.mux, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		out = append(out, method+" "+route)
		return nil
	})
	slices.Sort(out)
	return out, err
}

// Response is a successful answer. The zero value is 204.
type Response struct {
	Status int
	Body   any
	// Stream, if set, writes the answer itself, for as long as it takes. The
	// status is 200 and it sets its own headers.
	Stream func(w http.ResponseWriter)
}

// OK is a 200 with a body.
func OK(body any) (Response, error) { return Response{Status: http.StatusOK, Body: body}, nil }

// Accepted answers 202: what was asked happens later.
func Accepted(body any) (Response, error) {
	return Response{Status: http.StatusAccepted, Body: body}, nil
}

// Created is a 201 with a body.
func Created(body any) (Response, error) {
	return Response{Status: http.StatusCreated, Body: body}, nil
}

// NoContent is a 204.
func NoContent() (Response, error) { return Response{Status: http.StatusNoContent}, nil }

// Option changes how one operation is served.
type Option func(*Request)

// MaxBody raises or lowers the body limit of an operation.
func MaxBody(n int64) Option { return func(r *Request) { r.maxBody = n } }

// Handle adds an operation. pattern is relative, with chi's {name} parameters.
// The handler authenticates: only the audience routers call this.
func (s *Server) Handle(method, pattern string, h func(*Request) (Response, error), opts ...Option) {
	s.mux.MethodFunc(method, pattern, func(w http.ResponseWriter, r *http.Request) {
		req := s.request(w, r)
		req.pattern = pattern
		for _, o := range opts {
			o(req)
		}
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			s.log.Error("api handler panic", "panic", v, "method", method, "operation", pattern,
				"request_id", req.id, "stack", string(debug.Stack()))
			s.problem(req, E(http.StatusInternalServerError, "server.internal"))
		}()
		resp, err := h(req)
		if err != nil {
			s.fail(req, err)
			return
		}
		s.respond(req, resp)
	})
}

func (s *Server) request(w http.ResponseWriter, r *http.Request) *Request {
	req := &Request{server: s, w: w, r: r, id: requestID(r), maxBody: DefaultMaxBody}
	w.Header().Set("X-Request-Id", req.id)
	// Answers hold tokens and personal data.
	w.Header().Set("Cache-Control", "no-store")
	return req
}

func (s *Server) fixed(e *Error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { s.problem(s.request(w, r), e) }
}

func (s *Server) respond(r *Request, resp Response) {
	if resp.Stream != nil {
		resp.Stream(r.w)
		return
	}
	if resp.Status == 0 || resp.Status == http.StatusNoContent || resp.Body == nil {
		r.w.WriteHeader(http.StatusNoContent)
		return
	}
	b, err := json.Marshal(resp.Body)
	if err != nil {
		s.fail(r, err)
		return
	}
	r.w.Header().Set("Content-Type", "application/json")
	r.w.WriteHeader(resp.Status)
	_, _ = r.w.Write(b)
}

// fail answers with the problem an error stands for. Anything else is the
// server's failure: it is logged under the request id and not told.
func (s *Server) fail(r *Request, err error) {
	e := translate(err)
	if e == nil && errors.Is(err, kv.ErrUnavailable) {
		// Something that must happen only once cannot be promised right now.
		s.log.Warn("api request refused: the key-value store is unavailable", "error", err, "operation", r.pattern,
			"request_id", r.id)
		e = &Error{Status: http.StatusServiceUnavailable, Code: "server.unavailable", RetryAfter: 5 * time.Second}
	}
	if e == nil {
		level := slog.LevelError
		if r.Context().Err() != nil { // the client went away
			level = slog.LevelDebug
		}
		s.log.Log(r.Context(), level, "api request failed", "error", err, "method", r.r.Method,
			"operation", r.pattern, "request_id", r.id)
		e = E(http.StatusInternalServerError, "server.internal")
	}
	s.problem(r, e)
}

type problem struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Detail    string       `json:"detail"`
	Code      string       `json:"code"`
	RequestID string       `json:"request_id"`
	Errors    []FieldError `json:"errors,omitempty"`
}

func (s *Server) problem(r *Request, e *Error) {
	lang := r.Language()
	text := catalog.Text(lang, "error."+e.Code)
	p := problem{Type: "about:blank", Title: text, Status: e.Status, Detail: text, Code: e.Code, RequestID: r.id}
	if e.Detail != "" {
		p.Detail = text + " (" + e.Detail + ")"
	}
	for _, f := range e.Fields {
		f.Message = catalog.Text(lang, "field."+f.Code)
		p.Errors = append(p.Errors, f)
	}
	b, err := json.Marshal(p)
	if err != nil { // only strings and numbers
		s.log.Error("cannot encode a problem", "error", err, "request_id", r.id)
		b = []byte(`{"type":"about:blank","title":"error","status":500,"code":"server.internal"}`)
		e = E(http.StatusInternalServerError, "server.internal")
	}
	h := r.w.Header()
	h.Set("Content-Type", "application/problem+json")
	h.Set("Content-Language", strings.TrimSpace(lang))
	if e.RetryAfter > 0 {
		h.Set("Retry-After", strconv.Itoa(int((e.RetryAfter+time.Second-1)/time.Second)))
	}
	r.w.WriteHeader(e.Status)
	_, _ = r.w.Write(b)
}
