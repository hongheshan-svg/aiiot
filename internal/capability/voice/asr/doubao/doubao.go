// Package doubao recognises speech with Volcengine's Doubao large-model
// streaming recognition API. Importing it registers "doubao".
//
// # Languages
//
// The live, optimised bidirectional mode (/api/v3/sauc/bigmodel_async) takes no
// language: its model covers Chinese, including Cantonese and other dialects,
// and English. It serves an empty language, Chinese and English. Only the
// streaming-input mode (/api/v3/sauc/bigmodel_nostream) takes audio.language,
// so every other language, and an explicit Cantonese (yue), goes there. That
// mode answers only after Finish, or after more than 15 s of audio: for short
// utterances there are no Partial and no EndOfUtterance events. See
// vendorLanguage for the accepted tags.
//
// Sources, read 2026-12-25 (vendor pages dated 2026-12-24):
//   - https://docs.volcengine.com/docs/6561/1354869
//     (headers, binary protocol, request and response fields, error codes)
//   - https://docs.volcengine.com/docs/doubao-voice/bidirectional-streaming-automatic-speech-recognition-websocket
//     (request fields, end-of-utterance detection)
//   - https://docs.volcengine.com/docs/doubao-voice/unidirectional-streaming-automatic-speech-recognition-websocket
//     (streaming-input mode and its language values)
//   - the vendor's sauc_go sample linked from the first page, read only to
//     confirm the response flags; no code is taken from it.
package doubao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speech"
)

const (
	defaultEndpoint   = "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async"
	defaultResourceID = "volc.seedasr.sauc.duration" // model 2.0, billed by the hour
	// The vendor advises 100 to 200 and finds 200 the most efficient; the
	// shorter one gets the last words out 100 ms sooner.
	defaultChunkMS = 100
	// The vendor's default is 800. The conversation confirms the end itself
	// after about 500 ms; see docs/latency.md for what the documents say about
	// the smallest value.
	defaultEndMS = 500
	minEndMS     = 200
)

// A result is the text of one utterance, sent again whenever it changes.
var limits = volc.Limits{Message: 1 << 20, Connection: 16 << 20}

// Config is the settings of a ProviderCredential for this provider, with the
// secret in volc.Config.Secret.
type Config struct {
	volc.Config
	// ChunkMS is the audio packet length, 20 to 1000; the vendor advises 100
	// to 200. Default 100.
	ChunkMS int `json:"chunk_ms,omitempty"`
	// EndWindowMS is the silence that ends an utterance, at least 200.
	// Default 500.
	EndWindowMS int `json:"end_window_ms,omitempty"`
	// EnableNonstream re-recognises each finished sentence for accuracy.
	EnableNonstream bool `json:"enable_nonstream,omitempty"`
}

func init() {
	asr.Register(volc.Provider, "Doubao (Volcano Engine)", func(_ context.Context, c provider.Config, env provider.Env) (asr.Provider, error) {
		var cfg Config
		if err := provider.DecodeSettings(c.Settings, &cfg); err != nil {
			return nil, fmt.Errorf("doubao: %w", err)
		}
		cfg.Secret = volc.Secret(c.Secret)
		return New(cfg, env.Logger)
	})
}

// languages maps a primary language subtag to audio.language of the
// streaming-input mode.
var languages = map[string]string{
	"ar": "ar-SA", "bn": "bn-BD", "de": "de-DE", "el": "el-GR", "es": "es-MX",
	"fil": "fil-PH", "fr": "fr-FR", "id": "id-ID", "it": "it-IT", "ja": "ja-JP",
	"ko": "ko-KR", "ms": "ms-MY", "ne": "ne-NP", "nl": "nl-NL", "pl": "pl-PL",
	"pt": "pt-BR", "ro": "ro-RO", "ru": "ru-RU", "th": "th-TH", "tl": "fil-PH",
	"tr": "tr-TR", "uk": "uk-UA", "vi": "vi-VN", "yue": "yue-CN",
}

