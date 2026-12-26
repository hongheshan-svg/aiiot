package adminapi

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/schema"
	"github.com/hongheshan-svg/aiiot/internal/product"
)

// maxProductBody holds a thing model and a protocol configuration.
const maxProductBody = 640 << 10

type productBody struct {
	ID             uuid.UUID                      `json:"id"`
	Key            string                         `json:"key"`
	Name           string                         `json:"name"`
	Category       string                         `json:"category"`
	Protocol       string                         `json:"protocol"`
	Capabilities   []string                       `json:"capabilities"`
	Provisioning   string                         `json:"provisioning"`
	Status         string                         `json:"status"`
	RequireProof   bool                           `json:"require_proof"`
	AllowPlaintext bool                           `json:"allow_plaintext_control"`
	IsDefault      bool                           `json:"is_default"`
	BoardTypes     []string                       `json:"board_types"`
	ThingModel     thingModelBody                 `json:"thing_model"`
	ProtocolConfig jsontext.Value                 `json:"protocol_config"`
	Presentation   map[string]schema.PropertyHint `json:"presentation"`
	DeviceCount    int                            `json:"device_count"`
	// TakesFirmware: its protocol can upgrade the firmware of its devices.
	TakesFirmware bool `json:"takes_firmware"`
	// Connection is only in the answers about one product.
	Connection []product.ConnectionInfo `json:"connection,omitempty"`
	CreatedAt  time.Time                `json:"created_at"`
	UpdatedAt  time.Time                `json:"updated_at"`
}

func productView(d *Deps, p *ent.Product, devices int) (productBody, error) {
	model, err := core.ParseThingModel(p.ThingModel)
	if err != nil {
		return productBody{}, err
	}
	out := productBody{ID: p.ID, Key: p.Key, Name: p.Name, Category: p.Category, Protocol: p.Protocol,
		Capabilities: append([]string{}, p.Capabilities...), Provisioning: p.Provisioning, Status: string(p.Status),
		RequireProof: p.RequireProof, AllowPlaintext: p.AllowPlaintextControl, IsDefault: p.IsDefault, BoardTypes: append([]string{}, p.BoardTypes...),
		ThingModel: thingModelView(model), ProtocolConfig: deviceJSON(p.ProtocolConfig),
		Presentation: p.Presentation, DeviceCount: devices, TakesFirmware: d.takesFirmware(p.Protocol),
		CreatedAt: p.CreatedAt.UTC(), UpdatedAt: p.UpdatedAt.UTC()}
	if len(out.ProtocolConfig) == 0 {
		out.ProtocolConfig = jsontext.Value(`{}`)
	}
	if out.Presentation == nil {
		out.Presentation = map[string]schema.PropertyHint{}
	}
	return out, nil
}

// deviceCounts counts the devices of each of the products.
func deviceCounts(ctx context.Context, d *Deps, products []uuid.UUID) (map[uuid.UUID]int, error) {
	var rows []struct {
		ProductID uuid.UUID `json:"product_id"`
		Count     int       `json:"count"`
	}
	err := d.Infra.Store.Client(ctx).Device.Query().Where(entdevice.ProductIDIn(products...)).
		GroupBy(entdevice.FieldProductID).Aggregate(ent.Count()).Scan(ctx, &rows)
	out := map[uuid.UUID]int{}
	for _, r := range rows {
		out[r.ProductID] = r.Count
	}
	return out, err
}

// oneProduct is the answer about one product.
func oneProduct(c *Call, d *Deps, p *ent.Product) (productBody, error) {
	counts, err := deviceCounts(c.Context(), d, []uuid.UUID{p.ID})
	if err != nil {
		return productBody{}, err
	}
	out, err := productView(d, p, counts[p.ID])
	if err != nil {
		return out, err
	}
	out.Connection, err = checker(d).Describe(p)
	return out, err
}

func findProduct(c *Call, d *Deps, id uuid.UUID) (*ent.Product, error) {
	p, err := d.Infra.Store.Client(c.Context()).Product.Query().Where(entproduct.ID(id)).Only(c.Context())
	return p, rest.Visible(err, productNotFound)
}

