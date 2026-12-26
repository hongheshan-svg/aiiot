package voice

import (
	"context"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

// CheckWake runs the second check of one wake word as a session of s would, and
// returns what it counted and the usage it noted.
func CheckWake(ctx context.Context, d Deps, s capability.Session, phrase string, pcm []int16) (wakeword.Counts, []Usage) {
	r := &recorder{usage: map[usageKey]Usage{}}
	c := &conversation{Capability: &Capability{d: d, wakeChecks: make(chan struct{}, 1)}, ctx: ctx, s: s, log: slog.New(slog.DiscardHandler), recorder: r}
	n := c.checkWake(wakeword.Profile{SecondCheck: true, Phrase: phrase}, phrase, pcm)
	var used []Usage
	for _, u := range r.usage {
		used = append(used, u)
	}
	return n, used
}
