package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
)

// The codes of a core.ServiceError for what a device answers.
const (
	codeInvalidArguments = "invalid_arguments"
	codeToolFailed       = "tool_failed"
)

// Outcomes; metric labels.
const (
	outcomeOK          = "ok"
	outcomeFailed      = "failed"
	outcomeUnsupported = "unsupported" // the device has no MCP
	outcomeNoReply     = "no_reply"    // it timed out or the connection ended
)

// maxError bounds the text of a failure from the device, in bytes.
const maxError = 1 << 10

// handler is the MCP client of one session.
type handler struct {
	c      *Capability
	s      capability.Session
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	// properties are those that the thing model backs with a service.
	properties []core.Property

	settled chan struct{} // closed when the first discovery has ended, either way

	mu sync.Mutex
	// stale: the properties may have changed since they were last read. busy: a
	// goroutine is running that will look. There is none while nothing changes,
	// which is nearly always: an idle device costs no stack here.
	stale, busy bool
	lastID      int64
	pending     map[int64]chan message
	services    []core.ServiceSpec // nil until known
	failure     error              // of the last discovery
	// changes counts the beginnings and ends of calls that may change a
	// property, so that a reading that overlaps with one is not believed.
	changes int
	// changing is how many of them run.
	changing int
}

func (h *handler) recover() {
	if v := recover(); v != nil {
		h.s.Log().Error("panic in the MCP client", "panic", v, "stack", string(debug.Stack()))
		h.s.Close(core.ReasonInternal)
	}
}

// run discovers the tools, and then keeps the properties up to date.
func (h *handler) run() {
	var list []core.ServiceSpec
	for delay := h.c.opts.RetryDelay; ; delay = min(2*delay, 20*h.c.opts.RetryDelay) {
		var err error
		list, err = h.discover()
		h.mu.Lock()
		first := h.failure == nil
		h.failure = err
		if err == nil {
			h.services = list
		}
		h.mu.Unlock()
		if first {
			close(h.settled)
		}
		if err == nil {
			break
		}
		if h.ctx.Err() != nil {
			return
		}
		if errors.Is(err, core.ErrUnsupported) {
			h.c.discoveries.WithLabelValues(outcomeUnsupported).Inc()
			if err := device.ForgetServices(h.ctx, h.c.store, h.s.Device().DeviceID); err != nil && h.ctx.Err() == nil {
				h.s.Log().Warn("could not forget the tools of the device", "error", err)
			}
			return
		}
		h.c.discoveries.WithLabelValues(outcomeFailed).Inc()
		if first {
			h.s.Log().Warn("could not find out the tools of the device; trying again later", "error", err)
		}
		select {
		case <-time.After(delay):
		case <-h.ctx.Done():
			return
		}
	}
	h.c.discoveries.WithLabelValues(outcomeOK).Inc()
	// Beside the readings, which are for a user who waits.
	h.wg.Go(func() {
		defer h.recover()
		if err := device.SaveServices(h.ctx, h.c.store, h.s.Device().DeviceID, list); err != nil && h.ctx.Err() == nil {
			h.s.Log().Warn("could not save the tools of the device", "error", err)
		}
	})
	h.keepUp()
}

// keepUp reads the properties, again and after a while for as long as they may
// have changed meanwhile. The caller holds busy.
func (h *handler) keepUp() {
	for {
		h.read()
		h.mu.Lock()
		if !h.stale {
			h.busy = false
			h.mu.Unlock()
			return
		}
		h.mu.Unlock()
		if !h.pause() {
			return
		}
	}
}

// pause waits before the next reading, which covers what has changed until then.
// It is false if the session has ended.
func (h *handler) pause() bool {
	select {
	case <-time.After(h.c.opts.RefreshDelay):
	case <-h.ctx.Done():
		return false
	}
	h.mu.Lock()
	h.stale = false
	h.mu.Unlock()
	return true
}

// Handle implements capability.Handler.
func (h *handler) Handle(_ context.Context, m core.Message) {
	if m, ok := m.(core.MCP); ok {
		h.receive(m.Payload)
	}
}

// Close implements capability.Handler.
func (h *handler) Close() {
	h.mu.Lock()
	h.cancel() // under the lock: refresh starts nothing afterwards
	h.mu.Unlock()
	h.wg.Wait()
}

// DiscoveredServices implements capability.ServiceSource.
func (h *handler) DiscoveredServices() ([]core.ServiceSpec, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.services, h.services != nil
}

