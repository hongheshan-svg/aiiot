package firmware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// reporting is a connection over which the device says that the download failed
// while the last of it is still on its way out.
type reporting struct {
	*httptest.ResponseRecorder
	report func()
}

func (r *reporting) WriteHeader(code int) {
	r.report()
	r.ResponseRecorder.WriteHeader(code)
}

// The server may still be sending when a device has given up on what it got.
// The end of the request must not undo the failure it reported: a record set
// back to downloading has no time of its offer, so nothing would ever look at
// it again.
func TestDownloadEndingAfterTheFailureWasReported(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		e.campaign(f)
		d := e.device("d1", "1.0.0")
		o := e.checkIn(d, "1.0.0")
		require.NotNil(t, o)

		w := &reporting{ResponseRecorder: httptest.NewRecorder(), report: func() {
			require.NoError(t, e.s.Report(e.ctx, d.ID, core.OTAStatus{Version: "1.1.0", State: core.OTAFailed}))
		}}
		e.s.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, o.URL("http://node.test"), nil))
		_, err := io.Copy(io.Discard, w.Body)
		require.NoError(t, err)
		require.Equal(t, otarecord.StatusPending, e.record(d, f).Status)
	})
}
