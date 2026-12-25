package doubao

// The server here builds and parses frames by hand, following the documented
// layout, so that it does not share mistakes with the code under test.

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

const testToken = "test-token-value"

type frame struct {
	event   int
	session string
	payload string
}

type server struct {
	t    *testing.T
	conn *websocket.Conn
	ctx  context.Context
}

func (s *server) recv() (frame, error) {
	var f frame
	_, b, err := s.conn.Read(s.ctx)
	if err != nil {
		return f, err
	}
	require.Equal(s.t, []byte{0x11, 0x14, 0x10, 0x00}, b[:4])
	f.event = int(binary.BigEndian.Uint32(b[4:8]))
	b = b[8:]
	if f.event != 1 && f.event != 2 {
		n := binary.BigEndian.Uint32(b)
		f.session, b = string(b[4:4+n]), b[4+n:]
		require.NotEmpty(s.t, f.session)
	}
	require.Equal(s.t, len(b)-4, int(binary.BigEndian.Uint32(b)))
	f.payload = string(b[4:])
	return f, nil
}

func (s *server) expect(event int) frame {
	f, err := s.recv()
	require.NoError(s.t, err)
	require.Equal(s.t, event, f.event)
	return f
}

func (s *server) write(header byte, serial byte, event int, id string, payload []byte) {
	b := []byte{0x11, header, serial, 0}
	b = binary.BigEndian.AppendUint32(b, uint32(event))
	b = binary.BigEndian.AppendUint32(b, uint32(len(id)))
	b = append(b, id...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(payload)))
	// The client may already be gone in cancellation tests.
	_ = s.conn.Write(s.ctx, websocket.MessageBinary, append(b, payload...))
}

func (s *server) send(event int, id, payload string) {
	s.write(0x94, 0x10, event, id, []byte(payload))
}

func (s *server) audio(id string, pcm []byte) { s.write(0xb4, 0, 352, id, pcm) }

func (s *server) drain() (events []int) {
	for {
		f, err := s.recv()
		if err != nil {
			return events
		}
		events = append(events, f.event)
	}
}

// begin accepts one piece: StartSession, TaskRequest, FinishSession.
func (s *server) begin() (id, start, text string) {
	f := s.expect(100)
	s.send(150, f.session, "{}")
	task := s.expect(200)
	require.Equal(s.t, f.session, task.session)
	var body struct {
		ReqParams struct {
			Text string `json:"text"`
		} `json:"req_params"`
	}
	require.NoError(s.t, json.Unmarshal([]byte(task.payload), &body))
	require.Equal(s.t, "{}", s.expect(102).payload)
	return f.session, f.payload, body.ReqParams.Text
}

