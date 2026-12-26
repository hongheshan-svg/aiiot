// Package service describes the outside services the platform uses: the kinds
// of them, and what each provider needs to be set up. Providers describe
// themselves where they register; the console draws its forms from these
// descriptions and knows no vendor.
package service

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Kind is a sort of service.
type Kind string

// The kinds.
const (
	ASR     Kind = "asr"     // speech recognition
	TTS     Kind = "tts"     // speech synthesis
	LLM     Kind = "llm"     // language model
	Vision  Kind = "vision"  // model that sees images; falls back to LLM
	Speaker Kind = "speaker" // voiceprints
	SMS     Kind = "sms"
	Email   Kind = "email"
	Push    Kind = "push"
)

// Kinds lists all of them in the order they are shown.
func Kinds() []Kind { return []Kind{ASR, LLM, TTS, Vision, Speaker, SMS, Email, Push} }

// Valid reports whether k is one of the kinds.
func (k Kind) Valid() bool { return slices.Contains(Kinds(), k) }

// Text is a text by language, keyed by BCP 47 tag.
type Text map[string]string

// T is the Text in Chinese and English.
func T(zh, en string) Text { return Text{"zh-CN": zh, "en-US": en} }

// FieldType says how a value is entered.
type FieldType string

// The field types.
const (
	String  FieldType = "string"
	Integer FieldType = "integer"
	Number  FieldType = "number"
	Boolean FieldType = "boolean"
	Choice  FieldType = "choice"
	// URL is an absolute address the server connects to, see Field.Schemes.
	URL FieldType = "url"
	// Host is a host name or IP address the server connects to.
	Host   FieldType = "host"
	Object FieldType = "object" // a JSON object
)

// SecretID is the id of the field of a provider's one secret.
const SecretID = "secret"

// Option is one value of a choice.
type Option struct {
	Value string `json:"value"`
	Name  Text   `json:"name"`
	// PlatformOnly: a tenant's own set-up may not choose it.
	PlatformOnly bool `json:"-"`
}

// Field is one value of a provider's form. The secret, if any, has the id
// SecretID; every other field is a member of the settings object.
type Field struct {
	ID       string    `json:"id"`
	Type     FieldType `json:"type"`
	Secret   bool      `json:"secret"`
	Required bool      `json:"required"`
	Default  any       `json:"default,omitempty"`
	Choices  []Option  `json:"choices,omitempty"`
	Name     Text      `json:"name"`
	Help     Text      `json:"help,omitempty"`
	// Schemes of a URL field: the secure one, and the plain one allowed to this
	// machine only.
	Schemes []string `json:"schemes,omitempty"`
	// PlainPrivate: the platform's own set-up may use the plain scheme to a
	// private address too, which whoever dials has to hold it to. Help tells
	// that what is sent is then not encrypted.
	PlainPrivate bool `json:"-"`
	// RequiredOfTenants: a tenant's own set-up must have it, the platform's
	// need not.
	RequiredOfTenants bool `json:"-"`
}

// Address reports whether the field names where the server connects.
func (f Field) Address() bool { return f.Type == URL || f.Type == Host }

// Provider describes one provider of one or more kinds.
type Provider struct {
	Name  string // as registered
	Kinds []Kind
	Title Text
	// Purpose says what it is, in a sentence.
	Purpose Text
	Fields  []Field
	// Testable: a connection test can be made.
	Testable bool
	// SampleVoice is the voice a test of speech synthesis uses when none is
	// given.
	SampleVoice string
}

var registry struct {
	sync.Mutex
	m map[string]Provider // by kind/name
}

// Describe registers a description, next to the registration of the provider
// itself. It panics on a duplicate or an invalid one.
func Describe(p Provider) {
	registry.Lock()
	defer registry.Unlock()
	if registry.m == nil {
		registry.m = map[string]Provider{}
	}
	seen := map[string]bool{}
	for _, f := range p.Fields {
		if seen[f.ID] || f.ID == "" || f.Secret != (f.ID == SecretID) {
			panic(fmt.Sprintf("service: %s: bad field %q", p.Name, f.ID))
		}
		seen[f.ID] = true
	}
	for _, k := range p.Kinds {
		key := string(k) + "/" + p.Name
		if _, ok := registry.m[key]; ok || !k.Valid() || p.Name == "" {
			panic("service: cannot describe " + key)
		}
		registry.m[key] = p
	}
}

// Lookup returns the description of a provider of a kind. A vision provider
// that has none of its own is not looked up elsewhere.
func Lookup(k Kind, name string) (Provider, bool) {
	registry.Lock()
	defer registry.Unlock()
	p, ok := registry.m[string(k)+"/"+name]
	return p, ok
}

// Providers lists those of a kind by name.
func Providers(k Kind) []Provider {
	registry.Lock()
	defer registry.Unlock()
	var out []Provider
	for _, key := range slices.Sorted(maps.Keys(registry.m)) {
		if strings.HasPrefix(key, string(k)+"/") {
			out = append(out, registry.m[key])
		}
	}
	return out
}

// Config is what a provider is opened with: its settings and its secret.
type Config struct {
	Settings json.RawMessage
	Secret   string
	// Platform: the set-up is the platform's own, so that its address was
	// chosen by whoever runs the server.
	Platform bool
}

// Format implements fmt.Formatter so that no verb prints the secret.
func (c Config) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, "service.Config{Settings: "+string(c.Settings)+", Secret: [redacted]}")
}

// LogValue implements slog.LogValuer.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(slog.String("settings", string(c.Settings)), slog.String("secret", "[redacted]"))
}
