package voice

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/openaicompat"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
)

// step is a wait, during which the model may report that it thinks, and then
// possibly some words.
type step struct {
	wait    time.Duration
	signals int // spread over the wait; 0: silent
	text    string
}

type thinkingLLM []step

func (m thinkingLLM) Stream(ctx context.Context, req llm.Request, onText func(string) error) (*llm.Response, error) {
	var text string
	for _, s := range m {
		parts := max(s.signals, 1)
		for range parts {
			if s.signals > 0 && req.OnThinking != nil {
				req.OnThinking()
			}
			select {
			case <-time.After(s.wait / time.Duration(parts)):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if s.text == "" {
			continue
		}
		text += s.text
		if err := onText(s.text); err != nil {
			return nil, err
		}
	}
	return &llm.Response{Message: llm.Message{Role: llm.RoleAssistant, Text: text}, StopReason: llm.StopEnd}, nil
}

func TestThinking(t *testing.T) {
	trouble := phraseTrouble.say("en-US")
	const answer = "Carrots are good."
	for name, tt := range map[string]struct {
		model    thinkingLLM
		answered bool
	}{
		"longer than the reply timeout":    {thinkingLLM{{wait: 16 * time.Second, signals: 16}, {text: answer}}, true},
		"reported only once":               {thinkingLLM{{wait: 16 * time.Second, signals: 1}, {text: answer}}, true},
		"beyond the hard limit":            {thinkingLLM{{wait: time.Minute, signals: 60}, {text: answer}}, false},
		"silent without a sign":            {thinkingLLM{{wait: 16 * time.Second}, {text: answer}}, false},
		"limit counts from the last words": {thinkingLLM{{wait: 8 * time.Second, signals: 8, text: "Well. "}, {wait: 16 * time.Second, signals: 16, text: answer}}, true},
		"words and then thinking too long": {thinkingLLM{{text: "Well. "}, {wait: time.Minute, signals: 60}, {text: answer}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBench(t, asrfake.New(asrfake.Say("What do rabbits eat?")), llmfake.New(llmfake.Text("unused")), nil)
				b.d.Config.ThinkingTimeout = 20 * time.Second
				b.settings.set(func(v *SettingsValue) { v.LLM.Provider = tt.model })
				b.connect()
				b.open(core.ListenAuto)
				b.say()
				b.stopped(1)
				if tt.answered {
					require.Contains(t, b.script(), answer)
					require.NotContains(t, b.script(), trouble)
				} else {
					require.Contains(t, b.script(), trouble)
					require.NotContains(t, b.script(), answer)
					require.Less(t, b.s.messages()[len(b.s.messages())-1].at, 35*time.Second)
				}
				b.close()
				b.wellFormed()
			})
		})
	}
}

type logBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// What a reasoning model thinks is neither spoken, nor stored, nor logged.
func TestReasoningStaysInside(t *testing.T) {
	const secret = "PONDERING"
	for name, finish := range map[string]bool{"answers": true, "never finishes": false} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "text/event-stream")
				send := func(delta map[string]string) {
					b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
					fmt.Fprintf(w, "data: %s\n\n", b)
					w.(http.Flusher).Flush()
				}
				for i := 0; i < 8 || !finish; i++ {
					send(map[string]string{"reasoning_content": secret + " about rabbits. "})
					select {
					case <-time.After(150 * time.Millisecond):
					case <-r.Context().Done():
						return
					}
				}
				send(map[string]string{"content": "Carrots are good."})
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			}))
			t.Cleanup(srv.Close)
			var log logBuffer
			logger := slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))
			p, err := openaicompat.New(openaicompat.Config{BaseURL: srv.URL, Model: "m", Egress: egress.AllowingPrivate()}, logger)
			require.NoError(t, err)

			b := newBench(t, asrfake.New(asrfake.Say("What do rabbits eat?")), llmfake.New(llmfake.Text("unused")), nil)
			// The server thinks for 1.2 s: longer than the first limit.
			b.d.Config.ReplyTimeout, b.d.Config.ThinkingTimeout = 600*time.Millisecond, 8*time.Second
			if !finish {
				b.d.Config.ThinkingTimeout = 1500 * time.Millisecond
			}
			b.d.Log = logger
			b.settings.set(func(v *SettingsValue) { v.LLM.Provider = p })
			// Real time: the model is a real server, which synctest cannot hold.
			cp, err := New(b.d)
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(context.Background())
			b.cancel, b.s.end, b.s.start = cancel, cancel, time.Now()
			h, err := cp.Attach(ctx, b.s)
			require.NoError(t, err)
			b.c = h.(*conversation)
			t.Cleanup(func() { cancel(); b.c.Close() })
			b.handle(core.MediaOpen{Direction: core.Up, Mode: core.ListenAuto})
			b.say()
			require.Eventually(t, func() bool { return b.count(isStop) >= 1 }, 30*time.Second, 20*time.Millisecond)
			want := "Carrots are good."
			if !finish {
				want = phraseTrouble.say("en-US")
			}
			require.Contains(t, b.script(), want)
			b.cancel()
			b.c.Close()
			require.NotContains(t, b.script(), secret)
			require.NotEmpty(t, b.archive.texts(chatmessage.RoleUser))
			for _, e := range b.archive.entries {
				require.NotContains(t, e.Text, secret)
			}
			require.NotContains(t, log.String(), secret)
		})
	}
}