func serve(t *testing.T, handle func(s *server, header http.Header)) (url string, closed chan struct{}) {
	closed = make(chan struct{}, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Access-Key") != testToken {
			http.Error(w, "invalid token "+r.Header.Get("X-Api-Access-Key"), http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Tt-Logid", "log-1")
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow(); closed <- struct{}{} }()
		handle(&server{t: t, conn: conn, ctx: r.Context()}, r.Header)
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http"), closed
}

func (s *server) accept() {
	s.expect(1)
	s.send(50, "conn-1", "{}")
}

func newProvider(t *testing.T, url string) *Provider {
	t.Helper()
	p, err := New(Config{Config: volc.Config{AppID: "app-1", Secret: testToken, Endpoint: url, Egress: egress.AllowingPrivate()}}, nil)
	require.NoError(t, err)
	return p
}

var options = tts.Options{Voice: "voice-1", SampleRate: 24000}

func open(t *testing.T, ctx context.Context, url string, opts tts.Options) tts.Session {
	t.Helper()
	s, err := newProvider(t, url).Open(ctx, opts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func recv(t *testing.T, s tts.Session) tts.Event {
	t.Helper()
	ev, err := s.Recv()
	require.NoError(t, err)
	return ev
}

func waitClosed(t *testing.T, closed chan struct{}) {
	t.Helper()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the connection was not released")
	}
}

func TestSession(t *testing.T) {
	url, closed := serve(t, func(s *server, h http.Header) {
		require.Equal(t, "app-1", h.Get("X-Api-App-Id"))
		require.Equal(t, "seed-tts-2.0", h.Get("X-Api-Resource-Id"))
		require.Equal(t, "*", h.Get("X-Control-Require-Usage-Tokens-Return"))
		require.NotEmpty(t, h.Get("X-Api-Connect-Id"))
		s.accept()

		id, start, text := s.begin()
		require.Equal(t, "First one.", text)
		var req request
		require.NoError(t, json.Unmarshal([]byte(start), &req))
		require.Equal(t, 100, req.Event)
		require.Equal(t, "BidirectionalTTS", req.Namespace)
		require.Equal(t, "device-1", req.User.UID)
		require.Equal(t, "voice-1", req.ReqParams.Speaker)
		require.Equal(t, audioParams{Format: "pcm", SampleRate: 24000, SpeechRate: 50, LoudnessRate: -50}, *req.ReqParams.AudioParams)
		require.Contains(t, req.ReqParams.Additions, `"disable_markdown_filter":true`)
		require.Contains(t, req.ReqParams.Additions, `"section_id"`)
		require.Contains(t, req.ReqParams.Additions, `"explicit_language":"ja"`)
		s.send(350, id, `{"res_params":{"text":"First one."}}`)
		s.audio(id, []byte{1, 0, 2}) // a chunk boundary inside a sample
		s.audio(id, []byte{0, 3, 0})
		s.send(351, id, "{}")
		s.audio("stale", []byte{9, 9})
		s.send(152, id, `{"status_code":20000000,"message":"ok","usage":{"text_words":12}}`)

		id2, start2, text := s.begin()
		require.NotEqual(t, id, id2)
		require.Equal(t, start, start2, "one section for the whole reply")
		require.Equal(t, "第二句。", text)
		s.audio(id2, []byte{4, 0})
		s.send(152, id2, "{}")

		s.expect(2)
		s.send(52, "conn-1", "{}")
		s.drain()
	})
	opts := options
	opts.UserID, opts.Speed, opts.Volume, opts.Language = "device-1", 1.5, 0.5, "ja-JP"
	s := open(t, t.Context(), url, opts)
	require.NoError(t, s.Write("First one."))
	require.NoError(t, s.Write("  "))
	require.NoError(t, s.Write("……"))

	require.Equal(t, tts.Event{Type: tts.Segment, Index: 0, Text: "First one."}, recv(t, s))
	require.Equal(t, tts.Event{Type: tts.Audio, Index: 0, PCM: []int16{1}}, recv(t, s))
	require.Equal(t, tts.Event{Type: tts.Audio, Index: 0, PCM: []int16{2, 3}}, recv(t, s))
	require.Equal(t, tts.Event{Type: tts.Segment, Index: 1, Text: "……"}, recv(t, s))

	require.NoError(t, s.Write("第二句。"))
	require.NoError(t, s.Finish())
	require.NoError(t, s.Finish())
	require.ErrorIs(t, s.Write("late"), tts.ErrFinished)
	require.Equal(t, tts.Event{Type: tts.Segment, Index: 2, Text: "第二句。"}, recv(t, s))
	require.Equal(t, tts.Event{Type: tts.Audio, Index: 2, PCM: []int16{4}}, recv(t, s))
	_, err := s.Recv()
	require.ErrorIs(t, err, io.EOF)
	require.Equal(t, 12+4, s.Usage().Characters)
	waitClosed(t, closed)
	require.NoError(t, s.Close())
}

func TestNothingToSay(t *testing.T) {
	url, closed := serve(t, func(s *server, _ http.Header) {
		s.accept()
		f := s.expect(100)
		s.send(150, f.session, "{}")
		s.expect(200)
		s.expect(102)
		s.send(153, f.session, `{"status_code":45002001,"message":"No readable text!"}`)
		id, _, _ := s.begin()
		s.send(152, id, "{}")
		s.drain()
	})
	s := open(t, t.Context(), url, options)
	require.NoError(t, s.Write("a"))
	require.NoError(t, s.Write("b"))
	require.NoError(t, s.Finish())
	require.Equal(t, "a", recv(t, s).Text)
	require.Equal(t, "b", recv(t, s).Text)
	_, err := s.Recv()
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, s.Close())
	waitClosed(t, closed)
}

func TestCancel(t *testing.T) {
	got := make(chan []int, 1)
	sessionIDs := make(chan string, 1)
	url, _ := serve(t, func(s *server, _ http.Header) {
		s.accept()
		id, _, _ := s.begin()
		sessionIDs <- id
		s.audio(id, []byte{1, 0})
		got <- s.drain()
	})
	ctx, cancel := context.WithCancel(t.Context())
	s := open(t, ctx, url, options)
	require.NoError(t, s.Write("a long sentence"))
	require.NoError(t, s.Write("never sent"))
	recv(t, s)
	recv(t, s)

	start := time.Now()
	cancel()
	_, err := s.Recv()
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, time.Since(start), 50*time.Millisecond)
	select {
	case events := <-got:
		require.Equal(t, []int{101}, events, "CancelSession, then the connection closed")
		require.Less(t, time.Since(start), 500*time.Millisecond)
	case <-time.After(2 * time.Second):
		t.Fatal("the connection was not released")
	}
	require.ErrorIs(t, s.Write("more"), context.Canceled)
	require.ErrorIs(t, s.Finish(), context.Canceled)
	require.Equal(t, len("a long sentence"), s.Usage().Characters)
}

