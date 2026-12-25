package product

// The categories a tenant has defined beside those registered in package
// category. Such a category has no defaults: a product of it names its protocol
// and starts without capabilities and without a thing model.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/customcategory"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

const (
	// MaxCategories bounds the categories of a tenant, which are listed whole
	// in the catalogue.
	MaxCategories = 100
	// MaxCategoryNames bounds the languages a category is named in.
	MaxCategoryNames = 20
)

// The refusals of the operations on categories.
var (
	ErrUnknownCategory   = errors.New("product: no such category")
	ErrCategoryTaken     = errors.New("product: a category has this key")
	ErrCategoryInUse     = errors.New("product: products are of this category")
	ErrTooManyCategories = errors.New("product: the tenant has as many categories as it can")
)

// CategorySpec is a category of a tenant.
type CategorySpec struct {
	Key string
	// Names are the display names by BCP 47 language tag.
	Names map[string]string
	// Icon is the name of an icon of the client's set, Color is #RRGGBB; both
	// may be empty.
	Icon, Color string
}

// CategoryChange is what can be changed about a category; nil leaves it.
type CategoryChange struct {
	Names       map[string]string
	Icon, Color *string
}

func checkNames(names map[string]string) error {
	if len(names) == 0 {
		return invalid("names", Required, errors.New("a category needs a name"))
	}
	if len(names) > MaxCategoryNames {
		return invalid("names", TooLong, fmt.Errorf("at most %d languages", MaxCategoryNames))
	}
	for _, tag := range slices.Sorted(maps.Keys(names)) {
		if tag == "" || core.ParseLanguage(tag) != tag {
			return invalid("names", InvalidFormat, fmt.Errorf("%q is not a canonical BCP 47 language tag", tag))
		}
		if n := names[tag]; n == "" || !device.ValidName(n) {
			return invalid("names."+tag, InvalidFormat, fmt.Errorf("a name is 1 to %d characters", device.MaxName))
		}
	}
	return nil
}

// storedValue turns what the schema refuses about one field into an Invalid.
func storedValue(err error) error {
	if v, ok := errors.AsType[*ent.ValidationError](err); ok {
		return invalid(v.Name, InvalidFormat, errors.New("the value is not of the expected form"))
	}
	return err
}

// DisplayName is the name of a category in the first of the languages it is
// named in, each also in its shorter forms, else the first by tag.
func DisplayName(names map[string]string, languages ...string) string {
	for _, l := range languages {
		for _, t := range catalog.Truncations(l) {
			if n := names[t]; n != "" {
				return n
			}
			// "zh" also finds "zh-CN".
			for _, tag := range slices.Sorted(maps.Keys(names)) {
				if slices.Contains(catalog.Truncations(tag), t) {
					return names[tag]
				}
			}
		}
	}
	for _, tag := range slices.Sorted(maps.Keys(names)) {
		return names[tag]
	}
	return ""
}

// CustomCategories are all categories of the tenant, by key.
func (c Checker) CustomCategories(ctx context.Context) ([]*ent.CustomCategory, error) {
	return c.Store.Client(ctx).CustomCategory.Query().Order(customcategory.ByKey()).Limit(MaxCategories).All(ctx)
}

// CreateCategory adds a category. The key of a registered one is taken.
func (c Checker) CreateCategory(ctx context.Context, in CategorySpec) (out *ent.CustomCategory, err error) {
	if _, ok := category.Lookup(in.Key); ok {
		return nil, ErrCategoryTaken
	}
	if err := checkNames(in.Names); err != nil {
		return nil, err
	}
	err = c.Store.WithTx(ctx, func(ctx context.Context, tx *ent.Client) error {
		n, err := tx.CustomCategory.Query().Count(ctx)
		if err != nil {
			return err
		}
		if n >= MaxCategories {
			return ErrTooManyCategories
		}
		out, err = tx.CustomCategory.Create().SetKey(in.Key).SetNames(in.Names).SetIcon(in.Icon).SetColor(in.Color).Save(ctx)
		return err
	})
	if store.IsDuplicate(err) {
		return nil, ErrCategoryTaken
	}
	return out, storedValue(err)
}

// UpdateCategory changes a category; its key is fixed.
func (c Checker) UpdateCategory(ctx context.Context, id uuid.UUID, in CategoryChange) (*ent.CustomCategory, error) {
	if in.Names != nil {
		if err := checkNames(in.Names); err != nil {
			return nil, err
		}
	}
	u := c.Store.Client(ctx).CustomCategory.UpdateOneID(id).SetNillableIcon(in.Icon).SetNillableColor(in.Color)
	if in.Names != nil {
		u.SetNames(in.Names)
	}
	out, err := u.Save(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrUnknownCategory
	}
	return out, storedValue(err)
}

// DeleteCategory removes a category that no product is of.
func (c Checker) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	return c.Store.WithTx(ctx, func(ctx context.Context, tx *ent.Client) error {
		row, err := tx.CustomCategory.Query().Where(customcategory.ID(id)).Only(ctx)
		if ent.IsNotFound(err) {
			return ErrUnknownCategory
		}
		if err != nil {
			return err
		}
		// Deleted first, which waits for whoever is creating a product of it
		// (see claimCategory).
		n, err := tx.CustomCategory.Delete().Where(customcategory.ID(id)).Exec(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrUnknownCategory
		}
		used, err := tx.Product.Query().Where(entproduct.Category(row.Key)).Exist(ctx)
		if err != nil {
			return err
		}
		if used {
			return ErrCategoryInUse
		}
		return nil
	})
}

// kindOf is the category of a name: a registered one, or one of the tenant,
// which has no defaults.
func (c Checker) kindOf(ctx context.Context, name string) (kind category.Category, known bool, err error) {
	if kind, ok := category.Lookup(name); ok {
		return kind, true, nil
	}
	known, err = c.Store.Client(ctx).CustomCategory.Query().Where(customcategory.Key(name)).Exist(ctx)
	if err != nil {
		return category.Category{}, false, fmt.Errorf("product: find the category: %w", err)
	}
	return category.Category{Name: name, Provisioning: category.ProvisioningActivationCode}, known, nil
}

// claimCategory holds a category of the tenant until the transaction ends, so
// that it is not deleted while a product of it is being stored.
func claimCategory(ctx context.Context, tx *ent.Client, name string) error {
	if _, ok := category.Lookup(name); ok {
		return nil
	}
	n, err := tx.CustomCategory.Update().Where(customcategory.Key(name)).Save(ctx)
	if err == nil && n == 0 {
		err = invalid("category", NotAllowed, fmt.Errorf("unknown category %q", name))
	}
	return err
}
