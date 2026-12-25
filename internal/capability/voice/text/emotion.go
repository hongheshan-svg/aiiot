package text

// Neutral is the expression of a device that shows no particular mood.
const Neutral = "neutral"

// Thinking is shown while the reply is being prepared.
const Thinking = "thinking"

// emotions lists the names that the xiaozhi firmware has pictures for (its
// emoji collections; main/boards/espressif/esp-hi/emoji_display.cc at the
// pinned commit) with the emoji that express them. The first of each is the one
// sent along.
var emotions = []struct {
	name  string
	emoji []rune
}{
	{Neutral, []rune("😶😐🙃")},
	{"happy", []rune("🙂😊😀😃😄😁🥳🎉👍☺🌟✨👏")},
	{"laughing", []rune("😆😅")},
	{"funny", []rune("😂🤣")},
	{"sad", []rune("😔🙁☹😟😞😢🥺😿")},
	{"angry", []rune("😠😡😤")},
	{"crying", []rune("😭")},
	{"loving", []rune("😍🥰❤💕💖🤗💗😻")},
	{"embarrassed", []rune("😳🙈")},
	{"surprised", []rune("😯😮😲🤯")},
	{"shocked", []rune("😱😨😰")},
	{Thinking, []rune("🤔🧐")},
	{"winking", []rune("😉")},
	{"cool", []rune("😎💪🚀")},
	{"relaxed", []rune("😌😇")},
	{"delicious", []rune("🤤😋🍎🍰🍦")},
	{"kissy", []rune("😘😗😚")},
	{"confident", []rune("😏")},
	{"sleepy", []rune("😴🥱💤🌙😪")},
	{"silly", []rune("😜🤪😝😛")},
	{"confused", []rune("🙄😕🤨😵")},
}

var byEmoji = func() map[rune]string {
	m := map[rune]string{}
	for _, e := range emotions {
		for _, r := range e.emoji {
			m[r] = e.name
		}
	}
	return m
}()

// Emotion returns the mood of the first emoji in s that has one.
func Emotion(s string) (name string, ok bool) {
	for _, r := range s {
		if name, ok := byEmoji[r]; ok {
			return name, true
		}
	}
	return "", false
}

// Emoji returns the emoji for a mood, or "".
func Emoji(name string) string {
	for _, e := range emotions {
		if e.name == name {
			return string(e.emoji[0])
		}
	}
	return ""
}
