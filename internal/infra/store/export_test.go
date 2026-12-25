package store

import (
	"context"

	"entgo.io/ent/dialect"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

// Statement is a query that a client sent.
type Statement struct {
	SQL  string
	Args []any
}

type recorder struct {
	dialect.Driver
	last *Statement
}

func (r recorder) Query(ctx context.Context, query string, args, v any) error {
	*r.last = Statement{query, args.([]any)}
	return r.Driver.Query(ctx, query, args, v)
}

// Recorder returns a client on s and where it leaves its last query.
func Recorder(s *Store) (*ent.Client, *Statement) {
	last := new(Statement)
	return ent.NewClient(ent.Driver(recorder{s.drv, last})), last
}

// Raw returns the driver of s, below the tenant filter.
func Raw(s *Store) dialect.Driver { return s.drv }