// vendorLanguage maps a BCP 47 tag. The empty result selects the live mode and
// its default model. The vendor offers one variety of each language, so the
// region of a tag does not matter here.
func vendorLanguage(tag string) (string, error) {
	if tag == "" {
		return "", nil
	}
	base, _, err := speech.ParseLanguage(volc.Provider, tag)
	if err != nil {
		return "", err
	}
	switch base {
	case "zh", "cmn", "en":
		return "", nil
	}
	if v, ok := languages[base]; ok {
		return v, nil
	}
	return "", speech.UnsupportedLanguage(volc.Provider, tag)
}

// Provider opens Doubao recognition sessions.
type Provider struct {
	cfg Config
	log *slog.Logger
}

// New validates cfg. logger may be nil.
func New(cfg Config, logger *slog.Logger) (*Provider, error) {
	if err := cfg.Prepare(defaultResourceID, defaultEndpoint); err != nil {
		return nil, err
	}
	if cfg.ChunkMS == 0 {
		cfg.ChunkMS = defaultChunkMS
	}
	if cfg.EndWindowMS == 0 {
		cfg.EndWindowMS = defaultEndMS
	}
	if cfg.ChunkMS < 20 || cfg.ChunkMS > 1000 {
		return nil, fmt.Errorf("doubao: chunk_ms %d is outside 20 to 1000", cfg.ChunkMS)
	}
	if cfg.EndWindowMS < minEndMS {
		return nil, fmt.Errorf("doubao: end_window_ms %d is below %d", cfg.EndWindowMS, minEndMS)
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Provider{cfg: cfg, log: logger}, nil
}

type fullRequest struct {
	User struct {
		UID string `json:"uid,omitempty"`
	} `json:"user"`
	Audio struct {
		Format  string `json:"format"`
		Codec   string `json:"codec"`
		Rate    int    `json:"rate"`
		Bits    int    `json:"bits"`
		Channel int    `json:"channel"`
		// Language is accepted by the streaming-input mode only.
		Language string `json:"language,omitempty"`
	} `json:"audio"`
	Request struct {
		ModelName       string `json:"model_name"`
		EnableITN       bool   `json:"enable_itn"`
		EnablePunc      bool   `json:"enable_punc"`
		EnableNonstream bool   `json:"enable_nonstream"`
		ShowUtterances  bool   `json:"show_utterances"`
		ResultType      string `json:"result_type"`
		EndWindowSize   int    `json:"end_window_size"`
	} `json:"request"`
}

// Open connects and sends the full client request. It does not wait for an
// answer: in this mode the server replies only when the result changes.
func (p *Provider) Open(ctx context.Context, opts asr.Options) (asr.Session, error) {
	language, err := vendorLanguage(opts.Language)
	if err != nil {
		return nil, err
	}
	cfg := p.cfg
	if language != "" {
		cfg.Endpoint = strings.Replace(cfg.Endpoint, "/bigmodel_async", "/bigmodel_nostream", 1)
	}
	h := http.Header{}
	id := uuid.NewString()
	h.Set("X-Api-Request-Id", id)
	h.Set("X-Api-Connect-Id", id)
	h.Set("X-Api-Sequence", "-1")
	conn, logID, err := cfg.Dial(ctx, "X-Api-App-Key", h, limits)
	if err != nil {
		return nil, err
	}
	p.log.DebugContext(ctx, "doubao asr connected", "logid", logID)

	s := &session{cfg: &p.cfg, conn: conn, logID: logID, chunk: asr.SampleRate * 2 * p.cfg.ChunkMS / 1000}
	s.stream = speech.NewStream[asr.Event](ctx, volc.Provider, func() { _ = conn.CloseNow() })
	s.ctx = ctx

	var req fullRequest
	req.User.UID = opts.UserID
	req.Audio.Format, req.Audio.Codec = "pcm", "raw"
	req.Audio.Rate, req.Audio.Bits, req.Audio.Channel = asr.SampleRate, 16, 1
	req.Audio.Language = language
	req.Request.ModelName = "bigmodel"
	req.Request.EnableITN, req.Request.EnablePunc = true, true
	// Second-pass recognition exists in the live mode only.
	req.Request.EnableNonstream = p.cfg.EnableNonstream && language == ""
	req.Request.ShowUtterances = true
	req.Request.ResultType = "full"
	req.Request.EndWindowSize = p.cfg.EndWindowMS
	payload, err := json.Marshal(req)
	if err == nil {
		err = s.send(encodeRequest(msgFullRequest, 0, serialJSON, payload))
	}
	if err != nil {
		_ = s.stream.Close()
		if cerr := ctx.Err(); cerr != nil {
			return nil, provider.ContextError(volc.Provider, cerr)
		}
		return nil, s.failure(provider.KindUnavailable, "sending the request failed", err)
	}
	go s.read()
	return s, nil
}

type session struct {
	ctx    context.Context
	cfg    *Config
	conn   *websocket.Conn
	stream *speech.Stream[asr.Event]
	logID  string
	chunk  int // bytes per audio packet

	wmu      sync.Mutex // guards pending and finished, orders audio packets
	pending  []byte
	finished bool

	sent      atomic.Int64 // audio bytes sent
	finishing atomic.Bool
	empty     atomic.Bool // finished without any audio
	timedOut  atomic.Bool

	tmu   sync.Mutex
	timer *time.Timer // runs only after Finish
}

func (s *session) failure(kind provider.ErrorKind, message string, err error) *provider.Error {
	err = s.cfg.Cleaned(err)
	return &provider.Error{Kind: kind, Provider: volc.Provider, Message: message, LogID: s.logID, Err: err}
}

func (s *session) send(frame []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.ResponseTimeout())
	defer cancel()
	return s.conn.Write(ctx, websocket.MessageBinary, frame)
}

