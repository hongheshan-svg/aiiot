package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type journal struct {
	mu     sync.Mutex
	events []string
}

func (j *journal) add(e string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.events = append(j.events, e)
}

type fake struct {
	name     string
	j        *journal
	startErr error
	stopErr  error
	onStart  func(ctx context.Context) error
	hang     bool
	failed   chan error
}

func (f *fake) Name() string { return f.name }
func (f *fake) Start(ctx context.Context) error {
	f.j.add("start " + f.name)
	if f.onStart != nil {
		return f.onStart(ctx)
	}
	return f.startErr
}
func (f *fake) Stop(context.Context) error {
	f.j.add("stop " + f.name)
	if f.hang {
		select {}
	}
	return f.stopErr
}
func (f *fake) Failed() <-chan error { return f.failed }

func newTestApp(timeout time.Duration, cs ...Component) *App {
	return New(slog.New(slog.DiscardHandler), timeout, cs...)
}

var fullCycle = []string{"start a", "start b", "start c", "stop c", "stop b", "stop a"}

func TestRunStopsInReverse(t *testing.T) {
	for name, trigger := range map[string]func(cancel context.CancelFunc){
		"context": func(cancel context.CancelFunc) { cancel() },
		"SIGTERM": func(context.CancelFunc) { _ = syscall.Kill(syscall.Getpid(), syscall.SIGTERM) },
		"SIGINT":  func(context.CancelFunc) { _ = syscall.Kill(syscall.Getpid(), syscall.SIGINT) },
	} {
		t.Run(name, func(t *testing.T) {
			j := &journal{}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			last := &fake{name: "c", j: j, onStart: func(context.Context) error { trigger(cancel); return nil }}
			err := newTestApp(time.Second, &fake{name: "a", j: j}, &fake{name: "b", j: j}, last).Run(ctx)
			require.NoError(t, err)
			require.Equal(t, fullCycle, j.events)
		})
	}
}

func TestStartFailureRollsBack(t *testing.T) {
	j := &journal{}
	boom, stopErr := errors.New("boom"), errors.New("stop failed")
	err := newTestApp(time.Second,
		&fake{name: "a", j: j},
		&fake{name: "b", j: j, stopErr: stopErr},
		&fake{name: "c", j: j, startErr: boom},
		&fake{name: "d", j: j},
	).Run(context.Background())
	require.ErrorIs(t, err, boom)
	require.ErrorIs(t, err, stopErr)
	require.ErrorContains(t, err, "start c")
	require.Equal(t, []string{"start a", "start b", "start c", "stop b", "stop a"}, j.events)
}

func TestRuntimeFailureStopsAll(t *testing.T) {
	j := &journal{}
	boom := errors.New("boom")
	failed := make(chan error, 1)
	failed <- boom
	err := newTestApp(time.Second, &fake{name: "a", j: j}, &fake{name: "b", j: j, failed: failed}, &fake{name: "c", j: j}).
		Run(context.Background())
	require.ErrorIs(t, err, boom)
	require.ErrorContains(t, err, "component b failed")
	require.Equal(t, fullCycle, j.events)
}

func TestShutdownDuringStartIsClean(t *testing.T) {
	j := &journal{}
	ctx, cancel := context.WithCancel(context.Background())
	slow := &fake{name: "b", j: j, onStart: func(ctx context.Context) error {
		cancel()
		<-ctx.Done()
		return ctx.Err()
	}}
	require.NoError(t, newTestApp(time.Second, &fake{name: "a", j: j}, slow, &fake{name: "c", j: j}).Run(ctx))
	require.Equal(t, []string{"start a", "start b", "stop a"}, j.events)
}

func TestShutdownTimeout(t *testing.T) {
	j := &journal{}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	err := newTestApp(50*time.Millisecond, &fake{name: "a", j: j, hang: true}).Run(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.ErrorContains(t, err, "stop a")
}

func TestRoleRegistry(t *testing.T) {
	build := func(r RoleRegistry, roles ...string) ([]string, error) {
		cs, err := r.Build(roles, Host{})
		var names []string
		for _, c := range cs {
			names = append(names, c.Name())
		}
		return names, err
	}
	r := RoleRegistry{}
	for _, name := range []string{"worker", "api", "gateway"} {
		r[name] = func(Host) (Component, error) { return &fake{name: name}, nil }
	}
	names, err := build(r, "all")
	require.NoError(t, err)
	require.Equal(t, []string{"gateway", "api", "worker"}, names)
	names, err = build(r, "worker", "gateway")
	require.NoError(t, err)
	require.Equal(t, []string{"gateway", "worker"}, names)
	_, err = build(r, "chef")
	require.ErrorContains(t, err, "chef")

	boom := errors.New("boom")
	r["api"] = func(Host) (Component, error) { return nil, boom }
	_, err = build(r, "all")
	require.ErrorIs(t, err, boom)
	delete(r, "api")
	_, err = build(r, "all")
	require.ErrorContains(t, err, "not registered")
}
