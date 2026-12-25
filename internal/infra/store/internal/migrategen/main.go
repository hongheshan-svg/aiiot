// Command migrategen writes the migration that takes the committed migrations
// to the current schema, for both databases. Run it in the store package, after
// go generate:
//
//	go run ./internal/migrategen -name add_device_label
//
// PostgreSQL migrations are planned on a scratch database. It is created on the
// server in AIIOT_DEV_POSTGRES_DSN, or else in a throwaway Docker container.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ariga.io/atlas/sql/migrate"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/migrations"
)

const image = "postgres:18-alpine"

func main() {
	log.SetFlags(0)
	log.SetPrefix("migrategen: ")
	name := flag.String("name", "", "what the migration does, in snake_case")
	reset := flag.Bool("reset", false, "replace all migrations by a single baseline; only before the first release")
	rehash := flag.Bool("rehash", false, "only recompute atlas.sum, after editing a migration that is not released yet")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	do := func() error { return run(ctx, *name, *reset) }
	if *rehash {
		do = writeSums
	}
	if err := do(); err != nil {
		stop()
		log.Fatal(err)
	}
}

func run(ctx context.Context, name string, reset bool) error {
	if reset {
		name = "baseline"
	}
	if !regexp.MustCompile(`^[a-z0-9_]+$`).MatchString(name) {
		return errors.New("-name must be snake_case, or use -reset")
	}
	if _, err := os.Stat("migrations"); err != nil {
		return fmt.Errorf("run in internal/infra/store: %w", err)
	}
	// Both files get the same version, so that they are easy to pair.
	version := time.Now().UTC().Format("20060102150405")
	tmp, err := os.MkdirTemp("", "aiiot-migrategen-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	lite, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: filepath.Join(tmp, "dev.db"), RawQuery: "_foreign_keys=1"}).String())
	if err != nil {
		return err
	}
	defer lite.Close()
	pg, drop, err := scratchPostgres(ctx)
	if err != nil {
		return err
	}
	defer drop()

	// Plan both before touching the committed files.
	type plan struct{ from, to string }
	var plans []plan
	for _, t := range []struct {
		migrations.Dialect
		db *sql.DB
	}{{migrations.SQLite, lite}, {migrations.Postgres, pg}} {
		p := plan{from: filepath.Join(tmp, t.Dir), to: filepath.Join("migrations", t.Dir)}
		if err := os.Mkdir(p.from, 0o755); err != nil {
			return err
		}
		if !reset {
			if err := os.CopyFS(p.from, os.DirFS(p.to)); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
		}
		if err := diff(ctx, entsql.OpenDB(t.Name, t.db), t.Dialect, p.from, version, name); err != nil {
			return fmt.Errorf("%s: %w", t.Dir, err)
		}
		plans = append(plans, p)
	}
	for _, p := range plans {
		if err := install(p.from, p.to); err != nil {
			return err
		}
	}
	return nil
}

func diff(ctx context.Context, drv dialect.Driver, d migrations.Dialect, path, version, name string) error {
	dir, err := migrate.NewLocalDir(path)
	if err != nil {
		return err
	}
	tables, options, err := d.Plan()
	if err != nil {
		return err
	}
	m, err := schema.NewMigrate(drv, append(options,
		schema.WithDir(dir),
		schema.WithFormatter(formatter{version}),
		schema.WithMigrationMode(schema.ModeReplay),
		schema.WithDropColumn(true),
		schema.WithDropIndex(true),
	)...)
	if err != nil {
		return err
	}
	return m.NamedDiff(ctx, name, tables...)
}

func writeSums() error {
	for _, d := range []migrations.Dialect{migrations.SQLite, migrations.Postgres} {
		dir, err := migrate.NewLocalDir(filepath.Join("migrations", d.Dir))
		if err != nil {
			return err
		}
		sum, err := dir.Checksum()
		if err != nil {
			return err
		}
		if err := migrate.WriteSumFile(dir, sum); err != nil {
			return err
		}
	}
	return nil
}

type formatter struct{ version string }

func (f formatter) Format(p *migrate.Plan) ([]migrate.File, error) {
	p.Version = f.version
	return migrate.DefaultFormatter.Format(p)
}

// install makes to hold exactly the migration files of from.
func install(from, to string) error {
	old, err := filepath.Glob(filepath.Join(to, "*.sql"))
	if err != nil {
		return err
	}
	kept := map[string]bool{}
	files, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(from, f.Name()))
		if err != nil {
			return err
		}
		dst := filepath.Join(to, f.Name())
		kept[dst] = true
		if have, err := os.ReadFile(dst); err == nil && string(have) == string(b) {
			continue
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return err
		}
		log.Print("wrote ", dst)
	}
	for _, f := range old {
		if !kept[f] {
			if err := os.Remove(f); err != nil {
				return err
			}
			log.Print("removed ", f)
		}
	}
	return nil
}

// scratchPostgres returns an empty database and a function that removes it.
func scratchPostgres(ctx context.Context) (*sql.DB, func(), error) {
	var cleanup []func()
	drop := func() {
		for i := len(cleanup) - 1; i >= 0; i-- {
			cleanup[i]()
		}
	}
	fail := func(err error) (*sql.DB, func(), error) {
		drop()
		return nil, nil, fmt.Errorf("scratch PostgreSQL: %w", err)
	}

	dsn := os.Getenv("AIIOT_DEV_POSTGRES_DSN")
	if dsn == "" {
		container := "aiiot-migrategen-" + uuid.NewString()[:8]
		cleanup = append(cleanup, func() { _ = exec.Command("docker", "rm", "-f", container).Run() })
		if _, err := docker(ctx, "run", "-d", "--rm", "--name", container, "-e", "POSTGRES_HOST_AUTH_METHOD=trust",
			"-p", "127.0.0.1::5432", image); err != nil {
			return fail(err)
		}
		addr, err := docker(ctx, "port", container, "5432/tcp")
		if err != nil {
			return fail(err)
		}
		dsn = "postgres://postgres@" + strings.Fields(addr)[0] + "/postgres?sslmode=disable"
	}
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		return fail(err)
	}
	cleanup = append(cleanup, func() { _ = admin.Close() })
	for start := time.Now(); ; time.Sleep(200 * time.Millisecond) {
		if err = admin.PingContext(ctx); err == nil {
			break
		}
		if ctx.Err() != nil || time.Since(start) > time.Minute {
			return fail(err)
		}
	}
	name := "aiiot_migrategen_" + uuid.NewString()[:8]
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		return fail(err)
	}
	cleanup = append(cleanup, func() {
		_, _ = admin.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
	})
	u, err := url.Parse(dsn)
	if err != nil {
		return fail(errors.New("AIIOT_DEV_POSTGRES_DSN must be a postgres:// URL"))
	}
	u.Path = "/" + name
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		return fail(err)
	}
	cleanup = append(cleanup, func() { _ = db.Close() })
	return db, drop, nil
}

func docker(ctx context.Context, args ...string) (string, error) {
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
