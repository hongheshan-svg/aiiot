package text

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Ending says whether a recognised text sounds as if its speaker had finished.
type Ending int

const (
	// Open: nothing to tell by.
	Open Ending = iota
	// Unfinished: more is likely to come.
	Unfinished
	// Ended: clearly a whole sentence.
	Ended
)

// Words that often end a whole sentence too, such as "on" ("turn it on"), are
// left out: they would slow those down.
//
// endings is what a text of one language ends in when it is, or is not, whole.
// Words are whole words. Languages written without spaces do not show where one
// begins, so the longest listed word that the text ends in counts, and "other"
// holds the words that end like one of the lists and mean something else.
type endings struct {
	unfinished, ended, other []string
	// stranded are prepositions that may end a question which begins with one
	// of wh.
	stranded, wh []string
	// whole are texts that are complete on their own.
	whole []string
	// numerals are the numbers from one, in order, for noticing counting.
	numerals []string
}

// endingsOf is keyed by the primary language subtag. A language without a table
// is judged by its punctuation only.
var endingsOf = map[string]endings{
	"zh": {
		unfinished: []string{
			"然后", "然後", "还有", "還有", "因为", "因為", "所以", "但是", "可是", "然后我", "然後我", "因为我", "因為我", "但是我", "可是我", "不过", "不過", "如果", "要是", "虽然", "雖然",
			"而且", "并且", "並且", "以及", "就是", "比如", "例如", "和", "跟", "与", "與", "或", "或者", "把", "被", "在",
			"向", "从", "從", "让", "讓", "要么", "要麼", "那么", "那麼", "这么", "這麼", "多么", "多麼", "嗯", "呃", "额", "那个", "那個", "这个", "這個", "我想", "我要", "我觉得", "我覺得", "我们", "我們", "一个", "一個",
		},
		ended: []string{
			"吗", "嗎", "么", "麼", "呢", "吧", "啊", "呀", "啦", "哦", "哟", "好不好", "行不行", "对不对", "對不對", "什么", "什麼",
			"为什么", "為什麼", "怎么样", "怎麼樣", "是谁", "是誰", "哪里", "哪裡", "几点", "幾點",
		},
		whole: []string{"好", "好的", "好呀", "不要", "不用", "可以", "是的", "对", "對", "不是", "谢谢", "謝謝", "再见", "再見"},
		other: []string{
			"现在", "現在", "实在", "實在", "自在", "所在", "存在", "不在", "都在", "方向", "偏向", "走向", "暖和", "温和", "溫和", "总和", "總和", "饱和", "飽和",
			"高跟", "鞋跟", "脚跟", "腳跟", "网吧", "網吧", "酒吧", "棉被", "忍让", "忍讓", "礼让", "禮讓", "谦让", "謙讓", "参与", "參與", "服从", "服從",
			"名额", "名額", "金额", "金額", "余额", "餘額",
		},
		numerals: []string{"一", "二", "三", "四", "五", "六", "七", "八", "九", "十"},
	},
	"en": {
		unfinished: []string{
			"and", "but", "or", "so", "because", "if", "when", "while", "then", "the", "a", "an", "to", "of",
			"at", "for", "with", "from", "my", "your", "their", "our", "um", "uh", "er", "erm", "like", "i", "and then",
		},
		ended: []string{"please", "thank you", "thanks"},
		whole: []string{"yes", "no", "okay", "ok", "sure", "bye", "stop", "yes please", "no thanks"},
		other: []string{
			"think so", "hope so", "guess so", "told you so", "see you then", "back then", "just then",
			"don't want to", "don't have to", "not going to",
		},
		stranded: []string{"for", "from", "of", "with", "at", "to", "like"},
		wh:       []string{"what", "where", "who", "which"},
		numerals: []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"},
	},
}

// Completeness judges the end of s, which is in the language of tag.
func Completeness(s, tag string) Ending {
	s = strings.TrimSpace(s)
	if s == "" {
		return Open
	}
	// What the recogniser punctuates: a comma or dots mean that it goes on.
	for _, mark := range []string{",", "，", "、", "…", "...", "：", ":"} {
		if strings.HasSuffix(s, mark) {
			return Unfinished
		}
	}
	question := strings.HasSuffix(s, "?") || strings.HasSuffix(s, "？")
	s = strings.ToLower(strings.TrimRightFunc(s, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) }))
	base, _, _ := strings.Cut(tag, "-")
	e, known := endingsOf[strings.ToLower(base)]
	if !known {
		if question {
			return Ended
		}
		return Open
	}
	words := tokens(s)
	if len(words) == 0 {
		return Open
	}
	plain := strings.Join(words, " ")
	switch {
	case slices.Contains(e.whole, s) || slices.Contains(e.whole, plain):
		return Ended
	case counting(words, e.numerals):
		return Unfinished
	case question:
		return Ended
	}
	if slices.Contains(e.wh, words[0]) && slices.Contains(e.stranded, words[len(words)-1]) {
		return Open
	}
	ended, unfinished, other := longest(plain, s, e.ended), longest(plain, s, e.unfinished), longest(plain, s, e.other)
	switch {
	case other > max(ended, unfinished):
		return Open
	case ended > 0 && ended >= unfinished:
		return Ended
	case unfinished > 0:
		return Unfinished
	}
	return Open
}

// longest returns the length of the longest word of the list that the text ends
// in, or zero. plain has a space between words and between characters of wide
// scripts.
func longest(plain, s string, list []string) (n int) {
	for _, w := range list {
		if wide([]rune(w)[0]) {
			if strings.HasSuffix(s, w) {
				n = max(n, len(w))
			}
		} else if plain == w || strings.HasSuffix(plain, " "+w) {
			n = max(n, len(w))
		}
	}
	return n
}

// tokens splits into words; every character of a wide script is one.
func tokens(s string) []string {
	var out []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			out = append(out, string(word))
			word = word[:0]
		}
	}
	for _, r := range s {
		switch {
		case wide(r):
			flush()
			out = append(out, string(r))
		case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '\'':
			word = append(word, r)
		default:
			flush()
		}
	}
	flush()
	return out
}

// counting reports whether the last two words are consecutive numbers, as of
// somebody who counts and has not finished.
func counting(words []string, numerals []string) bool {
	if len(words) < 2 {
		return false
	}
	value := func(w string) int {
		if i := slices.Index(numerals, w); i >= 0 {
			return i + 1
		}
		n, err := strconv.Atoi(w)
		if err != nil {
			return -1
		}
		return n
	}
	a, b := value(words[len(words)-2]), value(words[len(words)-1])
	// "二十一" is one number: ten does not count on to one.
	return a > 0 && b == a+1 && !(len(words) > 2 && words[len(words)-3] == "十")
}
