package voice

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

const (
	sampleRate = 24000
	// maxSample ends a sample that the vendor does not end.
	maxSample = 60 * sampleRate
)

// CloneOpener returns how the platform, which imports no capability, opens the
// synthesisers that clone voices.
func CloneOpener(env provider.Env) core.CloneOpener {
	return func(ctx context.Context, name string, settings []byte, secret string) (core.CloneVendor, error) {
		p, err := tts.Open(ctx, name, provider.Config{Settings: settings, Secret: secret}, env)
		if err != nil {
			return nil, err
		}
		c, ok := p.(tts.Cloner)
		if !ok {
			return nil, nil
		}
		return cloneVendor{c, p}, nil
	}
}

type cloneVendor struct {
	tts.Cloner
	p tts.Provider
}

func (v cloneVendor) Sample(ctx context.Context, speaker, language, text string) ([]byte, error) {
	session, err := v.p.Open(ctx, tts.Options{Voice: speaker, Cloned: true, Language: language, SampleRate: sampleRate})
	if err != nil {
		return nil, err
	}
	defer session.Close()
	if err := session.Write(text); err != nil {
		return nil, err
	}
	if err := session.Finish(); err != nil {
		return nil, err
	}
	var pcm []int16
	for {
		ev, err := session.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		pcm = append(pcm, ev.PCM...)
		if len(pcm) > maxSample {
			return nil, errors.New("voice: the sample does not end")
		}
	}
	if len(pcm) == 0 {
		return nil, errors.New("voice: the sample is empty")
	}
	var b bytes.Buffer
	err = audio.WriteWAV(&b, &audio.WAV{SampleRate: sampleRate, Channels: 1, Samples: pcm})
	return b.Bytes(), err
}
