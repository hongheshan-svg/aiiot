// Package store is the relational database layer: the ent client over SQLite or
// PostgreSQL, migrated on Open, with every statement confined to the tenant of
// its context. See package tenancy for how that is set, and README.md for how
// to change the schema.
package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"

	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/sqlgraph"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/runtime" // defaults, hooks and the tenant filter
)

// Store is an open, migrated database. It is safe for concurrent use. The zero
// Store is not open: Ping fails and Close does nothing.
type Store struct {
	drv    *router
	client *ent.Client
}

// Open connects to the configured database and applies pending migrations.
// config.Load fills an empty sqlite DSN; for a hand-built cfg, an empty one
// means <env.DataDir>/aiiot.db.
func Open(ctx context.Context, cfg config.Store, env driver.Env) (*Store, error) {
	if env.Logger == nil {
		env.Logger = slog.New(slog.DiscardHandler)
	}
	open := openSQLite
	switch cfg.Driver {
	case config.StoreSQLite:
	case config.StorePostgres:
		open = openPostgres
	default:
		return nil, fmt.Errorf("store: unknown driver %q (known: %s, %s)", cfg.Driver, config.StoreSQLite, config.StorePostgres)
	}
	drv, err := open(ctx, cfg.DSN.Reveal(), env)
	if err != nil {
		return nil, fmt.Errorf("store driver %q: %w", cfg.Driver, err)
	}
	return &Store{drv: drv, client: ent.NewClient(ent.Driver(drv))}, nil
}

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	if s.drv == nil {
		return errors.New("store: not open")
	}
	if err := s.drv.ping(ctx); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	return nil
}

// Close releases the database.
func (s *Store) Close() error {
	if s.drv == nil {
		return nil
	}
	return s.drv.Close()
}

type transaction struct {
	client *ent.Client
	// doomed is set when a nested WithTx failed: its writes cannot be undone on
	// their own, so the whole transaction must not commit.
	doomed atomic.Bool
}

func (s *Store) transaction(ctx context.Context) *transaction {
	t, _ := ctx.Value(txKey{s.drv}).(*transaction)
	return t
}

// Client returns the typed client: that of the transaction when ctx comes from
// WithTx, the plain one otherwise. Fetch it per call instead of keeping it.
func (s *Store) Client(ctx context.Context) *ent.Client {
	if t := s.transaction(ctx); t != nil {
		return t.client
	}
	return s.client
}

// WithTx runs fn in a transaction, which commits when fn returns nil and rolls
// back when it returns an error or panics. Functions that fn calls with its ctx
// join the transaction through Client or WithTx; if a joined WithTx fails, the
// whole transaction rolls back even when fn ignores the error.
//
// The isolation level is the database's default. On SQLite a transaction holds
// the only write lock from the start, so do not call other services inside.
func (s *Store) WithTx(ctx context.Context, fn func(ctx context.Context, c *ent.Client) error) error {
	if t := s.transaction(ctx); t != nil {
		ok := false
		defer func() {
			if !ok {
				t.doomed.Store(true)
			}
		}()
		err := fn(ctx, t.client)
		ok = err == nil
		return err
	}

	tx, err := s.client.Tx(ctx)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	finished := false
	defer func() {
		if !finished { // fn panicked or called runtime.Goexit
			_ = tx.Rollback()
		}
	}()
	t := &transaction{client: tx.Client()}
	err = fn(context.WithValue(ctx, txKey{s.drv}, t), t.client)
	if err == nil && t.doomed.Load() {
		err = errors.New("store: rolled back because a nested WithTx failed")
	}
	finished = true
	if err != nil {
		if rerr := tx.Rollback(); rerr != nil {
			err = errors.Join(err, fmt.Errorf("store: rollback: %w", rerr))
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

// Share locks the rows that q reads against writing until the transaction of q
// ends, and with that against whoever writes them first to have them alone;
// others that share them go on. On SQLite a transaction has the only write lock
// anyway, and nothing is added.
func Share[Q interface{ ForShare(...sql.LockOption) Q }](s *Store, q Q) Q {
	if s.drv.Dialect() == dialect.Postgres {
		return q.ForShare()
	}
	return q
}

// NewID returns a UUIDv7. Creates fill in ids themselves; use this when the id
// is needed beforehand, for example to make a retried write idempotent.
func NewID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

// IsDuplicate reports a violated unique index.
func IsDuplicate(err error) bool { return sqlgraph.IsUniqueConstraintError(err) }

// IsConflict reports that a transaction lost to another one and may well
// succeed if it is run again: a deadlock or a failed serialisation on
// PostgreSQL, a busy or locked database on SQLite.
func IsConflict(err error) bool {
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) {
		return pg.SQLState() == "40001" || pg.SQLState() == "40P01"
	}
	var lite interface{ Code() int }
	// The low byte of a SQLite result code: busy and locked.
	return errors.As(err, &lite) && (lite.Code()&0xff == 5 || lite.Code()&0xff == 6)
}

// IsBadReference reports a violated foreign key: a write that refers to a row
// that is missing or belongs to another tenant, or the delete of a row that is
// still referred to.
func IsBadReference(err error) bool { return sqlgraph.IsForeignKeyConstraintError(err) }
