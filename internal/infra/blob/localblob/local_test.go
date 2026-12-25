package localblob

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	mrand "math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

func testEnv(t *testing.T, publicURL string) blob.Env {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return blob.Env{DataDir: t.TempDir(), PublicURL: publicURL, SigningKey: key}
}

func openTest(t *testing.T, env blob.Env) *store {
	t.Helper()
	s, err := blob.Open(context.Background(), config.Blob{Driver: config.BlobLocal}, env)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s.(*store)
}

// serve returns a store whose signed URLs work.
func serve(t *testing.T) (*store, *httptest.Server) {
	srv := httptest.NewUnstartedServer(nil)
	s := openTest(t, testEnv(t, "http://"+srv.Listener.Addr().String()+"/"))
	// No router in between: the handler must cope with any path on its own.
	srv.Config.Handler = s.Handler()
	srv.Start()
	t.Cleanup(srv.Close)
	return s, srv
}

func put(t *testing.T, s *store, key, body string) blob.ObjectInfo {
	t.Helper()
	info, err := s.Put(context.Background(), key, strings.NewReader(body), int64(len(body)), blob.PutOptions{})
	require.NoError(t, err)
	return info
}

func get(t *testing.T, s *store, key string) string {
	t.Helper()
	rc, info, err := s.Get(context.Background(), key)
	require.NoError(t, err)
	defer func() { require.NoError(t, rc.Close()) }()
	b, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.Equal(t, key, info.Key)
	require.EqualValues(t, len(b), info.Size)
	return string(b)
}

func signed(t *testing.T, s *store, key string, ttl time.Duration) string {
	t.Helper()
	u, err := s.SignedURL(context.Background(), key, ttl)
	require.NoError(t, err)
	return u
}

func do(t *testing.T, method, u string, header ...string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, u, nil)
	require.NoError(t, err)
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res, string(b)
}

func TestSuite(t *testing.T) {
	infratest.BlobSuite(t, func(t *testing.T) blob.Store { return openTest(t, testEnv(t, "http://example.test")) })
}

func TestOpen(t *testing.T) {
	ctx := context.Background()
	env := testEnv(t, "http://example.test")
	s := openTest(t, env)
	require.Equal(t, filepath.Join(env.DataDir, "blobs", "objects"), s.objects)

	dir := t.TempDir()
	custom, err := open(ctx, config.Blob{Local: config.BlobLocalCfg{Dir: dir}}, env)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "objects"), custom.(*store).objects)

	for _, bad := range []blob.Env{
		{PublicURL: env.PublicURL, SigningKey: env.SigningKey},
		{DataDir: dir, SigningKey: env.SigningKey},
		{DataDir: dir, PublicURL: env.PublicURL, SigningKey: []byte("short")},
	} {
		_, err := open(ctx, config.Blob{}, bad)
		require.Error(t, err)
	}

	require.NoError(t, os.RemoveAll(s.tmp))
	require.Error(t, s.Ping(ctx))
}

func TestKeyMappingHazards(t *testing.T) {
	s := openTest(t, testEnv(t, "http://example.test"))
	long := strings.Repeat("x", 512)
	keys := []string{
		"a", "a/b", "a/b/c", // prefixes of one another
		"A", "A/b", // differ in case only
		"\u00e9", "e\u0301", // same text under Unicode normalization
		long, long[:511] + "y", strings.Repeat("é", 256), // longer than a file name may be
		"..a", "a..", "objects", "tmp", ":", "a b?#%2F",
	}
	for i, key := range keys {
		put(t, s, key, fmt.Sprint(i))
	}
	for i, key := range keys {
		require.Equal(t, fmt.Sprint(i), get(t, s, key), "%q", key)
	}
	for i, key := range keys {
		require.NoError(t, s.Delete(context.Background(), key))
		if i+1 < len(keys) {
			require.Equal(t, fmt.Sprint(i+1), get(t, s, keys[i+1]))
		}
	}
}

func files(t *testing.T, dir string) (names []string) {
	t.Helper()
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, path)
		}
		return err
	}))
	return names
}

