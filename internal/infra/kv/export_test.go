package kv

import "time"

// SetClock replaces the clock of the local counts.
func (c *Counter) SetClock(now func() time.Time) { c.now = now }

// Len is how many local counts there are.
func (c *Counter) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.local)
}
