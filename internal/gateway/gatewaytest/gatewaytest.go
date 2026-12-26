// Package gatewaytest has a small device protocol, a client for it and a
// scriptable capability, for tests of the gateway. It also shows what the
// smallest useful adapter looks like. Nothing outside tests may import it.
//
// The protocol: text messages are core messages in their bus form, except for
// the opening {"hello": ...} exchange. A binary message starts with a type
// byte, 0 for an audio frame and 1 for a core message, because real protocols
// also put more than audio into binary messages.
package gatewaytest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const (
	// Protocol is the adapter's name. Products can only name real protocols, so
	// it borrows one.
	Protocol = "mqtt-thing"
	// TokenPath and SocketPath are the adapter's routes. The first takes the
	// product key and the device key and returns a token.
	TokenPath  = "/test/{product}/{device}/token"
	SocketPath = "/test/ws"
)

const (
	binaryAudio   byte = 0
	binaryMessage byte = 1
)

// Down is what the adapter tells every device to expect.
var Down = core.AudioParams{Codec: core.CodecOpus, SampleRate: 24000, Channels: 1, FrameDuration: 60 * time.Millisecond}

// Certificate writes a throwaway self-signed certificate for 127.0.0.1 and its
// key into dir, in PEM, and returns the two files. The certificate is also the
// CA file that verifies it.
func Certificate(dir string) (certFile, keyFile string, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "aiiot test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:    x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return "", "", err
	}
	private, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", "", err
	}
	certFile, keyFile = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	for file, block := range map[string]*pem.Block{
		certFile: {Type: "CERTIFICATE", Bytes: der}, keyFile: {Type: "EC PRIVATE KEY", Bytes: private},
	} {
		if err := os.WriteFile(file, pem.EncodeToMemory(block), 0o600); err != nil {
			return "", "", err
		}
	}
	return certFile, keyFile, nil
}

// Hello is the opening message in both directions.
type Hello struct {
	SessionID  string `json:"session_id,omitempty"`
	SampleRate int    `json:"sample_rate"`
	FrameMS    int    `json:"frame_ms"`
}

type helloFrame struct {
	Hello *Hello `json:"hello"`
}

// Adapter implements protocol.Adapter.
type Adapter struct {
	Store  *store.Store
	Tokens *token.Signer
	// InConversation, if set, makes the sessions such that they stay open
	// between conversations, and says whether that of a device has one.
	InConversation func(device uuid.UUID) bool

	mu   sync.Mutex
	peer protocol.Peer
}

// LastPeer returns what the last Open was given.
func (a *Adapter) LastPeer() protocol.Peer {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.peer
}

var _ protocol.Adapter = (*Adapter)(nil)

// New is a protocol.Factory.
func New(env protocol.Env) (protocol.Adapter, error) {
	return &Adapter{Store: env.Infra.Store, Tokens: env.Tokens}, nil
}

// Name implements protocol.Adapter.
func (a *Adapter) Name() string { return Protocol }

// Mount implements protocol.Adapter.
func (a *Adapter) Mount(r chi.Router, e protocol.Endpoints) {
	r.Get(TokenPath, a.issue)
	r.Method(http.MethodGet, SocketPath, e.WebSocket)
}

func (a *Adapter) issue(w http.ResponseWriter, r *http.Request) {
	boot := tenancy.Bypass(r.Context(), tenancy.DeviceBootstrap)
	p, err := a.Store.Client(boot).Product.Query().Where(product.Key(chi.URLParam(r, "product"))).Only(boot)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctx := tenancy.WithTenant(r.Context(), p.TenantID)
	d, err := a.Store.Client(ctx).Device.Query().
		Where(device.ProductID(p.ID), device.DeviceKey(chi.URLParam(r, "device"))).Only(ctx)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	t, err := a.Tokens.Issue(Protocol, core.DeviceRef{TenantID: p.TenantID, ProductID: p.ID, DeviceID: d.ID, DeviceKey: d.DeviceKey,
		Epoch:    core.Epoch(d.CredentialEpoch),
		Language: core.ParseLanguage(r.Header.Get("Accept-Language"))}, time.Minute)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write([]byte(t))
}

