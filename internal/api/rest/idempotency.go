package rest

// Replaying the answer of a repeated Idempotency-Key.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const (
	idempotencyTTL = 24 * time.Hour
	// pendingTTL frees the key of a request whose node died.
	pendingTTL = time.Minute
)

// answer is what is kept of a request. It may hold tokens, so it is sealed.
type answer struct {
	Body    []byte         `json:"body"` // MAC of the request body
	Done    bool           `json:"done"`
	Status  int            `json:"status"`
	Content jsontext.Value `json:"content,omitzero"`
	// Failed: the request was carried out, and its answer could not be written.
	Failed bool `json:"failed,omitempty"`
}

// Idempotent runs do, or, when the request repeats an Idempotency-Key of the
// same caller within 24 hours, returns what do returned then. Call it after
// Decode. caller identifies who asks, such as the user id, and is "" before
// sign-in. Errors are not kept.
func (r *Request) Idempotent(caller string, do func() (Response, error)) (Response, error) {
	key := r.Header("Idempotency-Key")
	if key == "" {
		return do()
	}
	if len(key) < 8 || len(key) > 128 {
		return Response{}, Field("Idempotency-Key", iam.InvalidFormat)
	}
	body, err := r.raw()
	if err != nil {
		return Response{}, err
	}
	s, ctx := r.server, r.Context()
	m := hmac.New(sha256.New, s.bodyKey)
	m.Write(body)
	want := m.Sum(nil)

	tenant, _ := tenancy.Tenant(ctx)
	sum := sha256.Sum256([]byte(tenant.String() + "\x00" + caller + "\x00" + r.r.Method + " " + r.pattern + "\x00" + key))
	name := "api:idempotency:" + hex.EncodeToString(sum[:])
	seal := func(a answer) ([]byte, error) {
		b, err := json.Marshal(a)
		if err != nil {
			return nil, err
		}
		return s.sealer.Seal(b, []byte(name))
	}

	pending, err := seal(answer{Body: want})
	if err != nil {
		return Response{}, err
	}
	first, err := s.kv.SetNX(ctx, name, pending, pendingTTL)
	if err != nil {
		return Response{}, err
	}
	if !first {
		busy := &Error{Status: http.StatusServiceUnavailable, Code: "server.unavailable", RetryAfter: time.Second}
		sealed, err := s.kv.Get(ctx, name)
		if errors.Is(err, kv.ErrNotFound) { // it failed just now
			return Response{}, busy
		}
		if err != nil {
			return Response{}, err
		}
		raw, err := s.sealer.Open(sealed, []byte(name))
		if err != nil {
			return Response{}, err
		}
		var a answer
		if err := json.Unmarshal(raw, &a); err != nil {
			return Response{}, err
		}
		switch {
		case !hmac.Equal(a.Body, want):
			return Response{}, E(http.StatusConflict, "request.idempotency_conflict")
		case !a.Done:
			return Response{}, busy
		}
		if a.Failed {
			return Response{}, errUnwritable
		}
		out := Response{Status: a.Status}
		if len(a.Content) > 0 {
			out.Body = a.Content
		}
		return out, nil
	}

	resp, err := do()
	if err != nil {
		if derr := s.kv.Delete(ctx, name); derr != nil {
			s.log.Warn("cannot release an idempotency key", "error", derr, "request_id", r.id)
		}
		return resp, err
	}
	// What has been done stays done: failing to keep the answer is only logged.
	a := answer{Body: want, Done: true, Status: resp.Status}
	if resp.Body != nil {
		// The work is done, so the key stays taken even when the answer cannot
		// be written: releasing it would let a retry do the work again.
		if a.Content, err = json.Marshal(resp.Body); err != nil {
			s.log.Error("cannot write an answer", "error", err, "request_id", r.id)
			a.Failed, a.Content, resp = true, nil, Response{}
		}
	}
	sealed, err := seal(a)
	if err == nil {
		err = s.kv.Set(ctx, name, sealed, idempotencyTTL)
	}
	if err != nil {
		s.log.Warn("cannot keep an answer for its idempotency key", "error", err, "request_id", r.id)
	}
	if a.Failed {
		return Response{}, errUnwritable
	}
	return resp, nil
}

// errUnwritable answers a request that was carried out, and every repetition of
// it, when the answer cannot be encoded.
var errUnwritable = errors.New("rest: the request was carried out, but its answer cannot be written")