func TestCancelDuringOpen(t *testing.T) {
	url, closed := serve(t, func(s *server, _ http.Header) { s.drain() })
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, cancel)
	_, err := newProvider(t, url).Open(ctx, options)
	require.ErrorIs(t, err, context.Canceled)
	waitClosed(t, closed)
}

func TestServerErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		send func(s *server, id string)
		kind error
	}{
		"session failed": {func(s *server, id string) {
			s.send(153, id, `{"status_code":45000000,"message":"quota exceeded for types: concurrency"}`)
		}, provider.ErrRateLimited},
		"server error": {func(s *server, id string) {
			s.send(153, id, `{"status_code":55000001,"message":"session error"}`)
		}, provider.ErrUnavailable},
		"speaker": {func(s *server, id string) {
			s.send(153, id, `{"status_code":45002000,"message":"TTS invalid speaker"}`)
		}, provider.ErrInvalidRequest},
		"error frame": {func(s *server, _ string) {
			msg := `{"error":"speaker permission denied: get resource id: access denied"}`
			b := []byte{0x11, 0xf0, 0x10, 0}
			b = binary.BigEndian.AppendUint32(b, 45000000)
			b = binary.BigEndian.AppendUint32(b, uint32(len(msg)))
			require.NoError(s.t, s.conn.Write(s.ctx, websocket.MessageBinary, append(b, msg...)))
		}, provider.ErrAuth},
		"cancelled by server": {func(s *server, id string) { s.send(151, id, "{}") }, provider.ErrUnavailable},
		"dropped":             {func(s *server, _ string) { _ = s.conn.CloseNow() }, provider.ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			url, closed := serve(t, func(s *server, _ http.Header) {
				s.accept()
				id, _, _ := s.begin()
				tc.send(s, id)
				s.drain()
			})
			s := open(t, t.Context(), url, options)
			require.NoError(t, s.Write("hello"))
			recv(t, s)
			_, err := s.Recv()
			require.ErrorIs(t, err, tc.kind)
			require.NotErrorIs(t, err, io.EOF)
			require.ErrorIs(t, s.Write("more"), tc.kind)
			require.Equal(t, 5, s.Usage().Characters)
			waitClosed(t, closed)
		})
	}
}

func TestSilentServer(t *testing.T) {
	url, closed := serve(t, func(s *server, _ http.Header) {
		s.accept()
		s.drain()
	})
	p, err := New(Config{Config: volc.Config{
		AppID: "app-1", Secret: testToken, Endpoint: url, ResponseTimeoutMS: 100, Egress: egress.AllowingPrivate(),
	}}, nil)
	require.NoError(t, err)
	s, err := p.Open(t.Context(), options)
	require.NoError(t, err)
	defer func() { _ = s.Close() }()
	require.NoError(t, s.Write("hello"))
	recv(t, s)
	_, err = s.Recv()
	require.ErrorIs(t, err, provider.ErrTimeout)
	waitClosed(t, closed)
}

