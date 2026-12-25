// Package moderation decides whether something may be said to, or taken from, a
// child. The keyword list here is the first implementation; a vendor's service
// can implement the same interface.
package moderation

import (
	"bufio"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

// Direction says where the text comes from.
type Direction string

// The directions.
const (
	Heard Direction = "heard" // what the user said
	Reply Direction = "reply" // what the model is about to say
)

// SelfHarm is the category that is answered with care instead of a change of
// subject.
const SelfHarm = "self_harm"

// Request is one text to check: an utterance, or a sentence of a reply.
type Request struct {
	Direction Direction
	Text      string
	// Language of the conversation, a BCP 47 tag.
	Language string
	// Child is true unless the speaker is known to be an adult.
	Child bool
}

// Verdict is the decision. Category is for logs and for choosing an answer.
type Verdict struct {
	Blocked  bool
	Category string
}

// Moderator checks texts. It is on the path between a question and its answer,
// so it must be fast. The caller treats an error as blocked. Implementations
// are safe for concurrent use.
type Moderator interface {
	Check(ctx context.Context, r Request) (Verdict, error)
}

//go:embed words/*.txt
var builtin embed.FS

type phrase struct {
	text     string // normalised
	category string
	child    bool // applies to children only
}

// Keywords blocks texts that contain a listed word or phrase.
type Keywords struct{ lists map[string][]phrase }

// NewKeywords reads the built-in word lists and those in extra, which may be
// nil. A list is a file <language>.txt, such as zh.txt, or all.txt for every
// language. Lines are phrases; # starts a comment; [category] starts a section
// and [category child] one that does not apply to known adults.
func NewKeywords(extra fs.FS) (*Keywords, error) {
	k := &Keywords{lists: map[string][]phrase{}}
	sub, err := fs.Sub(builtin, "words")
	if err != nil {
		return nil, err
	}
	for _, f := range []fs.FS{sub, extra} {
		if f == nil {
			continue
		}
		if err := k.load(f); err != nil {
			return nil, fmt.Errorf("moderation: %w", err)
		}
	}
	return k, nil
}

func (k *Keywords) load(f fs.FS) error {
	names, err := fs.Glob(f, "*.txt")
	if err != nil {
		return err
	}
	for _, name := range names {
		data, err := fs.ReadFile(f, name)
		if err != nil {
			return err
		}
		list := strings.TrimSuffix(path.Base(name), ".txt")
		if list != "all" {
			if list = base(list); list == "" {
				return fmt.Errorf("%s: the name is not a language", name)
			}
		}
		current := phrase{category: "blocked"}
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			line, _, _ := strings.Cut(sc.Text(), "#")
			line = strings.TrimSpace(line)
			if section, ok := strings.CutPrefix(line, "["); ok {
				words := strings.Fields(strings.TrimSuffix(section, "]"))
				if len(words) == 0 || len(words) > 2 || len(words) == 2 && words[1] != "child" {
					return fmt.Errorf("%s: bad section %q", name, line)
				}
				current = phrase{category: words[0], child: len(words) == 2}
				continue
			}
			p := current
			if p.text = normalize(line); strings.TrimSpace(p.text) != "" {
				k.lists[list] = append(k.lists[list], p)
			}
		}
		if err := sc.Err(); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// Check implements Moderator.
func (k *Keywords) Check(ctx context.Context, r Request) (Verdict, error) {
	if err := ctx.Err(); err != nil {
		return Verdict{}, errors.Join(errors.New("moderation"), err)
	}
	text := normalize(r.Text)
	// A CJK phrase has no word boundaries, and spaces may be put in to hide it.
	joined := strings.ReplaceAll(text, " ", "")
	for _, p := range slices.Concat(k.lists["all"], k.lists[base(r.Language)]) {
		if p.child && !r.Child {
			continue
		}
		if cjk(p.text) && strings.Contains(joined, strings.ReplaceAll(p.text, " ", "")) || strings.Contains(text, p.text) {
			return Verdict{Blocked: true, Category: p.category}, nil
		}
	}
	return Verdict{}, nil
}

func base(tag string) string {
	t, err := language.Parse(tag)
	if err != nil {
		return ""
	}
	b, _ := t.Base()
	return b.String()
}

func cjk(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai)
	})
}

// normalize gives lower-case words separated and surrounded by single spaces,
// so that a phrase matches whole words only.
func normalize(s string) string {
	s = strings.ToLower(norm.NFKC.String(s))
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r):
			return r
		case r == '\'' || r == '’':
			return -1
		}
		return ' '
	}, s)
	return " " + strings.Join(strings.Fields(s), " ") + " "
}
