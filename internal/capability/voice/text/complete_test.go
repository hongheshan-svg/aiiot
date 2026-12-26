package text

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompleteness(t *testing.T) {
	for _, c := range []struct {
		lang, said string
		want       Ending
	}{
		{"zh-CN", "我想听一个故事然后", Unfinished},
		{"zh-CN", "因为", Unfinished},
		{"zh-CN", "我喜欢小狗和", Unfinished},
		{"zh-CN", "嗯", Unfinished},
		{"zh-CN", "我想要那个，嗯……", Unfinished},
		{"zh-CN", "你听我说，", Unfinished},
		{"zh-CN", "我会数数，一、二、三", Unfinished},
		{"zh-CN", "四五六", Unfinished},
		{"zh-CN", "今天天气怎么样", Ended}, // a question word at the end
		{"zh-CN", "你喜欢吃苹果吗", Ended},
		{"zh-CN", "讲个故事吧。", Ended},
		{"zh-CN", "好的", Ended},
		{"zh-CN", "我有二十", Open},
		{"zh-CN", "我今天去了动物园", Open},
		{"zh-TW", "然後", Unfinished},
		{"en-US", "I want to go and", Unfinished},
		{"en-US", "Because", Unfinished},
		{"en-US", "Can you tell me about the", Unfinished},
		{"en-US", "um", Unfinished},
		{"en-US", "one two three", Unfinished},
		{"en-US", "1, 2, 3", Unfinished},
		{"en-US", "What is that?", Ended},
		{"en-US", "yes please", Ended},
		{"en-US", "I have twenty one", Open},
		{"en-US", "I saw a dog", Open},
		{"en-US", "Turn it on", Open},
		{"zh-CN", "你说得不对", Open},
		{"de-DE", "und", Open}, // no table for German
		{"de-DE", "Was ist das?", Ended},
		{"", "然后", Open},
		{"en-US", "", Open},
	} {
		require.Equal(t, c.want, Completeness(c.said, c.lang), "%s %q", c.lang, c.said)
	}
}
