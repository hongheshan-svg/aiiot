package voice

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

// However a cloned voice fails, the reply is heard in the default voice, and
// the next one does not try the cloned voice again.
func TestAClonedVoiceThatFailsIsReplaced(t *testing.T) {
	lost := &provider.Error{Kind: provider.KindInvalidRequest, Provider: "fake", Message: "no such speaker"}
	for name, script := range map[string]ttsfake.Script{
		"not opened":         {OpenErr: lost},
		"refused when asked": {Err: lost},
		"unreachable":        {OpenErr: &provider.Error{Kind: provider.KindUnavailable, Provider: "fake", Err: errors.New("down")}},
		"silent":             {Delay: time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				own := ttsfake.New(script)
				b := quick(t, asrfake.New(asrfake.Say("Hello"), asrfake.Say("Hello again")),
					llmfake.New(llmfake.Text("😊 One."), llmfake.Text("😊 Two.")))
				standard := b.settings.value.TTS
				b.settings.set(func(v *SettingsValue) {
					v.TTS = Vendor[tts.Provider]{Name: "fake", Provider: own}
					v.Voice, v.VoiceKey, v.Cloned = "S_mum", "mum", true
					v.Fallback = &Speaker{TTS: standard, Voice: "v1", VoiceKey: "v1"}
				})
				b.connect()
				b.open(core.ListenAuto)
				b.say()
				b.stopped(1)
				require.Positive(t, b.count(isFrame), "the toy did not fall silent")
				tried := len(own.Sessions())
				b.open(core.ListenAuto)
				b.say()
				b.stopped(2)
				require.Len(t, own.Sessions(), tried, "the voice that failed was tried again")
				used := b.tts.Sessions()
				require.Equal(t, "v1", used[len(used)-1].Options.Voice)
				require.False(t, used[len(used)-1].Options.Cloned)
				counted := make(chan prometheus.Metric, 8)
				b.c.metrics.fallbacks.Collect(counted)
				require.Len(t, counted, 1)
				b.close()
			})
		})
	}
}

func TestAClonedVoiceSpeaks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		own := ttsfake.New(ttsfake.Script{PerChar: 50 * ms})
		b := quick(t, asrfake.New(asrfake.Say("Hello")), llmfake.New(llmfake.Text("😊 One.")))
		standard := b.settings.value.TTS
		b.settings.set(func(v *SettingsValue) {
			v.TTS = Vendor[tts.Provider]{Name: "fake", Provider: own}
			v.Voice, v.VoiceKey, v.Cloned = "S_mum", "mum", true
			v.Fallback = &Speaker{TTS: standard, Voice: "v1", VoiceKey: "v1"}
		})
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		b.close()
		require.NotEmpty(t, own.Sessions())
		require.True(t, own.Sessions()[0].Options.Cloned)
		require.Equal(t, "S_mum", own.Sessions()[0].Options.Voice)
		require.Empty(t, b.tts.Sessions())
	})
}
