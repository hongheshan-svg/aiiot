package audio

import "math"

// MinDBFS is the level reported by DBFS for digital silence.
const MinDBFS = -96.0

// RMS returns the root mean square of a frame relative to full scale, from 0
// to 1. An empty frame has level 0.
func RMS(pcm []int16) float64 {
	if len(pcm) == 0 {
		return 0
	}
	var sum float64
	for _, s := range pcm {
		v := float64(s)
		sum += v * v
	}
	return math.Sqrt(sum/float64(len(pcm))) / 32768
}

// DBFS returns the RMS level of a frame in decibels relative to full scale,
// never below MinDBFS.
func DBFS(pcm []int16) float64 {
	rms := RMS(pcm)
	if rms == 0 {
		return MinDBFS
	}
	return max(MinDBFS, 20*math.Log10(rms))
}
