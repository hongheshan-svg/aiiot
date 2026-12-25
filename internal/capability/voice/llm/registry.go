package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Config is what a provider is opened with. It mirrors a ProviderCredential.
type Config struct {
	// Settings is the non-sensitive JSON "config" column. Each provider
	// documents its own fields and rejects unknown ones.
	Settings json.RawMessage
	// Secret is the decrypted API key. It is redacted when formatted or logged.
	Secret string
}

// Format implements fmt.Formatter so that no verb prints the secret.
func (c Config) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, "llm.Config{Settings: "+string(c.Settings)+", Secret: [redacted]}")
}

// LogValue implements slog.LogValuer.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(slog.String("settings", string(c.Settings)), slog.String("secret", "[redacted]"))
}

// Env is what providers get besides their config.
type Env = driver.Env

// Factory opens a Provider.
type Factory func(ctx context.Context, cfg Config, env Env) (Provider, error)

var registry = driver.NewRegistry[Config, Provider]("llm")

// Register makes a provider available to Open. It panics on a duplicate name.
func Register(name string, f Factory) {
	registry.Register(name, driver.Factory[Config, Provider](f))
}

// Open opens the provider registered under name, which is the "provider" column
// of a ProviderCredential of kind llm.
func Open(ctx context.Context, name string, cfg Config, env Env) (Provider, error) {
	return registry.Open(ctx, name, cfg, env)
}
