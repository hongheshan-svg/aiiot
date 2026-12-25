package rest

import (
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/iam"
)

// Request is one request being served. Its context is what every store call
// takes: once the caller is known it is bound to their tenant.
type Request struct {
	server   *Server
	w        http.ResponseWriter
	r        *http.Request
	pattern  string
	id       string
	maxBody  int64
	body     []byte
	read     bool
	fallback []string
}

// Context is bound to the tenant of the caller.
func (r *Request) Context() context.Context { return r.r.Context() }

// Bind replaces the context. Only the authentication of an audience calls it.
func (r *Request) Bind(ctx context.Context) { r.r = r.r.WithContext(ctx) }

// Header returns a request header.
func (r *Request) Header(name string) string { return r.r.Header.Get(name) }

// Prefer sets the languages to use when the request names none that is known,
// such as the default of the brand or tenant. The first given wins.
func (r *Request) Prefer(locales ...string) { r.fallback = locales }

// Language is the catalogue language of the request.
func (r *Request) Language() string {
	return catalog.Match(r.Header("Accept-Language"), r.fallback...)
}

// ClientAddr is the address of the caller, believing forwarding headers only
// from configured proxies. It is invalid when unknown.
func (r *Request) ClientAddr() netip.Addr { return clientAddr(r.r, r.server.trusted) }

// Client is the caller as iam counts and records it.
func (r *Request) Client() iam.Client {
	return iam.Client{Addr: r.ClientAddr(), UserAgent: r.r.UserAgent()}
}

// Bearer returns the token of the Authorization header, or "".
func (r *Request) Bearer() string {
	scheme, token, ok := strings.Cut(r.Header("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// PathID reads an id from the path. Anything that is not an id is as unfindable
// as an id of nothing, so it gives the 404 of notFoundCode.
func (r *Request) PathID(name, notFoundCode string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r.r, name))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, E(http.StatusNotFound, notFoundCode)
	}
	return id, nil
}

// Param returns a parameter of the path.
func (r *Request) Param(name string) string {
	v := chi.URLParam(r.r, name)
	// The router matches the escaped path when there is one.
	if r.r.URL.RawPath != "" {
		if u, err := url.PathUnescape(v); err == nil {
			return u
		}
	}
	return v
}

// Query returns a query parameter.
func (r *Request) Query(name string) string { return r.r.URL.Query().Get(name) }

// Fields collects what is refused in a request.
type Fields struct{ list []FieldError }

// Add refuses a field with one of the codes of the contract's FieldError.
func (f *Fields) Add(field, code string) {
	f.list = append(f.list, FieldError{Field: field, Code: code})
}

// Required refuses a missing or null value and reports whether there is one.
func (f *Fields) Required(field string, v *string) bool {
	if v == nil {
		f.Add(field, iam.Required)
	}
	return v != nil
}

// Length refuses a value with fewer or more characters.
func (f *Fields) Length(field, v string, minimum, maximum int) {
	switch n := utf8.RuneCountInString(v); {
	case n < minimum:
		f.Add(field, iam.TooShort)
	case n > maximum:
		f.Add(field, iam.TooLong)
	}
}

// Body is a request body. Validate refuses what breaks the contract; rules that
// need the database or the brand belong behind it.
type Body interface{ Validate(f *Fields) }

func (r *Request) raw() ([]byte, error) {
	if r.read {
		return r.body, nil
	}
	b, err := io.ReadAll(http.MaxBytesReader(r.w, r.r.Body, r.maxBody))
	if err != nil { // too large, or cut off
		return nil, Malformed()
	}
	r.body, r.read = b, true
	return b, nil
}

// Decode reads the JSON body into v and validates it. Member names are
// case-sensitive, and unknown or repeated ones are refused.
func (r *Request) Decode(v Body) error {
	media, _, err := mime.ParseMediaType(r.Header("Content-Type"))
	if err != nil || media != "application/json" {
		return Malformed()
	}
	b, err := r.raw()
	if err != nil {
		return err
	}
	if value := jsontext.Value(b); !value.IsValid() || value.Kind() != '{' {
		return Malformed()
	}
	if err := json.Unmarshal(b, v, json.RejectUnknownMembers(true)); err != nil {
		se, ok := errors.AsType[*json.SemanticError](err)
		if !ok || se.JSONPointer == "" {
			return Malformed()
		}
		code := iam.InvalidFormat
		if errors.Is(se.Err, json.ErrUnknownName) {
			code = "unknown"
		}
		var path []string
		for token := range se.JSONPointer.Tokens() {
			path = append(path, token)
		}
		return Field(clipName(strings.Join(path, ".")), code)
	}
	var f Fields
	v.Validate(&f)
	if len(f.list) > 0 {
		return Refused(f.list...)
	}
	return nil
}

// clipName bounds a field name, which may be whatever the client sent.
func clipName(s string) string {
	if len(s) > 100 {
		s = strings.ToValidUTF8(s[:100], "")
	}
	return s
}

func requestID(r *http.Request) string {
	if id := middleware.GetReqID(r.Context()); id != "" {
		return id
	}
	return rand.Text()
}

// EmptyObject reports whether the body read by Decode has no member at all,
// which a contract with minProperties refuses.
func (r *Request) EmptyObject() bool {
	v := jsontext.Value(append([]byte(nil), r.body...))
	return v.Compact() == nil && string(v) == "{}"
}
