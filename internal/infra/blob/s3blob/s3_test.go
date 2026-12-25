package s3blob

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	mrand "math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

// testConfig describes the server the tests run against:
//
//	AIIOT_TEST_S3_ENDPOINT    host:port; without it the tests are skipped
//	AIIOT_TEST_S3_ACCESS_KEY
//	AIIOT_TEST_S3_SECRET_KEY
//	AIIOT_TEST_S3_BUCKET      created if missing; default "aiiot-test"
//	AIIOT_TEST_S3_REGION      optional
//	AIIOT_TEST_S3_USE_SSL     "true" for https
//	AIIOT_TEST_S3_PATH_STYLE  "false" for virtual-hosted style
func testConfig(t *testing.T) config.S3 {
	t.Helper()
	endpoint := os.Getenv("AIIOT_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("AIIOT_TEST_S3_ENDPOINT is not set")
	}
	return config.S3{
		Endpoint:  endpoint,
		AccessKey: config.Secret(os.Getenv("AIIOT_TEST_S3_ACCESS_KEY")),
		SecretKey: config.Secret(os.Getenv("AIIOT_TEST_S3_SECRET_KEY")),
		Bucket:    cmp.Or(os.Getenv("AIIOT_TEST_S3_BUCKET"), "aiiot-test"),
		Region:    os.Getenv("AIIOT_TEST_S3_REGION"),
		UseSSL:    os.Getenv("AIIOT_TEST_S3_USE_SSL") == "true",
		PathStyle: os.Getenv("AIIOT_TEST_S3_PATH_STYLE") != "false",
	}
}

func openConfig(c config.S3) (blob.Store, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return blob.Open(ctx, config.Blob{Driver: config.BlobS3, S3: c}, blob.Env{})
}

func openTest(t *testing.T, c config.S3) *store {
	t.Helper()
	s, err := openConfig(c)
	if err != nil && strings.Contains(err.Error(), "does not exist") {
		createBucket(t, c)
		s, err = openConfig(c)
	}
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s.(*store)
}

// createBucket is for the tests only: the driver never creates buckets.
func createBucket(t *testing.T, c config.S3) {
	t.Helper()
	client, err := minio.New(c.Endpoint, &minio.Options{
		Creds:  credentialsOf(c),
		Secure: c.UseSSL, Region: c.Region, BucketLookup: minio.BucketLookupPath,
	})
	require.NoError(t, err)
	require.NoError(t, client.MakeBucket(context.Background(), c.Bucket, minio.MakeBucketOptions{Region: c.Region}))
}

func testKey() string { return "test/" + rand.Text() + "/固件 a+b.bin" }

func fetch(t *testing.T, method, u string, header ...string) (int, string) {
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
	return res.StatusCode, string(b)
}

func TestSuite(t *testing.T) {
	c := testConfig(t)
	infratest.BlobSuite(t, func(t *testing.T) blob.Store { return openTest(t, c) })
}

func TestSignedURLOverHTTP(t *testing.T) {
	s := openTest(t, testConfig(t))
	ctx := context.Background()
	key := testKey()
	_, err := s.Put(ctx, key, strings.NewReader("0123456789"), 10, blob.PutOptions{ContentType: "application/x-firmware"})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Delete(ctx, key)) })

	u, err := s.SignedURL(ctx, key, time.Minute)
	require.NoError(t, err)
	res, err := http.Get(u)
	require.NoError(t, err)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Equal(t, http.StatusOK, res.StatusCode, string(body))
	require.Equal(t, "0123456789", string(body))
	require.Equal(t, "application/x-firmware", res.Header.Get("Content-Type"))
	require.EqualValues(t, 10, res.ContentLength)
	status, part := fetch(t, http.MethodGet, u, "Range", "bytes=2-5")
	require.Equal(t, http.StatusPartialContent, status)
	require.Equal(t, "2345", part)

	parsed, err := url.Parse(u)
	require.NoError(t, err)
	for name, change := range map[string]func(*url.URL, url.Values){
		"key":       func(u *url.URL, _ url.Values) { u.Path += "x"; u.RawPath = "" },
		"expiry":    func(_ *url.URL, q url.Values) { q.Set("X-Amz-Expires", "3600") },
		"signature": func(_ *url.URL, q url.Values) { q.Set("X-Amz-Signature", strings.Repeat("0", 64)) },
		"unsigned":  func(_ *url.URL, q url.Values) { clear(q) },
	} {
		bad := *parsed
		q := bad.Query()
		change(&bad, q)
		bad.RawQuery = q.Encode()
		status, _ := fetch(t, http.MethodGet, bad.String())
		require.Equal(t, http.StatusForbidden, status, name)
	}

	short, err := s.SignedURL(ctx, key, time.Second)
	require.NoError(t, err)
	status, _ = fetch(t, http.MethodGet, short)
	require.Equal(t, http.StatusOK, status)
	require.Eventually(t, func() bool {
		status, _ := fetch(t, http.MethodGet, short)
		return status == http.StatusForbidden
	}, 6*time.Second, 200*time.Millisecond)

	_, err = s.SignedURL(ctx, key, 7*24*time.Hour)
	require.NoError(t, err)
	_, err = s.SignedURL(ctx, key, 7*24*time.Hour+time.Second)
	require.Error(t, err)
}

