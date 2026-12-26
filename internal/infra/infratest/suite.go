package infratest

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

// The suites use random names, so they can run against shared servers.

const suiteTimeout = 15 * time.Second

func suiteContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), suiteTimeout)
	t.Cleanup(cancel)
	return ctx
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(suiteTimeout):
		require.FailNow(t, "timed out waiting for a message")
		panic("unreachable")
	}
}

// KVSuite checks a kv driver against the kv.Store contract. open is called
// once per subtest and must register its own cleanup.
func KVSuite(t *testing.T, open func(t *testing.T) kv.Store) {
	const short = 150 * time.Millisecond
	run := func(name string, f func(t *testing.T, ctx context.Context, s kv.Store, key string)) {
		t.Run(name, func(t *testing.T) { f(t, suiteContext(t), open(t), "suite:"+rand.Text()) })
	}
	gone := func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		t.Helper()
		require.Eventually(t, func() bool {
			_, err := s.Get(ctx, key)
			return errors.Is(err, kv.ErrNotFound)
		}, 5*time.Second, 10*time.Millisecond)
	}

	run("GetSetDelete", func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		_, err := s.Get(ctx, key)
		require.ErrorIs(t, err, kv.ErrNotFound)
		val := []byte{0, 1, 0xff}
		require.NoError(t, s.Set(ctx, key, val, 0))
		val[0] = 9 // the store must have copied it
		got, err := s.Get(ctx, key)
		require.NoError(t, err)
		require.Equal(t, []byte{0, 1, 0xff}, got)
		require.NoError(t, s.Set(ctx, key, nil, 0))
		got, err = s.Get(ctx, key)
		require.NoError(t, err)
		require.Empty(t, got)
		require.NoError(t, s.Delete(ctx, key, key+":missing"))
		require.NoError(t, s.Delete(ctx))
		_, err = s.Get(ctx, key)
		require.ErrorIs(t, err, kv.ErrNotFound)
	})
	run("TTL", func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		require.NoError(t, s.Set(ctx, key, []byte("v"), short))
		gone(t, ctx, s, key)
		require.NoError(t, s.Set(ctx, key, []byte("v"), short))
		require.NoError(t, s.Set(ctx, key, []byte("v"), 0)) // clears the TTL
		time.Sleep(2 * short)
		_, err := s.Get(ctx, key)
		require.NoError(t, err)
		require.ErrorIs(t, s.Set(ctx, key, nil, -1), kv.ErrInvalidTTL)
		require.NoError(t, s.Set(ctx, key, []byte("v"), 1)) // 1ns rounds up, not to "forever"
		gone(t, ctx, s, key)
	})
	run("SetNX", func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		ok, err := s.SetNX(ctx, key, []byte("a"), short)
		require.NoError(t, err)
		require.True(t, ok)
		ok, err = s.SetNX(ctx, key, []byte("b"), 0)
		require.NoError(t, err)
		require.False(t, ok)
		gone(t, ctx, s, key)
		ok, err = s.SetNX(ctx, key, []byte("b"), 0)
		require.NoError(t, err)
		require.True(t, ok)
	})
	run("Expire", func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		ok, err := s.Expire(ctx, key, time.Second)
		require.NoError(t, err)
		require.False(t, ok)
		require.NoError(t, s.Set(ctx, key, []byte("v"), short))
		for range 2 { // the second call finds no TTL left to remove
			ok, err = s.Expire(ctx, key, 0)
			require.NoError(t, err)
			require.True(t, ok)
		}
		time.Sleep(2 * short)
		ok, err = s.Expire(ctx, key, short)
		require.NoError(t, err)
		require.True(t, ok)
		gone(t, ctx, s, key)
	})
	run("Incr", func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		n, err := s.Incr(ctx, key, 5, short)
		require.NoError(t, err)
		require.EqualValues(t, 5, n)
		n, err = s.Incr(ctx, key, -7, time.Hour) // must not extend the TTL
		require.NoError(t, err)
		require.EqualValues(t, -2, n)
		got, err := s.Get(ctx, key)
		require.NoError(t, err)
		require.Equal(t, "-2", string(got))
		gone(t, ctx, s, key)
		require.NoError(t, s.Set(ctx, key, []byte("x"), 0))
		_, err = s.Incr(ctx, key, 1, 0)
		require.ErrorIs(t, err, kv.ErrNotInteger)
	})
	run("CompareAndDelete", func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		ok, err := s.CompareAndDelete(ctx, key, nil)
		require.NoError(t, err)
		require.False(t, ok)
		require.NoError(t, s.Set(ctx, key, []byte("a"), 0))
		ok, err = s.CompareAndDelete(ctx, key, []byte("b"))
		require.NoError(t, err)
		require.False(t, ok)
		ok, err = s.CompareAndDelete(ctx, key, []byte("a"))
		require.NoError(t, err)
		require.True(t, ok)
	})
	run("CompareAndExpire", func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		ok, err := s.CompareAndExpire(ctx, key, nil, time.Second)
		require.NoError(t, err)
		require.False(t, ok)
		require.NoError(t, s.Set(ctx, key, []byte("a"), short))
		ok, err = s.CompareAndExpire(ctx, key, []byte("b"), time.Hour) // must not extend
		require.NoError(t, err)
		require.False(t, ok)
		gone(t, ctx, s, key)
		require.NoError(t, s.Set(ctx, key, []byte("a"), short))
		ok, err = s.CompareAndExpire(ctx, key, []byte("a"), time.Hour)
		require.NoError(t, err)
		require.True(t, ok)
		time.Sleep(2 * short)
		got, err := s.Get(ctx, key)
		require.NoError(t, err)
		require.Equal(t, "a", string(got))
		for _, ttl := range []time.Duration{0, -1} {
			_, err = s.CompareAndExpire(ctx, key, []byte("a"), ttl)
			require.ErrorIs(t, err, kv.ErrInvalidTTL)
		}
		ok, err = s.CompareAndExpire(ctx, key, []byte("a"), 1) // rounds up to 1ms
		require.NoError(t, err)
		require.True(t, ok)
		gone(t, ctx, s, key)
	})
	run("Lock", func(t *testing.T, ctx context.Context, s kv.Store, key string) {
		lock, err := kv.Lock(ctx, s, key, short)
		require.NoError(t, err)
		require.NoError(t, lock.Refresh(ctx, time.Hour))
		time.Sleep(2 * short)
		_, err = kv.Lock(ctx, s, key, time.Hour)
		require.ErrorIs(t, err, kv.ErrLocked)
		require.NoError(t, lock.Refresh(ctx, short))
		gone(t, ctx, s, key)
		require.ErrorIs(t, lock.Refresh(ctx, time.Hour), kv.ErrLockLost)
		next, err := kv.Lock(ctx, s, key, time.Hour)
		require.NoError(t, err)
		require.ErrorIs(t, lock.Unlock(ctx), kv.ErrLockLost)
		require.NoError(t, next.Unlock(ctx))
	})
	run("Ping", func(t *testing.T, ctx context.Context, s kv.Store, _ string) { require.NoError(t, s.Ping(ctx)) })
}

