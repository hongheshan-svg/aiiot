package s3blob

import (
	"bytes"
	"context"
	"crypto/md5" // S3 checks uploads against a Content-MD5 header
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

func init() {
	blob.Register(config.BlobS3, open)
}

const (
	// minPartSize is how much of an object is held in memory at a time, and
	// the size above which it is uploaded in parts.
	minPartSize  = 8 << 20
	maxParts     = 10_000
	maxTTL       = 7 * 24 * time.Hour
	abortTimeout = 30 * time.Second
	fallback     = "us-east-1"
)

type store struct {
	client *minio.Core
	// signer only builds URLs, for the address devices use. Its region is set,
	// so that it never has to ask the server.
	signer *minio.Client
	bucket string
}

var _ blob.Store = (*store)(nil)

func open(ctx context.Context, cfg config.Blob, env blob.Env) (blob.Store, error) {
	c := cfg.S3
	log := env.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if c.AccessKey.Reveal() == "" || c.SecretKey.Reveal() == "" {
		return nil, errors.New("s3blob: blob.s3.access_key and blob.s3.secret_key are required")
	}
	if c.Bucket == "" {
		return nil, errors.New("s3blob: blob.s3.bucket is required")
	}
	options := func(secure bool, region string) *minio.Options {
		lookup := minio.BucketLookupDNS
		if c.PathStyle {
			lookup = minio.BucketLookupPath
		}
		return &minio.Options{
			Creds:        credentials.NewStaticV4(c.AccessKey.Reveal(), c.SecretKey.Reveal(), ""),
			Secure:       secure,
			Region:       region,
			BucketLookup: lookup,
			MaxRetries:   3,
		}
	}

	client, err := minio.NewCore(c.Endpoint, options(c.UseSSL, c.Region))
	if err != nil {
		return nil, fmt.Errorf("s3blob: blob.s3.endpoint: %w", err)
	}
	s := &store{client: client, bucket: c.Bucket}
	if err := s.Ping(ctx); err != nil {
		return nil, err
	}

	region := c.Region
	if region == "" {
		if region, err = client.GetBucketLocation(ctx, c.Bucket); err != nil || region == "" {
			log.WarnContext(ctx, "cannot learn the bucket region; set blob.s3.region",
				"assumed", fallback, "error", err)
			region = fallback
		}
	}
	host, secure := c.Endpoint, c.UseSSL
	if c.PublicEndpoint != "" {
		u, err := url.Parse(c.PublicEndpoint)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || strings.Trim(u.Path, "/") != "" {
			return nil, errors.New("s3blob: blob.s3.public_endpoint must be http(s)://host[:port]")
		}
		host, secure = u.Host, u.Scheme == "https"
	}
	if s.signer, err = minio.New(host, options(secure, region)); err != nil {
		return nil, fmt.Errorf("s3blob: blob.s3.public_endpoint: %w", err)
	}
	return s, nil
}

// wrap turns a client error into this package's error for one object.
func wrap(op, key string, err error) error {
	res := minio.ToErrorResponse(err)
	if res.Code == minio.NoSuchKey {
		return blob.ErrNotFound
	}
	if res.Code != "" {
		return fmt.Errorf("s3blob: %s %q: %s: %w", op, key, res.Code, err)
	}
	return fmt.Errorf("s3blob: %s %q: %w", op, key, err)
}

// Ping implements blob.Store. It is one HEAD request on the bucket.
func (s *store) Ping(ctx context.Context) error {
	ok, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("s3blob: cannot access bucket %q: %w", s.bucket, err)
	}
	if !ok {
		return fmt.Errorf("s3blob: bucket %q does not exist; create it first", s.bucket)
	}
	return nil
}

