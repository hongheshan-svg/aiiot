package voice

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// breakAfter is how many comparisons in a row have to fail, or to take
	// longer than a locked device waits, for the speaker service to count as
	// failing.
	breakAfter = 2
	// probeEvery is how often a failing service is tried again.
	probeEvery = 2 * time.Second
)

// breaker remembers that the speaker service of a tenant is failing, so that no
// turn waits for it. It is shared by the conversations of a node.
type breaker struct {
	mu      sync.Mutex
	tenants map[uuid.UUID]*serviceHealth
}

type serviceHealth struct {
	failures int
	probing  bool
	probed   time.Time
}

func (b *breaker) of(tenant uuid.UUID) *serviceHealth {
	if b.tenants == nil {
		b.tenants = map[uuid.UUID]*serviceHealth{}
	}
	h := b.tenants[tenant]
	if h == nil {
		h = &serviceHealth{}
		b.tenants[tenant] = h
	}
	return h
}

// ask says whether to send a comparison, and whether it is one that only tries
// a failing service again, which nothing may wait for.
func (b *breaker) ask(tenant uuid.UUID) (send, probe bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.of(tenant)
	if h.failures < breakAfter {
		return true, false
	}
	if h.probing || time.Since(h.probed) < probeEvery {
		return false, false
	}
	h.probing, h.probed = true, time.Now()
	return true, true
}

// report records how a comparison that ask allowed went.
func (b *breaker) report(tenant uuid.UUID, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.of(tenant)
	if ok {
		h.failures = 0
	} else {
		h.failures++
	}
}

// probedBy ends a probe, whatever came of it.
func (b *breaker) probedBy(tenant uuid.UUID) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.of(tenant).probing = false
}
