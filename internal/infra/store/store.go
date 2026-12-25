// Package store is the relational database layer.
package store

import (
	"context"
	"fmt"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Store will wrap the ent client.
type Store struct{}

// Open connects to the configured database and applies pending migrations.
// config.Load fills an empty sqlite DSN; for a hand-built cfg, an empty one
// means <env.DataDir>/aiiot.db.
func Open(_ context.Context, cfg config.Store, _ driver.Env) (*Store, error) {
	return nil, fmt.Errorf("store driver %q: %w", cfg.Driver, driver.ErrNotImplemented)
}

// Ping checks that the database answers.
func (s *Store) Ping(context.Context) error { return fmt.Errorf("store: %w", driver.ErrNotImplemented) }

// Close releases the database.
func (s *Store) Close() error { return nil }
