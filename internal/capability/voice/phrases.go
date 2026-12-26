package voice

import (
	"strings"
	"sync"
	"time"

	"golang.org/x/text/language"
)

// phrase names a sentence that the platform itself says.
type phrase int

const (
	// phraseTrouble: something failed; try again.
	phraseTrouble phrase = iota
	// phraseDeclined: the model does not want to answer.
	phraseDeclined
	// phraseDeflect: the subject is not suitable.
	phraseDeflect
	// phraseCare: the child may be in distress.
	phraseCare
	// phraseWho: the device answers only people it knows and cannot tell now.
	phraseWho
	// phraseAwake answers a wake word, if the character has no greeting. It is
	// not stored, so scripted does not look for it.
	phraseAwake
	phraseCount
)

// catalogue holds what is said to users, by language. To add a language, add a
// column; the test checks that none is missing.
var catalogue = map[string][phraseCount]string{
	"en-US": {
		phraseTrouble:  "Oh, I got a little stuck. Could you say that again?",
		phraseDeclined: "Hmm, I can't help with that one. Shall we talk about something else?",
		phraseDeflect:  "Let's not talk about that. What else would you like to do?",
		phraseCare:     "That sounds really hard. Please go and tell a grown-up you trust right now. You are not alone.",
		phraseWho:      "I can't quite tell who is talking right now. Please try again in a moment.",
		phraseAwake:    "I'm here.",
	},
	"zh-CN": {
		phraseTrouble:  "哎呀，我刚才卡住了，你能再说一遍吗？",
		phraseDeclined: "嗯，这个我帮不上忙，我们聊点别的好不好？",
		phraseDeflect:  "这个我们不聊啦，换个有意思的话题吧。",
		phraseCare:     "听起来你很难过，快去告诉爸爸妈妈或者你信任的大人吧，你不是一个人。",
		phraseWho:      "我现在听不出是谁在说话，等一下再试试吧。",
		phraseAwake:    "我在呢。",
	},
}

var (
	catalogueTags  = []language.Tag{language.MustParse("en-US"), language.MustParse("zh-CN")} // the first is the fallback
	catalogueMatch = language.NewMatcher(catalogueTags)
)

// say returns the sentence in the best available language.
func (p phrase) say(tag string) string {
	_, i, _ := catalogueMatch.Match(language.Make(tag))
	return catalogue[catalogueTags[i].String()][p]
}

// scripted finds the phrase that text ends with, in any language, and returns
// the text without it. Stored answers are plain text, and this tells the words
// of the platform from those of the model.
func scripted(text string) (rest string, p phrase, ok bool) {
	for _, sentences := range catalogue {
		for p, s := range sentences {
			// A model may well end a reply with the words that answer a wake word.
			if phrase(p) == phraseAwake {
				continue
			}
			if rest, ok := strings.CutSuffix(text, s); ok {
				return strings.TrimSpace(rest), phrase(p), true
			}
		}
	}
	return text, 0, false
}

// phraseAudio keeps the audio of phrases, so that the toy can apologise even
// when it is the synthesiser that failed.
type phraseAudio struct {
	mu      sync.Mutex
	entries map[phraseKey][]int16
	claimed map[phraseKey]bool
}

type phraseKey struct {
	voice string // SettingsValue.VoiceKey
	rate  int
	text  string
}

// phraseAudioLimit bounds the memory: an entry is about 200 KB.
const phraseAudioLimit = 128

func newPhraseAudio() *phraseAudio {
	return &phraseAudio{entries: map[phraseKey][]int16{}, claimed: map[phraseKey]bool{}}
}

func (a *phraseAudio) get(k phraseKey) []int16 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.entries[k]
}

// put keeps the audio of a phrase, for ttl if it is not zero: audio of a cloned
// voice does not outlive the settings that named it.
func (a *phraseAudio) put(k phraseKey, pcm []int16, ttl time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if k.voice == "" || len(pcm) == 0 {
		return
	}
	for old := range a.entries {
		if len(a.entries) < phraseAudioLimit {
			break
		}
		delete(a.entries, old)
	}
	a.entries[k] = pcm
	if ttl > 0 {
		time.AfterFunc(ttl, func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if kept := a.entries[k]; len(kept) > 0 && &kept[0] == &pcm[0] {
				delete(a.entries, k)
			}
		})
	}
}

// claim reports whether the caller should produce the audio for k: it is
// missing and nobody else is at it. The caller must release the claim.
func (a *phraseAudio) claim(k phraseKey) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if k.voice == "" || a.claimed[k] || a.entries[k] != nil {
		return false
	}
	a.claimed[k] = true
	return true
}

func (a *phraseAudio) release(k phraseKey) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.claimed, k)
}