// ready waits until it is known what tools the device has. The error is
// core.ErrNotReady, with the reason, if that takes too long or has failed. A
// device without MCP is ready, and has none.
func (h *handler) ready(ctx context.Context) error {
	select {
	case <-h.settled:
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", core.ErrNotReady, ctx.Err())
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.failure != nil && !errors.Is(h.failure, core.ErrUnsupported) {
		return fmt.Errorf("%w: %w", core.ErrNotReady, h.failure)
	}
	return nil
}

// has reports whether the device has the tool, as far as is known.
func (h *handler) has(name string) bool {
	list, _ := h.DiscoveredServices()
	return slices.ContainsFunc(list, func(s core.ServiceSpec) bool { return s.ID == name })
}

// CallService implements capability.ServiceHandler for the tools of the device.
func (h *handler) CallService(ctx context.Context, call core.ServiceCall) (core.ServiceReply, bool, error) {
	if call.Sub != "" {
		return core.ServiceReply{}, false, nil
	}
	if err := h.ready(ctx); err != nil {
		// What the product declares as something else than a tool does not
		// depend on the tools.
		if s, ok := h.s.Product().Model.Service(call.Service); ok && s.Source != core.SourceMCP && ctx.Err() == nil {
			return core.ServiceReply{}, false, nil
		}
		return core.ServiceReply{}, false, err
	}
	if !h.has(call.Service) {
		return core.ServiceReply{}, false, nil
	}
	reply, err := h.call(ctx, call.Service, call.Arguments)
	return reply, true, err
}

// Backs implements capability.PropertyHandler. It goes by the thing model alone:
// whether the device has the tool may not be known yet.
func (h *handler) Backs(sub, property string) bool {
	return sub == "" && slices.ContainsFunc(h.properties, func(p core.Property) bool { return p.ID == property && p.Write != nil })
}

// SetProperties implements capability.PropertyHandler. Each value is a call of
// its own; one that the device refuses does not keep the others from being set.
func (h *handler) SetProperties(ctx context.Context, set core.PropertySet) (core.ServiceReply, error) {
	if err := h.ready(ctx); err != nil {
		return core.ServiceReply{}, err
	}
	taken := map[string]json.RawMessage{}
	var failure *core.ServiceError
	for _, id := range slices.Sorted(maps.Keys(set.Values)) {
		i := slices.IndexFunc(h.properties, func(p core.Property) bool { return p.ID == id })
		if i < 0 || h.properties[i].Write == nil {
			return core.ServiceReply{}, core.ErrUnsupported // Backs has said so
		}
		w := h.properties[i].Write
		refused := &core.ServiceError{Code: core.CodeUnsupported, Message: "the device has no tool " + strconv.Quote(w.Service)}
		if h.has(w.Service) {
			arguments, err := json.Marshal(map[string]json.RawMessage{w.Argument: set.Values[id]})
			if err != nil {
				return core.ServiceReply{}, err
			}
			reply, err := h.call(ctx, w.Service, arguments)
			if err != nil {
				return core.ServiceReply{}, err
			}
			refused = reply.Error
		}
		if refused == nil {
			taken[id] = set.Values[id]
		} else if failure == nil {
			failure = &core.ServiceError{Code: refused.Code, Message: "property " + strconv.Quote(id) + ": " + refused.Message}
		}
	}
	raw, err := json.Marshal(core.SetResult{Values: taken})
	return core.ServiceReply{Result: raw, Error: failure}, err
}

// call runs a tool. Firmware takes calls in the order in which they arrive, so
// several may be under way. A call is never repeated: without a reply nobody
// knows whether the device has done it.
func (h *handler) call(ctx context.Context, name string, arguments json.RawMessage) (reply core.ServiceReply, err error) {
	if len(arguments) == 0 {
		arguments = json.RawMessage(`{}`)
	}
	if err := ctx.Err(); err != nil {
		return core.ServiceReply{}, err
	}
	if !h.reads(name) {
		h.change(1)
		defer h.change(-1)
	}
	outcome := outcomeOK
	defer func() { h.c.calls.WithLabelValues(outcome).Inc() }()
	raw, err := h.request(ctx, "tools/call", struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}{name, arguments})
	if refused, ok := errors.AsType[*rpcError](err); ok {
		outcome = outcomeFailed
		code := codeToolFailed
		if refused.Code == -32602 {
			code = codeInvalidArguments
		}
		return core.ServiceReply{Error: &core.ServiceError{Code: code, Message: truncate(refused.Message, maxError)}}, nil
	}
	if err != nil {
		outcome = outcomeNoReply
		if errors.Is(err, core.ErrLinkNotEncrypted) {
			outcome = outcomeFailed
		}
		return core.ServiceReply{}, err
	}
	value, failed, err := result(raw)
	if err != nil || failed {
		outcome = outcomeFailed
		text := "the device sent a result that cannot be read"
		if err == nil && json.Unmarshal(value, &text) != nil {
			text = string(value)
		}
		return core.ServiceReply{Error: &core.ServiceError{Code: codeToolFailed, Message: truncate(text, maxError)}}, nil
	}
	h.written(name, arguments)
	return core.ServiceReply{Result: value}, nil
}

