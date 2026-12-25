package schema

import (
	"fmt"
	"regexp"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// CustomCategory is a category of products that a tenant has defined beside
// those registered in package category. It has no defaults for new products:
// it names, and decorates, what the tenant sorts its products by. A category
// that products use cannot be deleted, which the database does not check since
// built-in categories have no rows.
type CustomCategory struct{ ent.Schema }

func (CustomCategory) Mixin() []ent.Mixin { return scoped() }

func (CustomCategory) Fields() []ent.Field {
	return []ent.Field{
		field.String("key").Immutable().Validate(categoryName).
			Comment("What Product.category holds."),
		field.JSON("names", map[string]string{}).
			Comment("Display names by BCP 47 language tag."),
		field.String("icon").Default("").Validate(optional(iconName)),
		field.String("color").Default("").Validate(optional(hexColor)),
	}
}

func (CustomCategory) Indexes() []ent.Index {
	return []ent.Index{index.Fields(tenantColumn, "key").Unique()}
}

var (
	hexColorRE = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	iconNameRE = regexp.MustCompile(`^[a-z0-9]+([_-][a-z0-9]+)*$`)
)

func hexColor(s string) error {
	if !hexColorRE.MatchString(s) {
		return fmt.Errorf("%q is not a colour as #RRGGBB", s)
	}
	return nil
}

func iconName(s string) error {
	if len(s) > 64 || !iconNameRE.MatchString(s) {
		return fmt.Errorf("%q is not an icon name of at most 64 characters", s)
	}
	return nil
}
