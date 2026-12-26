package tap

import (
	"encoding/json"
	"log/slog"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

var quiet = slog.New(slog.DiscardHandler)

func newHub(t testing.TB, b bus.Bus) *Hub {
	t.Helper()
	h, err := NewHub(b, quiet)
	require.NoError(t, err)
	t.Cleanup(h.Close)
	return h
}

func watching(t testing.TB, h *Hub, target Target) *Watched {
	t.Helper()
	var w *Watched
	require.Eventually(t, func() bool { w = h.Watched(target.Tenant, target.Device); return w != nil },
		5*time.Second, time.Millisecond)
	return w
}

// read takes from a stream until an entry with the given name arrives.
func read(t *testing.T, s *Stream, name string) (all string, skipped int) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !strings.Contains(all, `"name":"`+name+`"`) {
		select {
		case <-s.Ready():
		case <-deadline:
			t.Fatalf("%s did not arrive: %s", name, all)
		}
		entries, n := s.Take()
		skipped += n
		for _, e := range entries {
			all += string(e.JSON(true)) + "\n"
		}
	}
	return all, skipped
}

func open(t *testing.T, b bus.Bus, target Target) *Stream {
	t.Helper()
	s, err := Open(t.Context(), b, quiet, target)
	require.NoError(t, err)
	t.Cleanup(s.Close)
	return s
}

func newBus(t testing.TB) *infratest.Bus {
	b := infratest.NewBus()
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	return b
}

// The watcher is on one node, the device on any of several, and may move.
func TestWatchAcrossNodes(t *testing.T) {
	b := newBus(t)
	first, second := newHub(t, b), newHub(t, b)
	target := Target{Tenant: uuid.New(), Device: uuid.New()}
	s := open(t, b, target)
	watching(t, first, target).Emit(Entry{Name: "on-first"})
	read(t, s, "on-first")
	watching(t, second, target).Emit(Entry{Name: "on-second"})
	read(t, s, "on-second")
	// A node that starts later hears of the watch when the lease is renewed.
	late := newHub(t, b)
	watching(t, late, target).Emit(Entry{Name: "on-late"})
	read(t, s, "on-late")
	require.Nil(t, first.Watched(uuid.New(), target.Device), "another tenant")
	require.Nil(t, first.Watched(target.Tenant, uuid.New()), "another device")

	s.Close()
	for _, h := range []*Hub{first, second, late} {
		require.Eventually(t, func() bool { return !h.Any() }, 5*time.Second, time.Millisecond)
	}
}

// A lease ends by itself when the watching node is gone.
func TestLeaseEndsByItself(t *testing.T) {
	b := newBus(t)
	h := newHub(t, b)
	c := control{Watch: uuid.New(), Tenant: uuid.New(), Device: uuid.New(), Content: true, TTLMS: 200}
	data, err := json.Marshal(c)
	require.NoError(t, err)
	require.NoError(t, b.Publish(t.Context(), controlSubject, data))
	target := Target{Tenant: c.Tenant, Device: c.Device}
	require.True(t, watching(t, h, target).content.Load())
	require.Eventually(t, func() bool { return !h.Any() }, 3*time.Second, 10*time.Millisecond)

	// Nor can a lease be asked to last for ever.
	c.TTLMS = (24 * time.Hour).Milliseconds()
	data, err = json.Marshal(c)
	require.NoError(t, err)
	require.NoError(t, b.Publish(t.Context(), controlSubject, data))
	watching(t, h, target)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, l := range (*h.watched.Load())[c.Device].leases {
		require.LessOrEqual(t, time.Until(l.until), maxTTL)
	}
}

