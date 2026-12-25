package adminapi

import (
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminuser"
)

func checkRole(f *rest.Fields, role *string) {
	if role != nil && adminuser.RoleValidator(iam.Role(*role)) != nil {
		f.Add("role", iam.NotAllowed)
	}
}

type newAccount struct {
	Username *string `json:"username"`
	Password *string `json:"password"`
	Role     *string `json:"role"`
	Email    *string `json:"email"`
}

func (b *newAccount) Validate(f *rest.Fields) {
	f.Required("username", b.Username)
	f.Required("password", b.Password)
	f.Required("role", b.Role)
	checkRole(f, b.Role)
}

type accountUpdate struct {
	Role   *string   `json:"role"`
	Status *string   `json:"status"`
	Grants *[]string `json:"grants"`

	grants *[]iam.Permission
}

func (b *accountUpdate) Validate(f *rest.Fields) {
	checkRole(f, b.Role)
	if b.Status != nil && adminuser.StatusValidator(adminuser.Status(*b.Status)) != nil {
		f.Add("status", iam.NotAllowed)
	}
	if b.Grants == nil {
		return
	}
	list := []iam.Permission{}
	for _, g := range *b.Grants {
		p := iam.Permission(g)
		if !iam.Grantable(p) || slices.Contains(list, p) {
			f.Add("grants", iam.NotAllowed)
			return
		}
		list = append(list, p)
	}
	b.grants = &list
}

type passwordReset struct {
	Password *string `json:"password"`
}

func (b *passwordReset) Validate(f *rest.Fields) { f.Required("password", b.Password) }

const accountNotFound = "account.not_found"

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.TenantOrPlatform(http.MethodGet, "/accounts", iam.AccountRead, func(c *Call) (rest.Response, error) {
			page, err := c.Page("accounts")
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.IAM.Accounts(c.Context(), page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(a *ent.AdminUser) uuid.UUID { return a.ID }, accountView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.TenantOrPlatform(http.MethodPost, "/accounts", iam.AccountManage, func(c *Call) (rest.Response, error) {
			var in newAccount
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				a, err := d.IAM.CreateAccount(c.Context(), c.Actor(), iam.NewAccount{Username: *in.Username,
					Password: *in.Password, Role: iam.Role(*in.Role), Email: value(in.Email)})
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(accountView(a))
			})
		})

		rt.TenantOrPlatform(http.MethodPatch, "/accounts/{account_id}", iam.AccountManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("account_id", accountNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in accountUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			u := iam.AccountUpdate{Role: (*iam.Role)(in.Role), Status: (*adminuser.Status)(in.Status), Grants: in.grants}
			a, err := d.IAM.UpdateAccount(c.Context(), c.Actor(), id, u)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(accountView(a))
		})

		rt.TenantOrPlatform(http.MethodPut, "/accounts/{account_id}/password", iam.AccountManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("account_id", accountNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in passwordReset
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if err := d.IAM.ResetPassword(c.Context(), c.Actor(), id, *in.Password); err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
