package voice

import (
	"context"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
)

const (
	// recorderQueue bounds what waits for a slow database.
	recorderQueue = 256
	writeTimeout  = 5 * time.Second
	// flushTimeout bounds what a closing connection waits for its records.
	flushTimeout = 8 * time.Second
)

var retryDelays = []time.Duration{200 * time.Millisecond, time.Second, 3 * time.Second}

// record is one thing to write.
type record struct {
	kind string
	do   func(ctx context.Context) error
}

// usageKey is one row of usage.
type usageKey struct {
	day      string
	platform bool
}

// recorder writes the records of one connection in order, in its own
// goroutine. Adding never blocks: when the database is too slow, the oldest
// records are given up. close writes what is left.
type recorder struct {
	archive Archive
	device  uuid.UUID
	log     *slog.Logger
	metrics *metrics
	ctx     context.Context // bound to the tenant, outlives the session

	mu     sync.Mutex
	queue  []record
	usage  map[usageKey]Usage
	chats  map[uuid.UUID]Chat
	closed bool
	wake   chan struct{}
	done   chan struct{}
	cancel context.CancelFunc
}

func newRecorder(ctx context.Context, a Archive, device uuid.UUID, log *slog.Logger, m *metrics) *recorder {
	r := &recorder{
		archive: a, device: device, log: log, metrics: m,
		usage: map[usageKey]Usage{}, chats: map[uuid.UUID]Chat{},
		wake: make(chan struct{}, 1), done: make(chan struct{}),
	}
	r.ctx, r.cancel = context.WithCancel(context.WithoutCancel(ctx))
	go r.run()
	return r
}

func (r *recorder) add(kind string, do func(ctx context.Context) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	if len(r.queue) >= recorderQueue {
		r.metrics.lost.WithLabelValues(r.queue[0].kind).Inc()
		r.queue = r.queue[1:]
	}
	r.queue = append(r.queue, record{kind, do})
	signal(r.wake)
}

// turn stores the messages of a turn.
func (r *recorder) turn(c Chat, entries []Entry) {
	if len(entries) == 0 {
		return
	}
	r.add("turn", func(ctx context.Context) error {
		err := r.archive.SaveTurn(ctx, c, entries)
		if err == nil {
			r.mu.Lock()
			r.chats[c.ID] = c
			r.mu.Unlock()
		}
		return err
	})
}

func (r *recorder) summary(c Chat, k MemoryKey, summary string) {
	r.add("summary", func(ctx context.Context) error { return r.archive.SaveSummary(ctx, c, k, summary) })
}

// use counts usage. It is written along with the next record.
func (r *recorder) use(zone *time.Location, u Usage) {
	if u == (Usage{Platform: u.Platform}) {
		return
	}
	if zone == nil {
		zone = time.UTC
	}
	day := time.Now().In(zone).Format(time.DateOnly)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.merge(day, u)
}

func (r *recorder) merge(day string, u Usage) {
	key := usageKey{day, u.Platform}
	sum := r.usage[key]
	sum.Platform = u.Platform
	sum.RecognizedSeconds += u.RecognizedSeconds
	sum.SynthesizedCharacters += u.SynthesizedCharacters
	sum.InputTokens += u.InputTokens
	sum.OutputTokens += u.OutputTokens
	r.usage[key] = sum
}

func (r *recorder) run() {
	defer close(r.done)
	for {
		r.mu.Lock()
		var next *record
		if len(r.queue) > 0 {
			first := r.queue[0]
			next, r.queue = &first, r.queue[1:]
		}
		closed := r.closed
		r.mu.Unlock()
		switch {
		case next != nil:
			r.write(*next)
			r.flushUsage()
		case closed:
			r.end()
			return
		default:
			<-r.wake
		}
	}
}

func (r *recorder) write(w record) {
	for attempt := 0; ; attempt++ {
		ctx, cancel := context.WithTimeout(r.ctx, writeTimeout)
		err := w.do(ctx)
		cancel()
		if err == nil {
			return
		}
		// A missing device or tenant will not come back.
		if attempt == len(retryDelays) || r.ctx.Err() != nil || store.IsBadReference(err) {
			r.metrics.lost.WithLabelValues(w.kind).Inc()
			r.log.Error("could not store a record", "kind", w.kind, "error", err)
			return
		}
		select {
		case <-time.After(retryDelays[attempt]):
		case <-r.ctx.Done():
		}
	}
}

// flushUsage writes the usage counted so far. What fails is kept for the next
// time.
func (r *recorder) flushUsage() {
	r.mu.Lock()
	usage := r.usage
	r.usage = map[usageKey]Usage{}
	r.mu.Unlock()
	for key, u := range usage {
		day := key.day
		ctx, cancel := context.WithTimeout(r.ctx, writeTimeout)
		err := r.archive.AddUsage(ctx, r.device, day, u)
		cancel()
		if err != nil {
			r.log.Warn("could not store usage", "error", err)
			r.mu.Lock()
			r.merge(day, u)
			r.mu.Unlock()
		}
	}
}

// end writes what remains when the connection has closed.
func (r *recorder) end() {
	r.mu.Lock()
	chats := maps.Clone(r.chats)
	r.mu.Unlock()
	now := time.Now().UTC()
	for _, c := range chats {
		r.write(record{"end", func(ctx context.Context) error { return r.archive.EndChat(ctx, c, now) }})
	}
	for range 2 {
		r.flushUsage()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.usage) > 0 {
		r.metrics.lost.WithLabelValues("usage").Inc()
		r.log.Error("could not store usage", "usage", r.usage)
	}
}

// close writes everything that was added and returns, within flushTimeout.
func (r *recorder) close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	signal(r.wake)
	late := time.AfterFunc(flushTimeout, r.cancel)
	<-r.done
	late.Stop()
	r.cancel()
}

// signal wakes the receiver of a channel with capacity 1.
func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}
