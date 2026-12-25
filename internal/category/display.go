package category

import "slices"

// Display is how the app shows a product: what an operator stores on the
// product. Every member is optional; what is left out is taken from the
// category and then derived from the thing model (see package product).
type Display struct {
	// Module names the module of the app that draws the product. An app that
	// does not know it falls back to its generic pages.
	Module string `json:"module,omitempty"`
	Icon   string `json:"icon,omitempty"`
	// AccentColor is #RRGGBB.
	AccentColor string `json:"accent_color,omitempty"`
	Words       Words  `json:"words,omitzero"`
	// Card are the properties on the home card. Nil leaves them to the
	// server; an empty list shows none.
	Card []string `json:"card,omitzero"`
	// Sections are the parts of the device page, in order. Nil leaves them to
	// the server.
	Sections []Section `json:"sections,omitzero"`
	// Properties and Services are hints by id. The widget of a property is
	// the one of the product's presentation.
	Properties map[string]PropertyDisplay `json:"properties,omitempty"`
	Services   map[string]ServiceDisplay  `json:"services,omitempty"`
}

// Text is one text in several languages, by BCP 47 tag.
type Text map[string]string

// Words are what the app calls the thing and what it does with it.
type Words struct {
	Thing  Text `json:"thing,omitempty"`
	Bind   Text `json:"bind,omitempty"`
	Unbind Text `json:"unbind,omitempty"`
}

// Section is one part of the device page.
type Section struct {
	Title      Text     `json:"title"`
	Properties []string `json:"properties,omitempty"`
	Services   []string `json:"services,omitempty"`
	// Trend offers the history of the numeric and boolean properties.
	Trend bool `json:"trend,omitempty"`
}

// PropertyDisplay is a hint about one property.
type PropertyDisplay struct {
	// Confirm makes the app ask before it writes the property; nil leaves it
	// to the category.
	Confirm *bool `json:"confirm,omitempty"`
	// Name labels the property, and Options its values, by value.
	Name    Text            `json:"name,omitempty"`
	Options map[string]Text `json:"options,omitempty"`
}

// The widgets of a service.
const (
	WidgetButton = "button"
	WidgetForm   = "form"
)

// ServiceDisplay is a hint about one service.
type ServiceDisplay struct {
	// Widget is WidgetButton, WidgetForm or empty.
	Widget  string `json:"widget,omitempty"`
	Confirm *bool  `json:"confirm,omitempty"`
	// Name and Description label the service, and Arguments its arguments, by
	// name.
	Name        Text            `json:"name,omitempty"`
	Description Text            `json:"description,omitempty"`
	Arguments   map[string]Text `json:"arguments,omitempty"`
}

// DisplayDefaults is how the products of a category are shown unless they say
// otherwise. Unlike the other defaults of a category it is not copied into the
// product: it applies when the product is read, so that its texts follow the
// language of the reader and reach products that exist already.
type DisplayDefaults struct {
	Icon, AccentColor string
	// Words is the prefix of the keys of the message catalogue with the words:
	// <prefix>.thing, <prefix>.bind and <prefix>.unbind.
	Words string
	// Names is the prefix of the keys with the names of what the kind of
	// hardware declares or reports: <prefix>.property.<id>,
	// <prefix>.service.<id>.name and .description, and <prefix>.argument.<name>.
	Names string
	// Card are properties of the category's kind of hardware for the home
	// card; those a product does not have are left out.
	Card []string
	// ConfirmControls makes the app ask before every write and call.
	ConfirmControls bool
}

func (d DisplayDefaults) clone() DisplayDefaults {
	d.Card = slices.Clone(d.Card)
	return d
}
