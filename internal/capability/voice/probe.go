package voice

// Connection tests of services: one small real call each.

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

const (
	probeTimeout = 25 * time.Second
	// probeTokens leaves a model that reasons room to answer.
	probeTokens  = 512
	maxProbeText = 200
)

// Probe tests a set-up with one small real call. The answer carries no secret.
func Probe(ctx context.Context, kind service.Kind, name string, cfg service.Config, env driver.Env,
	in serviceconf.ProbeInput,
) serviceconf.ProbeResult {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	start := time.Now()
	var out serviceconf.ProbeResult
	err := probe(ctx, kind, name, cfg, env, in, &out)
	out.Duration = time.Since(start)
	if err != nil {
		reason, message := provider.Classify(err)
		if ctx.Err() != nil {
			reason = service.Timeout
		}
		out.Reason, out.Message, out.Audio, out.Text = reason, service.Clean(message, cfg.Secret), nil, ""
	}
	// A model may repeat anything.
	out.Text = service.Clean(out.Text, cfg.Secret)
	if r := []rune(out.Text); len(r) > maxProbeText {
		out.Text = string(r[:maxProbeText])
	}
	return out
}

func probe(ctx context.Context, kind service.Kind, name string, cfg service.Config, env driver.Env,
	in serviceconf.ProbeInput, out *serviceconf.ProbeResult,
) error {
	d, described := service.Lookup(kind, name)
	if !described || !d.Testable {
		return &service.Failure{Reason: service.Unsupported}
	}
	vendor := provider.Config(cfg)
	invalid := func(err error) error { return &service.Failure{Reason: service.Invalid, Err: err} }
	chinese := strings.HasPrefix(in.Language, "zh") || in.Language == ""
	switch kind {
	case service.ASR:
		p, err := asr.Open(ctx, name, vendor, env)
		if err != nil {
			return invalid(err)
		}
		pcm := in.Audio
		if len(pcm) == 0 {
			pcm = sampleSound()
		}
		out.Text, _, out.First, err = recognize(ctx, p, in.Language, pcm)
		out.TooSlow = beyondBudget(kind, out.First)
		return err
	case service.TTS:
		p, err := tts.Open(ctx, name, vendor, env)
		if err != nil {
			return invalid(err)
		}
		say := "Hello, this is a test of the voice."
		if chinese {
			say = "你好，这是一段语音合成测试。"
		}
		voice := in.Voice
		if voice == "" {
			voice = d.SampleVoice
		}
		out.Audio, _, out.First, err = synthesize(ctx, p, tts.Options{Voice: voice, Language: in.Language, SampleRate: TryRate}, say)
		out.TooSlow = beyondBudget(kind, out.First)
		if err == nil && len(out.Audio) == 0 {
			err = &provider.Error{Kind: provider.KindBadResponse, Provider: name, Message: "no audio came"}
		}
		return err
	case service.LLM, service.Vision:
		p, err := llm.Open(ctx, name, vendor, env)
		if err != nil {
			return invalid(err)
		}
		message := llm.Message{Role: llm.RoleUser, Text: "Reply with the single word OK."}
		if kind == service.Vision {
			message.Text = "Which colour is this picture? Reply with one word."
			message.Images = []llm.Image{{MediaType: "image/png", Data: samplePicture()}}
		}
		asked := time.Now()
		resp, err := p.Stream(ctx, llm.Request{Messages: []llm.Message{message}, MaxTokens: probeTokens}, func(string) error {
			if out.First == 0 {
				out.First = max(time.Since(asked), 1)
			}
			return nil
		})
		out.TooSlow = kind == service.LLM && beyondBudget(kind, out.First)
		if err != nil {
			return err
		}
		out.Text = strings.TrimSpace(resp.Message.Text)
		return nil
	case service.Speaker:
		p, err := speaker.Open(ctx, name, vendor, env)
		if err != nil {
			return invalid(err)
		}
		pcm := in.Audio
		if len(pcm) == 0 {
			pcm = sampleSound()
		}
		e, err := p.Embed(ctx, speaker.Audio{PCM: pcm, SampleRate: asr.SampleRate})
		if err == nil && len(e.Vector) == 0 {
			err = &provider.Error{Kind: provider.KindBadResponse, Provider: name, Message: "an empty result"}
		}
		return err
	case service.SMS, service.Email, service.Push:
		return serviceconf.ProbeNotify(ctx, kind, name, cfg, env, in)
	}
	return errors.New("voice: unknown kind of service")
}

// sampleSound is the built-in sample: three vowel-like tones made here, so that
// no recording of anybody is shipped. A recogniser may hear no words in it; the
// test then shows that the service takes the key and the audio.
func sampleSound() []int16 {
	const rate = asr.SampleRate
	formants := [][3]float64{{730, 1090, 2440}, {270, 2290, 3010}, {300, 870, 2240}}
	var out []int16
	for _, f := range formants {
		n := rate * 2 / 5
		for i := range n {
			t := float64(i) / rate
			var v float64
			// Harmonics of a voice pitch, loud near the formants.
			for h := 1; h*120 < rate/2; h++ {
				hz := float64(h * 120)
				var gain float64
				for k, centre := range f {
					d := (hz - centre) / 90
					gain += math.Exp(-d*d/2) / float64(k+1)
				}
				v += gain * math.Sin(2*math.Pi*hz*t)
			}
			envelope := min(1, float64(min(i, n-i))/float64(rate/50))
			out = append(out, int16(max(-32000, min(32000, v*envelope*6000))))
		}
		out = append(out, make([]int16, rate/10)...)
	}
	return out
}

// samplePicture is a red square.
func samplePicture() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 220, A: 255}), image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, img) // cannot fail into memory
	return b.Bytes()
}
