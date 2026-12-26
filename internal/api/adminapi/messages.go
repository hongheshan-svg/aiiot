package adminapi

// The live message stream of a device (docs/device-messages.md): server-sent
// events for as long as the console listens, at most maxWatch. Nothing is
// stored. The token travels in the Authorization header, so the console reads
// the stream with fetch.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/httpserver"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// The limits of watching.
const (
	watchesPerAccount = 3
	watchesPerDevice  = 3 // across the cluster
	watchesPerNode    = 64
	maxWatch          = 30 * time.Minute

	// slotTTL frees the place of a watch whose node died.
	slotTTL = 20 * time.Second
	// flushEvery is how long an entry waits to travel with others, checkEvery
	// how often a quiet watch is checked, and beatEvery how often a quiet
	// stream says that it lives.
	flushEvery = 200 * time.Millisecond
	checkEvery = time.Second
	renewSlots = 5 * time.Second
	beatEvery  = 10 * time.Second
	// writeTimeout ends the stream of a reader that takes nothing.
	writeTimeout = 10 * time.Second
)

// Why a watch ended.
const (
	endClosed    = "closed"         // the console went away
	endExpired   = "expired"        // it has lasted maxWatch
	endDevice    = "device_changed" // the device changed hands or moved
	endGone      = "device_gone"    // the device was deleted
	endForbidden = "permission"     // the account or what it may do was withdrawn
	endServer    = "server"         // the server stops or cannot tell
)

const withheldOwner = "owner_disabled"

const watchLimit = "device.watch_limit"

// slot is one of the few places for watches that an account or a device has.
type slot struct{ key, value string }

func takeSlot(ctx context.Context, store kv.Store, name string, n int, watch string) (slot, bool, error) {
	for i := range n {
		s := slot{"tap:slot:" + name + ":" + strconv.Itoa(i), watch}
		ok, err := store.SetNX(ctx, s.key, []byte(watch), slotTTL)
		if err != nil || ok {
			return s, ok, err
		}
	}
	return slot{}, false, nil
}

type watch struct {
	d  *Deps
	id uuid.UUID
	// Whose sign-in, in which tenant.
	account, session, tenant uuid.UUID
	home                     *uuid.UUID // the tenant of the account
	device                   uuid.UUID
	// content: the account may read conversations. withheld: nothing that is
	// said to this device may be shown, because the account of its owner is
	// disabled; then it is not stored either.
	content, withheld bool
	// held and parent are of the device when the watch began.
	held   *time.Time
	parent *uuid.UUID
	slots  []slot
}

// shows reports whether what is said is sent.
func (w *watch) shows() bool { return w.content && !w.withheld }

// lookAtOwner reads whether the account of the device's owner is disabled.
func (w *watch) lookAtOwner(ctx context.Context) error {
	disabled, err := device.OwnerDisabled(tenancy.WithTenant(ctx, w.tenant), w.d.Infra.Store, w.device)
	if err != nil {
		return err
	}
	w.withheld = disabled
	return nil
}

// check says why the watch may not go on, or "". It reads afresh each time, so
// that nothing that was captured after a change reaches the console: entries
// are taken first and sent only if this passes.
func (w *watch) check(ctx context.Context) string {
	a, err := w.d.IAM.SignedIn(ctx, w.account, w.session)
	switch {
	case errors.Is(err, iam.ErrTokenInvalid), errors.Is(err, iam.ErrAccountDisabled), errors.Is(err, iam.ErrTenantSuspended):
		return endForbidden
	case err != nil:
		return endServer
	case !iam.AccountAllows(a, iam.DeviceDebug), w.content && !iam.AccountAllows(a, iam.ConversationRead),
		!sameID(a.TenantID, w.home):
		return endForbidden
	}
	d, err := findDevice(tenancy.WithTenant(ctx, w.tenant), w.d, w.device)
	switch {
	case isNotFound(err):
		return endGone
	case err != nil:
		return endServer
	case !sameTime(d.HeldSince, w.held), !sameID(d.ParentID, w.parent):
		return endDevice
	}
	if err := w.lookAtOwner(ctx); err != nil {
		return endServer
	}
	return ""
}

