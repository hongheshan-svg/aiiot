// Package doubao synthesises speech with Volcengine's Doubao bidirectional
// streaming synthesis API (/api/v3/tts/bidirection). Importing it registers
// "doubao".
//
// One connection serves a reply, and every piece of text written gets its own
// vendor session on it. The vendor re-segments text within a session, and for
// model 2.0 reports one sentence start per session, so this is what makes the
// Segment markers exact. For model 2.0 the sessions of a reply share a
// section_id to keep the context between sentences.
//
// # Languages
//
// Options.Language is sent as req_params.additions.explicit_language; without
// it the vendor reads Chinese and English. Model 2.0 accepts many languages,
// model 1.0 six, and a few are limited to the zh_*_uranus_bigtts voices: see
// vendorLanguage. Whether a given voice speaks a language is otherwise up to
// the vendor, which documents it per voice.
//
// Sources, read 2026-12-25 (vendor pages dated 2026-12-24):
//   - https://docs.volcengine.com/docs/doubao-voice/websocket-bidirectional-streaming-v3
//     (headers, binary protocol, events, session flow, parameters, errors)
//   - https://docs.volcengine.com/docs/doubao-voice/bidirectional-streaming-text-to-speech-websocket
//     (request and response fields, explicit_language for model 2.0)
//   - https://docs.volcengine.com/docs/doubao-voice/tone-list-3
//     (languages per voice)
//   - the vendor's protocols sample linked from the second page, read only to
//     confirm the field order of error and connection frames; no code is taken
//     from it.
package doubao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speech"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

const (
	defaultEndpoint   = "wss://openspeech.bytedance.com/api/v3/tts/bidirection"
	defaultResourceID = "seed-tts-2.0"
	namespace         = "BidirectionalTTS"
	codeNoText        = "45002001" // "No readable text!"
	cancelGrace       = 30 * time.Millisecond
	maxMessage        = 4 << 20
	// maxSpeech is the longest audio of one session, which serves a reply.
	maxSpeech      = 10 * time.Minute
	bytesPerSample = 2 // 16-bit mono PCM, the format asked for
)

// maxAudio is the size of maxSpeech at a sample rate.
func maxAudio(sampleRate int) int {
	return sampleRate * bytesPerSample * int(maxSpeech/time.Second)
}

// limits bound the connection of a session. Audio comes in small pieces; what
// the connection carries besides it, framing and events, gets an eighth more.
func limits(sampleRate int) volc.Limits {
	audio := int64(maxAudio(sampleRate))
	return volc.Limits{Message: maxMessage, Connection: audio + audio/8 + 1<<20}
}

var sampleRates = []int{8000, 16000, 22050, 24000, 32000, 44100, 48000}

// Config is the settings of a ProviderCredential for this provider, with the
// secret in volc.Config.Secret.
type Config struct {
	volc.Config
	// Model is req_params.model.
	Model string `json:"model,omitempty"`
	// CloneResourceID is the resource that speaks with cloned voices, which is
	// not the one of the vendor's own voices.
	CloneResourceID string `json:"clone_resource_id,omitempty"`
	// CloneURL is where voices are cloned.
	CloneURL string `json:"clone_url,omitempty"`
	// OverwriteOnDelete has the slot of a deleted voice trained with a neutral
	// recording of ours, which uses one of its trainings; nil means yes.
	OverwriteOnDelete *bool `json:"overwrite_on_delete,omitempty"`
}

func init() {
	tts.Register(volc.Provider, func(_ context.Context, c provider.Config, env provider.Env) (tts.Provider, error) {
		var cfg Config
		if err := provider.DecodeSettings(c.Settings, &cfg); err != nil {
			return nil, fmt.Errorf("doubao: %w", err)
		}
		cfg.Secret = volc.Secret(c.Secret)
		return New(cfg, env.Logger)
	})
}

func secureOrLoopback(u *url.URL) bool {
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback())
}

// resource is the resource that speaks with the voice: a voice the Cloner made
// has its own, any other the configured one, also one that was cloned by hand
// and set up as a preset.
func (p *Provider) resource(opts tts.Options) string {
	if opts.Cloned {
		return p.cfg.CloneResourceID
	}
	return p.cfg.ResourceID
}

// Provider opens Doubao synthesis sessions.
type Provider struct {
	cfg Config
	log *slog.Logger
}

