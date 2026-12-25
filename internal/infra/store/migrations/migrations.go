// Package migrations holds the versioned schema migrations of both databases
// and applies them. README.md of the store package describes the workflow.
package migrations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"slices"
	"strings"
	"time"

	"ariga.io/atlas/sql/migrate"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"

	entmigrate "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/migrate"
)

//go:embed sqlite/*.sql sqlite/atlas.sum postgres/*.sql postgres/atlas.sum
var files embed.FS

// HistoryTable records the applied migrations.
const HistoryTable = "schema_migrations"

// Errors that callers may test with errors.Is.
var (
	// ErrChanged reports that an applied migration differs from the embedded one.
	ErrChanged = errors.New("an applied migration was changed afterwards")
	// ErrTooNew reports a database migrated by a newer binary.
	ErrTooNew = errors.New("the database schema is newer than this binary")
	// ErrHistory reports a history that is not a prefix of the embedded one.
	ErrHistory = errors.New("the migration history does not match this binary")
)

// Migration is one versioned file.
type Migration struct {
	Version, Name string
	SQL           []byte
}

func (m Migration) checksum() string {
	// A checkout with CRLF line endings must not count as a change.
	sum := sha256.Sum256(bytes.ReplaceAll(m.SQL, []byte("\r\n"), []byte("\n")))
	return hex.EncodeToString(sum[:])
}

func (m Migration) String() string { return m.Version + "_" + m.Name }

// Dialect names a database and its migration directory.
type Dialect struct {
	// Name is the ent dialect name.
	Name string
	// Dir is the directory with the migration files.
	Dir string
	// lock serializes migrating processes until the transaction ends.
	lock func(context.Context, *sql.Tx) error
	// verify runs before the commit.
	verify func(context.Context, *sql.Tx) error
}

// Load returns the embedded migrations of a dialect in version order.
func Load(d Dialect) ([]Migration, error) {
	names, err := fs.Glob(files, path.Join(d.Dir, "*.sql"))
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	ms := make([]Migration, 0, len(names))
	for _, name := range names {
		b, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		version, title, ok := strings.Cut(strings.TrimSuffix(path.Base(name), ".sql"), "_")
		if !ok {
			return nil, fmt.Errorf("migrations: %s is not named <version>_<name>.sql", name)
		}
		ms = append(ms, Migration{Version: version, Name: title, SQL: b})
	}
	return ms, nil
}

// Apply brings the database to the last of ms. All pending migrations run in
// one transaction together with their history rows, under a lock that makes
// other processes wait. For SQLite db must come from the store's migration
// connection, which begins transactions with the write lock held.
func Apply(ctx context.Context, d Dialect, db *sql.DB, ms []Migration, log *slog.Logger) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("migrations: begin: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback() // the first error says more
		}
	}()
	if err := d.lock(ctx, tx); err != nil {
		return fmt.Errorf("migrations: lock: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+HistoryTable+
		" (version text NOT NULL PRIMARY KEY, name text NOT NULL, checksum text NOT NULL, applied_at text NOT NULL)"); err != nil {
		return fmt.Errorf("migrations: create history: %w", err)
	}
	done, err := history(ctx, d, tx)
	if err != nil {
		return fmt.Errorf("migrations: read history: %w", err)
	}
	if err := check(done, ms); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	pending := ms[len(done):]
	for _, m := range pending {
		if err := run(ctx, d, tx, m); err != nil {
			return fmt.Errorf("migrations: %s: %w", m, err)
		}
	}
	if len(pending) > 0 {
		if err := d.verify(ctx, tx); err != nil {
			return fmt.Errorf("migrations: verify: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrations: commit: %w", err)
	}
	for _, m := range pending {
		log.InfoContext(ctx, "applied migration", "migration", m.String())
	}
	return nil
}

type applied struct{ version, name, checksum string }

func history(ctx context.Context, d Dialect, tx *sql.Tx) ([]applied, error) {
	q, args := entsql.Dialect(d.Name).Select("version", "name", "checksum").
		From(entsql.Table(HistoryTable)).OrderBy("version").Query()
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var done []applied
	for rows.Next() {
		var a applied
		if err := rows.Scan(&a.version, &a.name, &a.checksum); err != nil {
			return nil, err
		}
		done = append(done, a)
	}
	// Versions are digits, but the collation of the database is unknown.
	slices.SortFunc(done, func(a, b applied) int { return strings.Compare(a.version, b.version) })
	return done, rows.Err()
}

// check requires the applied migrations to be an unchanged prefix of ms.
func check(done []applied, ms []Migration) error {
	if len(done) > 0 && (len(ms) == 0 || done[len(done)-1].version > ms[len(ms)-1].Version) {
		last := done[len(done)-1]
		return fmt.Errorf("%w: it has migration %s_%s; run the aiiotd version that applied it or a later one", ErrTooNew, last.version, last.name)
	}
	for i, a := range done {
		if i >= len(ms) || ms[i].Version != a.version {
			return fmt.Errorf("%w: expected migration %s_%s at position %d", ErrHistory, a.version, a.name, i+1)
		}
		if ms[i].checksum() != a.checksum {
			return fmt.Errorf("%w: %s; restore the file and add a new migration instead", ErrChanged, ms[i])
		}
	}
	return nil
}

func run(ctx context.Context, d Dialect, tx *sql.Tx, m Migration) error {
	stmts, err := migrate.NewLocalFile(m.String()+".sql", m.SQL).Stmts()
	if err != nil {
		return err
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("%w in %q", err, s)
		}
	}
	q, args := entsql.Dialect(d.Name).Insert(HistoryTable).Columns("version", "name", "checksum", "applied_at").
		Values(m.Version, m.Name, m.checksum(), time.Now().UTC().Format(time.RFC3339)).Query()
	_, err = tx.ExecContext(ctx, q, args...)
	return err
}

// Tables returns the schema as it must exist in the database: the tables ent
// generates, with every foreign key between two tenant-scoped tables extended
// to (tenant_id, x_id) -> (tenant_id, id). Ent cannot express that, and it is
// what stops a row from pointing into another tenant whatever wrote it.
//
// Where tenant_id is nullable the plain key stays as well, because a composite
// key with a null in it is not checked.
func Tables() ([]*schema.Table, error) {
	tables, err := schema.CopyTables(entmigrate.Tables)
	if err != nil {
		return nil, err
	}
	for _, t := range tables {
		tenant, ok := t.Column("tenant_id")
		if !ok {
			continue
		}
		var extra []*schema.ForeignKey
		for _, fk := range t.ForeignKeys {
			refTenant, ok := fk.RefTable.Column("tenant_id")
			if !ok {
				continue
			}
			if fk.OnDelete == schema.SetNull {
				return nil, fmt.Errorf("migrations: %s: ON DELETE SET NULL would clear tenant_id; annotate the edge with restrict or cascade", fk.Symbol)
			}
			c := fk
			if tenant.Nullable {
				c = &schema.ForeignKey{Symbol: fk.Symbol + "_tenant", RefTable: fk.RefTable, OnUpdate: fk.OnUpdate, OnDelete: fk.OnDelete}
				extra = append(extra, c)
			}
			c.Columns, c.RefColumns = append([]*schema.Column{tenant}, fk.Columns...), append([]*schema.Column{refTenant}, fk.RefColumns...)
		}
		t.ForeignKeys = append(t.ForeignKeys, extra...)
	}
	return tables, nil
}
