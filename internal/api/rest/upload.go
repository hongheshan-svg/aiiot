package rest

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"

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
