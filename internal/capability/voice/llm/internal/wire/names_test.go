package wire

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
)

func TestNames(t *testing.T) {
	long := strings.Repeat("a", 70)
	tools := []llm.Tool{{Name: "self.set"}, {Name: "self_set"}, {Name: "self:set"}, {Name: long}, {Name: long + "b"}, {Name: "灯"}}
	n := NewNames(tools)
	valid := regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	seen := map[string]bool{}
	for _, tool := range tools {
		w := n.Wire(tool.Name)
		require.Regexp(t, valid, w)
		require.False(t, seen[w], w)
		seen[w] = true
		require.Equal(t, tool.Name, n.Original(w))
	}
	require.Equal(t, "self_set", n.Wire("self_set"), "a valid name keeps its spelling")
	require.Equal(t, "unknown", n.Original("unknown"))
}
