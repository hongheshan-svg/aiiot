package egress

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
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
	proxy := func(g *Guard) bool { return g.Client().Transport.(limiter).base.Proxy != nil }
	require.False(t, proxy(Default()), "a guarded connection must not go through a proxy")
	require.True(t, proxy(AllowingPrivate()))
	require.Same(t, Default(), (*Guard)(nil).Or())
	require.Same(t, open, open.Or())

	before := Default()
	t.Cleanup(func() { process.Store(before) })
	SetPolicy(Options{AllowPrivate: true})
	require.Same(t, AllowingPrivate(), Default())
	SetPolicy(Options{ExtraPorts: []int{8443}})
	require.NoError(t, Default().check("tcp", "8.8.8.8:8443", nil))
}

func TestOwnAddressesNetworksAndPorts(t *testing.T) {
	g := New(Options{
		LocalAddrs: func() ([]net.Addr, error) {
			return []net.Addr{
				&net.IPNet{IP: net.ParseIP("8.8.4.4"), Mask: net.CIDRMask(24, 32)},
				&net.IPNet{IP: net.ParseIP("2606:4700::1"), Mask: net.CIDRMask(64, 128)},
			}, nil
		},
		BlockedNetworks: []netip.Prefix{netip.MustParsePrefix("9.9.0.0/16"), netip.MustParsePrefix("2400:3200:64::/96")},
		ExtraPorts:      []int{8443},
	})
	for address, reason := range map[string]string{
		"8.8.4.4:443":               "of this server",
		"[::ffff:8.8.4.4]:443":      "of this server",
		"[64:ff9b::808:404]:443":    "of this server",
		"[2606:4700::1]:443":        "of this server",
		"9.9.9.9:443":               SettingNetworks,
		"[64:ff9b::909:909]:443":    SettingNetworks,
		"[2400:3200:64::a00:1]:443": SettingNetworks,
		"8.8.8.8:80":                SettingPorts,
		"8.8.8.8:22":                SettingPorts,
		"127.0.0.1:443":             Setting,
	} {
		err := g.check("tcp", address, nil)
		require.ErrorIs(t, err, ErrNotPublic, address)
		require.ErrorContains(t, err, reason, address)
	}
	for _, address := range []string{"8.8.8.8:443", "8.8.8.8:8443", "[2606:4700::1111]:443"} {
		require.NoError(t, g.check("tcp", address, nil), address)
	}
	unknown := New(Options{LocalAddrs: func() ([]net.Addr, error) { return nil, errors.New("no") }})
	require.ErrorIs(t, unknown.check("tcp", "8.8.8.8:443", nil), ErrNotPublic)

	require.ErrorContains(t, g.Check(t.Context(), "https://8.8.4.4/v1"), "of this server")
	require.ErrorContains(t, g.Check(t.Context(), "http://8.8.8.8/v1"), SettingPorts)
	require.NoError(t, g.Check(t.Context(), "wss://8.8.8.8/v1"))
	// The real list of this host's addresses is used at connect time.
	srv, _ := target(t)
	_, err := get(t, New(Options{}), srv.URL)
	require.ErrorIs(t, err, ErrNotPublic)
}

func TestLimits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		if r.URL.Path == "/error" {
			w.WriteHeader(http.StatusBadRequest)
		}
		for range n {
			_, _ = io.WriteString(w, "data: 1234\n\n") // 12 bytes
		}
		if r.URL.Path == "/event" {
			_, _ = io.WriteString(w, strings.Repeat("data: 1234\n", 20))
		}
	}))
	t.Cleanup(srv.Close)
	read := func(path string, l Limits) (string, error) {
		req, err := http.NewRequestWithContext(WithLimits(t.Context(), l), http.MethodGet, srv.URL+path, nil)
		require.NoError(t, err)
		res, err := AllowingPrivate().Client().Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		return string(b), err
	}
	body, err := read("/?n=10", Limits{Response: 120, Event: 12})
	require.NoError(t, err, "exactly at the limits")
	require.Len(t, body, 120)
	body, err = read("/?n=11", Limits{Response: 120})
	require.ErrorIs(t, err, ErrTooLarge)
	require.ErrorContains(t, err, "the response body is over the limit of 120 bytes")
	require.Len(t, body, 120)
	_, err = read("/event?n=3", Limits{Event: 50})
	require.ErrorContains(t, err, "an event of the stream")
	_, err = read("/error?n=3", Limits{ErrorBody: 20})
	require.ErrorContains(t, err, "the body of the error response")
	_, err = read("/?n=3000000", Limits{}) // 36 MB: beyond the default
	require.ErrorIs(t, err, ErrTooLarge)
}

func TestConnectionLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for c.Write(r.Context(), websocket.MessageBinary, make([]byte, 1000)) == nil {
		}
	}))
	t.Cleanup(srv.Close)
	ctx := WithLimits(t.Context(), Limits{Response: 10_000})
	c, _, err := websocket.Dial(ctx, srv.URL, &websocket.DialOptions{HTTPClient: AllowingPrivate().Client()})
	require.NoError(t, err)
	defer func() { _ = c.CloseNow() }()
	n := 0
	for ; err == nil; n++ {
		_, _, err = c.Read(t.Context())
	}
	require.ErrorIs(t, err, ErrTooLarge)
	require.Less(t, n, 12)
}
