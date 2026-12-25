package downlink

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// What goes into a request arrives whole at the node that holds the device, and
// what that node answers arrives whole at the caller.
func TestRequestAndReplyCarryMessages(t *testing.T) {
	b := infratest.NewBus()
	c := NewClient(b)
	tenant, d := uuid.New(), uuid.New()
	ctx := tenancy.WithTenant(t.Context(), tenant)
	got := make(chan core.Message, 1)
	reply := core.ServiceReply{ID: "r", Sub: "3", Result: json.RawMessage(`{"ok":true}`)}
	sub, err := b.Subscribe(Subject(tenant, d), func(m *bus.Msg) {
		var req Request
		require.NoError(t, json.Unmarshal(m.Data, &req))
		msg, err := core.Unmarshal(req.Message)
		require.NoError(t, err)
		got <- msg
		var resp Response
		if req.Op == OpCall {
			resp.Reply = &reply
		}
		data, err := json.Marshal(resp)
		require.NoError(t, err)
		require.NoError(t, m.Respond(data))
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Unsubscribe() })

	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, m := range []core.Message{
		core.PropertyReport{Sub: "3", At: at, Backfill: true, Quality: map[string]core.Quality{"v": core.QualityBad}},
		core.Event{Sub: "3", ID: "alarm"},
		core.ServiceCall{Sub: "3", Service: "write"},
		core.ServiceReply{ID: "1", Sub: "3"},
		core.MediaOpen{Direction: core.Down, Track: core.TrackVideo},
		core.MediaClose{Direction: core.Down, Track: core.TrackVideo},
		core.Attachment{ID: "a", Kind: core.AttachmentFile, MIMEType: "text/plain", BlobKey: "k", Size: 1},
	} {
		require.NoError(t, c.Send(ctx, d, m))
		require.Equal(t, m, <-got)
	}

	call := core.ServiceCall{Sub: "3", Service: "read", Arguments: json.RawMessage(`{"register":1}`)}
	r, err := c.Call(ctx, d, call)
	require.NoError(t, err)
	require.Equal(t, call, <-got)
	require.Equal(t, reply, r)
}
