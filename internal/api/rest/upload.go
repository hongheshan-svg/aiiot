package rest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"

	"github.com/hongheshan-svg/aiiot/internal/iam"
)

// multipartOverhead is what a multipart body may add to the file it carries.
const multipartOverhead = 64 << 10

// File reads a multipart/form-data body that carries one file, in the part
// named name, of at most limit bytes; more is refused with 413 and the code
// tooLarge. Call it before Idempotent, which then compares the file itself:
// the boundary of a repeated request may differ.
func (r *Request) File(name string, limit int64, tooLarge string) ([]byte, error) {
	media, params, err := mime.ParseMediaType(r.Header("Content-Type"))
	if err != nil || media != "multipart/form-data" || params["boundary"] == "" {
		return nil, Malformed()
	}
	body := http.MaxBytesReader(r.w, r.r.Body, limit+multipartOverhead)
	fail := func(err error) error {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return E(http.StatusRequestEntityTooLarge, tooLarge)
		}
		return Malformed()
	}
	parts := multipart.NewReader(body, params["boundary"])
	var file []byte
	for {
		part, err := parts.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fail(err)
		}
		if part.FormName() != name {
			return nil, Field(clipName(part.FormName()), "unknown")
		}
		if file != nil {
			return nil, Malformed()
		}
		var b bytes.Buffer
		if _, err := io.Copy(&b, io.LimitReader(part, limit+1)); err != nil {
			return nil, fail(err)
		}
		if int64(b.Len()) > limit {
			return nil, E(http.StatusRequestEntityTooLarge, tooLarge)
		}
		file = append([]byte{}, b.Bytes()...)
	}
	if len(file) == 0 {
		return nil, Field(name, iam.Required)
	}
	r.body, r.read = file, true
	return file, nil
}

// maxFormValue bounds a member of a form beside the file.
const maxFormValue = 64 << 10

// Upload reads a multipart/form-data body of the members named in fields and of
// one file in the part named name. The file, of at most limit bytes, is handed
// to take as it arrives, so it is not held in memory; more is refused with 413
// and the code tooLarge. take reads all of it. A request like this cannot be
// made idempotent.
func (r *Request) Upload(name string, limit int64, tooLarge string, take func(io.Reader) error,
	fields ...string) (map[string]string, error) {
	media, params, err := mime.ParseMediaType(r.Header("Content-Type"))
	if err != nil || media != "multipart/form-data" || params["boundary"] == "" {
		return nil, Malformed()
	}
	body := http.MaxBytesReader(r.w, r.r.Body, limit+maxFormValue+multipartOverhead)
	fail := func(err error) error {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return E(http.StatusRequestEntityTooLarge, tooLarge)
		}
		return Malformed()
	}
	parts := multipart.NewReader(body, params["boundary"])
	values, got := map[string]string{}, false
	for {
		part, err := parts.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fail(err)
		}
		field := part.FormName()
		if _, twice := values[field]; twice || field == name && got {
			return nil, Malformed()
		}
		switch {
		case field == name:
			got = true
			read := &counted{r: part}
			if err := take(read); err != nil {
				if read.err != nil {
					return nil, fail(read.err)
				}
				return nil, err
			}
		case slices.Contains(fields, field):
			b, err := io.ReadAll(io.LimitReader(part, maxFormValue+1))
			if err != nil {
				return nil, fail(err)
			}
			if len(b) > maxFormValue {
				return nil, Field(field, iam.InvalidFormat)
			}
			values[field] = string(b)
		default:
			return nil, Field(clipName(field), "unknown")
		}
	}
	if !got {
		return nil, Field(name, iam.Required)
	}
	return values, nil
}

// Files reads a multipart/form-data body of the members named in fields and of
// files in parts that are all named name: at most count of them, each of at
// most limit bytes, else 413 with the code tooLarge. A request like this cannot
// be made idempotent.
func (r *Request) Files(name string, count int, limit int64, tooLarge string,
	fields ...string) ([][]byte, map[string]string, error) {
	media, params, err := mime.ParseMediaType(r.Header("Content-Type"))
	if err != nil || media != "multipart/form-data" || params["boundary"] == "" {
		return nil, nil, Malformed()
	}
	body := http.MaxBytesReader(r.w, r.r.Body, int64(count)*limit+maxFormValue+multipartOverhead)
	fail := func(err error) error {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return E(http.StatusRequestEntityTooLarge, tooLarge)
		}
		return Malformed()
	}
	parts := multipart.NewReader(body, params["boundary"])
	var files [][]byte
	values := map[string]string{}
	for {
		part, err := parts.NextRawPart()
		if errors.Is(err, io.EOF) {
			return files, values, nil
		}
		if err != nil {
			return nil, nil, fail(err)
		}
		field := part.FormName()
		_, twice := values[field]
		bound := limit
		switch {
		case field == name && len(files) < count:
		case field == name:
			return nil, nil, Field(name, iam.NotAllowed)
		case twice:
			return nil, nil, Malformed()
		case slices.Contains(fields, field):
			bound = maxFormValue
		default:
			return nil, nil, Field(clipName(field), "unknown")
		}
		b, err := io.ReadAll(io.LimitReader(part, bound+1))
		switch {
		case err != nil:
			return nil, nil, fail(err)
		case int64(len(b)) > bound && field == name:
			return nil, nil, E(http.StatusRequestEntityTooLarge, tooLarge)
		case int64(len(b)) > bound:
			return nil, nil, Field(field, iam.InvalidFormat)
		}
		if field == name {
			files = append(files, b)
		} else {
			values[field] = string(b)
		}
	}
}

// counted remembers why reading failed.
type counted struct {
	r   io.Reader
	err error
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		c.err = err
	}
	return n, err
}

// Form is File with members beside the file: those named in fields, each at
// most once. A repeated request with the same members and file is the same to
// Idempotent, whatever its boundary and order. Call it before Idempotent.
func (r *Request) Form(name string, limit int64, tooLarge string, fields ...string) ([]byte, map[string]string, error) {
	var file []byte
	values, err := r.Upload(name, limit, tooLarge, func(part io.Reader) error {
		b, err := io.ReadAll(io.LimitReader(part, limit+1))
		if err != nil {
			return err
		}
		if int64(len(b)) > limit {
			return E(http.StatusRequestEntityTooLarge, tooLarge)
		}
		file = b
		return nil
	}, fields...)
	if err != nil {
		return nil, nil, err
	}
	if len(file) == 0 {
		return nil, nil, Field(name, iam.Required)
	}
	var body bytes.Buffer
	for _, field := range fields {
		if v, ok := values[field]; ok {
			fmt.Fprintf(&body, "%s=%q\n", field, v)
		}
	}
	body.Write(file)
	r.body, r.read = body.Bytes(), true
	return file, values, nil
}
