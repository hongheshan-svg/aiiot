package natsbus_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

func TestEmbeddedSuite(t *testing.T) {
	infratest.BusSuite(t, func(t *testing.T) bus.Bus { return openBus(t, embeddedConfig(t.TempDir())) })
}

func TestExternalSuite(t *testing.T) {
	url := externalURL(t)
	infratest.BusSuite(t, func(t *testing.T) bus.Bus { return openBus(t, natsConfig(url)) })
}

// The behaviour below is run against a server of the test and, when configured,
// an external one.
func onServers(t *testing.T, f func(t *testing.T, url string)) {
	t.Run("local", func(t *testing.T) { f(t, startTestServer(t).url()) })
	t.Run("external", func(t *testing.T) { f(t, externalURL(t)) })
}

func TestTwoNodes(t *testing.T) {
	onServers(t, func(t *testing.T, url string) {
		ctx := testContext(t)
		a, b := openBus(t, natsConfig(url)), openBus(t, natsConfig(url))

		t.Run("SubscribeIsImmediate", func(t *testing.T) {
			for range 200 {
				subject := "now." + rand.Text()
				got := make(chan string, 1)
				sub, err := b.Subscribe(subject, func(m *bus.Msg) { got <- string(m.Data) })
				require.NoError(t, err)
				require.NoError(t, a.Publish(ctx, subject, []byte("x")))
				require.Equal(t, "x", receive(t, got))
				require.NoError(t, sub.Unsubscribe())
			}
		})

		t.Run("QueueGroup", func(t *testing.T) {
			subject := "queue." + rand.Text()
			got := make(chan string, 200)
			var onA, onB atomic.Int32
			for node, count := range map[bus.Bus]*atomic.Int32{a: &onA, b: &onB} {
				_, err := node.Subscribe(subject, func(m *bus.Msg) { count.Add(1); got <- string(m.Data) }, bus.WithQueue("q"))
				require.NoError(t, err)
			}
			// b's subscription came after a's: make sure a's publishes see both.
			seen := map[string]bool{}
			for i := range 200 {
				require.NoError(t, a.Publish(ctx, subject, fmt.Append(nil, i)))
			}
			for range 200 {
				seen[receive(t, got)] = true
			}
			time.Sleep(100 * time.Millisecond)
			require.Len(t, seen, 200)
			require.Empty(t, got)
			require.Positive(t, onA.Load())
			require.Positive(t, onB.Load())
		})

		t.Run("SharedDurable", func(t *testing.T) {
			p := newStream(t, a)
			got := make(chan string, 200)
			var onA, onB atomic.Int32
			for node, count := range map[bus.Bus]*atomic.Int32{a: &onA, b: &onB} {
				_, err := node.Consume(ctx, p, "shared", func(_ context.Context, m *bus.Msg) error {
					count.Add(1)
					got <- string(m.Data)
					return nil
				})
				require.NoError(t, err)
			}
			seen := map[string]bool{}
			for i := range 100 {
				require.NoError(t, a.PublishDurable(ctx, p+".x", fmt.Append(nil, i)))
			}
			for range 100 {
				seen[receive(t, got)] = true
			}
			time.Sleep(200 * time.Millisecond)
			require.Len(t, seen, 100)
			require.Empty(t, got, "delivered once")
			require.Positive(t, onA.Load())
			require.Positive(t, onB.Load())
		})

		t.Run("Request", func(t *testing.T) {
			subject := "req." + rand.Text()
			_, err := a.Request(ctx, subject, nil)
			require.ErrorIs(t, err, bus.ErrNoResponders)
			_, err = b.Subscribe(subject, func(m *bus.Msg) {
				require.NoError(t, m.Respond([]byte("first")))
				require.NoError(t, m.Respond([]byte("second")))
			})
			require.NoError(t, err)
			reply, err := a.Request(ctx, subject, nil)
			require.NoError(t, err)
			require.Equal(t, "first", string(reply.Data))
			require.Nil(t, reply.Header)

			silent := "silent." + rand.Text()
			_, err = b.Subscribe(silent, func(*bus.Msg) {})
			require.NoError(t, err)
			cctx, cancel := context.WithCancel(ctx)
			time.AfterFunc(100*time.Millisecond, cancel)
			_, err = a.Request(cctx, silent, nil)
			require.ErrorIs(t, err, context.Canceled)
		})

		t.Run("ConcurrentEnsureStreamAndUpdate", func(t *testing.T) {
			name := "t_" + rand.Text()
			cfg := bus.StreamConfig{Name: name, Subjects: []string{name + ".a"}}
			var wg sync.WaitGroup
			errs := make(chan error, 20)
			for i := range 20 {
				wg.Go(func() { errs <- []bus.Bus{a, b}[i%2].EnsureStream(ctx, cfg) })
			}
			wg.Wait()
			for range 20 {
				require.NoError(t, <-errs)
			}
			require.ErrorIs(t, a.PublishDurable(ctx, name+".b", nil), bus.ErrNoStream)
			cfg.Subjects = []string{name + ".a", name + ".b"}
			cfg.MaxAge = time.Minute // below the default duplicate window
			require.NoError(t, b.EnsureStream(ctx, cfg))
			require.NoError(t, a.PublishDurable(ctx, name+".b", nil))
		})

		t.Run("NoStreamWithPlainSubscriber", func(t *testing.T) {
			// The subscriber suppresses the server's "no responders".
			subject := "nostream." + rand.Text()
			replied := make(chan error, 10)
			_, err := b.Subscribe(subject, func(m *bus.Msg) { replied <- m.Respond([]byte("x")) })
			require.NoError(t, err)
			start := time.Now()
			require.ErrorIs(t, a.PublishDurable(ctx, subject, nil), bus.ErrNoStream)
			require.Less(t, time.Since(start), 3*time.Second)
			require.ErrorIs(t, receive(t, replied), bus.ErrNoReply, "a durable publish is not a request")

			short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
			defer cancel()
			require.ErrorIs(t, a.PublishDurable(short, subject, nil), bus.ErrNoStream)
		})

		t.Run("RequestOnStreamSubject", func(t *testing.T) {
			p := newStream(t, a)
			_, err := a.Request(ctx, p+".x", nil)
			require.ErrorContains(t, err, "captures the subject")
		})

		t.Run("StatusHeader", func(t *testing.T) {
			p := newStream(t, a)
			want := map[string]string{"Status": "503", "Description": "d"}
			opts := []bus.PubOption{bus.WithHeader("Status", "503"), bus.WithHeader("Description", "d")}
			got := make(chan map[string]string, 10)
			_, err := b.Consume(ctx, p, "d", func(_ context.Context, m *bus.Msg) error { got <- m.Header; return nil })
			require.NoError(t, err)
			require.NoError(t, a.PublishDurable(ctx, p+".x", nil, opts...))
			require.Equal(t, want, receive(t, got))
			_, err = b.Subscribe(p+"_plain", func(m *bus.Msg) { got <- m.Header; _ = m.Respond(nil) })
			require.NoError(t, err)
			_, err = a.Request(ctx, p+"_plain", nil, opts...)
			require.NoError(t, err)
			require.Equal(t, want, receive(t, got))
		})

		t.Run("UnsubscribeLosesNothing", func(t *testing.T) {
			// With one delivery attempt, a message handed to a consumer that is
			// going away would be lost.
			p := newStream(t, a)
			got := make(chan string, 100)
			h := func(_ context.Context, m *bus.Msg) error { got <- string(m.Data); return nil }
			for i := range 20 {
				sub, err := a.Consume(ctx, p, "d", h, bus.WithMaxDeliver(1), bus.WithConcurrency(4))
				require.NoError(t, err)
				time.Sleep(20 * time.Millisecond) // pulls are waiting
				require.NoError(t, sub.Unsubscribe())
				time.Sleep(20 * time.Millisecond)
				require.NoError(t, b.PublishDurable(ctx, p+".x", fmt.Append(nil, i)))
				sub, err = b.Consume(ctx, p, "d", h, bus.WithMaxDeliver(1))
				require.NoError(t, err)
				require.Equal(t, strconv.Itoa(i), receive(t, got))
				require.NoError(t, sub.Unsubscribe())
			}
		})

		t.Run("FilterReplaced", func(t *testing.T) {
			p := newStream(t, a)
			got := make(chan string, 100)
			h := func(_ context.Context, m *bus.Msg) error { got <- m.Subject; return nil }
			sub, err := a.Consume(ctx, p, "d", h, bus.WithFilterSubject(p+".a"))
			require.NoError(t, err)
			require.NoError(t, a.PublishDurable(ctx, p+".a", nil))
			require.Equal(t, p+".a", receive(t, got))
			require.NoError(t, sub.Unsubscribe())
			_, err = b.Consume(ctx, p, "d", h, bus.WithFilterSubject(p+".b"))
			require.NoError(t, err)
			require.NoError(t, a.PublishDurable(ctx, p+".a", nil))
			require.NoError(t, a.PublishDurable(ctx, p+".b", nil))
			require.Equal(t, p+".b", receive(t, got))
		})

		t.Run("AckWaitRedeliversOnce", func(t *testing.T) {
			p := newStream(t, a)
			var calls atomic.Int32
			var mu sync.Mutex
			var times []time.Time
			_, err := a.Consume(ctx, p, "d", func(hctx context.Context, _ *bus.Msg) error {
				mu.Lock()
				times = append(times, time.Now())
				mu.Unlock()
				if calls.Add(1) == 1 {
					<-hctx.Done()
					return hctx.Err()
				}
				return nil
			}, bus.WithAckWait(time.Second), bus.WithConcurrency(3))
			require.NoError(t, err)
			require.NoError(t, a.PublishDurable(ctx, p+".x", nil))
			time.Sleep(3 * time.Second)
			require.EqualValues(t, 2, calls.Load())
			mu.Lock()
			defer mu.Unlock()
			gap := times[1].Sub(times[0])
			require.Greater(t, gap, time.Second, "after the ack wait")
			require.Less(t, gap, 2*time.Second)
		})

		t.Run("Backoff", func(t *testing.T) {
			p := newStream(t, a)
			at := make(chan time.Time, 10)
			_, err := a.Consume(ctx, p, "d", func(context.Context, *bus.Msg) error {
				at <- time.Now()
				return errors.New("failed")
			}, bus.WithMaxDeliver(4))
			require.NoError(t, err)
			require.NoError(t, a.PublishDurable(ctx, p+".x", nil))
			last := receive(t, at)
			for _, want := range []time.Duration{200, 400, 800} {
				next := receive(t, at)
				require.GreaterOrEqual(t, next.Sub(last), want*time.Millisecond-20*time.Millisecond)
				last = next
			}
			time.Sleep(2 * time.Second)
			require.Empty(t, at)
		})

		t.Run("CloseEndsDurableHandlers", func(t *testing.T) {
			node := openBus(t, natsConfig(url))
			p := newStream(t, node)
			started, ended := make(chan struct{}), make(chan error, 1)
			_, err := node.Consume(ctx, p, "d", func(hctx context.Context, _ *bus.Msg) error {
				close(started)
				<-hctx.Done()
				ended <- hctx.Err()
				return hctx.Err()
			})
			require.NoError(t, err)
			require.NoError(t, node.PublishDurable(ctx, p+".x", []byte("again")))
			receive(t, started)
			require.NoError(t, node.Close())
			require.ErrorIs(t, <-ended, context.Canceled)
			// Another node gets it without waiting for the ack wait.
			got := make(chan string, 1)
			_, err = a.Consume(ctx, p, "d", func(_ context.Context, m *bus.Msg) error { got <- string(m.Data); return nil })
			require.NoError(t, err)
			require.Equal(t, "again", receive(t, got))
		})
	})
}

