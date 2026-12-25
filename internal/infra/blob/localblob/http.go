package localblob

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
)

const routePrefix = "/blobs/"

func (s *store) sign(key, expires string) string {
	mac := hmac.New(sha256.New, s.key)
	// A key cannot contain a newline, so the fields are unambiguous.
	_, _ = io.WriteString(mac, "aiiot-blob-v1\n"+expires+"\n"+key)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SignedURL implements blob.Store. Expiry has a resolution of one second,
// rounded up.
func (s *store) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	if err := blob.ValidateKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 {
		return "", errors.New("localblob: ttl must be positive")
	}
	end := s.now().Add(ttl)
	unix := end.Unix()
	if end.Nanosecond() > 0 {
		unix++
	}
	expires := strconv.FormatInt(unix, 10)

	segments := strings.Split(key, "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return s.publicURL + routePrefix + strings.Join(segments, "/") +
		"?expires=" + expires + "&sig=" + s.sign(key, expires), nil
}

// RoutePrefix implements blob.HTTPServing.
func (s *store) RoutePrefix() string { return routePrefix }

// Handler implements blob.HTTPServing.
func (s *store) Handler() http.Handler { return http.HandlerFunc(s.serve) }

// verify reports the key a request is signed for. It does not touch storage.
func (s *store) verify(r *http.Request) (string, bool) {
	key, ok := strings.CutPrefix(r.URL.Path, routePrefix)
	if !ok {
		return "", false
	}
	q := r.URL.Query()
	expires := q.Get("expires")
	if !hmac.Equal([]byte(q.Get("sig")), []byte(s.sign(key, expires))) {
		return "", false
	}
	unix, err := strconv.ParseInt(expires, 10, 64)
	if err != nil || !s.now().Before(time.Unix(unix, 0)) {
		return "", false
	}
	return key, blob.ValidateKey(key) == nil
}

func (s *store) serve(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// One answer for every unsigned request, whether or not the object exists.
	key, ok := s.verify(r)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	f, m, err := s.openObject(key)
	switch {
	case errors.Is(err, blob.ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case err != nil:
		s.log.ErrorContext(r.Context(), "serve object", "key", key, "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	defer func() { _ = f.Close() }()
	h.Set("Content-Type", m.ContentType)
	h.Set("ETag", `"`+m.ETag+`"`)
	h.Set("Cache-Control", "private")
	// Objects are uploaded by tenants and served from the platform's own
	// origin: a browser must not run scripts found in them.
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(w, r, "", m.ModTime, io.NewSectionReader(f, 0, m.Size))
}
