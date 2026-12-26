package tap

// Cleaning is by allow-list: a Rule names the fields of a message that may be
// shown and how. Everything else is shown by name, type and length only. A
// string that may be shown is still searched for what looks like a secret,
// because devices and vendors put them in unexpected places.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The bounds of a body.
const (
	maxParse  = 128 << 10 // bytes of a message that are looked into
	maxBody   = 8 << 10   // bytes of a body
	maxString = 512       // characters of one string
	maxKeys   = 64
	maxItems  = 32
	maxDepth  = 8
)

const redacted = "<redacted>"

// Said is what was said in a conversation: hidden from whoever may not read
// conversations.
type Said string

type ruleKind uint8

const (
	ruleValue  ruleKind = iota // a number, a boolean or a string
	ruleExact                  // as ruleValue, a string as it is, such as a hash
	ruleSaid                   // conversation content
	ruleSecret                 // never shown
	ruleLink                   // an address, shown without path and query
	ruleObject
	ruleList
	ruleMap // an object whose names are free
	ruleFunc
	ruleShape
)

// Rule says how one value may be shown. The zero value shows a scalar.
type Rule struct {
	kind   ruleKind
	fields map[string]Rule
	elem   *Rule
	fn     func(v any, depth int) any
}

// The rules without parts.
var (
	Value  = Rule{}
	Exact  = Rule{kind: ruleExact}
	Text   = Rule{kind: ruleSaid}
	Secret = Rule{kind: ruleSecret}
	Link   = Rule{kind: ruleLink}
	Hidden = Rule{kind: ruleShape} // by name, type and length
)

// Object shows an object; a member that fields does not name is Hidden.
func Object(fields map[string]Rule) Rule { return Rule{kind: ruleObject, fields: fields} }

// List shows an array of such values.
func List(elem Rule) Rule { return Rule{kind: ruleList, elem: &elem} }

// Map shows an object whose member names are free.
func Map(elem Rule) Rule { return Rule{kind: ruleMap, elem: &elem} }

// Apply returns v, decoded from JSON, as it may be shown.
func (r Rule) Apply(v any) any { return r.apply(v, 0) }

func (r Rule) apply(v any, depth int) any {
	if v == nil {
		return nil
	}
	if depth > maxDepth {
		return "<nested too deeply>"
	}
	switch r.kind {
	case ruleSecret:
		return redacted
	case ruleShape:
		return shape(v)
	case ruleFunc:
		return r.fn(v, depth)
	case ruleValue, ruleExact:
		switch v := v.(type) {
		case bool, json.Number, float64, int, int64:
			return v
		case string:
			if r.kind == ruleExact {
				return clip(v)
			}
			return Scrub(v)
		}
	case ruleSaid:
		if s, ok := v.(string); ok {
			return Said(s)
		}
	case ruleLink:
		if s, ok := v.(string); ok {
			return linkOf(s)
		}
	case ruleObject, ruleMap:
		if m, ok := v.(map[string]any); ok {
			return members(m, func(name string, v any) any {
				switch {
				case r.kind == ruleMap:
					return r.elem.apply(v, depth+1)
				default:
					if f, ok := r.fields[name]; ok {
						return f.apply(v, depth+1)
					}
					return shape(v)
				}
			})
		}
	case ruleList:
		if l, ok := v.([]any); ok {
			return items(l, func(v any) any { return r.elem.apply(v, depth+1) })
		}
	}
	return shape(v) // the wrong type says nothing about what it holds
}

func members(m map[string]any, show func(name string, v any) any) map[string]any {
	out := make(map[string]any, min(len(m), maxKeys))
	for i, name := range slices.Sorted(maps.Keys(m)) {
		if i == maxKeys {
			out["<more>"] = len(m) - maxKeys
			break
		}
		out[cleanName(name)] = show(name, m[name])
	}
	return out
}

func items(l []any, show func(v any) any) []any {
	out := make([]any, 0, min(len(l), maxItems+1))
	for i, v := range l {
		if i == maxItems {
			out = append(out, fmt.Sprintf("<%d more>", len(l)-maxItems))
			break
		}
		out = append(out, show(v))
	}
	return out
}

// shape is a value by type and length.
func shape(v any) any {
	switch v := v.(type) {
	case nil:
		return nil
	case string:
		return "<string, " + strconv.Itoa(utf8.RuneCountInString(v)) + ">"
	case Said:
		return shape(string(v))
	case bool:
		return "<boolean>"
	case map[string]any:
		return "<object, " + strconv.Itoa(len(v)) + " fields>"
	case []any:
		return "<list, " + strconv.Itoa(len(v)) + ">"
	}
	return "<number>"
}

// Shape shows every member of an object by name, type and length, and any
// other value by type and length.
func Shape(v any) any {
	if m, ok := v.(map[string]any); ok {
		return members(m, func(_ string, v any) any { return shape(v) })
	}
	return shape(v)
}

func cleanName(name string) string {
	if Scrub(name) != name {
		return "<name, " + strconv.Itoa(utf8.RuneCountInString(name)) + ">"
	}
	if utf8.RuneCountInString(name) > 64 {
		return string([]rune(name)[:64]) + "…"
	}
	return name
}

