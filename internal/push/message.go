package push

import (
	"strings"
	"unicode"

	"github.com/hongheshan-svg/aiiot/internal/catalog"
)

// The kinds that a notification's data names.
const (
	KindAlarm   = "alarm"
	KindRepeat  = "alarm_repeat"
	KindGroup   = "alarm_group"
	KindSummary = "alarm_summary"
)

const maxName = 40

// shortName makes a device's name, which may hold anything, fit for a line of a
// notification.
func shortName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) || unicode.IsControl(r):
			return ' '
		// Marks that reorder or hide text.
		case unicode.Is(unicode.Cf, r) && r != '\u200d':
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxName {
		return string(r[:maxName]) + "…"
	}
	return s
}

// wording is the title and the text of one push in the language of a phone.
func wording(locale, kind, severity, held string, repeat bool, name string, count int) (title, body string) {
	// Chinese for the Chinese, English for everybody else.
	lang := "en"
	if tags := catalog.Truncations(locale); len(tags) > 0 && tags[len(tags)-1] == "zh" {
		lang = "zh"
	}
	switch {
	case kind == KindSummary && held == "quiet":
		return catalog.Text(lang, "push.title.summary"), catalog.Text(lang, "push.body.summary", count)
	case kind == KindSummary:
		return catalog.Text(lang, "push.title.held"), catalog.Text(lang, "push.body.summary", count)
	}
	title = catalog.Text(lang, "push.title."+severity)
	if repeat {
		title = catalog.Text(lang, "push.title.repeat")
	}
	switch {
	case count > 1:
		return title, catalog.Text(lang, "push.body.group", name, count)
	case repeat:
		return title, catalog.Text(lang, "push.body.repeat", name)
	}
	return title, catalog.Text(lang, "push.body.alarm", name)
}
