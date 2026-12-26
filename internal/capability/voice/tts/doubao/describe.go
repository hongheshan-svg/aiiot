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
			service.Field{ID: "overwrite_on_delete", Type: service.Boolean, Default: true,
				Name: service.T("删除声音时覆盖槽位", "Overwrite the slot when a voice is deleted"),
				Help: service.T("用一段合成的中性录音覆盖被删除的声音，消耗该槽位一次训练次数。关闭后，删除过声音的槽位不再使用。",
					"Trains the slot with a synthetic neutral recording, which uses one of its trainings. Off, a slot whose voice was deleted is not used again.")},
			service.Field{ID: "model", Type: service.String,
				Name: service.T("合成模型", "Synthesis model"),
				Help: service.T("不填则不发送。", "Sent only if set.")}),
	})
}
