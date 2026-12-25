package doubao_test

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	asrdoubao "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/doubao"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/doubao"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

// TestLive speaks two sentences with the real service and recognises the result.
func TestLive(t *testing.T) {
	// The address is the vendor's own and the key the caller's, so nothing is
	// guarded: this also works behind a proxy.
	cred := volc.Config{Egress: egress.AllowingPrivate()}
	appID, token := os.Getenv("AIIOT_TEST_DOUBAO_APP_ID"), os.Getenv("AIIOT_TEST_DOUBAO_ACCESS_TOKEN")
	switch key := os.Getenv("AIIOT_TEST_DOUBAO_API_KEY"); {
	case key != "":
		cred.Secret = volc.Secret(key)
		t.Log("credentials: API key of the new console")
	case appID != "" && token != "":
		cred.AppID, cred.Secret = appID, volc.Secret(token)
		t.Log("credentials: app id and access token of the old console")
	default:
		t.Skip("set AIIOT_TEST_DOUBAO_API_KEY, or AIIOT_TEST_DOUBAO_APP_ID and AIIOT_TEST_DOUBAO_ACCESS_TOKEN")
	}
	voice := os.Getenv("AIIOT_TEST_DOUBAO_VOICE")
	if voice == "" {
		voice = "zh_female_vv_uranus_bigtts" // a 2.0 voice named in the documents
	}
	speaking := cred
	speaking.ResourceID = os.Getenv("AIIOT_TEST_DOUBAO_TTS_RESOURCE_ID")
	p, err := doubao.New(doubao.Config{Config: speaking}, nil)
	require.NoError(t, err)
	s, err := p.Open(t.Context(), tts.Options{Voice: voice, SampleRate: asr.SampleRate, Language: "zh-CN"})
	require.NoError(t, err)
	defer func() { _ = s.Close() }()
	require.NoError(t, s.Write("你好，我是你的玩具朋友。"))
	require.NoError(t, s.Write("今天天气很好。"))
	require.NoError(t, s.Finish())
	var pcm []int16
	segments := 0
	for {
		ev, err := s.Recv()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		if ev.Type == tts.Segment {
			segments++
		}
		pcm = append(pcm, ev.PCM...)
	}
	require.Equal(t, 2, segments)
	require.Greater(t, len(pcm), asr.SampleRate)
	require.Positive(t, s.Usage().Characters)

	hearing := cred
	hearing.ResourceID = os.Getenv("AIIOT_TEST_DOUBAO_ASR_RESOURCE_ID")
	ap, err := asrdoubao.New(asrdoubao.Config{Config: hearing}, nil)
	require.NoError(t, err)
	rs, err := ap.Open(t.Context(), asr.Options{Language: "zh-CN"})
	require.NoError(t, err)
	defer func() { _ = rs.Close() }()
	require.NoError(t, rs.Write(pcm))
	require.NoError(t, rs.Finish())
	var text string
	for {
		ev, err := rs.Recv()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		if ev.Type == asr.Final {
			text = ev.Text
		}
	}
	t.Log(text)
	require.Contains(t, text, "天气")
}
