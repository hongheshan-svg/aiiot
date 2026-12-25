// Package vad finds speech by its energy. It is the fallback for vendors that
// do not report the end of an utterance, not a classifier: any sound clearly
// above the background counts as voice.
package vad

import (
	"math"
	"time"
)

const (
	window = 20 * time.Millisecond
	// margin is how far above the background voice must be, in dB.
	margin = 12
	// quietest is the level below which nothing is voice, in dB full scale.
	quietest = -48
	// startFloor and maxFloor bound the estimate of the background.
	startFloor, maxFloor = -60, -25
	// rise lets the estimate follow a louder room, in dB per window. Speech has
	// pauses that pull it down again.
	rise = 0.05
	// gap is a pause inside words that does not end a run of voice.
	gap = 200 * time.Millisecond
)

// Detector measures voice in a stream of mono PCM.
type Detector struct {
	rest  []int16
	size  int
	floor float64

	voiced, run, silence time.Duration
}

// New returns a detector for the given sample rate.
func New(sampleRate int) *Detector {
	return &Detector{size: sampleRate * int(window) / int(time.Second), floor: startFloor}
}

// Write analyses more audio and reports whether it contained voice.
func (d *Detector) Write(pcm []int16) bool {
	d.rest = append(d.rest, pcm...)
	heard := false
	used := 0
	for ; len(d.rest)-used >= d.size; used += d.size {
		heard = d.window(d.rest[used:used+d.size]) || heard
	}
	d.rest = d.rest[:copy(d.rest, d.rest[used:])]
	return heard
}

func (d *Detector) window(pcm []int16) bool {
	var sum float64
	for _, s := range pcm {
		sum += float64(s) * float64(s)
	}
	level := 10 * math.Log10(sum/float64(len(pcm))/(1<<30)+1e-10)
	voice := level > max(d.floor+margin, quietest)
	if level < d.floor {
		d.floor += (level - d.floor) * 0.2
	} else {
		d.floor = min(d.floor+rise, maxFloor)
	}
	if !voice {
		d.silence += window
		if d.silence > gap {
			d.run = 0
		}
		return false
	}
	d.voiced += window
	d.run += window
	d.silence = 0
	return true
}

// Voiced is the total amount of voice.
func (d *Detector) Voiced() time.Duration { return d.voiced }

// Run is the amount of voice since the last pause.
func (d *Detector) Run() time.Duration { return d.run }

// Silence is how long no voice was heard, in audio time, so that a network that
// delivers late does not look like a pause.
func (d *Detector) Silence() time.Duration { return d.silence }
