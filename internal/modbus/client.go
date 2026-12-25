package modbus

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

// Port is the link a Client talks over, such as a net.Conn. A Read after the
// deadline fails with an error that is os.ErrDeadlineExceeded or a net.Error
// with Timeout.
type Port interface {
	io.ReadWriter
	SetReadDeadline(t time.Time) error
}

// Errors of the link.
var (
	// ErrTimeout: no complete response came in time. A write may or may not have
	// been carried out.
	ErrTimeout = errors.New("modbus: no response")
	// ErrNoisy: the link did not become quiet, so no request was sent.
	ErrNoisy = errors.New("modbus: the link does not become quiet")
)

// Observer is told what happens on the link, for counters. All methods must
// return quickly.
type Observer interface {
	Request(f Function)
	Timeout()
	Exception(code uint8)
	CRCError()
	BadResponse()
	Drained(bytes int)
}

type nobody struct{}

func (nobody) Request(Function) {}
func (nobody) Timeout()         {}
func (nobody) Exception(uint8)  {}
func (nobody) CRCError()        {}
func (nobody) BadResponse()     {}
func (nobody) Drained(int)      {}

// Options configures a Client. Zero values take the defaults.
type Options struct {
	// Framing defaults to RTU.
	Framing Framing
	// Timeout is how long a unit may take to answer, from the sending of the
	// request to the end of the response. Default 1s.
	Timeout time.Duration
	// Quiet is how long the link must have been silent after a failed request
	// before the next one is sent, so that a late response is not taken for the
	// next one's. Default 300ms.
	Quiet time.Duration
	// MaxDrain bounds the wait for that silence. Default 10s.
	MaxDrain time.Duration
	// Gap is the shortest time between the end of one exchange and the next
	// request.
	Gap time.Duration
	// Interjection recognises bytes that the link's owner puts between frames,
	// such as a keep-alive. It is asked about b where a frame could begin: n > 0
	// drops the first n bytes; more says that b may be the start of one and more
	// bytes are needed to tell.
	Interjection func(b []byte) (n int, more bool)
	Observer     Observer
}

// Client sends requests to the units on one link, one at a time. It is not safe
// for concurrent use.
//
// Modbus RTU has no transaction number, so a response is matched to a request by
// unit, function and length only. After a request has failed the Client drains
// the link until it has been quiet for Options.Quiet. A response that comes
// later than that after the last byte, and after the next request has been sent,
// cannot be told apart.
type Client struct {
	port Port
	o    Options
	buf  []byte // received and not yet used
	// dirty: the last request failed, more of its response may still come.
	dirty bool
	last  time.Time // end of the last exchange
	read  [512]byte
}

// NewClient returns a Client on port.
func NewClient(port Port, o Options) *Client {
	if o.Framing == nil {
		o.Framing = RTU{}
	}
	if o.Timeout <= 0 {
		o.Timeout = time.Second
	}
	if o.Quiet <= 0 {
		o.Quiet = 300 * time.Millisecond
	}
	if o.MaxDrain <= 0 {
		o.MaxDrain = 10 * time.Second
	}
	if o.Interjection == nil {
		o.Interjection = func([]byte) (int, bool) { return 0, false }
	}
	if o.Observer == nil {
		o.Observer = nobody{}
	}
	return &Client{port: port, o: o}
}

