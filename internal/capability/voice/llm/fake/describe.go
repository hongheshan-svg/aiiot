package fake

import "github.com/hongheshan-svg/aiiot/internal/infra/service"

func init() {
	service.Describe(service.Provider{
		Name: Name, Kinds: []service.Kind{service.LLM, service.Vision}, Testable: true,
		Title:   service.T("演示模型", "Demo model"),
		Purpose: service.T("固定回答，仅用于演示和测试。", "A fixed reply, for demos and tests only."),
		Fields: []service.Field{
			{ID: "turns", Type: service.Object, Name: service.T("脚本", "Script")},
			{ID: service.SecretID, Type: service.String, Secret: true, Name: service.T("密钥（忽略）", "Key (ignored)")},
		},
	})
}