// sendError explains a failed write. The server usually states the reason in an
// error frame before closing, so the reader gets a moment to deliver it.
func (s *session) sendError(err error) error {
	for range 20 {
		if serr := s.stream.Err(); serr != nil && !errors.Is(serr, io.EOF) {
			return serr
		}
		time.Sleep(5 * time.Millisecond)
	}
	kind := provider.KindUnavailable
	if errors.Is(err, context.DeadlineExceeded) {
		kind = provider.KindTimeout
	}
	return s.failure(kind, "sending audio failed", err)
}

func (s *session) usable() error {
	err := s.stream.Err()
	if errors.Is(err, io.EOF) || (err == nil && s.finished) {
		return speech.ErrFinished
	}
	return err
}

// Write buffers audio and sends whole packets. It keeps at least one byte back
// so that the last packet, sent by Finish, is never empty.
func (s *session) Write(pcm []int16) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if err := s.usable(); err != nil {
		return err
	}
	s.pending = append(s.pending, audio.Int16ToBytes(pcm)...)
	for len(s.pending) > s.chunk {
		if err := s.send(encodeRequest(msgAudioRequest, 0, serialNone, s.pending[:s.chunk])); err != nil {
			return s.sendError(err)
		}
		s.sent.Add(int64(s.chunk))
		s.pending = s.pending[s.chunk:]
	}
	return nil
}

func (s *session) Finish() error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if err := s.usable(); err != nil {
		if errors.Is(err, speech.ErrFinished) {
			return nil
		}
		return err
	}
	s.finished = true
	s.finishing.Store(true)
	if len(s.pending) == 0 && s.sent.Load() == 0 {
		// The vendor rejects empty audio; answer locally.
		s.empty.Store(true)
		_ = s.conn.CloseNow()
		return nil
	}
	s.arm()
	if err := s.send(encodeRequest(msgAudioRequest, flagLast, serialNone, s.pending)); err != nil {
		return s.sendError(err)
	}
	s.sent.Add(int64(len(s.pending)))
	s.pending = nil
	return nil
}

