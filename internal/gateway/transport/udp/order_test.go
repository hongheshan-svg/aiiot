package udp

import (
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// sink is a consumer that records what it is handed: "seq" or "seq-lost".
type sink struct {
	mu  sync.Mutex
	got []string
}

func (s *sink) take(_ []byte, seq uint32, lost int) {
	v := fmt.Sprint(seq)
	if lost > 0 {
		v = fmt.Sprintf("%d-%d", seq, lost)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, v)
}

func (s *sink) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.got...)
}

func ordered() (*Channel, *sink) {
	s := &sink{}
	return &Channel{next: 1, taker: s.take}, s
}

// send gives the packet its sequence as timestamp.
func send(c *Channel, seqs ...uint32) {
	for _, n := range seqs {
		c.deliver(packet{seq: n, timestamp: n})
	}
}

func TestOrder(t *testing.T) {
	for _, c := range []struct {
		name    string
		arrive  []uint32
		atOnce  []string // handed over without waiting
		atLast  []string // once the wait is over
		waiting bool
	}{
		{name: "in order", arrive: []uint32{1, 2, 3}, atOnce: []string{"1", "2", "3"}},
		{name: "swapped", arrive: []uint32{1, 3, 2, 4}, atOnce: []string{"1", "2", "3", "4"}},
		{name: "two ahead", arrive: []uint32{1, 3, 4, 2}, atOnce: []string{"1", "2", "3", "4"}},
		{name: "lost", arrive: []uint32{1, 3, 4, 5, 6}, atOnce: []string{"1", "3-1", "4", "5", "6"}},
		{name: "two lost in turn", arrive: []uint32{1, 3, 5, 6, 7}, atOnce: []string{"1", "3-1", "5-1", "6", "7"}},
		{name: "too late", arrive: []uint32{1, 3, 4, 5, 2}, atOnce: []string{"1", "3-1", "4", "5"}},
		{name: "a large gap", arrive: []uint32{1, 90, 91, 92}, atOnce: []string{"1", "90-88", "91", "92"}},
		{name: "the first lost", arrive: []uint32{2}, atLast: []string{"2-1"}, waiting: true},
		{name: "end of speech in a gap", arrive: []uint32{1, 3, 4}, atOnce: []string{"1"}, atLast: []string{"1", "3-1", "4"}, waiting: true},
		{name: "a burst after a stall", arrive: []uint32{1, 2, 3, 4, 5, 6, 7, 8}, atOnce: []string{"1", "2", "3", "4", "5", "6", "7", "8"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ch, s := ordered()
			start := time.Now()
			send(ch, c.arrive...)
			if c.atOnce == nil {
				c.atOnce = []string{}
			}
			if time.Since(start) < holdFor/2 {
				require.Equal(t, c.atOnce, s.all())
			}
			ch.mu.Lock()
			waiting, due := ch.gap != nil, len(ch.due)
			ch.mu.Unlock()
			if time.Since(start) < holdFor/2 {
				require.Equal(t, c.waiting, waiting, "a timer only while something is missing")
			}
			if !c.waiting {
				require.Zero(t, due)
				return
			}
			require.Eventually(t, func() bool { return len(s.all()) == len(c.atLast) }, 2*time.Second, 5*time.Millisecond)
			require.Equal(t, c.atLast, s.all())
			require.GreaterOrEqual(t, time.Since(start), holdFor)
			ch.mu.Lock()
			defer ch.mu.Unlock()
			require.Nil(t, ch.gap)
		})
	}
}

func TestFlushAndClose(t *testing.T) {
	c, s := ordered()
	send(c, 1, 3)
	c.Flush()
	require.Equal(t, []string{"1", "3-1"}, s.all())
	send(c, 5)
	c.server = &Server{channels: map[uint32]*Channel{}}
	c.Close()
	time.Sleep(2 * holdFor)
	c.Flush()
	require.Equal(t, []string{"1", "3-1"}, s.all(), "nothing after Close")
}

// A consumer that is slow to take one packet keeps no other reader waiting, and
// none overtakes it.
func TestReadersDoNotOvertakeOrWait(t *testing.T) {
	s := &sink{}
	entered, leave := make(chan struct{}), make(chan struct{})
	c := &Channel{next: 1, taker: func(p []byte, seq uint32, lost int) {
		if seq == 1 {
			close(entered)
			<-leave
		}
		s.take(p, seq, lost)
	}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		send(c, 1)
	}()
	<-entered
	send(c, 2, 3) // returns while the first is still being taken
	require.Empty(t, s.all())
	close(leave)
	<-done
	require.Equal(t, []string{"1", "2", "3"}, s.all())
}

// The sequence goes on across a change of address: what waited to be confirmed
// goes on at once, with what is missing.
func TestOrderAcrossAMove(t *testing.T) {
	s := &sink{}
	c := newTestChannel()
	c.next, c.taker = 1, s.take
	home := netip.MustParseAddrPort("192.0.2.1:1000")
	moved := netip.MustParseAddrPort("192.0.2.2:2000")
	now := time.Now()
	receive := func(seq uint32, from netip.AddrPort) {
		ready, _, ok := c.accept(header{seq: seq, timestamp: seq}, from, now, func() []byte { return []byte{} })
		switch {
		case ready != nil:
			c.deliverRow(ready)
		case ok:
			send(c, seq)
		}
	}
	for _, seq := range []uint32{1, 2} {
		receive(seq, home)
	}
	for _, seq := range []uint32{5, 4, 7} {
		receive(seq, moved)
	}
	receive(8, moved)
	receive(3, moved) // of before the move: too late
	require.Equal(t, []string{"1", "2", "4-1", "5", "7-1", "8"}, s.all())
	require.Nil(t, c.gap)
}
