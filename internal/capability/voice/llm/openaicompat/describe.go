package openaicompat

import "github.com/hongheshan-svg/aiiot/internal/infra/service"

func init() {
	option := func(v string) service.Option { return service.Option{Value: v, Name: service.T(v, v)} }
	service.Describe(service.Provider{
		Name: Name, Kinds: []service.Kind{service.LLM, service.Vision}, Testable: true,
		Title: service.T("OpenAI 兼容接口", "OpenAI-compatible"),
		Purpose: service.T("生成回答，适用于火山方舟等兼容 OpenAI 协议的服务；看图需要模型本身支持。",
			"Writes the answers, with any service that speaks the OpenAI protocol; seeing images needs a model that can."),
		Fields: []service.Field{
			{ID: "base_url", Type: service.URL, Required: true, Schemes: []string{"https", "http"},
				Name: service.T("接口地址", "Base URL"),
				Help: service.T("不含 /chat/completions。", "Without /chat/completions.")},
			{ID: "model", Type: service.String, Required: true, Name: service.T("模型或接入点 ID", "Model or endpoint id")},
			{ID: service.SecretID, Type: service.String, Secret: true, Name: service.T("API Key", "API key"),
				Help: service.T("自建服务不需要密钥时留空。", "Empty for a server of your own that needs none.")},
			{ID: "max_tokens", Type: service.Integer, Default: DefaultMaxTokens,
				Name: service.T("回答长度上限（token）", "Longest reply (tokens)")},
			{ID: "max_tokens_field", Type: service.Choice, Default: "max_tokens",
				Choices: []service.Option{option("max_tokens"), option("max_completion_tokens")},
				Name:    service.T("长度上限字段名", "Name of the limit field")},
			{ID: "temperature", Type: service.Number, Name: service.T("温度", "Temperature")},
			{ID: "thinking", Type: service.Choice, Default: "auto",
				Choices: []service.Option{
					{Value: "auto", Name: service.T("自动（火山方舟上关闭）", "Automatic (off on Volcengine Ark)")},
					{Value: "off", Name: service.T("关闭", "Off")},
					{Value: "model", Name: service.T("按模型默认", "Leave it to the model")},
				},
				Name: service.T("深度思考", "Deep thinking"),
				Help: service.T("思考让玩具在开口前多等几秒，所以自动模式下在火山方舟上关闭。个别模型不允许关闭，请求会被拒绝，此时选“按模型默认”。",
					"Thinking keeps the toy silent for seconds, so it is turned off on Volcengine Ark unless you choose otherwise. A few models refuse that; choose “Leave it to the model” for them.")},
			{ID: "extra_body", Type: service.Object, Name: service.T("附加请求字段（JSON）", "Extra request fields (JSON)"),
				Help: service.T("例如关闭模型的思考。不要在这里放密钥。", "For example to turn thinking off. No secrets here.")},
			{ID: "omit_stream_options", Type: service.Boolean, Default: false,
				Name: service.T("不发送 stream_options", "Do not send stream_options")},
			{ID: "idle_timeout_ms", Type: service.Integer, Default: 30000,
				Name: service.T("静默超时（毫秒）", "Idle timeout (ms)")},
		},
	})
}
