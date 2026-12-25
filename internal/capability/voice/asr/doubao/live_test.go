package doubao_test

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/doubao"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
)

// TestLive runs one second of silence through the real service.
func TestLive(t *testing.T) {
	appID, token := os.Getenv("AIIOT_TEST_DOUBAO_APP_ID"), os.Getenv("AIIOT_TEST_DOUBAO_ACCESS_TOKEN")
	if appID == "" || token == "" {
		t.Skip("AIIOT_TEST_DOUBAO_APP_ID and AIIOT_TEST_DOUBAO_ACCESS_TOKEN are not set")
	}
	p, err := doubao.New(doubao.Config{Config: volc.Config{
		AppID: appID, Secret: volc.Secret(token), ResourceID: os.Getenv("AIIOT_TEST_DOUBAO_ASR_RESOURCE_ID"),
	}}, nil)
	require.NoError(t, err)
	s, err := p.Open(t.Context(), asr.Options{})
	require.NoError(t, err)
	defer func() { _ = s.Close() }()
	for range 10 {
		require.NoError(t, s.Write(make([]int16, asr.SampleRate/10)))
	}
	require.NoError(t, s.Finish())
	for {
		ev, err := s.Recv()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		t.Log(ev.Type, ev.Text)
	}
}
