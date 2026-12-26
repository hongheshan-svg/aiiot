package mqtt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/packets"

	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// client is one client of the broker. Its ticket is set when the device has
// proven who it is, its link when the connection is served.
type client struct {
	ticket transport.Ticket
	link   *Link
	// The budget.
	messages, bytes float64
	refilled        time.Time
}

type hook struct {
	mochi.HookBase
	s *Server
}

func (h *hook) ID() string { return "devices" }

func (h *hook) Provides(b byte) bool {
	switch b {
	case mochi.OnConnect, mochi.OnConnectAuthenticate, mochi.OnSessionEstablished, mochi.OnACLCheck,
		mochi.OnPublish, mochi.OnPacketRead, mochi.OnDisconnect:
		return true
	}
	return false
}

// OnConnect refuses what no device does and would let a client leave something
// behind.
func (h *hook) OnConnect(cl *mochi.Client, pk packets.Packet) error {
	if c, ok := cl.Net.Conn.(*conn); ok {
		c.login.connected.Store(true)
	}
	if pk.Connect.WillFlag {
		return errors.New("mqtt: a will is not accepted")
	}
	cl.Properties.Clean = true
	cl.Properties.Props.SessionExpiryInterval = 0
	if cl.State.Keepalive == 0 || cl.State.Keepalive > maxKeepalive {
		cl.State.Keepalive = maxKeepalive
		cl.State.ServerKeepalive = true
	}
	return nil
}

func (h *hook) OnConnectAuthenticate(cl *mochi.Client, pk packets.Packet) bool {
	c, ok := cl.Net.Conn.(*conn)
	id := pk.Connect.ClientIdentifier
	if !ok || id == "" || id != cl.ID || strings.ContainsAny(id, "+#/$\x00") || len(pk.Connect.Password) > maxPasswordBytes {
		return false
	}
	header := http.Header{}
	header.Set(HeaderClientID, id)
	header.Set(HeaderUsername, string(pk.Connect.Username))
	header.Set("Authorization", "Bearer "+string(pk.Connect.Password))
	ctx, cancel := context.WithTimeout(context.Background(), h.s.o.HandshakeTimeout)
	defer cancel()
	t, err := h.s.o.Acceptor.Admit(ctx, transport.Handshake{
		Kind: transport.KindMQTT, RemoteAddr: c.remote.String(), Header: header,
	})
	if err != nil {
		return false // the acceptor has said why
	}
	c.client = &client{ticket: t, refilled: time.Now(),
		messages: float64(4 * h.s.o.MessageRate), bytes: float64(4 * h.s.o.ByteRate)}
	return true
}

func clientOf(cl *mochi.Client) *client {
	if c, ok := cl.Net.Conn.(*conn); ok {
		return c.client
	}
	return nil
}

func (h *hook) OnSessionEstablished(cl *mochi.Client, _ packets.Packet) {
	p := clientOf(cl)
	if p == nil {
		return
	}
	c := cl.Net.Conn.(*conn)
	c.opened()
	l := newLink(h.s, cl, c)
	// Under the lock of Stop, which closes what is not served.
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	if h.s.stopped {
		_ = c.Close()
		return
	}
	p.link = l
	h.s.conns[c.raw] = true
	h.s.serving.Go(func() { p.ticket.Serve(l) })
}

// OnACLCheck allows a device to publish on its own topic and to subscribe to
// the one it is sent to, which it need not do. No wildcard and no other topic,
// $SYS included, matches.
func (h *hook) OnACLCheck(cl *mochi.Client, topic string, write bool) bool {
	if write {
		return topic == UpTopic(cl.ID)
	}
	return topic == DownTopic(cl.ID)
}

// OnPublish hands a message to the session. The broker acknowledges it and does
// nothing else with it.
func (h *hook) OnPublish(cl *mochi.Client, pk packets.Packet) (packets.Packet, error) {
	if p := clientOf(cl); p != nil && p.link != nil && len(pk.Payload) > 0 {
		p.link.push(pk.Payload)
	}
	return pk, packets.CodeSuccessIgnore
}

// OnPacketRead holds a client to its budget.
func (h *hook) OnPacketRead(cl *mochi.Client, pk packets.Packet) (packets.Packet, error) {
	p := clientOf(cl)
	if p == nil {
		return pk, nil
	}
	now := time.Now()
	elapsed := now.Sub(p.refilled).Seconds()
	p.refilled = now
	messages, size := float64(h.s.o.MessageRate), float64(h.s.o.ByteRate)
	p.messages = min(p.messages+elapsed*messages, 4*messages) - 1
	p.bytes = min(p.bytes+elapsed*size, 4*size) - float64(pk.FixedHeader.Remaining+2)
	if p.messages < 0 || p.bytes < 0 {
		if p.link != nil {
			p.link.fail(transport.ErrTooLarge)
		}
		return pk, fmt.Errorf("%w: a device sends too much", packets.ErrRejectPacket)
	}
	return pk, nil
}

func (h *hook) OnDisconnect(cl *mochi.Client, err error, _ bool) {
	p := clientOf(cl)
	if p == nil || p.link == nil {
		return // handle gives the place back
	}
	l := p.link
	switch {
	case errors.Is(cl.StopCause(), packets.CodeDisconnect):
		l.fail(transport.ErrClosed)
	case errors.Is(err, packets.ErrPacketTooLarge):
		l.fail(transport.ErrTooLarge)
	default:
		l.fail(errors.New("mqtt: connection lost"))
	}
}
