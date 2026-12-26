package tts

import "github.com/hongheshan-svg/aiiot/internal/core"

// Cloner is the ability of some providers to make a voice from a recording of
// a person, see core.VoiceCloner. A Provider that has it is found by type
// assertion:
//
//	c, ok := p.(tts.Cloner)
//
// The speaker id a voice is made under is then the Voice of Options, with
// Cloned set.
type (
	Cloner       = core.VoiceCloner
	CloneRequest = core.CloneRequest
	CloneState   = core.CloneState
	CloneStatus  = core.CloneStatus
)

// Errors of a Cloner.
var (
	ErrCloneKept    = core.ErrCloneKept
	ErrSlotUnusable = core.ErrSlotUnusable
)

// The states and the reasons a voice failed.
const (
	CloneTraining = core.CloneTraining
	CloneReady    = core.CloneReady
	CloneFailed   = core.CloneFailed

	CloneAudioUnusable = core.CloneAudioUnusable
	CloneRejected      = core.CloneRejected
	CloneProviderError = core.CloneProviderError
)
