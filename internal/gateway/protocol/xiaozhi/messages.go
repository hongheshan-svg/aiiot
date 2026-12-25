package xiaozhi

import (
	"context"
	"strings"

	"golang.org/x/text/language"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/brand"
)

// activationTexts is the catalog of what the firmware shows with an activation
// code, for tenants whose brand has no text of its own.
var activationTexts = map[string]string{
	"en":      "Enter this code in the app to add your device",
	"zh":      "请在 App 中输入激活码绑定设备",
	"zh-Hant": "請在 App 中輸入啟用碼綁定裝置",
}

// chain returns a tag and its parents, such as en-GB, en-001, en.
func chain(tag string) []string {
	t, err := language.Parse(tag)
	if err != nil {
		return nil
	}
	var out []string
	for ; t != language.Und; t = t.Parent() {
		out = append(out, t.String())
	}
	// Parent can jump over the plain language, as from zh-Hant.
	if base, c := language.Make(tag).Base(); c != language.No {
		out = append(out, base.String())
	}
	return out
}

// activationMessage picks the text for a device language: the brand's for the
// language or a parent of it, else the brand's default, else the catalog. The
// brand is the one of the host, or else the only one of the tenant.
func (a *adapter) activationMessage(ctx context.Context, t target, lang string) string {
	b := t.brand
	if b == nil {
		brands, err := a.store.Client(ctx).Brand.Query().Order(ent.Asc(brand.FieldID)).Limit(2).All(ctx)
		if err != nil {
			a.log.Warn("could not read the brand", "error", err)
		} else if len(brands) == 1 {
			b = brands[0]
		}
	}
	tags := chain(lang)
	if b != nil {
		for _, tag := range tags {
			if tag == b.DefaultLocale && b.ActivationMessage != "" {
				return b.ActivationMessage
			}
			if m := b.Localized[tag].ActivationMessage; m != "" {
				return m
			}
		}
		if strings.TrimSpace(b.ActivationMessage) != "" {
			return b.ActivationMessage
		}
	}
	for _, tag := range tags {
		if m := activationTexts[tag]; m != "" {
			return m
		}
	}
	return activationTexts["en"]
}
