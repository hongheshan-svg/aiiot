package mqtt

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/packets"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/udp"
)

const (
	// controlWaiting is how many messages may wait to be read before the
	// device is made to wait, mediaWaiting how many audio packets before new
	// ones are dropped. The latter holds the audio of a wake word.
	controlWaiting = 32
	mediaWaiting   = 128
	// quiet is how long no audio has been sent when the next one begins
	// something.
	quiet = 300 * time.Millisecond
	// Audio and messages travel separately, and a message may overtake the audio
	// that was sent before it, such as the end of speech its last packets. While
	// audio is flowing, or is about to, messages are held back for a moment.
	overtaking = 60 * time.Millisecond
	flowing    = 200 * time.Millisecond
	beginning  = time.Second
)

var errNoMedia = errors.New("mqtt: this server has no UDP socket for audio")

// Link is the connection of one device: its MQTT connection and, while a
// conversation is open, its UDP channel.
type Link struct {
	s         *Server
	cl        *mochi.Client
	down      string
	local     net.Addr
	encrypted bool

	mu      sync.Mutex
	queue   []transport.Frame
	waiting [2]int // by lane
	err     error  // why nothing more will be read
	channel *udp.Channel
	opened  int // conversations, to tell their packets apart
	// When the channel was opened and last brought audio.
	openedAt, heardAt time.Time
	ready             chan struct{} // capacity 1: the queue or err changed
	room              chan struct{} // capacity 1: a control frame was taken

	// Used by the writer only.
	sentControl, sentMedia time.Time
}

var (
	_ transport.DatagramLink  = (*Link)(nil)
	_ transport.KeepAliveLink = (*Link)(nil)
)

func newLink(s *Server, cl *mochi.Client, c *conn) *Link {
	return &Link{s: s, cl: cl, down: DownTopic(cl.ID), local: c.LocalAddr(), encrypted: c.encrypted,
		ready: make(chan struct{}, 1), room: make(chan struct{}, 1)}
}

// Kind implements transport.Link.
func (l *Link) Kind() transport.Kind { return transport.KindMQTT }

// Encrypted implements transport.Link: whether the MQTT connection is over TLS.
// The key of the audio travels on it.
func (l *Link) Encrypted() bool { return l.encrypted }

// Media implements transport.Link: the adapter negotiates the parameters.
func (l *Link) Media() (core.MediaParams, bool) { return core.MediaParams{}, false }

// KeepsAlive implements transport.KeepAliveLink: the broker ends a connection
// whose pings stop.
func (l *Link) KeepsAlive() bool { return true }

// Read implements transport.Link.
func (l *Link) Read() (transport.Frame, error) {
	for {
		l.mu.Lock()
		if len(l.queue) > 0 {
			f := l.queue[0]
			l.queue[0] = transport.Frame{}
			if l.queue = l.queue[1:]; len(l.queue) == 0 {
				l.queue = nil
			}
			l.waiting[f.Lane]--
			l.mu.Unlock()
			if f.Lane == transport.Control {
				notify(l.room)
			}
			return f, nil
		}
		err := l.err
		l.mu.Unlock()
		if err != nil {
			return transport.Frame{}, err
		}
		<-l.ready
	}
}

