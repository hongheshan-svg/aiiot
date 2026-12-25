package adminapi

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
)

// An operation cannot be added without a permission that exists.
func TestRoutesDemandAPermission(t *testing.T) {
	rt := &Routes{}
	h := func(*Call) (rest.Response, error) { panic("not called") }
	for name, add := range map[string]func(){
		"none":                  func() { rt.Tenant(http.MethodGet, "/x", "", h) },
		"unknown":               func() { rt.TenantOrPlatform(http.MethodGet, "/x", "x.read", h) },
		"not platform's alone":  func() { rt.Platform(http.MethodGet, "/x", iam.DeviceRead, h) },
		"platform without code": func() { rt.Platform(http.MethodGet, "/x", "", h) },
	} {
		require.Panics(t, add, name)
	}
}
