package core

import (
	"context"
	"errors"
)

// VoiceCloner is the ability of some speech vendors to make a voice from a
// recording of a person. A voice is made under a speaker id that the caller chooses: one of the slots
// bought from a vendor that sells them, or an id of the caller's own. The same
// id is then the voice that is asked to speak.
//
// Making a voice takes the vendor a while: CreateClone hands over the
// recording and CloneStatus is asked until the state leaves CloneTraining. A
// refusal of the recording is a state, CloneFailed, not an error; an error is a
// failure of the call, which may be tried again.
type VoiceCloner interface {
	// NeedsSlots says that voices are made in speaker ids bought beforehand,
	// which somebody has to enter.
	NeedsSlots() bool
	// CloneLanguage reports whether a voice can be made of a recording in the
	// language, a BCP 47 tag.
	CloneLanguage(tag string) bool
	// CreateClone hands the recording over. Calling it again for the same
	// speaker trains the same voice again: it never makes a second one.
	CreateClone(ctx context.Context, req CloneRequest) (CloneStatus, error)
	// CloneStatus asks how the voice is doing. It returns ErrSlotUnusable for a
	// speaker id the vendor does not know as the account's.
	CloneStatus(ctx context.Context, speaker string) (CloneStatus, error)
	// DeleteClone has the vendor forget the voice: delete it, or else put a
	// recording of nobody in its place. It succeeds for a voice the vendor does
	// not have, and returns ErrCloneKept if the vendor can do neither, so that
	// the voice stays there.
	DeleteClone(ctx context.Context, speaker string) error
}

// Errors of a VoiceCloner.
var (
	// ErrCloneKept: the vendor cannot delete a voice. It stays in its speaker
	// id until that is trained again.
	ErrCloneKept = errors.New("voice clone: the vendor offers no deletion of cloned voices")
	// ErrSlotUnusable: the speaker id takes no voice: it is not the account's,
	// or it has been trained as often as the vendor allows. Another one may.
	ErrSlotUnusable = errors.New("voice clone: the speaker slot takes no voice")
)

// CloneRequest is a recording to make a voice of.
type CloneRequest struct {
	Speaker string
	// WAV is the recording: 16-bit PCM, mono.
	WAV []byte
	// Language is the BCP 47 tag of what is spoken.
	Language string
}

// CloneState is how far a voice is.
type CloneState int

// The states.
const (
	CloneTraining CloneState = iota + 1
	CloneReady
	CloneFailed
)

// The reasons a voice failed, which are also the failure codes of the app API.
const (
	CloneAudioUnusable = "audio_unusable"
	CloneRejected      = "rejected"
	CloneProviderError = "provider_error"
)

// CloneStatus is what the vendor says about a voice.
type CloneStatus struct {
	State CloneState
	// Failure is one of the reasons above when State is CloneFailed.
	Failure string
	// TrainingsLeft is how often the speaker id can still be trained; -1 when
	// the vendor does not say.
	TrainingsLeft int
	// Absent: the vendor has nothing under the speaker id.
	Absent bool
}

// CloneVendor is a set-up of a vendor that clones voices, ready for use.
type CloneVendor interface {
	VoiceCloner
	// Sample says text in the voice of speaker and returns it as a WAV file.
	Sample(ctx context.Context, speaker, language, text string) ([]byte, error)
}

// CloneOpener opens a set-up of a speech synthesiser by the name of its
// provider, its settings as JSON and its secret. It returns nil and no error
// for a provider that does not clone voices.
type CloneOpener func(ctx context.Context, provider string, settings []byte, secret string) (CloneVendor, error)
