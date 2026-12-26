package transport

import (
	"sync"
	"time"
)

// maxThrottled bounds what a Throttle remembers.
const maxThrottled = 10000

// Throttle says which of the things that a device can make happen at will are
// worth a line in the log: one per key and period. The zero value lets all pass.
type Throttle struct {
	Every time.Duration

	mu   sync.Mutex
	last map[string]time.Time
}

// Allow reports whether this one of key is to be told.
func (t *Throttle) Allow(key string) bool {
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	if at, ok := t.last[key]; ok && now.Sub(at) < t.Every {
		return false
	}
	if t.last == nil || len(t.last) >= maxThrottled {
		t.last = map[string]time.Time{}
	}
	t.last[key] = now
	return true
}
