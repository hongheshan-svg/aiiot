package enrolment

// Against a real speaker service, with recordings of two people that are kept
// outside the repository (a1.wav..a4.wav and b1.wav..b3.wav):
//
//	AIIOT_TEST_VOICEPRINT_URL=http://127.0.0.1:8100 AIIOT_TEST_VOICEPRINT_TOKEN=... \
//	AIIOT_TEST_VOICEPRINT_RECORDINGS=<directory> go test -run RealService ./internal/capability/voice/enrolment/

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/httpembed"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

func TestRealService(t *testing.T) {
	url, token, dir := os.Getenv("AIIOT_TEST_VOICEPRINT_URL"), os.Getenv("AIIOT_TEST_VOICEPRINT_TOKEN"),
		os.Getenv("AIIOT_TEST_VOICEPRINT_RECORDINGS")
	if url == "" || token == "" || dir == "" {
		t.Skip("set AIIOT_TEST_VOICEPRINT_URL, _TOKEN and _RECORDINGS")
	}
	settings, err := json.Marshal(map[string]string{"base_url": url})
	require.NoError(t, err)
	embedder, err := speaker.Open(t.Context(), "voiceprint",
		provider.Config{Settings: settings, Secret: token, Platform: true}, driver.Env{})
	require.NoError(t, err)
	f := newFamily(t, storetest.New(t))
	f.s.Embedder = embedder
	takes := func(who string, numbers ...int) [][]byte {
		var out [][]byte
		for _, n := range numbers {
			b, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("%s%d.wav", who, n)))
			require.NoError(t, err)
			out = append(out, b)
		}
		return out
	}
	c := f.store.Client(f.ctx)
	mum := c.FamilyMember.Create().SetOwnerUserID(f.user).SetName("Mum").SetRole(familyRole("adult")).SaveX(f.ctx)
	dad := c.FamilyMember.Create().SetOwnerUserID(f.user).SetName("Dad").SetRole(familyRole("adult")).SaveX(f.ctx)
	require.ErrorIs(t, f.s.Enrol(f.ctx, f.user, mum.ID, [][]byte{takes("a", 1)[0], takes("a", 2)[0], takes("b", 1)[0]}, time.Now()),
		voiceprint.ErrMismatch)
	require.NoError(t, f.s.Enrol(f.ctx, f.user, mum.ID, takes("a", 1, 2, 3), time.Now()))
	require.ErrorIs(t, f.s.Enrol(f.ctx, f.user, dad.ID, takes("a", 2, 3, 4), time.Now()), voiceprint.ErrTooSimilar)
	require.NoError(t, f.s.Enrol(f.ctx, f.user, dad.ID, takes("b", 1, 2, 3), time.Now()))

	// A recording that was not enrolled is recognised as its speaker's.
	recording, err := Recording(takes("a", 4)[0])
	require.NoError(t, err)
	members, err := f.s.Members(f.ctx, f.device)
	require.NoError(t, err)
	model, err := embedder.Model(f.ctx)
	require.NoError(t, err)
	heard, err := embedder.Embed(f.ctx, speaker.Audio{PCM: recording, SampleRate: 16000})
	require.NoError(t, err)
	for _, m := range members {
		if m.ID == mum.ID {
			require.GreaterOrEqual(t, speaker.Similarity(heard.Vector, m.Vector), model.Thresholds.Accept)
		} else {
			require.Less(t, speaker.Similarity(heard.Vector, m.Vector), model.Thresholds.Accept)
		}
	}
}
