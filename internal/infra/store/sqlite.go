package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/migrations"
)

// busyTimeout is how long a statement waits for a lock held by another process,
// such as an aiiotd command run next to the server. Inside one process writers
// queue for the single write connection instead and never see a busy database.
const busyTimeout = 10 * time.Second

// openSQLite opens one file with two pools: a single connection that writes and
// several that read. In write-ahead logging mode readers and the writer do not
// block each other, and one write connection turns contention for the write lock
// into a fair queue that respects contexts.
func openSQLite(ctx context.Context, dsn string, env driver.Env) (_ *router, err error) {
	path, err := sqlitePath(dsn, env.DataDir)
	if err != nil {
		return nil, err
	}
	if err := createPrivate(path); err != nil {
		return nil, err
	}
	if err := migrateSQLite(ctx, path, env); err != nil {
		return nil, err
	}

	// NORMAL cannot corrupt a WAL database; a power cut may lose the last
	// commits, a crash of the process does not.
	write, err := sql.Open("sqlite", sqliteDSN(path, url.Values{
		"_txlock": {"immediate"},
		"_pragma": {"foreign_keys(1)", "synchronous(NORMAL)"},
	}))
	if err != nil {
		return nil, err
	}
	write.SetMaxOpenConns(1)
	read, err := sql.Open("sqlite", sqliteDSN(path, url.Values{"_query_only": {"1"}}))
	if err != nil {
		return nil, errors.Join(err, write.Close())
	}
	readers := max(4, runtime.NumCPU())
	read.SetMaxOpenConns(readers)
	read.SetMaxIdleConns(readers)

	r := &router{read: entsql.OpenDB(dialect.SQLite, read), write: entsql.OpenDB(dialect.SQLite, write)}
	if err := r.ping(ctx); err != nil {
		return nil, errors.Join(err, r.Close())
	}
	return r, nil
}

// sqlitePath accepts a plain file path only. The settings that a file: URI
// could change are part of what makes the store work.
func sqlitePath(dsn, dataDir string) (string, error) {
	switch {
	case dsn == "" && dataDir == "":
		return "", errors.New("neither a dsn nor a data directory is set")
	case dsn == "":
		dsn = filepath.Join(dataDir, "aiiot.db")
	case strings.HasPrefix(dsn, "file:") || strings.HasPrefix(dsn, ":memory:"):
		return "", errors.New("the dsn must be a plain file path; file: URIs and :memory: are not supported")
	}
	return filepath.Abs(dsn)
}

func sqliteDSN(path string, params url.Values) string {
	params.Set("_busy_timeout", fmt.Sprint(busyTimeout.Milliseconds()))
	params.Set("_time_format", "sqlite")
	params.Set("_timezone", "UTC")
	params.Set("_dqs", "0")
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") { // C:/...
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p, RawQuery: params.Encode()}).String()
}

// createPrivate makes sure that a new database, and with it the journal files
// that inherit its mode, is readable by the owner only.
func createPrivate(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

func migrateSQLite(ctx context.Context, path string, env driver.Env) (err error) {
	ms, err := migrations.Load(migrations.SQLite)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", sqliteDSN(path, url.Values{
		"_txlock": {"immediate"},
		"_pragma": {"foreign_keys(0)"},
	}))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	db.SetMaxOpenConns(1)

	// Another process may be migrating for longer than the busy timeout, and
	// switching to WAL can report a busy database without waiting at all.
	for {
		if _, err = db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err == nil {
			err = migrations.Apply(ctx, migrations.SQLite, db, ms, env.Logger)
		}
		if !isBusy(err) {
			return err
		}
		env.Logger.WarnContext(ctx, "database is locked by another process, waiting")
		select {
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func isBusy(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code()&0xff == sqlite3.SQLITE_BUSY
}
