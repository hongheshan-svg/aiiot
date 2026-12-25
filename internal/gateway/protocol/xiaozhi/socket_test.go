package xiaozhi_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// headers activates the hand-made device and returns what the firmware sends
// when it connects.
func (s *server) headers() map[string]string {
	s.t.Helper()
	s.confirmed()
	_, res := s.post(request{})
	tok := section(res, "websocket")["token"].(string)
	s.secret(tok)
	return map[string]string{"Authorization": "Bearer " + tok, "Protocol-Version": "1",
		"Device-Id": "02:00:00:00:00:01", "Client-Id": clientID}
}

func write(t *testing.T, c *websocket.Conn, typ websocket.MessageType, b []byte) {
	t.Helper()
	require.NoError(t, c.Write(ctxFor(t), typ, b))
}

func text(t *testing.T, c *websocket.Conn, s string) {
	t.Helper()
	write(t, c, websocket.MessageText, []byte(s))
}

func read(t *testing.T, c *websocket.Conn) (websocket.MessageType, []byte) {
	t.Helper()
	typ, b, err := c.Read(ctxFor(t))
	require.NoError(t, err)
	return typ, b
}

func closed(t *testing.T, c *websocket.Conn) websocket.StatusCode {
	t.Helper()
	for {
		if _, _, err := c.Read(ctxFor(t)); err != nil {
			ce, ok := errors.AsType[websocket.CloseError](err)
			require.True(t, ok, "%v", err)
			return ce.Code
		}
	}
}

const firmwareHello = `{"type":"hello","version":1,"features":{"mcp":true,"mcp_20260728":true,"udp_probe":true,"aec":false,"glyph_push":true},` +
	`"text_font":{"bundle":"noto-v1"},"transport":"websocket","audio_params":{"format":"opus","sample_rate":16000,"channels":1,"frame_duration":60}}`

// connect says hello and returns the session id.
func (s *server) connect(headers map[string]string, hello string) (*websocket.Conn, string) {
	s.t.Helper()
	c, status := s.dial(headers)
	require.Equal(s.t, http.StatusSwitchingProtocols, status)
	text(s.t, c, hello)
	_, b := read(s.t, c)
	var h struct {
		SessionID string `json:"session_id"`
	}
	require.NoError(s.t, json.Unmarshal(b, &h))
	return c, h.SessionID
}

func TestHandshakeCredentials(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	good := srv.headers()
	with := func(key, value string) map[string]string {
		h := map[string]string{}
		for k, v := range good {
			h[k] = v
		}
		h[key] = value
		return h
	}
	row := srv.device("02:00:00:00:00:01")
	ref := core.DeviceRef{TenantID: row.TenantID, ProductID: row.ProductID, DeviceID: row.ID,
		DeviceKey: row.DeviceKey, ClientID: clientID, Epoch: core.Epoch(row.CredentialEpoch)}
	otherAudience, err := srv.tokens.Issue("mqtt-thing", ref, time.Hour)
	require.NoError(t, err)

	for name, h := range map[string]map[string]string{
		"no token":          with("Authorization", ""),
		"not a bearer":      with("Authorization", "Basic abc"),
		"forged":            with("Authorization", good["Authorization"]+"x"),
		"another audience":  with("Authorization", "Bearer "+otherAudience),
		"another Device-Id": with("Device-Id", "02:00:00:00:00:02"),
		"no Device-Id":      with("Device-Id", ""),
		"another Client-Id": with("Client-Id", uuid.NewString()),
		"no Client-Id":      with("Client-Id", ""),
		"no credential epoch": with("Authorization", "Bearer "+srv.tokenWithoutEpoch(map[string]any{
			"aud": "xiaozhi", "tid": row.TenantID, "pid": row.ProductID, "did": row.ID,
			"key": row.DeviceKey, "cid": clientID, "exp": time.Now().Add(time.Hour).Unix()})),
	} {
		_, status := srv.dial(h)
		require.Equal(t, http.StatusUnauthorized, status, name)
	}

	upper := with("Device-Id", "02:00:00:00:00:01")
	srv.connect(upper, firmwareHello)

	srv.store.Client(srv.ctx).Device.UpdateOneID(row.ID).AddCredentialEpoch(1).ExecX(srv.ctx)
	_, status := srv.dial(good)
	require.Equal(t, http.StatusUnauthorized, status, "stale credential epoch")
}

