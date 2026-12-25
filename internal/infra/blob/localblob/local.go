package localblob

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

func init() {
	blob.Register(config.BlobLocal, open)
}

const (
	magic          = "aiblob1\n"
	footerSize     = 4 + len(magic)
	maxMetaSize    = 64 << 10
	maxContentType = 1024
	signingKeySize = 32
)

// meta is the description stored after the content of an object.
type meta struct {
	Key         string    `json:"key"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	ETag        string    `json:"etag"`
	ModTime     time.Time `json:"mod_time"`
}

type store struct {
	objects   string
	tmp       string
	publicURL string
	key       []byte
	log       *slog.Logger
	now       func() time.Time
}

var (
	_ blob.Store       = (*store)(nil)
	_ blob.HTTPServing = (*store)(nil)
)

func open(_ context.Context, cfg config.Blob, env blob.Env) (blob.Store, error) {
	dir := cfg.Local.Dir
	if dir == "" {
		if env.DataDir == "" {
			return nil, errors.New("localblob: neither blob.local.dir nor data_dir is set")
		}
		dir = filepath.Join(env.DataDir, "blobs")
	}
	if len(env.SigningKey) != signingKeySize {
		return nil, fmt.Errorf("localblob: the signing key must be %d bytes", signingKeySize)
	}
	if env.PublicURL == "" {
		return nil, errors.New("localblob: the public URL is not set")
	}
	log := env.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	s := &store{
		objects:   filepath.Join(dir, "objects"),
		tmp:       filepath.Join(dir, "tmp"),
		publicURL: strings.TrimRight(env.PublicURL, "/"),
		key:       append([]byte(nil), env.SigningKey...),
		log:       log,
		now:       time.Now,
	}
	if err := s.prepare(dir); err != nil {
		return nil, fmt.Errorf("localblob: prepare directory: %w", err)
	}
	return s, nil
}

// prepare creates the directory tree and removes what interrupted uploads of
// an earlier run left behind. All shard directories are created up front, so
// that Put never has to make a new directory durable.
func (s *store) prepare(root string) error {
	if err := os.RemoveAll(s.tmp); err != nil {
		return err
	}
	for _, dir := range []string{s.objects, s.tmp} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	for i := range 256 {
		err := os.Mkdir(filepath.Join(s.objects, fmt.Sprintf("%02x", i)), 0o700)
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	for _, dir := range []string{s.objects, root, filepath.Dir(root)} {
		if err := syncDir(dir); err != nil {
			return err
		}
	}
	return nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

func (s *store) path(key string) string {
	sum := sha256.Sum256([]byte(key))
	name := hex.EncodeToString(sum[:])
	return filepath.Join(s.objects, name[:2], name)
}

// ctxReader stops a copy once the context is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Put implements blob.Store.
func (s *store) Put(ctx context.Context, key string, r io.Reader, size int64, opts blob.PutOptions) (blob.ObjectInfo, error) {
	if err := blob.ValidateKey(key); err != nil {
		return blob.ObjectInfo{}, err
	}
	if size < -1 {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: invalid size %d", size)
	}
	contentType := opts.ContentType
	if contentType == "" {
		contentType = blob.DefaultContentType
	}
	if len(contentType) > maxContentType {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: content type longer than %d bytes", maxContentType)
	}
	if err := ctx.Err(); err != nil {
		return blob.ObjectInfo{}, err
	}

	f, err := os.CreateTemp(s.tmp, "put-*")
	if err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: create temporary file: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()

	src := io.Reader(ctxReader{ctx, r})
	if size >= 0 && size < math.MaxInt64 {
		src = io.LimitReader(src, size+1) // one more byte reveals a longer reader
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), src)
	if err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: write object: %w", err)
	}
	if size >= 0 && n != size {
		return blob.ObjectInfo{}, fmt.Errorf("%w: announced %d bytes", blob.ErrSizeMismatch, size)
	}

	m := meta{
		Key:         key,
		Size:        n,
		ContentType: contentType,
		ETag:        hex.EncodeToString(sum.Sum(nil)),
		ModTime:     s.now().UTC(),
	}
	trailer, err := json.Marshal(m)
	if err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: encode metadata: %w", err)
	}
	trailer = binary.BigEndian.AppendUint32(trailer, uint32(len(trailer)))
	trailer = append(trailer, magic...)
	if _, err := f.Write(trailer); err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: write metadata: %w", err)
	}
	if err := f.Sync(); err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: sync object: %w", err)
	}
	if err := f.Close(); err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: close object: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return blob.ObjectInfo{}, err
	}
	dst := s.path(key)
	if err := os.Rename(f.Name(), dst); err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: replace object: %w", err)
	}
	committed = true
	if err := syncDir(filepath.Dir(dst)); err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("localblob: sync directory: %w", err)
	}
	return m.info(), nil
}

func (m meta) info() blob.ObjectInfo {
	return blob.ObjectInfo{Key: m.Key, Size: m.Size, ContentType: m.ContentType, ETag: m.ETag, ModTime: m.ModTime}
}

// openObject opens the file of a valid key. The content is its first
// meta.Size bytes, and stays readable if the object is replaced or deleted.
func (s *store) openObject(key string) (*os.File, meta, error) {
	f, err := os.Open(s.path(key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, meta{}, blob.ErrNotFound
	}
	if err != nil {
		return nil, meta{}, fmt.Errorf("localblob: open object: %w", err)
	}
	m, err := readMeta(f)
	if err == nil && m.Key != key {
		err = errors.New("file belongs to another key")
	}
	if err != nil {
		_ = f.Close()
		return nil, meta{}, fmt.Errorf("localblob: object %q is damaged: %w", key, err)
	}
	return f, m, nil
}

func readMeta(f *os.File) (m meta, err error) {
	st, err := f.Stat()
	if err != nil {
		return m, err
	}
	end := st.Size() - int64(footerSize)
	if end < 0 {
		return m, errors.New("file too short")
	}
	footer := make([]byte, footerSize)
	if _, err := f.ReadAt(footer, end); err != nil {
		return m, err
	}
	n := int64(binary.BigEndian.Uint32(footer))
	if string(footer[4:]) != magic || n > maxMetaSize || n > end {
		return m, errors.New("bad footer")
	}
	b := make([]byte, n)
	if _, err := f.ReadAt(b, end-n); err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, err
	}
	if m.Size != end-n {
		return m, errors.New("size does not match the content")
	}
	return m, nil
}

type object struct {
	*io.SectionReader
	io.Closer
}

// Get implements blob.Store.
func (s *store) Get(_ context.Context, key string) (io.ReadCloser, blob.ObjectInfo, error) {
	if err := blob.ValidateKey(key); err != nil {
		return nil, blob.ObjectInfo{}, err
	}
	f, m, err := s.openObject(key)
	if err != nil {
		return nil, blob.ObjectInfo{}, err
	}
	return object{io.NewSectionReader(f, 0, m.Size), f}, m.info(), nil
}

// Stat implements blob.Store.
func (s *store) Stat(_ context.Context, key string) (blob.ObjectInfo, error) {
	if err := blob.ValidateKey(key); err != nil {
		return blob.ObjectInfo{}, err
	}
	f, m, err := s.openObject(key)
	if err != nil {
		return blob.ObjectInfo{}, err
	}
	_ = f.Close()
	return m.info(), nil
}

// Delete implements blob.Store.
func (s *store) Delete(_ context.Context, key string) error {
	if err := blob.ValidateKey(key); err != nil {
		return err
	}
	path := s.path(key)
	if err := os.Remove(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("localblob: delete object: %w", err)
	}
	if err := syncDir(filepath.Dir(path)); err != nil {
		return fmt.Errorf("localblob: sync directory: %w", err)
	}
	return nil
}

// Ping implements blob.Store. It checks that a file can be created.
func (s *store) Ping(context.Context) error {
	if _, err := os.Stat(s.objects); err != nil {
		return fmt.Errorf("localblob: %w", err)
	}
	f, err := os.CreateTemp(s.tmp, "ping-*")
	if err != nil {
		return fmt.Errorf("localblob: %w", err)
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

// Close implements blob.Store.
func (s *store) Close() error { return nil }