// A URL signed for the public endpoint works when it reaches the storage
// through that address, here a proxy that passes the Host header on.
func TestPublicEndpoint(t *testing.T) {
	c := testConfig(t)
	if !c.PathStyle {
		t.Skip("the proxy has a single host name")
	}
	scheme := "http"
	if c.UseSSL {
		scheme = "https"
	}
	var hits atomic.Int32
	var keepHost atomic.Bool
	keepHost.Store(true)
	proxy := httptest.NewServer(&httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		hits.Add(1)
		r.SetURL(&url.URL{Scheme: scheme, Host: c.Endpoint})
		if keepHost.Load() {
			r.Out.Host = r.In.Host
		}
	}})
	t.Cleanup(proxy.Close)
	c.PublicEndpoint = proxy.URL
	s := openTest(t, c)

	ctx := context.Background()
	key := testKey()
	_, err := s.Put(ctx, key, strings.NewReader("public"), 6, blob.PutOptions{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Delete(ctx, key)) })
	require.Zero(t, hits.Load(), "the driver itself uses the endpoint")

	u, err := s.SignedURL(ctx, key, time.Minute)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(u, proxy.URL+"/"+c.Bucket+"/"), u)
	require.Zero(t, hits.Load())
	status, body := fetch(t, http.MethodGet, u)
	require.Equal(t, http.StatusOK, status, body)
	require.Equal(t, "public", body)
	require.EqualValues(t, 1, hits.Load())

	keepHost.Store(false) // the signature covers the host
	status, _ = fetch(t, http.MethodGet, u)
	require.Equal(t, http.StatusForbidden, status)
}

// Signing needs no server, not even to resolve the public host.
func TestSignedURLAddress(t *testing.T) {
	c := testConfig(t)
	openTest(t, c) // makes sure the bucket exists
	for _, pathStyle := range []bool{true, false} {
		c.PathStyle = true
		c.PublicEndpoint = "https://cdn.invalid:8443"
		s := openTest(t, c)
		if !pathStyle {
			c.PathStyle = false
			signer, err := minio.New("cdn.invalid:8443", &minio.Options{
				Creds: credentialsOf(c), Secure: true, Region: "us-east-1", BucketLookup: minio.BucketLookupDNS,
			})
			require.NoError(t, err)
			s.signer = signer
		}
		u, err := s.SignedURL(context.Background(), "a/b", time.Minute)
		require.NoError(t, err)
		if pathStyle {
			require.True(t, strings.HasPrefix(u, "https://cdn.invalid:8443/"+c.Bucket+"/a/b?"), u)
		} else {
			require.True(t, strings.HasPrefix(u, "https://"+c.Bucket+".cdn.invalid:8443/a/b?"), u)
		}
	}
}

func TestMultipart(t *testing.T) {
	s := openTest(t, testConfig(t))
	ctx := context.Background()
	for _, tc := range []struct {
		name            string
		length, declare int64
	}{
		{"unknown size", 64<<20 + 123, -1},
		{"known size", 2*minPartSize + 1, 2*minPartSize + 1},
		{"exact parts", 2 * minPartSize, -1},
		{"one part", minPartSize, minPartSize},
		{"empty", 0, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := testKey()
			source := func() io.Reader { return io.LimitReader(mrand.NewChaCha8([32]byte{2}), tc.length) }
			want := sha256.New()
			_, err := io.Copy(want, source())
			require.NoError(t, err)

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			info, err := s.Put(ctx, key, source(), tc.declare, blob.PutOptions{ContentType: "audio/ogg"})
			require.NoError(t, err)
			runtime.ReadMemStats(&after)
			require.Equal(t, tc.length, info.Size)
			require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(5*minPartSize))

			rc, got, err := s.Get(ctx, key)
			require.NoError(t, err)
			sum := sha256.New()
			_, err = io.Copy(sum, rc)
			require.NoError(t, err)
			require.NoError(t, rc.Close())
			require.Equal(t, want.Sum(nil), sum.Sum(nil))
			require.Equal(t, info.ETag, got.ETag)
			require.Equal(t, "audio/ogg", got.ContentType)
			require.NoError(t, s.Delete(ctx, key))
		})
	}
}