// arm (re)starts the wait for the server's next message.
func (s *session) arm() {
	s.tmu.Lock()
	defer s.tmu.Unlock()
	if s.timer == nil {
		s.timer = time.AfterFunc(s.cfg.ResponseTimeout(), func() {
			s.timedOut.Store(true)
			_ = s.conn.CloseNow()
		})
		return
	}
	s.timer.Reset(s.cfg.ResponseTimeout())
}

func (s *session) disarm() {
	s.tmu.Lock()
	defer s.tmu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
	}
}

func (s *session) read() {
	err := s.receive()
	s.disarm()
	s.stream.End(err)
	_ = s.conn.Close(websocket.StatusNormalClosure, "")
}

type result struct {
	Text       string `json:"text"`
	Utterances []struct {
		Definite bool `json:"definite"`
	} `json:"utterances"`
}

// parseResult accepts result as an object, as in the documented example, or as
// a list, as the field table says.
func parseResult(payload []byte) (result, bool, error) {
	var body struct {
		Result json.RawMessage `json:"result"`
	}
	var r result
	if err := json.Unmarshal(payload, &body); err != nil {
		return r, false, err
	}
	if len(body.Result) == 0 || string(body.Result) == "null" {
		return r, false, nil
	}
	if body.Result[0] != '[' {
		return r, true, json.Unmarshal(body.Result, &r)
	}
	var list []result
	if err := json.Unmarshal(body.Result, &list); err != nil || len(list) == 0 {
		return r, false, err
	}
	return list[0], true, nil
}

// receive turns server messages into events and returns the terminal error.
func (s *session) receive() error {
	var text string
	var definite int
	for {
		typ, data, err := s.conn.Read(context.Background())
		if err != nil {
			if message, ok := limits.TooLarge(err); ok {
				return s.failure(provider.KindBadResponse, message, nil)
			}
			switch {
			case s.empty.Load():
				s.stream.Emit(asr.Event{Type: asr.Final})
				return io.EOF
			case s.ctx.Err() != nil:
				return s.stream.ContextErr()
			case s.timedOut.Load():
				return s.failure(provider.KindTimeout, "no result from the server", nil)
			}
			return s.failure(provider.KindUnavailable, "connection lost", err)
		}
		if s.finishing.Load() {
			s.arm()
		}
		if typ != websocket.MessageBinary {
			return s.failure(provider.KindBadResponse, "unexpected text message: "+s.cfg.Redact(string(data[:min(len(data), 256)])), nil)
		}
		resp, err := decodeResponse(data)
		if err != nil {
			return s.failure(provider.KindBadResponse, "bad response", err)
		}
		switch resp.msgType {
		case msgError:
			return s.cfg.Failure(resp.code, string(resp.payload), s.logID)
		case msgFullResponse:
		default:
			continue
		}
		var res result
		var ok bool
		if len(resp.payload) > 0 {
			if res, ok, err = parseResult(resp.payload); err != nil {
				return s.failure(provider.KindBadResponse, "bad result", err)
			}
		}
		changed, ended := false, false
		if ok {
			n := 0
			for _, u := range res.Utterances {
				if u.Definite {
					n++
				}
			}
			changed, ended = res.Text != text, n > definite
			text, definite = res.Text, max(n, definite)
		}
		var ev asr.Event
		switch {
		case resp.last:
			ev = asr.Event{Type: asr.Final, Text: text}
		case ended && !s.finishing.Load():
			ev = asr.Event{Type: asr.EndOfUtterance, Text: text}
		case changed:
			ev = asr.Event{Type: asr.Partial, Text: text}
		default:
			continue
		}
		if !s.stream.Emit(ev) {
			return speech.ErrClosed
		}
		if resp.last {
			return io.EOF
		}
	}
}

func (s *session) Recv() (asr.Event, error) { return s.stream.Recv() }

func (s *session) Usage() asr.Usage {
	samples := s.sent.Load() / 2
	return asr.Usage{Audio: time.Duration(samples) * time.Second / asr.SampleRate}
}

func (s *session) Close() error {
	s.disarm()
	return s.stream.Close()
}
