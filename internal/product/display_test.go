package product_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/schema"
	"github.com/hongheshan-svg/aiiot/internal/product"

	_ "github.com/hongheshan-svg/aiiot/internal/category/aitoy"
	_ "github.com/hongheshan-svg/aiiot/internal/category/industrial"
)

func displayModel(t *testing.T) core.ThingModel {
	t.Helper()
	m, err := core.ParseThingModel(json.RawMessage(`{"properties":[
		{"id":"battery","type":"int","access":"r"},
		{"id":"volume","type":"int","access":"rw","min":0,"max":100},
		{"id":"raw","type":"json","access":"r"},
		{"id":"note","type":"string","access":"r"}],
		"services":[{"id":"reboot"},{"id":"say","input_schema":{"type":"object","properties":{"text":{"type":"string"}}}},
		{"id":"secret","hidden":true}]}`))
	require.NoError(t, err)
	return m
}

func TestCheckDisplay(t *testing.T) {
	model := displayModel(t)
	yes := true
	title := category.Text{"en": "A"}
	require.NoError(t, product.CheckDisplay(model, category.Display{Module: "toy", Icon: "bear", AccentColor: "#00ffAA",
		Words: category.Words{Thing: category.Text{"en": "Toy", "zh-CN": "玩具"}}, Card: []string{"battery"},
		Sections:   []category.Section{{Title: title, Properties: []string{"volume"}, Services: []string{"say"}}},
		Properties: map[string]category.PropertyDisplay{"volume": {Confirm: &yes}},
		Services:   map[string]category.ServiceDisplay{"reboot": {Widget: category.WidgetButton, Confirm: &yes}}}, false))

	for field, d := range map[string]category.Display{
		"module":                     {Module: "Has Space"},
		"icon":                       {Icon: "../x"},
		"accent_color":               {AccentColor: "red"},
		"words.thing":                {Words: category.Words{Thing: category.Text{"zh_cn": "x"}}},
		"words.bind.en":              {Words: category.Words{Bind: category.Text{"en": " x "}}},
		"card":                       {Card: []string{"battery", "volume", "note", "raw"}},
		"card.0":                     {Card: []string{"nothing"}},
		"card.1":                     {Card: []string{"battery", "battery"}},
		"sections.0.title":           {Sections: []category.Section{{Properties: []string{"volume"}}}},
		"sections.0":                 {Sections: []category.Section{{Title: title}}},
		"sections.0.properties.0":    {Sections: []category.Section{{Title: title, Properties: []string{"nothing"}}}},
		"sections.0.services.0":      {Sections: []category.Section{{Title: title, Services: []string{"secret"}}}},
		"properties.nothing":         {Properties: map[string]category.PropertyDisplay{"nothing": {}}},
		"properties.battery.confirm": {Properties: map[string]category.PropertyDisplay{"battery": {Confirm: &yes}}},
		"services.secret":            {Services: map[string]category.ServiceDisplay{"secret": {}}},
		"services.reboot.widget":     {Services: map[string]category.ServiceDisplay{"reboot": {Widget: "slider"}}},
	} {
		err := product.CheckDisplay(model, d, false)
		var invalid *product.Invalid
		require.ErrorAs(t, err, &invalid, field)
		require.Equal(t, field, invalid.Field, "%v", err)
	}
}

// visible are the services without the hidden ones, as LookOf wants them.
func visible(model core.ThingModel) []core.ServiceSpec {
	var out []core.ServiceSpec
	for _, s := range model.Services {
		if !s.Hidden {
			out = append(out, s)
		}
	}
	return out
}

func TestLookWithoutSettings(t *testing.T) {
	model := displayModel(t)
	// A category nothing registered is shown as the generic one.
	p := &ent.Product{Category: "something_of_a_tenant"}
	look := product.LookOf(p, nil, model.Properties, visible(model), product.Reader{AcceptLanguage: "zh-CN"})
	require.Equal(t, "something_of_a_tenant", look.Module)
	require.Equal(t, "device", look.Icon)
	require.Equal(t, []string{"battery", "volume", "note"}, look.Card, "no json on a card")
	require.Len(t, look.Sections, 2, "no service is named")
	require.True(t, look.Sections[0].Trend)
	require.Equal(t, []string{"volume"}, look.Sections[1].Properties)
	english := product.LookOf(p, nil, nil, nil, product.Reader{AcceptLanguage: "fr"})
	require.NotEqual(t, english.Thing, look.Thing)
	require.NotContains(t, english.Thing, "display.")
	require.Empty(t, english.Card)
	require.Empty(t, english.Sections)

	widget, confirm := look.Service(model.Services[0])
	require.Equal(t, "button", widget)
	require.False(t, confirm)
	widget, _ = look.Service(model.Services[1])
	require.Equal(t, "form", widget)

	// Controls of industrial devices are asked about.
	volume, _ := model.Property("volume")
	battery, _ := model.Property("battery")
	meter := product.LookOf(&ent.Product{Category: "modbus_meter"}, nil, model.Properties, nil, product.Reader{})
	require.True(t, meter.Confirm(volume))
	require.False(t, meter.Confirm(battery))
}

