package telemetry

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/schema"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// A change that was not applied is forgotten for good once the property is
// reported again, so that it does not come back with the value of that time.
func TestAReportEndsAFailedChange(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		rules := NewRuleCache(s, 0)
		w.send(rules, report(0, "count", `1`, "mode", `"a"`, "label", `"x"`))
		shadow := w.store.Client(w.ctx).DeviceShadow.Query().Where(deviceshadow.DeviceID(w.device.ID)).OnlyX(w.ctx)
		at := base.Add(time.Minute)
		shadow.Update().SetFailed(map[string]schema.FailedChange{
			"count": {Code: "timeout", At: at, Was: json.RawMessage(`1`)},
			"mode":  {Code: "timeout", At: at, Was: json.RawMessage(`"a"`)},
			"on":    {Code: "timeout", At: at},
		}).ExecX(w.ctx)
		failed := func() []string {
			out := []string{}
			for id := range w.store.Client(w.ctx).DeviceShadow.GetX(w.ctx, shadow.ID).Failed {
				out = append(out, id)
			}
			return out
		}

		// What the device had reported before the failure says nothing new.
		w.send(rules, report(time.Second, "count", `1`, "mode", `"a"`))
		require.ElementsMatch(t, []string{"count", "mode", "on"}, failed())
		// The same value, later.
		w.send(rules, report(2*time.Minute, "count", `1`))
		require.ElementsMatch(t, []string{"mode", "on"}, failed())
		// Another value, even with a time before the failure.
		w.send(rules, report(2*time.Second, "mode", `"b"`))
		require.ElementsMatch(t, []string{"on"}, failed())
		w.send(rules, report(3*time.Second, "on", `true`))
		require.Empty(t, failed())
	})
}
