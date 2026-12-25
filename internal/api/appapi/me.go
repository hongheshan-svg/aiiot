package appapi

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

type userBody struct {
	ID        uuid.UUID `json:"id"`
	Phone     *string   `json:"phone"`
	Email     *string   `json:"email"`
	Nickname  string    `json:"nickname"`
	AvatarURL *string   `json:"avatar_url"`
	Locale    *string   `json:"locale"`
	Country   *string   `json:"country"`
	CreatedAt time.Time `json:"created_at"`
}

func (d *Deps) userBody(ctx context.Context, u *ent.EndUser) (userBody, error) {
	avatar, err := d.address(ctx, u.AvatarURL)
	if err != nil {
		return userBody{}, err
	}
	return userView(u, avatar), nil
}

func userView(u *ent.EndUser, avatar *string) userBody {
	return userBody{
		ID: u.ID, Phone: u.Phone, Email: u.Email, Nickname: u.Nickname, AvatarURL: avatar,
		Locale: nullable(u.Locale), Country: nullable(u.Country), CreatedAt: u.CreatedAt.UTC(),
	}
}

type userUpdate struct {
	Nickname  *string `json:"nickname"`
	AvatarURL *string `json:"avatar_url"`
	Locale    *string `json:"locale"`
	Country   *string `json:"country"`
}

// The values themselves are checked where they are stored.
func (*userUpdate) Validate(*rest.Fields) {}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/me", func(c *UserCall) (rest.Response, error) {
			out, err := d.userBody(c.Context(), c.User)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodPatch, "/me", func(c *UserCall) (rest.Response, error) {
			var in userUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			change := iam.UserUpdate(in)
			var err error
			if change.AvatarURL, err = d.avatar(c.Context(), c.User.ID, in.AvatarURL); err != nil {
				return rest.Response{}, err
			}
			u, err := d.IAM.UpdateUser(c.Context(), c.User.ID, change)
			if err != nil {
				return rest.Response{}, err
			}
			out, err := d.userBody(c.Context(), u)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodDelete, "/me", func(c *UserCall) (rest.Response, error) {
			var ip string
			if a := c.ClientAddr(); a.IsValid() {
				ip = a.String()
			}
			reset, err := d.svc.accounts.Delete(c.Context(), c.User.ID, ip)
			if err != nil {
				return rest.Response{}, err
			}
			for _, id := range reset {
				d.svc.control.Disconnect(c.Context(), id)
			}
			return rest.NoContent()
		})
	})
}
