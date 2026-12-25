// Package storetest gives tests a fresh, migrated store.
package storetest

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// PostgresEnv names the variable with the DSN, a postgres:// URL, of a server
// on which tests may create databases.
const PostgresEnv = "AIIOT_TEST_POSTGRES_DSN"

// migrated returns the bytes of an empty migrated SQLite database, so that only
// the first test of a process pays for the migration.
var migrated = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "aiiot-storetest-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "template.db")
	s, err := store.Open(context.Background(), config.Store{Driver: config.StoreSQLite, DSN: config.DSN(path)}, driver.Env{})
	if err != nil {
		return nil, err
	}
	if err := s.Close(); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

// New returns an empty SQLite store in a temporary directory. It is closed when
// the test ends.
func New(t testing.TB) *store.Store {
	t.Helper()
	b, err := migrated()
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "aiiot.db")
	require.NoError(t, os.WriteFile(path, b, 0o600))
	return open(t, config.Store{Driver: config.StoreSQLite, DSN: config.DSN(path)})
}

// NewPostgres returns an empty store in a new database on the server that
// PostgresEnv points to. It skips the test when that is not set.
func NewPostgres(t testing.TB) *store.Store {
	t.Helper()
	return open(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(PostgresDSN(t))})
}

// Each runs fn as a subtest on every database: SQLite always, PostgreSQL when
// PostgresEnv is set.
func Each(t *testing.T, fn func(t *testing.T, s *store.Store)) {
	t.Helper()
	t.Run("sqlite", func(t *testing.T) { fn(t, New(t)) })
	t.Run("postgres", func(t *testing.T) { fn(t, NewPostgres(t)) })
}

// Tenant creates a tenant and returns a context bound to it.
func Tenant(t testing.TB, s *store.Store) context.Context {
	t.Helper()
	id := store.NewID()
	ctx := tenancy.Bypass(t.Context(), tenancy.Background)
	require.NoError(t, s.Client(ctx).Tenant.Create().SetID(id).SetName("Test").SetSlug("t-"+id.String()).Exec(ctx))
	return tenancy.WithTenant(ctx, id)
}

// PostgresDSN creates an empty database without migrating it and drops it when
// the test ends. It skips the test when PostgresEnv is not set.
func PostgresDSN(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv(PostgresEnv)
	if dsn == "" {
		t.Skip(PostgresEnv + " is not set")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(PostgresEnv + " is not a URL") // err would print the DSN
	}
	admin, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	name := "aiiot_test_" + uuid.NewString()[:8]
	_, err = admin.ExecContext(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		if err := admin.Close(); err != nil {
			t.Error(err)
		}
		if err != nil {
			t.Error(err)
		}
	})
	u.Path = "/" + name
	return u.String()
}

func open(t testing.TB, cfg config.Store) *store.Store {
	t.Helper()
	s, err := store.Open(t.Context(), cfg, driver.Env{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}
