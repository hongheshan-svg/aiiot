package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
)

// errOutsideTx keeps a transaction from being bypassed by accident. On SQLite
// such a write would wait for its own transaction forever.
var errOutsideTx = errors.New("store: statement on the plain client inside WithTx; use the client passed to the callback or Store.Client(ctx)")

// txKey marks contexts that belong to a transaction of the given driver.
type txKey struct{ drv *router }

// router is the ent driver of a Store. It sends reads and writes to their
// pools, which are the same for PostgreSQL, and makes times uniform.
type router struct {
	read, write *entsql.Driver
	// after runs once the pools are closed; it may be nil.
	after func()
}

func (r *router) guard(ctx context.Context) error {
	if ctx.Value(txKey{r}) != nil {
		return errOutsideTx
	}
	return nil
}

func (r *router) Exec(ctx context.Context, query string, args, v any) error {
	if err := r.guard(ctx); err != nil {
		return err
	}
	return r.write.Exec(ctx, query, uniformTimes(args), v)
}

func (r *router) Query(ctx context.Context, query string, args, v any) error {
	if err := r.guard(ctx); err != nil {
		return err
	}
	// Creates arrive here too, as INSERT ... RETURNING.
	drv := r.write
	if strings.HasPrefix(query, "SELECT ") {
		drv = r.read
	}
	return drv.Query(ctx, query, uniformTimes(args), v)
}

func (r *router) Tx(ctx context.Context) (dialect.Tx, error) { return r.BeginTx(ctx, nil) }

// BeginTx is looked up by the generated client.
func (r *router) BeginTx(ctx context.Context, opts *entsql.TxOptions) (dialect.Tx, error) {
	if err := r.guard(ctx); err != nil {
		return nil, err
	}
	tx, err := r.write.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return routerTx{tx}, nil
}

func (r *router) Dialect() string { return r.write.Dialect() }

// Close closes the readers first: the last SQLite connection to go checkpoints
// the write-ahead log, which a read-only one cannot.
func (r *router) Close() error {
	var err error
	if r.read != r.write {
		err = r.read.Close()
	}
	err = errors.Join(err, r.write.Close())
	if r.after != nil {
		r.after()
	}
	return err
}

func (r *router) ping(ctx context.Context) error {
	if err := r.write.DB().PingContext(ctx); err != nil || r.read == r.write {
		return err
	}
	return r.read.DB().PingContext(ctx)
}

type routerTx struct{ dialect.Tx }

func (t routerTx) Exec(ctx context.Context, query string, args, v any) error {
	return t.Tx.Exec(ctx, query, uniformTimes(args), v)
}

func (t routerTx) Query(ctx context.Context, query string, args, v any) error {
	return t.Tx.Query(ctx, query, uniformTimes(args), v)
}

// uniformTimes converts times to UTC with microseconds, the resolution of
// PostgreSQL. SQLite stores them as text, which only sorts in one zone.
func uniformTimes(args any) any {
	in, ok := args.([]any)
	if !ok {
		return args
	}
	out := in
	set := func(i int, t time.Time) {
		if &out[0] == &in[0] {
			out = slices.Clone(in)
		}
		out[i] = t.UTC().Truncate(time.Microsecond)
	}
	for i, a := range in {
		switch t := a.(type) {
		case time.Time:
			set(i, t)
		case *time.Time:
			if t != nil {
				set(i, *t)
			}
		}
	}
	return out
}
