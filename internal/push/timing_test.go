package push

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestQuietHours(t *testing.T) {
	const night, morning = 22 * 60, 8 * 60
	for _, tc := range []struct {
		name, zone string
		at         string // UTC
		start, end int
		until      string // UTC; empty: not quiet
	}{
		{"before the night", "Asia/Shanghai", "2027-03-10T13:59:00Z", night, morning, ""},
		{"it begins", "Asia/Shanghai", "2027-03-10T14:00:00Z", night, morning, "2027-03-11T00:00:00Z"},
		{"after midnight", "Asia/Shanghai", "2027-03-10T18:00:00Z", night, morning, "2027-03-11T00:00:00Z"},
		{"it ends", "Asia/Shanghai", "2027-03-11T00:00:00Z", night, morning, ""},
		{"spring forward shortens the night", "America/New_York", "2027-03-14T04:00:00Z", night, morning, "2027-03-14T12:00:00Z"},
		{"fall back lengthens it", "America/New_York", "2027-11-07T03:00:00Z", night, morning, "2027-11-07T13:00:00Z"},
		{"within one day", "UTC", "2027-03-10T13:30:00Z", 13 * 60, 14 * 60, "2027-03-10T14:00:00Z"},
		{"outside it", "UTC", "2027-03-10T14:30:00Z", 13 * 60, 14 * 60, ""},
		{"none", "UTC", "2027-03-10T14:30:00Z", night, night, ""},
		// 02:30 does not exist on that morning.
		{"an end that is skipped", "America/New_York", "2027-03-14T06:45:00Z", 60, 150, "after"},
		// 01:30 happens twice; the second time is quiet again.
		{"an end that is repeated", "America/New_York", "2027-11-07T06:10:00Z", 0, 90, "after"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			require.NoError(t, err)
			at, err := time.Parse(time.RFC3339, tc.at)
			require.NoError(t, err)
			until, quiet := quietUntil(at, loc, tc.start, tc.end)
			require.Equal(t, tc.until != "", quiet)
			switch tc.until {
			case "":
			case "after":
				require.True(t, until.After(at), until)
				require.LessOrEqual(t, until.Sub(at), 2*time.Hour)
			default:
				require.Equal(t, tc.until, until.Format(time.RFC3339))
			}
		})
	}
}

func TestShortName(t *testing.T) {
	require.Equal(t, "a b c", shortName("a\nb\t\x00c"))
	require.Equal(t, "abc", shortName("a\u202ebc"))
	require.Equal(t, strings.Repeat("水", 40)+"…", shortName(strings.Repeat("水", 100)))
}

func TestWording(t *testing.T) {
	for locale, want := range map[string]string{"zh-CN": "泵房 有 3 条告警", "zh-Hant-TW": "泵房 有 3 条告警",
		"en-GB": "泵房: 3 alarms", "de": "泵房: 3 alarms"} {
		_, body := wording(locale, KindGroup, "warning", "none", false, "泵房", 3)
		require.Equal(t, want, body, locale)
	}
	// A name is data, also one that looks like a format.
	_, body := wording("en", KindAlarm, "info", "none", false, "%s%d", 1)
	require.Equal(t, "%s%d has an alarm", body)
}
