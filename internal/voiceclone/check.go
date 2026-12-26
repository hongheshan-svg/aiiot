package voiceclone

import (
	"bytes"
	"errors"
	"slices"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio"
)

// The bounds of a recording, as the app API states them.
const (
	MaxRecording = 10_000_000
	MinLength    = 10 * time.Second
	MaxLength    = 60 * time.Second
)

// Why a recording is refused.
var (
	ErrFormat   = errors.New("voiceclone: not a mono 16-bit WAV file of 16 to 48 kHz")
	ErrTooShort = errors.New("voiceclone: the recording is too short")
	ErrTooLong  = errors.New("voiceclone: the recording is too long")
	ErrTooNoisy = errors.New("voiceclone: the speech does not stand out from the noise")
)

const (
	noiseFrame = 20 * time.Millisecond
	// quietest is the level the speech must reach, and margin how far it must
	// stand above the background, both in dBFS. Speech has pauses, so the
	// background is what the quietest tenth of the recording holds.
	quietest = -45.0
	margin   = 12.0
)

// Check tells whether a recording can be used.
func Check(data []byte) error {
	w, err := audio.ReadWAV(bytes.NewReader(data))
	if err != nil || w.Channels != 1 || w.SampleRate < 16000 || w.SampleRate > 48000 {
		return ErrFormat
	}
	length := time.Duration(len(w.Samples)) * time.Second / time.Duration(w.SampleRate)
	switch {
	case length < MinLength:
		return ErrTooShort
	case length > MaxLength:
		return ErrTooLong
	}
	size := w.SampleRate * int(noiseFrame/time.Millisecond) / 1000
	var levels []float64
	for i := 0; i+size <= len(w.Samples); i += size {
		levels = append(levels, audio.DBFS(w.Samples[i:i+size]))
	}
	slices.Sort(levels)
	speech, floor := levels[len(levels)*9/10], levels[len(levels)/10]
	if speech < quietest || speech-floor < margin {
		return ErrTooNoisy
	}
	return nil
}
