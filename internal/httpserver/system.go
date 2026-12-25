package httpserver

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hongheshan-svg/aiiot/internal/version"
)

// SystemInfo describes the node that answered.
type SystemInfo struct {
	Version string   `json:"version" doc:"Build version"`
	Commit  string   `json:"commit" doc:"Source commit"`
	Mode    string   `json:"mode" enum:"standalone,cluster" doc:"Deployment mode"`
	Roles   []string `json:"roles" doc:"Roles enabled on this node"`
	NodeID  string   `json:"node_id" doc:"Node identifier"`
}

type systemInfoOutput struct{ Body SystemInfo }

func (s *Server) registerSystem() {
	huma.Register(s.api, huma.Operation{
		OperationID: "get-system-info",
		Method:      http.MethodGet,
		Path:        "/v1/system/info",
		Summary:     "Get system information",
		Tags:        []string{"system"},
	}, func(context.Context, *struct{}) (*systemInfoOutput, error) {
		c := s.inf.Config
		return &systemInfoOutput{Body: SystemInfo{
			Version: version.Version,
			Commit:  version.Commit,
			Mode:    c.Mode,
			Roles:   c.Roles,
			NodeID:  c.Node.ID,
		}}, nil
	})
}
