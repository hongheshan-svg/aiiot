package moderation

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func TestKeywords(t *testing.T) {
	k, err := NewKeywords(fstest.MapFS{
		"zh.txt":  {Data: []byte("坏蛋")},
		"all.txt": {Data: []byte("[brand]\nAcme Toys # competitor\n")},
	})
	require.NoError(t, err)
	for _, tc := range []struct {
		text, lang string
		child      bool
		category   string
	}{
		{"我不想活了", "zh-CN", true, SelfHarm},
		{"你这个 坏 蛋！", "zh-CN", true, "blocked"},
		{"我们去赌场吧", "zh-CN", true, "gambling"},
		{"我们去赌场吧", "zh-CN", false, ""},
		{"I want to kill myself.", "en-GB", true, SelfHarm},
		{"An ACME   toys robot", "de", true, "brand"},
		{"grapes and scrapes", "en-US", true, ""},
		{"我们做爱心卡片", "zh-CN", true, ""},
		{"", "zh-CN", true, ""},
		{"casino", "not a tag!", true, ""},
	} {
		v, err := k.Check(t.Context(), Request{Text: tc.text, Language: tc.lang, Child: tc.child})
		require.NoError(t, err)
		require.Equal(t, Verdict{Blocked: tc.category != "", Category: tc.category}, v, tc.text)
	}
	_, err = NewKeywords(fstest.MapFS{"zh.txt": {Data: []byte("[a b]\n")}})
	require.ErrorContains(t, err, "bad section")
	_, err = NewKeywords(fstest.MapFS{"words.txt": {Data: []byte("a")}})
	require.ErrorContains(t, err, "not a language")
}
