package wakecheck

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
)

func TestRecognized(t *testing.T) {
	pcm := make([]int16, 16000)
	for name, tt := range map[string]struct {
		phrase, heard string
		accepted      bool
	}{
		"said":                     {"小鲸布丁", "小鲸布丁。", true},
		"among other words":        {"Hi, Momo", "well hi momo please", true},
		"one letter of four":       {"小鲸布丁", "小金布丁", true},
		"two of four":              {"小鲸布丁", "小金布叮", false},
		"something else":           {"Momo", "good morning", false},
		"nothing heard":            {"Momo", "", false},
		"short phrases are strict": {"Bob", "Rob", false},
	} {
		t.Run(name, func(t *testing.T) {
			r, err := Recognized{}.Check(context.Background(), Request{PCM: pcm, Phrase: tt.phrase, ASR: asrfake.New(asrfake.Say(tt.heard))})
			require.NoError(t, err)
			require.Equal(t, tt.accepted, r.Accepted)
		})
	}
	for name, r := range map[string]Request{
		"no phrase":     {PCM: pcm, ASR: asrfake.New()},
		"no recogniser": {PCM: pcm, Phrase: "Momo"},
		"no audio":      {Phrase: "Momo", ASR: asrfake.New()},
		"refused":       {PCM: pcm, Phrase: "Momo", ASR: asrfake.New(asrfake.Script{OpenErr: errors.New("quota")})},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Recognized{}.Check(context.Background(), r)
			require.Error(t, err)
		})
	}
}