type newProduct struct {
	Name           *string                        `json:"name"`
	Key            *string                        `json:"key"`
	Category       *string                        `json:"category"`
	Protocol       *string                        `json:"protocol"`
	Capabilities   []string                       `json:"capabilities"`
	Provisioning   *string                        `json:"provisioning"`
	BoardTypes     []string                       `json:"board_types"`
	ThingModel     jsontext.Value                 `json:"thing_model"`
	ProtocolConfig jsontext.Value                 `json:"protocol_config"`
	Presentation   map[string]schema.PropertyHint `json:"presentation"`
	RequireProof   *bool                          `json:"require_proof"`
	AllowPlaintext *bool                          `json:"allow_plaintext_control"`
	IsDefault      *bool                          `json:"is_default"`
}

func checkBoardTypes(f *rest.Fields, list []string) {
	if len(list) > 100 || slices.ContainsFunc(list, func(s string) bool { return s == "" || len(s) > 128 }) {
		f.Add("board_types", iam.InvalidFormat)
	}
}

func (b *newProduct) Validate(f *rest.Fields) {
	if f.Required("name", b.Name) {
		checkName(f, "name", *b.Name, 1)
	}
	f.Required("category", b.Category)
	checkBoardTypes(f, b.BoardTypes)
	object(f, "thing_model", b.ThingModel)
	object(f, "protocol_config", b.ProtocolConfig)
}

type productUpdate struct {
	Name           *string                        `json:"name"`
	Status         *string                        `json:"status"`
	RequireProof   *bool                          `json:"require_proof"`
	AllowPlaintext *bool                          `json:"allow_plaintext_control"`
	IsDefault      *bool                          `json:"is_default"`
	BoardTypes     []string                       `json:"board_types"`
	ThingModel     jsontext.Value                 `json:"thing_model"`
	ProtocolConfig jsontext.Value                 `json:"protocol_config"`
	Presentation   map[string]schema.PropertyHint `json:"presentation"`
}

func (b *productUpdate) Validate(f *rest.Fields) {
	if b.Name != nil {
		checkName(f, "name", *b.Name, 1)
	}
	if b.Status != nil && entproduct.StatusValidator(entproduct.Status(*b.Status)) != nil {
		f.Add("status", iam.NotAllowed)
	}
	checkBoardTypes(f, b.BoardTypes)
	object(f, "thing_model", b.ThingModel)
	object(f, "protocol_config", b.ProtocolConfig)
}

// given returns a validated object member, or nil.
func given(v jsontext.Value) []byte {
	var ignored rest.Fields
	return object(&ignored, "", v)
}