func TestFailedPutLeavesNothing(t *testing.T) {
	ctx := context.Background()
	env := testEnv(t, "http://example.test")
	s := openTest(t, env)
	old := put(t, s, "k", "old content")
	boom := errors.New("boom")

	for _, size := range []int64{-1, 1 << 20} {
		r := io.MultiReader(strings.NewReader(strings.Repeat("n", 100_000)), iotest.ErrReader(boom))
		_, err := s.Put(ctx, "k", r, size, blob.PutOptions{})
		require.ErrorIs(t, err, boom)
	}
	cancelled, cancel := context.WithCancel(ctx)
	_, err := s.Put(cancelled, "k", readerFunc(func(p []byte) (int, error) { cancel(); return len(p), nil }), -1, blob.PutOptions{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.Put(ctx, "k", strings.NewReader("x"), -2, blob.PutOptions{})
	require.Error(t, err)

	require.Equal(t, "old content", get(t, s, "k"))
	info, err := s.Stat(ctx, "k")
	require.NoError(t, err)
	require.Equal(t, old, info)
	require.Empty(t, files(t, s.tmp))
	require.Len(t, files(t, s.objects), 1)

	// What a crash leaves behind is removed by the next Open.
	require.NoError(t, os.WriteFile(filepath.Join(s.tmp, "put-crashed"), []byte("half"), 0o600))
	again := openTest(t, env)
	require.Empty(t, files(t, again.tmp))
	require.Equal(t, "old content", get(t, again, "k"))
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestDamagedObject(t *testing.T) {
	s := openTest(t, testEnv(t, "http://example.test"))
	for _, damage := range []func(string) error{
		func(p string) error { return os.Truncate(p, 3) },
		func(p string) error { return os.Truncate(p, 0) },
		func(p string) error { return os.WriteFile(p, []byte("\x00\x00\xff\xff"+magic), 0o600) },
	} {
		put(t, s, "k", "content")
		require.NoError(t, damage(s.path("k")))
		_, _, err := s.Get(context.Background(), "k")
		require.ErrorContains(t, err, "damaged")
		require.NotErrorIs(t, err, blob.ErrNotFound)
	}
}

func TestConcurrentPut(t *testing.T) {
	s := openTest(t, testEnv(t, "http://example.test"))
	const writers = 8
	bodies := map[string]bool{}
	for i := range writers {
		bodies[strings.Repeat(string(rune('a'+i)), 10_000*(i+1))] = true
	}
	put(t, s, "k", strings.Repeat("z", 100))
	bodies[strings.Repeat("z", 100)] = true

	var wg sync.WaitGroup
	for body := range bodies {
		wg.Go(func() {
			for range 5 {
				_, err := s.Put(context.Background(), "k", strings.NewReader(body), -1, blob.PutOptions{})
				require.NoError(t, err)
				rc, info, err := s.Get(context.Background(), "k")
				require.NoError(t, err)
				got, err := io.ReadAll(rc)
				require.NoError(t, err)
				require.NoError(t, rc.Close())
				require.True(t, bodies[string(got)], "torn object")
				require.EqualValues(t, len(got), info.Size)
				require.Equal(t, fmt.Sprintf("%x", sha256.Sum256(got)), info.ETag)
			}
		})
	}
	wg.Wait()
	require.Empty(t, files(t, s.tmp))
	require.Len(t, files(t, s.objects), 1)
}

func TestSignedURLOverHTTP(t *testing.T) {
	s, srv := serve(t)
	ctx := context.Background()
	key := "t1/固件/a b+c%d?#&.bin"
	info, err := s.Put(ctx, key, strings.NewReader("0123456789"), 10, blob.PutOptions{ContentType: "application/x-firmware"})
	require.NoError(t, err)
	u := signed(t, s, key, time.Minute)
	require.True(t, strings.HasPrefix(u, srv.URL+"/blobs/t1/"), u)
	require.NotContains(t, u, " ")

	res, body := do(t, http.MethodGet, u)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "0123456789", body)
	require.Equal(t, "application/x-firmware", res.Header.Get("Content-Type"))
	require.EqualValues(t, 10, res.ContentLength)
	require.Equal(t, `"`+info.ETag+`"`, res.Header.Get("ETag"))
	require.Equal(t, "nosniff", res.Header.Get("X-Content-Type-Options"))

	res, body = do(t, http.MethodHead, u)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Empty(t, body)
	require.EqualValues(t, 10, res.ContentLength)

	for ranges, want := range map[string]string{"bytes=2-5": "2345", "bytes=7-": "789", "bytes=-2": "89"} {
		res, body = do(t, http.MethodGet, u, "Range", ranges)
		require.Equal(t, http.StatusPartialContent, res.StatusCode, ranges)
		require.Equal(t, want, body)
		require.EqualValues(t, len(want), res.ContentLength)
	}
	res, _ = do(t, http.MethodGet, u, "Range", "bytes=50-")
	require.Equal(t, http.StatusRequestedRangeNotSatisfiable, res.StatusCode)
	res, _ = do(t, http.MethodGet, u, "If-None-Match", `"`+info.ETag+`"`)
	require.Equal(t, http.StatusNotModified, res.StatusCode)
	res, body = do(t, http.MethodGet, u, "Range", "bytes=2-", "If-Range", `"stale"`)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, "0123456789", body)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions, http.MethodPatch} {
		res, _ = do(t, method, u)
		require.Equal(t, http.StatusMethodNotAllowed, res.StatusCode, method)
		require.Equal(t, "GET, HEAD", res.Header.Get("Allow"))
	}
	require.Equal(t, "0123456789", get(t, s, key))

	// A signed URL for a missing object.
	res, _ = do(t, http.MethodGet, signed(t, s, "gone", time.Minute))
	require.Equal(t, http.StatusNotFound, res.StatusCode)
}

