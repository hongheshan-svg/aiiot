package mqtt_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/mqtt"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/udp"
	"github.com/hongheshan-svg/aiiot/internal/sim/mqttclient"
)

// acceptor admits the password "good" and records what becomes of its links.
type acceptor struct {
	mu        sync.Mutex
	handshake transport.Handshake
	links     chan transport.Link
	frames    chan transport.Frame
	ended     chan error
	cancelled int
	hold      chan struct{} // if set, frames are not read until it is closed
}

func newAcceptor() *acceptor {
	return &acceptor{links: make(chan transport.Link, 64), frames: make(chan transport.Frame, 1024), ended: make(chan error, 64)}
}

func (a *acceptor) Admit(_ context.Context, h transport.Handshake) (transport.Ticket, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.handshake = h
	if h.Header.Get("Authorization") != "Bearer good" {
		return nil, transport.ErrUnauthenticated
	}
	return &ticket{a}, nil
}

type ticket struct{ a *acceptor }

func (t *ticket) Cancel() {
	t.a.mu.Lock()
	defer t.a.mu.Unlock()
	t.a.cancelled++
}

func (t *ticket) Serve(l transport.Link) {
	t.a.links <- l
	if t.a.hold != nil {
		<-t.a.hold
	}
	for {
		f, err := l.Read()
		if err != nil {
			l.Close(core.ReasonDeviceClosed)
			t.a.ended <- err
			return
		}
		t.a.frames <- f
	}
}

func start(t testing.TB, a *acceptor, change func(*mqtt.Options)) (*mqtt.Server, string) {
	t.Helper()
	media, err := udp.Listen("127.0.0.1:0", 1)
	require.NoError(t, err)
	o := mqtt.Options{
		Listeners: []mqtt.Listener{{Address: "127.0.0.1:0"}}, Acceptor: a, Media: media,
		MaxPerSource: 100, MaxOpening: 100, HandshakeTimeout: 2 * time.Second, MaxMessageBytes: 4096,
	}
	if change != nil {
		change(&o)
	}
	s, err := mqtt.New(o)
	require.NoError(t, err)
	require.NoError(t, s.Start(t.Context()))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		require.NoError(t, s.Stop(ctx))
		require.NoError(t, media.Close())
	})
	return s, s.Addr(0).String()
}

type inbox chan [2]string