// isNotFound: the device is not there.
func isNotFound(err error) bool {
	e, ok := errors.AsType[*rest.Error](err)
	return ok && e.Code == deviceNotFound
}

func sameID(a, b *uuid.UUID) bool   { return a == b || a != nil && b != nil && *a == *b }
func sameTime(a, b *time.Time) bool { return a == b || a != nil && b != nil && a.Equal(*b) }

// keep renews the places of the watch.
func (w *watch) keep(ctx context.Context) error {
	for _, s := range w.slots {
		if _, err := w.d.Infra.KV.CompareAndExpire(ctx, s.key, []byte(s.value), slotTTL); err != nil {
			return err
		}
	}
	return nil
}

func (w *watch) release(ctx context.Context) {
	for _, s := range w.slots {
		if _, err := w.d.Infra.KV.CompareAndDelete(ctx, s.key, []byte(s.value)); err != nil {
			w.d.Infra.Log.Warn("could not free the place of a watch", "error", err)
		}
	}
}

// eventStream writes server-sent events.
type eventStream struct {
	w    http.ResponseWriter
	rc   *http.ResponseController
	last time.Time
}

func (s *eventStream) write(b []byte) error {
	// A reader that does not take this in time loses the stream; meanwhile the
	// buffer of the watch drops the oldest.
	_ = s.rc.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := s.w.Write(b); err != nil {
		return err
	}
	s.last = time.Now()
	return s.rc.Flush()
}

func (s *eventStream) event(name string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "event: %s\ndata: %s\n\n", name, b)
	return s.write(out.Bytes())
}

type watchingBody struct {
	// Content: what was said is shown; else it is hidden for lack of the
	// permission to read conversations.
	Content bool `json:"content"`
	// Withheld says why it is hidden from whoever has the permission too.
	Withheld  string    `json:"withheld,omitempty"`
	Online    bool      `json:"online"`
	ExpiresAt time.Time `json:"expires_at"`
}

type entriesBody struct {
	Items []json.RawMessage `json:"items"`
}

type skippedBody struct {
	Count int `json:"count"`
}

type endBody struct {
	Reason string `json:"reason"`
}

// run sends the entries until the watch ends and returns why.
func (w *watch) run(ctx context.Context, out *eventStream, entries *tap.Stream, online bool, maximum time.Duration) string {
	expires := time.NewTimer(maximum)
	defer expires.Stop()
	flush := time.NewTicker(flushEvery)
	defer flush.Stop()
	until := time.Now().Add(maximum).UTC()
	// Sent again whenever what is shown changes.
	said := func() error {
		body := watchingBody{Content: w.shows(), Online: online, ExpiresAt: until}
		if w.withheld {
			body.Withheld = withheldOwner
		}
		return out.event("watching", body)
	}
	if err := w.lookAtOwner(ctx); err != nil {
		return endServer
	}
	if err := said(); err != nil {
		return endClosed
	}
	checked, renewed := time.Now(), time.Now()
	for {
		select {
		case <-ctx.Done():
			return endClosed
		case <-httpserver.ShuttingDown(ctx):
			return endServer
		case <-expires.C:
			return endExpired
		case <-flush.C:
		}
		// Taken before the check: what arrives after it waits for the next one.
		items, skipped := entries.Take()
		was := w.withheld
		var err error
		if len(items) > 0 || skipped > 0 || time.Since(checked) >= checkEvery {
			if why := w.check(context.WithoutCancel(ctx)); why != "" {
				return why
			}
			checked = time.Now()
		}
		if time.Since(renewed) >= renewSlots {
			if err := w.keep(ctx); err != nil {
				return endServer
			}
			renewed = time.Now()
		}
		if was != w.withheld {
			err = said()
		}
		if err == nil && skipped > 0 {
			err = out.event("skipped", skippedBody{skipped})
		}
		if err == nil && len(items) > 0 {
			body := entriesBody{make([]json.RawMessage, len(items))}
			for i, line := range items {
				body.Items[i] = line.JSON(w.shows())
			}
			err = out.event("entries", body)
		}
		if err == nil && time.Since(out.last) >= beatEvery {
			err = out.write([]byte(": alive\n\n"))
		}
		if err != nil {
			return endClosed
		}
	}
}