func clip(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if utf8.RuneCountInString(s) <= maxString {
		return s
	}
	return string([]rune(s)[:maxString]) + "…"
}

var (
	linkPattern   = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]{1,15}://[^\s"'<>\\]+`)
	bearerPattern = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]+`)
	tokenPattern  = regexp.MustCompile(`\b(eyJ[\w-]*\.[\w-]*\.[\w-]*|(d1|art1|urt1)\.[\w.-]{16,})`)
	pairPattern   = regexp.MustCompile(`(?i)\b([a-z_]*(password|passwd|pwd|passcode|secret|token|api[_-]?key|authorization|psk|hmac|challenge|[_-]key|wskey)[a-z_]*)("?\s*[=:]\s*"?)[^\s,;&"'}]+`)
	opaquePattern = regexp.MustCompile(`[A-Za-z0-9+/_=-]{32,}`)
	uuidPattern   = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// Scrub bounds a string and removes from it what looks like a secret: the path
// and query of links, which may be signed, tokens, "password=..." and long
// opaque strings.
func Scrub(s string) string {
	s = clip(s)
	s = linkPattern.ReplaceAllStringFunc(s, linkOf)
	s = bearerPattern.ReplaceAllString(s, "$1 "+redacted)
	s = tokenPattern.ReplaceAllString(s, redacted)
	s = pairPattern.ReplaceAllString(s, "$1$3"+redacted)
	return opaquePattern.ReplaceAllStringFunc(s, func(m string) string {
		if uuidPattern.MatchString(m) || !strings.ContainsFunc(m, unicode.IsDigit) {
			return m
		}
		return redacted
	})
}

// linkOf keeps of an address where it leads to, and nothing that could let
// somebody else fetch it.
func linkOf(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || len(u.Host) > 255 {
		return "<link>"
	}
	out := u.Scheme + "://" + u.Host
	if u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		out += "/…"
	}
	return out
}

// SecretName reports whether a member of this name is taken to hold a secret,
// also when a tool or a thing model declares it.
func SecretName(name string) bool {
	n := strings.ToLower(strings.ReplaceAll(name, "-", "_"))
	for _, part := range []string{"password", "passwd", "passcode", "secret", "token", "credential",
		"authorization", "challenge", "hmac", "psk", "private", "apikey", "api_key", "cookie", "signature"} {
		if strings.Contains(n, part) {
			return true
		}
	}
	switch n {
	case "key", "pwd", "pin", "code", "auth", "sig", "nonce", "proof", "mac_key":
		return true
	}
	for _, suffix := range []string{"_key", "_pwd", "_pin", "claim_code", "activation_code", "verify_code", "auth_code", "pairing_code"} {
		if strings.HasSuffix(n, suffix) {
			return true
		}
	}
	return false
}

// Decode reads one JSON value, keeping numbers as they are written. ok is false
// when data is none or too large to be looked into.
func Decode(data []byte) (v any, ok bool) {
	if len(data) > maxParse || !json.Valid(data) {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return nil, false
	}
	return v, true
}

// Unreadable is the body of a message that cannot be looked into.
func Unreadable(data []byte) any {
	if len(data) > maxParse {
		return fmt.Sprintf("<too large, %d bytes>", len(data))
	}
	return fmt.Sprintf("<malformed, %d bytes>", len(data))
}

// Clean applies a rule to a message.
func Clean(data []byte, r Rule) any {
	v, ok := Decode(data)
	if !ok {
		return Unreadable(data)
	}
	return r.Apply(v)
}

// hidden replaces what was said by its length.
func hidden(v any) (out any, said bool) {
	switch v := v.(type) {
	case Said:
		return "[" + strconv.Itoa(utf8.RuneCountInString(string(v))) + " characters]", true
	case map[string]any:
		m := make(map[string]any, len(v))
		for k, x := range v {
			h, s := hidden(x)
			m[k], said = h, said || s
		}
		return m, said
	case []any:
		l := make([]any, len(v))
		for i, x := range v {
			h, s := hidden(x)
			l[i], said = h, said || s
		}
		return l, said
	}
	return v, false
}

func shown(v any) any {
	switch v := v.(type) {
	case Said:
		return Scrub(string(v))
	case map[string]any:
		m := make(map[string]any, len(v))
		for k, x := range v {
			m[k] = shown(x)
		}
		return m
	case []any:
		l := make([]any, len(v))
		for i, x := range v {
			l[i] = shown(x)
		}
		return l
	}
	return v
}

// render returns the body with what was said hidden and, if wanted and there is
// any, with it shown.
func render(body any, content bool) (public, full json.RawMessage) {
	if body == nil {
		return nil, nil
	}
	bounded := func(v any) json.RawMessage {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		if err := e.Encode(v); err != nil {
			return json.RawMessage(`"<unencodable>"`)
		}
		if b.Len() > maxBody {
			return json.RawMessage(`"<truncated, ` + strconv.Itoa(b.Len()) + ` bytes>"`)
		}
		return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
	}
	h, said := hidden(body)
	public = bounded(h)
	if content && said {
		full = bounded(shown(body))
	}
	return public, full
}