func connect(t testing.TB, address, id string, change func(*mqttclient.Options)) (*mqttclient.Client, inbox, error) {
	t.Helper()
	in := make(inbox, 64)
	o := mqttclient.Options{ClientID: id, Username: "02:00:00:00:00:01", Password: "good",
		OnMessage: func(topic string, p []byte) { in <- [2]string{topic, string(p)} }}
	if change != nil {
		change(&o)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	c, err := mqttclient.Dial(ctx, address, o)
	if err == nil {
		t.Cleanup(c.Abort)
	}
	return c, in, err
}

func wait[T any](t testing.TB, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

func silent[T any](t testing.TB, c <-chan T) {
	t.Helper()
	select {
	case v := <-c:
		t.Fatalf("unexpected: %v", v)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestControlBothWaysWithoutSubscribing(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, nil)
	c, in, err := connect(t, address, "dev-1", nil)
	require.NoError(t, err)
	l := wait(t, a.links)
	require.Equal(t, transport.KindMQTT, l.Kind())
	require.False(t, l.Encrypted())
	require.Equal(t, "dev-1", a.handshake.Header.Get(mqtt.HeaderClientID))

	require.NoError(t, c.Publish(mqtt.UpTopic("dev-1"), []byte(`{"type":"hello"}`)))
	f := wait(t, a.frames)
	require.Equal(t, transport.Control, f.Lane)
	require.Equal(t, `{"type":"hello"}`, string(f.Data))

	require.NoError(t, l.Write(t.Context(), transport.Frame{Data: []byte("down")}))
	require.Equal(t, [2]string{mqtt.DownTopic("dev-1"), "down"}, wait(t, in))

	require.NoError(t, c.Close())
	require.ErrorIs(t, wait(t, a.ended), transport.ErrClosed)
}

func TestRefusals(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, nil)
	_, _, err := connect(t, address, "dev-1", func(o *mqttclient.Options) { o.Password = "bad" })
	require.ErrorIs(t, err, mqttclient.ErrRefused)
	_, _, err = connect(t, address, "dev-1", func(o *mqttclient.Options) { o.Will = mqtt.UpTopic("dev-1") })
	require.ErrorIs(t, err, mqttclient.ErrRefused)
	for _, id := range []string{"", "a/b", "a#", "+", "$SYS"} {
		_, _, err = connect(t, address, id, nil)
		require.ErrorIs(t, err, mqttclient.ErrRefused, "client id %q", id)
	}
	silent(t, a.links)
}

func TestTopics(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, nil)
	c1, in1, err := connect(t, address, "dev-1", nil)
	require.NoError(t, err)
	wait(t, a.links)
	c2, in2, err := connect(t, address, "dev-2", nil)
	require.NoError(t, err)
	l2 := wait(t, a.links)

	for _, filter := range []string{"#", "+/#", "devices/+/down", "devices/dev-2/down", "$SYS/#", mqtt.UpTopic("dev-2")} {
		code, err := c1.Subscribe(t.Context(), filter)
		require.NoError(t, err)
		require.GreaterOrEqual(t, code, byte(0x80), filter)
	}
	code, err := c1.Subscribe(t.Context(), mqtt.DownTopic("dev-1"))
	require.NoError(t, err)
	require.Less(t, code, byte(0x80))

	// Another device's topics, retained or not, reach nobody.
	for _, topic := range []string{mqtt.UpTopic("dev-2"), mqtt.DownTopic("dev-2"), mqtt.DownTopic("dev-1"), "$SYS/x"} {
		require.NoError(t, c1.Publish(topic, []byte("x")))
		require.NoError(t, c1.Retain(topic, []byte("x")))
	}
	silent(t, a.frames)
	silent(t, in1)
	silent(t, in2)

	// Its own messages come back to nobody either.
	require.NoError(t, c2.Publish(mqtt.UpTopic("dev-2"), []byte("mine")))
	require.Equal(t, "mine", string(wait(t, a.frames).Data))
	require.NoError(t, l2.Write(t.Context(), transport.Frame{Data: []byte("yours")}))
	require.Equal(t, "yours", wait(t, in2)[1])
	silent(t, in1)
}

func TestSecondConnectionReplaces(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, nil)
	c1, _, err := connect(t, address, "dev-1", nil)
	require.NoError(t, err)
	wait(t, a.links)
	// Without the password it cannot throw the device out.
	_, _, err = connect(t, address, "dev-1", func(o *mqttclient.Options) { o.Password = "stolen id" })
	require.Error(t, err)
	silent(t, c1.Done())
	_, _, err = connect(t, address, "dev-1", nil)
	require.NoError(t, err)
	wait(t, c1.Done())
	wait(t, a.ended)
}

func TestLimits(t *testing.T) {
	t.Run("size", func(t *testing.T) {
		a := newAcceptor()
		_, address := start(t, a, nil)
		c, _, err := connect(t, address, "dev-1", nil)
		require.NoError(t, err)
		wait(t, a.links)
		require.NoError(t, c.Publish(mqtt.UpTopic("dev-1"), make([]byte, 5000)))
		require.ErrorIs(t, wait(t, a.ended), transport.ErrTooLarge)
	})
	t.Run("rate", func(t *testing.T) {
		a := newAcceptor()
		_, address := start(t, a, func(o *mqtt.Options) { o.MessageRate = 5 })
		c, _, err := connect(t, address, "dev-1", nil)
		require.NoError(t, err)
		wait(t, a.links)
		for range 100 {
			if c.Publish(mqtt.UpTopic("dev-1"), []byte("x")) != nil {
				break
			}
		}
		require.Error(t, wait(t, a.ended))
		wait(t, c.Done())
		require.LessOrEqual(t, len(a.frames), 21)
	})
	t.Run("per source", func(t *testing.T) {
		a := newAcceptor()
		_, address := start(t, a, func(o *mqtt.Options) { o.MaxPerSource = 1 })
		_, _, err := connect(t, address, "dev-1", nil)
		require.NoError(t, err)
		_, _, err = connect(t, address, "dev-2", nil)
		require.Error(t, err)
	})
	t.Run("half open", func(t *testing.T) {
		a := newAcceptor()
		_, address := start(t, a, func(o *mqtt.Options) { o.HandshakeTimeout = 200 * time.Millisecond; o.MaxOpening = 2 })
		var silentConns []net.Conn
		for range 2 {
			c, err := net.Dial("tcp", address)
			require.NoError(t, err)
			defer c.Close()
			silentConns = append(silentConns, c)
		}
		time.Sleep(50 * time.Millisecond)
		_, _, err := connect(t, address, "dev-1", nil)
		require.Error(t, err, "no more may be opening")
		for _, c := range silentConns {
			require.NoError(t, c.SetReadDeadline(time.Now().Add(2*time.Second)))
			_, err := c.Read(make([]byte, 1))
			require.Error(t, err)
			require.NotErrorIs(t, err, context.DeadlineExceeded)
		}
		require.Eventually(t, func() bool { _, _, err := connect(t, address, "dev-1", nil); return err == nil }, 2*time.Second, 50*time.Millisecond)
	})
	t.Run("keepalive", func(t *testing.T) {
		a := newAcceptor()
		_, address := start(t, a, nil)
		// Announces six seconds and then says nothing.
		conn, err := net.Dial("tcp", address)
		require.NoError(t, err)
		if testing.Short() {
			t.Skip("takes nine seconds")
		}
		_, err = mqttclient.Open(t.Context(), mute{conn}, mqttclient.Options{ClientID: "dev-1", Password: "good",
			Username: "u", KeepAlive: 6 * time.Second})
		require.NoError(t, err)
		wait(t, a.links)
		select {
		case <-a.ended:
		case <-time.After(20 * time.Second):
			t.Fatal("a silent connection lives on")
		}
	})
}

