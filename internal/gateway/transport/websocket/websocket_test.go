package websocket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

const wait = 10 * time.Second

// acceptor tells whether the link it serves is encrypted, and hangs up.
type acceptor chan bool

func (a acceptor) Admit(context.Context, transport.Handshake) (transport.Ticket, error) {
	return a, nil
}

func (a acceptor) Serve(l transport.Link) {
	a <- l.Encrypted()
	l.Close(core.ReasonFinished)
}

func (acceptor) Cancel() {}

// Whether a connection is encrypted is told by TLS or by a trusted proxy.
func TestEncrypted(t *testing.T) {
	loopback := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	elsewhere := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	for _, c := range []struct {
		name    string
		tls     bool
		trusted []netip.Prefix
		proto   []string
		want    bool
	}{
		{name: "plain"},
		{name: "TLS", tls: true, want: true},
		{name: "trusted proxy, https", trusted: loopback, proto: []string{"https"}, want: true},
		{name: "trusted proxy, wss", trusted: loopback, proto: []string{"WSS"}, want: true},
		{name: "trusted proxy, http", trusted: loopback, proto: []string{"http"}},
		{name: "trusted proxy, no header", trusted: loopback},
		{name: "trusted proxy, the last entry counts", trusted: loopback, proto: []string{"https, http"}},
		{name: "trusted proxy, the last line counts", trusted: loopback, proto: []string{"http", "https"}, want: true},
		{name: "trusted proxy that says http over its own TLS", tls: true, trusted: loopback, proto: []string{"http"}},
		{name: "another address", trusted: elsewhere, proto: []string{"https"}},
		{name: "nobody is trusted", proto: []string{"https"}},
		{name: "another address over TLS", tls: true, trusted: elsewhere, proto: []string{"http"}, want: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := make(acceptor, 1)
			srv := httptest.NewUnstartedServer(Handler(got, Options{MaxFrameBytes: 1024, PingInterval: wait, TrustedProxies: c.trusted}))
			if c.tls {
				srv.StartTLS()
			} else {
				srv.Start()
			}
			defer srv.Close()
			header := http.Header{}
			for _, v := range c.proto {
				header.Add("X-Forwarded-Proto", v)
			}
			ctx, cancel := context.WithTimeout(t.Context(), wait)
			defer cancel()
			url := "ws" + strings.TrimPrefix(srv.URL, "http")
			ws, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: srv.Client(), HTTPHeader: header})
			require.NoError(t, err)
			defer func() { _ = ws.CloseNow() }()
			select {
			case encrypted := <-got:
				require.Equal(t, c.want, encrypted)
			case <-ctx.Done():
				t.Fatal("not served")
			}
		})
	}
}
