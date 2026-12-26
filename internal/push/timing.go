package push

import (
	"fmt"
	"time"
)

// parseClock reads HH:MM as minutes after midnight.
func parseClock(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != 5 {
		return 0, fmt.Errorf("push: %q is not a time of day", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// quietUntil reports whether t lies in the quiet hours from start to end,
// minutes after midnight in loc, and when they end. The hours may cross
// midnight; start and end the same means there are none.
func quietUntil(t time.Time, loc *time.Location, start, end int) (time.Time, bool) {
	local := t.In(loc)
	m := local.Hour()*60 + local.Minute()
	days := 0
	switch {
	case start < end && m >= start && m < end:
	case start > end && m >= start:
		days = 1
	case start > end && m < end:
	default:
		return time.Time{}, false
	}
	until := time.Date(local.Year(), local.Month(), local.Day()+days, end/60, end%60, 0, 0, loc)
	// A time that daylight saving skips or repeats may be read as one that has
	// passed.
	for !until.After(t) {
		until = until.Add(time.Hour)
	}
	return until.UTC(), true
}
