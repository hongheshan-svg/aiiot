package volc

import "github.com/hongheshan-svg/aiiot/internal/infra/service"

// Fields are the form fields that recognition and synthesis share. resource is
// the default resource id, endpoint the default address.
func Fields(resource, endpoint string) []service.Field {
	return []service.Field{
		{ID: service.SecretID, Type: service.String, Secret: true, Required: true,
			Name: service.T("API Key 或 Access Token", "API key or access token"),
			Help: service.T("新版控制台填 API Key；旧版控制台填 Access Token，并同时填写 App ID。",
				"The API key of the new console, or the access token of the old one, which also needs the app id.")},
		{ID: "app_id", Type: service.String, Name: service.T("App ID（仅旧版控制台）", "App id (old console only)")},
		{ID: "resource_id", Type: service.String, Default: resource,
			Name: service.T("资源 ID", "Resource id"), Help: service.T("决定模型与计费项。", "Selects the model and what is billed.")},
		{ID: "endpoint", Type: service.URL, Default: endpoint, Schemes: []string{"wss", "ws"},
			Name: service.T("接口地址", "Endpoint")},
		{ID: "connect_timeout_ms", Type: service.Integer, Default: defaultConnectTimeout.Milliseconds(),
			Name: service.T("连接超时（毫秒）", "Connect timeout (ms)")},
		{ID: "response_timeout_ms", Type: service.Integer, Default: defaultResponseTimeout.Milliseconds(),
			Name: service.T("应答超时（毫秒）", "Response timeout (ms)")},
	}
}