func notify(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

func (l *Link) enqueue(f transport.Frame) {
	l.queue = append(l.queue, f)
	l.waiting[f.Lane]++
	notify(l.ready)
}

// push takes a message of the device, and waits while too many are unread,
// which stops the reading of the connection.
func (l *Link) push(payload []byte) {
	l.mu.Lock()
	channel := l.channel
	hold := channel != nil && (time.Since(l.heardAt) < flowing || time.Since(l.openedAt) < beginning)
	l.mu.Unlock()
	if hold {
		time.Sleep(overtaking)
	}
	if channel != nil {
		// What waits for a lost packet goes before what the device says next,
		// such as that it has stopped listening.
		channel.Flush()
	}
	for {
		l.mu.Lock()
		if l.err != nil {
			l.mu.Unlock()
			return
		}
		if l.waiting[transport.Control] < controlWaiting {
			l.enqueue(transport.Frame{Lane: transport.Control, Data: payload})
			l.mu.Unlock()
			return
		}
		l.mu.Unlock()
		select {
		case <-l.room:
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// fail ends the reading with err; what has arrived is still read. The first
// error stays.
func (l *Link) fail(err error) {
	l.mu.Lock()
	if l.err == nil {
		l.err = err
	}
	channel := l.channel
	l.channel = nil
	l.mu.Unlock()
	if channel != nil {
		channel.Close()
	}
	notify(l.ready)
	notify(l.room)
}

// OpenMedia implements transport.DatagramLink.
func (l *Link) OpenMedia(probe bool, frame time.Duration) (transport.MediaOffer, error) {
	media := l.s.o.Media
	if media == nil {
		return transport.MediaOffer{}, errNoMedia
	}
	l.CloseMedia(false)
	l.mu.Lock()
	l.opened++
	opened := l.opened
	l.mu.Unlock()
	channel, err := media.Open(udp.ChannelOptions{Probe: probe, FrameDuration: frame, Deliver: func(p []byte, stamp uint32, lost int) {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.err != nil || opened != l.opened || l.waiting[transport.Media] >= mediaWaiting {
			return
		}
		l.heardAt = time.Now()
		l.enqueue(transport.Frame{Lane: transport.Media, Data: p, Timestamp: time.Duration(stamp) * time.Millisecond, Lost: lost})
	}})
	if err != nil {
		return transport.MediaOffer{}, err
	}
	l.mu.Lock()
	gone := l.err != nil
	if !gone {
		l.channel, l.openedAt, l.heardAt = channel, time.Now(), time.Time{}
	}
	l.mu.Unlock()
	if gone {
		channel.Close()
		return transport.MediaOffer{}, transport.ErrClosed
	}
	host, port := l.s.o.MediaHost, l.s.o.MediaPort
	if host == "" {
		if h, _, err := net.SplitHostPort(l.local.String()); err == nil {
			host = h
		}
	}
	if port == 0 {
		port = media.Port()
	}
	return transport.MediaOffer{Host: host, Port: port, Key: channel.Key(), Nonce: channel.Nonce()}, nil
}

// CloseMedia implements transport.DatagramLink.
func (l *Link) CloseMedia(tell bool) {
	l.mu.Lock()
	channel := l.channel
	l.channel = nil
	l.opened++
	// What of the conversation has not been read yet goes with it.
	kept := l.queue[:0]
	for _, f := range l.queue {
		if f.Lane == transport.Control {
			kept = append(kept, f)
		}
	}
	clear(l.queue[len(kept):])
	l.queue, l.waiting[transport.Media] = kept, 0
	if tell && channel != nil && l.err == nil {
		l.enqueue(transport.Frame{Lane: transport.Control})
	}
	l.mu.Unlock()
	if channel != nil {
		channel.Close()
	}
}

// Write implements transport.Link.
func (l *Link) Write(ctx context.Context, f transport.Frame) error {
	if f.Lane == transport.Media {
		l.mu.Lock()
		channel := l.channel
		l.mu.Unlock()
		if channel == nil {
			return nil
		}
		now := time.Now()
		if wait := l.s.o.MediaDelay - now.Sub(l.sentControl); wait > 0 && now.Sub(l.sentMedia) > quiet {
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		l.sentMedia = time.Now()
		// A packet the network does not take is lost, as media may be.
		_ = channel.Send(f.Data)
		return nil
	}
	// Nor is what ends the playing to overtake the last of the audio.
	if wait := l.s.o.MediaDelay - time.Since(l.sentMedia); wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	defer context.AfterFunc(ctx, func() { l.cl.Stop(ctx.Err()) })()
	err := l.cl.WritePacket(packets.Packet{
		FixedHeader: packets.FixedHeader{Type: packets.Publish},
		TopicName:   l.down,
		Payload:     f.Data,
	})
	l.sentControl = time.Now()
	if errors.Is(err, mochi.ErrConnectionClosed) {
		return transport.ErrClosed
	}
	return err
}

// Close implements transport.Link.
func (l *Link) Close(core.CloseReason) {
	l.cl.Stop(errors.New("closed by the server"))
	l.fail(transport.ErrClosed)
}
