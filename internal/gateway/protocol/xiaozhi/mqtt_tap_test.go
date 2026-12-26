package xiaozhi_test

import (
	"log/slog"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/sim"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// The live message stream of a toy on MQTT and UDP.
func TestMQTTMessageStream(t *testing.T) {
	s := newMQTTServer(t, options{})
	d, settings := s.toy(simOptions{scenario: sim.Scenario{Turns: 1}})
	row := s.device(identity(t, 1).MAC)

	stream, err := tap.Open(t.Context(), s.bus, slog.New(slog.DiscardHandler),
		tap.Target{Tenant: s.product.TenantID, Device: row.ID, Content: true})
	require.NoError(t, err)
	t.Cleanup(stream.Close)
	require.Eventually(t, func() bool { return s.hub.Watched(s.product.TenantID, row.ID) != nil }, wait, time.Millisecond)

	var seen strings.Builder
	await := func(wants ...string) {
		t.Helper()
		deadline := time.After(wait)
		for {
			missing := ""
			for _, want := range wants {
				if !strings.Contains(seen.String(), want) {
					missing = want
				}
			}
			if missing == "" {
				return
			}
			select {
			case <-stream.Ready():
			case <-deadline:
				t.Fatalf("%s is not in the stream:\n%s", missing, seen.String())
			}
			entries, _ := stream.Take()
			for _, e := range entries {
				seen.Write(e.JSON(true))
				seen.WriteByte('\n')
			}
		}
	}

	ctx := ctxFor(t)
	_, err = d.CheckIn(ctx)
	require.NoError(t, err)
	require.NoError(t, d.Run(ctx).Err)
	d.Disconnect()
	await(`"name":"check-in answer"`, `"transport":"mqtt","kind":"connect"`, `"name":"hello"`, `"udp":{`,
		`"transport":"udp","kind":"audio"`, `"direction":"up"`, `"direction":"down"`,
		`"transport":"mqtt","kind":"disconnect"`)

	s.store.Client(s.ctx).Device.Update().Where(entdevice.ID(row.ID)).SetStatus(entdevice.StatusDisabled).ExecX(s.ctx)
	require.Error(t, d.ConnectBroker(ctx))
	await(`"name":"connection refused"`)

	got := seen.String()
	for _, secret := range []string{settings.String("password"), settings.String("publish_topic")} {
		require.NotEmpty(t, secret)
		require.NotContains(t, got, secret)
	}
	// The key and the nonce of the audio are 32 hexadecimal digits.
	require.NotRegexp(t, regexp.MustCompile(`\b[0-9a-fA-F]{32}\b`), got)
}
