package serviceconf

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// TryRate is the rate of the audio of a try, both ways.
const TryRate = 16000

// ErrNoCharacter: there is no character template with that id.
var ErrNoCharacter = errors.New("serviceconf: no such character")

// TryInput is one sentence to try a conversation with.
type TryInput struct {
	// AgentID is the character to talk to, uuid.Nil for none.
	AgentID uuid.UUID
	// Language overrides the character's and the tenant's.
	Language string
	// Text is what was typed; ignored when there is Audio.
	Text  string
	Audio []int16 // mono at TryRate
}

// TryStage is what one stage did.
type TryStage struct {
	Stage    service.Kind
	Provider string
	Platform bool
	Duration time.Duration
	// First is the time to the first output: the final text after the audio
	// ended, the model's first text, the first audio. Zero if there was none.
	// TooSlow: that alone is more than an answer within a second leaves to it.
	First   time.Duration
	TooSlow bool
	// Reason of a failure, empty when the stage worked. Message is the
	// service's own words, cleaned.
	Reason  service.Reason
	Message string
}

// TryResult is what became of a try. A failing stage ends it.
type TryResult struct {
	Heard  string
	Reply  string
	Stages []TryStage
	// TooSlow: with these services the toy cannot answer within a second.
	TooSlow bool
	Audio   []int16 // mono at TryRate
}
