package anthropic

import "github.com/hongheshan-svg/aiiot/internal/infra/service"

func init() {
	effort := []service.Option{}
	for _, e := range []string{"low", "medium", "high", "xhigh", "max", EffortNone} {
		effort = append(effort, service.Option{Value: e, Name: service.T(e, e)})
	}
	service.Describe(service.Provider{
		Name: Name, Kinds: []service.Kind{service.LLM, service.Vision}, Testable: true,
		Title:   service.T("Anthropic（Claude）", "Anthropic (Claude)"),
		Purpose: service.T("生成回答；也能看图。", "Writes the answers; can also see images."),
		Fields: []service.Field{
			{ID: service.SecretID, Type: service.String, Secret: true, Required: true, Name: service.T("API Key", "API key")},
			{ID: "model", Type: service.String, Default: DefaultModel, Name: service.T("模型", "Model")},
			{ID: "effort", Type: service.Choice, Default: DefaultEffort, Choices: effort,
				Name: service.T("思考深度", "Effort")},
			{ID: "max_tokens", Type: service.Integer, Default: DefaultMaxTokens,
				Name: service.T("回答长度上限（token）", "Longest reply (tokens)")},
			{ID: "fallback", Type: service.Boolean, Name: service.T("拒答时换模型重试", "Fall back on refusal")},
			{ID: "base_url", Type: service.URL, Schemes: []string{"https", "http"}, Name: service.T("接口地址", "Base URL")},
			{ID: "max_retries", Type: service.Integer, Default: 0, Name: service.T("重试次数", "Retries")},
			{ID: "idle_timeout_ms", Type: service.Integer, Default: 30000,
				Name: service.T("静默超时（毫秒）", "Idle timeout (ms)")},
		},
	})
}
