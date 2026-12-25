package product

// The defaults of a category for a product that exists already: a product only
// takes them when it is created, and they have grown since.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

// Added is what applying the defaults of a category has added to a product, by
// id.
type Added struct {
	Capabilities []string `json:"capabilities"`
	Properties   []string `json:"properties"`
	// Reads and Writes are the properties that were there and have got a
	// mapping to a tool.
	Reads    []string `json:"reads"`
	Writes   []string `json:"writes"`
	Services []string `json:"services"`
}

// Empty reports whether nothing was missing.
func (a Added) Empty() bool {
	return len(a.Capabilities)+len(a.Properties)+len(a.Reads)+len(a.Writes)+len(a.Services) == 0
}

// Defaults returns what a product of a category has once what the category has
// and the product has not is added: capabilities, properties, the mappings of
// properties and services, with their flags. What the product says stays as it
// is, so a property only gets a mapping if it has the type of the default one,
// and only a writable one gets to be written. model is returned as it was if
// nothing was added to it.
func Defaults(categoryName string, capabilities []string, model json.RawMessage) ([]string, json.RawMessage, Added, error) {
	added := Added{Capabilities: []string{}, Properties: []string{}, Reads: []string{}, Writes: []string{}, Services: []string{}}
	kind, ok := category.Lookup(categoryName)
	if !ok {
		return nil, nil, added, invalid("category", NotAllowed, fmt.Errorf("unknown category %q", categoryName))
	}
	capabilities = slices.Clone(capabilities)
	for _, c := range kind.Capabilities {
		// One that this server does not have cannot be listed.
		if !slices.Contains(capabilities, c) && slices.Contains(Capabilities(), c) {
			capabilities, added.Capabilities = append(capabilities, c), append(added.Capabilities, c)
		}
	}
	mine, err := core.ParseThingModel(model)
	if err != nil {
		return nil, nil, added, err
	}
	theirs, err := core.ParseThingModel(kind.ThingModel)
	if err != nil {
		return nil, nil, added, err
	}
	for _, d := range theirs.Properties {
		i := slices.IndexFunc(mine.Properties, func(p core.Property) bool { return p.ID == d.ID })
		if i < 0 {
			mine.Properties, added.Properties = append(mine.Properties, d), append(added.Properties, d.ID)
			continue
		}
		p := &mine.Properties[i]
		if p.Type != d.Type {
			continue
		}
		if p.Read == nil && d.Read != nil {
			p.Read, added.Reads = d.Read, append(added.Reads, d.ID)
		}
		if p.Write == nil && d.Write != nil && p.Access == core.AccessReadWrite {
			p.Write, added.Writes = d.Write, append(added.Writes, d.ID)
		}
	}
	for _, d := range theirs.Services {
		if _, ok := mine.Service(d.ID); !ok {
			mine.Services, added.Services = append(mine.Services, d), append(added.Services, d.ID)
		}
	}
	if len(added.Properties)+len(added.Reads)+len(added.Writes)+len(added.Services) == 0 {
		return capabilities, model, added, nil
	}
	out, err := json.Marshal(mine)
	if err != nil {
		return nil, nil, added, err
	}
	if out, err = ParseModel(out); err != nil {
		return nil, nil, added, err
	}
	return capabilities, out, added, nil
}

// DefaultsFor is Defaults for a category that may be one of the tenant, which
// has nothing to add.
func (c Checker) DefaultsFor(ctx context.Context, categoryName string, capabilities []string,
	model json.RawMessage) ([]string, json.RawMessage, Added, error) {
	if _, registered := category.Lookup(categoryName); !registered {
		_, known, err := c.kindOf(ctx, categoryName)
		if err != nil {
			return nil, nil, Added{}, err
		}
		if known {
			return capabilities, model, Added{Capabilities: []string{}, Properties: []string{}, Reads: []string{},
				Writes: []string{}, Services: []string{}}, nil
		}
	}
	return Defaults(categoryName, capabilities, model)
}

// ApplyDefaults adds to a product what its category has and it has not. A
// product that does not exist is an ent.NotFoundError.
func (c Checker) ApplyDefaults(ctx context.Context, id uuid.UUID) (out *ent.Product, added Added, err error) {
	err = c.Store.WithTx(ctx, func(ctx context.Context, tx *ent.Client) error {
		// Written first, which locks the row, as Update does.
		if _, err := tx.Product.Update().Where(entproduct.ID(id)).Save(ctx); err != nil {
			return err
		}
		current, err := tx.Product.Query().Where(entproduct.ID(id)).Only(ctx)
		if err != nil {
			return err
		}
		capabilities, model, a, err := c.DefaultsFor(ctx, current.Category, current.Capabilities, current.ThingModel)
		if err != nil {
			return err
		}
		added, out = a, current
		if a.Empty() {
			return nil
		}
		if err := c.CheckModel(current, current.ProtocolConfig, model); err != nil {
			return err
		}
		u := tx.Product.UpdateOneID(id).SetCapabilities(capabilities)
		if model != nil {
			u.SetThingModel(model)
		}
		out, err = u.Save(ctx)
		return err
	})
	return out, added, err
}