// Put implements blob.Store. The object is read one part at a time, and the
// request that makes it visible is sent only after r has ended at the
// announced length.
func (s *store) Put(ctx context.Context, key string, r io.Reader, size int64, opts blob.PutOptions) (blob.ObjectInfo, error) {
	var none blob.ObjectInfo
	if err := blob.ValidateKey(key); err != nil {
		return none, err
	}
	if size < -1 {
		return none, fmt.Errorf("s3blob: invalid size %d", size)
	}
	contentType := opts.ContentType
	if contentType == "" {
		contentType = blob.DefaultContentType
	}

	partSize := int64(minPartSize)
	if size > partSize*maxParts {
		partSize = (size-1)/maxParts + 1
	}
	if size >= 0 && size < math.MaxInt64 {
		r = io.LimitReader(r, size+1) // one more byte reveals a longer reader
	}

	var (
		buf, part []byte // buf is reused; part is what of it holds data
		total     int64
	)
	if size >= 0 {
		buf = make([]byte, min(size+1, partSize))
	}
	// next reads the following part and reports whether r has ended.
	next := func() (bool, error) {
		n, ended := 0, false
		for !ended && int64(n) < partSize {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			if n == len(buf) { // grow, but never beyond one part
				grown := make([]byte, min(max(2*int64(n), 64<<10), partSize))
				copy(grown, buf)
				buf = grown
			}
			m, err := r.Read(buf[n:])
			n += m
			if errors.Is(err, io.EOF) {
				ended = true
			} else if err != nil {
				return false, fmt.Errorf("s3blob: read object %q: %w", key, err)
			}
		}
		part = buf[:n]
		total += int64(n)
		if size >= 0 && (total > size || ended && total != size) {
			return false, fmt.Errorf("%w: announced %d bytes", blob.ErrSizeMismatch, size)
		}
		return ended, nil
	}
	done := func(etag string) blob.ObjectInfo {
		return blob.ObjectInfo{
			Key: key, Size: total, ContentType: contentType, ETag: strings.Trim(etag, `"`),
			ModTime: time.Now().UTC().Truncate(time.Second),
		}
	}
	// Payloads are left out of the signature, which some S3 implementations
	// require, and are protected by Content-MD5 instead.
	put := minio.PutObjectOptions{ContentType: contentType, DisableContentSha256: true}

	ended, err := next()
	if err != nil {
		return none, err
	}
	if ended {
		info, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(part), total,
			contentMD5(part), "", put)
		if err != nil {
			return none, wrap("put", key, err)
		}
		return done(info.ETag), nil
	}

	id, err := s.client.NewMultipartUpload(ctx, s.bucket, key, put)
	if err != nil {
		return none, wrap("put", key, err)
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
		defer cancel()
		_ = s.client.AbortMultipartUpload(ctx, s.bucket, key, id) // the first error matters
	}()

	var parts []minio.CompletePart
	for {
		if len(part) > 0 {
			number := len(parts) + 1
			if number > maxParts {
				return none, fmt.Errorf("s3blob: object %q needs more than %d parts", key, maxParts)
			}
			uploaded, err := s.client.PutObjectPart(ctx, s.bucket, key, id, number, bytes.NewReader(part),
				int64(len(part)), minio.PutObjectPartOptions{Md5Base64: contentMD5(part), DisableContentSha256: true})
			if err != nil {
				return none, wrap("put", key, err)
			}
			parts = append(parts, minio.CompletePart{PartNumber: number, ETag: uploaded.ETag})
		}
		if ended {
			break
		}
		if ended, err = next(); err != nil {
			return none, err
		}
	}
	info, err := s.client.CompleteMultipartUpload(ctx, s.bucket, key, id, parts, minio.PutObjectOptions{})
	if err != nil {
		return none, wrap("put", key, err)
	}
	committed = true
	return done(info.ETag), nil
}

func contentMD5(b []byte) string {
	sum := md5.Sum(b)
	return base64.StdEncoding.EncodeToString(sum[:])
}

func objectInfo(key string, o minio.ObjectInfo) blob.ObjectInfo {
	contentType := o.ContentType
	if contentType == "" {
		contentType = blob.DefaultContentType
	}
	return blob.ObjectInfo{Key: key, Size: o.Size, ContentType: contentType, ETag: o.ETag, ModTime: o.LastModified}
}

// Get implements blob.Store.
func (s *store) Get(ctx context.Context, key string) (io.ReadCloser, blob.ObjectInfo, error) {
	if err := blob.ValidateKey(key); err != nil {
		return nil, blob.ObjectInfo{}, err
	}
	// Unlike Client.GetObject, this sends the request now.
	rc, info, _, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, blob.ObjectInfo{}, wrap("get", key, err)
	}
	return rc, objectInfo(key, info), nil
}

// Stat implements blob.Store.
func (s *store) Stat(ctx context.Context, key string) (blob.ObjectInfo, error) {
	if err := blob.ValidateKey(key); err != nil {
		return blob.ObjectInfo{}, err
	}
	info, err := s.client.Client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return blob.ObjectInfo{}, wrap("stat", key, err)
	}
	return objectInfo(key, info), nil
}

// Delete implements blob.Store.
func (s *store) Delete(ctx context.Context, key string) error {
	if err := blob.ValidateKey(key); err != nil {
		return err
	}
	err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	if err != nil {
		if err = wrap("delete", key, err); !errors.Is(err, blob.ErrNotFound) {
			return err
		}
	}
	return nil
}

// SignedURL implements blob.Store.
func (s *store) SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if err := blob.ValidateKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 || ttl > maxTTL {
		return "", fmt.Errorf("s3blob: ttl must be positive and at most %s", maxTTL)
	}
	// S3 counts whole seconds from a signing time that is rounded down, so one
	// more second keeps the URL valid for all of ttl.
	ttl = min((ttl + 2*time.Second - 1).Truncate(time.Second), maxTTL)
	u, err := s.signer.PresignedGetObject(ctx, s.bucket, key, ttl, nil)
	if err != nil {
		return "", wrap("sign", key, err)
	}
	return u.String(), nil
}

// Close implements blob.Store.
func (s *store) Close() error { return nil }
