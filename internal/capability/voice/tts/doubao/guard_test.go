package doubao

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

// Without an allowance an endpoint inside the server's network is not dialled,
// and with one a redirect is still not followed.
func TestRefusesPrivateAddress(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		guard *egress.Guard
		want  error
		hits  int64
	}{{nil, egress.ErrNotPublic, 0}, {egress.AllowingPrivate(), egress.ErrRedirect, 1}} {
		p, err := New(Config{Config: volc.Config{
			Secret: "not-a-real-key", Endpoint: "ws" + strings.TrimPrefix(srv.URL, "http"), Egress: tc.guard,
		}}, nil)
		require.NoError(t, err)
		_, err = p.Open(t.Context(), tts.Options{Voice: "voice-1", SampleRate: 24000})
		require.ErrorIs(t, err, provider.ErrInvalidRequest)
		require.ErrorIs(t, err, tc.want)
		require.NotContains(t, err.Error(), "not-a-real-key")
		require.EqualValues(t, tc.hits, hits.Load())
	}
}
