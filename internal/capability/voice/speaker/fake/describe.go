package fake

import "github.com/hongheshan-svg/aiiot/internal/infra/service"

func init() {
	service.Describe(service.Provider{
		Name: "fake", Kinds: []service.Kind{service.Speaker}, Testable: true,
		Title:   service.T("演示声纹", "Demo voiceprints"),
		Purpose: service.T("固定结果，仅用于测试。", "A fixed result, for tests only."),
		Fields:  []service.Field{},
	})
}
