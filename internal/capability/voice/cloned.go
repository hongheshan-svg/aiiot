package voice

// A cloned voice depends on more than a preset one: a slot at the vendor that
// may have been lost, a model that may be slow. The toy never falls silent for
// it: the default voice takes over.

import (
	"sync"
	"time"
)

const (
	// clonedPatience is how long the first audio of a cloned voice is waited
	// for before the default voice says the reply instead.
	clonedPatience = 3 * time.Second
	// brokenFor is how long a voice that has failed is not tried again, so that
	// not every reply waits for it.
	brokenFor = 10 * time.Minute
)

// brokenVoices remembers, on this node, the cloned voices that have failed.
type brokenVoices struct {
	mu    sync.Mutex
	until map[string]time.Time // by VoiceKey
}

func (b *brokenVoices) add(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	for k, until := range b.until {
		if now.After(until) {
			delete(b.until, k)
		}
	}
	if b.until == nil {
		b.until = map[string]time.Time{}
	}
	b.until[key] = now.Add(brokenFor)
}

func (b *brokenVoices) has(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return time.Now().Before(b.until[key])
}

// speaking returns p with the voice that speaks now: the default one in place
// of a cloned voice that has failed, or whose settings are so old that the
// voice may have been deleted and its slot given to somebody else.
func (c *conversation) speaking(p *profile) *profile {
	if !p.Cloned || p.Fallback == nil {
		return p
	}
	stale := c.cfg.SettingsMaxAge > 0 && time.Since(p.loaded) > 2*c.cfg.SettingsMaxAge
	if !stale && !c.broken.has(p.VoiceKey) {
		return p
	}
	v := *p.SettingsValue
	v.TTS, v.Voice, v.VoiceKey = p.Fallback.TTS, p.Fallback.Voice, p.Fallback.VoiceKey
	v.Cloned, v.Fallback = false, nil
	q := *p
	q.SettingsValue = &v
	return &q
}

// fallBack gives up on a cloned voice after err and reports whether the default
// voice takes over.
func (c *conversation) fallBack(p *profile, err error) bool {
	if !p.Cloned || p.Fallback == nil {
		return false
	}
	c.broken.add(p.VoiceKey)
	c.metrics.fallbacks.WithLabelValues(errorLabel(err)).Inc()
	c.metrics.failure("tts", p.TTS.Name, err)
	c.log.Warn("a cloned voice failed; the default voice takes over", "provider", p.TTS.Name, "error", err)
	return true
}
