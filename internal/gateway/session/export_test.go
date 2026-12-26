package session

import (
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability"
)

// AdvanceRosterClock moves the clock of the list of devices behind the
// gateway, so that a test need not wait for it to age.
func AdvanceRosterClock(cs capability.Session, d time.Duration) {
	c := cs.(*session).children
	c.mu.Lock()
	defer c.mu.Unlock()
	old := c.now
	c.now = func() time.Time { return old().Add(d) }
}

// SetPace changes how a runtime drains, for a test that has built it.
func SetPace(r *Runtime, p Pace) { r.pace = p }
