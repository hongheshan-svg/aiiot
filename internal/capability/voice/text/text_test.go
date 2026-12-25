package text

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// split feeds s in chunks of n runes, as a model would stream it.
func split(s string, n int) []string {
	var sp Splitter
	var out []string
	for r := []rune(s); len(r) > 0; {
		k := min(n, len(r))
		out = append(out, sp.Write(string(r[:k]))...)
		r = r[k:]
	}
	return append(out, sp.Flush()...)
}

func TestSplit(t *testing.T) {
	long := strings.Repeat("很久很久以前", 40)
	words := strings.TrimSpace(strings.Repeat("once upon a time ", 40))
	for name, tc := range map[string]struct {
		in   string
		want []string
	}{
		"chinese":        {"你好呀！今天我们来讲一个关于月亮的故事。你准备好了吗？", []string{"你好呀！", "今天我们来讲一个关于月亮的故事。", "你准备好了吗？"}},
		"short joined":   {"好呀。嗯。那我们开始讲故事吧。", []string{"好呀。", "嗯。那我们开始讲故事吧。"}},
		"first clause":   {"在一个很远很远的森林里，住着一只小兔子，它很喜欢吃胡萝卜。", []string{"在一个很远很远的森林里，", "住着一只小兔子，它很喜欢吃胡萝卜。"}},
		"quote":          {"小熊说：“我们走吧！”然后他们就一起出发去森林了。", []string{"小熊说：“我们走吧！”", "然后他们就一起出发去森林了。"}},
		"english":        {"Hi there! Dr. Smith has 3.5 apples, e.g. red ones. Do you want one?", []string{"Hi there!", "Dr. Smith has 3.5 apples, e.g. red ones.", "Do you want one?"}},
		"initials":       {"Yes. The book by J. K. Rowling is long. So am I. You know that.", []string{"Yes.", "The book by J. K. Rowling is long.", "So am I. You know that."}},
		"year":           {"Right. He was born in 2010. Then he moved away.", []string{"Right.", "He was born in 2010.", "Then he moved away."}},
		"numbers":        {"Sure. It costs 1,000 dollars at 12:30 or 1.5 more.", []string{"Sure.", "It costs 1,000 dollars at 12:30 or 1.5 more."}},
		"list":           {"Fruit:\n1. Apples are red\n2. Pears are green\n", []string{"Fruit:", "1. Apples are red", "2. Pears are green"}},
		"mixed":          {"我会说Hello! 你也来试试看好不好？", []string{"我会说Hello!", "你也来试试看好不好？"}},
		"address":        {"Look. See https://example.com/a?b=c.d for more of this.", []string{"Look.", "See https://example.com/a?b=c.d for more of this."}},
		"repeated marks": {"真的吗？！太好了！！！我们一起去公园玩吧。", []string{"真的吗？！", "太好了！！！我们一起去公园玩吧。"}},
		"no punctuation": {"hello", []string{"hello"}},
		"bold":           {"**Oh wow!** That is a really big one.", []string{"Oh wow!**", "That is a really big one."}},
		"blank":          {" \n\n ", nil},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, split(tc.in, 1000), "at once")
			// The pieces may differ in trailing marks when they arrive one by
			// one, but never in what is said or in how many there are.
			one := split(tc.in, 1)
			speak := func(l []string) (o []string) {
				for _, p := range l {
					if n := Normalize(p); n != "" {
						o = append(o, n)
					}
				}
				return o
			}
			require.Equal(t, speak(tc.want), speak(one), "rune by rune")
		})
	}
	for _, in := range []string{long, words} {
		out := split(in, 3)
		require.Greater(t, len(out), 1)
		require.Equal(t, Normalize(in), Normalize(strings.Join(out, "")), "nothing is lost")
		for _, p := range out {
			require.LessOrEqual(t, Width(p), maxWidth+2)
		}
	}
	for _, p := range split(words, 5) {
		require.True(t, strings.HasPrefix(p, "once") || strings.HasPrefix(p, "upon") || strings.HasPrefix(p, "a ") || strings.HasPrefix(p, "time"), "cut at a word: %q", p)
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"**你好**，小朋友！😀":                "你好，小朋友！",
		"# A *big* title":             "A big title",
		"- 苹果":                        "苹果",
		"1. Apples":                   "1. Apples",
		"See [the page](https://a.b)": "See the page",
		"看这里 https://example.com/x 吧": "看这里 吧",
		"![cat](cat.png)":             "",
		"😀🎉":                          "",
		"---":                         "",
		"It is 25℃ outside 👍🏽!":       "It is 25℃ outside!",
		"3 * 4 = 12":                  "3 × 4 = 12",
		"<b>Hi</b> there":             "Hi there",
		"| a | b |":                   "a b",
		"”然后呢":                        "然后呢",
		"Well... yes":                 "Well… yes",
	} {
		var c Cleaner
		require.Equal(t, want, c.Clean(in), in)
	}
	var c Cleaner
	var out []string
	for _, l := range []string{"Before", "```go", "x := 1", "```", "After"} {
		if s := c.Clean(l); s != "" {
			out = append(out, s)
		}
	}
	require.Equal(t, []string{"Before", "After"}, out)
}

func TestEmotion(t *testing.T) {
	name, ok := Emotion("好呀 😆 😭")
	require.True(t, ok)
	require.Equal(t, "laughing", name)
	require.Equal(t, "😆", Emoji(name))
	_, ok = Emotion("plain ☎")
	require.False(t, ok)
}

func TestPrefixAndJoin(t *testing.T) {
	require.Equal(t, "one two", Prefix("one two three four", 0.4))
	require.Equal(t, "从前有", Prefix("从前有一座山", 0.5))
	require.Equal(t, "", Prefix("hello", 0.1))
	require.Equal(t, "all", Prefix("all", 1))
	require.Equal(t, "Hi. You.", Join("Hi.", "You."))
	require.Equal(t, "你好。再见。", Join("你好。", "再见。"))
}
