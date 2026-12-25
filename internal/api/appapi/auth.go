package appapi

import (
	"context"
	"net/http"
	"regexp"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/iam"
)

var codeRE = regexp.MustCompile(`^[0-9]{6}$`)

type smsSendRequest struct {
	Phone *string `json:"phone"`
}

func (b *smsSendRequest) Validate(f *rest.Fields) { f.Required("phone", b.Phone) }

type smsSendResult struct {
	ResendAfter int `json:"resend_after"`
	ExpiresIn   int `json:"expires_in"`
}

type smsLoginRequest struct {
	Phone *string `json:"phone"`
	Code  *string `json:"code"`
}

func (b *smsLoginRequest) Validate(f *rest.Fields) {
	f.Required("phone", b.Phone)
	if f.Required("code", b.Code) && !codeRE.MatchString(*b.Code) {
		f.Add("code", iam.InvalidFormat)
	}
}

type registerRequest struct {
	Email    *string `json:"email"`
	Password *string `json:"password"`
	Nickname *string `json:"nickname"`
}

func (b *registerRequest) Validate(f *rest.Fields) {
	f.Required("email", b.Email)
	f.Required("password", b.Password)
	f.Required("nickname", b.Nickname)
}

type loginRequest struct {
	Email    *string `json:"email"`
	Password *string `json:"password"`
}

func (b *loginRequest) Validate(f *rest.Fields) {
	f.Required("email", b.Email)
	f.Required("password", b.Password)
}

type refreshRequest struct {
	RefreshToken *string `json:"refresh_token"`
}

func (b *refreshRequest) Validate(f *rest.Fields) { f.Required("refresh_token", b.RefreshToken) }

type tokenPair struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	ExpiresIn    int      `json:"expires_in"`
	User         userBody `json:"user"`
}

func (d *Deps) tokens(ctx context.Context, s iam.Session) (tokenPair, error) {
	user, err := d.userBody(ctx, s.User)
	if err != nil {
		return tokenPair{}, err
	}
	return tokenPair{AccessToken: s.Access, RefreshToken: s.Refresh, ExpiresIn: s.ExpiresIn, User: user}, nil
}

// locale is the language to remember for a user: the one the app asks for, or
// the brand's.
func (c *Call) locale() string {
	if p := catalog.Preferences(c.Header("Accept-Language")); len(p) > 0 {
		return p[0]
	}
	return c.Brand.DefaultLocale
}

// signedIn answers with a token pair.
func (d *Deps) signedIn(ctx context.Context, status int, s iam.Session, err error) (rest.Response, error) {
	if err != nil {
		return rest.Response{}, err
	}
	out, err := d.tokens(ctx, s)
	if err != nil {
		return rest.Response{}, err
	}
	return rest.Response{Status: status, Body: out}, nil
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Public(http.MethodPost, "/auth/sms/send", func(c *Call) (rest.Response, error) {
			var in smsSendRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if err := d.IAM.SendCode(c.Context(), c.Brand, *in.Phone, c.locale(), c.Client()); err != nil {
				return rest.Response{}, err
			}
			return rest.OK(smsSendResult{ResendAfter: int(iam.ResendAfter.Seconds()), ExpiresIn: int(iam.CodeTTL.Seconds())})
		})

		rt.Public(http.MethodPost, "/auth/sms/login", func(c *Call) (rest.Response, error) {
			var in smsLoginRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			s, err := d.IAM.LoginWithCode(c.Context(), c.Brand, *in.Phone, *in.Code, iam.NewUser{Locale: c.locale()}, c.Client())
			return d.signedIn(c.Context(), http.StatusOK, s, err)
		})

		rt.Public(http.MethodPost, "/auth/email/register", func(c *Call) (rest.Response, error) {
			var in registerRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent("", func() (rest.Response, error) {
				s, err := d.IAM.Register(c.Context(), c.Brand, *in.Email, *in.Password, *in.Nickname,
					iam.NewUser{Locale: c.locale()}, c.Client())
				return d.signedIn(c.Context(), http.StatusCreated, s, err)
			})
		})

		rt.Public(http.MethodPost, "/auth/email/login", func(c *Call) (rest.Response, error) {
			var in loginRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			s, err := d.IAM.Login(c.Context(), c.Brand, *in.Email, *in.Password, c.Client())
			return d.signedIn(c.Context(), http.StatusOK, s, err)
		})

		rt.Public(http.MethodPost, "/auth/refresh", func(c *Call) (rest.Response, error) {
			var in refreshRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			s, err := d.IAM.Refresh(c.Context(), *in.RefreshToken, c.Client())
			return d.signedIn(c.Context(), http.StatusOK, s, err)
		})

		rt.Public(http.MethodPost, "/auth/logout", func(c *Call) (rest.Response, error) {
			var in refreshRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if err := d.IAM.Logout(c.Context(), *in.RefreshToken, c.Client()); err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