// Do sends one request and waits for its response. It does not retry: whether a
// request may be repeated is for the caller to say. The errors are ErrTimeout,
// ErrCRC, ErrBadResponse, ErrNoisy, ErrRequest, an *ExceptionError, or the
// error of the port, after which the Client is of no more use.
func (c *Client) Do(unit uint8, r Request) (Response, error) {
	pdu, err := r.PDU()
	if err != nil {
		return Response{}, err
	}
	if err := c.clear(); err != nil {
		return Response{}, err
	}
	if wait := c.o.Gap - time.Since(c.last); wait > 0 && !c.last.IsZero() {
		time.Sleep(wait)
	}
	c.o.Observer.Request(r.Function)
	if _, err := c.port.Write(c.o.Framing.Encode(unit, pdu)); err != nil {
		return Response{}, fmt.Errorf("modbus: send: %w", err)
	}
	defer func() { c.last = time.Now() }()
	deadline := time.Now().Add(c.o.Timeout)
	for {
		c.interjections()
		answer, n, err := c.o.Framing.Decode(c.buf, unit, r)
		if c.waiting() {
			answer, n, err = nil, 0, nil
		}
		if err != nil {
			c.dirty = true
			if errors.Is(err, ErrCRC) {
				c.o.Observer.CRCError()
			} else {
				c.o.Observer.BadResponse()
			}
			return Response{}, err
		}
		if n > 0 {
			out, err := r.Parse(answer)
			c.buf = c.buf[n:]
			var exception *ExceptionError
			switch {
			case errors.As(err, &exception):
				c.o.Observer.Exception(exception.Code)
			case err != nil:
				c.dirty = true
				c.o.Observer.BadResponse()
			}
			return out, err
		}
		if err := c.receive(deadline); err != nil {
			if !timeout(err) {
				return Response{}, fmt.Errorf("modbus: receive: %w", err)
			}
			c.dirty = true
			c.o.Observer.Timeout()
			return Response{}, ErrTimeout
		}
	}
}

// Idle takes in what has arrived while no request was in flight: interjections
// are recognised, anything else is dropped. It does not wait.
func (c *Client) Idle() error {
	// A link that never stops talking must not keep the caller here.
	for start := time.Now(); time.Since(start) < c.o.Quiet; {
		err := c.receive(time.Now().Add(time.Millisecond))
		c.discard()
		if err != nil {
			if timeout(err) {
				return nil
			}
			return fmt.Errorf("modbus: receive: %w", err)
		}
	}
	return nil
}

// clear empties the link before a request.
func (c *Client) clear() error {
	if !c.dirty {
		return c.Idle()
	}
	c.discard()
	end := time.Now().Add(c.o.MaxDrain)
	quiet := time.Now().Add(c.o.Quiet)
	for {
		err := c.receive(quiet)
		if err == nil {
			// Only bytes that are no interjection break the silence.
			if c.discard() > 0 {
				quiet = time.Now().Add(c.o.Quiet)
			}
			if time.Now().After(end) {
				return ErrNoisy
			}
			continue
		}
		if !timeout(err) {
			return fmt.Errorf("modbus: receive: %w", err)
		}
		c.dirty = false
		return nil
	}
}

// receive reads once into the buffer.
func (c *Client) receive(deadline time.Time) error {
	if err := c.port.SetReadDeadline(deadline); err != nil {
		return err
	}
	n, err := c.port.Read(c.read[:])
	c.buf = append(c.buf, c.read[:n]...)
	if n > 0 {
		return nil
	}
	return err
}

// interjections drops those at the start of the buffer.
func (c *Client) interjections() {
	for len(c.buf) > 0 {
		n, more := c.o.Interjection(c.buf)
		if more || n <= 0 {
			return
		}
		c.buf = c.buf[min(n, len(c.buf)):]
	}
}

// waiting reports that the buffer may hold the start of an interjection, which
// must not be taken for the start of a frame.
func (c *Client) waiting() bool {
	if len(c.buf) == 0 {
		return false
	}
	_, more := c.o.Interjection(c.buf)
	return more
}

// discard empties the buffer except for the start of an interjection, and
// returns how many bytes it dropped that were none.
func (c *Client) discard() int {
	dropped := 0
	for len(c.buf) > 0 {
		n, more := c.o.Interjection(c.buf)
		if more {
			break
		}
		if n <= 0 {
			n, dropped = 1, dropped+1
		}
		c.buf = c.buf[min(n, len(c.buf)):]
	}
	if len(c.buf) == 0 {
		c.buf = nil
	}
	if dropped > 0 {
		c.o.Observer.Drained(dropped)
	}
	return dropped
}

func timeout(err error) bool {
	var n net.Error
	return errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &n) && n.Timeout())
}
