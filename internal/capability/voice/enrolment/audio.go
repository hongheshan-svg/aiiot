package enrolment

// What a recording from the phone has to be, and how it is made to sound as it
// would from the toy before its voiceprint is taken.

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/vad"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

const (
	minLength = 2 * time.Second
	maxLength = 10 * time.Second
	minVoice  = time.Second
	rate      = 16000
	// minRange is the least difference in level, in dB, between the loud and the
	// quiet parts of a recording: less means the noise is as loud as the voice.
	minRange = 10
	// toyFrame is the length of the frames a toy sends.
	toyFrame = rate * 60 / 1000
)

// Recording reads an uploaded recording and returns it as mono audio of 16 kHz
// if it is fit for enrolment.
func Recording(data []byte) ([]int16, error) {
	w, err := audio.ReadWAV(bytes.NewReader(data))
	if err != nil || w.Channels != 1 || w.SampleRate < rate || w.SampleRate > 48000 {
		return nil, voiceprint.ErrUnsupported
	}
	length := time.Duration(len(w.Samples)) * time.Second / time.Duration(w.SampleRate)
	switch {
	case length < minLength:
		return nil, voiceprint.ErrTooShort
	case length > maxLength:
		return nil, voiceprint.ErrTooLong
	}
	pcm := w.Samples
	if w.SampleRate != rate {
		r, err := audio.NewResampler(w.SampleRate, rate)
		if err != nil {
			return nil, voiceprint.ErrUnsupported
		}
		pcm = r.Resample(pcm)
	}
	var levels []float64
	for i := 0; i+rate/50 <= len(pcm); i += rate / 50 {
		levels = append(levels, audio.DBFS(pcm[i:i+rate/50]))
	}
	slices.Sort(levels)
	quiet, loud := levels[len(levels)/10], levels[len(levels)*9/10]
	if loud < -48 {
		return nil, voiceprint.ErrTooShort // nothing that could be a voice
	}
	// A voice that runs from the first sample to the last has no quiet parts
	// either, but it is far louder than a noisy room.
	if loud-quiet < minRange && loud < -18 {
		return nil, voiceprint.ErrTooNoisy
	}
	d := vad.New(rate)
	// A second of quiet first, so that the detector knows the background.
	d.Write(make([]int16, rate))
	d.Write(pcm)
	if d.Voiced() < minVoice {
		return nil, voiceprint.ErrTooShort
	}
	return pcm, nil
}

// throughToy encodes and decodes audio with the toy's Opus settings, so that
// what is enrolled sounds like what is compared with it. The firmware encodes
// 60 ms frames with OPUS_APPLICATION_AUDIO, complexity 0, variable bitrate and
// discontinuous transmission.
func throughToy(pcm []int16) ([]int16, error) {
	enc, err := opus.NewEncoder(rate, 1, opus.AppAudio)
	if err != nil {
		return nil, err
	}
	defer enc.Close()
	dec, err := opus.NewDecoder(rate, 1)
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	if err := errors.Join(enc.SetComplexity(0), enc.SetVBR(true), enc.SetDTX(true)); err != nil {
		return nil, err
	}
	frames := int(math.Ceil(float64(len(pcm)) / toyFrame))
	padded := make([]int16, frames*toyFrame)
	copy(padded, pcm)
	packet, out := make([]byte, 4000), make([]int16, toyFrame)
	result := make([]int16, 0, len(padded))
	for i := range frames {
		n, err := enc.Encode(padded[i*toyFrame:(i+1)*toyFrame], packet)
		if err != nil {
			return nil, err
		}
		m, err := dec.Decode(packet[:n], out)
		if err != nil {
			return nil, err
		}
		result = append(result, out[:m]...)
	}
	return result[:min(len(result), len(pcm))], nil
}
