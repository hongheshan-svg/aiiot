package xiaozhi_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// away is a key-value store that can stop answering.
type away struct {
	*infratest.KV
	down *bool
}

func (a away) err() error {
	if *a.down {
		return fmt.Errorf("dial: %w", kv.ErrUnavailable)
	}
	return nil
}

func (a away) Incr(ctx context.Context, key string, d int64, ttl time.Duration) (int64, error) {
	if err := a.err(); err != nil {
		return 0, err
	}
	return a.KV.Incr(ctx, key, d, ttl)
}

func (a away) Get(ctx context.Context, key string) ([]byte, error) {
	if err := a.err(); err != nil {
		return nil, err
	}
	return a.KV.Get(ctx, key)
}

// A toy that boots while the key-value store is away gets what it needs to
// connect, and a new one its activation code; limits hold on this node.
func TestCheckInWithoutTheKeyValueStore(t *testing.T) {
	down := false
	srv := newServer(t, storetest.New(t), options{
		env: []string{"AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=8", "AIIOT_XIAOZHI__ACTIVATION_FAILURES_PER_10M=3"},
		kv:  away{infratest.NewKV(), &down},
	})
	srv.confirmed()
	down = true

	status, res := srv.post(request{})
	require.Equal(t, http.StatusOK, status)
	token := section(res, "websocket")["token"].(string)
	require.NotEmpty(t, token)
	srv.secret(token)

	other := map[string]string{"Device-Id": "02:00:00:00:09:01"}
	status, res = srv.post(request{headers: other})
	require.Equal(t, http.StatusOK, status)
	require.NotEmpty(t, section(res, "activation")["code"])

	path := "/d/" + srv.product.Key + "/xiaozhi/ota/activate"
	unknown := map[string]string{"Device-Id": "02:00:00:00:09:05"}
	for _, want := range []int{404, 404, 404, 429} {
		status, _ := srv.post(request{path: path, body: "{}", headers: unknown})
		require.Equal(t, want, status)
	}
	srv.post(request{}) // the eighth of this minute
	status, _ = srv.post(request{})
	require.Equal(t, http.StatusTooManyRequests, status, "the limit on requests holds")
}
