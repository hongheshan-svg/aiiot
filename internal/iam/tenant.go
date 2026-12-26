package iam

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/brand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// TenantSpec describes a new tenant and its first brand.
type TenantSpec struct {
	Name, Slug string
	// Brand defaults to Name, AppKey to Slug.
	Brand, AppKey string
	// Empty takes the defaults of the schema.
	Timezone, Locale string
}

// CreateTenant makes the tenant and its brand in one transaction, or joins the
// one of ctx. The errors are those of the store, for the caller to word.
func CreateTenant(ctx context.Context, s *store.Store, t TenantSpec) (tenantID, brandID uuid.UUID, err error) {
	all := tenancy.Bypass(ctx, tenancy.Background)
	tenantID, brandID = store.NewID(), store.NewID()
	if t.Brand == "" {
		t.Brand = t.Name
	}
	if t.AppKey == "" {
		t.AppKey = t.Slug
	}
	err = s.WithTx(all, func(ctx context.Context, c *ent.Client) error {
		create := c.Tenant.Create().SetID(tenantID).SetName(t.Name).SetSlug(t.Slug)
		b := c.Brand.Create().SetID(brandID).SetTenantID(tenantID).SetName(t.Brand).SetAppKey(t.AppKey)
		if t.Timezone != "" {
			create.SetTimezone(t.Timezone)
		}
		if t.Locale != "" {
			create.SetDefaultLocale(t.Locale)
			b.SetDefaultLocale(t.Locale).SetSupportedLocales([]string{t.Locale})
		}
		if err := create.Exec(ctx); err != nil {
			return err
		}
		return b.Exec(ctx)
	})
	return tenantID, brandID, err
}

// Tenant returns a tenant with its brands. ctx is bound to it, or bypasses.
func (s *Service) Tenant(ctx context.Context, id uuid.UUID) (*ent.Tenant, []*ent.Brand, error) {
	t, err := s.store.Client(ctx).Tenant.Query().Where(tenant.ID(id)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil, ErrTenantNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("iam: find the tenant: %w", err)
	}
	brands, err := s.store.Client(ctx).Brand.Query().Where(brand.TenantID(id)).Order(ent.Asc(brand.FieldID)).All(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("iam: find the brands: %w", err)
	}
	return t, brands, nil
}

// Tenants lists up to limit tenants after the given one, oldest first. ctx has
// the platform-admin bypass.
func (s *Service) Tenants(ctx context.Context, after uuid.UUID, limit int) ([]*ent.Tenant, error) {
	q := s.store.Client(ctx).Tenant.Query().Order(ent.Asc(tenant.FieldID)).Limit(limit)
	if after != uuid.Nil {
		q.Where(tenant.IDGT(after))
	}
	out, err := q.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam: list tenants: %w", err)
	}
	return out, nil
}

// NewTenant is CreateTenant for a platform administrator, with the entry in the
// audit log. ctx has the platform-admin bypass.
func (s *Service) NewTenant(ctx context.Context, actor Actor, spec TenantSpec) (*ent.Tenant, error) {
	var out *ent.Tenant
	err := s.tx(ctx, func(ctx context.Context) error {
		id, _, err := CreateTenant(ctx, s.store, spec)
		if err != nil {
			return err
		}
		if out, err = s.store.Client(ctx).Tenant.Query().Where(tenant.ID(id)).Only(ctx); err != nil {
			return err
		}
		return s.Audit(tenancy.WithTenant(ctx, id), actor.event("tenant.create", "tenant", id, map[string]any{"slug": spec.Slug}))
	})
	switch {
	case store.IsDuplicate(err):
		return nil, ErrTenantExists
	case err != nil:
		if v, ok := validation(err); ok {
			return nil, v
		}
		return nil, fmt.Errorf("iam: create the tenant: %w", err)
	}
	return out, nil
}

// TenantChange is what the platform may change of a tenant; nil keeps what is.
type TenantChange struct {
	Active *bool
	// PlatformServices lets the tenant use the platform's services.
	PlatformServices *bool
}

// SetTenantStatus suspends or resumes a tenant. ctx has the platform-admin
// bypass. It takes effect at the next request of its users and accounts.
func (s *Service) SetTenantStatus(ctx context.Context, actor Actor, id uuid.UUID, active bool) (*ent.Tenant, error) {
	return s.UpdateTenant(ctx, actor, id, TenantChange{Active: &active})
}

// UpdateTenant makes the change and records it. ctx has the platform-admin
// bypass.
func (s *Service) UpdateTenant(ctx context.Context, actor Actor, id uuid.UUID, change TenantChange) (*ent.Tenant, error) {
	var out *ent.Tenant
	err := s.tx(ctx, func(ctx context.Context) error {
		u := s.store.Client(ctx).Tenant.UpdateOneID(id)
		var actions []string
		if change.Active != nil {
			status, action := tenant.StatusSuspended, "tenant.suspend"
			if *change.Active {
				status, action = tenant.StatusActive, "tenant.resume"
			}
			u.SetStatus(status)
			actions = append(actions, action)
		}
		if change.PlatformServices != nil {
			u.SetPlatformServices(*change.PlatformServices)
			action := "tenant.platform_services_off"
			if *change.PlatformServices {
				action = "tenant.platform_services_on"
			}
			actions = append(actions, action)
		}
		var err error
		out, err = u.Save(ctx)
		if ent.IsNotFound(err) {
			return ErrTenantNotFound
		}
		if err != nil {
			return err
		}
		for _, action := range actions {
			if err := s.Audit(tenancy.WithTenant(ctx, id), actor.event(action, "tenant", id, nil)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("iam: change the tenant: %w", err)
	}
	return out, nil
}