// change notes the beginning (1) or the end (-1) of a call that may change a
// property.
func (h *handler) change(by int) {
	h.mu.Lock()
	h.changes++
	h.changing += by
	h.mu.Unlock()
	if by < 0 {
		h.refresh()
	}
}

// refresh has the properties read again after a while.
func (h *handler) refresh() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stale = true
	if h.busy || h.ctx.Err() != nil {
		return
	}
	h.busy = true
	h.wg.Go(func() {
		defer h.recover()
		if h.pause() {
			h.keepUp()
		}
	})
}

// reads reports whether a property is read with the service, which then does not
// change anything.
func (h *handler) reads(service string) bool {
	return slices.ContainsFunc(h.properties, func(p core.Property) bool { return p.Read != nil && p.Read.Service == service })
}

// written reports what a successful call has set, whoever made it. The device
// has confirmed the value; the reading that follows corrects it if the device
// has made something else of it.
func (h *handler) written(service string, arguments json.RawMessage) {
	var values map[string]json.RawMessage
	if json.Unmarshal(arguments, &values) != nil {
		return
	}
	report := map[string]json.RawMessage{}
	for _, p := range h.properties {
		if p.Write == nil || p.Write.Service != service {
			continue
		}
		if v, ok := values[p.Write.Argument]; ok && string(v) != "null" {
			report[p.ID] = v
		}
	}
	h.report(report)
}

func (h *handler) report(values map[string]json.RawMessage) {
	if len(values) == 0 {
		return
	}
	if err := h.s.Report(core.PropertyReport{Values: values, At: time.Now().UTC()}); err != nil && h.ctx.Err() == nil {
		h.s.Log().Warn("could not report properties", "error", err)
		h.refresh()
	}
}

// read reads every property that is backed by a service, each service once.
func (h *handler) read() {
	var done []string
	for _, p := range h.properties {
		if p.Read == nil || slices.Contains(done, p.Read.Service) {
			continue
		}
		done = append(done, p.Read.Service)
		if !h.has(p.Read.Service) {
			continue
		}
		h.mu.Lock()
		before, changing := h.changes, h.changing
		h.mu.Unlock()
		if changing > 0 {
			return // its end asks for a new reading
		}
		ctx, cancel := context.WithTimeout(h.ctx, h.c.opts.RequestTimeout)
		reply, err := h.call(ctx, p.Read.Service, nil)
		cancel()
		switch {
		case h.ctx.Err() != nil:
			return
		case errors.Is(err, core.ErrLinkNotEncrypted):
			return // the session has logged it, and the others would meet the same
		case err == nil && reply.Error != nil:
			err = reply.Error
		}
		if err != nil {
			h.s.Log().Warn("could not read properties", "service", p.Read.Service, "error", err)
			continue
		}
		h.mu.Lock()
		overtaken := h.changes != before
		h.mu.Unlock()
		if overtaken {
			return // likewise
		}
		values := map[string]json.RawMessage{}
		for _, q := range h.properties {
			if q.Read == nil || q.Read.Service != p.Read.Service {
				continue
			}
			if v, ok := lookup(reply.Result, q.Read.Path); ok && string(v) != "null" {
				values[q.ID] = v
			}
		}
		h.report(values)
	}
}

var unescape = strings.NewReplacer("~1", "/", "~0", "~")

// lookup follows a JSON Pointer and keeps the value as the device wrote it.
func lookup(raw json.RawMessage, pointer string) (json.RawMessage, bool) {
	if pointer == "" {
		return raw, true
	}
	for part := range strings.SplitSeq(pointer[1:], "/") {
		var object map[string]json.RawMessage
		var list []json.RawMessage
		if json.Unmarshal(raw, &object) == nil && object != nil {
			v, ok := object[unescape.Replace(part)]
			if !ok {
				return nil, false
			}
			raw = v
			continue
		}
		i, err := strconv.Atoi(part)
		if err != nil || json.Unmarshal(raw, &list) != nil || i < 0 || i >= len(list) {
			return nil, false
		}
		raw = list[i]
	}
	return raw, true
}
