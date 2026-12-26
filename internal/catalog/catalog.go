// Package catalog holds the text the server itself produces, such as the
// explanation of an error. Text is data: one directory per language under
// messages/, any number of YAML files in each, so that a feature can bring its
// own file and a new language is a new directory.
package catalog

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/text/language"
)

//go:embed messages
var files embed.FS

// Fallback is the language used when nothing else matches.
const Fallback = "zh"

var messages = load()

func load() map[string]map[string]string {
	out := map[string]map[string]string{}
	err := fs.WalkDir(files, "messages", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		lang := path.Base(path.Dir(name))
		b, err := files.ReadFile(name)
		if err != nil {
			return err
		}
		var m map[string]string
		if err := yaml.Unmarshal(b, &m); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if out[lang] == nil {
			out[lang] = map[string]string{}
		}
		for k, v := range m {
			if _, dup := out[lang][k]; dup {
				return fmt.Errorf("%s: %q is defined twice", name, k)
			}
			out[lang][k] = v
		}
		return nil
	})
	if err != nil {
		panic("catalog: " + err.Error()) // the files are part of the binary
	}
	return out
}

// Languages lists the languages of the catalogue.
func Languages() []string {
	var out []string
	for l := range messages {
		out = append(out, l)
	}
	slices.Sort(out)
	return out
}

// Fillers are the keys of the short things the toy says in a parent's cloned
// voice while its answer is on the way. They are synthesised when the voice is
// made, in every language of the catalogue.
var Fillers = []string{"voice.filler.1", "voice.filler.2"}

// Has reports whether a language has a text of its own for key.
func Has(lang, key string) bool { return messages[lang][key] != "" }

// maxAcceptLanguage bounds how much of the header is looked at.
const maxAcceptLanguage = 256

// Preferences turns an Accept-Language header into the tags to try, best
// first. Every tag is followed by its shorter forms, so that en-GB is followed
// by en. A header that cannot be read gives none.
func Preferences(acceptLanguage string) []string {
	if len(acceptLanguage) > maxAcceptLanguage {
		return nil
	}
	tags, q, err := language.ParseAcceptLanguage(acceptLanguage)
	if err != nil {
		return nil
	}
	var out []string
	for i, t := range tags {
		if q[i] <= 0 || t == language.Und {
			continue
		}
		for _, c := range Truncations(t.String()) {
			if c != "mul" && !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// Truncations returns a BCP 47 tag and its shorter forms: zh-Hant-TW,
// zh-Hant, zh.
func Truncations(tag string) []string {
	var out []string
	for tag != "" {
		out = append(out, tag)
		i := strings.LastIndexByte(tag, '-')
		if i < 0 {
			break
		}
		tag = tag[:i]
		// A single letter introduces an extension and means nothing alone.
		if n := len(tag); n >= 2 && tag[n-2] == '-' {
			tag = tag[:n-2]
		}
	}
	return out
}

// Match picks the catalogue language for a request: the first of the header's
// preferences the catalogue has, else of the fallbacks (the default of the
// brand or tenant), else Fallback.
func Match(acceptLanguage string, fallbacks ...string) string {
	candidates := Preferences(acceptLanguage)
	for _, f := range fallbacks {
		candidates = append(candidates, Truncations(f)...)
	}
	for _, c := range candidates {
		if _, ok := messages[c]; ok {
			return c
		}
	}
	return Fallback
}

// Text returns the text of key in lang, which Match chose, formatted with args.
// A missing text falls back to Fallback and then to the key itself.
func Text(lang, key string, args ...any) string {
	s := messages[lang][key]
	if s == "" {
		s = messages[Fallback][key]
	}
	if s == "" {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}
