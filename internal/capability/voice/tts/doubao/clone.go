package doubao

// Voice cloning 2.0, the V3 HTTP API.
//
// Sources, read 2026-12-27:
//   - https://docs.volcengine.com/docs/doubao-voice/tone-training-http (training)
//   - https://docs.volcengine.com/docs/doubao-voice/tone-query-http (status)
//   - https://docs.volcengine.com/docs/doubao-voice/sound-replica-api-v3
//     (error codes, resource ids of synthesis)
//   - https://docs.volcengine.com/docs/doubao-voice/sound-replication-ord-erin-gand-usage-guide
//     (slots; a bought one can be trained 15 times)
//
// The documents describe no call that deletes a voice, so DeleteClone says so.
// A voice stays in its speaker id until that is trained again.
//
// Not verified against the vendor: all of it. In particular whether an
// application of the old console may call these with its access token, and
// that the status of a speaker id that is being trained again never shows the
// voice it held before.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speech"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

const (
	defaultCloneURL        = "https://openspeech.bytedance.com"
	defaultCloneResourceID = "seed-icl-2.0"
	// maxCloneAnswer bounds an answer: a few fields and a link.
	maxCloneAnswer = 64 << 10
)

// cloneLanguages maps a primary language subtag to the vendor's number.
var cloneLanguages = map[string]int{
	"zh": 0, "cmn": 0, "en": 1, "ja": 2, "es": 3, "id": 4, "pt": 5, "de": 6, "fr": 7, "ko": 8,
	"it": 9, "th": 10, "vi": 11, "ru": 12, "fil": 13, "tl": 13, "ms": 14, "ar": 15, "pl": 19,
	"tr": 20, "sv": 21,
}

func cloneLanguage(tag string) (int, bool) {
	base, region, err := speech.ParseLanguage(volc.Provider, tag)
	if err != nil {
		return 0, false
	}
	n, ok := cloneLanguages[base]
	switch {
	case base == "es" && region == "MX":
		n = 16
	case base == "pt" && region == "BR":
		n = 17
	}
	return n, ok
}

// NeedsSlots implements tts.Cloner: speaker ids are bought.
func (p *Provider) NeedsSlots() bool { return true }

// CloneLanguage implements tts.Cloner.
func (p *Provider) CloneLanguage(tag string) bool {
	_, ok := cloneLanguage(tag)
	return ok
}

type cloneAnswer struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Status    int    `json:"status"`
	Trainings *int   `json:"available_training_times"`
}

// The status numbers of the vendor.
const (
	statusNotFound = 0
	statusTraining = 1
	statusSuccess  = 2
	statusFailed   = 3
	statusActive   = 4
)

// Error codes of the vendor that speak about the recording.
var (
	unusableCodes = map[int]bool{45001101: true, 45001102: true, 45001104: true, 45001105: true, 45001108: true,
		45001109: true, 45001112: true, 45001113: true, 45001114: true, 45001122: true}
	rejectedCodes = map[int]bool{45001124: true, 45001125: true, 45001127: true, 45001128: true}
)

const (
	codeSpeakerUnknown = 45001107
	codeTrainingsUsed  = 45001123
)

// CreateClone implements tts.Cloner.
func (p *Provider) CreateClone(ctx context.Context, req tts.CloneRequest) (tts.CloneStatus, error) {
	language, ok := cloneLanguage(req.Language)
	if !ok {
		return tts.CloneStatus{}, speech.UnsupportedLanguage(volc.Provider, req.Language)
	}
	body := map[string]any{
		"speaker_id": req.Speaker,
		"audio":      map[string]any{"data": base64.StdEncoding.EncodeToString(req.WAV), "format": "wav"},
		"language":   language,
	}
	a, err := p.call(ctx, "/api/v3/tts/voice_clone", body)
	if err != nil {
		return tts.CloneStatus{}, err
	}
	switch {
	case a.Code == codeSpeakerUnknown || a.Code == codeTrainingsUsed:
		return tts.CloneStatus{}, tts.ErrSlotUnusable
	case unusableCodes[a.Code]:
		return tts.CloneStatus{State: tts.CloneFailed, Failure: tts.CloneAudioUnusable, TrainingsLeft: -1}, nil
	case rejectedCodes[a.Code]:
		return tts.CloneStatus{State: tts.CloneFailed, Failure: tts.CloneRejected, TrainingsLeft: -1}, nil
	case a.failure != nil:
		return tts.CloneStatus{}, a.failure
	}
	return a.status(), nil
}

