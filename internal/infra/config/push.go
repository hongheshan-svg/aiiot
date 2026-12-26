package config

import "time"

// Push bounds the pushing of alarms to phones, see docs/push.md.
type Push struct {
	// Interval is how often a worker looks for what is to be sent.
	Interval time.Duration `yaml:"interval"`
	// MergeWindow is how long a first push waits for more of the same gateway.
	MergeWindow time.Duration `yaml:"merge_window"`
	// RepeatAfter is when a critical alarm nobody has acknowledged is pushed
	// again.
	RepeatAfter time.Duration `yaml:"repeat_after"`
	// RepeatWindow is how long the same rule, device and property are not
	// pushed again to a person.
	RepeatWindow time.Duration `yaml:"repeat_window"`
	// HourlyCap is how many pushes a person gets in an hour, critical alarms
	// aside.
	HourlyCap int `yaml:"hourly_cap"`
	// MaxPhones is how many phones an account keeps.
	MaxPhones int `yaml:"max_phones"`
	// MaxAttempts is how often a push is tried; that of a critical alarm is
	// tried until it is over or older than MaxAge.
	MaxAttempts int `yaml:"max_attempts"`
	// MaxAge: an older alarm is not pushed any more.
	MaxAge time.Duration `yaml:"max_age"`
	// Retention is how long the record of what was sent is kept.
	Retention time.Duration `yaml:"retention"`
}

// DefaultPush are the values of an unset configuration.
func DefaultPush() Push {
	return Push{Interval: 5 * time.Second, MergeWindow: 10 * time.Second, RepeatAfter: 15 * time.Minute,
		RepeatWindow: 30 * time.Minute, HourlyCap: 10, MaxPhones: 10, MaxAttempts: 6, MaxAge: 24 * time.Hour,
		Retention: 30 * 24 * time.Hour}
}

func (p Push) validate(fail func(format string, a ...any)) {
	if p.Interval < 100*time.Millisecond {
		fail("push.interval: must be at least 100ms")
	}
	if p.MergeWindow < 0 || p.MergeWindow > time.Minute {
		fail("push.merge_window: must be 0 to 1m")
	}
	for _, d := range []struct {
		key        string
		value, min time.Duration
	}{{"repeat_after", p.RepeatAfter, time.Minute}, {"max_age", p.MaxAge, time.Hour},
		{"retention", p.Retention, 24 * time.Hour}} {
		if d.value < d.min {
			fail("push.%s: must be at least %s", d.key, d.min)
		}
	}
	if p.RepeatWindow < 0 || p.RepeatWindow > p.Retention {
		fail("push.repeat_window: must be 0 to push.retention")
	}
	for _, n := range []struct {
		key   string
		value int
	}{{"hourly_cap", p.HourlyCap}, {"max_phones", p.MaxPhones}, {"max_attempts", p.MaxAttempts}} {
		if n.value < 1 {
			fail("push.%s: must be at least 1", n.key)
		}
	}
}
