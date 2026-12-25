package adminapi

// How the app shows a product.

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/product"
)

const maxDisplayBody = 64 << 10

// displayRequest is the whole of the display settings. What they refer to is
// checked against the thing model, not here.
type displayRequest category.Display

func (*displayRequest) Validate(*rest.Fields) {}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/products/{product_id}/display", iam.ProductRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			p, err := findProduct(c, d, id)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(p.Display)
		})

		rt.Tenant(http.MethodPut, "/products/{product_id}/display", iam.ProductManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in displayRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			var p *ent.Product
			err = retried(product.Retryable, func() error {
				return change(c, d, "product.display", "product", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
					p, err = checker(d).SetDisplay(ctx, id, category.Display(in))
					if err != nil {
						return uuid.Nil, nil, rest.Visible(err, productNotFound)
					}
					return id, changedMembers(c), nil
				})
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(p.Display)
		}, rest.MaxBody(maxDisplayBody))
	})
}