// outage checks the behaviour while the server is down and after its return.
func outage(t *testing.T, url string, stop, start func()) {
	ctx := testContext(t)
	b := openBus(t, natsConfig(url))
	p := newStream(t, b)
	plain := make(chan string, 100)
	_, err := b.Subscribe(p+"_plain", func(m *bus.Msg) { plain <- string(m.Data) })
	require.NoError(t, err)
	durable := make(chan string, 100)
	_, err = b.Consume(ctx, p, "d", func(_ context.Context, m *bus.Msg) error { durable <- string(m.Data); return nil })
	require.NoError(t, err)
	require.NoError(t, b.PublishDurable(ctx, p+".x", []byte("before")))
	require.Equal(t, "before", receive(t, durable))

	stop()
	stopped := time.Now()
	require.Eventually(t, func() bool { return b.Ping(ctx) != nil }, 40*time.Second, 50*time.Millisecond)
	t.Logf("ping failed %v after the server stopped", time.Since(stopped).Round(time.Millisecond))
	// Until the client notices that the connection is dead, plain publishes are
	// accepted and can be lost.
	require.Eventually(t, func() bool { return b.Publish(ctx, p+"_probe", nil) != nil }, 40*time.Second, 50*time.Millisecond)
	t.Logf("publishing failed %v after the server stopped", time.Since(stopped).Round(time.Millisecond))

	short, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for name, op := range map[string]func() error{
		"Publish":        func() error { return b.Publish(short, p+"_plain", []byte("lost")) },
		"PublishDurable": func() error { return b.PublishDurable(short, p+".x", []byte("lost")) },
		"Request":        func() error { _, err := b.Request(short, p+"_plain", nil); return err },
		"Subscribe":      func() error { _, err := b.Subscribe(p+"_new", func(*bus.Msg) {}); return err },
		"EnsureStream": func() error {
			return b.EnsureStream(short, bus.StreamConfig{Name: p, Subjects: []string{p + ".>"}})
		},
	} {
		began := time.Now()
		err := op()
		require.Error(t, err, name)
		t.Logf("%s during the outage: after %v: %v", name, time.Since(began).Round(time.Millisecond), err)
	}

	time.Sleep(3 * time.Second) // long enough for the consumer to fail a few pulls
	start()
	began := time.Now()
	require.Eventually(t, func() bool { return b.Ping(ctx) == nil }, 30*time.Second, 20*time.Millisecond)
	t.Logf("reconnected %v after the server returned", time.Since(began).Round(time.Millisecond))

	require.NoError(t, b.Publish(ctx, p+"_plain", []byte("after")))
	require.Equal(t, "after", receive(t, plain), "the subscription is back and nothing was held")
	require.Eventually(t, func() bool { return b.PublishDurable(ctx, p+".x", []byte("after")) == nil }, 20*time.Second, 100*time.Millisecond)
	require.Equal(t, "after", receive(t, durable))
	t.Logf("consumer resumed %v after the server returned", time.Since(began).Round(time.Millisecond))
	time.Sleep(200 * time.Millisecond)
	require.Empty(t, plain)
	require.Empty(t, durable)
}

