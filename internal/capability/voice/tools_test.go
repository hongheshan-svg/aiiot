package voice

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
)

func TestDeviceTools(t *testing.T) {
	services := []core.ServiceSpec{
		{ID: "light.set", Description: "Light", InputSchema: json.RawMessage(`{"type":"object","properties":{"on":{"type":"boolean"}},"required":["on"]}`)},
		{ID: "plain", Name: "Plain"},
		{ID: "reboot", UserOnly: true},
		{ID: "factory", Hidden: true},
	}
	ask := func(id, name, args string) llm.ToolCall {
		return llm.ToolCall{ID: id, Name: name, Arguments: json.RawMessage(args)}
	}
	replies := map[string]core.ServiceReply{
		"light.set": {Result: json.RawMessage(`{"on":true}`)},
		"plain":     {Error: &core.ServiceError{Code: core.CodeLinkNotEncrypted, Message: "no"}},
	}
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Light on")), llmfake.New(
			llmfake.Calls(ask("1", "light.set", `{"on":true}`), ask("2", "light.set", `{"on":1}`), ask("3", "plain", ""),
				ask("4", "reboot", ""), ask("5", "factory", "")),
			llmfake.Text("There.")), nil)
		b.d.Tools = deviceTools{}
		b.s.services = services
		called := make(chan string, 8)
		b.s.call = func(_ context.Context, c core.ServiceCall) (core.ServiceReply, error) {
			called <- c.Service
			return replies[c.Service], nil
		}
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		b.close()

		req := b.llm.Requests()
		require.Len(t, req[0].Tools, 2, "neither what only a user may ask for nor what is hidden")
		require.Equal(t, "Light", req[0].Tools[0].Description)
		require.Equal(t, "Plain", req[0].Tools[1].Description)
		results := req[1].Messages[len(req[1].Messages)-1].ToolResults
		require.Len(t, results, 5)
		require.Equal(t, llm.ToolResult{CallID: "1", Content: `{"on":true}`}, results[0])
		for i, want := range map[int]string{1: "arguments", 2: "do not try again", 3: "no such tool", 4: "no such tool"} {
			require.True(t, results[i].IsError)
			require.Contains(t, results[i].Content, want)
		}
		require.Len(t, called, 2, "each call that may be made is made once")
		require.Len(t, b.archive.texts(chatmessage.RoleTool), 5)
	})
}

func TestDeviceToolResults(t *testing.T) {
	s := &fakeSession{services: []core.ServiceSpec{{ID: "x"}}}
	for _, c := range []struct {
		reply core.ServiceReply
		err   error
		want  string
		fails string
	}{
		{reply: core.ServiceReply{Result: json.RawMessage(`"text"`)}, want: "text"},
		{reply: core.ServiceReply{Result: json.RawMessage(`42`)}, want: "42"},
		{want: "done"},
		{err: core.ErrUnsupported, fails: "cannot do this"},
		{err: core.ErrLinkNotEncrypted, fails: "do not try again"},
		{err: context.DeadlineExceeded, fails: "may or may not"},
		{reply: core.ServiceReply{Error: &core.ServiceError{Message: "jammed"}}, fails: "jammed"},
	} {
		s.call = func(context.Context, core.ServiceCall) (core.ServiceReply, error) { return c.reply, c.err }
		got, err := deviceTools{}.Call(t.Context(), s, llm.ToolCall{Name: "x"})
		if c.fails != "" {
			require.ErrorContains(t, err, c.fails)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, c.want, got)
	}
}

func TestOfferedToolsAreBounded(t *testing.T) {
	of := func(name string, description, schema int) Tool {
		return Tool{Tool: llm.Tool{Name: name, Description: strings.Repeat("é", description),
			InputSchema: json.RawMessage(`{"type":"object","title":"` + strings.Repeat("a", schema) + `"}`)}}
	}
	got, left := offer([]Tool{of("a", 1000, 0), {Tool: llm.Tool{Name: "text", InputSchema: json.RawMessage(`{"type":"string"}`)}},
		of("big", 0, maxOfferedBytes), {Tool: llm.Tool{Name: "none"}}})
	require.Equal(t, []string{"text", "big"}, left)
	require.Len(t, got, 2, "one that does not fit does not keep out those after it")
	require.LessOrEqual(t, len(got[0].Description), maxToolDescription+len("…"))
	require.True(t, utf8.ValidString(got[0].Description))
	require.JSONEq(t, `{"type":"object","properties":{}}`, string(got[1].InputSchema))

	var many []Tool
	for i := range 100 {
		many = append(many, of(fmt.Sprintf("t%02d", i), 1, 1))
	}
	got, left = offer(many)
	require.Len(t, got, maxOfferedTools)
	require.Len(t, left, 100-maxOfferedTools)
	require.Equal(t, "t00", got[0].Name)
	for i := range many {
		many[i] = of(many[i].Name, 400, 1000)
	}
	got, _ = offer(many)
	total := 0
	for _, x := range got {
		total += len(x.Name) + len(x.Description) + len(x.InputSchema)
	}
	require.LessOrEqual(t, total, maxOfferedBytes)
	require.NotEmpty(t, got)
}