// Authenticate implements protocol.Adapter.
func (a *Adapter) Authenticate(_ context.Context, h transport.Handshake) (core.DeviceRef, error) {
	t, ok := strings.CutPrefix(h.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return core.DeviceRef{}, fmt.Errorf("%w: no bearer token", transport.ErrUnauthenticated)
	}
	ref, err := a.Tokens.Verify(Protocol, t)
	if err != nil {
		return core.DeviceRef{}, fmt.Errorf("%w: %w", transport.ErrUnauthenticated, err)
	}
	return ref, nil
}

// Open implements protocol.Adapter.
func (a *Adapter) Open(_ context.Context, c *transport.Conn, p protocol.Peer) (protocol.Session, error) {
	a.mu.Lock()
	a.peer = p
	a.mu.Unlock()
	f, err := c.Recv()
	if err != nil {
		return nil, err
	}
	var in helloFrame
	if f.Lane != transport.Control || json.Unmarshal(f.Data, &in) != nil || in.Hello == nil {
		return nil, errors.New("gatewaytest: expected hello")
	}
	media, fixed := c.Media()
	if !fixed {
		media = core.MediaParams{Down: Down, Up: core.AudioParams{
			Codec: core.CodecOpus, SampleRate: in.Hello.SampleRate, Channels: 1,
			FrameDuration: time.Duration(in.Hello.FrameMS) * time.Millisecond,
		}}
	}
	out, err := json.Marshal(helloFrame{&Hello{
		SessionID: c.ID(), SampleRate: media.Down.SampleRate, FrameMS: int(media.Down.FrameDuration.Milliseconds()),
	}})
	if err != nil {
		return nil, err
	}
	if err := c.Send(transport.Frame{Lane: transport.Control, Data: out}); err != nil {
		return nil, err
	}
	s := &session{c, media, p.Device.Language}
	if a.InConversation != nil {
		return &talker{s, func() bool { return a.InConversation(p.Device.DeviceID) }}, nil
	}
	return s, nil
}

type talker struct {
	*session
	talking func() bool
}

func (t *talker) InConversation() bool               { return t.talking() }
func (t *talker) EndConversation(_ core.CloseReason) {}

type session struct {
	c     *transport.Conn
	media core.MediaParams
	lang  string
}

func (s *session) Media() (core.MediaParams, bool) { return s.media, true }

func (s *session) Language() string { return s.lang }

func (s *session) Recv() (core.Message, error) {
	f, err := s.c.Recv()
	if err != nil {
		return nil, err
	}
	return decode(f)
}

func decode(f transport.Frame) (core.Message, error) {
	if f.Lane == transport.Control {
		return core.Unmarshal(f.Data)
	}
	if len(f.Data) == 0 {
		return nil, errors.New("gatewaytest: empty binary message")
	}
	if f.Data[0] == binaryMessage {
		return core.Unmarshal(f.Data[1:])
	}
	return core.MediaFrame{Track: f.Track, Payload: f.Data[1:], Timestamp: f.Timestamp, Lost: f.Lost}, nil
}

func encode(m core.Message) (transport.Frame, error) {
	if m, ok := m.(core.MediaFrame); ok {
		if m.Track != core.TrackAudio { // the binary form has no track
			return transport.Frame{}, core.ErrUnsupported
		}
		return transport.Frame{Lane: transport.Media, Data: append([]byte{binaryAudio}, m.Payload...), Timestamp: m.Timestamp}, nil
	}
	b, err := core.Marshal(m)
	return transport.Frame{Lane: transport.Control, Data: b}, err
}

// HarmlessNative implements protocol.NativeClassifier: the farewell of Close.
func (s *session) HarmlessNative(m core.Native) bool { return m.Name == "goodbye" }

func (s *session) Send(m core.Message) error {
	if _, ok := m.(core.OTAStatus); ok { // something this protocol lacks
		return core.ErrUnsupported
	}
	f, err := encode(m)
	if err != nil {
		return err
	}
	return s.c.Send(f)
}

func (s *session) Close(reason core.CloseReason) {
	_ = s.Send(core.Native{Name: "goodbye"}) // fails when the connection is gone
	s.c.Close(reason)
}