// BlobSuite checks a blob driver against the blob.Store contract, except for
// fetching signed URLs, which needs a server.
func BlobSuite(t *testing.T, open func(t *testing.T) blob.Store) {
	run := func(name string, f func(t *testing.T, ctx context.Context, s blob.Store, key string)) {
		t.Run(name, func(t *testing.T) { f(t, suiteContext(t), open(t), "suite/"+rand.Text()+"/a b.bin") })
	}
	read := func(t *testing.T, ctx context.Context, s blob.Store, key string) (string, blob.ObjectInfo) {
		t.Helper()
		rc, info, err := s.Get(ctx, key)
		require.NoError(t, err)
		defer func() { require.NoError(t, rc.Close()) }()
		b, err := io.ReadAll(rc)
		require.NoError(t, err)
		return string(b), info
	}

	run("RoundTrip", func(t *testing.T, ctx context.Context, s blob.Store, key string) {
		put, err := s.Put(ctx, key, strings.NewReader("hello"), 5, blob.PutOptions{ContentType: "text/plain"})
		require.NoError(t, err)
		body, got := read(t, ctx, s, key)
		require.Equal(t, "hello", body)
		stat, err := s.Stat(ctx, key)
		require.NoError(t, err)
		for _, info := range []blob.ObjectInfo{put, got, stat} {
			require.Equal(t, key, info.Key)
			require.EqualValues(t, 5, info.Size)
			require.Equal(t, put.ETag, info.ETag)
		}
		require.Equal(t, "text/plain", got.ContentType)
		require.Equal(t, "text/plain", stat.ContentType)
		require.WithinDuration(t, time.Now(), stat.ModTime, 5*time.Minute)

		again, err := s.Put(ctx, key, strings.NewReader("other!"), -1, blob.PutOptions{})
		require.NoError(t, err)
		require.NotEqual(t, put.ETag, again.ETag)
		body, got = read(t, ctx, s, key)
		require.Equal(t, "other!", body)
		require.Equal(t, blob.DefaultContentType, got.ContentType)

		require.NoError(t, s.Delete(ctx, key))
		require.NoError(t, s.Delete(ctx, key))
	})
	run("Missing", func(t *testing.T, ctx context.Context, s blob.Store, key string) {
		_, _, err := s.Get(ctx, key)
		require.ErrorIs(t, err, blob.ErrNotFound)
		_, err = s.Stat(ctx, key)
		require.ErrorIs(t, err, blob.ErrNotFound)
	})
	run("FailedPutKeepsOldObject", func(t *testing.T, ctx context.Context, s blob.Store, key string) {
		_, err := s.Put(ctx, key, strings.NewReader("old"), 3, blob.PutOptions{})
		require.NoError(t, err)
		_, err = s.Put(ctx, key, strings.NewReader("short"), 10, blob.PutOptions{})
		require.ErrorIs(t, err, blob.ErrSizeMismatch)
		_, err = s.Put(ctx, key, strings.NewReader("too long"), 3, blob.PutOptions{})
		require.ErrorIs(t, err, blob.ErrSizeMismatch)
		body, _ := read(t, ctx, s, key)
		require.Equal(t, "old", body)
		require.NoError(t, s.Delete(ctx, key))
	})
	run("InvalidKeys", func(t *testing.T, ctx context.Context, s blob.Store, _ string) {
		for _, key := range []string{"", "/abs", "a/../b", "a//b", `a\b`} {
			_, err := s.Put(ctx, key, strings.NewReader(""), 0, blob.PutOptions{})
			require.ErrorIs(t, err, blob.ErrInvalidKey, key)
			_, _, err = s.Get(ctx, key)
			require.ErrorIs(t, err, blob.ErrInvalidKey, key)
			_, err = s.Stat(ctx, key)
			require.ErrorIs(t, err, blob.ErrInvalidKey, key)
			require.ErrorIs(t, s.Delete(ctx, key), blob.ErrInvalidKey, key)
			_, err = s.SignedURL(ctx, key, time.Minute)
			require.ErrorIs(t, err, blob.ErrInvalidKey, key)
		}
	})
	run("SignedURL", func(t *testing.T, ctx context.Context, s blob.Store, key string) {
		u, err := s.SignedURL(ctx, key, time.Minute)
		require.NoError(t, err)
		require.Contains(t, u, "://")
		_, err = s.SignedURL(ctx, key, 0)
		require.Error(t, err)
	})
	run("Ping", func(t *testing.T, ctx context.Context, s blob.Store, _ string) { require.NoError(t, s.Ping(ctx)) })
}