// Uploads that fail after parts were sent leave the old object and no parts.
func TestFailedMultipart(t *testing.T) {
	s := openTest(t, testConfig(t))
	ctx := context.Background()
	key := testKey()
	_, err := s.Put(ctx, key, strings.NewReader("old"), 3, blob.PutOptions{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Delete(ctx, key)) })

	const length = minPartSize + 100
	long := func() io.Reader { return io.LimitReader(mrand.NewChaCha8([32]byte{3}), length) }
	for _, declared := range []int64{length - 1, length + 1, minPartSize, minPartSize * 3} {
		_, err := s.Put(ctx, key, long(), declared, blob.PutOptions{})
		require.ErrorIs(t, err, blob.ErrSizeMismatch, declared)
	}
	boom := errors.New("boom")
	_, err = s.Put(ctx, key, io.MultiReader(long(), iotest.ErrReader(boom)), -1, blob.PutOptions{})
	require.ErrorIs(t, err, boom)

	cancelled, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err = s.Put(cancelled, key, io.MultiReader(long(), readerFunc(func([]byte) (int, error) {
		cancel()
		return 0, io.EOF
	})), -1, blob.PutOptions{})
	require.ErrorIs(t, err, context.Canceled)

	rc, _, err := s.Get(ctx, key)
	require.NoError(t, err)
	body, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	require.Equal(t, "old", string(body))
	uploads, err := s.client.ListMultipartUploads(ctx, s.bucket, key, "", "", "", 100)
	require.NoError(t, err)
	require.Empty(t, uploads.Uploads)
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestMissingBucket(t *testing.T) {
	c := testConfig(t)
	c.Bucket = "aiiot-missing-" + strings.ToLower(rand.Text())
	for _, region := range []string{c.Region, "us-east-1"} {
		c.Region = region
		_, err := openConfig(c)
		require.ErrorContains(t, err, c.Bucket)
		require.ErrorContains(t, err, "does not exist")
	}
	_, err := openConfig(c) // Open must not have created it
	require.Error(t, err)

	s := openTest(t, testConfig(t))
	s.bucket = c.Bucket
	require.ErrorContains(t, s.Ping(context.Background()), "does not exist")
	_, err = s.Stat(context.Background(), "k")
	require.Error(t, err)
	_, _, err = s.Get(context.Background(), "k")
	require.Error(t, err)
	require.NotErrorIs(t, err, blob.ErrNotFound)
}

func TestWrongCredentials(t *testing.T) {
	good := testConfig(t)
	openTest(t, good)
	wrongSecret, wrongKey := good, good
	wrongSecret.SecretKey = config.Secret("wrong-" + rand.Text())
	wrongKey.AccessKey = config.Secret("nobody" + rand.Text()[:8])
	for _, c := range []config.S3{wrongSecret, wrongKey} {
		_, err := openConfig(c)
		require.ErrorContains(t, err, "cannot access bucket")
		require.NotContains(t, err.Error(), c.SecretKey.Reveal())
		require.NotContains(t, err.Error(), good.SecretKey.Reveal())
	}
}

func TestOpenRejects(t *testing.T) {
	for _, c := range []config.S3{
		{Endpoint: "localhost:1", Bucket: "bucket"},
		{Endpoint: "localhost:1", AccessKey: "a", SecretKey: "not-shown"},
		{Endpoint: "http://localhost:1", Bucket: "bucket", AccessKey: "a", SecretKey: "not-shown"},
		{Endpoint: "127.0.0.1:1", Bucket: "bucket", AccessKey: "a", SecretKey: "not-shown", PathStyle: true},
	} {
		_, err := openConfig(c)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "not-shown")
	}
}

func credentialsOf(c config.S3) *credentials.Credentials {
	return credentials.NewStaticV4(c.AccessKey.Reveal(), c.SecretKey.Reveal(), "")
}
