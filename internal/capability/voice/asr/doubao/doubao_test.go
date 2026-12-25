package doubao

// The server here builds and parses frames by hand, following the documented
// layout, so that it does not share mistakes with the code under test.

import (
	"bytes"
	"compress/gzip"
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

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/volc"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

const testToken = "test-token-value"

type server struct {
	t    *testing.T
	conn *websocket.Conn
	ctx  context.Context
}

// recv returns the flags, type and payload of the next client frame.
func (s *server) recv() (msgType, flags, serial byte, payload []byte, err error) {
	_, b, err := s.conn.Read(s.ctx)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	require.GreaterOrEqual(s.t, len(b), 8)
	require.Equal(s.t, byte(0x11), b[0])
	require.Equal(s.t, byte(0), b[2]&0x0f, "compression")
	require.Equal(s.t, len(b)-8, int(binary.BigEndian.Uint32(b[4:8])))
	return b[1] >> 4, b[1] & 0x0f, b[2] >> 4, b[8:], nil
}

// reply sends a full server response with a sequence number.
func (s *server) reply(seq int32, last, compressed bool, payload string) {
	flags, comp, body := byte(1), byte(0), []byte(payload)
	if last {
		flags, seq = 3, -seq
	}
	if compressed {
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		_, _ = w.Write(body)
		require.NoError(s.t, w.Close())
		comp, body = 1, buf.Bytes()
	}
	b := []byte{0x11, 0x90 | flags, 0x10 | comp, 0}
	b = binary.BigEndian.AppendUint32(b, uint32(seq))
	b = binary.BigEndian.AppendUint32(b, uint32(len(body)))
	require.NoError(s.t, s.conn.Write(s.ctx, websocket.MessageBinary, append(b, body...)))
}

func (s *server) fail(code uint32, message string) {
	b := []byte{0x11, 0xf0, 0x10, 0}
	b = binary.BigEndian.AppendUint32(b, code)
	b = binary.BigEndian.AppendUint32(b, uint32(len(message)))
	require.NoError(s.t, s.conn.Write(s.ctx, websocket.MessageBinary, append(b, message...)))
}

// serve starts a WebSocket server running handle for each connection, after the
// full client request has been read. closed receives when the handler returns.
func serve(t *testing.T, handle func(s *server, header http.Header, request []byte)) (url string, closed chan struct{}) {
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
		s := &server{t: t, conn: conn, ctx: r.Context()}
		msgType, flags, serial, payload, err := s.recv()
		if err != nil {
			return
		}
		require.Equal(t, []byte{1, 0, 1}, []byte{msgType, flags, serial})
		handle(s, r.Header, payload)
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http"), closed
}

// drain reads until the client goes away.
func (s *server) drain() {
	for {
		if _, _, _, _, err := s.recv(); err != nil {
			return
		}
	}
}

func open(t *testing.T, ctx context.Context, cfg Config) asr.Session {
	t.Helper()
	if cfg.AccessToken == "" {
		cfg.AppID, cfg.AccessToken = "app-1", testToken
	}
	p, err := New(cfg, nil)
	require.NoError(t, err)
	s, err := p.Open(ctx, asr.Options{UserID: "device-1"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func endpoint(url string) Config { return Config{Config: volc.Config{Endpoint: url}} }

func waitClosed(t *testing.T, closed chan struct{}) {
	t.Helper()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the connection was not released")
	}
}

func TestSession(t *testing.T) {
	var audioBytes []byte
	url, closed := serve(t, func(s *server, h http.Header, request []byte) {
		require.Equal(t, "app-1", h.Get("X-Api-App-Key"))
		require.Equal(t, "volc.seedasr.sauc.duration", h.Get("X-Api-Resource-Id"))
		require.Equal(t, "-1", h.Get("X-Api-Sequence"))
		require.NotEmpty(t, h.Get("X-Api-Request-Id"))
		require.JSONEq(t, `{"user":{"uid":"device-1"},
			"audio":{"format":"pcm","codec":"raw","rate":16000,"bits":16,"channel":1},
			"request":{"model_name":"bigmodel","enable_itn":true,"enable_punc":true,"enable_nonstream":false,
				"show_utterances":true,"result_type":"full","end_window_size":800}}`, string(request))
		for seq := int32(1); ; seq++ {
			msgType, flags, serial, payload, err := s.recv()
			if err != nil {
				return
			}
			require.Equal(t, []byte{2, 0}, []byte{msgType, serial})
			audioBytes = append(audioBytes, payload...)
			if flags == 2 {
				require.NotEmpty(t, payload)
				s.reply(seq, true, true, `{"result":{"text":"hello world","utterances":[{"definite":true}]}}`)
				break
			}
			require.Len(t, payload, 6400)
			switch seq {
			case 1:
				s.reply(seq, false, false, `{"audio_info":{"duration":200}}`)
				s.reply(seq, false, false, `{"result":{"text":"hello","utterances":[{"definite":false}]}}`)
			case 2: // the list form of the field table
				s.reply(seq, false, true, `{"result":[{"text":"hello world","utterances":[{"definite":true}]}]}`)
			}
		}
		s.drain()
	})
	s := open(t, t.Context(), endpoint(url))

	pcm := make([]int16, 960) // 60 ms, as a device sends it
	for i := range pcm {
		pcm[i] = int16(i)
	}
	for range 10 {
		require.NoError(t, s.Write(pcm))
	}
	ev, err := s.Recv()
	require.NoError(t, err)
	require.Equal(t, asr.Event{Type: asr.Partial, Text: "hello"}, ev)
	ev, err = s.Recv()
	require.NoError(t, err)
	require.Equal(t, asr.Event{Type: asr.EndOfUtterance, Text: "hello world"}, ev)

	require.NoError(t, s.Finish())
	require.NoError(t, s.Finish())
	require.ErrorIs(t, s.Write(pcm), asr.ErrFinished)
	ev, err = s.Recv()
	require.NoError(t, err)
	require.Equal(t, asr.Event{Type: asr.Final, Text: "hello world"}, ev)
	for range 2 {
		_, err = s.Recv()
		require.ErrorIs(t, err, io.EOF)
	}
	require.Equal(t, 600*time.Millisecond, s.Usage().Audio)
	require.NoError(t, s.Close())
	waitClosed(t, closed)
	require.Len(t, audioBytes, 19200)
	require.Equal(t, byte(1), audioBytes[2], "little-endian samples in order")
}

func TestFinishWithoutAudio(t *testing.T) {
	url, closed := serve(t, func(s *server, _ http.Header, _ []byte) { s.drain() })
	s := open(t, t.Context(), endpoint(url))
	require.NoError(t, s.Finish())
	ev, err := s.Recv()
	require.NoError(t, err)
	require.Equal(t, asr.Event{Type: asr.Final}, ev)
	_, err = s.Recv()
	require.ErrorIs(t, err, io.EOF)
	require.Zero(t, s.Usage().Audio)
	waitClosed(t, closed)
}

func TestCancel(t *testing.T) {
	url, closed := serve(t, func(s *server, _ http.Header, _ []byte) { s.drain() })
	ctx, cancel := context.WithCancel(t.Context())
	s := open(t, ctx, endpoint(url))
	require.NoError(t, s.Write(make([]int16, 8000)))

	time.AfterFunc(20*time.Millisecond, cancel)
	start := time.Now()
	_, err := s.Recv()
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, time.Since(start), 500*time.Millisecond)
	require.ErrorIs(t, s.Write(make([]int16, 8000)), context.Canceled)
	require.ErrorIs(t, s.Finish(), context.Canceled)
	require.Positive(t, s.Usage().Audio)
	waitClosed(t, closed)
}

func TestClose(t *testing.T) {
	url, closed := serve(t, func(s *server, _ http.Header, _ []byte) { s.drain() })
	s := open(t, t.Context(), endpoint(url))
	require.NoError(t, s.Close())
	require.NoError(t, s.Close())
	_, err := s.Recv()
	require.ErrorIs(t, err, asr.ErrClosed)
	require.ErrorIs(t, s.Write(nil), asr.ErrClosed)
	waitClosed(t, closed)
}

func TestServerErrors(t *testing.T) {
	for _, tc := range []struct {
		code    uint32
		message string
		kind    error
	}{
		{45000001, "invalid request", asr.ErrRequest},
		{45000081, "waiting next packet timeout", asr.ErrTimeout},
		{45000000, "quota exceeded for types: concurrency", asr.ErrQuota},
		{45000000, "permission denied", asr.ErrAuth},
		{55000031, "server busy", asr.ErrUnavailable},
		{55000000, "echo " + testToken, asr.ErrUnavailable},
	} {
		t.Run(tc.message, func(t *testing.T) {
			url, _ := serve(t, func(s *server, _ http.Header, _ []byte) {
				s.fail(tc.code, tc.message)
				s.drain()
			})
			s := open(t, t.Context(), endpoint(url))
			_, err := s.Recv()
			require.ErrorIs(t, err, tc.kind)
			var e *asr.Error
			require.ErrorAs(t, err, &e)
			require.Equal(t, int(tc.code), e.Code)
			require.Equal(t, "log-1", e.LogID)
			require.NotContains(t, err.Error(), testToken)
			require.ErrorIs(t, s.Write(make([]int16, 8000)), tc.kind)
		})
	}
}

func TestDroppedConnection(t *testing.T) {
	url, _ := serve(t, func(s *server, _ http.Header, _ []byte) {
		_, _, _, _, _ = s.recv()
	})
	s := open(t, t.Context(), endpoint(url))
	require.NoError(t, s.Write(make([]int16, 4000)))
	_, err := s.Recv()
	require.ErrorIs(t, err, asr.ErrUnavailable)
	require.True(t, asr.Retryable(err))
	require.NotErrorIs(t, err, io.EOF)
	require.ErrorIs(t, s.Finish(), asr.ErrUnavailable)
}

func TestNoFinalResult(t *testing.T) {
	url, closed := serve(t, func(s *server, _ http.Header, _ []byte) { s.drain() })
	cfg := endpoint(url)
	cfg.ResponseTimeoutMS = 100
	s := open(t, t.Context(), cfg)
	require.NoError(t, s.Write(make([]int16, 100)))
	require.NoError(t, s.Finish())
	_, err := s.Recv()
	require.ErrorIs(t, err, asr.ErrTimeout)
	waitClosed(t, closed)
}

func TestBadCredentials(t *testing.T) {
	url, _ := serve(t, func(*server, http.Header, []byte) {})
	cfg := endpoint(url)
	cfg.AppID, cfg.AccessToken = "app-1", "wrong-secret"
	p, err := New(cfg, nil)
	require.NoError(t, err)
	_, err = p.Open(t.Context(), asr.Options{})
	require.ErrorIs(t, err, asr.ErrAuth)
	require.False(t, asr.Retryable(err))
	require.NotContains(t, err.Error(), "wrong-secret")
}

func TestUnreachable(t *testing.T) {
	cfg := endpoint("ws://127.0.0.1:1")
	cfg.APIKey = "key"
	p, err := New(cfg, nil)
	require.NoError(t, err)
	_, err = p.Open(t.Context(), asr.Options{})
	require.ErrorIs(t, err, asr.ErrUnavailable)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = p.Open(ctx, asr.Options{})
	require.ErrorIs(t, err, context.Canceled)
}

func TestConfig(t *testing.T) {
	open := func(config string) error {
		_, err := asr.Open(t.Context(), "doubao", json.RawMessage(config), driver.Env{})
		return err
	}
	require.NoError(t, open(`{"app_id":"1","access_token":"t"}`))
	require.NoError(t, open(`{"api_key":"k","resource_id":"volc.bigasr.sauc.duration","chunk_ms":100}`))
	for config, want := range map[string]string{
		``:                                     "empty configuration",
		`{`:                                    "not a valid JSON object",
		`{}`:                                   "credentials missing",
		`{"app_id":"1"}`:                       "access_token is required",
		`{"access_token":"s3cret"}`:            "app_id is required",
		`{"api_key":"s3cret","app_id":"1"}`:    "not both",
		`{"app_id":1,"access_token":"s3cret"}`: `field "app_id" has the wrong type`,
		`{"api_key":"s3cret","tokne":1}`:       `unknown field "tokne"`,
		`{"api_key":"s3cret\n"}`:               "api_key contains whitespace",
		`{"api_key":"s3cret","endpoint":"https://example.com"}`: "ws or wss URL",
		`{"api_key":"s3cret","endpoint":"ws://example.com"}`:    "must use wss",
		`{"api_key":"s3cret","end_window_ms":100}`:              "end_window_ms",
		`{"api_key":"s3cret","chunk_ms":5}`:                     "chunk_ms",
	} {
		err := open(config)
		require.ErrorContains(t, err, want, config)
		require.NotContains(t, err.Error(), "s3cret")
	}
}

func FuzzDecodeResponse(f *testing.F) {
	f.Add([]byte{0x11, 0x91, 0x10, 0, 0, 0, 0, 1, 0, 0, 0, 2, '{', '}'})
	f.Add([]byte{0x11, 0xf0, 0x10, 0, 0, 0, 0, 1, 0xff, 0xff, 0xff, 0xff})
	f.Fuzz(func(_ *testing.T, b []byte) { _, _ = decodeResponse(b) })
}
