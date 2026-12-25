package core

import "golang.org/x/text/language"

// ParseLanguage returns the preferred language of an Accept-Language value, or
// of a plain tag, as a canonical BCP 47 tag such as "zh-CN". It returns the
// empty string, which means unknown everywhere, when there is none or the value
// is malformed: a device is not refused for its language.
func ParseLanguage(s string) string {
	tags, _, err := language.ParseAcceptLanguage(s)
	if err != nil || len(tags) == 0 || tags[0] == language.Und || tags[0].String() == "mul" {
		return ""
	}
	return tags[0].String()
}
