package udp

import (
	"cmp"
	"slices"
	"time"
)

// Audio leaves a channel in the order of its sequence. A packet that is next
// goes on at once. Behind a missing one, at most holdPackets wait for it, and no
// longer than holdFor; then they go on, with the number of those missing, and it
// is dropped should it still come. One goroutine at a time hands over, so that
// none overtakes another, and the others leave their packets to it instead of
// waiting. While nothing is missing there is no timer and nothing is kept.

const (
	holdPackets = 2
	holdFor     = 80 * time.Millisecond
	// maxDue bounds what waits for a consumer that does not keep to its
	// contract of not blocking.
	maxDue = 256
)

// gap is what waits behind a missing packet.
type gap struct {
	held  []packet // by sequence
	timer *time.Timer
}

// delivery is a packet whose turn has come.
type delivery struct {
	packet
	lost int // how many are missing directly before it
}

// deliver hands p on in its turn.
func (c *Channel) deliver(p packet) {
	c.mu.Lock()
	if !c.closed && p.seq == c.next && c.gap == nil && !c.handing {
		c.next++
		c.handing = true
		c.mu.Unlock()
		c.taker(p.payload, p.timestamp, 0)
		c.mu.Lock()
		c.drain()
		return
	}
	c.put(p)
	c.hand()
}

// deliverRow hands on packets that have waited to be confirmed, by sequence:
// none of them waits any longer.
func (c *Channel) deliverRow(row []packet) {
	c.mu.Lock()
	for _, p := range row {
		c.put(p)
	}
	c.release()
}

// Flush hands on what waits behind a missing packet, without waiting for it any
// longer.
func (c *Channel) Flush() {
	c.mu.Lock()
	c.release()
}

// release ends any waiting and unlocks c.mu, which is held.
func (c *Channel) release() {
	if c.gap != nil && !c.closed {
		c.settle(c.gap.held, true)
	}
	c.hand()
}

func (c *Channel) expire(g *gap) {
	c.mu.Lock()
	if c.gap != g { // closed or filled meanwhile
		c.mu.Unlock()
		return
	}
	c.release()
}

// put queues p, or holds it back while an earlier packet is missing. c.mu is
// held.
func (c *Channel) put(p packet) {
	if c.closed || p.seq < c.next {
		return // too late
	}
	if c.gap == nil && p.seq == c.next {
		c.queue(p)
		return
	}
	var held []packet
	if c.gap != nil {
		held = c.gap.held
	}
	i, _ := slices.BinarySearchFunc(held, p.seq, func(q packet, seq uint32) int { return cmp.Compare(q.seq, seq) })
	c.settle(slices.Insert(held, i, p), false)
}

// settle queues of held, which is by sequence, what waits no longer, and keeps
// the rest. c.mu is held.
func (c *Channel) settle(held []packet, all bool) {
	for len(held) > 0 && (all || held[0].seq == c.next || len(held) > holdPackets) {
		c.queue(held[0])
		held = held[1:]
	}
	switch {
	case len(held) == 0:
		if c.gap != nil {
			c.gap.timer.Stop()
			c.gap = nil
		}
		return
	case c.gap == nil:
		g := &gap{}
		g.timer = time.AfterFunc(holdFor, func() { c.expire(g) })
		c.gap = g
	}
	c.gap.held = held
}

// queue gives p its turn. c.mu is held.
func (c *Channel) queue(p packet) {
	if len(c.due) < maxDue {
		c.due = append(c.due, delivery{p, int(p.seq - c.next)})
	}
	c.next = p.seq + 1
}

// hand hands over what is queued, unless somebody is doing that already, and
// unlocks c.mu, which is held.
func (c *Channel) hand() {
	if c.handing {
		c.mu.Unlock()
		return
	}
	c.handing = true
	c.drain()
}

// drain is the work of whoever hands over. It unlocks c.mu, which is held.
func (c *Channel) drain() {
	for len(c.due) > 0 && !c.closed {
		due := c.due
		c.due = nil
		c.mu.Unlock()
		for _, d := range due {
			c.taker(d.payload, d.timestamp, d.lost)
		}
		c.mu.Lock()
	}
	c.handing = false
	c.mu.Unlock()
}
