//go:build demo

package main

// The demo build adds vendors that need no account and no network: recognition
// that hears a fixed sentence in any sound, a model with a fixed reply and a
// synthesiser that beeps. They must never be in a production binary.
import (
	_ "github.com/hongheshan-svg/aiiot/internal/capability/probe/fake"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
)

func init() {
	demo = &demoVendors{
		voiceProvider: "fake",
		voiceID:       "demo",
		credentials: []credentialSpec{
			{kind: "asr", provider: "fake", name: "demo-asr", settings: map[string]any{"text": "Hello, can you hear me?", "in_sound": true}},
			{kind: "llm", provider: "fake", name: "demo-llm", settings: map[string]any{}},
			{kind: "tts", provider: "fake", name: "demo-tts", settings: map[string]any{"per_char_ms": 60}},
		},
	}
}