func TestBadCredentials(t *testing.T) {
	url, _ := serve(t, func(*server, http.Header) {})
	p, err := New(Config{Config: volc.Config{AppID: "app-1", Secret: "wrong-secret", Endpoint: url, Egress: egress.AllowingPrivate()}}, nil)
	require.NoError(t, err)
	_, err = p.Open(t.Context(), options)
	require.ErrorIs(t, err, provider.ErrAuth)
	require.NotContains(t, err.Error(), "wrong-secret")
}

func TestConnectionFailed(t *testing.T) {
	// With and without the connection id: the documented table is unclear.
	for _, withID := range []bool{true, false} {
		url, closed := serve(t, func(s *server, _ http.Header) {
			s.expect(1)
			reason := `{"status_code":45000000,"message":"unauthorized"}`
			if withID {
				s.send(51, "conn-1", reason)
			} else {
				b := []byte{0x11, 0x94, 0x10, 0}
				b = binary.BigEndian.AppendUint32(b, 51)
				b = binary.BigEndian.AppendUint32(b, uint32(len(reason)))
				require.NoError(t, s.conn.Write(s.ctx, websocket.MessageBinary, append(b, reason...)))
			}
			s.drain()
		})
		_, err := newProvider(t, url).Open(t.Context(), options)
		require.ErrorIs(t, err, provider.ErrAuth, "with id %v", withID)
		waitClosed(t, closed)
	}
}

func TestOptions(t *testing.T) {
	p := newProvider(t, "ws://127.0.0.1:1")
	for _, opts := range []tts.Options{
		{SampleRate: 24000},
		{Voice: "v"},
		{Voice: "v", SampleRate: 12000},
		{Voice: "v", SampleRate: 24000, Speed: 3},
		{Voice: "v", SampleRate: 24000, Volume: -1},
	} {
		_, err := p.Open(t.Context(), opts)
		require.ErrorIs(t, err, provider.ErrInvalidRequest, "%+v", opts)
	}
	_, err := p.Open(t.Context(), tts.Options{Voice: "v", SampleRate: 24000, Language: "bn"})
	require.ErrorIs(t, err, provider.ErrUnsupportedLanguage)
}

func TestLanguageMapping(t *testing.T) {
	const multilingual, native = "zh_female_vv_uranus_bigtts", "ja_female_x_uranus_bigtts"
	at := func(resource string) *Provider {
		p, err := New(Config{Config: volc.Config{Secret: "k", ResourceID: resource}}, nil)
		require.NoError(t, err)
		return p
	}
	v2, v1 := at("seed-tts-2.0"), at("seed-tts-1.0-concurr")
	for tag, want := range map[string]string{
		"": "", "zh": "zh-cn", "zh-CN": "zh-cn", "zh-Hant-TW": "zh-cn", "en-GB": "en", "ja-JP": "ja",
		"es": "es-mx", "es-419": "es-mx", "es-ES": "es-es", "pt": "pt-br", "pt-PT": "pt",
		"nb-NO": "no", "tl": "fil", "hi-IN": "hi", "ko": "ko",
	} {
		got, err := v2.vendorLanguage(tag, multilingual)
		require.NoError(t, err, tag)
		require.Equal(t, want, got, tag)
	}
	for _, tc := range []struct {
		p          *Provider
		tag, voice string
	}{
		{v2, "zh-HK", multilingual},
		{v2, "yue", multilingual},
		{v2, "bn", multilingual},
		{v2, "not a tag", multilingual},
		{v2, "es-ES", native},
		{v2, "hi", native},
		{v1, "ko", multilingual},
		{v1, "pt-PT", multilingual},
	} {
		_, err := tc.p.vendorLanguage(tc.tag, tc.voice)
		require.ErrorIs(t, err, provider.ErrUnsupportedLanguage, "%s %s %s", tc.p.cfg.ResourceID, tc.tag, tc.voice)
	}
	got, err := v1.vendorLanguage("ja", native)
	require.NoError(t, err)
	require.Equal(t, "ja", got)
}

func FuzzDecodeResponse(f *testing.F) {
	f.Add([]byte{0x11, 0x94, 0x10, 0, 0, 0, 0, 50, 0, 0, 0, 1, 'c', 0, 0, 0, 0})
	f.Add([]byte{0x11, 0xf0, 0x10, 0, 0, 0, 0, 1, 0xff, 0xff, 0xff, 0xff})
	f.Fuzz(func(_ *testing.T, b []byte) { _, _ = decodeResponse(b) })
}
