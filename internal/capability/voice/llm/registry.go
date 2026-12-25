package llm

import (
	"context"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Factory opens a Provider from a ProviderCredential.
type Factory = driver.Factory[provider.Config, Provider]

var registry = driver.NewRegistry[provider.Config, Provider]("llm")

// Register makes a provider available to Open. It panics on a duplicate name.
func Register(name string, f Factory) {
	registry.Register(name, f)
}

// Open opens the provider registered under name, which is the "provider" column
// of a ProviderCredential of kind llm.
func Open(ctx context.Context, name string, cfg provider.Config, env provider.Env) (Provider, error) {
	return registry.Open(ctx, name, cfg, env)
}
