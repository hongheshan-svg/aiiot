// Package blob is the object storage contract for firmware, audio and images.
package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Errors that callers may test with errors.Is.
var (
	// ErrNotFound reports a missing object.
	ErrNotFound = errors.New("blob: not found")
	// ErrInvalidKey is returned by every method given a key that ValidateKey
	// rejects.
	ErrInvalidKey = errors.New("blob: invalid key")
	// ErrSizeMismatch is returned by Put when the reader does not yield exactly
	// the announced size.
	ErrSizeMismatch = errors.New("blob: size mismatch")
)

// DefaultContentType is recorded when PutOptions names none.
const DefaultContentType = "application/octet-stream"

// ObjectInfo describes a stored object. ETag is opaque, unquoted, and changes
// when the content does.
type ObjectInfo struct {
	Key         string
	Size        int64
	ContentType string
	ETag        string
	ModTime     time.Time
}

// PutOptions holds optional object metadata.
type PutOptions struct{ ContentType string }

// Store is implemented by every blob driver and is safe for concurrent use.
type Store interface {
	// Put stores an object, replacing an existing one only when all of r has been
	// read successfully: readers never see a partial object. size is the exact
	// length of r, or -1 when unknown.
	Put(ctx context.Context, key string, r io.Reader, size int64, opts PutOptions) (ObjectInfo, error)
	// Get opens an object for reading; the caller closes it. A missing object is
	// reported here as ErrNotFound, not by the first Read.
	Get(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error)
	// Stat returns ErrNotFound when the object does not exist.
	Stat(ctx context.Context, key string) (ObjectInfo, error)
	// Delete removes an object; a missing one is not an error.
	Delete(ctx context.Context, key string) error
	// SignedURL returns a URL a device can GET without credentials until ttl,
	// which must be positive, has passed. It does not check that the object
	// exists. S3 limits ttl to 7 days.
	SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)
	// Ping checks that the store is usable.
	Ping(ctx context.Context) error
	// Close releases the store.
	Close() error
}

// HTTPServing is also implemented by drivers that serve their own signed URLs
// through aiiotd. The HTTP server mounts them without authentication in every
// role, so Handler must verify the signature itself.
type HTTPServing interface {
	// RoutePrefix is a path that starts and ends with "/", such as "/blobs/".
	// Signed URLs are Env.PublicURL, without a trailing slash, plus this prefix.
	RoutePrefix() string
	// Handler gets requests with the unmodified path, prefix included.
	Handler() http.Handler
}

// ValidateKey checks a key against rules every driver can honor: valid UTF-8,
// at most 512 bytes, "/"-separated segments that are not empty, "." or "..",
// and no backslash or control character. Drivers call it before touching
// storage.
func ValidateKey(key string) error {
	if key == "" || len(key) > 512 || !utf8.ValidString(key) {
		return fmt.Errorf("%w: must be 1-512 bytes of UTF-8", ErrInvalidKey)
	}
	if strings.ContainsFunc(key, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '\\' }) {
		return fmt.Errorf("%w: %q contains a backslash or control character", ErrInvalidKey, key)
	}
	for seg := range strings.SplitSeq(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: %q has an empty, \".\" or \"..\" segment", ErrInvalidKey, key)
		}
	}
	return nil
}

// Env is what drivers get besides their config.
type Env = driver.Env

// Factory opens a Store.
type Factory func(ctx context.Context, cfg config.Blob, env Env) (Store, error)

var registry = driver.NewRegistry[config.Blob, Store]("blob")

// Register makes a driver available to Open. It panics on a duplicate name.
func Register(name string, f Factory) {
	registry.Register(name, driver.Factory[config.Blob, Store](f))
}

// Open opens the driver named by cfg.Driver.
func Open(ctx context.Context, cfg config.Blob, env Env) (Store, error) {
	return registry.Open(ctx, cfg.Driver, cfg, env)
}
