package tap

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

const (
	// maxWatched is how many devices a node captures at once, and
	// maxWatchedPerTenant how many of them may be of one tenant.
	maxWatched          = 200
	maxWatchedPerTenant = 20
	// maxWithheld is how many values besides the device's own are withheld; the
	// newest stay.
	maxWithheld = 16
	// NameNotCaptured is the name of the entry, of kind error, that tells a
	// watcher that a node is at its limit.
	NameNotCaptured = "not_captured"
	// maxWatchesPerDevice bounds the watches a node keeps of one device; the
	// limit that a console meets is that of Watcher.
	maxWatchesPerDevice = 8
	// maxTTL bounds the lease a control message can ask for.
	maxTTL = time.Minute
	// queueSize is how many entries of all watched devices may wait for the
	// bus; more are dropped and counted.
	queueSize = 1024
)

// Describer turns the frames of one connection into entries. Its method is
// called from the goroutines that receive and send.
type Describer interface {
	// Frame describes a frame of the control lane, secrets removed. Direction,
	// time and transport are filled in by the caller.
	Frame(up bool, data []byte) []Entry
	// Messages: the runtime also records the messages of package core, because
	// the frames of the protocol do not say what they mean.
	Messages() bool
}

// Hub is the gateway side. A nil Hub watches nothing.
type Hub struct {
	bus bus.Bus
	log *slog.Logger

	// watched is replaced, never changed: reading it takes no lock.
	watched atomic.Pointer[map[uuid.UUID]*Watched]

	mu sync.Mutex // held while watched is replaced
	// refused are the watches that have been told of a limit, until their
	// lease would have run out.
	refused map[uuid.UUID]time.Time
	queue   chan queued
	stop    chan struct{}
	done    sync.WaitGroup
	sub     bus.Subscription
	closed  bool
	now     func() time.Time
}

type queued struct {
	device *Watched
	entry  Entry
}

// Watched is a device that somebody watches.
type Watched struct {
	hub            *Hub
	tenant, device uuid.UUID
	content        atomic.Bool
	lost           atomic.Int64
	leases         map[uuid.UUID]lease // under hub.mu

	mu        sync.Mutex // of this device only
	audio     [2]Audio
	transport string
	own       withheld
	others    []withheld
}

type lease struct {
	until   time.Time
	content bool
}

// NewHub listens for watches. The caller must Close it.
func NewHub(b bus.Bus, log *slog.Logger) (*Hub, error) {
	h := &Hub{bus: b, log: log, refused: map[uuid.UUID]time.Time{}, queue: make(chan queued, queueSize), stop: make(chan struct{}), now: time.Now}
	sub, err := b.Subscribe(controlSubject, h.control)
	if err != nil {
		return nil, err
	}
	h.sub = sub
	h.done.Go(h.publish)
	h.done.Go(h.tick)
	return h, nil
}

// Close ends the hub. What waits to be published goes out first.
func (h *Hub) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	h.mu.Unlock()
	_ = h.sub.Unsubscribe()
	close(h.stop)
	h.done.Wait()
	h.watched.Store(nil)
}

// Watched returns the device if somebody watches it, else nil. It is on the
// path of every frame of every device: it takes no lock and does not allocate.
func (h *Hub) Watched(tenant, device uuid.UUID) *Watched {
	if h == nil {
		return nil
	}
	m := h.watched.Load()
	if m == nil {
		return nil
	}
	if w := (*m)[device]; w != nil && w.tenant == tenant {
		return w
	}
	return nil
}

// Any reports whether any device is watched.
func (h *Hub) Any() bool { return h != nil && h.watched.Load() != nil }

func (h *Hub) control(m *bus.Msg) {
	var c control
	if json.Unmarshal(m.Data, &c) != nil || c.Watch == uuid.Nil || c.Device == uuid.Nil || c.Tenant == uuid.Nil {
		return
	}
	h.mu.Lock()
	var told bool
	defer func() {
		h.mu.Unlock()
		if told {
			h.tell(c.Tenant, c.Device)
		}
	}()
	if h.closed {
		return
	}
	var current map[uuid.UUID]*Watched
	if p := h.watched.Load(); p != nil {
		current = *p
	}
	w := current[c.Device]
	if w != nil && w.tenant != c.Tenant {
		return
	}
	switch {
	case c.Stop:
		if w == nil {
			return
		}
		delete(w.leases, c.Watch)
	case w == nil:
		ofTenant := 0
		for _, other := range current {
			if other.tenant == c.Tenant {
				ofTenant++
			}
		}
		if len(current) >= maxWatched || ofTenant >= maxWatchedPerTenant {
			if _, ok := h.refused[c.Watch]; !ok {
				told = true
				h.log.Warn("too many devices are watched on this node", "tenant", c.Tenant.String(), "of_tenant", ofTenant, "of_node", len(current))
			}
			h.refused[c.Watch] = h.now().Add(maxTTL)
			return
		}
		w = &Watched{hub: h, tenant: c.Tenant, device: c.Device, leases: map[uuid.UUID]lease{}}
		fallthrough
	default:
		if _, ok := w.leases[c.Watch]; !ok && len(w.leases) >= maxWatchesPerDevice {
			return
		}
		ttl := min(time.Duration(c.TTLMS)*time.Millisecond, maxTTL)
		w.leases[c.Watch] = lease{until: h.now().Add(ttl), content: c.Content}
	}
	h.settle(current, w)
}

