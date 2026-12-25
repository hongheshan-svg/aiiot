package audio

import (
	"fmt"
	"math"
)

// Filter design: the pass band ends at passEdge times the lower Nyquist
// frequency and the stop band starts at that Nyquist frequency, so nothing
// folds back above the noise floor of 16-bit audio.
const (
	passEdge      = 0.9
	stopbandAtten = 80.0 // dB
)

// Resampler converts a stream of mono PCM between 8, 16, 24 and 48 kHz with a
// polyphase windowed-sinc filter. The output is time-aligned with the input and
// does not depend on how the input is split into chunks. It is not safe for
// concurrent use.
type Resampler struct {
	up, down int         // reduced ratio outRate/inRate
	center   int         // filter delay at the upsampled rate
	first    []int       // per phase: offset of the first input sample used
	taps     [][]float64 // per phase: filter coefficients

	buf   []int16 // input still needed
	base  int     // stream index of buf[0]
	total int     // input samples received
	next  int     // index of the next output sample
}

// NewResampler creates a resampler. Equal rates pass samples through.
func NewResampler(inRate, outRate int) (*Resampler, error) {
	for _, r := range []int{inRate, outRate} {
		switch r {
		case 8000, 16000, 24000, 48000:
		default:
			return nil, fmt.Errorf("audio: unsupported resampling rate %d", r)
		}
	}
	a, b := inRate, outRate
	for b != 0 {
		a, b = b, a%b
	}
	r := &Resampler{up: outRate / a, down: inRate / a}
	if r.up != r.down {
		r.design(float64(inRate*r.up), float64(min(inRate, outRate))/2)
	}
	return r, nil
}

// design builds the low-pass filter running at sampling rate fs that protects
// the given Nyquist frequency.
func (r *Resampler) design(fs, nyquist float64) {
	transition := nyquist * (1 - passEdge)
	cutoff := (nyquist - transition/2) / fs // cycles per sample
	beta := 0.1102 * (stopbandAtten - 8.7)
	order := (stopbandAtten - 8) / (2.285 * 2 * math.Pi * transition / fs)
	r.center = int(math.Ceil(order / 2))

	h := make([]float64, 2*r.center+1)
	for i := range h {
		t := float64(i - r.center)
		sinc := 2 * cutoff
		if t != 0 {
			sinc = math.Sin(2*math.Pi*cutoff*t) / (math.Pi * t)
		}
		w := t / float64(r.center)
		h[i] = sinc * besselI0(beta*math.Sqrt(1-w*w)) / besselI0(beta)
	}

	r.first = make([]int, r.up)
	r.taps = make([][]float64, r.up)
	for p := range r.up {
		lo := -floorDiv(r.center-p, r.up)
		hi := floorDiv(p+r.center, r.up)
		taps := make([]float64, 0, hi-lo+1)
		var sum float64
		for k := lo; k <= hi; k++ {
			v := h[r.center+p-k*r.up]
			taps = append(taps, v)
			sum += v
		}
		for i := range taps {
			taps[i] /= sum // unity gain at DC in every phase
		}
		r.first[p], r.taps[p] = lo, taps
	}
}

// Resample consumes in and returns the output that is now computable. Some
// output is held back until later input or Flush.
func (r *Resampler) Resample(in []int16) []int16 {
	if r.up == r.down {
		return append([]int16(nil), in...)
	}
	r.buf = append(r.buf, in...)
	r.total += len(in)
	// Output n needs input up to floor((n*down+center)/up).
	end := floorDiv(r.total*r.up-r.center-1, r.down) + 1
	out := r.produce(end)
	r.discard()
	return out
}

// Flush returns the remaining output, treating the input as followed by
// silence, and resets the resampler. A stream of n input samples yields
// ceil(n*outRate/inRate) output samples in total.
func (r *Resampler) Flush() []int16 {
	if r.up == r.down {
		return nil
	}
	out := r.produce((r.total*r.up + r.down - 1) / r.down)
	r.Reset()
	return out
}

// Reset discards all state, starting a new stream.
func (r *Resampler) Reset() {
	r.buf = r.buf[:0]
	r.base, r.total, r.next = 0, 0, 0
}

// produce computes output samples from r.next up to but excluding end.
func (r *Resampler) produce(end int) []int16 {
	if end <= r.next {
		return nil
	}
	out := make([]int16, 0, end-r.next)
	for ; r.next < end; r.next++ {
		t := r.next * r.down
		taps := r.taps[t%r.up]
		start := t/r.up + r.first[t%r.up] - r.base
		var sum float64
		for i := max(0, -start); i < len(taps) && start+i < len(r.buf); i++ {
			sum += taps[i] * float64(r.buf[start+i])
		}
		out = append(out, clamp16(sum))
	}
	return out
}

// discard drops input that no later output needs.
func (r *Resampler) discard() {
	t := r.next * r.down
	drop := min(t/r.up+r.first[t%r.up]-r.base, len(r.buf))
	if drop <= 0 {
		return
	}
	r.buf = r.buf[:copy(r.buf, r.buf[drop:])]
	r.base += drop
}

// Resample converts a complete signal from inRate to outRate.
func Resample(in []int16, inRate, outRate int) ([]int16, error) {
	r, err := NewResampler(inRate, outRate)
	if err != nil {
		return nil, err
	}
	out := r.Resample(in)
	return append(out, r.Flush()...), nil
}

func clamp16(v float64) int16 {
	return int16(max(math.MinInt16, min(math.MaxInt16, math.Round(v))))
}

// floorDiv divides rounding toward negative infinity; b must be positive.
func floorDiv(a, b int) int {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// besselI0 is the zeroth-order modified Bessel function of the first kind.
func besselI0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; term > sum*1e-12; k++ {
		term *= (x / (2 * float64(k))) * (x / (2 * float64(k)))
		sum += term
	}
	return sum
}
