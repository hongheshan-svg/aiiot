package store_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestLocaleFields(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		c := s.Client(ctx)
		id := c.Tenant.Query().OnlyIDX(ctx)
		tn := c.Tenant.GetX(ctx, id)
		require.Equal(t, "Asia/Shanghai", tn.Timezone)
		require.Equal(t, "zh-CN", tn.DefaultLocale)
		free := bypass(t)
		tn = s.Client(free).Tenant.UpdateOneID(id).SetTimezone("Europe/Berlin").SetDefaultLocale("en-US").SaveX(free)
		require.Equal(t, "Europe/Berlin", tn.Timezone)

		b := c.Brand.Create().SetAppKey("a").SetName("A").SaveX(ctx)
		b = c.Brand.GetX(ctx, b.ID)
		require.Equal(t, "zh-CN", b.DefaultLocale)
		require.Equal(t, []string{"zh-CN"}, b.SupportedLocales)
		require.Equal(t, []string{"+86"}, b.PhoneCountryCodes)
		require.Equal(t, []string{"sms", "email"}, b.LoginMethods)
		require.Empty(t, b.Localized)
		require.Empty(t, b.Regions)

		texts := map[string]core.BrandText{"en-US": {Name: "Toy", PrivacyURL: "https://example.com/p"}}
		regions := []core.Region{{Code: "eu", Name: "Europe", APIBaseURL: "https://eu.example.com"}}
		b.Update().SetSupportedLocales([]string{"zh-CN", "en-US"}).SetLocalized(texts).SetRegions(regions).
			SetPhoneCountryCodes([]string{}).SetLoginMethods([]string{"email"}).ExecX(ctx)
		b = c.Brand.GetX(ctx, b.ID)
		require.Equal(t, texts, b.Localized)
		require.Equal(t, regions, b.Regions)
		require.Empty(t, b.PhoneCountryCodes)

		u := c.EndUser.Create().SetPhone("1").SaveX(ctx)
		require.Empty(t, u.Locale)
		require.Empty(t, u.Country)
		u.Update().SetLocale("en-GB").SetCountry("GB").ExecX(ctx)
		u = c.EndUser.GetX(ctx, u.ID)
		require.Equal(t, []string{"en-GB", "GB"}, []string{u.Locale, u.Country})

		p := newProduct(c).SetProtocol("new-adapter.v2").SaveX(ctx)
		require.Equal(t, "new-adapter.v2", c.Product.GetX(ctx, p.ID).Protocol)
		d := c.Device.Create().SetProduct(p).SetDeviceKey("k").SaveX(ctx)
		require.Empty(t, d.Language)
		require.Zero(t, d.CredentialEpoch)
		// Whatever a device check-in yields must be storable.
		for _, header := range []string{"", "zh-CN", "ZH_cn", "en-gb,en;q=0.8", "zh-Hans-CN", "iw", "in-ID", "zh-yue", "ja-JP-u-ca-japanese"} {
			d.Update().SetLanguage(core.ParseLanguage(header)).ExecX(ctx)
		}
		d.Update().AddCredentialEpoch(2).ExecX(ctx)
		require.EqualValues(t, 2, c.Device.GetX(ctx, d.ID).CredentialEpoch)

		pc := c.ProviderCredential.Create().SetKind("asr").SetProvider("p").SetName("n").SaveX(ctx)
		require.Empty(t, c.ProviderCredential.GetX(ctx, pc.ID).Languages)
		pc.Update().SetLanguages([]string{"en-US", "ja-JP"}).ExecX(ctx)
		require.Equal(t, []string{"en-US", "ja-JP"}, c.ProviderCredential.GetX(ctx, pc.ID).Languages)

		invalid := func(err error) {
			t.Helper()
			require.True(t, ent.IsValidationError(err), "%v", err)
		}
		for _, v := range []string{"", "Local", "Mars/Olympus"} {
			invalid(s.Client(free).Tenant.UpdateOneID(id).SetTimezone(v).Exec(free))
		}
		for _, v := range []string{"", "und", "mul", "zh_CN", "zh-cn", "EN", "english"} {
			invalid(s.Client(free).Tenant.UpdateOneID(id).SetDefaultLocale(v).Exec(free))
			invalid(b.Update().SetDefaultLocale(v).Exec(ctx))
			invalid(b.Update().SetSupportedLocales([]string{v}).Exec(ctx))
			require.Error(t, b.Update().SetLocalized(map[string]core.BrandText{v: {}}).Exec(ctx), v)
		}
		invalid(b.Update().SetSupportedLocales([]string{}).Exec(ctx))
		invalid(b.Update().SetSupportedLocales([]string{"en", "en"}).Exec(ctx))
		invalid(b.Update().SetLoginMethods([]string{}).Exec(ctx))
		invalid(b.Update().SetLoginMethods([]string{"wechat"}).Exec(ctx))
		for _, v := range []string{"86", "+0", "+1234", "+8 6"} {
			invalid(b.Update().SetPhoneCountryCodes([]string{v}).Exec(ctx))
		}
		for _, v := range []string{"gb", "GBR", "UK", "ZZ", "001", "XA"} {
			invalid(u.Update().SetCountry(v).Exec(ctx))
		}
		invalid(u.Update().SetLocale("en_GB").Exec(ctx))
		invalid(d.Update().SetLanguage("zh-cn").Exec(ctx))
		invalid(d.Update().SetCredentialEpoch(-1).Exec(ctx))
		invalid(pc.Update().SetLanguages([]string{"xx_"}).Exec(ctx))
		for _, v := range []string{"", "MQTT", "a b", "-a", "abcdefghijklmnopqrstuvwxyz0123456"} {
			invalid(newProduct(c).SetProtocol(v).Exec(ctx))
		}
	})
}
