package migrations

import (
	"context"
	"database/sql"
	"errors"

	"entgo.io/ent/dialect"
)

// This file is the only place with SQL that is specific to one database.

// lockKey is the PostgreSQL advisory lock held while migrating. It is arbitrary
// but must never change: binaries of different versions have to agree on it.
const lockKey int64 = 0x6169696f74 // "aiiot"

// Postgres takes a transaction-level advisory lock, which also works through a
// transaction-pooling proxy. The transaction runs at READ COMMITTED, so what is
// read after the lock includes what the previous holder committed.
var Postgres = Dialect{
	Name: dialect.Postgres,
	Dir:  "postgres",
	lock: func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "SET TRANSACTION ISOLATION LEVEL READ COMMITTED"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey)
		return err
	},
	verify: func(context.Context, *sql.Tx) error { return nil },
}

// SQLite needs no lock of its own: the connection starts transactions with
// BEGIN IMMEDIATE. Foreign keys are off on it, because changing a table means
// rebuilding it, and are checked as a whole before the commit.
var SQLite = Dialect{
	Name: dialect.SQLite,
	Dir:  "sqlite",
	lock: func(context.Context, *sql.Tx) error { return nil },
	verify: func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
		if err != nil {
			return err
		}
		defer rows.Close()
		if rows.Next() {
			return errors.New("the migration leaves broken foreign keys")
		}
		return rows.Err()
	},
}
