package api_test

import (
	"bytes"
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"mime/multipart"
	"net/textproto"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/enrolment"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

// pitchEmbedder tells voices apart by their pitch, so that a tone stands for a
// person: the same pitch gives the same voiceprint.
type pitchEmbedder struct {
	mu    sync.Mutex
	down  bool
	model string
}

func (p *pitchEmbedder) set(down bool, model string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down, p.model = down, model
}

func (p *pitchEmbedder) Model(context.Context) (speaker.Model, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.down {
		return speaker.Model{}, errors.New("down")
	}
	name := p.model
	if name == "" {
		name = "pitch-1"
	}
	return speaker.Model{Name: name, Thresholds: speaker.Thresholds{Accept: 0.6, Margin: 0.05, Adult: 0.7,
		Family: 0.6, Same: 0.6, Similar: 0.7}}, nil
}

func (p *pitchEmbedder) Embed(ctx context.Context, a speaker.Audio) (speaker.Embedding, error) {
	m, err := p.Model(ctx)
	if err != nil {
		return speaker.Embedding{}, err
	}
	crossings, loud := 0, 0
	for i := 1; i < len(a.PCM); i++ {
		if a.PCM[i] > 2000 || a.PCM[i] < -2000 {
			loud++
		}
		if a.PCM[i-1] < 0 && a.PCM[i] >= 0 && a.PCM[i] > 200 {
			crossings++
		}
	}
	hertz := float64(crossings) * float64(a.SampleRate) / float64(max(loud, 1)) * 0.75
	v := make(speaker.Vector, 32)
	v[int(math.Round(hertz/150))%32] = 1
	return speaker.Embedding{Model: m, Vector: v}, nil
}

// voiceprints makes the service of a test server; without a fake the server
// looks for a speaker service of the tenant, which it does not have.
func voiceprints(e *pitchEmbedder, faked bool) func(*infra.Infra) voiceprint.Service {
	return func(i *infra.Infra) voiceprint.Service {
		if !faked {
			return enrolment.New(i.Store, i.Sealer, i.Bus, enrolment.NewServices(i), nil, i.Log)
		}
		return enrolment.New(i.Store, i.Sealer, i.Bus, nil, e, i.Log)
	}
}

// wav is a recording of a tone of the pitch between two pauses.
func wav(t testing.TB, rate, pitch int, seconds float64) []byte {
	t.Helper()
	samples := make([]int16, int(seconds*float64(rate)))
	for i := range samples {
		if i > rate/4 && i < len(samples)-rate/4 {
			samples[i] = int16(9000 * math.Sin(2*math.Pi*float64(pitch)*float64(i)/float64(rate)))
		}
	}
	return wavOf(t, rate, samples)
}

// noise is a recording in which nothing stands out from the noise.
func noise(t testing.TB) []byte {
	samples := make([]int16, 3*16000)
	for i := range samples {
		samples[i] = int16(rand.N(2001) - 1000)
	}
	return wavOf(t, 16000, samples)
}

func wavOf(t testing.TB, rate int, samples []int16) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, audio.WriteWAV(&b, &audio.WAV{SampleRate: rate, Channels: 1, Samples: samples}))
	return b.Bytes()
}

// enrolForm is the body of an enrolment.
func enrolForm(t testing.TB, consent string, recordings ...[]byte) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for i, r := range recordings {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="recordings"; filename="`+string(rune('a'+i))+`.wav"`)
		h.Set("Content-Type", "audio/wav")
		part, err := m.CreatePart(h)
		require.NoError(t, err)
		_, err = part.Write(r)
		require.NoError(t, err)
	}
	require.NoError(t, m.WriteField("consent", consent))
	require.NoError(t, m.Close())
	return b.Bytes(), m.FormDataContentType()
}

func (a app) enrol(t *testing.T, member string, pitch int) apitest.Response {
	t.Helper()
	one := wav(t, 16000, pitch, 3)
	body, contentType := enrolForm(t, "true", one, one, one)
	return a.do("PUT", "/members/"+member+"/voiceprint", body, "Content-Type", contentType)
}
