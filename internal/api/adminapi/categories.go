package adminapi

// The categories a tenant has defined beside those of the server. The catalogue
// lists both; these operations are on the tenant's own.

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/customcategory"
	"github.com/hongheshan-svg/aiiot/internal/product"
)

type customCategoryBody struct {
	ID        uuid.UUID         `json:"id"`
	Key       string            `json:"key"`
	Names     map[string]string `json:"names"`
	Icon      string            `json:"icon"`
	Color     string            `json:"color"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

func customCategoryView(r *ent.CustomCategory) customCategoryBody {
	return customCategoryBody{ID: r.ID, Key: r.Key, Names: r.Names, Icon: r.Icon, Color: r.Color,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
}

type newCategory struct {
	Key   *string           `json:"key"`
	Names map[string]string `json:"names"`
	Icon  *string           `json:"icon"`
	Color *string           `json:"color"`
}

func (b *newCategory) Validate(f *rest.Fields) {
	if f.Required("key", b.Key) {
		f.Length("key", *b.Key, 1, 32)
	}
	if b.Names == nil {
		f.Add("names", iam.Required)
	}
}

type categoryUpdate struct {
	Names map[string]string `json:"names"`
	Icon  *string           `json:"icon"`
	Color *string           `json:"color"`
}

func (b *categoryUpdate) Validate(*rest.Fields) {}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/categories", iam.ProductRead, func(c *Call) (rest.Response, error) {
			page, err := c.Page("categories")
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.Infra.Store.Client(c.Context()).CustomCategory.Query().Where(customcategory.IDGT(page.After)).
				Order(ent.Asc(customcategory.FieldID)).Limit(page.Fetch()).All(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(r *ent.CustomCategory) uuid.UUID { return r.ID }, customCategoryView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodPost, "/categories", iam.ProductManage, func(c *Call) (rest.Response, error) {
			var in newCategory
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				var made *ent.CustomCategory
				err := change(c, d, "category.create", "category", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
					made, err = checker(d).CreateCategory(ctx, product.CategorySpec{Key: *in.Key, Names: in.Names,
						Icon: value(in.Icon), Color: value(in.Color)})
					if err != nil {
						return uuid.Nil, nil, err
					}
					return made.ID, map[string]any{"key": made.Key}, nil
				})
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(customCategoryView(made))
			})
		})

		rt.Tenant(http.MethodPatch, "/categories/{category_id}", iam.ProductManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("category_id", categoryNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in categoryUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			var row *ent.CustomCategory
			err = change(c, d, "category.update", "category", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				row, err = checker(d).UpdateCategory(ctx, id,
					product.CategoryChange{Names: in.Names, Icon: in.Icon, Color: in.Color})
				return id, changedMembers(c), err
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(customCategoryView(row))
		})

		rt.Tenant(http.MethodDelete, "/categories/{category_id}", iam.ProductManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("category_id", categoryNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			err = change(c, d, "category.delete", "category", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
				return id, nil, checker(d).DeleteCategory(ctx, id)
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
