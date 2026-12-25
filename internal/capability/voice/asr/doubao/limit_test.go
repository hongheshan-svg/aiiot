package doubao

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress/egresstest"
)

// frame is a full response of the server, with the payload as it is or gzipped.
func frame(payload []byte, compress bool) []byte {
	compression := byte(0)
	if compress {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		_, _ = w.Write(payload)
		_ = w.Close()
		payload, compression = b.Bytes(), gzipped
	}
	out := []byte{0x11, msgFullResponse << 4, serialJSON<<4 | compression, 0}
	out = binary.BigEndian.AppendUint32(out, uint32(len(payload)))
	return append(out, payload...)
}

func TestResponsesAreBounded(t *testing.T) {
	huge := []byte(`{"result":{"text":"` + strings.Repeat("a", 8<<20) + `"}}`)
	small := []byte(`{"audio_info":{"duration":1},"padding":"` + strings.Repeat("a", 500<<10) + `"}`)
	for name, tc := range map[string]struct {
		frame []byte
		want  string
	}{
		"one message":        {frame(huge, false), "a message is over the limit"},
		"compressed message": {frame(huge, true), "a decompressed message is over the limit"},
		"endless messages":   {frame(small, false), "on the connection is over the limit"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer func() { _ = conn.CloseNow() }()
				if _, _, err := conn.Read(r.Context()); err != nil {
					return
				}
				for range 200 {
					if conn.Write(r.Context(), websocket.MessageBinary, tc.frame) != nil {
						return
					}
				}
				for {
					if _, _, err := conn.Read(r.Context()); err != nil {
						return
					}
				}
			}))
			t.Cleanup(srv.Close)
			p, err := New(Config{Config: volc.Config{AppID: "app", Secret: "k", Endpoint: "ws" + strings.TrimPrefix(srv.URL, "http"), Egress: egress.AllowingPrivate()}}, nil)
			require.NoError(t, err)
			peak := egresstest.PeakHeap(func() {
				var s asr.Session
				if s, err = p.Open(t.Context(), asr.Options{}); err != nil {
					return
				}
				defer func() { _ = s.Close() }()
				for err == nil {
					_, err = s.Recv()
				}
			})
			require.ErrorIs(t, err, provider.ErrBadResponse)
			require.ErrorContains(t, err, tc.want)
			require.Less(t, len(err.Error()), 500)
			require.Less(t, peak, uint64(128<<20))
		})
	}
}
