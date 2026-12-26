package push

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The app re-registers at every start; a phone that has the alarm must not get
// it again when the other one is retried.
func TestOpeningTheAppSendsNothingAgain(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.phone(w.owner, "second-token", "en")
	w.out.next["second-token"] = []channel.Result{{Status: channel.Retry}}
	w.raise(w.device, "a", alarm.SeverityCritical)
	require.Equal(t, []string{"owner-token"}, tokens(w.soon()))
	w.phone(w.owner, "owner-token", "zh-CN") // the app is opened
	require.Equal(t, []string{"second-token"}, tokens(w.pass(time.Minute)))
}

// The app is opened with a refreshed token just as the push is being sent.
func TestATokenRefreshedDuringASendIsTried(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	a := w.raise(w.device, "a", alarm.SeverityWarning)
	now, done := w.svc.now, false
	w.svc.now = func() time.Time {
		pc, _, _, _ := runtime.Caller(2)
		if !done && strings.HasSuffix(runtime.FuncForPC(pc).Name(), "renew") {
			done = true
			_, err := w.svc.Register(w.ctx, w.owner.ID, w.session(w.owner), Phone{InstallationID: "install-owner-token",
				Platform: "android", Channel: "fcm", Token: "new-token", Locale: "en", Timezone: "Asia/Shanghai"})
			require.NoError(t, err)
		}
		return now()
	}
	got := w.soon()
	got = append(got, w.pass(time.Hour)...)
	require.True(t, done)
	require.Contains(t, tokens(got), "new-token", "lost: %+v", w.counts(a))
}

// A worker that is stopped while one phone hangs must remember the other.
func TestAStoppedWorkerRemembersWhatItSent(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.phone(w.owner, "second-token", "en")
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan struct{})
	w.svc.senders = func(context.Context, string) (channel.Sender, error) { return stall{w.out, first, cancel}, nil }
	w.raise(w.device, "a", alarm.SeverityCritical)
	_ = w.svc.Dispatch(ctx)
	w.now = w.now.Add(w.svc.cfg.MergeWindow)
	_ = w.svc.Dispatch(ctx)
	require.Equal(t, []string{"owner-token"}, tokens(w.out.take()))
	w.svc.senders = func(context.Context, string) (channel.Sender, error) { return w.out, nil }
	require.Equal(t, []string{"second-token"}, tokens(w.pass(3*time.Minute)), "after the restart")
}

type stall struct {
	channel.Sender
	first  chan struct{}
	cancel context.CancelFunc
}

func (s stall) Send(ctx context.Context, m channel.Message) channel.Result {
	if m.Token == "owner-token" {
		defer close(s.first)
		return s.Sender.Send(ctx, m)
	}
	<-s.first
	s.cancel()
	return channel.Result{Status: channel.Retry}
}
