package fake

import "github.com/hongheshan-svg/aiiot/internal/infra/service"

func init() {
	service.Describe(service.Provider{
		Name: "fake", Kinds: []service.Kind{service.ASR}, Testable: true,
		Title:   service.T("演示语音识别", "Demo recognition"),
		Purpose: service.T("听到任何声音都识别成固定的一句话。", "Hears a fixed sentence in any sound."),
		Fields: []service.Field{
			{ID: "text", Type: service.String, Name: service.T("识别结果", "Recognised text")},
			{ID: "in_sound", Type: service.Boolean, Name: service.T("仅有声音时识别", "Only in sound")},
			{ID: service.SecretID, Type: service.String, Secret: true, Name: service.T("密钥（忽略）", "Key (ignored)")},
		},
	})
}
