package fake

import "github.com/hongheshan-svg/aiiot/internal/infra/service"

func init() {
	service.Describe(service.Provider{
		Name: "fake", Kinds: []service.Kind{service.TTS}, Testable: true, SampleVoice: "demo",
		Title:   service.T("演示语音合成", "Demo synthesis"),
		Purpose: service.T("用提示音代替语音。", "Beeps instead of speaking."),
		Fields: []service.Field{
			{ID: "per_char_ms", Type: service.Integer, Name: service.T("每字时长（毫秒）", "Length per character (ms)")},
			{ID: "delay_ms", Type: service.Integer, Name: service.T("延迟（毫秒）", "Delay (ms)")},
			{ID: service.SecretID, Type: service.String, Secret: true, Name: service.T("密钥（忽略）", "Key (ignored)")},
		},
	})
}