// mute lets the CONNECT through and swallows everything after.
type mute struct{ net.Conn }

func (m mute) Write(b []byte) (int, error) {
	if len(b) > 0 && b[0]>>4 != 1 {
		return len(b), nil
	}
	return m.Conn.Write(b)
}

// A reader that does not keep up makes the device wait, without growing a
// queue.
func TestBackPressure(t *testing.T) {
	a := newAcceptor()
	a.hold = make(chan struct{})
	_, address := start(t, a, func(o *mqtt.Options) { o.MessageRate = 10000 })
	c, _, err := connect(t, address, "dev-1", nil)
	require.NoError(t, err)
	wait(t, a.links)
	for i := range 100 {
		require.NoError(t, c.Publish(mqtt.UpTopic("dev-1"), fmt.Appendf(nil, "%d", i)))
	}
	close(a.hold)
	for i := range 100 {
		require.Equal(t, fmt.Sprint(i), string(wait(t, a.frames).Data))
	}
}

func TestMedia(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, nil)
	c, in, err := connect(t, address, "dev-1", nil)
	require.NoError(t, err)
	l := wait(t, a.links).(transport.DatagramLink)
	offer, err := l.OpenMedia(true)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", offer.Host, "the address the device connected to")
	require.Len(t, offer.Key, 16)
	require.Len(t, offer.Nonce, 16)
	second, err := l.OpenMedia(true)
	require.NoError(t, err)
	require.NotEqual(t, offer.Key, second.Key)

	// Told of the end of a media lane in order with the messages.
	require.NoError(t, c.Publish(mqtt.UpTopic("dev-1"), []byte("before")))
	require.Equal(t, "before", string(wait(t, a.frames).Data))
	l.CloseMedia(true)
	f := wait(t, a.frames)
	require.Equal(t, transport.Control, f.Lane)
	require.Empty(t, f.Data)
	l.CloseMedia(true)
	silent(t, a.frames)
	silent(t, in)
}

func TestProxyProtocol(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, func(o *mqtt.Options) {
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	})
	v2 := append([]byte("\r\n\r\n\x00\r\nQUIT\n"), 0x21, 0x11, 0, 12, 203, 0, 113, 7, 10, 0, 0, 1, 0, 0, 0, 0)
	binary.BigEndian.PutUint16(v2[24:], 5555)
	for name, c := range map[string]struct {
		header []byte
		remote string
	}{
		"v1": {[]byte("PROXY TCP4 198.51.100.4 10.0.0.1 4444 1883\r\n"), "198.51.100.4:4444"},
		"v2": {v2, "203.0.113.7:5555"},
	} {
		conn, err := net.Dial("tcp", address)
		require.NoError(t, err)
		_, err = conn.Write(c.header)
		require.NoError(t, err)
		client, err := mqttclient.Open(t.Context(), conn, mqttclient.Options{ClientID: name, Username: "u", Password: "good"})
		require.NoError(t, err, name)
		wait(t, a.links)
		require.Equal(t, c.remote, a.handshake.RemoteAddr)
		client.Abort()
	}
	// A trusted proxy that sends none, or garbage, is not listened to.
	_, _, err := connect(t, address, "dev-1", nil)
	require.Error(t, err)
}