func set(p *bool) bool { return p != nil && *p }

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/products", iam.ProductRead, func(c *Call) (rest.Response, error) {
			var kind, status, search string
			err := parameters(func(f *rest.Fields) {
				kind = queryText(c, f, "category")
				status = queryOne(c, f, "status", "active", "disabled")
				search = queryText(c, f, "q")
			})
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("products", kind, status, search)
			if err != nil {
				return rest.Response{}, err
			}
			q := d.Infra.Store.Client(c.Context()).Product.Query().Where(entproduct.IDGT(page.After)).
				Order(ent.Asc(entproduct.FieldID)).Limit(page.Fetch())
			if kind != "" {
				q.Where(entproduct.Category(kind))
			}
			if status != "" {
				q.Where(entproduct.StatusEQ(entproduct.Status(status)))
			}
			if search != "" {
				q.Where(entproduct.Or(entproduct.NameContainsFold(search), entproduct.KeyContainsFold(search)))
			}
			rows, err := q.All(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			ids := make([]uuid.UUID, len(rows))
			for i, p := range rows {
				ids[i] = p.ID
			}
			counts, err := deviceCounts(c.Context(), d, ids)
			if err != nil {
				return rest.Response{}, err
			}
			var bad error
			list, err := rest.Paginate(page, rows, func(p *ent.Product) uuid.UUID { return p.ID }, func(p *ent.Product) productBody {
				out, err := productView(d, p, counts[p.ID])
				if err != nil {
					bad = err
				}
				return out
			})
			if err == nil {
				err = bad
			}
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodPost, "/products", iam.ProductManage, func(c *Call) (rest.Response, error) {
			var in newProduct
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				spec := product.Spec{Name: *in.Name, Key: value(in.Key), Category: *in.Category, Protocol: value(in.Protocol),
					Provisioning: value(in.Provisioning), Capabilities: in.Capabilities, BoardTypes: in.BoardTypes,
					ThingModel: given(in.ThingModel), ProtocolConfig: given(in.ProtocolConfig), Presentation: in.Presentation,
					RequireProof: set(in.RequireProof), AllowPlaintext: set(in.AllowPlaintext), Default: set(in.IsDefault)}
				var p *ent.Product
				// A key that Create has made is made anew for each attempt.
				err := retried(product.Retryable, func() error {
					return change(c, d, "product.create", "product", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
						if p, err = checker(d).Create(ctx, spec); err != nil {
							return uuid.Nil, nil, err
						}
						return p.ID, map[string]any{"key": p.Key, "name": p.Name, "category": p.Category,
							"allow_plaintext_control": p.AllowPlaintextControl}, nil
					})
				})
				if err != nil {
					return rest.Response{}, err
				}
				out, err := oneProduct(c, d, p)
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(out)
			})
		}, rest.MaxBody(maxProductBody))

		rt.Tenant(http.MethodGet, "/products/{product_id}", iam.ProductRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			p, err := findProduct(c, d, id)
			if err != nil {
				return rest.Response{}, err
			}
			out, err := oneProduct(c, d, p)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodPatch, "/products/{product_id}", iam.ProductManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in productUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			u := product.Change{Name: in.Name, RequireProof: in.RequireProof, AllowPlaintext: in.AllowPlaintext, Default: in.IsDefault, BoardTypes: in.BoardTypes,
				ThingModel: given(in.ThingModel), ProtocolConfig: given(in.ProtocolConfig), Presentation: in.Presentation}
			if in.Status != nil {
				disabled := *in.Status == string(entproduct.StatusDisabled)
				u.Disabled = &disabled
			}
			var p *ent.Product
			err = retried(product.Retryable, func() error {
				return change(c, d, "product.update", "product", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
					p, err = checker(d).Update(ctx, id, u)
					if err != nil {
						return uuid.Nil, nil, rest.Visible(err, productNotFound)
					}
					detail := changedMembers(c)
					// A switch of security is recorded with what it was set to.
					if in.AllowPlaintext != nil {
						detail["allow_plaintext_control"] = *in.AllowPlaintext
					}
					return id, detail, nil
				})
			})
			if err != nil {
				return rest.Response{}, err
			}
			if u.Disabled != nil && *u.Disabled {
				recheck(c.Context(), d, downlink.Recheck{Tenant: c.Tenant, Product: id})
			}
			out, err := oneProduct(c, d, p)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		}, rest.MaxBody(maxProductBody))
	})
}

// appliedBody is the answer to applying the defaults of a category.
type appliedBody struct {
	Product productBody   `json:"product"`
	Added   product.Added `json:"added"`
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodPost, "/products/{product_id}/apply-category-defaults", iam.ProductManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var p *ent.Product
			var added product.Added
			err = retried(product.Retryable, func() error {
				return change(c, d, "product.apply_defaults", "product", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
					p, added, err = checker(d).ApplyDefaults(ctx, id)
					if err != nil {
						return uuid.Nil, nil, refuse(rest.Visible(err, productNotFound))
					}
					return id, map[string]any{"added": added}, nil
				})
			})
			if err != nil {
				return rest.Response{}, err
			}
			out, err := oneProduct(c, d, p)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(appliedBody{Product: out, Added: added})
		})
	})
}

// changedMembers names the members of the body, for the audit log, without
// their values, which may be large.
func changedMembers(c *Call) map[string]any {
	return map[string]any{"changed": c.Members()}
}