func TestLookWithSettings(t *testing.T) {
	model := displayModel(t)
	no := false
	p := &ent.Product{Category: "modbus_meter",
		Presentation: map[string]schema.PropertyHint{"volume": {Key: true}},
		Display: category.Display{Module: "special",
			Words: category.Words{Thing: category.Text{"de": "Zähler", "zh-TW": "電表"}},
			// What is gone from the model, or what the device lacks, is left out.
			Sections: []category.Section{
				{Title: category.Text{"en": "Gone"}, Properties: []string{"gone"}},
				{Title: category.Text{"en": "Some"}, Properties: []string{"gone", "volume"}, Services: []string{"gone"}},
			},
			Properties: map[string]category.PropertyDisplay{"volume": {Confirm: &no}}}}
	word := func(accept string, locales ...string) string {
		return product.LookOf(p, nil, nil, nil, product.Reader{AcceptLanguage: accept, Locales: locales}).Thing
	}
	require.Equal(t, "Zähler", word("de-AT"))
	require.Equal(t, "電表", word("zh-CN"), "the same primary language")
	require.Equal(t, "電表", word("fr", "zh-TW"))
	require.Equal(t, "Zähler", word("fr"), "the first tag, without English")

	look := product.LookOf(p, nil, model.Properties, visible(model), product.Reader{})
	require.Equal(t, "special", look.Module)
	require.Equal(t, []string{"volume"}, look.Card, "from the presentation")
	require.Len(t, look.Sections, 1)
	require.Equal(t, []string{"volume"}, look.Sections[0].Properties)
	require.Empty(t, look.Sections[0].Services)
	volume, _ := model.Property("volume")
	require.False(t, look.Confirm(volume))

	p.Display.Card = []string{}
	require.Empty(t, product.LookOf(p, nil, model.Properties, nil, product.Reader{}).Card)
}

func TestNames(t *testing.T) {
	model := displayModel(t)
	p := &ent.Product{Category: "ai_toy", Display: category.Display{Services: map[string]category.ServiceDisplay{
		"self.dance": {Name: category.Text{"en": "Dance", "zh-CN": "跳舞"}}}}}
	look := func(lang string) product.Look {
		return product.LookOf(p, nil, nil, nil, product.Reader{AcceptLanguage: lang})
	}
	volume, _ := model.Property("volume")
	require.Equal(t, "Volume", look("en").Property(volume).Name)
	require.Equal(t, "音量", look("zh-CN").Property(volume).Name)
	volume.Name = "Loudness" // the vendor's own word wins
	require.Equal(t, "Loudness", look("zh-CN").Property(volume).Name)

	tool := core.ServiceSpec{ID: "self.audio_speaker.set_volume", Source: core.SourceMCP, Description: "Set the volume.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"volume":{"type":"integer"}}}`)}
	label := look("zh-CN").Label(tool)
	require.True(t, label.Named)
	require.Equal(t, "设置音量", label.Name)
	require.NotEqual(t, tool.Description, label.Description)
	require.Equal(t, "音量", label.Arguments["volume"])
	require.Equal(t, "跳舞", look("zh-CN").Label(core.ServiceSpec{ID: "self.dance"}).Name)
	unnamed := look("zh-CN").Label(core.ServiceSpec{ID: "self.chassis.go_forward", Description: "Go.", Source: core.SourceMCP})
	require.False(t, unnamed.Named)
	require.Equal(t, "self.chassis.go_forward", unnamed.Name)
	require.Equal(t, "Go.", unnamed.Description)

	// Only a product whose devices report tools can name what it does not declare.
	require.Error(t, product.CheckDisplay(model, p.Display, false))
	require.NoError(t, product.CheckDisplay(model, p.Display, true))
}

func TestLookOfTenantCategory(t *testing.T) {
	own := &ent.CustomCategory{Key: "pumps", Names: map[string]string{"en": "Pump", "zh-CN": "水泵"},
		Icon: "pump", Color: "#112233"}
	p := &ent.Product{Category: "pumps"}
	look := product.LookOf(p, own, nil, nil, product.Reader{AcceptLanguage: "zh-CN"})
	require.Equal(t, []string{"pumps", "pump", "#112233", "水泵", "添加水泵", "移除水泵"},
		[]string{look.Module, look.Icon, look.AccentColor, look.Thing, look.Bind, look.Unbind})
	require.Equal(t, "Add Pump", product.LookOf(p, own, nil, nil, product.Reader{AcceptLanguage: "en"}).Bind)

	// The product's own settings win, and a category without an icon has the
	// generic one.
	own.Icon, own.Color = "", ""
	p.Display = category.Display{Words: category.Words{Thing: category.Text{"en": "Booster"}}}
	look = product.LookOf(p, own, nil, nil, product.Reader{AcceptLanguage: "en"})
	require.Equal(t, "Booster", look.Thing)
	require.Equal(t, "device", look.Icon)
	require.Empty(t, look.AccentColor)
}