// The platform mounts the handler on a chi router, as here.
func TestSignedURLBehindRouter(t *testing.T) {
	srv := httptest.NewUnstartedServer(nil)
	s := openTest(t, testEnv(t, "http://"+srv.Listener.Addr().String()))
	router := chi.NewRouter()
	router.Handle(s.RoutePrefix()+"*", s.Handler())
	srv.Config.Handler = router
	srv.Start()
	t.Cleanup(srv.Close)
	for _, key := range []string{"fw/1.0.bin", "a b/%2F?#;=&+.bin", "固件/é", "..a/b.."} {
		put(t, s, key, key)
		res, body := do(t, http.MethodGet, signed(t, s, key, time.Minute))
		require.Equal(t, http.StatusOK, res.StatusCode, "%q", key)
		require.Equal(t, key, body)
	}
}

func TestSignedURLTampering(t *testing.T) {
	s, srv := serve(t)
	put(t, s, "fw/a.bin", "public")
	put(t, s, "fw/b.bin", "secret")
	good, err := url.Parse(signed(t, s, "fw/a.bin", time.Minute))
	require.NoError(t, err)
	q := good.Query()

	with := func(path, expires, sig string) string {
		return srv.URL + path + "?" + url.Values{"expires": {expires}, "sig": {sig}}.Encode()
	}
	path, expires, sig := good.EscapedPath(), q.Get("expires"), q.Get("sig")
	res, _ := do(t, http.MethodGet, with(path, expires, sig))
	require.Equal(t, http.StatusOK, res.StatusCode)

	// The last character of a base64 signature carries unused bits.
	last := "A"
	if strings.HasSuffix(sig, "A") {
		last = "B"
	}
	other := openTest(t, testEnv(t, srv.URL))
	forged, err := url.Parse(signed(t, other, "fw/a.bin", time.Minute))
	require.NoError(t, err)

	for name, u := range map[string]string{
		"other key":         with("/blobs/fw/b.bin", expires, sig),
		"missing key":       with("/blobs/fw/none", expires, sig),
		"later expiry":      with(path, expires+"0", sig),
		"padded expiry":     with(path, "0"+expires, sig),
		"changed signature": with(path, expires, sig[:len(sig)-1]+last),
		"short signature":   with(path, expires, sig[:len(sig)-1]),
		"no signature":      srv.URL + path,
		"other signing key": forged.String(),
		"dot segments":      with("/blobs/fw/../fw/a.bin", expires, sig),
		"encoded dots":      with("/blobs/fw/%2e%2e/%2e%2e/etc/passwd", expires, sig),
		"encoded slashes":   with("/blobs/..%2f..%2f..%2fetc%2fpasswd", expires, sig),
		"absolute path":     with("/blobs//etc/passwd", expires, sig),
		"directory":         with("/blobs/", expires, sig),
		"prefix missing":    with("/fw/a.bin", expires, sig),
	} {
		res, body := do(t, http.MethodGet, u)
		require.Equal(t, http.StatusForbidden, res.StatusCode, name)
		require.Equal(t, "forbidden\n", body, name)
	}

	// Even a correct signature cannot name a file outside the objects.
	for _, key := range []string{"../../etc/passwd", "a/../../b", "/etc/passwd", ""} {
		u := with("/blobs/"+url.PathEscape(key), expires, s.sign(key, expires))
		res, _ := do(t, http.MethodGet, u)
		require.Equal(t, http.StatusForbidden, res.StatusCode, "%q", key)
	}
}

func TestSignedURLExpiry(t *testing.T) {
	s, _ := serve(t)
	put(t, s, "k", "v")
	start := time.Date(2030, 1, 1, 0, 0, 0, 500_000_000, time.UTC)
	now := start
	var mu sync.Mutex
	s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	u := signed(t, s, "k", time.Minute)

	for after, want := range map[time.Duration]int{
		0:                              http.StatusOK,
		time.Minute:                    http.StatusOK,
		time.Minute + time.Second:      http.StatusForbidden,
		24 * time.Hour:                 http.StatusForbidden,
		time.Minute + time.Millisecond: http.StatusOK, // rounded up to the second
	} {
		mu.Lock()
		now = start.Add(after)
		mu.Unlock()
		res, _ := do(t, http.MethodGet, u)
		require.Equal(t, want, res.StatusCode, after)
	}
}

// Streams tens of megabytes in and out, watching the heap.
func TestLargeObject(t *testing.T) {
	s, _ := serve(t)
	ctx := context.Background()
	const size = 64 << 20
	source := func() io.Reader { return io.LimitReader(mrand.NewChaCha8([32]byte{1}), size) }
	want := sha256.New()
	_, err := io.Copy(want, source())
	require.NoError(t, err)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	info, err := s.Put(ctx, "big", source(), -1, blob.PutOptions{})
	require.NoError(t, err)
	require.EqualValues(t, size, info.Size)

	rc, _, err := s.Get(ctx, "big")
	require.NoError(t, err)
	got := sha256.New()
	_, err = io.Copy(got, rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	require.Equal(t, want.Sum(nil), got.Sum(nil))

	res, err := http.Get(signed(t, s, "big", time.Minute))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.EqualValues(t, size, res.ContentLength)
	got.Reset()
	_, err = io.Copy(got, res.Body)
	require.NoError(t, err)
	require.Equal(t, want.Sum(nil), got.Sum(nil))

	runtime.ReadMemStats(&after)
	require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(size/4))
}