// tell says to whoever watches the device that this node does not capture it.
func (h *Hub) tell(tenant, device uuid.UUID) {
	data, err := json.Marshal(batch{Tenant: tenant,
		Entry: &wireEntry{Entry: Entry{At: h.now().UTC(), Kind: KindError, Name: NameNotCaptured}}})
	if err == nil {
		err = h.bus.Publish(context.Background(), dataSubject(device), data)
	}
	if err != nil {
		h.log.Debug("could not tell a watcher of a limit", "error", err)
	}
}

// settle drops the leases of w that ran out and keeps w in the map while one is
// left. mu is held.
func (h *Hub) settle(current map[uuid.UUID]*Watched, w *Watched) {
	now := h.now()
	content := false
	for id, l := range w.leases {
		if !now.Before(l.until) {
			delete(w.leases, id)
			continue
		}
		content = content || l.content
	}
	w.content.Store(content)
	if _, listed := current[w.device]; listed == (len(w.leases) > 0) {
		return
	}
	next := maps.Clone(current)
	if next == nil {
		next = map[uuid.UUID]*Watched{}
	}
	if len(w.leases) > 0 {
		next[w.device] = w
	} else {
		delete(next, w.device)
	}
	if len(next) == 0 {
		h.watched.Store(nil)
		return
	}
	h.watched.Store(&next)
}

// tick ends the leases that ran out and reports the sound of the last second.
func (h *Hub) tick() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-h.stop:
			return
		case <-t.C:
		}
		h.expire()
	}
}

func (h *Hub) expire() {
	h.mu.Lock()
	maps.DeleteFunc(h.refused, func(_ uuid.UUID, until time.Time) bool { return !h.now().Before(until) })
	h.mu.Unlock()
	p := h.watched.Load()
	if p == nil {
		return
	}
	for _, w := range *p {
		w.flushAudio()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, w := range *p {
		var current map[uuid.UUID]*Watched
		if q := h.watched.Load(); q != nil {
			current = *q
		}
		if current[w.device] == w {
			h.settle(current, w)
		}
	}
}

// Emit hands an entry over for the watchers. It never waits.
func (w *Watched) Emit(e Entry) {
	if e.At.IsZero() {
		e.At = w.hub.now()
	}
	e.At = e.At.UTC()
	select {
	case w.hub.queue <- queued{w, e}:
	default:
		w.lost.Add(1)
	}
}

type withheld struct {
	value   string
	pattern *regexp.Regexp
}

func withholding(v string) withheld {
	return withheld{v, regexp.MustCompile("(?i)" + regexp.QuoteMeta(v))}
}

// WithholdOwn keeps what proves who the device is out of everything published
// about it, wherever it appears and in whatever case. It has a place of its
// own: what others make a node withhold cannot push it out. Only a value the
// platform knows to be the device's belongs here.
func (w *Watched) WithholdOwn(value string) {
	if len(value) < 8 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.own.value != value {
		w.own = withholding(value)
	}
}

// Withhold does the same for values that a request showed, which may be anybody's.
func (w *Watched) Withhold(values ...string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, v := range values {
		if len(v) < 8 || slices.ContainsFunc(w.others, func(o withheld) bool { return o.value == v }) {
			continue
		}
		if len(w.others) == maxWithheld {
			w.others = slices.Delete(w.others, 0, 1)
		}
		w.others = append(w.others, withholding(v))
	}
}

func (w *Watched) withhold(data []byte) []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.own.pattern != nil {
		data = w.own.pattern.ReplaceAllLiteral(data, []byte(redacted))
	}
	for _, o := range w.others {
		data = o.pattern.ReplaceAllLiteral(data, []byte(redacted))
	}
	return data
}

// Sound counts a frame of audio.
func (w *Watched) Sound(up bool, transport string, bytes int, duration time.Duration) {
	i := 0
	if up {
		i = 1
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	a := &w.audio[i]
	a.Frames++
	a.Bytes += bytes
	a.DurationMS += int(duration / time.Millisecond)
	w.transport = transport
}

func (w *Watched) flushAudio() {
	w.mu.Lock()
	audio, transport := w.audio, w.transport
	w.audio = [2]Audio{}
	w.mu.Unlock()
	for i, a := range audio {
		if a.Frames == 0 {
			continue
		}
		direction := Down
		if i == 1 {
			direction = Up
		}
		w.Emit(Entry{Direction: direction, Transport: transport, Kind: KindAudio, Name: "audio", Size: a.Bytes, Audio: &a})
	}
}

func (h *Hub) publish() {
	for {
		select {
		case q := <-h.queue:
			h.send(q)
		case <-h.stop:
			for {
				select {
				case q := <-h.queue:
					h.send(q)
				default:
					return
				}
			}
		}
	}
}

func (h *Hub) send(q queued) {
	public, full := render(q.entry.Body, q.device.content.Load())
	q.entry.Body = nil
	lost := q.device.lost.Swap(0)
	data, err := json.Marshal(batch{Tenant: q.device.tenant, Entry: &wireEntry{Entry: q.entry, Body: public},
		Full: full, Lost: int(lost)})
	if err == nil {
		err = h.bus.Publish(context.Background(), dataSubject(q.device.device), q.device.withhold(data))
	}
	if err != nil {
		q.device.lost.Add(lost + 1)
		h.log.Debug("could not publish a watched message", "error", err)
	}
}
