package rest

import (
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"math"
	"net/url"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/iam"
)

// Lists in an order that ids cannot resume, such as by name, are paged by
// position. An entry added or removed between two pages can shift it by one.

// OffsetPage is Page for such a list. filters must name the order too. It also
// returns how many entries the earlier pages had.
func (r *Request) OffsetPage(list string, filters ...string) (Page, int, error) {
	p, err := r.Page(list+"\x00offset", filters...)
	if err != nil || p.After == uuid.Nil {
		return p, 0, err
	}
	n := binary.BigEndian.Uint64(p.After[8:])
	if n > math.MaxInt32 {
		return p, 0, Field("cursor", iam.InvalidFormat)
	}
	return p, int(n), nil
}

// PaginateOffset is Paginate for the rows that start at offset.
func PaginateOffset[R, T any](p Page, offset int, rows []R, view func(R) T) (List[T], error) {
	var next uuid.UUID
	binary.BigEndian.PutUint64(next[8:], uint64(offset+p.Limit))
	// Only the key of the last row of a full page is used.
	return Paginate(p, rows, func(R) uuid.UUID { return next }, view)
}

// List returns what has been collected, for the parameters of an operation that
// has no body.
func (f *Fields) List() []FieldError { return f.list }

// Members lists the names of the members of the body that Decode has read,
// sorted.
func (r *Request) Members() []string {
	var m map[string]jsontext.Value
	if json.Unmarshal(r.body, &m) != nil {
		return nil
	}
	return slices.Sorted(maps.Keys(m))
}

// PathValue returns a parameter of the path that is not an id.
func (r *Request) PathValue(name string) string {
	v := chi.URLParam(r.r, name)
	// chi gives the parameter as it is escaped in a path that needed escaping.
	if r.r.URL.RawPath != "" {
		if u, err := url.PathUnescape(v); err == nil {
			return u
		}
	}
	return v
}
