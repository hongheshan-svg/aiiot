package doubao

import (
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// sampleVoice is a preset voice of the default resource, for connection tests.
const sampleVoice = "zh_female_vv_uranus_bigtts"

func init() {
	service.Describe(service.Provider{
		Name: volc.Provider, Kinds: []service.Kind{service.TTS}, Testable: true, SampleVoice: sampleVoice,
		Title:   service.T("豆包语音合成（火山引擎）", "Doubao speech synthesis (Volcano Engine)"),
		Purpose: service.T("把回答念出来。音色在角色里选择。", "Speaks the answers. Voices are chosen per character."),
		Fields: append(volc.Fields(defaultResourceID, defaultEndpoint),
			service.Field{ID: "clone_resource_id", Type: service.String, Default: defaultCloneResourceID,
				Name: service.T("复刻音色资源 ID", "Resource ID of cloned voices"),
				Help: service.T("复刻出的声音用这个资源合成。", "Cloned voices are spoken with this resource.")},
			service.Field{ID: "clone_url", Type: service.URL, Default: defaultCloneURL, Schemes: []string{"https", "http"},
				Name: service.T("复刻接口地址", "Address of the cloning interface")},
			service.Field{ID: "model", Type: service.String,
				Name: service.T("复刻音色模型", "Model of cloned voices"),
				Help: service.T("只有复刻音色需要。", "Only cloned voices use it.")}),
	})
}
