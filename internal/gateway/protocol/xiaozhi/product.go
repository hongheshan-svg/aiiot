package xiaozhi

import (
	"context"
	"errors"
	"fmt"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/brand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

var errNoProduct = errors.New("xiaozhi: no product for this address")

// target is the product a check-in belongs to.
type target struct {
	product  *ent.Product
	timezone string
	brand    *ent.Brand // set when the host named it
}

// resolve finds the product of a request: by the key in the path; without one,
// the default product of the tenant whose brand owns the host; else the
// configured default product. It returns a context bound to the tenant.
func (a *adapter) resolve(ctx context.Context, key, host string) (context.Context, target, error) {
	var t target
	var err error
	if key == "" && host != "" {
		look := tenancy.Bypass(ctx, tenancy.BrandLookup)
		t.brand, err = a.store.Client(look).Brand.Query().Where(brand.CustomDomain(host)).Only(look)
		if err != nil && !ent.IsNotFound(err) {
			return ctx, t, fmt.Errorf("xiaozhi: find brand: %w", err)
		}
	}
	switch {
	case t.brand != nil:
		ctx = tenancy.WithTenant(ctx, t.brand.TenantID)
		t.product, err = a.store.Client(ctx).Product.Query().Where(product.IsDefault(true)).Only(ctx)
	default:
		if key == "" {
			key = a.cfg.DefaultProduct
		}
		if key == "" || len(key) > 128 {
			return ctx, t, errNoProduct
		}
		boot := tenancy.Bypass(ctx, tenancy.DeviceBootstrap)
		t.product, err = a.store.Client(boot).Product.Query().Where(product.Key(key)).Only(boot)
		if err == nil {
			ctx = tenancy.WithTenant(ctx, t.product.TenantID)
		}
	}
	if ent.IsNotFound(err) {
		return ctx, t, errNoProduct
	}
	if err != nil {
		return ctx, t, fmt.Errorf("xiaozhi: find product: %w", err)
	}
	owner, err := a.store.Client(ctx).Tenant.Query().Where(tenant.ID(t.product.TenantID)).Only(ctx)
	if err != nil {
		return ctx, t, fmt.Errorf("xiaozhi: read tenant: %w", err)
	}
	if owner.Status != tenant.StatusActive || t.product.Status != product.StatusActive || t.product.Protocol != Name {
		return ctx, t, errNoProduct
	}
	t.timezone = owner.Timezone
	return ctx, t, nil
}
