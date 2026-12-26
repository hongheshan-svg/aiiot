package natsbus

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
)

// The client library's Fetch withdraws a request in the background and drops
// what still arrives for it, which leaves the message unacknowledged until the
// ack wait has passed. So the driver sends pull requests itself: the inbox of a
// request is drained, and whatever arrives for it is handed back.

const (
	// Subjects of the JetStream API, without a domain or account prefix, and of
	// the acknowledgement expected for a delivered message.
	pullSubject = "$JS.API.CONSUMER.MSG.NEXT.%s.%s"
	ackPrefix   = "$JS.ACK."

	// pullExpiry is how long the server holds a request without a message.
	pullExpiry = 30 * time.Second
	// withdrawTimeout bounds the wait for the server to confirm that it knows a
	// request is gone. It is one round trip unless the server does not answer.
	withdrawTimeout = 2 * time.Second

	ackBody  = "+ACK"
	nakBody  = "-NAK"
	termBody = "+TERM"
)

// pull is one request for one message, with its own inbox.
type pull struct {
	nc  *nats.Conn
	log *slog.Logger
	sub *nats.Subscription
	// replies holds what arrived and nobody has taken yet.
	replies chan *nats.Msg

	mu      sync.Mutex
	stopped bool // what arrives from now on is handed back

	once sync.Once
}

func newPull(nc *nats.Conn, log *slog.Logger) (*pull, error) {
	p := &pull{nc: nc, log: log, replies: make(chan *nats.Msg, 4)}
	sub, err := nc.Subscribe(nc.NewInbox(), p.receive)
	if err != nil {
		return nil, err
	}
	p.sub = sub
	return p, nil
}

// request asks the server for one message.
func (p *pull) request(stream, durable string) error {
	body, err := json.Marshal(struct {
		Expires   time.Duration `json:"expires"`
		Batch     int           `json:"batch"`
		Heartbeat time.Duration `json:"idle_heartbeat"`
	}{pullExpiry, 1, pullHeartbeat})
	if err != nil {
		return err
	}
	return p.nc.PublishRequest(fmt.Sprintf(pullSubject, stream, durable), p.sub.Subject, body)
}

// isDelivery tells a stream message from a status of the request.
func isDelivery(m *nats.Msg) bool { return strings.HasPrefix(m.Reply, ackPrefix) }

// receive runs on the goroutine of the subscription.
func (p *pull) receive(m *nats.Msg) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.stopped {
		select {
		case p.replies <- m:
			return
		default:
		}
	}
	p.handBack(m)
}

// handBack returns a delivery that no handler will see.
func (p *pull) handBack(m *nats.Msg) {
	if !isDelivery(m) {
		return
	}
	if err := p.nc.Publish(m.Reply, []byte(nakBody)); err != nil {
		p.log.Warn("bus message not handed back, it will be redelivered after the ack wait", "error", err)
	}
}

// wait returns the delivery, or neither a message nor an error when the request
// expired or ctx ended. done reports that the server has finished the request,
// so that nothing more can arrive for it.
func (p *pull) wait(ctx context.Context) (msg *nats.Msg, done bool, err error) {
	heartbeat := time.NewTimer(2 * pullHeartbeat)
	defer heartbeat.Stop()
	expiry := time.NewTimer(pullExpiry + time.Second)
	defer expiry.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, false, nil
		case <-expiry.C:
			return nil, false, nil
		case <-heartbeat.C:
			return nil, false, nats.ErrNoHeartbeat
		case m := <-p.replies:
			if isDelivery(m) {
				return m, true, nil
			}
			switch status := m.Header.Get("Status"); status {
			case "100": // idle heartbeat
				heartbeat.Reset(2 * pullHeartbeat)
			case "404", "408": // no message, expired
				return nil, true, nil
			case "503":
				return nil, true, nats.ErrNoResponders
			default:
				return nil, true, fmt.Errorf("pull refused: %s %s", status, m.Header.Get("Description"))
			}
		}
	}
}

// close drops the inbox of a request the server has finished.
func (p *pull) close() {
	p.once.Do(func() { _ = p.sub.Unsubscribe() }) // fails only if the connection is gone
}

// withdraw cancels a request that may still be open. When it returns, the
// server delivers nothing more to it, and what was already on its way has been
// handed back. Concurrent calls all wait for that.
//
// Draining removes the interest in the inbox and then makes a round trip. The
// server has sent everything it was going to send before it answers, and finds
// no receiver for later deliveries, which it then queues again at once.
func (p *pull) withdraw() {
	p.once.Do(func() {
		p.mu.Lock()
		p.stopped = true
		for len(p.replies) > 0 {
			select {
			case m := <-p.replies:
				p.handBack(m)
			default:
			}
		}
		p.mu.Unlock()

		closed := make(chan struct{})
		p.sub.SetClosedHandler(func(string) { close(closed) })
		// Without a connection there is nobody to confirm anything.
		if !p.nc.IsConnected() || p.sub.Drain() != nil {
			_ = p.sub.Unsubscribe()
			return
		}
		select {
		case <-closed:
		case <-time.After(withdrawTimeout):
			// The draining goes on, and late deliveries are still handed back.
			p.log.Warn("bus pull withdrawal not confirmed in time")
		}
	})
}
