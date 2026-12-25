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
// Sources, read 2026-12-25 (vendor pages dated 2026-12-24):
//   - https://docs.volcengine.com/docs/doubao-voice/websocket-bidirectional-streaming-v3
//     (headers, binary protocol, events, session flow, parameters, errors)
//   - https://docs.volcengine.com/docs/doubao-voice/bidirectional-streaming-text-to-speech-websocket
//     (request and response fields)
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
	"net/http"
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
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/speech"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

const (
	defaultEndpoint   = "wss://openspeech.bytedance.com/api/v3/tts/bidirection"
	defaultResourceID = "seed-tts-2.0"
	namespace         = "BidirectionalTTS"
	codeNoText        = 45002001 // "No readable text!"
	cancelGrace       = 30 * time.Millisecond
)

var sampleRates = []int{8000, 16000, 22050, 24000, 32000, 44100, 48000}

// Config is the JSON of a ProviderCredential for this provider.
type Config struct {
	volc.Config
	// Model is req_params.model, used only by cloned (model 2.0) voices.
	Model string `json:"model,omitempty"`
}

func init() {
	tts.Register(volc.Provider, func(_ context.Context, raw json.RawMessage, env driver.Env) (tts.Provider, error) {
		var cfg Config
		if err := volc.Decode(raw, &cfg); err != nil {
			return nil, err
		}
		return New(cfg, env.Logger)
	})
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

func (p *Provider) startRequest(opts tts.Options) (request, error) {
	req := request{Event: evStartSession, Namespace: namespace}
	if opts.Voice == "" {
		return req, errors.New("no voice given")
	}
	if !slices.Contains(sampleRates, opts.SampleRate) {
		return req, fmt.Errorf("sample rate %d is not one of %v", opts.SampleRate, sampleRates)
	}
	speed, err := rate("speed", opts.Speed)
	if err != nil {
		return req, err
	}
	volume, err := rate("volume", opts.Volume)
	if err != nil {
		return req, err
	}
	if opts.UserID != "" {
		req.User = &struct {
			UID string `json:"uid"`
		}{opts.UserID}
	}
	additions := map[string]any{"disable_markdown_filter": true} // true: strip markdown
	if strings.HasPrefix(p.cfg.ResourceID, "seed-tts-2") || strings.HasPrefix(p.cfg.ResourceID, "seed-icl-2") {
		additions["section_id"] = uuid.NewString()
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
		return nil, &speech.Error{Kind: speech.ErrRequest, Provider: volc.Provider, Message: err.Error()}
	}
	h := http.Header{}
	h.Set("X-Api-Connect-Id", uuid.NewString())
	h.Set("X-Control-Require-Usage-Tokens-Return", "text_words")
	conn, logID, err := p.cfg.Dial(ctx, "X-Api-App-Id", h)
	if err != nil {
		return nil, err
	}
	p.log.DebugContext(ctx, "doubao tts connected", "logid", logID)

	s := &session{ctx: ctx, cfg: &p.cfg, conn: conn, logID: logID, start: start, wake: make(chan struct{}, 1)}
	// Cancelling ctx during the handshake closes the connection through ctx;
	// the stream that handles it afterwards is created once that succeeded.
	if err := s.connect(ctx); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	s.stream = speech.NewStream[tts.Event](ctx, s.release)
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
}

func (s *session) failure(kind error, message string, err error) *speech.Error {
	return &speech.Error{Kind: kind, Provider: volc.Provider, Message: message, LogID: s.logID, Err: err}
}

// ioError explains a failed read or write.
func (s *session) ioError(message string, err error) error {
	if cerr := s.ctx.Err(); cerr != nil {
		return cerr
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return s.failure(speech.ErrTimeout, message, err)
	}
	return s.failure(speech.ErrUnavailable, message, err)
}

// send and read take a parent that is not cancelled with the session, so that
// release can still send CancelSession before it closes the connection.
func (s *session) send(parent context.Context, event int, sessionID string, payload any) error {
	body := []byte("{}")
	if payload != nil {
		var err error
		if body, err = json.Marshal(payload); err != nil {
			return s.failure(speech.ErrRequest, "encoding a request", err)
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
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return response{}, s.ioError("connection lost or no answer", err)
	}
	if typ != websocket.MessageBinary {
		return response{}, s.failure(speech.ErrUnavailable, "unexpected text message: "+s.cfg.Redact(string(data[:min(len(data), 256)])), nil)
	}
	r, err := decodeResponse(data)
	if err != nil {
		return r, s.failure(speech.ErrUnavailable, "bad response", err)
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
	var e *speech.Error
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
			return s.failure(speech.ErrUnavailable, "the server cancelled the session", nil)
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
