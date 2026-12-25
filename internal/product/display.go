package product

// How the app shows a product: the settings stored on it, and what the app is
// given once the defaults of the category and of the thing model have filled in
// what the settings leave open.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

// The bounds of display settings.
const (
	MaxCardProperties = 3
	maxSections       = 16
	maxSectionItems   = 64
	maxLanguages      = 32
	maxWords          = 64
	maxDescription    = 256
	maxHints          = 128
	maxID             = 128
)

var (
	displayName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}$`)
	accentColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// CheckDisplay checks display settings against a thing model. A refusal is an
// *Invalid whose field is inside the settings. With discovers, for a product
// whose devices report services of their own, a service that the model does
// not declare may be named.
func CheckDisplay(model core.ThingModel, d category.Display, discovers bool) error {
	no := func(field, reason, format string, a ...any) error {
		return invalid(field, reason, fmt.Errorf(format, a...))
	}
	for _, f := range []struct{ name, v string }{{"module", d.Module}, {"icon", d.Icon}} {
		if f.v != "" && !displayName.MatchString(f.v) {
			return no(f.name, InvalidFormat, "%s is up to 64 lower-case letters, digits, '.', '_' and '-'", f.name)
		}
	}
	if d.AccentColor != "" && !accentColor.MatchString(d.AccentColor) {
		return no("accent_color", InvalidFormat, "the accent colour is #RRGGBB")
	}
	textUpTo := func(field string, t category.Text, longest int) error {
		if len(t) > maxLanguages {
			return no(field, TooLong, "a text is in at most %d languages", maxLanguages)
		}
		for _, tag := range slices.Sorted(maps.Keys(t)) {
			if core.ParseLanguage(tag) != tag {
				return no(field, InvalidFormat, "%q is not a BCP 47 language tag in its canonical form", tag)
			}
			v := t[tag]
			switch {
			case v == "" || v != strings.TrimSpace(v) || !utf8.ValidString(v) || strings.ContainsFunc(v, unicode.IsControl):
				return no(field+"."+tag, InvalidFormat, "a text is not empty, without control characters or space around it")
			case utf8.RuneCountInString(v) > longest:
				return no(field+"."+tag, TooLong, "a text is at most %d characters", longest)
			}
		}
		return nil
	}
	text := func(field string, t category.Text) error { return textUpTo(field, t, maxWords) }
	// texts checks the names of several things, by their ids.
	texts := func(field string, m map[string]category.Text) error {
		if len(m) > maxHints {
			return no(field, TooLong, "at most %d are allowed", maxHints)
		}
		for _, id := range slices.Sorted(maps.Keys(m)) {
			if id == "" || len(id) > maxID {
				return no(field, InvalidFormat, "%q is not an id", id)
			}
			if err := text(field+"."+id, m[id]); err != nil {
				return err
			}
		}
		return nil
	}
	for _, w := range []struct {
		name string
		t    category.Text
	}{{"words.thing", d.Words.Thing}, {"words.bind", d.Words.Bind}, {"words.unbind", d.Words.Unbind}} {
		if err := text(w.name, w.t); err != nil {
			return err
		}
	}
	// ids checks a list of references.
	ids := func(field string, list []string, limit int, check func(field, id string) error) error {
		if len(list) > limit {
			return no(field, TooLong, "at most %d are allowed", limit)
		}
		seen := map[string]bool{}
		for i, id := range list {
			at := fmt.Sprintf("%s.%d", field, i)
			if seen[id] {
				return no(at, NotAllowed, "%q is listed twice", id)
			}
			seen[id] = true
			if err := check(at, id); err != nil {
				return err
			}
		}
		return nil
	}
	property := func(field, id string) error {
		if _, ok := model.Property(id); !ok {
			return no(field, "unknown", "the thing model has no property %q", id)
		}
		return nil
	}
	service := func(field, id string) error {
		s, ok := model.Service(id)
		switch {
		case !ok && discovers && id != "" && len(id) <= maxID:
			return nil
		case !ok:
			return no(field, "unknown", "the thing model has no service %q", id)
		case s.Hidden:
			return no(field, NotAllowed, "service %q is hidden from users", id)
		}
		return nil
	}
	err := ids("card", d.Card, MaxCardProperties, func(field, id string) error {
		if err := property(field, id); err != nil {
			return err
		}
		if p, _ := model.Property(id); p.Type == core.TypeJSON {
			return no(field, NotAllowed, "a card cannot show the json property %q", id)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(d.Sections) > maxSections {
		return no("sections", TooLong, "at most %d sections are allowed", maxSections)
	}
	for i, s := range d.Sections {
		at := fmt.Sprintf("sections.%d", i)
		if len(s.Title) == 0 {
			return no(at+".title", Required, "a section needs a title")
		}
		if err := text(at+".title", s.Title); err != nil {
			return err
		}
		if len(s.Properties)+len(s.Services) == 0 {
			return no(at, Required, "a section needs a property or a service")
		}
		if err := ids(at+".properties", s.Properties, maxSectionItems, property); err != nil {
			return err
		}
		if err := ids(at+".services", s.Services, maxSectionItems, service); err != nil {
			return err
		}
	}
	if len(d.Properties) > maxHints {
		return no("properties", TooLong, "at most %d are allowed", maxHints)
	}
	if len(d.Services) > maxHints {
		return no("services", TooLong, "at most %d are allowed", maxHints)
	}
	for _, id := range slices.Sorted(maps.Keys(d.Properties)) {
		at, h := "properties."+id, d.Properties[id]
		if err := property(at, id); err != nil {
			return err
		}
		p, _ := model.Property(id)
		if h.Confirm != nil && p.Access != core.AccessReadWrite {
			return no(at+".confirm", NotAllowed, "property %q is not written", id)
		}
		if err := text(at+".name", h.Name); err != nil {
			return err
		}
		for _, v := range slices.Sorted(maps.Keys(h.Options)) {
			if !slices.ContainsFunc(p.Options, func(o core.Option) bool { return o.Value == v }) {
				return no(at+".options."+v, "unknown", "property %q has no value %q", id, v)
			}
		}
		if err := texts(at+".options", h.Options); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(d.Services)) {
		at, h := "services."+id, d.Services[id]
		if err := service(at, id); err != nil {
			return err
		}
		if h.Widget != "" && h.Widget != category.WidgetButton && h.Widget != category.WidgetForm {
			return no(at+".widget", NotAllowed, "the widget of a service is button or form")
		}
		if err := text(at+".name", h.Name); err != nil {
			return err
		}
		if err := textUpTo(at+".description", h.Description, maxDescription); err != nil {
			return err
		}
		// What a service without a schema takes is not known.
		if spec, ok := model.Service(id); ok && len(spec.InputSchema) > 0 {
			known := arguments(spec.InputSchema)
			for _, name := range slices.Sorted(maps.Keys(h.Arguments)) {
				if _, ok := known[name]; !ok {
					return no(at+".arguments."+name, "unknown", "service %q has no argument %q", id, name)
				}
			}
		}
		if err := texts(at+".arguments", h.Arguments); err != nil {
			return err
		}
	}
	return nil
}

// arguments are the arguments of an input schema, by name.
func arguments(schema json.RawMessage) map[string]json.RawMessage {
	var s struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if json.Unmarshal(schema, &s) != nil {
		return nil
	}
	return s.Properties
}

// SetDisplay checks display settings against the thing model of the product
// and replaces the stored ones. A product that does not exist is an
// ent.NotFoundError.
func (c Checker) SetDisplay(ctx context.Context, id uuid.UUID, d category.Display) (out *ent.Product, err error) {
	err = c.Store.WithTx(ctx, func(ctx context.Context, tx *ent.Client) error {
		// Written first, which locks the row, as Update does.
		if _, err := tx.Product.Update().Where(entproduct.ID(id)).Save(ctx); err != nil {
			return err
		}
		current, err := tx.Product.Query().Where(entproduct.ID(id)).Only(ctx)
		if err != nil {
			return err
		}
		model, err := core.ParseThingModel(current.ThingModel)
		if err != nil {
			return err
		}
		if err := CheckDisplay(model, d, slices.Contains(current.Capabilities, core.SourceMCP)); err != nil {
			return err
		}
		out, err = tx.Product.UpdateOneID(id).SetDisplay(d).Save(ctx)
		return err
	})
	return out, err
}

// displayDefaults is what the category of a product says about showing it. A
// category that is not registered in code says what the generic one does, with
// the icon and colour of the tenant's own category when it is one.
func displayDefaults(name string, own *ent.CustomCategory) category.DisplayDefaults {
	kind, ok := category.Lookup(name)
	generic, _ := category.Lookup(category.Generic)
	if !ok {
		kind = generic
		if own != nil {
			kind.Display.Icon, kind.Display.AccentColor = own.Icon, own.Color
		}
	}
	d := kind.Display
	if d.Icon == "" {
		d.Icon = generic.Display.Icon
	}
	if d.Words == "" {
		d.Words = generic.Display.Words
	}
	return d
}

// Reader says in which language somebody reads.
type Reader struct {
	// AcceptLanguage is the header of the request, and Locales what to try
	// after it, best first.
	AcceptLanguage string
	Locales        []string
}

// tags are the languages to try, best first. English follows what the reader
// asks for.
func (r Reader) tags() []string {
	out := catalog.Preferences(r.AcceptLanguage)
	for _, l := range r.Locales {
		out = append(out, catalog.Truncations(l)...)
	}
	return append(out, "en")
}

// pick chooses one language of a text: for each tag of the reader the text in
// that tag, else one of the same primary language; failing all, the first tag
// of the text in alphabetical order.
func pick(t category.Text, tags []string) string {
	keys := slices.Sorted(maps.Keys(t))
	primary := func(tag string) string { p, _, _ := strings.Cut(tag, "-"); return p }
	for _, want := range tags {
		if v, ok := t[want]; ok {
			return v
		}
		for _, k := range keys {
			if primary(k) == primary(want) {
				return t[k]
			}
		}
	}
	if len(keys) == 0 {
		return ""
	}
	return t[keys[0]]
}

// Look is how a product, or one device of it, is shown to one reader.
type Look struct {
	Module, Icon string
	// AccentColor is empty for the colour of the brand.
	AccentColor         string
	Thing, Bind, Unbind string
	// Card are ids of properties.
	Card     []string
	Sections []LookSection
	// confirm and widgets are by id.
	properties map[string]category.PropertyDisplay
	services   map[string]category.ServiceDisplay
	controls   bool
	// What names are chosen by.
	tags        []string
	lang, names string
}

// LookSection is a section of the device page.
type LookSection struct {
	Title                string
	Properties, Services []string
	Trend                bool
}

// Confirm reports whether the app asks before it writes a property.
func (l Look) Confirm(p core.Property) bool {
	if p.Access != core.AccessReadWrite {
		return false
	}
	if h := l.properties[p.ID].Confirm; h != nil {
		return *h
	}
	return l.controls
}

// Service is the widget of a service and whether the app asks before it calls
// it.
func (l Look) Service(s core.ServiceSpec) (widget string, confirm bool) {
	h := l.services[s.ID]
	widget, confirm = h.Widget, l.controls
	if h.Confirm != nil {
		confirm = *h.Confirm
	}
	if widget == "" {
		widget = category.WidgetButton
		if len(arguments(s.InputSchema)) > 0 {
			widget = category.WidgetForm
		}
	}
	return widget, confirm
}

// label chooses a text: the operator's per language, else the plain one the
// model has, else that of the category. ok is false when there is none.
func (l Look) label(set category.Text, plain, id, key string) (string, bool) {
	switch {
	case len(set) > 0:
		return pick(set, l.tags), true
	case plain != "" && plain != id:
		return plain, true
	case l.names != "" && catalog.Has(l.lang, l.names+"."+key):
		return catalog.Text(l.lang, l.names+"."+key), true
	}
	return id, false
}

// Property is a property with its name and those of its values in the language
// of the reader.
func (l Look) Property(p core.Property) core.Property {
	h := l.properties[p.ID]
	p.Name, _ = l.label(h.Name, p.Name, p.ID, "property."+p.ID)
	p.Options = slices.Clone(p.Options)
	for i, o := range p.Options {
		p.Options[i].Name, _ = l.label(h.Options[o.Value], o.Name, o.Value, "option."+p.ID+"."+o.Value)
	}
	return p
}

// ServiceLabel is how a service is named for the reader.
type ServiceLabel struct {
	Name, Description string
	// Named is false when nobody named the service: Name is then its id.
	Named bool
	// Arguments are the titles of the arguments that have one.
	Arguments map[string]string
}

// Label names a service.
func (l Look) Label(s core.ServiceSpec) ServiceLabel {
	h := l.services[s.ID]
	out := ServiceLabel{Arguments: map[string]string{}}
	out.Name, out.Named = l.label(h.Name, s.Name, s.ID, "service."+s.ID+".name")
	switch key := l.names + ".service." + s.ID + ".description"; {
	case len(h.Description) > 0:
		out.Description = pick(h.Description, l.tags)
	// What a device says about its tool gives way to the category's words.
	case (s.Source == core.SourceMCP || s.Description == "") && l.names != "" && catalog.Has(l.lang, key):
		out.Description = catalog.Text(l.lang, key)
	default:
		out.Description = s.Description
	}
	for name := range arguments(s.InputSchema) {
		if title, ok := l.label(h.Arguments[name], "", name, "argument."+name); ok {
			out.Arguments[name] = title
		}
	}
	return out
}

// LookOf says how to show a device whose users have these properties and
// services; hidden services must have been taken out. What the settings of the
// product name and is not among them is left out. own is the tenant's category
// of the product, nil for a registered one.
func LookOf(p *ent.Product, own *ent.CustomCategory, properties []core.Property, services []core.ServiceSpec,
	reader Reader) Look {
	d, kind, tags := p.Display, displayDefaults(p.Category, own), reader.tags()
	lang := catalog.Match(reader.AcceptLanguage, append(slices.Clone(reader.Locales), "en")...)
	word := func(t category.Text, name string) string {
		if len(t) > 0 {
			return pick(t, tags)
		}
		// What the tenant calls the category is what the thing is called.
		if own != nil && len(own.Names) > 0 {
			called := pick(own.Names, tags)
			if name == "thing" {
				return called
			}
			return catalog.Text(lang, "display.named."+name, called)
		}
		return catalog.Text(lang, kind.Words+"."+name)
	}
	out := Look{Module: d.Module, Icon: d.Icon, AccentColor: d.AccentColor,
		Thing: word(d.Words.Thing, "thing"), Bind: word(d.Words.Bind, "bind"), Unbind: word(d.Words.Unbind, "unbind"),
		properties: d.Properties, services: d.Services, controls: kind.ConfirmControls,
		tags: tags, lang: lang, names: kind.Names}
	if out.Module == "" {
		out.Module = p.Category
	}
	if out.Icon == "" {
		out.Icon = kind.Icon
	}
	if out.AccentColor == "" {
		out.AccentColor = kind.AccentColor
	}

	have := map[string]core.Property{}
	for _, p := range properties {
		have[p.ID] = p
	}
	callable := map[string]bool{}
	for _, s := range services {
		callable[s.ID] = true
	}
	known := func(list []string, ok func(string) bool) []string {
		out := []string{}
		for _, id := range list {
			if ok(id) {
				out = append(out, id)
			}
		}
		return out
	}
	shown := func(id string) bool { _, ok := have[id]; return ok }
	onCard := func(id string) bool { p, ok := have[id]; return ok && p.Type != core.TypeJSON }

	out.Card = cardOf(p, kind, properties, onCard)

	if d.Sections != nil {
		for _, s := range d.Sections {
			v := LookSection{Title: pick(s.Title, tags), Properties: known(s.Properties, shown),
				Services: known(s.Services, func(id string) bool { return callable[id] }), Trend: s.Trend}
			if len(v.Properties)+len(v.Services) > 0 {
				out.Sections = append(out.Sections, v)
			}
		}
		return out
	}
	status := LookSection{Title: catalog.Text(lang, "display.section.status")}
	controls := LookSection{Title: catalog.Text(lang, "display.section.controls")}
	actions := LookSection{Title: catalog.Text(lang, "display.section.actions")}
	for _, p := range properties {
		if p.Access == core.AccessReadWrite {
			controls.Properties = append(controls.Properties, p.ID)
			continue
		}
		status.Properties = append(status.Properties, p.ID)
		status.Trend = status.Trend || p.Type == core.TypeInt || p.Type == core.TypeFloat || p.Type == core.TypeBool
	}
	// A service nobody named stays off the page that the server makes up.
	for _, s := range services {
		if out.Label(s).Named {
			actions.Services = append(actions.Services, s.ID)
		}
	}
	for _, s := range []LookSection{status, controls, actions} {
		if len(s.Properties)+len(s.Services) > 0 {
			out.Sections = append(out.Sections, s)
		}
	}
	return out
}

// cardOf chooses the properties of the home card: those the settings name, else
// those the presentation lists or marks as key figures, else those of the
// category, else the first of the model.
func cardOf(p *ent.Product, kind category.DisplayDefaults, properties []core.Property, ok func(string) bool) []string {
	take := func(out []string, id string) []string {
		if len(out) < MaxCardProperties && ok(id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
		return out
	}
	out := []string{}
	if p.Display.Card != nil {
		for _, id := range p.Display.Card {
			out = take(out, id)
		}
		return out
	}
	for _, pr := range properties {
		if p.Presentation[pr.ID].List {
			out = take(out, pr.ID)
		}
	}
	for _, pr := range properties {
		if p.Presentation[pr.ID].Key {
			out = take(out, pr.ID)
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, id := range kind.Card {
		out = take(out, id)
	}
	if len(out) > 0 {
		return out
	}
	for _, pr := range properties {
		out = take(out, pr.ID)
	}
	return out
}