// tokenWithoutEpoch signs claims as a token issued before epochs would be.
func (s *server) tokenWithoutEpoch(claims map[string]any) string {
	s.t.Helper()
	key, err := crypto.DeriveKey(s.jwt, "aiiot/device-token/v1")
	require.NoError(s.t, err)
	b, err := json.Marshal(claims)
	require.NoError(s.t, err)
	body := "d1." + base64.RawURLEncoding.EncodeToString(b)
	h := hmac.New(sha256.New, key)
	h.Write([]byte(body))
	tok := body + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
	_, err = s.tokens.Verify("xiaozhi", tok)
	require.NoError(s.t, err, "genuine but for the epoch")
	return tok
}

func TestHello(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{
		env:    []string{"AIIOT_XIAOZHI__SAMPLE_RATE=16000", "AIIOT_XIAOZHI__FRAME_DURATION=20ms"},
		limits: func(l *session.Limits) { l.HandshakeTimeout = time.Second },
	})
	h := srv.headers()

	c, _ := srv.dial(h)
	text(t, c, firmwareHello)
	_, b := read(t, c)
	var got map[string]any
	require.NoError(t, json.Unmarshal(b, &got))
	id := got["session_id"]
	require.NotEmpty(t, id)
	require.Equal(t, map[string]any{"type": "hello", "version": 1.0, "transport": "websocket", "session_id": id,
		"audio_params": map[string]any{"format": "opus", "sample_rate": 16000.0, "channels": 1.0, "frame_duration": 20.0}}, got)
	cs := srv.stub.session()
	media, ok := cs.Media()
	require.True(t, ok)
	require.Equal(t, 20*time.Millisecond, media.Down.FrameDuration)
	require.Equal(t, 60*time.Millisecond, media.Up.FrameDuration)

	for name, first := range map[string]string{
		"not hello":       `{"type":"listen","state":"start","mode":"auto"}`,
		"not JSON":        `hello`,
		"other transport": `{"type":"hello","transport":"udp"}`,
		"other codec":     `{"type":"hello","transport":"websocket","audio_params":{"format":"pcm"}}`,
		"odd rate":        `{"type":"hello","transport":"websocket","audio_params":{"sample_rate":44100}}`,
	} {
		c, _ := srv.dial(h)
		text(t, c, first)
		require.NotEqual(t, websocket.StatusCode(-1), closed(t, c), name)
	}
	c, _ = srv.dial(h)
	write(t, c, websocket.MessageBinary, []byte{1, 2, 3})
	closed(t, c)
	c, _ = srv.dial(h)
	start := time.Now()
	closed(t, c)
	require.Less(t, time.Since(start), 8*time.Second, "silence is cut off")
}

func TestMalformedMessages(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	h := srv.headers()
	c, _ := srv.connect(h, firmwareHello)
	for _, s := range []string{
		``, `nope`, `[]`, `null`, `{}`, `{"type":7}`, `{"type":"from the future"}`, `{"type":"iot","states":[]}`,
		`{"type":"listen"}`, `{"type":"listen","state":"start","mode":"telepathy"}`, `{"type":"listen","state":"dance"}`,
		`{"type":"mcp"}`, `{"type":"mcp","payload":"text"}`, `{"type":"mcp","payload":[1]}`, firmwareHello,
	} {
		text(t, c, s)
	}
	write(t, c, websocket.MessageBinary, nil)
	text(t, c, `{"session_id":"anything","type":"mcp","payload":{"jsonrpc":"2.0","id":1,"result":{"a":"<&>"}}}`)
	m, ok := srv.stub.message().(core.MCP)
	require.True(t, ok, "only the good message arrives")
	require.Equal(t, `{"jsonrpc":"2.0","id":1,"result":{"a":"<&>"}}`, string(m.Payload))
	text(t, c, `{"type":"abort"}`)
	require.Equal(t, core.MediaAbort{}, srv.stub.message())

	// A header that does not fit its frame means the framing is broken.
	for framing, frames := range map[string][][]byte{
		"2": {{0, 2, 0, 0}, append(append(make([]byte, 12), 0, 0, 0, 9), 1)},
		"3": {{0, 0}, {0, 0, 0, 9, 1}},
	} {
		h["Protocol-Version"] = framing
		for _, frame := range frames {
			c, _ := srv.connect(h, firmwareHello)
			write(t, c, websocket.MessageBinary, frame)
			closed(t, c)
		}
	}
}

