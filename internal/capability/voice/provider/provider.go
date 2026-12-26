// Package provider is what the three kinds of vendor in the voice pipeline
// (speech recognition, language model, speech synthesis) have in common: how a
// ProviderCredential is handed to them and how they report failures.
package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Config is what a provider is opened with. It mirrors a ProviderCredential.
type Config struct {
	// Settings is the non-sensitive JSON "config" column. Each provider
	// documents its own fields and rejects unknown ones.
	Settings json.RawMessage
	// Secret is the decrypted secret, for example an API key. It is redacted
	// when formatted or logged.
	Secret string
	// Platform: the set-up is the platform's own, so that its address was
	// chosen by whoever runs the server.
	Platform bool
}

// Format implements fmt.Formatter so that no verb prints the secret.
func (c Config) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, "provider.Config{Settings: "+string(c.Settings)+", Secret: [redacted]}")
}

// LogValue implements slog.LogValuer.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(slog.String("settings", string(c.Settings)), slog.String("secret", "[redacted]"))
}

// Env is what providers get besides their config.
type Env = driver.Env

// DecodeSettings decodes a provider's JSON settings into dst, rejecting unknown
// fields. Empty settings leave dst as it is. The errors never quote values.
func DecodeSettings(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	var typ *json.UnmarshalTypeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &typ):
		return fmt.Errorf("decode settings: field %q has the wrong type, want %s", typ.Field, typ.Type)
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return fmt.Errorf("decode settings: %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return errors.New("decode settings: not a valid JSON object")
}