// Client is a device that speaks the protocol over a real WebSocket.
type Client struct {
	WS    *websocket.Conn
	Hello Hello // the platform's
}

// Dial connects to the server at base, an http:// URL, and says hello. The
// returned status is that of a refused handshake.
func Dial(ctx context.Context, base, token string, header ...http.Header) (c *Client, status int, err error) {
	ws, status, err := DialRaw(ctx, base, token, header...)
	if err != nil {
		return nil, status, err
	}
	c = &Client{WS: ws}
	b, err := json.Marshal(helloFrame{&Hello{SampleRate: 16000, FrameMS: 60}})
	if err != nil {
		return nil, 0, err
	}
	if err := ws.Write(ctx, websocket.MessageText, b); err != nil {
		return nil, 0, err
	}
	_, b, err = ws.Read(ctx)
	if err != nil {
		return nil, 0, err
	}
	return c, 0, json.Unmarshal(b, &helloFrame{&c.Hello})
}

// DialRaw connects without a hello. Each header is added to the handshake.
func DialRaw(ctx context.Context, base, token string, header ...http.Header) (*websocket.Conn, int, error) {
	h := http.Header{"Authorization": {"Bearer " + token}}
	for _, more := range header {
		for name, values := range more {
			h[name] = values
		}
	}
	ws, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(base, "http")+SocketPath,
		&websocket.DialOptions{HTTPHeader: h})
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	return ws, status, err
}

// Send sends a message as the device.
func (c *Client) Send(ctx context.Context, m core.Message) error {
	f, err := encode(m)
	if err != nil {
		return err
	}
	typ := websocket.MessageText
	if f.Lane == transport.Media {
		typ = websocket.MessageBinary
	}
	return c.WS.Write(ctx, typ, f.Data)
}

// SendBinary sends a control message inside a binary one.
func (c *Client) SendBinary(ctx context.Context, m core.Message) error {
	b, err := core.Marshal(m)
	if err != nil {
		return err
	}
	return c.WS.Write(ctx, websocket.MessageBinary, append([]byte{binaryMessage}, b...))
}

// Recv returns the next message from the platform.
func (c *Client) Recv(ctx context.Context) (core.Message, error) {
	typ, b, err := c.WS.Read(ctx)
	if err != nil {
		return nil, err
	}
	f := transport.Frame{Data: b}
	if typ == websocket.MessageBinary {
		f.Lane = transport.Media
	}
	return decode(f)
}

// Capability is a capability.Capability made of functions; each may be nil.
type Capability struct {
	Called   string
	OnAttach func(ctx context.Context, s capability.Session) error
	OnHandle func(ctx context.Context, s capability.Session, m core.Message)
	OnClose  func(s capability.Session)
	// OnCall makes the handler a capability.ServiceHandler that takes calls.
	OnCall func(ctx context.Context, call core.ServiceCall) (core.ServiceReply, bool, error)
	// SubDevices declares that it serves devices behind a gateway, as
	// capability.SubDeviceCapability.
	SubDevices bool
}

// Name implements capability.Capability.
func (c *Capability) Name() string { return c.Called }

// ServesSubDevices implements capability.SubDeviceCapability.
func (c *Capability) ServesSubDevices() bool { return c.SubDevices }

// Attach implements capability.Capability.
func (c *Capability) Attach(ctx context.Context, s capability.Session) (capability.Handler, error) {
	if c.OnAttach != nil {
		if err := c.OnAttach(ctx, s); err != nil {
			return nil, err
		}
	}
	h := &handler{c: c, s: s}
	if c.OnCall != nil {
		return serviceHandler{h}, nil
	}
	return h, nil
}

type handler struct {
	c    *Capability
	s    capability.Session
	once sync.Once
}

func (h *handler) Handle(ctx context.Context, m core.Message) {
	if h.c.OnHandle != nil {
		h.c.OnHandle(ctx, h.s, m)
	}
}

func (h *handler) Close() {
	h.once.Do(func() {
		if h.c.OnClose != nil {
			h.c.OnClose(h.s)
		}
	})
}

type serviceHandler struct{ *handler }

func (h serviceHandler) CallService(ctx context.Context, call core.ServiceCall) (core.ServiceReply, bool, error) {
	return h.c.OnCall(ctx, call)
}
