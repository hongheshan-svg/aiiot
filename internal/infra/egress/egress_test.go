package egress

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

func TestPublic(t *testing.T) {
	for class, addresses := range map[string][]string{
		"loopback":        {"127.0.0.1", "127.255.255.254", "::1"},
		"private":         {"10.0.0.1", "172.16.0.1", "172.31.255.255", "192.168.1.1"},
		"link-local":      {"169.254.169.254", "169.254.0.23", "fe80::1", "fe80::1%eth0"},
		"carrier NAT":     {"100.64.0.1", "100.100.100.200", "100.127.255.255"},
		"unique local":    {"fc00::1", "fd00:ec2::254"},
		"site local":      {"fec0::1"},
		"unspecified":     {"0.0.0.0", "0.1.2.3", "::"},
		"multicast":       {"224.0.0.1", "239.255.255.255", "ff02::1", "ff0e::1"},
		"reserved":        {"240.0.0.1", "255.255.255.255", "198.18.0.1", "192.0.0.192", "192.0.2.1", "203.0.113.1"},
		"cloud host":      {"168.63.129.16"},
		"mapped":          {"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", "::ffff:100.64.0.1", "::ffff:0.0.0.0"},
		"IPv4-compatible": {"::127.0.0.1"},
		"NAT64":           {"64:ff9b::7f00:1", "64:ff9b::a00:1", "64:ff9b:1::1"},
		"6to4 and Teredo": {"2002:7f00:1::1", "2001:0:4136:e378::1"},
		"documentation":   {"2001:db8::1", "3fff::1"},
	} {
		for _, a := range addresses {
			require.False(t, Public(netip.MustParseAddr(a)), "%s: %s", class, a)
		}
	}
	for _, a := range []string{"8.8.8.8", "1.1.1.1", "172.32.0.1", "100.128.0.1", "::ffff:8.8.8.8", "64:ff9b::808:808", "2606:4700::1111", "2400:3200::1"} {
		require.True(t, Public(netip.MustParseAddr(a)), a)
	}
	require.False(t, Public(netip.Addr{}))
}

func target(t *testing.T) (*httptest.Server, *atomic.Int64) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func get(t *testing.T, g *Guard, url string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)
	res, err := g.Client().Do(req)
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	return res, err
}

func resolveTo(addr string) func(context.Context, string) ([]netip.Addr, error) {
	return func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr(addr)}, nil
	}
}

func TestRefusesAtConnect(t *testing.T) {
	srv, hits := target(t)
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]

	for name, url := range map[string]string{
		"literal":   srv.URL,
		"localhost": "http://localhost" + port,
		"mapped":    "http://[::ffff:127.0.0.1]" + port,
		"metadata":  "http://169.254.169.254/latest/meta-data/",
	} {
		_, err := get(t, New(Options{}), url)
		require.ErrorIs(t, err, ErrNotPublic, name)
		require.True(t, Refused(err), name)
		require.ErrorContains(t, err, Setting, name)
	}
	// A name that looks public and resolves to this machine.
	_, err := get(t, New(Options{Resolve: resolveTo("127.0.0.1")}), "http://api.vendor.example"+port)
	require.ErrorIs(t, err, ErrNotPublic)
	require.Zero(t, hits.Load())

	// The allowance.
	res, err := get(t, New(Options{AllowPrivate: true, Resolve: resolveTo("127.0.0.1")}), "http://api.vendor.example"+port)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	_, err = get(t, AllowingPrivate(), srv.URL)
	require.NoError(t, err)
	require.EqualValues(t, 2, hits.Load())
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	srv, hits := target(t)
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirect.Close)
	_, err := get(t, AllowingPrivate(), redirect.URL)
	require.ErrorIs(t, err, ErrRedirect)
	require.True(t, Refused(err))
	require.Zero(t, hits.Load())

	_, _, err = websocket.Dial(t.Context(), redirect.URL, &websocket.DialOptions{HTTPClient: AllowingPrivate().Client()})
	require.ErrorIs(t, err, ErrRedirect)
	require.Zero(t, hits.Load())
}

func TestWebSocket(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err == nil {
			_ = c.Close(websocket.StatusNormalClosure, "")
		}
	}))
	t.Cleanup(srv.Close)
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	dial := func(g *Guard) error {
		c, _, err := websocket.Dial(t.Context(), url, &websocket.DialOptions{HTTPClient: g.Client()})
		if c != nil {
			_ = c.CloseNow()
		}
		return err
	}
	require.ErrorIs(t, dial(New(Options{})), ErrNotPublic)
	require.NoError(t, dial(AllowingPrivate()))
}

func TestProxyAndDefault(t *testing.T) {
	proxy := func(g *Guard) bool { return g.Client().Transport.(*http.Transport).Proxy != nil }
	require.False(t, proxy(Default()), "a guarded connection must not go through a proxy")
	require.True(t, proxy(AllowingPrivate()))
	require.Same(t, Default(), (*Guard)(nil).Or())
	require.Same(t, open, open.Or())

	SetAllowPrivate(true)
	t.Cleanup(func() { SetAllowPrivate(false) })
	require.Same(t, AllowingPrivate(), Default())
}
