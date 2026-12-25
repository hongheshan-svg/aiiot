package rest

import (
	"bytes"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// The page sizes of the contracts.
const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// Page is the page a list operation was asked for. The list is ordered by id,
// ascending or descending: query what comes after After, Fetch rows, and hand
// them to Paginate.
type Page struct {
	Limit int
	// After is the id the previous page ended with; uuid.Nil for the first.
	After uuid.UUID

	server *Server
	bound  []byte
}

// Fetch is how many rows to query: one more than the page, to see whether
// another follows.
func (p Page) Fetch() int { return p.Limit + 1 }

// Page reads limit and cursor. list names the operation, and filters every
// parameter that changes what is listed, including the caller when the list is
// their own: a cursor works only for the same list, filters and tenant.
func (r *Request) Page(list string, filters ...string) (Page, error) {
	p := Page{Limit: DefaultLimit, server: r.server}
	if v := r.r.URL.Query(); v.Has("limit") {
		n, err := strconv.Atoi(v.Get("limit"))
		if err != nil {
			return p, Field("limit", iam.InvalidFormat)
		}
		if n < 1 || n > MaxLimit {
			return p, Field("limit", "out_of_range")
		}
		p.Limit = n
	}
	scope := "platform"
	if id, ok := tenancy.Tenant(r.Context()); ok {
		scope = id.String()
	}
	p.bound = []byte(strings.Join(append([]string{list, scope}, filters...), "\x00"))
	cursor := r.Query("cursor")
	if cursor == "" {
		return p, nil
	}
	sealed, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil {
		return p, Field("cursor", iam.InvalidFormat)
	}
	raw, err := r.server.cursor.Open(sealed, p.bound)
	if err != nil {
		return p, Field("cursor", iam.InvalidFormat)
	}
	if p.After, err = uuid.FromBytes(raw); err != nil {
		return p, Field("cursor", iam.InvalidFormat)
	}
	return p, nil
}

// PageParts is Page for a list made of parts, one after the other: a cursor
// continues one of them, and part is its index, 0 without a cursor. The page is
// bound to that part; Part binds the next cursor to another.
func (r *Request) PageParts(list string, parts []string, filters ...string) (p Page, part int, err error) {
	var first error
	for i, name := range parts {
		p, err = r.Page(list, append(slices.Clip(filters), name)...)
		if err == nil {
			return p, i, nil
		}
		if first == nil {
			first = err
		}
	}
	return p, 0, first
}

// Part binds the next cursor of a page of PageParts to the named part.
func (p Page) Part(name string) Page {
	i := bytes.LastIndexByte(p.bound, 0)
	p.bound = append(slices.Clip(p.bound[:i+1]), name...)
	return p
}

// List is the body of a list operation.
type List[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor"`
}

// Paginate turns the up to Fetch rows of a query into the page: view renders a
// row and id gives the key the list is ordered by.
func Paginate[R, T any](p Page, rows []R, id func(R) uuid.UUID, view func(R) T) (List[T], error) {
	out := List[T]{Items: []T{}}
	if len(rows) > p.Limit {
		rows = rows[:p.Limit]
		last := id(rows[len(rows)-1])
		sealed, err := p.server.cursor.Seal(last[:], p.bound)
		if err != nil {
			return out, err
		}
		out.NextCursor = base64.RawURLEncoding.EncodeToString(sealed)
	}
	for _, row := range rows {
		out.Items = append(out.Items, view(row))
	}
	return out, nil
}
