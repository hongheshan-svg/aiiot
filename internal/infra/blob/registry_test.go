package blob_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

var want = infratest.NewBlob("http://x")

func factory(context.Context, config.Blob, blob.Env) (blob.Store, error) {
	return want, nil
}

// The registry is global, so register once even under -count.
func init() { blob.Register("test", factory) }

func TestRegistry(t *testing.T) {
	require.Panics(t, func() { blob.Register("test", factory) })

	got, err := blob.Open(context.Background(), config.Blob{Driver: "test"}, blob.Env{})
	require.NoError(t, err)
	require.Same(t, want, got)

	_, err = blob.Open(context.Background(), config.Blob{Driver: "nope"}, blob.Env{})
	require.EqualError(t, err, `blob: unknown driver "nope" (registered: test)`)
}
