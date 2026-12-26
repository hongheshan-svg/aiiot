package adminapi

import (
	"context"
	"net/http"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
)

type tenantBody struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Slug          string    `json:"slug"`
	Status        string    `json:"status"`
	Timezone      string    `json:"timezone"`
	DefaultLocale string    `json:"default_locale"`
	CreatedAt     time.Time `json:"created_at"`
	// PlatformServices: the tenant may use the platform's services.
	PlatformServices bool `json:"platform_services"`
}

func tenantView(t *ent.Tenant) tenantBody {
	return tenantBody{ID: t.ID, Name: t.Name, Slug: t.Slug, Status: string(t.Status), Timezone: t.Timezone,
		DefaultLocale: t.DefaultLocale, CreatedAt: t.CreatedAt.UTC(),
		PlatformServices: t.PlatformServices}
}

var (
	slugRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	appKeyRE = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
)

type newTenant struct {
	Name      *string `json:"name"`
	Slug      *string `json:"slug"`
	BrandName *string `json:"brand_name"`
	AppKey    *string `json:"app_key"`
	Timezone  *string `json:"timezone"`
	Locale    *string `json:"locale"`
}

func (b *newTenant) Validate(f *rest.Fields) {
	if f.Required("name", b.Name) {
		f.Length("name", *b.Name, 1, 100)
	}
	if f.Required("slug", b.Slug) && !slugRE.MatchString(*b.Slug) {
		f.Add("slug", iam.InvalidFormat)
	}
	if b.BrandName != nil {
		f.Length("brand_name", *b.BrandName, 1, 100)
	}
	if b.AppKey != nil && !appKeyRE.MatchString(*b.AppKey) {
		f.Add("app_key", iam.InvalidFormat)
	}
}

type tenantUpdate struct {
	Status           *string `json:"status"`
	PlatformServices *bool   `json:"platform_services"`
}

func (b *tenantUpdate) Validate(f *rest.Fields) {
	switch {
	case b.Status == nil && b.PlatformServices == nil:
		f.Add("status", iam.Required)
	case b.Status != nil && *b.Status != string(tenant.StatusActive) && *b.Status != string(tenant.StatusSuspended):
		f.Add("status", iam.NotAllowed)
	}
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Platform(http.MethodGet, "/tenants", iam.TenantRead, func(c *Call) (rest.Response, error) {
			page, err := c.Page("tenants")
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.IAM.Tenants(c.Context(), page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(t *ent.Tenant) uuid.UUID { return t.ID }, tenantView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Platform(http.MethodPost, "/tenants", iam.TenantManage, func(c *Call) (rest.Response, error) {
			var in newTenant
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				t, err := d.IAM.NewTenant(c.Context(), c.Actor(), iam.TenantSpec{Name: *in.Name, Slug: *in.Slug,
					Brand: value(in.BrandName), AppKey: value(in.AppKey), Timezone: value(in.Timezone), Locale: value(in.Locale)})
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(tenantView(t))
			})
		})

		rt.Platform(http.MethodPatch, "/tenants/{tenant_id}", iam.TenantManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("tenant_id", "tenant.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			var in tenantUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			var active *bool
			if in.Status != nil {
				v := *in.Status == string(tenant.StatusActive)
				active = &v
			}
			t, err := d.IAM.UpdateTenant(c.Context(), c.Actor(), id, iam.TenantChange{Active: active, PlatformServices: in.PlatformServices})
			if err != nil {
				return rest.Response{}, err
			}
			if active != nil && !*active {
				recheck(c.Context(), d, downlink.Recheck{Tenant: id})
			}
			return rest.OK(tenantView(t))
		})
	})
}

// recheck has the nodes end at once what was just switched off; a connection that
// misses it ends at its next renewal of presence.
func recheck(ctx context.Context, d *Deps, what downlink.Recheck) {
	if err := d.Downlink.Recheck(ctx, what); err != nil {
		d.Infra.Log.Warn("could not tell the nodes to check their connections", "tenant", what.Tenant.String(), "error", err)
	}
}