// Content goes to the bus only while a watcher asks for it, and only that
// watcher sees it.
func TestContentPerWatcher(t *testing.T) {
	b := newBus(t)
	h := newHub(t, b)
	target := Target{Tenant: uuid.New(), Device: uuid.New()}
	said := Entry{Name: "said", Body: map[string]any{"text": Said("private words")}}

	var published []string
	spy := make(chan []byte, 16)
	sub, err := b.Subscribe(dataSubject(target.Device), func(m *bus.Msg) { spy <- m.Data })
	require.NoError(t, err)
	defer func() { _ = sub.Unsubscribe() }()

	hidden := open(t, b, target)
	w := watching(t, h, target)
	w.Emit(said)
	got, _ := read(t, hidden, "said")
	require.NotContains(t, got, "private")
	published = append(published, string(<-spy))
	require.NotContains(t, published[0], "private")

	target.Content = true
	full := open(t, b, target)
	require.Eventually(t, w.content.Load, 5*time.Second, time.Millisecond)
	w.Emit(said)
	got, _ = read(t, full, "said")
	require.Contains(t, got, "private words")
	got, _ = read(t, hidden, "said")
	require.NotContains(t, got, "private")
}

// A slow reader loses the oldest and is told; the gateway does not wait.
func TestSlowReader(t *testing.T) {
	b := newBus(t)
	h := newHub(t, b)
	target := Target{Tenant: uuid.New(), Device: uuid.New()}
	s := open(t, b, target)
	w := watching(t, h, target)
	const sent = 3 * queueSize
	started := time.Now()
	for range sent {
		w.Emit(Entry{Name: "many"})
	}
	require.Less(t, time.Since(started), time.Second, "Emit waited")
	// Nothing is taken meanwhile.
	require.Eventually(t, func() bool { return len(h.queue) == 0 }, 5*time.Second, time.Millisecond)
	w.Emit(Entry{Name: "last"})
	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.entries) > 0 && strings.Contains(string(s.entries[len(s.entries)-1].JSON(true)), "last")
	}, 5*time.Second, time.Millisecond)
	entries, skipped := s.Take()
	require.Len(t, entries, bufferSize)
	require.Equal(t, sent+1, len(entries)+skipped, "every lost entry is counted")
}

func TestSound(t *testing.T) {
	b := newBus(t)
	h := newHub(t, b)
	target := Target{Tenant: uuid.New(), Device: uuid.New()}
	s := open(t, b, target)
	w := watching(t, h, target)
	for range 10 {
		w.Sound(true, "websocket", 100, 60*time.Millisecond)
	}
	got, _ := read(t, s, "audio")
	require.Contains(t, got, `"audio":{"frames":`)
	require.Contains(t, got, `"direction":"up"`)
}

func TestNoGoroutineStays(t *testing.T) {
	before := runtime.NumGoroutine()
	b := infratest.NewBus()
	for range 20 {
		h, err := NewHub(b, quiet)
		require.NoError(t, err)
		target := Target{Tenant: uuid.New(), Device: uuid.New()}
		s, err := Open(t.Context(), b, quiet, target)
		require.NoError(t, err)
		watching(t, h, target).Emit(Entry{Name: "x"})
		s.Close()
		s.Close()
		h.Close()
		h.Close()
	}
	require.NoError(t, b.Close())
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		stacks := make([]byte, 1<<20)
		t.Fatalf("%d goroutines, %d before:\n%s", n, before, stacks[:runtime.Stack(stacks, true)])
	}
}

func TestScrub(t *testing.T) {
	for _, secret := range []string{
		"Bearer abcdef123456", "password=hunter2", "wifi_key: hunter2", "https://u:hunter2@example.com/x",
		"https://example.com/x?sig=hunter2", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ4In0.c2lnbmF0dXJl",
		"d1.abcdefgh12345678abcdefgh12345678", "0123456789abcdef0123456789abcdef",
	} {
		got := Scrub("it said " + secret + " then")
		for _, part := range []string{"hunter2", "abcdef123456", "c2lnbmF0dXJl", "0123456789abcdef", "abcdefgh12345678"} {
			require.NotContains(t, got, part, "%q became %q", secret, got)
		}
	}
	for _, plain := range []string{"connection reset by peer", "11111111-2222-4333-8444-555555555555", "temperature 21.5"} {
		require.Equal(t, plain, Scrub(plain))
	}
}

