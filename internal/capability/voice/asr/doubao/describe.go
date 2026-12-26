package doubao

import (
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

func init() {
	service.Describe(service.Provider{
		Name: volc.Provider, Kinds: []service.Kind{service.ASR}, Testable: true,
		Title:   service.T("豆包语音识别（火山引擎）", "Doubao speech recognition (Volcano Engine)"),
		Purpose: service.T("把设备听到的话变成文字。", "Turns what a device hears into text."),
		Fields: append(volc.Fields(defaultResourceID, defaultEndpoint),
			service.Field{ID: "chunk_ms", Type: service.Integer, Default: defaultChunkMS,
				Name: service.T("音频分包长度（毫秒）", "Audio packet length (ms)")},
			service.Field{ID: "end_window_ms", Type: service.Integer, Default: defaultEndMS,
				Name: service.T("判停静音时长（毫秒）", "Silence that ends a sentence (ms)")},
			service.Field{ID: "enable_nonstream", Type: service.Boolean, Default: false,
				Name: service.T("整句二次识别", "Re-recognise each sentence")}),
	})
}