// BusSuite checks a bus driver against the bus.Bus contract.
func BusSuite(t *testing.T, open func(t *testing.T) bus.Bus) {
	run := func(name string, f func(t *testing.T, ctx context.Context, b bus.Bus, prefix string)) {
		t.Run(name, func(t *testing.T) { f(t, suiteContext(t), open(t), "suite_"+rand.Text()) })
	}

	run("PublishSubscribe", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		exact, star, all := make(chan *bus.Msg, 100), make(chan *bus.Msg, 100), make(chan *bus.Msg, 100)
		sub, err := b.Subscribe(p+".a.b", func(m *bus.Msg) { exact <- m })
		require.NoError(t, err)
		_, err = b.Subscribe(p+".*", func(m *bus.Msg) { star <- m })
		require.NoError(t, err)
		_, err = b.Subscribe(p+".>", func(m *bus.Msg) { all <- m })
		require.NoError(t, err)
		for i := range 20 {
			require.NoError(t, b.Publish(ctx, p+".a.b", fmt.Append(nil, i)))
		}
		for i := range 20 {
			m := receive(t, exact)
			require.Equal(t, fmt.Sprint(i), string(m.Data))
			require.Equal(t, p+".a.b", m.Subject)
			require.ErrorIs(t, m.Respond(nil), bus.ErrNoReply)
			receive(t, all)
		}
		require.Empty(t, star)
		require.NoError(t, sub.Unsubscribe())
		require.NoError(t, sub.Unsubscribe())
		require.NoError(t, b.Publish(ctx, p+".a.b", nil))
		receive(t, all)
		require.Empty(t, exact)
	})
	run("QueueGroup", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		group, plain := make(chan string, 100), make(chan string, 100)
		for range 3 {
			_, err := b.Subscribe(p, func(m *bus.Msg) { group <- string(m.Data) }, bus.WithQueue("workers"))
			require.NoError(t, err)
		}
		_, err := b.Subscribe(p, func(m *bus.Msg) { plain <- string(m.Data) })
		require.NoError(t, err)
		seen := map[string]bool{}
		for i := range 30 {
			require.NoError(t, b.Publish(ctx, p, fmt.Append(nil, i)))
		}
		for range 30 {
			receive(t, plain)
			seen[receive(t, group)] = true
		}
		require.Len(t, seen, 30)
		time.Sleep(50 * time.Millisecond)
		require.Empty(t, group)
	})
	run("Request", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		_, err := b.Request(ctx, p, nil)
		require.ErrorIs(t, err, bus.ErrNoResponders)
		_, err = b.Subscribe(p, func(m *bus.Msg) { _ = m.Respond(append([]byte("re:"), m.Data...)) })
		require.NoError(t, err)
		reply, err := b.Request(ctx, p, []byte("x"))
		require.NoError(t, err)
		require.Equal(t, "re:x", string(reply.Data))

		_, err = b.Subscribe(p+".silent", func(*bus.Msg) {})
		require.NoError(t, err)
		short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
		_, err = b.Request(short, p+".silent", nil)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
	run("Headers", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		require.NoError(t, b.EnsureStream(ctx, bus.StreamConfig{Name: p, Subjects: []string{p + ".durable"}}))
		got := make(chan *bus.Msg, 10)
		_, err := b.Subscribe(p+".plain", func(m *bus.Msg) {
			got <- m
			_ = m.Respond(nil) // ErrNoReply for the plain publishes
		})
		require.NoError(t, err)
		_, err = b.Consume(ctx, p, "d", func(_ context.Context, m *bus.Msg) error { got <- m; return nil })
		require.NoError(t, err)

		opts := []bus.PubOption{bus.WithHeader("Trace-Id", "old"), bus.WithHeader("Trace-Id", "t 1"),
			bus.WithHeader("lower_case.key", "é"), bus.WithMsgID("id")}
		want := map[string]string{"Trace-Id": "t 1", "lower_case.key": "é"}
		require.NoError(t, b.Publish(ctx, p+".plain", nil, opts...))
		require.Equal(t, want, receive(t, got).Header)
		_, err = b.Request(ctx, p+".plain", nil, opts...)
		require.NoError(t, err)
		require.Equal(t, want, receive(t, got).Header)
		require.NoError(t, b.PublishDurable(ctx, p+".durable", nil, opts...))
		require.Equal(t, want, receive(t, got).Header, "the message ID is not shown")
		require.NoError(t, b.Publish(ctx, p+".plain", nil))
		require.Nil(t, receive(t, got).Header)

		for _, bad := range []bus.PubOption{bus.WithHeader("", "v"), bus.WithHeader("a b", "v"),
			bus.WithHeader("Nats-Msg-Id", "v"), bus.WithHeader("k", "a\r\nb"), bus.WithHeader("k", " v"), bus.WithMsgID("a\nb")} {
			require.ErrorIs(t, b.Publish(ctx, p+".plain", nil, bad), bus.ErrInvalidHeader)
			require.ErrorIs(t, b.PublishDurable(ctx, p+".durable", nil, bad), bus.ErrInvalidHeader)
			_, err = b.Request(ctx, p+".plain", nil, bad)
			require.ErrorIs(t, err, bus.ErrInvalidHeader)
		}
	})
	run("Deduplication", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		const window = 500 * time.Millisecond
		require.NoError(t, b.EnsureStream(ctx, bus.StreamConfig{Name: p, Subjects: []string{p + ".*"}, DuplicateWindow: window}))
		got := make(chan string, 100)
		_, err := b.Consume(ctx, p, "d", func(_ context.Context, m *bus.Msg) error { got <- string(m.Data); return nil })
		require.NoError(t, err)
		start := time.Now()
		require.NoError(t, b.PublishDurable(ctx, p+".a", []byte("first"), bus.WithMsgID("1")))
		require.NoError(t, b.PublishDurable(ctx, p+".b", []byte("repeat"), bus.WithMsgID("1"))) // even on another subject
		if time.Since(start) >= window {
			t.Skip("too slow to publish within the duplicate window")
		}
		require.NoError(t, b.PublishDurable(ctx, p+".a", []byte("second"), bus.WithMsgID("2")))
		require.NoError(t, b.PublishDurable(ctx, p+".a", []byte("no id")))
		require.NoError(t, b.PublishDurable(ctx, p+".a", []byte("no id")))
		// A plain publish is captured whatever its ID says.
		require.NoError(t, b.Publish(ctx, p+".a", []byte("plain"), bus.WithMsgID("1")))
		for _, want := range []string{"first", "second", "no id", "no id", "plain"} {
			require.Equal(t, want, receive(t, got))
		}
		// Servers may forget IDs lazily, so allow several windows.
		require.Eventually(t, func() bool {
			require.NoError(t, b.PublishDurable(ctx, p+".a", []byte("later"), bus.WithMsgID("1")))
			select {
			case m := <-got:
				return m == "later"
			case <-time.After(100 * time.Millisecond):
				return false
			}
		}, 10*time.Second, window)
	})
	run("FilterSubject", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		require.NoError(t, b.EnsureStream(ctx, bus.StreamConfig{Name: p, Subjects: []string{p + ".>"}}))
		require.NoError(t, b.PublishDurable(ctx, p+".a.1", []byte("a1"))) // stored before the consumers exist
		consume := func(durable, filter string) <-chan string {
			ch := make(chan string, 100)
			_, err := b.Consume(ctx, p, durable, func(_ context.Context, m *bus.Msg) error { ch <- string(m.Data); return nil },
				bus.WithFilterSubject(p+filter))
			require.NoError(t, err)
			return ch
		}
		as, bs := consume("as", ".a.*"), consume("bs", ".b.1")
		for _, s := range []string{"b.1", "b.2", "a.2", "b.1"} {
			require.NoError(t, b.PublishDurable(ctx, p+"."+s, []byte(strings.ReplaceAll(s, ".", ""))))
		}
		require.Equal(t, "a1", receive(t, as))
		require.Equal(t, "a2", receive(t, as))
		require.Equal(t, "b1", receive(t, bs))
		require.Equal(t, "b1", receive(t, bs))
		time.Sleep(100 * time.Millisecond)
		require.Empty(t, as)
		require.Empty(t, bs)
	})
	run("Durable", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		require.ErrorIs(t, b.PublishDurable(ctx, p+".x", nil), bus.ErrNoStream)
		_, err := b.Consume(ctx, p, "d", func(context.Context, *bus.Msg) error { return nil })
		require.ErrorIs(t, err, bus.ErrNoStream)
		cfg := bus.StreamConfig{Name: p, Subjects: []string{p + ".>"}, MaxAge: time.Hour, MaxBytes: 1 << 20}
		require.NoError(t, b.EnsureStream(ctx, cfg))
		require.NoError(t, b.EnsureStream(ctx, cfg))

		// Published before the consumer exists, and still delivered.
		require.NoError(t, b.PublishDurable(ctx, p+".x", []byte("1")))
		got := make(chan string, 100)
		h := func(_ context.Context, m *bus.Msg) error { got <- string(m.Data); return nil }
		sub, err := b.Consume(ctx, p, "d", h)
		require.NoError(t, err)
		require.Equal(t, "1", receive(t, got))
		time.Sleep(50 * time.Millisecond) // let the ack through
		require.NoError(t, sub.Unsubscribe())

		// The durable name resumes after what it acknowledged.
		require.NoError(t, b.PublishDurable(ctx, p+".y", []byte("2")))
		_, err = b.Consume(ctx, p, "d", h)
		require.NoError(t, err)
		require.Equal(t, "2", receive(t, got))
		// Another durable name starts from the beginning.
		_, err = b.Consume(ctx, p, "other", h)
		require.NoError(t, err)
		require.Equal(t, "1", receive(t, got))
		require.Equal(t, "2", receive(t, got))
	})
	// Unsubscribe leaves no pull behind: what is published after it, or while
	// it runs, reaches the next consumer without waiting for the ack wait.
	run("UnsubscribeThenPublish", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		require.NoError(t, b.EnsureStream(ctx, bus.StreamConfig{Name: p, Subjects: []string{p + ".>"}, MaxAge: time.Hour}))
		got := make(chan string, 1000)
		h := func(_ context.Context, m *bus.Msg) error { got <- string(m.Data); return nil }
		consume := func() bus.Subscription {
			sub, err := b.Consume(ctx, p, "d", h, bus.WithConcurrency(4))
			require.NoError(t, err)
			return sub
		}
		sub := consume()
		for i := range 200 {
			time.Sleep(2 * time.Millisecond) // pulls are waiting
			want := fmt.Sprint(i)
			published := make(chan error, 1)
			publish := func() { published <- b.PublishDurable(ctx, p+".x", []byte(want)) }
			if i%2 == 0 {
				require.NoError(t, sub.Unsubscribe())
				publish()
			} else {
				go publish()
				require.NoError(t, sub.Unsubscribe())
			}
			require.NoError(t, <-published)
			sub = consume()
			// Far below the default ack wait; an earlier message may repeat.
			for deadline, seen := time.After(5*time.Second), false; !seen; {
				select {
				case v := <-got:
					seen = v == want
				case <-deadline:
					t.Fatalf("message %s is stuck with a consumer that is gone", want)
				}
			}
		}
		require.NoError(t, sub.Unsubscribe())
	})
	run("Redelivery", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		require.NoError(t, b.EnsureStream(ctx, bus.StreamConfig{Name: p, Subjects: []string{p}}))
		var bad atomic.Int32
		done := make(chan string, 100)
		_, err := b.Consume(ctx, p, "d", func(_ context.Context, m *bus.Msg) error {
			if string(m.Data) == "bad" {
				bad.Add(1)
				done <- "bad"
				return errors.New("failed")
			}
			done <- "good"
			return nil
		}, bus.WithMaxDeliver(2))
		require.NoError(t, err)
		require.NoError(t, b.PublishDurable(ctx, p, []byte("bad")))
		require.NoError(t, b.PublishDurable(ctx, p, []byte("good")))
		counts := map[string]int{}
		for range 3 {
			counts[receive(t, done)]++
		}
		require.Equal(t, map[string]int{"bad": 2, "good": 1}, counts)
		time.Sleep(300 * time.Millisecond)
		require.EqualValues(t, 2, bad.Load(), "given up after MaxDeliver")
	})
	run("AckWaitAndConcurrency", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		require.NoError(t, b.EnsureStream(ctx, bus.StreamConfig{Name: p, Subjects: []string{p}}))
		started := make(chan error, 10)
		_, err := b.Consume(ctx, p, "d", func(ctx context.Context, _ *bus.Msg) error {
			started <- nil
			<-ctx.Done()
			started <- ctx.Err()
			return ctx.Err()
		}, bus.WithConcurrency(2), bus.WithAckWait(time.Second), bus.WithMaxDeliver(1))
		require.NoError(t, err)
		require.NoError(t, b.PublishDurable(ctx, p, nil))
		require.NoError(t, b.PublishDurable(ctx, p, nil))
		require.NoError(t, receive(t, started)) // both run before either ends
		require.NoError(t, receive(t, started))
		require.ErrorIs(t, receive(t, started), context.DeadlineExceeded)
	})
	run("Close", func(t *testing.T, ctx context.Context, b bus.Bus, p string) {
		require.NoError(t, b.Ping(ctx))
		var finished atomic.Bool
		running := make(chan struct{})
		_, err := b.Subscribe(p, func(*bus.Msg) {
			close(running)
			time.Sleep(100 * time.Millisecond)
			finished.Store(true)
		})
		require.NoError(t, err)
		require.NoError(t, b.Publish(ctx, p, nil))
		receive(t, running)
		require.NoError(t, b.Close())
		require.True(t, finished.Load(), "Close waits for running handlers")
		require.Error(t, b.Ping(ctx))
		require.ErrorIs(t, b.Publish(ctx, p, nil), bus.ErrClosed)
		require.NoError(t, b.Close())
	})
}
