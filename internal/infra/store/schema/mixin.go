// Package schema defines the tables. docs/domain-model.md describes their
// meaning; README.md of the store package says how to change them.
//
// Conventions:
//   - Descriptive text is NOT NULL and defaults to "". A column is nullable only
//     when absence means something: no owner, never seen, not used yet.
//   - A reference between two tenant-scoped tables becomes a composite foreign
//     key on (tenant_id, x_id), see migrations.Tables, so the database itself
//     refuses rows that point into another tenant. Such keys cannot use ON
//     DELETE SET NULL, which would clear tenant_id too: optional references
//     block the delete until the caller has cleared them.
//   - Edges to many are immutable. Children are attached and detached through
//     the child, whose own tenant filter then applies.
package schema

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/dialect/sql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"entgo.io/ent/schema/mixin"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const tenantColumn = "tenant_id"

func newID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

// now has the microsecond resolution of PostgreSQL, so that an entity returned
// by a create equals the one read back.
func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// base gives every table its id and timestamps.
type base struct{ mixin.Schema }

func (base) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(newID).Immutable(),
		field.Time("created_at").Default(now).Immutable(),
		field.Time("updated_at").Default(now).UpdateDefault(now),
	}
}

// tenantScoped adds tenant_id and enforces the tenant of the context on every
// query, traversal and mutation.
type tenantScoped struct {
	mixin.Schema
	// optional permits rows that belong to the platform instead of a tenant.
	// Only a bypass can read or write those.
	optional bool
}

func (m tenantScoped) Fields() []ent.Field {
	f := field.UUID(tenantColumn, uuid.UUID{}).Immutable()
	if m.optional {
		f = f.Optional().Nillable()
	}
	return []ent.Field{f}
}

func (m tenantScoped) Edges() []ent.Edge {
	e := edge.To("tenant", Tenant.Type).Field(tenantColumn).Unique().Immutable().Annotations(restrict)
	if !m.optional {
		e = e.Required()
	}
	return []ent.Edge{e}
}

func (tenantScoped) Indexes() []ent.Index {
	return []ent.Index{
		// Serves lists paged by id and is the target of composite foreign keys.
		index.Fields(tenantColumn, "id").Unique(),
	}
}

func (tenantScoped) Interceptors() []ent.Interceptor {
	return []ent.Interceptor{filterBy(tenantColumn)}
}

func (tenantScoped) Hooks() []ent.Hook {
	return []ent.Hook{func(next ent.Mutator) ent.Mutator {
		return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
			scope, err := tenancy.FromContext(ctx)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", m.Op(), m.Type(), err)
			}
			id, bound := scope.Tenant()
			if !bound {
				return next.Mutate(ctx, m)
			}
			if !m.Op().Is(ent.OpCreate) {
				if err := restrictTo(m, tenantColumn, id); err != nil {
					return nil, err
				}
				return next.Mutate(ctx, m)
			}
			if v, set := m.Field(tenantColumn); !set {
				if err := m.SetField(tenantColumn, id); err != nil {
					return nil, err
				}
			} else if v != id {
				return nil, fmt.Errorf("create %s for tenant %v while bound to %s: %w", m.Type(), v, id, tenancy.ErrCrossTenant)
			}
			return next.Mutate(ctx, m)
		})
	}}
}

// filterBy restricts every query, including each step of a traversal and every
// eagerly loaded edge, to rows whose column equals the bound tenant.
func filterBy(column string) ent.Interceptor {
	return ent.TraverseFunc(func(ctx context.Context, q ent.Query) error {
		scope, err := tenancy.FromContext(ctx)
		if err != nil {
			return fmt.Errorf("query %T: %w", q, err)
		}
		if id, bound := scope.Tenant(); bound {
			return restrictTo(q, column, id)
		}
		return nil
	})
}

// restrictTo narrows a query or mutation. WhereP is generated for both.
func restrictTo(target any, column string, id uuid.UUID) error {
	w, ok := target.(interface{ WhereP(...func(*sql.Selector)) })
	if !ok {
		return fmt.Errorf("tenancy: cannot restrict %T", target)
	}
	w.WhereP(sql.FieldEQ(column, id))
	return nil
}

// Delete behaviour of foreign keys.
var (
	restrict = entsql.OnDelete(entsql.NoAction)
	cascade  = entsql.OnDelete(entsql.Cascade)
)

func scoped() []ent.Mixin   { return []ent.Mixin{base{}, tenantScoped{}} }
func platform() []ent.Mixin { return []ent.Mixin{base{}, tenantScoped{optional: true}} }

// uniqueWhere is a partial unique index. Both databases use the same syntax;
// the condition must be spelled the way PostgreSQL prints it.
func uniqueWhere(name, where string, fields ...string) ent.Index {
	return index.Fields(fields...).Unique().StorageKey(name).Annotations(entsql.IndexWhere(where))
}

func indexWhere(name, where string, fields ...string) ent.Index {
	return index.Fields(fields...).StorageKey(name).Annotations(entsql.IndexWhere(where))
}

func checks(c map[string]string) schema.Annotation { return entsql.Checks(c) }