// New validates cfg. logger may be nil.
func New(cfg Config, logger *slog.Logger) (*Provider, error) {
	if err := cfg.Prepare(defaultResourceID, defaultEndpoint); err != nil {
		return nil, err
	}
	if cfg.CloneResourceID == "" {
		cfg.CloneResourceID = defaultCloneResourceID
	}
	if cfg.CloneURL == "" {
		cfg.CloneURL = defaultCloneURL
	}
	if u, err := url.Parse(cfg.CloneURL); err != nil || u.Host == "" || u.User != nil || !secureOrLoopback(u) {
		return nil, errors.New("doubao: clone_url must be an https URL, or http on the loopback interface")
	}
	if strings.ContainsAny(cfg.CloneResourceID, " \t\r\n") {
		return nil, errors.New("doubao: clone_resource_id contains whitespace")
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Provider{cfg: cfg, log: logger}, nil
}

type audioParams struct {
	Format       string `json:"format"`
	SampleRate   int    `json:"sample_rate"`
	SpeechRate   int    `json:"speech_rate,omitempty"`
	LoudnessRate int    `json:"loudness_rate,omitempty"`
}

type reqParams struct {
	Text        string       `json:"text,omitempty"`
	Speaker     string       `json:"speaker,omitempty"`
	Model       string       `json:"model,omitempty"`
	AudioParams *audioParams `json:"audio_params,omitempty"`
	Additions   string       `json:"additions,omitempty"`
}

type request struct {
	User *struct {
		UID string `json:"uid"`
	} `json:"user,omitempty"`
	Event     int       `json:"event"`
	Namespace string    `json:"namespace"`
	ReqParams reqParams `json:"req_params"`
}

// rate maps a multiplier to the vendor's scale: -50 is half, 100 is double.
func rate(name string, v float64) (int, error) {
	if v == 0 {
		return 0, nil
	}
	if !(v >= 0.5 && v <= 2) {
		return 0, fmt.Errorf("%s %v is outside 0.5 to 2", name, v)
	}
	return int(math.Round((v - 1) * 100)), nil
}

// languages maps a primary language subtag to additions.explicit_language.
var languages = map[string]string{
	"ar": "ar", "cmn": "zh-cn", "cs": "cs", "da": "da", "de": "de", "el": "el",
	"en": "en", "es": "es-mx", "fi": "fi", "fil": "fil", "fr": "fr", "hi": "hi",
	"hu": "hu", "id": "id", "it": "it", "ja": "ja", "ko": "ko", "ms": "ms",
	"nb": "no", "nl": "nl", "nn": "no", "no": "no", "pl": "pl", "pt": "pt-br",
	"ro": "ro", "ru": "ru", "sv": "sv", "th": "th", "tl": "fil", "tr": "tr",
	"uk": "uk", "vi": "vi", "zh": "zh-cn",
}

var (
	// model1Languages is what voices of model 1.0 accept.
	model1Languages = []string{"zh-cn", "en", "ja", "es-mx", "id", "pt-br"}
	// multilingualOnly is documented for the zh_*_uranus_bigtts voices alone.
	multilingualOnly = []string{"cs", "da", "el", "es-es", "fi", "hi", "hu", "nl", "no", "ro", "uk"}
)

// vendorLanguage maps a BCP 47 tag for the configured model and the voice. The
// empty result sends no language: the vendor then reads Chinese and English.
func (p *Provider) vendorLanguage(tag, voice string) (string, error) {
	return p.languageFor(tag, tts.Options{Voice: voice})
}

// languageFor is vendorLanguage for the voice of a session, cloned or not.
func (p *Provider) languageFor(tag string, opts tts.Options) (string, error) {
	voice := opts.Voice
	if tag == "" {
		return "", nil
	}
	base, region, err := speech.ParseLanguage(volc.Provider, tag)
	if err != nil {
		return "", err
	}
	v := languages[base]
	switch {
	// Chinese of Hong Kong and Macau is normally spoken as Cantonese, which the
	// vendor offers only as a dialect of some voices.
	case base == "zh" && (region == "HK" || region == "MO"):
		v = ""
	case base == "es" && region == "ES":
		v = "es-es"
	case base == "pt" && region == "PT":
		v = "pt"
	}
	resource := p.resource(opts)
	model1 := strings.HasPrefix(resource, "seed-tts-1") || strings.HasPrefix(resource, "seed-icl-1")
	// What a cloned voice speaks follows from its recording.
	multilingual := opts.Cloned || strings.HasPrefix(voice, "zh_") && strings.HasSuffix(voice, "_uranus_bigtts")
	if v == "" || (model1 && !slices.Contains(model1Languages, v)) || (!multilingual && slices.Contains(multilingualOnly, v)) {
		return "", speech.UnsupportedLanguage(volc.Provider, tag)
	}
	return v, nil
}

func (p *Provider) startRequest(opts tts.Options) (request, error) {
	req := request{Event: evStartSession, Namespace: namespace}
	language, err := p.languageFor(opts.Language, opts)
	if err != nil {
		return req, err
	}
	invalid := func(err error) error {
		return &provider.Error{Kind: provider.KindInvalidRequest, Provider: volc.Provider, Message: err.Error()}
	}
	if opts.Voice == "" {
		return req, invalid(errors.New("no voice given"))
	}
	if !slices.Contains(sampleRates, opts.SampleRate) {
		return req, invalid(fmt.Errorf("sample rate %d is not one of %v", opts.SampleRate, sampleRates))
	}
	speed, err := rate("speed", opts.Speed)
	if err != nil {
		return req, invalid(err)
	}
	volume, err := rate("volume", opts.Volume)
	if err != nil {
		return req, invalid(err)
	}
	if opts.UserID != "" {
		req.User = &struct {
			UID string `json:"uid"`
		}{opts.UserID}
	}
	additions := map[string]any{"disable_markdown_filter": true} // true: strip markdown
	if r := p.resource(opts); strings.HasPrefix(r, "seed-tts-2") || strings.HasPrefix(r, "seed-icl-2") {
		additions["section_id"] = uuid.NewString()
	}
	if language != "" {
		additions["explicit_language"] = language
	}
	encoded, err := json.Marshal(additions)
	if err != nil {
		return req, err
	}
	req.ReqParams = reqParams{
		Speaker: opts.Voice,
		Model:   p.cfg.Model,
		AudioParams: &audioParams{
			Format: "pcm", SampleRate: opts.SampleRate, SpeechRate: speed, LoudnessRate: volume,
		},
		Additions: string(encoded),
	}
	return req, nil
}

// Open connects and waits for the vendor to accept the connection.
func (p *Provider) Open(ctx context.Context, opts tts.Options) (tts.Session, error) {
	start, err := p.startRequest(opts)
	if err != nil {
		return nil, err
	}
	h := http.Header{}
	h.Set("X-Api-Connect-Id", uuid.NewString())
	h.Set("X-Control-Require-Usage-Tokens-Return", "*")
	// The resource is named when connecting, so a session of a cloned voice
	// has its own connection settings.
	cfg := p.cfg
	cfg.ResourceID = p.resource(opts)
	conn, logID, err := cfg.Dial(ctx, "X-Api-App-Id", h, limits(opts.SampleRate))
	if err != nil {
		return nil, err
	}
	p.log.DebugContext(ctx, "doubao tts connected", "logid", logID)

	s := &session{ctx: ctx, cfg: &cfg, conn: conn, logID: logID, start: start, wake: make(chan struct{}, 1)}
	// Cancelling ctx during the handshake closes the connection through ctx;
	// the stream that handles it afterwards is created once that succeeded.
	if err := s.connect(ctx); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	s.stream = speech.NewStream[tts.Event](ctx, volc.Provider, s.release)
	go s.run()
	return s, nil
}

type session struct {
	ctx    context.Context
	cfg    *Config
	conn   *websocket.Conn
	stream *speech.Stream[tts.Event]
	logID  string
	start  request // StartSession, the same for every piece

	wake chan struct{} // signalled when queue or finished change

	mu       sync.Mutex
	queue    []string
	finished bool
	active   string // id of the running vendor session

	chars atomic.Int64
	audio int // bytes of audio received; only the producer uses it
}

func (s *session) failure(kind provider.ErrorKind, message string, err error) *provider.Error {
	err = s.cfg.Cleaned(err)
	return &provider.Error{Kind: kind, Provider: volc.Provider, Message: message, LogID: s.logID, Err: err}
}

// ioError explains a failed read or write.
func (s *session) ioError(message string, err error) error {
	if cerr := s.ctx.Err(); cerr != nil {
		return provider.ContextError(volc.Provider, cerr)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return s.failure(provider.KindTimeout, message, err)
	}
	return s.failure(provider.KindUnavailable, message, err)
}

// send and read take a parent that is not cancelled with the session, so that
// release can still send CancelSession before it closes the connection.
func (s *session) send(parent context.Context, event int, sessionID string, payload any) error {
	body := []byte("{}")
	if payload != nil {
		var err error
		if body, err = json.Marshal(payload); err != nil {
			return s.failure(provider.KindInvalidRequest, "encoding a request", err)
		}
	}
	ctx, cancel := context.WithTimeout(parent, s.cfg.ResponseTimeout())
	defer cancel()
	if err := s.conn.Write(ctx, websocket.MessageBinary, encodeRequest(event, sessionID, body)); err != nil {
		return s.ioError("sending failed", err)
	}
	return nil
}

type status struct {
	StatusCode int    `json:"status_code"`
	Message    string `json:"message"`
	Usage      *struct {
		TextWords int `json:"text_words"`
	} `json:"usage"`
}

// read returns the next server frame; failure frames become errors.
func (s *session) read(parent context.Context) (response, error) {
	ctx, cancel := context.WithTimeout(parent, s.cfg.ResponseTimeout())
	defer cancel()
	typ, data, err := s.conn.Read(ctx)
	if err != nil {
		if message, ok := limits(s.start.ReqParams.AudioParams.SampleRate).TooLarge(err); ok {
			return response{}, s.failure(provider.KindBadResponse, message, nil)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return response{}, s.ioError("connection lost or no answer", err)
	}
	if typ != websocket.MessageBinary {
		return response{}, s.failure(provider.KindBadResponse, "unexpected text message: "+s.cfg.Redact(string(data[:min(len(data), 256)])), nil)
	}
	r, err := decodeResponse(data)
	if err != nil {
		return r, s.failure(provider.KindBadResponse, "bad response", err)
	}
	if r.msgType == msgError || r.event == evConnectionFailed || r.event == evSessionFailed {
		var st status
		message := string(r.payload)
		if json.Unmarshal(r.payload, &st) == nil && st.Message != "" {
			message = st.Message
		}
		if st.StatusCode == 0 {
			st.StatusCode = r.code
		}
		return r, s.cfg.Failure(st.StatusCode, message, s.logID)
	}
	return r, nil
}

func (s *session) connect(ctx context.Context) error {
	if err := s.send(ctx, evStartConnection, "", nil); err != nil {
		return err
	}
	for {
		r, err := s.read(ctx)
		if err != nil {
			return err
		}
		if r.event == evConnectionStarted {
			return nil
		}
	}
}

func (s *session) setActive(id string) {
	s.mu.Lock()
	s.active = id
	s.mu.Unlock()
}

// release runs on cancellation or Close. It asks the vendor to drop the running
// session, without waiting for an answer, and closes the connection.
func (s *session) release() {
	s.mu.Lock()
	active := s.active
	s.mu.Unlock()
	if active != "" {
		ctx, cancel := context.WithTimeout(context.Background(), cancelGrace)
		defer cancel()
		_ = s.conn.Write(ctx, websocket.MessageBinary, encodeRequest(evCancelSession, active, []byte("{}")))
	}
	_ = s.conn.CloseNow()
}

// next waits for the next piece; ok is false when there is none to come.
func (s *session) next() (text string, ok bool) {
	for {
		select {
		case <-s.stream.Done():
			return "", false
		default:
		}
		s.mu.Lock()
		if len(s.queue) > 0 {
			text, s.queue = s.queue[0], s.queue[1:]
			s.mu.Unlock()
			return text, true
		}
		finished := s.finished
		s.mu.Unlock()
		if finished {
			return "", false
		}
		select {
		case <-s.wake:
		case <-s.stream.Done():
		}
	}
}

func (s *session) run() {
	err := s.speak()
	s.stream.End(err)
	if errors.Is(err, io.EOF) {
		// A courteous goodbye; nobody waits for it.
		bg := context.Background()
		if s.send(bg, evFinishConnection, "", nil) == nil {
			if r, err := s.read(bg); err == nil && r.event == evConnectionFinished {
				_ = s.conn.Close(websocket.StatusNormalClosure, "")
			}
		}
	}
	_ = s.conn.CloseNow()
}

func speakable(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
}

func (s *session) speak() error {
	for index := 0; ; index++ {
		text, ok := s.next()
		if !ok {
			select {
			case <-s.stream.Done():
				return speech.ErrClosed
			default:
				return io.EOF
			}
		}
		if !s.stream.Emit(tts.Event{Type: tts.Segment, Index: index, Text: text}) {
			return speech.ErrClosed
		}
		// Punctuation or emoji alone has nothing to say.
		if !speakable(text) {
			continue
		}
		if err := s.piece(index, text); err != nil {
			return err
		}
	}
}

// piece runs one vendor session: StartSession, TaskRequest, FinishSession, then
// audio until SessionFinished.
func (s *session) piece(index int, text string) error {
	bg := context.Background()
	id := uuid.NewString()
	if err := s.send(bg, evStartSession, id, s.start); err != nil {
		return err
	}
	if err := s.await(id, evSessionStarted, nil); err != nil {
		return err
	}
	s.setActive(id)
	defer s.setActive("")

	n := utf8.RuneCountInString(text)
	task := request{User: s.start.User, Event: evTaskRequest, Namespace: namespace, ReqParams: reqParams{Text: text}}
	if err := s.send(bg, evTaskRequest, id, task); err != nil {
		return err
	}
	s.chars.Add(int64(n))
	if err := s.send(bg, evFinishSession, id, nil); err != nil {
		return err
	}

	var assembler audio.SampleAssembler
	err := s.await(id, evSessionFinished, func(r response) error {
		if r.event == evTTSResponse && r.msgType == msgAudioResponse {
			// Compressed audio may be far larger than what came.
			limit := maxAudio(s.start.ReqParams.AudioParams.SampleRate)
			if s.audio += len(r.payload); s.audio > limit {
				return s.failure(provider.KindBadResponse, (&egress.LimitError{What: "the audio of the reply", Limit: int64(limit)}).Error(), nil)
			}
			if pcm := assembler.Append(nil, r.payload); len(pcm) > 0 {
				if !s.stream.Emit(tts.Event{Type: tts.Audio, Index: index, PCM: pcm}) {
					return speech.ErrClosed
				}
			}
		}
		if r.event == evSessionFinished {
			var st status
			if json.Unmarshal(r.payload, &st) == nil {
				if st.StatusCode != 0 && st.StatusCode != 20000000 {
					return s.cfg.Failure(st.StatusCode, st.Message, s.logID)
				}
				if st.Usage != nil && st.Usage.TextWords > 0 {
					s.chars.Add(int64(st.Usage.TextWords - n))
				}
			}
		}
		return nil
	})
	var e *provider.Error
	if errors.As(err, &e) && e.Code == codeNoText {
		return nil // the vendor found nothing to say; go on with the next piece
	}
	return err
}

// await reads frames of session id until the event want, passing each to on.
func (s *session) await(id string, want int, on func(response) error) error {
	for {
		r, err := s.read(context.Background())
		if err != nil {
			return err
		}
		if r.id != id {
			continue
		}
		if r.event == evSessionCanceled {
			return s.failure(provider.KindUnavailable, "the server cancelled the session", nil)
		}
		if on != nil {
			if err := on(r); err != nil {
				return err
			}
		}
		if r.event == want {
			return nil
		}
	}
}

func (s *session) usable() error {
	err := s.stream.Err()
	if errors.Is(err, io.EOF) || (err == nil && s.finished) {
		return speech.ErrFinished
	}
	return err
}

func (s *session) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *session) Write(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.usable(); err != nil {
		return err
	}
	if strings.TrimSpace(text) != "" {
		s.queue = append(s.queue, text)
		s.signal()
	}
	return nil
}

func (s *session) Finish() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.usable(); err != nil {
		if errors.Is(err, speech.ErrFinished) {
			return nil
		}
		return err
	}
	s.finished = true
	s.signal()
	return nil
}

func (s *session) Recv() (tts.Event, error) { return s.stream.Recv() }

func (s *session) Usage() tts.Usage { return tts.Usage{Characters: int(s.chars.Load())} }

func (s *session) Close() error { return s.stream.Close() }
