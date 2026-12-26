package iam

import (
	"context"
	"fmt"
	"slices"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entbrand "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/brand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// The login methods of a brand.
const (
	LoginSMS   = "sms"
	LoginEmail = "email"
)

const maxAppKey = 200

// Brand finds the brand of an app key, and with it the tenant. ctx has no
// tenant yet; bind the brand's afterwards. With ErrAppSuspended the brand is
// returned too.
func (s *Service) Brand(ctx context.Context, appKey string) (*ent.Brand, error) {
	if appKey == "" || len(appKey) > maxAppKey {
		return nil, ErrUnknownAppKey
	}
	all := tenancy.Bypass(ctx, tenancy.BrandLookup)
	b, err := s.store.Client(all).Brand.Query().Where(entbrand.AppKey(appKey)).Only(all)
	if ent.IsNotFound(err) {
		return nil, ErrUnknownAppKey
	}
	if err != nil {
		return nil, fmt.Errorf("iam: find the brand: %w", err)
	}
	own := tenancy.WithTenant(ctx, b.TenantID)
	t, err := s.store.Client(own).Tenant.Query().Where(tenant.ID(b.TenantID)).Only(own)
	if err != nil {
		return nil, fmt.Errorf("iam: find the tenant of a brand: %w", err)
	}
	if t.Status != tenant.StatusActive {
		return b, ErrAppSuspended
	}
	return b, nil
}

// Offers reports whether users of the brand can sign in this way: the brand
// allows it and, for SMS, codes can be delivered.
func (s *Service) Offers(ctx context.Context, b *ent.Brand, method string) bool {
	return slices.Contains(b.LoginMethods, method) &&
		(method != LoginSMS || s.SMSAvailable(tenancy.WithTenant(ctx, b.TenantID)))
}
