package appapi

import (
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

func userView(u *ent.EndUser) userBody {
	return userBody{
		ID: u.ID, Phone: u.Phone, Email: u.Email, Nickname: u.Nickname, AvatarURL: nullable(u.AvatarURL),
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
			return rest.OK(userView(c.User))
		})

		rt.User(http.MethodPatch, "/me", func(c *UserCall) (rest.Response, error) {
			var in userUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			u, err := d.IAM.UpdateUser(c.Context(), c.User.ID, iam.UserUpdate(in))
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(userView(u))
		})
	})
}