func init() {
	register(func(rt *Routes, d *Deps) {
		var running atomic.Int64
		rt.Tenant(http.MethodGet, "/devices/{device_id}/messages", iam.DeviceDebug, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			row, err := findDevice(c.Context(), d, id)
			if err != nil {
				return rest.Response{}, err
			}
			// What a device behind a gateway sends is on the connection of the
			// gateway.
			if row.ParentID != nil {
				return rest.Response{}, rest.E(http.StatusConflict, "device.behind_gateway")
			}
			w := &watch{d: d, id: uuid.New(), account: c.Account.ID, session: c.Session, tenant: c.Tenant,
				home: c.Account.TenantID, device: id, held: row.HeldSince, parent: row.ParentID,
				content: iam.AccountAllows(c.Account, iam.ConversationRead)}
			entries, err := w.open(c, &running)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.Response{Stream: w.serve(c, d, entries, row, &running)}, nil
		})
	})
}

// open takes the places of a watch, puts it on record and starts capturing.
func (w *watch) open(c *Call, running *atomic.Int64) (_ *tap.Stream, err error) {
	tooMany := &rest.Error{Status: http.StatusTooManyRequests, Code: watchLimit, RetryAfter: slotTTL}
	if running.Add(1) > watchesPerNode {
		running.Add(-1)
		return nil, tooMany
	}
	opened := false
	defer func() {
		if !opened {
			running.Add(-1)
			w.release(context.WithoutCancel(c.Context()))
		}
	}()
	for _, limit := range []struct {
		name string
		n    int
	}{{"account:" + w.account.String(), watchesPerAccount}, {"device:" + w.device.String(), watchesPerDevice}} {
		s, ok, err := takeSlot(c.Context(), w.d.Infra.KV, limit.name, limit.n, w.id.String())
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, tooMany
		}
		w.slots = append(w.slots, s)
	}
	detail := map[string]any{"watch": w.id.String(), "content": w.content, "from": time.Now().UTC().Format(time.RFC3339)}
	// Before anything is shown: what is not on record is not watched.
	if err := w.d.IAM.Audit(c.Context(), event(c, "device.watch.start", "device", w.device, detail)); err != nil {
		return nil, err
	}
	// Watching with what was said is reading a conversation.
	if w.content {
		err := w.d.IAM.Audit(c.Context(), event(c, "conversation.read", "device", w.device,
			map[string]any{"watch": w.id.String()}))
		if err != nil {
			return nil, err
		}
	}
	entries, err := tap.Open(c.Context(), w.d.Infra.Bus, w.d.Infra.Log, tap.Target{Tenant: w.tenant, Device: w.device, Content: w.content})
	if err != nil {
		return nil, err
	}
	opened = true
	return entries, nil
}

func (w *watch) serve(c *Call, d *Deps, entries *tap.Stream, row *ent.Device, running *atomic.Int64) func(http.ResponseWriter) {
	started := time.Now().UTC()
	return func(rw http.ResponseWriter) {
		ctx := c.Context()
		var why string
		defer func() {
			entries.Close()
			running.Add(-1)
			after, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			w.release(after)
			if why == "" {
				why = endServer // a panic
			}
			e := event(c, "device.watch.end", "device", w.device, map[string]any{"watch": w.id.String(),
				"content": w.content, "from": started.Format(time.RFC3339), "to": time.Now().UTC().Format(time.RFC3339),
				"reason": why})
			if err := d.IAM.Audit(after, e); err != nil {
				d.Infra.Log.Error("could not record the end of a watch", "error", err)
			}
		}()
		h := rw.Header()
		h.Set("Content-Type", "text/event-stream")
		// Proxies must pass each event on as it comes.
		h.Set("X-Accel-Buffering", "no")
		rw.WriteHeader(http.StatusOK)
		out := &eventStream{w: rw, rc: http.NewResponseController(rw)}
		maximum := maxWatch
		if d.MaxWatch > 0 {
			maximum = d.MaxWatch
		}
		why = w.run(ctx, out, entries, row.Online, maximum)
		if why != endClosed {
			_ = out.event("end", endBody{why})
		}
	}
}
