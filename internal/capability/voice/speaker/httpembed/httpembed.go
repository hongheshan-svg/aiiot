// Package httpembed computes voiceprints with the self-hosted service in
// services/voiceprint. Importing it registers "voiceprint".
//
// The service usually runs beside the server on a private address. The
// platform's own set-up, whose address was chosen by whoever runs the server,
// may point there; a tenant's goes through the guard of every other address a
// tenant chose, and over https only.
package httpembed

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Name is that of the provider.
const Name = "voiceprint"

const (
	rate = 16000
	// maxAudio is what the service accepts; of longer audio the start and the
	// end are sent, where a second speaker would be heard.
	maxAudio    = 30 * rate
	modelMaxAge = 30 * time.Second
	timeout     = 10 * time.Second
	maxResponse = 64 << 10
)

type settings struct {
	BaseURL string `json:"base_url"`
	// Thresholds of a model that has not been measured, or instead of the
	// measured ones. See speaker.Thresholds.
	Accept  float64 `json:"accept"`
	Margin  float64 `json:"margin"`
	Adult   float64 `json:"adult"`
	Family  float64 `json:"family"`
	Same    float64 `json:"same"`
	Similar float64 `json:"similar"`
}

type embedder struct {
	base  string
	token string
	set   settings
	guard *egress.Guard

	mu    sync.Mutex
	model speaker.Model
	asked time.Time
}

func open(_ context.Context, cfg provider.Config, _ provider.Env) (speaker.Embedder, error) {
	var s settings
	if err := provider.DecodeSettings(cfg.Settings, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", Name, err)
	}
	u, err := url.Parse(s.BaseURL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("%s: base_url must be an http or https URL", Name)
	}
	if cfg.Secret == "" {
		return nil, fmt.Errorf("%s: the token of the service is required", Name)
	}
	for _, v := range []float64{s.Accept, s.Margin, s.Adult, s.Family, s.Same, s.Similar} {
		if v < 0 || v >= 1 {
			return nil, fmt.Errorf("%s: a threshold must be from 0 to 1", Name)
		}
	}
	e := &embedder{base: strings.TrimRight(s.BaseURL, "/"), token: cfg.Secret, set: s}
	switch {
	case !cfg.Platform:
		if u.Scheme != "https" {
			return nil, fmt.Errorf("%s: base_url must use https", Name)
		}
		e.guard = egress.Default()
	case u.Scheme == "https":
		e.guard = egress.Operator()
	default:
		e.guard = egress.OperatorPrivate()
	}
	return e, nil
}

func fail(kind provider.ErrorKind, status int, err error) error {
	return &provider.Error{Kind: kind, Provider: Name, Status: status, Err: err}
}

// call makes a request and decodes the answer into out.
func (e *embedder) call(ctx context.Context, method, path string, body []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, e.base+path, bytes.NewReader(body))
	if err != nil {
		return fail(provider.KindUnavailable, 0, err)
	}
	req.Header.Set("Authorization", "Bearer "+e.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, err := e.guard.Client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return provider.ContextError(Name, ctx.Err())
		}
		return fail(provider.KindUnavailable, 0, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		// What the service says is not quoted: nothing of it is needed.
		return fail(provider.KindForStatus(res.StatusCode), res.StatusCode, errors.New("refused"))
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxResponse)).Decode(out); err != nil {
		return fail(provider.KindBadResponse, 0, errors.New("the answer cannot be read"))
	}
	return nil
}

// limits are the thresholds of a model: the measured ones, with what the
// set-up gives instead. A model that was not measured needs its own.
func (e *embedder) limits(name string) (speaker.Model, error) {
	t, known := speaker.Known(name)
	s := e.set
	for _, o := range []struct {
		to *float64
		v  float64
	}{{&t.Accept, s.Accept}, {&t.Margin, s.Margin}, {&t.Adult, s.Adult}, {&t.Family, s.Family},
		{&t.Same, s.Same}, {&t.Similar, s.Similar}} {
		if o.v > 0 {
			*o.to = o.v
		}
	}
	if !known {
		if s.Accept == 0 || s.Margin == 0 || s.Adult == 0 {
			return speaker.Model{}, fail(provider.KindInvalidRequest, 0,
				fmt.Errorf("the model %q has no measured thresholds: set accept, margin and adult", name))
		}
		if t.Family == 0 {
			t.Family = t.Accept
		}
		if t.Same == 0 {
			t.Same = t.Accept
		}
		if t.Similar == 0 {
			t.Similar = t.Adult
		}
	}
	return speaker.Model{Name: name, Thresholds: t}, nil
}