// The path of a device that nobody watches.
func TestUnwatchedCostsNothing(t *testing.T) {
	b := newBus(t)
	h := newHub(t, b)
	other := Target{Tenant: uuid.New(), Device: uuid.New()}
	open(t, b, other)
	watching(t, h, other)
	tenant, device := uuid.New(), uuid.New()
	var none *Hub
	require.Zero(t, testing.AllocsPerRun(1000, func() {
		if h.Watched(tenant, device) != nil || none.Watched(tenant, device) != nil {
			panic("watched")
		}
	}))
}

func BenchmarkUnwatched(b *testing.B) {
	for name, watched := range map[string]int{"nobody watched": 0, "others watched": maxWatched} {
		b.Run(name, func(b *testing.B) {
			fake := infratest.NewBus()
			defer func() { _ = fake.Close() }()
			h := newHub(b, fake)
			for range watched {
				data, _ := json.Marshal(control{Watch: uuid.New(), Tenant: uuid.New(), Device: uuid.New(), TTLMS: 60000})
				h.control(&bus.Msg{Data: data})
			}
			tenant, device := uuid.New(), uuid.New()
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if h.Watched(tenant, device) != nil {
						b.Error("watched")
						return
					}
				}
			})
		})
	}
}

// A tenant has its share of a node, and whoever watches beyond it is told.
func TestShareOfATenant(t *testing.T) {
	b := newBus(t)
	h := newHub(t, b)
	tenant := uuid.New()
	watch := func(tenant uuid.UUID) *Stream {
		return open(t, b, Target{Tenant: tenant, Device: uuid.New()})
	}
	for range maxWatchedPerTenant {
		watching(t, h, watch(tenant).target)
	}
	over := open(t, b, Target{Tenant: tenant, Device: uuid.New()})
	all, _ := read(t, over, NameNotCaptured)
	require.Contains(t, all, `"kind":"error"`)
	require.Nil(t, h.Watched(tenant, over.target.Device))
	// Once, however often the lease is renewed.
	require.NoError(t, over.announce(t.Context(), false))
	time.Sleep(50 * time.Millisecond)
	items, _ := over.Take()
	require.Empty(t, items)
	// Another tenant is not affected.
	watching(t, h, watch(uuid.New()).target)
}

// What is withheld of a device appears in nothing published about it.
func TestWithheld(t *testing.T) {
	b := newBus(t)
	h := newHub(t, b)
	target := Target{Tenant: uuid.New(), Device: uuid.New(), Content: true}
	s := open(t, b, target)
	w := watching(t, h, target)
	const id = "3f2a9c1e-7b4d-4e0a-9d51-0c6f2b8a1e44"
	w.Withhold(id)
	w.Emit(Entry{Kind: KindText, Name: "end", Body: map[string]any{"a": "it is " + strings.ToUpper(id), "b": Said(id)}})
	all, _ := read(t, s, "end")
	require.NotContains(t, strings.ToLower(all), id)
}

// Values that others make a node withhold do not push out the device's own.
func TestWithheldOwnValueStays(t *testing.T) {
	b := newBus(t)
	h := newHub(t, b)
	target := Target{Tenant: uuid.New(), Device: uuid.New(), Content: true}
	s := open(t, b, target)
	w := watching(t, h, target)
	const own = "3f2a9c1e-7b4d-4e0a-9d51-0c6f2b8a1e44"
	decoys := func() {
		for range 2 * maxWithheld {
			w.Withhold(uuid.NewString())
		}
	}
	decoys()
	w.WithholdOwn(own)
	decoys()
	last := uuid.NewString()
	w.Withhold(last)
	w.Emit(Entry{Kind: KindText, Name: "end", Body: map[string]any{"a": own, "b": last}})
	all, _ := read(t, s, "end")
	require.NotContains(t, all, own)
	require.NotContains(t, all, last, "the newest is withheld however many came before")
}
