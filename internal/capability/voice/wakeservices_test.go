package voice_test

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/wakecheck"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

// heardBy counts the samples each of the test's recognisers was given.
var heardBy = map[string]*atomic.Int64{"wake_platform": {}, "wake_own": {}}

var registerWakeASR = sync.OnceFunc(func() {
	for name, heard := range heardBy {
		asr.Register(name, "The company of "+name, func(context.Context, provider.Config, driver.Env) (asr.Provider, error) {
			return countingASR{heard}, nil
		})
	}
})

type countingASR struct{ heard *atomic.Int64 }

func (a countingASR) Open(context.Context, asr.Options) (asr.Session, error) {
	return &countingSession{heard: a.heard, finished: make(chan struct{})}, nil
}

type countingSession struct {
	heard    *atomic.Int64
	finished chan struct{}
	done     bool
}

func (s *countingSession) Write(pcm []int16) error { s.heard.Add(int64(len(pcm))); return nil }
func (s *countingSession) Finish() error           { close(s.finished); return nil }
func (s *countingSession) Usage() asr.Usage        { return asr.Usage{Audio: 1e9} }
func (s *countingSession) Close() error            { return nil }
func (s *countingSession) Recv() (asr.Event, error) {
	<-s.finished
	if s.done {
		return asr.Event{}, io.EOF
	}
	s.done = true
	return asr.Event{Type: asr.Final, Text: "Momo"}, nil
}

type wakeSession struct {
	capability.Session
	ref core.DeviceRef
}

func (s wakeSession) Device() core.DeviceRef { return s.ref }
func (s wakeSession) Language() string       { return "en-US" }

func TestSecondCheckFollowsTheSetUpInForce(t *testing.T) {
	registerWakeASR()
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		for _, n := range heardBy {
			n.Store(0)
		}
		w := newWorld(t, s)
		inf := w.infra(nil)
		devices := device.New(s, infratest.NewKV(), devicetest.Options())
		wakes := wakeword.New(s, inf.Blob, w.sealer, devices, inf.Log, wakeword.Options{CheckConsentVersion: "check-1"})
		speech := voice.SpeechProvider(inf)
		deps := voice.Deps{Settings: voice.NewSettings(inf), Wake: wakes, WakeChecker: wakecheck.Recognized{}}

		user := w.c.EndUser.Create().SetEmail("parent@example.com").SaveX(w.ctx).ID
		w.c.DeviceBinding.Create().SetDeviceID(w.ref.DeviceID).SetUserID(user).SetRole(devicebinding.RoleOwner).ExecX(w.ctx)
		nothing := func(context.Context) error { return nil }
		require.NoError(t, wakes.SetSettings(w.ctx, w.ref.ProductID,
			wakeword.ProductSettings{Sensitivity: wakeword.Medium, SecondCheck: true}, nothing))
		// agree has the parent agree to whoever they are told gets the audio.
		agree := func(want string) {
			id, name, err := speech(w.ctx, w.ref.DeviceID)
			require.NoError(t, err)
			require.Equal(t, want, id)
			require.Equal(t, "The company of "+want, name)
			_, err = wakes.GrantCheck(w.ctx, user, w.ref.DeviceID, "check-1", id, id, nothing)
			require.NoError(t, err)
		}
		check := func() (wakeword.Counts, []voice.Usage) {
			return voice.CheckWake(w.ctx, deps, wakeSession{ref: w.ref}, "Momo", make([]int16, 1600))
		}

		root := tenancy.Bypass(t.Context(), tenancy.PlatformAdmin)
		s.Client(root).Tenant.UpdateOneID(w.ref.TenantID).SetPlatformServices(true).ExecX(root)
		id := store.NewID()
		sealed, err := credential.SealFor(w.sealer, uuid.Nil, id, "")
		require.NoError(t, err)
		s.Client(root).ProviderCredential.Create().SetID(id).SetKind(providercredential.KindAsr).
			SetProvider("wake_platform").SetName("shared").SetSecret(sealed).SaveX(root)

		agree("wake_platform")
		n, used := check()
		require.Equal(t, wakeword.Counts{CheckAccepted: 1}, n)
		require.EqualValues(t, 1600, heardBy["wake_platform"].Load())
		require.Len(t, used, 1)
		require.True(t, used[0].Platform, "the platform's account was used")

		// The tenant sets up its own: what was agreed to no longer holds.
		own := store.NewID()
		sealed, err = credential.Seal(w.sealer, w.ref.TenantID, own, "")
		require.NoError(t, err)
		w.c.ProviderCredential.Create().SetID(own).SetKind(providercredential.KindAsr).
			SetProvider("wake_own").SetName("ours").SetSecret(sealed).SaveX(w.ctx)

		n, used = check()
		require.Zero(t, n)
		require.Empty(t, used)
		require.EqualValues(t, 0, heardBy["wake_own"].Load(), "nothing is sent to the new one")
		require.EqualValues(t, 1600, heardBy["wake_platform"].Load(), "and nothing more to the old one")

		agree("wake_own")
		n, used = check()
		require.Equal(t, wakeword.Counts{CheckAccepted: 1}, n)
		require.EqualValues(t, 1600, heardBy["wake_own"].Load())
		require.Len(t, used, 1)
		require.False(t, used[0].Platform)
	})
}
