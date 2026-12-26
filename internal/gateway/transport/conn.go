package transport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

var (
	// ErrClosed reports a connection that is closed or closing. Errors from
	// Conn that match it are a *ClosedError.
	ErrClosed = errors.New("transport: connection closed")
	// ErrTooLarge reports a frame over the size limit.
	ErrTooLarge = errors.New("transport: frame too large")
	// ErrTrack reports a frame of a track that cannot be queued. It matches
	// core.ErrUnsupported.
	ErrTrack = fmt.Errorf("%w: transport: only audio frames can be queued", core.ErrUnsupported)
)

// ClosedError is ErrClosed with the reason.
type ClosedError struct{ Reason core.CloseReason }

func (e *ClosedError) Error() string { return ErrClosed.Error() + ": " + string(e.Reason) }

// Is makes errors.Is(err, ErrClosed) true.
func (e *ClosedError) Is(target error) bool { return target == ErrClosed }

// closeGrace bounds how long a closing connection keeps sending queued control
// frames, such as a farewell.
const closeGrace = 2 * time.Second

// Options configures a Conn. All limits must be positive.
type Options struct {
	// MaxFrameBytes limits a sent frame. Transports limit received ones.
	MaxFrameBytes int
	// ControlQueue and MediaQueue are how many frames may wait per lane.
	ControlQueue int
	MediaQueue   int
	// WriteTimeout bounds the transmission of one frame.
	WriteTimeout time.Duration

	// OnClosing, if set, is called once, when the connection begins to close
	// for whatever reason. It must not block.
	OnClosing func(core.CloseReason)
	// Received, Sent and Dropped, if set, count frames.
	Received, Sent, Dropped func(Lane)
	// Tap, if set, sees each frame that was received (up) or written. It is on
	// the path of every frame: it must not block, keep or change the data, or
	// cost anything when nobody looks.
	Tap func(up bool, f Frame)
}

// Conn is a device connection as an adapter uses it. Send, Close and the other
// methods are safe for concurrent use; Recv is for one goroutine.
//
// Send only queues, so nothing above ever waits for a slow device. When the
// device does not keep up, the oldest waiting media frame makes room for a new
// one, because late audio is worthless. Control frames are never dropped: when
// their queue is full, or a frame cannot be written in time, the connection is
// closed as a slow consumer.
type Conn struct {
	id        string
	link      Link
	handshake Handshake
	opts      Options

	mu      sync.Mutex
	queue   []Frame // both lanes in order
	waiting [2]int  // queued frames by lane
	closing bool
	reason  core.CloseReason

	wake        chan struct{} // capacity 1: the queue or the state changed
	done        chan struct{}
	writes      context.Context // ended to give up on writing
	abortWrites context.CancelFunc
	active      atomic.Int64 // unix nanoseconds of the last frame either way
}

// NewConn wraps a link and starts its writer. The caller must Close it.
func NewConn(id string, l Link, h Handshake, o Options) *Conn {
	c := &Conn{
		id: id, link: l, handshake: h, opts: o,
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
	}
	c.writes, c.abortWrites = context.WithCancel(context.Background())
	c.touch()
	go c.write()
	return c
}

// ID identifies this connection across the cluster. It is the connection_id in
// the database, and protocols that need a session id should use it.
func (c *Conn) ID() string { return c.id }

// Kind returns the transport.
func (c *Conn) Kind() Kind { return c.link.Kind() }

// Encrypted reports whether the connection is encrypted; see Link.Encrypted.
func (c *Conn) Encrypted() bool { return c.link.Encrypted() }

// ForwardedProtoIgnored is that of a ForwardedLink, and false for other links.
func (c *Conn) ForwardedProtoIgnored() bool {
	l, ok := c.link.(ForwardedLink)
	return ok && l.ForwardedProtoIgnored()
}

// Handshake returns what the device presented when connecting.
func (c *Conn) Handshake() Handshake { return c.handshake }

// Media returns the audio parameters the transport fixes; see Link.Media.
func (c *Conn) Media() (core.MediaParams, bool) { return c.link.Media() }

// Recv returns the next frame. It has no context: Close unblocks it. Once the
// connection is closing, by either side, it discards what still arrives and
// returns a *ClosedError when the link is gone.
func (c *Conn) Recv() (Frame, error) {
	for {
		f, err := c.link.Read()
		if err != nil {
			reason := core.ReasonConnectionLost
			switch {
			case errors.Is(err, ErrClosed):
				reason = core.ReasonDeviceClosed
			case errors.Is(err, ErrTooLarge):
				reason = core.ReasonTooBig
			}
			c.Close(reason) // keeps an earlier reason
			return Frame{}, &ClosedError{c.Reason()}
		}
		if c.Reason() != "" {
			continue
		}
		c.touch()
		count(c.opts.Received, f.Lane)
		if c.opts.Tap != nil {
			c.opts.Tap(true, f)
		}
		return f, nil
	}
}