func TestServerRestart(t *testing.T) {
	s := startTestServer(t)
	outage(t, s.url(), s.stop, s.start)
}

// TestExternalServerRestart restarts the Docker container named by
// AIIOT_TEST_NATS_CONTAINER, which must be the server of AIIOT_TEST_NATS_URL
// and publish a fixed port.
func TestExternalServerRestart(t *testing.T) {
	url := externalURL(t)
	name := os.Getenv("AIIOT_TEST_NATS_CONTAINER")
	if name == "" {
		t.Skip("AIIOT_TEST_NATS_CONTAINER is not set")
	}
	docker := func(args ...string) func() {
		return func() {
			out, err := exec.Command("docker", append(args, name)...).CombinedOutput()
			require.NoError(t, err, string(out))
		}
	}
	t.Run("stop", func(t *testing.T) { outage(t, url, docker("stop"), docker("start")) })
	// A frozen server closes nothing: only the client's pings can notice.
	t.Run("freeze", func(t *testing.T) { outage(t, url, docker("pause"), docker("unpause")) })
}

func TestConsumerRestoredAfterDataLoss(t *testing.T) {
	s := startTestServer(t)
	ctx := testContext(t)
	b := openBus(t, natsConfig(s.url()))
	p := newStream(t, b)
	got := make(chan string, 10)
	_, err := b.Consume(ctx, p, "d", func(_ context.Context, m *bus.Msg) error { got <- string(m.Data); return nil })
	require.NoError(t, err)

	s.stop()
	s.opts.StoreDir = t.TempDir()
	s.start()
	require.Eventually(t, func() bool {
		return b.EnsureStream(ctx, bus.StreamConfig{Name: p, Subjects: []string{p + ".>"}}) == nil
	}, 20*time.Second, 100*time.Millisecond)
	require.NoError(t, b.PublishDurable(ctx, p+".x", []byte("new")))
	require.Equal(t, "new", receive(t, got))
}