// CloneStatus implements tts.Cloner.
func (p *Provider) CloneStatus(ctx context.Context, speaker string) (tts.CloneStatus, error) {
	a, err := p.call(ctx, "/api/v3/tts/get_voice", map[string]any{"speaker_id": speaker})
	if err != nil {
		return tts.CloneStatus{}, err
	}
	if a.Code == codeSpeakerUnknown {
		return tts.CloneStatus{}, tts.ErrSlotUnusable
	}
	if a.failure != nil {
		return tts.CloneStatus{}, a.failure
	}
	return a.status(), nil
}

// DeleteClone implements tts.Cloner. The vendor documents no deletion, so the
// speaker id is trained again with a recording of nobody, if the set-up wants
// that and the slot can still be trained.
func (p *Provider) DeleteClone(ctx context.Context, speaker string) error {
	if o := p.cfg.OverwriteOnDelete; o != nil && !*o {
		return tts.ErrCloneKept
	}
	a, err := p.call(ctx, "/api/v3/tts/get_voice", map[string]any{"speaker_id": speaker})
	switch {
	case err != nil:
		return err
	case a.Code == codeSpeakerUnknown:
		return tts.ErrCloneKept
	case a.failure != nil:
		return a.failure
	}
	switch {
	case a.Status == statusNotFound:
		return nil
	case a.Status == statusTraining:
		// What it learns now would come after the overwriting: ask again later.
		return &provider.Error{Kind: provider.KindUnavailable, Provider: volc.Provider, Message: "the voice is still training"}
	case a.Status == statusActive || a.Trainings != nil && *a.Trainings <= 0:
		return tts.ErrCloneKept
	}
	status, err := p.CreateClone(ctx, tts.CloneRequest{Speaker: speaker, WAV: neutralRecording(), Language: "zh"})
	switch {
	case errors.Is(err, tts.ErrSlotUnusable):
		return tts.ErrCloneKept
	case err != nil:
		return err
	case status.State == tts.CloneFailed:
		return tts.ErrCloneKept
	}
	return nil
}

type answer struct {
	cloneAnswer
	// failure is set when the call did not succeed.
	failure *provider.Error
}

func (a answer) status() tts.CloneStatus {
	out := tts.CloneStatus{State: tts.CloneTraining, TrainingsLeft: -1}
	if a.Trainings != nil {
		out.TrainingsLeft = max(*a.Trainings, 0)
	}
	switch a.Status {
	case statusSuccess, statusActive:
		out.State = tts.CloneReady
	case statusFailed:
		out.State, out.Failure = tts.CloneFailed, tts.CloneProviderError
	case statusNotFound:
		out.Absent = true
	case statusTraining:
	}
	return out
}

// call makes one request. An error means that there is no answer of the
// vendor; a refusal is in the answer's failure.
func (p *Provider) call(ctx context.Context, path string, body any) (answer, error) {
	var out answer
	raw, err := json.Marshal(body)
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(egress.WithLimits(ctx, egress.Limits{Response: maxCloneAnswer}), p.cfg.ResponseTimeout())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(p.cfg.CloneURL, "/")+path, bytes.NewReader(raw))
	if err != nil {
		return out, fmt.Errorf("doubao: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Request-Id", uuid.NewString())
	if p.cfg.AppID == "" {
		req.Header.Set("X-Api-Key", string(p.cfg.Secret))
	} else {
		req.Header.Set("X-Api-App-Key", p.cfg.AppID)
		req.Header.Set("X-Api-Access-Key", string(p.cfg.Secret))
	}
	fail := func(kind provider.ErrorKind, message string, cause error) *provider.Error {
		return &provider.Error{Kind: kind, Provider: volc.Provider, Message: message, Err: cause}
	}
	resp, err := p.cfg.Egress.Or().Client().Do(req)
	if err != nil {
		switch {
		case egress.Refused(err):
			return out, fail(provider.KindInvalidRequest, "connect failed", err)
		case ctx.Err() != nil:
			return out, fail(provider.KindTimeout, "no answer", ctx.Err())
		}
		return out, fail(provider.KindUnavailable, "connect failed", p.cfg.Cleaned(err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxCloneAnswer))
	if err != nil {
		return out, fail(provider.KindUnavailable, "the answer broke off", nil)
	}
	decoded := json.Unmarshal(b, &out.cloneAnswer)
	ok := resp.StatusCode == http.StatusOK && (out.Code == 0 || out.Code == 20000000)
	if ok && decoded == nil {
		return out, nil
	}
	if ok {
		return out, fail(provider.KindBadResponse, "bad response", nil)
	}
	e := p.cfg.Failure(out.Code, out.Message, resp.Header.Get("X-Tt-Logid"))
	if out.Code == 0 || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		e.Kind, e.Status = provider.KindForStatus(resp.StatusCode), resp.StatusCode
	}
	out.failure = e
	return out, nil
}

var _ tts.Cloner = (*Provider)(nil)
