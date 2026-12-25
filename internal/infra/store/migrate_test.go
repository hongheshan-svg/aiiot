package store_test

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/url"
	"path/filepath"
	"sync"
	"testing"

	"ariga.io/atlas/sql/migrate"
	"ariga.io/atlas/sql/postgres"
	atlas "ariga.io/atlas/sql/schema"
	"ariga.io/atlas/sql/sqlite"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/migrations"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// server is an empty database of one kind.
type server struct {
	dialect migrations.Dialect
	cfg     config.Store
	// raw is a connection without any of the store's logic.
	raw *sql.DB
}

func eachServer(t *testing.T, fn func(t *testing.T, s server)) {
	t.Helper()
	for name, empty := range map[string]func(*testing.T) server{"sqlite": emptySQLite, "postgres": emptyPostgres} {
		t.Run(name, func(t *testing.T) { fn(t, empty(t)) })
	}
}

func emptySQLite(t *testing.T) server {
	path := filepath.Join(t.TempDir(), "aiiot.db")
	u := url.URL{Scheme: "file", Path: path, RawQuery: "_foreign_keys=1&_txlock=immediate&_busy_timeout=10000"}
	return server{migrations.SQLite, config.Store{Driver: config.StoreSQLite, DSN: config.DSN(path)}, rawDB(t, "sqlite", u.String())}
}

func emptyPostgres(t *testing.T) server {
	dsn := storetest.PostgresDSN(t)
	return server{migrations.Postgres, config.Store{Driver: config.StorePostgres, DSN: config.DSN(dsn)}, rawDB(t, "pgx", dsn)}
}

func rawDB(t *testing.T, driver, dsn string) *sql.DB {
	db, err := sql.Open(driver, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func (s server) open(t *testing.T) error {
	st, err := store.Open(t.Context(), s.cfg, driver.Env{})
	if err != nil {
		return err
	}
	return st.Close()
}

func (s server) exec(t *testing.T, q string) {
	t.Helper()
	_, err := s.raw.ExecContext(t.Context(), q)
	require.NoError(t, err)
}

func (s server) history(t *testing.T) (n int) {
	t.Helper()
	require.NoError(t, s.raw.QueryRowContext(t.Context(), "SELECT count(*) FROM schema_migrations").Scan(&n))
	return n
}

func TestMigrationHistory(t *testing.T) {
	eachServer(t, func(t *testing.T, s server) {
		ms, err := migrations.Load(s.dialect)
		require.NoError(t, err)
		require.NotEmpty(t, ms)
		require.NoError(t, s.open(t))
		require.NoError(t, s.open(t), "applying again")
		require.Equal(t, len(ms), s.history(t))

		s.exec(t, "INSERT INTO schema_migrations VALUES ('99990101000000', 'future', 'x', 'now')")
		err = s.open(t)
		require.ErrorIs(t, err, migrations.ErrTooNew)
		require.ErrorContains(t, err, "99990101000000_future")
		s.exec(t, "DELETE FROM schema_migrations WHERE name = 'future'")

		s.exec(t, "INSERT INTO schema_migrations VALUES ('20000101000000', 'forgotten', 'x', 'now')")
		require.ErrorIs(t, s.open(t), migrations.ErrHistory)
		s.exec(t, "DELETE FROM schema_migrations WHERE name = 'forgotten'")

		s.exec(t, "UPDATE schema_migrations SET checksum = 'x'")
		err = s.open(t)
		require.ErrorIs(t, err, migrations.ErrChanged)
		require.ErrorContains(t, err, ms[0].String())
	})
}

func TestMigrationsAreAtomic(t *testing.T) {
	eachServer(t, func(t *testing.T, s server) {
		log := slog.New(slog.DiscardHandler)
		one := migrations.Migration{Version: "1", Name: "one", SQL: []byte("CREATE TABLE a (id integer NOT NULL PRIMARY KEY);\n")}
		two := migrations.Migration{Version: "2", Name: "two", SQL: []byte("CREATE TABLE b (id integer);\nALTER TABLE missing ADD COLUMN x integer;\n")}
		three := migrations.Migration{Version: "2", Name: "two", SQL: []byte("ALTER TABLE a ADD COLUMN x text NOT NULL DEFAULT 'a;b';\n-- a comment; with a semicolon\nCREATE TABLE b (id integer);\n")}
		apply := func(ms ...migrations.Migration) error {
			return migrations.Apply(t.Context(), s.dialect, s.raw, ms, log)
		}
		require.NoError(t, apply(one))
		require.ErrorContains(t, apply(one, two), "2_two")
		require.Equal(t, 1, s.history(t))
		require.NoError(t, apply(one, three), "table b was rolled back")
		require.Equal(t, 2, s.history(t))
		require.ErrorIs(t, apply(one), migrations.ErrTooNew)
		require.ErrorIs(t, apply(one, two), migrations.ErrChanged)
		crlf := one
		crlf.SQL = []byte("CREATE TABLE a (id integer NOT NULL PRIMARY KEY);\r\n")
		require.NoError(t, apply(crlf, three))
	})
}

func TestConcurrentOpen(t *testing.T) {
	eachServer(t, func(t *testing.T, s server) {
		const nodes = 8
		var wg sync.WaitGroup
		errs := make([]error, nodes)
		start := make(chan struct{})
		for i := range nodes {
			wg.Go(func() {
				<-start
				errs[i] = s.open(t)
			})
		}
		close(start)
		wg.Wait()
		require.NoError(t, errors.Join(errs...))
		ms, err := migrations.Load(s.dialect)
		require.NoError(t, err)
		require.Equal(t, len(ms), s.history(t))
	})
}

func TestMigrationFilesMatchSum(t *testing.T) {
	for _, d := range []migrations.Dialect{migrations.SQLite, migrations.Postgres} {
		dir, err := migrate.NewLocalDir(filepath.Join("migrations", d.Dir))
		require.NoError(t, err)
		require.NoError(t, migrate.Validate(dir), "%s: never edit a migration by hand, see README.md", d.Dir)
	}
}

// The migrations must produce what ent would create from the current schema.
func TestNoDrift(t *testing.T) {
	for name, empty := range map[string]func(*testing.T) server{"sqlite": emptySQLite, "postgres": emptyPostgres} {
		t.Run(name, func(t *testing.T) {
			migrated, created := empty(t), empty(t)
			require.NoError(t, migrated.open(t))
			tables, options, err := created.dialect.Plan()
			require.NoError(t, err)
			m, err := schema.NewMigrate(entsql.OpenDB(created.dialect.Name, created.raw), options...)
			require.NoError(t, err)
			require.NoError(t, m.Create(t.Context(), tables...))

			diff := func() []atlas.Change {
				drv, from := inspect(t, migrated)
				_, to := inspect(t, created)
				require.Len(t, to.Tables, len(tables))
				changes, err := drv.SchemaDiff(from, to)
				require.NoError(t, err)
				return changes
			}
			require.Empty(t, diff(), "generate a migration, see README.md")
			migrated.exec(t, "DROP INDEX device_online_tenant")
			require.Len(t, diff(), 1, "the comparison sees differences")
		})
	}
}

func inspect(t *testing.T, s server) (migrate.Driver, *atlas.Schema) {
	open := sqlite.Open
	if s.dialect.Name == dialect.Postgres {
		open = postgres.Open
	}
	drv, err := open(s.raw)
	require.NoError(t, err)
	sc, err := drv.InspectSchema(t.Context(), "", &atlas.InspectOptions{Exclude: []string{migrations.HistoryTable}})
	require.NoError(t, err)
	return drv, sc
}