func TestEmbeddedReopen(t *testing.T) {
	ctx := testContext(t)
	dir := t.TempDir()
	got := make(chan string, 100)
	h := func(_ context.Context, m *bus.Msg) error { got <- string(m.Data); return nil }

	b := openBus(t, embeddedConfig(dir))
	require.NoError(t, b.EnsureStream(ctx, bus.StreamConfig{Name: "s", Subjects: []string{"s.>"}}))
	sub, err := b.Consume(ctx, "s", "d", h)
	require.NoError(t, err)
	for i := range 20 {
		require.NoError(t, b.PublishDurable(ctx, "s.x", fmt.Append(nil, i), bus.WithMsgID(strconv.Itoa(i))))
	}
	for i := range 20 {
		require.Equal(t, strconv.Itoa(i), receive(t, got))
	}
	require.NoError(t, sub.Unsubscribe())
	require.NoError(t, b.PublishDurable(ctx, "s.x", []byte("unconsumed")))
	require.NoError(t, b.Close()) // right after the last acknowledgement

	b = openBus(t, embeddedConfig(dir))
	require.NoError(t, b.PublishDurable(ctx, "s.x", []byte("dup"), bus.WithMsgID("19")))
	require.NoError(t, b.PublishDurable(ctx, "s.x", []byte("new")))
	_, err = b.Consume(ctx, "s", "d", h)
	require.NoError(t, err)
	require.Equal(t, "unconsumed", receive(t, got))
	require.Equal(t, "new", receive(t, got))
}

