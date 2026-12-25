package vad

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const rate = 16000

func tone(d time.Duration, amplitude float64) []int16 {
	pcm := make([]int16, int(d*rate/time.Second))
	for i := range pcm {
		// Syllables: the level drops four times a second.
		env := 0.55 + 0.45*math.Sin(2*math.Pi*4*float64(i)/rate)
		pcm[i] = int16(amplitude * env * math.Sin(2*math.Pi*300*float64(i)/rate))
	}
	return pcm
}

func noise(d time.Duration, amplitude int) []int16 {
	r := rand.New(rand.NewPCG(1, 2))
	pcm := make([]int16, int(d*rate/time.Second))
	for i := range pcm {
		pcm[i] = int16(r.IntN(2*amplitude+1) - amplitude)
	}
	return pcm
}

func TestSpeechInSilence(t *testing.T) {
	d := New(rate)
	require.False(t, d.Write(make([]int16, rate)))
	require.True(t, d.Write(tone(time.Second, 5000)))
	require.InDelta(t, time.Second, d.Voiced(), float64(300*time.Millisecond))
	require.Greater(t, d.Run(), 600*time.Millisecond)
	d.Write(make([]int16, rate))
	require.InDelta(t, time.Second, d.Silence(), float64(150*time.Millisecond))
	require.Zero(t, d.Run())
}

func TestRoomNoiseBecomesBackground(t *testing.T) {
	d := New(rate)
	d.Write(noise(15*time.Second, 400)) // about -43 dB, first taken for voice
	before := d.Voiced()
	d.Write(noise(5*time.Second, 400))
	require.Equal(t, before, d.Voiced())
	require.True(t, d.Write(tone(time.Second, 8000)), "speech stands out of it")
}

func TestChunksDoNotMatter(t *testing.T) {
	pcm := append(noise(time.Second, 50), tone(time.Second, 5000)...)
	a, b := New(rate), New(rate)
	a.Write(pcm)
	for len(pcm) > 0 {
		n := min(137, len(pcm))
		b.Write(pcm[:n])
		pcm = pcm[n:]
	}
	require.Equal(t, a.Voiced(), b.Voiced())
}