// Model implements speaker.Embedder. It asks the service now and again.
func (e *embedder) Model(ctx context.Context) (speaker.Model, error) {
	e.mu.Lock()
	m, asked := e.model, e.asked
	e.mu.Unlock()
	if m.Name != "" && time.Since(asked) < modelMaxAge {
		return m, nil
	}
	var out struct {
		Model string `json:"model"`
	}
	if err := e.call(ctx, http.MethodGet, "/v1/model", nil, &out); err != nil {
		return speaker.Model{}, err
	}
	return e.note(out.Model)
}

func (e *embedder) note(name string) (speaker.Model, error) {
	if name == "" || len(name) > 128 {
		return speaker.Model{}, fail(provider.KindBadResponse, 0, errors.New("no model named"))
	}
	m, err := e.limits(name)
	if err != nil {
		return speaker.Model{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.model, e.asked = m, time.Now()
	return m, nil
}

// Embed implements speaker.Embedder.
func (e *embedder) Embed(ctx context.Context, a speaker.Audio) (speaker.Embedding, error) {
	pcm := a.PCM
	if a.SampleRate != rate {
		r, err := audio.NewResampler(a.SampleRate, rate)
		if err != nil {
			return speaker.Embedding{}, fail(provider.KindInvalidRequest, 0, err)
		}
		pcm = r.Resample(pcm)
	}
	if len(pcm) > maxAudio {
		cut := make([]int16, 0, maxAudio)
		pcm = append(append(cut, pcm[:maxAudio/2]...), pcm[len(pcm)-maxAudio/2:]...)
	}
	body := make([]byte, 2*len(pcm))
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(body[2*i:], uint16(v))
	}
	var out struct {
		Model  string    `json:"model"`
		Vector []float32 `json:"vector"`
	}
	if err := e.call(ctx, http.MethodPost, fmt.Sprintf("/v1/embed?rate=%d", rate), body, &out); err != nil {
		return speaker.Embedding{}, err
	}
	if len(out.Vector) == 0 || len(out.Vector) > 4096 {
		return speaker.Embedding{}, fail(provider.KindBadResponse, 0, errors.New("no voiceprint in the answer"))
	}
	m, err := e.note(out.Model)
	if err != nil {
		return speaker.Embedding{}, err
	}
	return speaker.Embedding{Model: m, Vector: out.Vector}, nil
}

func init() {
	speaker.Register(Name, open)
	number := func(id, zh, en string) service.Field {
		return service.Field{ID: id, Type: service.Number, Name: service.T(zh, en)}
	}
	service.Describe(service.Provider{
		Name: Name, Kinds: []service.Kind{service.Speaker}, Testable: true,
		Title:   service.T("自建声纹服务", "Self-hosted voiceprint service"),
		Purpose: service.T("认出是家里的哪一位在说话。", "Tells which member of the family is speaking."),
		Fields: []service.Field{
			{ID: "base_url", Type: service.URL, Required: true, Schemes: []string{"https", "http"}, PlainPrivate: true,
				Name: service.T("服务地址", "Address of the service"),
				Help: service.T("品牌自己的服务必须是公网 https。平台的服务可以用内网地址的 http，这时语音在内网里不加密传输。",
					"A brand's own service needs a public https address. The platform's may use http to a private address; the audio is then unencrypted within that network.")},
			{ID: service.SecretID, Type: service.String, Secret: true, Required: true,
				Name: service.T("访问令牌", "Access token")},
			number("accept", "认人阈值", "Threshold to name a member"),
			number("margin", "认人差距", "Margin to the second"),
			number("adult", "大人权限阈值", "Threshold for adult-only actions"),
			number("family", "门锁阈值", "Threshold to pass the lock"),
			number("same", "同一人阈值", "Threshold for one speaker"),
			number("similar", "过于相似阈值", "Threshold for too similar"),
		},
	})
}
