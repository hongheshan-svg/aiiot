package main

// Operator commands. They work on the database directly, so they run next to a
// server that is up; they open neither the message bus nor the key-value store.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// operator holds the flags shared by the operator commands and what they open.
type operator struct {
	config string
	tenant string
	json   bool

	cfg   *config.Config
	store *store.Store
	out   io.Writer
	errs  io.Writer
}

// command builds a command that runs with the database open. create lets it
// make a new SQLite database; the others refuse, so that a command run in the
// wrong directory does not silently work on an empty one.
func (o *operator) command(use, short string, args cobra.PositionalArgs, create bool,
	run func(ctx context.Context, args []string) error,
) *cobra.Command {
	cmd := &cobra.Command{
		Use: use, Short: short, Args: args,
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			o.out, o.errs = cmd.OutOrStdout(), cmd.ErrOrStderr()
			ctx := cmd.Context()
			if err := o.open(ctx, create); err != nil {
				return err
			}
			defer func() { err = errors.Join(err, o.store.Close()) }()
			return run(ctx, args)
		},
	}
	cmd.Flags().StringVar(&o.config, "config", "", configUsage)
	cmd.Flags().BoolVar(&o.json, "json", false, "print JSON")
	return cmd
}

// tenantCommand is a command that works on one tenant, with ctx bound to it.
func (o *operator) tenantCommand(use, short string, args cobra.PositionalArgs,
	run func(ctx context.Context, args []string) error,
) *cobra.Command {
	cmd := o.command(use, short, args, false, func(ctx context.Context, args []string) error {
		ctx, err := o.bind(ctx)
		if err != nil {
			return err
		}
		return run(ctx, args)
	})
	cmd.Flags().StringVar(&o.tenant, "tenant", "", "slug or id of the tenant; optional while there is only one")
	return cmd
}

func (o *operator) open(ctx context.Context, create bool) error {
	cfg, err := config.Load(o.config)
	if err != nil {
		return err
	}
	if cfg.Store.Driver == config.StoreSQLite && !create {
		if _, err := os.Stat(cfg.Store.DSN.Reveal()); errors.Is(err, fs.ErrNotExist) {
			return errors.New("there is no database yet: run `aiiotd setup` first, or pass --config (or run in the directory the server runs in)")
		}
	}
	// Prepare creates the data directory and, for a standalone node, the secrets
	// the server will use.
	if err := cfg.Prepare(); err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(o.errs, &slog.HandlerOptions{Level: slog.LevelWarn}))
	s, err := store.Open(ctx, cfg.Store, driver.Env{NodeID: cfg.Node.ID, DataDir: cfg.DataDir, Logger: log})
	if err != nil {
		return err
	}
	o.cfg, o.store = cfg, s
	return nil
}

// bind resolves --tenant and binds ctx to it.
func (o *operator) bind(ctx context.Context) (context.Context, error) {
	all := tenancy.Bypass(ctx, tenancy.Background)
	q := o.store.Client(all).Tenant.Query().Order(ent.Asc(tenant.FieldID))
	if o.tenant != "" {
		if id, err := uuid.Parse(o.tenant); err == nil {
			q.Where(tenant.ID(id))
		} else {
			q.Where(tenant.Slug(o.tenant))
		}
	}
	found, err := q.Limit(2).All(all)
	switch {
	case err != nil:
		return nil, fmt.Errorf("find the tenant: %w", err)
	case len(found) == 0 && o.tenant != "":
		return nil, fmt.Errorf("there is no tenant %q", o.tenant)
	case len(found) == 0:
		return nil, errors.New("there is no tenant yet: run `aiiotd setup` or `aiiotd tenant create`")
	case len(found) > 1:
		return nil, errors.New("there are several tenants: pass --tenant")
	}
	return tenancy.WithTenant(ctx, found[0].ID), nil
}

// print writes the result of a command: the plain line, or with --json the
// whole object.
func (o *operator) print(plain string, object any) error {
	if o.json {
		return json.NewEncoder(o.out).Encode(object)
	}
	_, err := fmt.Fprintln(o.out, plain)
	return err
}

// friendly turns the database's refusals into sentences.
func friendly(what string, err error) error {
	switch {
	case err == nil:
		return nil
	case store.IsDuplicate(err):
		return fmt.Errorf("%s: it already exists", what)
	case store.IsBadReference(err):
		return fmt.Errorf("%s: it refers to something that does not exist in this tenant", what)
	}
	return fmt.Errorf("%s: %w", what, err)
}

// parseID reads an id flag; empty means none.
func parseID(flag, s string) (*uuid.UUID, error) {
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("--%s: %q is not an id", flag, s)
	}
	return &id, nil
}