// Send queues a frame without blocking and takes over its data. It returns
// ErrTooLarge, ErrTrack or a *ClosedError when the connection is closing. A
// dropped media frame is not an error.
//
// Only audio is accepted as yet. Video needs a queue of its own that drops up
// to the next keyframe and can never push audio out.
func (c *Conn) Send(f Frame) error {
	if len(f.Data) > c.opts.MaxFrameBytes {
		return fmt.Errorf("%w: %d bytes, limit %d", ErrTooLarge, len(f.Data), c.opts.MaxFrameBytes)
	}
	if f.Track != core.TrackAudio {
		return fmt.Errorf("%w: got %s", ErrTrack, f.Track)
	}
	c.mu.Lock()
	if c.closing {
		defer c.mu.Unlock()
		return &ClosedError{c.reason}
	}
	dropped := false
	switch {
	case f.Lane == Control && c.waiting[Control] >= c.opts.ControlQueue:
		c.mu.Unlock()
		c.Close(core.ReasonSlowConsumer)
		c.abortWrites()
		return &ClosedError{c.Reason()}
	case f.Lane == Media && c.waiting[Media] >= c.opts.MediaQueue:
		oldest := slices.IndexFunc(c.queue, func(q Frame) bool { return q.Lane == Media })
		c.queue = slices.Delete(c.queue, oldest, oldest+1)
		c.waiting[Media]--
		dropped = true
	}
	c.queue = append(c.queue, f)
	c.waiting[f.Lane]++
	c.mu.Unlock()
	if dropped {
		count(c.opts.Dropped, Media)
	}
	c.signal()
	return nil
}

// DiscardMedia removes the media frames that wait to be sent and returns their
// number. It is for interruptions; they do not count as dropped.
func (c *Conn) DiscardMedia() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.discardMedia()
}

func (c *Conn) discardMedia() int {
	n := c.waiting[Media]
	if n > 0 {
		c.queue = slices.DeleteFunc(c.queue, func(q Frame) bool { return q.Lane == Media })
		c.waiting[Media] = 0
	}
	return n
}

// Close begins to close the connection and returns at once. Control frames
// already queued are still sent, for a short time; media is not. The first
// reason wins, whichever side it came from. Done tells when it is finished.
func (c *Conn) Close(reason core.CloseReason) {
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		return
	}
	c.closing, c.reason = true, reason
	c.discardMedia()
	c.mu.Unlock()
	time.AfterFunc(closeGrace, c.abortWrites)
	c.signal()
	if c.opts.OnClosing != nil {
		c.opts.OnClosing(reason)
	}
}

// Reason is why the connection is closing, or empty while it is open.
func (c *Conn) Reason() core.CloseReason {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reason
}

// Done is closed when the link has been released.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Idle returns how long no frame has gone in either direction.
func (c *Conn) Idle() time.Duration { return time.Since(time.Unix(0, c.active.Load())) }

func (c *Conn) touch() { c.active.Store(time.Now().UnixNano()) }

func (c *Conn) signal() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// next takes the first queued frame. Without one, it reports whether the
// connection is closing.
func (c *Conn) next() (f Frame, ok, closing bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.queue) == 0 {
		return Frame{}, false, c.closing
	}
	f = c.queue[0]
	c.queue[0] = Frame{} // release the data
	c.queue = c.queue[1:]
	if len(c.queue) == 0 {
		c.queue = nil
	}
	c.waiting[f.Lane]--
	return f, true, false
}

func (c *Conn) write() {
	defer close(c.done)
	defer c.abortWrites()
	for {
		f, ok, closing := c.next()
		if closing {
			break
		}
		if !ok {
			<-c.wake
			continue
		}
		// The reason is set before the write is given up, because that can break
		// the link, and then Recv would report a lost connection.
		ctx, cancel := context.WithCancel(c.writes)
		late := time.AfterFunc(c.opts.WriteTimeout, func() {
			c.Close(core.ReasonSlowConsumer)
			cancel()
		})
		err := c.link.Write(ctx, f)
		late.Stop()
		cancel()
		if err != nil {
			switch { // an earlier reason stays
			case errors.Is(err, ErrClosed):
				c.Close(core.ReasonDeviceClosed)
			default:
				c.Close(core.ReasonConnectionLost)
			}
			break
		}
		c.touch()
		count(c.opts.Sent, f.Lane)
		if c.opts.Tap != nil {
			c.opts.Tap(false, f)
		}
	}
	c.link.Close(c.Reason())
}

func count(f func(Lane), l Lane) {
	if f != nil {
		f(l)
	}
}