func TestUntrustedProxyHeaderIsNotRead(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, nil)
	conn, err := net.Dial("tcp", address)
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.Write([]byte("PROXY TCP4 198.51.100.4 10.0.0.1 4444 1883\r\n"))
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	_, err = mqttclient.Open(ctx, conn, mqttclient.Options{ClientID: "dev-1", Username: "u", Password: "good"})
	require.Error(t, err)
}

func certificate(t testing.TB) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func TestTLSCountsAsEncrypted(t *testing.T) {
	cert, pool := certificate(t)
	a := newAcceptor()
	_, address := start(t, a, func(o *mqtt.Options) {
		o.Listeners = []mqtt.Listener{{Address: "127.0.0.1:0", TLS: &tls.Config{Certificates: []tls.Certificate{cert}}}}
	})
	_, _, err := connect(t, address, "dev-1", func(o *mqttclient.Options) { o.TLS = &tls.Config{RootCAs: pool} })
	require.NoError(t, err)
	require.True(t, wait(t, a.links).Encrypted())
	_, _, err = connect(t, address, "dev-2", nil)
	require.Error(t, err, "plain text is not spoken here")
}

func TestStopAndLeaks(t *testing.T) {
	before := runtime.NumGoroutine()
	a := newAcceptor()
	s, address := start(t, a, nil)
	var clients []*mqttclient.Client
	var links []transport.Link
	for i := range 20 {
		c, _, err := connect(t, address, fmt.Sprint("dev-", i), nil)
		require.NoError(t, err)
		clients, links = append(clients, c), append(links, wait(t, a.links))
	}
	half, err := net.Dial("tcp", address)
	require.NoError(t, err)
	defer half.Close()
	require.NoError(t, s.Stop(t.Context()))
	_, _, err = connect(t, address, "late", nil)
	require.Error(t, err)
	// What is served stays until its session closes it.
	silent(t, clients[0].Done())
	for _, l := range links {
		l.Close(core.ReasonShutdown)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	require.NoError(t, s.Wait(ctx))
	for _, c := range clients {
		wait(t, c.Done())
	}
	for end := time.Now().Add(3 * time.Second); runtime.NumGoroutine() > before && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		buf := make([]byte, 1<<20)
		assert.Failf(t, "goroutines left", "%d > %d\n%s", n, before,
			strings.TrimSpace(string(buf[:runtime.Stack(buf, true)])))
	}
}

// Whatever a connected device publishes, the node stays up and passes it on as
// it is.
func FuzzPayload(f *testing.F) {
	a := newAcceptor()
	_, address := start(f, a, func(o *mqtt.Options) { o.MessageRate, o.ByteRate = 1<<30, 1<<30 })
	c, _, err := connect(f, address, "fuzz", nil)
	require.NoError(f, err)
	wait(f, a.links)
	f.Add([]byte(`{"type":"hello"}`))
	f.Add([]byte{0})
	f.Fuzz(func(t *testing.T, p []byte) {
		if len(p) == 0 || len(p) > 3000 {
			return
		}
		require.NoError(t, c.Publish(mqtt.UpTopic("fuzz"), p))
		require.Equal(t, p, wait(t, a.frames).Data)
	})
}

// Whatever comes before a CONNECT, the server stays up.
func FuzzStream(f *testing.F) {
	a := newAcceptor()
	_, address := start(f, a, func(o *mqtt.Options) {
		o.HandshakeTimeout = 100 * time.Millisecond
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
		o.MaxPerSource, o.MaxOpening = 1000, 1000
	})
	f.Add([]byte("PROXY TCP4 198.51.100.4 10.0.0.1 4444 1883\r\n\x10\xff\xff\xff\x7f"))
	f.Add([]byte("\r\n\r\n\x00\r\nQUIT\n\x21\x21\xff\xff"))
	f.Add([]byte("PROXY UNKNOWN\r\n\x10\x0c\x00\x04MQTT\x04\x02\x00\x3c\x00\x00"))
	f.Fuzz(func(t *testing.T, b []byte) {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			t.Skip()
		}
		defer conn.Close()
		_, _ = conn.Write(b)
	})
}
