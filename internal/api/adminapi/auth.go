package adminapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

type loginRequest struct {
	Username *string `json:"username"`
	Password *string `json:"password"`
}

func (b *loginRequest) Validate(f *rest.Fields) {
	if f.Required("username", b.Username) {
		f.Length("username", *b.Username, 1, 64)
	}
	f.Required("password", b.Password)
}

type refreshRequest struct {
	RefreshToken *string `json:"refresh_token"`
}

func (b *refreshRequest) Validate(f *rest.Fields) { f.Required("refresh_token", b.RefreshToken) }

type accountBody struct {
	ID          uuid.UUID  `json:"id"`
	TenantID    *uuid.UUID `json:"tenant_id"`
	Username    string     `json:"username"`
	Email       *string    `json:"email"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	Locale      *string    `json:"locale"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
	// Grants are the permissions the account holds on its own; Permissions is
	// all it may do, those of the role included.
	Grants      []string         `json:"grants"`
	Permissions []iam.Permission `json:"permissions"`
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func accountView(a *ent.AdminUser) accountBody {
	out := accountBody{ID: a.ID, TenantID: a.TenantID, Username: a.Username, Email: a.Email, Role: string(a.Role),
		Status: string(a.Status), Locale: nullable(a.Locale), CreatedAt: a.CreatedAt.UTC(),
		Grants: append([]string{}, a.Grants...), Permissions: iam.Effective(a)}
	if a.LastLoginAt != nil {
		t := a.LastLoginAt.UTC()
		out.LastLoginAt = &t
	}
	return out
}

type tokenPair struct {
	AccessToken  string      `json:"access_token"`
	RefreshToken string      `json:"refresh_token"`
	ExpiresIn    int         `json:"expires_in"`
	Account      accountBody `json:"account"`
}

func signedIn(s iam.AdminSession, err error) (rest.Response, error) {
	if err != nil {
		return rest.Response{}, err
	}
	return rest.OK(tokenPair{AccessToken: s.Access, RefreshToken: s.Refresh, ExpiresIn: s.ExpiresIn, Account: accountView(s.Account)})
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Public(http.MethodPost, "/auth/login", func(r *rest.Request) (rest.Response, error) {
			var in loginRequest
			if err := r.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return signedIn(d.IAM.AdminLogin(r.Context(), *in.Username, *in.Password, r.Client()))
		})

		rt.Public(http.MethodPost, "/auth/refresh", func(r *rest.Request) (rest.Response, error) {
			var in refreshRequest
			if err := r.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return signedIn(d.IAM.AdminRefresh(r.Context(), *in.RefreshToken, r.Client()))
		})

		rt.Public(http.MethodPost, "/auth/logout", func(r *rest.Request) (rest.Response, error) {
			var in refreshRequest
			if err := r.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if err := d.IAM.AdminLogout(r.Context(), *in.RefreshToken, r.Client()); err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
