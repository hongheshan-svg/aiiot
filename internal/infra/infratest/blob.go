package infratest

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
)

const blobPrefix = "/fakeblobs/"

type object struct {
	data []byte
	info blob.ObjectInfo
}

type grant struct {
	key     string
	expires time.Time
}

// Blob is a fake blob.Store that serves its signed URLs itself.
type Blob struct {
	publicURL string
	mu        sync.Mutex
	objects   map[string]object
	grants    map[string]grant
}

var (
	_ blob.Store       = (*Blob)(nil)
	_ blob.HTTPServing = (*Blob)(nil)
)

// NewBlob returns an empty fake blob store. Signed URLs start with publicURL
// and work when Handler is mounted there.
func NewBlob(publicURL string) *Blob {
	return &Blob{
		publicURL: strings.TrimRight(publicURL, "/"),
		objects:   map[string]object{},
		grants:    map[string]grant{},
	}
}

// Put implements blob.Store.
func (s *Blob) Put(ctx context.Context, key string, r io.Reader, size int64, opts blob.PutOptions) (blob.ObjectInfo, error) {
	if err := blob.ValidateKey(key); err != nil {
		return blob.ObjectInfo{}, err
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return blob.ObjectInfo{}, err
	}
	if err := ctx.Err(); err != nil {
		return blob.ObjectInfo{}, err
	}
	if size >= 0 && int64(len(data)) != size {
		return blob.ObjectInfo{}, blob.ErrSizeMismatch
	}
	if opts.ContentType == "" {
		opts.ContentType = blob.DefaultContentType
	}
	sum := sha256.Sum256(data)
	info := blob.ObjectInfo{
		Key:         key,
		Size:        int64(len(data)),
		ContentType: opts.ContentType,
		ETag:        hex.EncodeToString(sum[:]),
		ModTime:     time.Now(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = object{data, info}
	return info, nil
}

func (s *Blob) object(key string) (object, error) {
	if err := blob.ValidateKey(key); err != nil {
		return object{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[key]
	if !ok {
		return object{}, blob.ErrNotFound
	}
	return o, nil
}

// Get implements blob.Store.
func (s *Blob) Get(_ context.Context, key string) (io.ReadCloser, blob.ObjectInfo, error) {
	o, err := s.object(key)
	if err != nil {
		return nil, blob.ObjectInfo{}, err
	}
	return io.NopCloser(bytes.NewReader(o.data)), o.info, nil
}

// Stat implements blob.Store.
func (s *Blob) Stat(_ context.Context, key string) (blob.ObjectInfo, error) {
	o, err := s.object(key)
	return o.info, err
}

// Delete implements blob.Store.
func (s *Blob) Delete(_ context.Context, key string) error {
	if err := blob.ValidateKey(key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

// SignedURL implements blob.Store.
func (s *Blob) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	if err := blob.ValidateKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 {
		return "", errors.New("infratest: ttl must be positive")
	}
	token := rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.grants[token] = grant{key, time.Now().Add(ttl)}
	return s.publicURL + blobPrefix + token, nil
}

// RoutePrefix implements blob.HTTPServing.
func (s *Blob) RoutePrefix() string { return blobPrefix }

// Handler implements blob.HTTPServing.
func (s *Blob) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		g, ok := s.grants[strings.TrimPrefix(r.URL.Path, blobPrefix)]
		s.mu.Unlock()
		if !ok || time.Now().After(g.expires) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		o, err := s.object(g.key)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", o.info.ContentType)
		w.Header().Set("ETag", `"`+o.info.ETag+`"`)
		http.ServeContent(w, r, "", o.info.ModTime, bytes.NewReader(o.data))
	})
}

// Ping implements blob.Store.
func (s *Blob) Ping(context.Context) error { return nil }

// Close implements blob.Store.
func (s *Blob) Close() error { return nil }

// Keys lists the objects there are.
func (s *Blob) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.objects))
}
