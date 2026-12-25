package adminapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/product"
)

type profileUpdate struct {
	Locale *string `json:"locale"`
}

func (b *profileUpdate) Validate(*rest.Fields) {}

type passwordChange struct {
	OldPassword *string `json:"old_password"`
	NewPassword *string `json:"new_password"`
}

func (b *passwordChange) Validate(f *rest.Fields) {
	f.Required("old_password", b.OldPassword)
	f.Required("new_password", b.NewPassword)
}

type contextBody struct {
	Account     accountBody      `json:"account"`
	Permissions []iam.Permission `json:"permissions"`
	// Tenant is null for a platform administrator who named none.
	Tenant            *contextTenant `json:"tenant"`
	Categories        []categoryBody `json:"categories"`
	ProvisioningModes []string       `json:"provisioning_modes"`
	// MaySetVendorAddress: this account may say where a vendor is called.
	MaySetVendorAddress bool `json:"may_set_vendor_address"`
}

type contextTenant struct {
	tenantBody
	Brands []brandBody `json:"brands"`
}

type brandBody struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	AppKey string    `json:"app_key"`
}

type categoryBody struct {
	Name         string   `json:"name"`
	Protocol     *string  `json:"protocol"`
	Capabilities []string `json:"capabilities"`
	Provisioning string   `json:"provisioning"`
	// The rest is of a category of the tenant.
	Custom      bool   `json:"custom,omitzero"`
	DisplayName string `json:"display_name,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Color       string `json:"color,omitempty"`
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Self(http.MethodGet, "/me", func(c *Call) (rest.Response, error) {
			return rest.OK(accountView(c.Account))
		})

		rt.Self(http.MethodPatch, "/me", func(c *Call) (rest.Response, error) {
			var in profileUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			if in.Locale == nil {
				return rest.OK(accountView(c.Account))
			}
			a, err := d.IAM.SetOwnLocale(c.Context(), c.Actor(), *in.Locale)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(accountView(a))
		})

		rt.Self(http.MethodPut, "/me/password", func(c *Call) (rest.Response, error) {
			var in passwordChange
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if err := d.IAM.ChangeOwnPassword(c.Context(), c.Actor(), c.Session, *in.OldPassword, *in.NewPassword); err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})

		rt.Self(http.MethodGet, "/context", func(c *Call) (rest.Response, error) {
			out := contextBody{
				Account:     accountView(c.Account),
				Permissions: iam.Effective(c.Account),
				MaySetVendorAddress: iam.AccountAllows(c.Account, iam.CredentialManage) &&
					mayAddress(d, c.Account.Role),
				Categories:        []categoryBody{},
				ProvisioningModes: []string{category.ProvisioningActivationCode, category.ProvisioningPreregistered},
			}
			for _, name := range category.Names() {
				k, ok := category.Lookup(name)
				if !ok {
					continue
				}
				out.Categories = append(out.Categories, categoryBody{Name: name, Protocol: nullable(k.Protocol),
					Capabilities: append([]string{}, k.Capabilities...), Provisioning: k.Provisioning})
			}
			if c.Tenant != uuid.Nil {
				t, brands, err := d.IAM.Tenant(c.Context(), c.Tenant)
				if err != nil {
					return rest.Response{}, err
				}
				own, err := checker(d).CustomCategories(c.Context())
				if err != nil {
					return rest.Response{}, err
				}
				for _, k := range own {
					// A registered category of the same key wins.
					if _, ok := category.Lookup(k.Key); ok {
						continue
					}
					out.Categories = append(out.Categories, categoryBody{Name: k.Key, Capabilities: []string{},
						Provisioning: category.ProvisioningActivationCode, Custom: true,
						DisplayName: product.DisplayName(k.Names, c.Language(), t.DefaultLocale), Icon: k.Icon, Color: k.Color})
				}
				out.Tenant = &contextTenant{tenantBody: tenantView(t), Brands: []brandBody{}}
				for _, b := range brands {
					out.Tenant.Brands = append(out.Tenant.Brands, brandBody{ID: b.ID, Name: b.Name, AppKey: b.AppKey})
				}
			}
			return rest.OK(out)
		})
	})
}
