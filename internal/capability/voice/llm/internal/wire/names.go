package wire

import (
	"strconv"
	"strings"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
)

// MaxToolName is the longest tool name every supported vendor accepts.
const MaxToolName = 64

// Names translates tool names to the [a-zA-Z0-9_-]{1,64} form vendors accept
// and back. The translation depends only on the order of the tool list, so it
// is stable across the calls of a tool loop.
type Names struct {
	toWire, fromWire map[string]string
}

// NewNames builds the translation for a tool list.
func NewNames(tools []llm.Tool) Names {
	n := Names{toWire: map[string]string{}, fromWire: map[string]string{}}
	// Names that are already valid keep their spelling.
	for _, t := range tools {
		if sanitize(t.Name) == t.Name {
			n.toWire[t.Name], n.fromWire[t.Name] = t.Name, t.Name
		}
	}
	for _, t := range tools {
		if _, ok := n.toWire[t.Name]; ok {
			continue
		}
		base := sanitize(t.Name)
		wire := base
		for i := 2; n.fromWire[wire] != ""; i++ {
			suffix := "_" + strconv.Itoa(i)
			wire = base[:min(len(base), MaxToolName-len(suffix))] + suffix
		}
		n.toWire[t.Name], n.fromWire[wire] = wire, t.Name
	}
	return n
}

// Wire returns the name to send.
func (n Names) Wire(name string) string {
	if w, ok := n.toWire[name]; ok {
		return w
	}
	return sanitize(name)
}

// Original returns the caller's name for a name the model used.
func (n Names) Original(wire string) string {
	if o, ok := n.fromWire[wire]; ok {
		return o
	}
	return wire
}

func sanitize(name string) string {
	s := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, name)
	if s == "" {
		return "_"
	}
	return s[:min(len(s), MaxToolName)]
}
