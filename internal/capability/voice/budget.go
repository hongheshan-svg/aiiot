package voice

// What a first sound within a second leaves each service, for the warnings of
// the console. See docs/latency.md.

import (
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

const (
	// firstSoundBudget is from the end of speech to the first audio leaving;
	// the rest of the second is for the network and the device.
	firstSoundBudget = 900 * time.Millisecond
	// A final text comes after the confirmation silence.
	asrBudget = firstSoundBudget - 480*time.Millisecond
	// The model and the synthesiser start after the speculation pause, one
	// after the other.
	replyBudget = firstSoundBudget - 180*time.Millisecond
)

// beyondBudget reports whether first alone is more than the second leaves to a
// service of this kind.
func beyondBudget(kind service.Kind, first time.Duration) bool {
	switch kind {
	case service.ASR:
		return first > asrBudget
	case service.LLM, service.TTS:
		return first > replyBudget
	}
	return false
}