func TestCloseLeaksNothing(t *testing.T) {
	s := startTestServer(t)
	// A goroutine is ours to clean up when its stack names one of these. The
	// embedded server must be gone too; the test's own server stays.
	driverCode := []string{"github.com/nats-io/nats.go", "/bus/natsbus."}
	for name, c := range map[string]struct {
		open  func() bus.Bus
		marks []string
	}{
		"embedded": {func() bus.Bus { return openBus(t, embeddedConfig(t.TempDir())) },
			append([]string{"github.com/nats-io/nats-server"}, driverCode...)},
		"nats": {func() bus.Bus { return openBus(t, natsConfig(s.url())) }, driverCode},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testContext(t)
			if name == "embedded" {
				s.stop() // so that every server goroutine is the embedded one's
				defer s.start()
			}
			for range 3 {
				b := c.open()
				p := newStream(t, b)
				_, err := b.Subscribe(p+"_plain", func(m *bus.Msg) { _ = m.Respond(nil) })
				require.NoError(t, err)
				_, err = b.Request(ctx, p+"_plain", nil)
				require.NoError(t, err)
				done := make(chan struct{}, 10)
				_, err = b.Consume(ctx, p, "d", func(context.Context, *bus.Msg) error { done <- struct{}{}; return nil }, bus.WithConcurrency(4))
				require.NoError(t, err)
				require.NoError(t, b.PublishDurable(ctx, p+".x", nil))
				receive(t, done)
				require.NoError(t, b.Close())
			}
			var left []string
			require.Eventually(t, func() bool {
				left = goroutinesNaming(c.marks)
				return len(left) == 0
			}, 10*time.Second, 50*time.Millisecond)
			require.Empty(t, left)
			if name == "nats" {
				require.Eventually(t, func() bool { return s.ns.NumClients() == 0 }, 5*time.Second, 10*time.Millisecond)
			}
		})
	}
}

// goroutinesNaming returns the stacks of other goroutines, test functions
// aside, that contain one of the marks.
func goroutinesNaming(marks []string) []string {
	buf := make([]byte, 4<<20)
	var out []string
	for _, g := range strings.Split(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
		if strings.Contains(g, "testing.tRunner") {
			continue
		}
		if slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(g, m) }) {
			out = append(out, g)
		}
	}
	return out
}
