package appapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/imagestore"
)

const (
	maxImage = 5 << 20
	// uploadsPerHour bounds the images of one user.
	uploadsPerHour = 30
)

type uploadedImage struct {
	URL string `json:"url"`
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodPost, "/uploads/images", func(c *UserCall) (rest.Response, error) {
			data, err := c.File("file", maxImage, "upload.too_large")
			if err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.User.ID.String(), func() (rest.Response, error) {
				if err := d.IAM.Limit(c.Context(), "image-upload", c.User.ID.String(), uploadsPerHour, time.Hour); err != nil {
					return rest.Response{}, err
				}
				u, err := d.svc.images.Save(c.Context(), c.User.ID, data)
				switch {
				case errors.Is(err, imagestore.ErrUnsupported):
					return rest.Response{}, rest.E(http.StatusUnsupportedMediaType, "upload.unsupported_type")
				case errors.Is(err, imagestore.ErrTooLarge):
					return rest.Response{}, rest.E(http.StatusRequestEntityTooLarge, "upload.too_large")
				case err != nil:
					return rest.Response{}, err
				}
				return rest.Created(uploadedImage{URL: u})
			})
		})
	})
}
