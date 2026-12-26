package doubao

import (
	"bytes"
	"math"
	"math/rand/v2"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/audio"
)

// neutralRecording is what takes the place of a deleted voice: vowel-like
// syllables made here from a pulse train and three resonances. It is nobody's
// voice. It is the same every time.
var neutralRecording = sync.OnceValue(func() []byte {
	const (
		rate     = 24000
		seconds  = 14
		syllable = rate / 4
		pause    = rate / 12
		pitch    = 130.0
	)
	// The first three formants of five vowels.
	vowels := [][3]float64{{730, 1090, 2440}, {270, 2290, 3010}, {300, 870, 2240}, {530, 1840, 2480}, {570, 840, 2410}}
	bandwidths := [3]float64{80, 90, 120}
	random := rand.New(rand.NewPCG(1, 2))
	out := make([]float64, rate*seconds)
	var state [3][2]float64
	phase := 0.0
	for i, vowel := 0, vowels[0]; i < len(out); i++ {
		at := i % (syllable + pause)
		if at == 0 {
			vowel = vowels[random.IntN(len(vowels))]
		}
		x := 0.0
		if at < syllable {
			// The pitch falls slowly over a phrase of eight syllables.
			f := pitch * (1.1 - 0.2*float64(i%(8*(syllable+pause)))/float64(8*(syllable+pause)))
			if phase += f / rate; phase >= 1 {
				phase--
				x = 1
			}
			x += 0.005 * random.NormFloat64()
			x *= math.Sin(math.Pi * float64(at) / syllable)
		}
		for k := range state {
			r := math.Exp(-math.Pi * bandwidths[k] / rate)
			y := (1-r)*x + 2*r*math.Cos(2*math.Pi*vowel[k]/rate)*state[k][0] - r*r*state[k][1]
			state[k][1], state[k][0] = state[k][0], y
			x = y
		}
		out[i] = x
	}
	peak := 0.0
	for _, v := range out {
		peak = max(peak, math.Abs(v))
	}
	pcm := make([]int16, len(out))
	for i, v := range out {
		pcm[i] = int16(v / peak * 16000)
	}
	var b bytes.Buffer
	if err := audio.WriteWAV(&b, &audio.WAV{SampleRate: rate, Channels: 1, Samples: pcm}); err != nil {
		panic(err) // a buffer takes it
	}
	return b.Bytes()
})
