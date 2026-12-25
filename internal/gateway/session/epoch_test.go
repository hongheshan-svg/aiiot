package session_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// noEpoch is an adapter that forgets to report the credential epoch.
type noEpoch struct{ *gatewaytest.Adapter }

func (a noEpoch) Authenticate(ctx context.Context, h transport.Handshake) (core.DeviceRef, error) {
	ref, err := a.Adapter.Authenticate(ctx, h)
	ref.Epoch = core.CredentialEpoch{}
	return ref, err
}

func TestCredentialEpoch(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		n := w.node(limits(), echo("first"))

		old := n.token(w.device)
		first, _, err := gatewaytest.Dial(w.tctx(), n.url, old)
		require.NoError(t, err)
		require.NoError(t, first.WS.CloseNow())

		h := transport.Handshake{Header: http.Header{"Authorization": {"Bearer " + old}}}
		_, err = n.runtime.Acceptor(noEpoch{n.adapter}).Admit(w.tctx(), h)
		require.ErrorIs(t, err, transport.ErrUnauthenticated)

		raised := w.device.Update().AddCredentialEpoch(1).SaveX(w.ctx)
		_, status, err := gatewaytest.Dial(w.tctx(), n.url, old)
		require.Error(t, err)
		require.Equal(t, http.StatusUnauthorized, status)

		second, _, err := gatewaytest.Dial(w.tctx(), n.url, n.token(raised))
		require.NoError(t, err)
		require.NoError(t, second.WS.CloseNow())
	})
}