func TestMessagesToTheDevice(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	h := srv.headers()
	h["Protocol-Version"] = "2"
	c, id := srv.connect(h, firmwareHello)
	cs := srv.stub.session()
	expect := func(m core.Message, want string) {
		t.Helper()
		require.NoError(t, cs.Send(m))
		typ, b := read(t, c)
		require.Equal(t, websocket.MessageText, typ)
		var v map[string]any
		require.NoError(t, json.Unmarshal(b, &v))
		require.Equal(t, id, v["session_id"])
		delete(v, "session_id")
		got, err := json.Marshal(v)
		require.NoError(t, err)
		require.JSONEq(t, want, string(got))
	}
	expect(core.MediaOpen{Direction: core.Down}, `{"type":"tts","state":"start"}`)
	expect(core.Transcript{Role: core.RoleAssistant, Text: "a sentence"}, `{"type":"tts","state":"sentence_start","text":"a sentence"}`)
	expect(core.MediaClose{Direction: core.Down}, `{"type":"tts","state":"stop"}`)
	expect(core.Transcript{Role: core.RoleUser, Text: "heard"}, `{"type":"stt","text":"heard"}`)
	expect(core.Emotion{Name: "happy", Text: "🙂"}, `{"type":"llm","emotion":"happy","text":"🙂"}`)
	expect(core.MCP{Payload: json.RawMessage(`{"jsonrpc":"2.0","id":1}`)}, `{"type":"mcp","payload":{"jsonrpc":"2.0","id":1}}`)
	expect(core.Native{Name: "system", Payload: json.RawMessage(`{"command":"reboot","type":"x"}`)}, `{"type":"system","command":"reboot"}`)
	expect(core.Native{Name: "alert", Payload: json.RawMessage(`{"status":"s","message":"m","emotion":"sad"}`)},
		`{"type":"alert","status":"s","message":"m","emotion":"sad"}`)
	expect(core.Native{Name: "notify", Payload: json.RawMessage(`{"audio_url":"http://example.com/a.ogg"}`)},
		`{"type":"notify","audio_url":"http://example.com/a.ogg"}`)
	expect(core.Native{Name: "custom", Payload: json.RawMessage(`{"payload":{"a":1}}`)}, `{"type":"custom","payload":{"a":1}}`)

	require.NoError(t, cs.Send(core.MediaFrame{Payload: []byte("opus"), Timestamp: 1200 * time.Millisecond}))
	typ, b := read(t, c)
	require.Equal(t, websocket.MessageBinary, typ)
	require.Equal(t, []byte{0, 2, 0, 0, 0, 0, 0, 0}, b[:8])
	require.EqualValues(t, 1200, binary.BigEndian.Uint32(b[8:]))
	require.EqualValues(t, 4, binary.BigEndian.Uint32(b[12:]))
	require.Equal(t, "opus", string(b[16:]))

	for _, m := range []core.Message{
		core.MediaOpen{Direction: core.Up}, core.MediaClose{Direction: core.Up}, core.MediaAbort{}, core.WakeWord{},
		core.ServiceCall{Service: "x"}, core.ServiceReply{}, core.PropertyReport{}, core.Event{}, core.Presence{},
		core.OTAStatus{}, core.Native{Name: "goodbye"}, core.Transcript{Role: "tool"},
	} {
		require.ErrorIs(t, cs.Send(m), core.ErrUnsupported, "%T", m)
	}
	require.Error(t, cs.Send(core.MCP{Payload: json.RawMessage(`{`)}))
	require.Error(t, cs.Send(core.Native{Name: "system", Payload: json.RawMessage(`[1]`)}))

	// Uplink audio with a timestamp, and a device without MCP.
	frame := []byte{0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 60, 0, 0, 0, 2, 7, 8, 9}
	write(t, c, websocket.MessageBinary, frame)
	require.Eventually(t, func() bool {
		var ok bool
		srv.stub.set(func(s *stub) {
			ok = len(s.uplink) == 1 && s.uplink[0].Timestamp == 60*time.Millisecond && string(s.uplink[0].Payload) == "\x07\x08"
		})
		return ok
	}, wait, 5*time.Millisecond)
	srv.connect(h, `{"type":"hello","transport":"websocket"}`)
	require.ErrorIs(t, srv.stub.session().Send(core.MCP{Payload: json.RawMessage(`{}`)}), core.ErrUnsupported)
}
