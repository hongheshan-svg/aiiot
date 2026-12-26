package session

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
)

// Every message type of internal/core is classified here. A new one fails this
// test until it has a line: allowed over a plain link only if it cannot change
// what a device does, and then also listed in isControl.
func TestEveryMessageTypeIsClassified(t *testing.T) {
	table := map[string]struct {
		message core.Message
		control bool
	}{
		"MediaFrame":      {core.MediaFrame{}, false},
		"MediaOpen":       {core.MediaOpen{}, false},
		"MediaClose":      {core.MediaClose{}, false},
		"MediaAbort":      {core.MediaAbort{}, false},
		"WakeWord":        {core.WakeWord{}, false},
		"Transcript":      {core.Transcript{}, false},
		"Emotion":         {core.Emotion{}, false},
		"Presence":        {core.Presence{}, false},
		"ServiceReply":    {core.ServiceReply{}, false},
		"PropertySet":     {core.PropertySet{}, true},
		"ServiceCall":     {core.ServiceCall{}, true},
		"FirmwareUpgrade": {core.FirmwareUpgrade{}, true},
		"FirmwareCheck":   {core.FirmwareCheck{}, true},
		// By their content; without one they are control.
		"MCP":    {core.MCP{}, true},
		"Native": {core.Native{}, true},
		// These only travel up. Should one ever be sent down, it is refused.
		"PropertyReport": {core.PropertyReport{}, true},
		"Event":          {core.Event{}, true},
		"OTAStatus":      {core.OTAStatus{}, true},
		"Attachment":     {core.Attachment{}, true},
	}

	files, err := filepath.Glob("../../core/*.go")
	require.NoError(t, err)
	var declared []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		require.NoError(t, err)
		for _, d := range parsed.Decls {
			f, ok := d.(*ast.FuncDecl)
			if !ok || f.Recv == nil || f.Name.Name != "MessageType" {
				continue
			}
			receiver := f.Recv.List[0].Type
			if star, ok := receiver.(*ast.StarExpr); ok {
				receiver = star.X
			}
			declared = append(declared, receiver.(*ast.Ident).Name)
		}
	}
	var listed []string
	for name, c := range table {
		listed = append(listed, name)
		require.Equal(t, c.control, isControl(c.message, nil), name)
	}
	slices.Sort(declared)
	slices.Sort(listed)
	require.Equal(t, declared, listed, "classify the new message type")
}

type classifier struct{ protocol.Session }

func (classifier) HarmlessNative(m core.Native) bool { return m.Name == "goodbye" }

func TestNativeIsControlUnlessTheAdapterSaysNot(t *testing.T) {
	require.False(t, isControl(core.Native{Name: "goodbye"}, classifier{}))
	require.True(t, isControl(core.Native{Name: "reboot"}, classifier{}))
	require.True(t, isControl(core.Native{Name: "goodbye"}, struct{ protocol.Session }{}))
}

func TestMCPControl(t *testing.T) {
	for payload, control := range map[string]bool{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`: false,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`:                      false,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"cursor":""}}`:       false,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`:                                    false,
		`{"jsonrpc":"2.0","id":4,"result":{}}`:                                        false,
		`{"jsonrpc":"2.0","id":5,"error":{"code":-32601,"message":"no"}}`:             false,

		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"open"}}`: true,
		`{"jsonrpc":"2.0","id":7,"method":"resources/read"}`:                      true,
		`{"jsonrpc":"2.0","method":"notifications/cancelled"}`:                    true,
		`{"method":"Ping"}`: true,
		`{"method":null}`:   true,
		`{"method":7}`:      true,
		`{"method":"tools/call","method":"ping"}`:         true,
		`{"method":"ping","method":"tools/call"}`:         true,
		`{"Method":"tools/call","id":1,"result":{}}`:      true,
		`{"method":"ping","Method":"tools/call"}`:         true,
		`{"method\u0000":"tools/call","id":1,"result":1}`: true,
		`{"method":"ping"}{"method":"tools/call"}`:        true,
		`[{"method":"ping"}]`:                             true,
		`{"id":1}`:                                        true,
		`{"result":{}}`:                                   true,
		`{"id":1,"result":1,"error":1}`:                   true,
		`{"method":"ping"`:                                true,
		`"ping"`:                                          true,
		``:                                                true,
	} {
		require.Equal(t, control, mcpIsControl([]byte(payload)), payload)
	}
}
