package doubao_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/doubao"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

// liveConfig takes the credentials of either console from the environment. The
// address is the vendor's own and the key the caller's, so nothing is guarded:
// this also works behind a proxy.
func liveConfig(t *testing.T, resource string) volc.Config {
	t.Helper()
	cfg := volc.Config{ResourceID: os.Getenv(resource), Egress: egress.AllowingPrivate()}
	appID, token := os.Getenv("AIIOT_TEST_DOUBAO_APP_ID"), os.Getenv("AIIOT_TEST_DOUBAO_ACCESS_TOKEN")
	switch key := os.Getenv("AIIOT_TEST_DOUBAO_API_KEY"); {
	case key != "":
		cfg.Secret = volc.Secret(key)
		t.Log("credentials: API key of the new console")
	case appID != "" && token != "":
		cfg.AppID, cfg.Secret = appID, volc.Secret(token)
		t.Log("credentials: app id and access token of the old console")
	default:
		t.Skip("set AIIOT_TEST_DOUBAO_API_KEY, or AIIOT_TEST_DOUBAO_APP_ID and AIIOT_TEST_DOUBAO_ACCESS_TOKEN")
	}
	return cfg
}

// spoken is a short sentence made by the speech generator of macOS, or nil
// where there is none or it has no Chinese voice.
func spoken(t *testing.T) []int16 {
	file := filepath.Join(t.TempDir(), "sample.wav")
	if exec.CommandContext(t.Context(), "say", "-v", "Tingting", "--file-format=WAVE",
		"--data-format=LEI16@16000", "-o", file, "你好，今天天气很好。").Run() != nil {
		return nil
	}
	wav, err := os.ReadFile(file)
	require.NoError(t, err)
	// The samples follow the id and size of the data chunk.
	i := bytes.Index(wav, []byte("data"))
	if i < 0 || len(wav) < i+8 {
		return nil
	}
	var a audio.SampleAssembler
	return a.Append(nil, wav[i+8:])
}

// TestLive sends a sentence, or else a second of silence, to the real service.
func TestLive(t *testing.T) {
	p, err := doubao.New(doubao.Config{Config: liveConfig(t, "AIIOT_TEST_DOUBAO_ASR_RESOURCE_ID")}, nil)
	require.NoError(t, err)
	pcm := spoken(t)
	real := len(pcm) > 0
	if real {
		t.Log("sample: a generated sentence")
	} else {
		t.Log("sample: silence, so an empty result passes")
		pcm = make([]int16, asr.SampleRate)
	}
	s, err := p.Open(t.Context(), asr.Options{})
	require.NoError(t, err)
	defer func() { _ = s.Close() }()
	require.NoError(t, s.Write(pcm))
	require.NoError(t, s.Finish())
	var text string
	for {
		ev, err := s.Recv()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		t.Log(ev.Type, ev.Text)
		if ev.Type == asr.Final {
			text = ev.Text
		}
	}
	if real {
		require.NotEmpty(t, text)
	}
}
