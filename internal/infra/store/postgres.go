package store

import (
	"context"
	"strings"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/migrations"
)

// defaultPostgresConns applies unless the DSN has pool_max_conns.
const defaultPostgresConns = 20

func openPostgres(ctx context.Context, dsn string, env driver.Env) (*router, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err // pgx redacts the password
	}
	if !strings.Contains(dsn, "pool_max_conns") {
		cfg.MaxConns = max(cfg.MaxConns, defaultPostgresConns)
	}
	if params := cfg.ConnConfig.RuntimeParams; params["application_name"] == "" {
		params["application_name"] = "aiiotd " + env.NodeID
	}
	cfg.AfterConnect = func(_ context.Context, c *pgx.Conn) error {
		c.TypeMap().RegisterType(&pgtype.Type{
			Name:  "timestamptz",
			OID:   pgtype.TimestamptzOID,
			Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC},
		})
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	db := stdlib.OpenDBFromPool(pool)
	ms, err := migrations.Load(migrations.Postgres)
	if err == nil {
		err = migrations.Apply(ctx, migrations.Postgres, db, ms, env.Logger)
	}
	if err != nil {
		_ = db.Close()
		pool.Close()
		return nil, err
	}
	drv := entsql.OpenDB(dialect.Postgres, db)
	return &router{read: drv, write: drv, after: pool.Close}, nil
}
