package dtu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/modbus"
)

const (
	// writeTTL is how long a write may wait for the bus. It is shorter than the
	// platform waits for the answer, so that nothing is written after the caller
	// has been told that it failed for lack of time.
	writeTTL = 20 * time.Second
	// storeTimeout bounds the reading of the meter list.
	storeTimeout = 5 * time.Second
	// The unit addresses of Modbus.
	minUnit, maxUnit = 1, 247
)

var errBusy = errors.New("dtu: too many writes wait for the bus")

// Codes of the ServiceError with which a write is answered.
const (
	codeUnknownDevice   = "unknown_device"
	codeUnknownProperty = "unknown_property"
	codeReadOnly        = "read_only"
	codeInvalidValue    = "invalid_value"
	codeOutOfRange      = "out_of_range"
	codeException       = "exception"
	codeNoAnswer        = "no_answer"
	codeMismatch        = "mismatch"
	codeBusBusy         = "bus_busy"
)

// poller is the Modbus master of one gateway. Everything it holds belongs to its
// goroutine.
type poller struct {
	a       *adapter
	s       *session
	gateway uuid.UUID
	log     *slog.Logger
	link    linkSettings
	client  *modbus.Client

	meters map[string]*meter // by address
	reload time.Time         // when to read the list again
	warned map[string]bool
}

// meter is a device on the bus.
type meter struct {
	id      uuid.UUID
	address string
	unit    uint8
	raw     json.RawMessage // of the table, to see that it changed
	table   *table
	jobs    []*job

	silent  bool
	backoff time.Duration
	probeAt time.Time // while silent

	online *bool // what was last said
	said   time.Time
}

// job polls one group of one meter.
type job struct {
	group *group
	due   time.Time
	next  int // block of the running cycle
}

func (p *poller) run(ctx context.Context) {
	defer func() {
		if v := recover(); v != nil {
			p.log.Error("panic while polling", "panic", v)
			p.s.Close(core.ReasonInternal)
			return
		}
		// A connection that nobody polls must not stay open.
		if ctx.Err() == nil {
			p.log.Warn("polling stopped, closing the connection")
			p.s.Close(core.ReasonInternal)
		}
	}()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for ctx.Err() == nil {
		if !time.Now().Before(p.reload) {
			p.load(ctx)
		}
		// Writes go ahead of polls, one request after the other.
		select {
		case w := <-p.s.writes:
			if !p.handle(ctx, w) {
				return
			}
			continue
		default:
		}
		m, j, at := p.pick()
		if j != nil && !at.After(time.Now()) {
			if !p.step(ctx, m, j) {
				return
			}
			continue
		}
		wake := p.reload
		if j != nil && at.Before(wake) {
			wake = at
		}
		timer.Reset(time.Until(wake))
		select {
		case <-ctx.Done():
		case w := <-p.s.writes:
			if !p.handle(ctx, w) {
				return
			}
		case <-p.s.bus.notify: // keep-alives and noise between requests
			if p.client.Idle() != nil {
				return
			}
		case <-timer.C:
		}
	}
}

// pick returns the job that is due first: earliest deadline first, so that no
// meter waits for another one's next cycle. A silent meter has one job, its
// probe, at the time the back-off allows.
func (p *poller) pick() (*meter, *job, time.Time) {
	var best *meter
	var next *job
	var at time.Time
	for _, address := range slices.Sorted(maps.Keys(p.meters)) {
		m := p.meters[address]
		jobs := m.jobs
		if m.silent && len(jobs) > 0 {
			jobs = jobs[:1]
		}
		for _, j := range jobs {
			due := j.due
			if m.silent {
				due = m.probeAt
			}
			if next == nil || due.Before(at) {
				best, next, at = m, j, due
			}
		}
	}
	return best, next, at
}

// read sends one read request, again up to retries times if nothing usable comes
// back. A refusal by the meter is an answer and is not repeated.
func (p *poller) read(ctx context.Context, m *meter, s modbus.Span, retries int) (modbus.Response, error) {
	for attempt := 0; ; attempt++ {
		out, err := p.client.Do(m.unit, modbus.Request{Function: s.Function, Address: s.Address, Quantity: s.Quantity})
		if err == nil || attempt >= retries || ctx.Err() != nil || !unanswered(err) {
			return out, err
		}
	}
}

// unanswered: the request got no usable answer.
func unanswered(err error) bool {
	return errors.Is(err, modbus.ErrTimeout) || errors.Is(err, modbus.ErrCRC) ||
		errors.Is(err, modbus.ErrBadResponse) || errors.Is(err, modbus.ErrNoisy)
}

// step sends the next request of a job. It is false when the link is gone.
func (p *poller) step(ctx context.Context, m *meter, j *job) bool {
	block := j.group.blocks[j.next]
	retries := p.link.retries
	if m.silent {
		retries = 0
	}
	out, err := p.read(ctx, m, block.Span, retries)
	var exception *modbus.ExceptionError
	switch {
	case ctx.Err() != nil:
		return false
	case err == nil || errors.As(err, &exception):
	case unanswered(err):
		p.silence(ctx, m, err)
		return true
	default:
		return false
	}
	p.revive(ctx, m)
	report := core.PropertyReport{Sub: m.address, Values: map[string]json.RawMessage{}, At: time.Now().UTC()}
	for _, i := range block.Members {
		point := j.group.points[i]
		var value json.RawMessage
		if exception == nil {
			value, err = decodePoint(point, block, out)
		}
		if exception != nil || err != nil {
			if report.Quality == nil {
				report.Quality = map[string]core.Quality{}
			}
			report.Quality[point.id] = core.QualityBad
			continue
		}
		report.Values[point.id] = value
	}
	p.emit(ctx, report)

	if j.next++; j.next < len(j.group.blocks) {
		return true
	}
	j.next = 0
	now, due := time.Now(), j.due.Add(j.group.interval)
	if now.After(due) { // the cycle took longer than it has
		p.a.metrics.overruns.Inc()
		due = now
	}
	j.due = due
	return true
}

// decodePoint takes the value of a point out of the response to its block.
func decodePoint(p *point, block modbus.Block, r modbus.Response) (json.RawMessage, error) {
	at := int(p.span.Address - block.Address)
	if p.span.Function.Bits() {
		return json.Marshal(r.Bits[at])
	}
	return p.format.Decode(r.Registers[at : at+int(p.span.Quantity)])
}

// silence records that a meter does not answer, and backs off from it so that
// it does not take the bus from the others.
func (p *poller) silence(ctx context.Context, m *meter, err error) {
	if m.silent {
		m.backoff = min(2*m.backoff, p.link.backoffMax)
	} else {
		m.silent, m.backoff = true, p.link.backoffInitial
		p.log.Info("meter does not answer", "address", m.address, "error", err)
		report := core.PropertyReport{Sub: m.address, Values: map[string]json.RawMessage{},
			At: time.Now().UTC(), Quality: map[string]core.Quality{}}
		for _, point := range m.table.points {
			report.Quality[point.id] = core.QualityBad
		}
		p.emit(ctx, report)
		for _, j := range m.jobs {
			j.next = 0
		}
	}
	m.probeAt = time.Now().Add(m.backoff)
	p.presence(ctx, m, false)
}

// revive records that a meter has answered.
func (p *poller) revive(ctx context.Context, m *meter) {
	if m.silent {
		m.silent = false
		p.log.Info("meter answers again", "address", m.address)
		for _, j := range m.jobs {
			j.due = time.Now()
		}
	}
	p.presence(ctx, m, true)
}

// presence tells the runtime whether the meter answers. A change is told at
// once; the state is repeated now and then, because the runtime drops what
// concerns a device it does not know yet.
func (p *poller) presence(ctx context.Context, m *meter, online bool) {
	if m.online != nil && *m.online == online && time.Since(m.said) < p.a.cfg.ReloadInterval {
		return
	}
	m.online, m.said = &online, time.Now()
	p.emit(ctx, core.Presence{Sub: m.address, Online: online, At: m.said.UTC()})
}

func (p *poller) emit(ctx context.Context, m core.Message) {
	select {
	case p.s.msgs <- m:
	case <-ctx.Done():
	}
}

// load reads the meters behind the gateway and their products' tables. Those
// that are unchanged keep their state.
func (p *poller) load(ctx context.Context) {
	p.reload = time.Now().Add(p.a.cfg.ReloadInterval)
	query, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	devices, err := p.a.store.Client(query).Device.Query().Where(entdevice.ParentID(p.gateway)).WithProduct().All(query)
	if err != nil {
		if ctx.Err() == nil {
			p.log.Warn("could not read the meters behind the gateway", "error", err)
			p.reload = time.Now().Add(time.Second)
		}
		return
	}
	list := make(map[string]*meter, len(devices))
	for _, d := range devices {
		pr := d.Edges.Product
		if d.Status == entdevice.StatusDisabled || pr.Status != product.StatusActive || pr.Protocol != Name ||
			(d.Status == entdevice.StatusInactive && pr.Provisioning != category.ProvisioningPreregistered) {
			continue
		}
		if old := p.meters[d.Address]; old != nil && old.id == d.ID && bytes.Equal(old.raw, pr.ProtocolConfig) {
			list[d.Address] = old
			continue
		}
		unit, err := strconv.ParseUint(d.Address, 10, 8)
		if err != nil || unit < minUnit || unit > maxUnit || strconv.FormatUint(unit, 10) != d.Address {
			p.warn(d.ID.String(), "the address of a meter is not a Modbus unit from 1 to 247", nil)
			continue
		}
		t, err := parseProduct(pr.ProtocolConfig)
		if err != nil {
			p.warn(d.ID.String(), "the point table of a meter is unusable", err)
			continue
		}
		m := &meter{id: d.ID, address: d.Address, unit: uint8(unit), raw: pr.ProtocolConfig, table: t}
		now := time.Now()
		for i := range t.groups {
			m.jobs = append(m.jobs, &job{group: &t.groups[i], due: now})
		}
		list[d.Address] = m
	}
	p.meters = list
}

// warn logs a problem with a device once per session.
func (p *poller) warn(device, message string, err error) {
	if p.warned == nil {
		p.warned = map[string]bool{}
	}
	if p.warned[device+message] {
		return
	}
	p.warned[device+message] = true
	p.log.Warn(message, "meter", device, "error", err)
}

// handle carries out a property set and answers it. It is false when the link is
// gone.
func (p *poller) handle(ctx context.Context, w write) bool {
	reply := core.ServiceReply{ID: w.set.ID, Sub: w.set.Sub}
	result, failure, alive := p.write(ctx, w)
	if !alive {
		return false
	}
	reply.Error = failure
	if len(result) > 0 {
		if raw, err := json.Marshal(map[string]any{"values": result}); err == nil {
			reply.Result = raw
		}
	}
	p.emit(ctx, reply)
	return true
}

func failed(code, format string, a ...any) *core.ServiceError {
	return &core.ServiceError{Code: code, Message: fmt.Sprintf(format, a...)}
}

type planned struct {
	point     *point
	bit       bool     // of a coil or of a register
	registers []uint16 // of a number
}

// check refuses what the table does not allow, before anything is sent.
func check(t *table, values map[string]json.RawMessage) ([]planned, *core.ServiceError) {
	if len(values) == 0 {
		return nil, failed(codeInvalidValue, "no property to write")
	}
	var out []planned
	for _, id := range slices.Sorted(maps.Keys(values)) {
		v := values[id]
		p := t.byID[id]
		switch {
		case p == nil:
			return nil, failed(codeUnknownProperty, "the device has no property %q", id)
		case !p.writable:
			return nil, failed(codeReadOnly, "property %q is read-only", id)
		}
		w := planned{point: p}
		var err error
		if p.format.Type == modbus.Bool {
			if w.bit, err = modbus.ParseBool(v); err != nil {
				return nil, failed(codeInvalidValue, "property %q: %v", id, err)
			}
		} else {
			n, err := modbus.ParseNumber(v)
			if err != nil {
				return nil, failed(codeInvalidValue, "property %q: %v", id, err)
			}
			if (p.min != nil && n < *p.min) || (p.max != nil && n > *p.max) {
				return nil, failed(codeOutOfRange, "property %q: %s is outside its limits", id, v)
			}
			if w.registers, err = p.format.Encode(v); err != nil {
				return nil, failed(codeInvalidValue, "property %q: %v", id, err)
			}
		}
		out = append(out, w)
	}
	return out, nil
}

// write carries out the values one after the other and stops at the first that
// fails. It returns what was read back.
func (p *poller) write(ctx context.Context, w write) (result map[string]json.RawMessage, failure *core.ServiceError, alive bool) {
	if time.Since(w.at) > writeTTL {
		return nil, failed(codeBusBusy, "the bus was busy for too long: nothing was written"), true
	}
	m := p.meters[w.set.Sub]
	if m == nil { // perhaps added a moment ago
		p.load(ctx)
		m = p.meters[w.set.Sub]
	}
	if m == nil {
		return nil, failed(codeUnknownDevice, "there is no meter at address %q that can be written", w.set.Sub), true
	}
	list, failure := check(m.table, w.set.Values)
	if failure != nil {
		return nil, failure, true
	}
	result = map[string]json.RawMessage{}
	report := core.PropertyReport{Sub: m.address, Values: result}
	var done []string
	for _, item := range list {
		value, failure, alive := p.writeOne(ctx, m, item)
		if !alive {
			return nil, nil, false
		}
		if value != nil {
			result[item.point.id] = value
		}
		if failure != nil {
			if len(done) > 0 {
				failure.Message += "; written before that: " + strings.Join(done, ", ")
			}
			p.report(ctx, m, report)
			return result, failure, true
		}
		done = append(done, item.point.id)
	}
	p.report(ctx, m, report)
	return result, nil, true
}

// report passes on what a write has read back.
func (p *poller) report(ctx context.Context, m *meter, r core.PropertyReport) {
	if len(r.Values) == 0 {
		return
	}
	p.revive(ctx, m)
	r.At, r.Values = time.Now().UTC(), maps.Clone(r.Values)
	p.emit(ctx, r)
}

// writeOne writes a point and reads it back. value is what was read, if the
// meter answered; a write is never sent twice.
func (p *poller) writeOne(ctx context.Context, m *meter, w planned) (value json.RawMessage, failure *core.ServiceError, alive bool) {
	id, point := w.point.id, w.point
	var exception *modbus.ExceptionError
	// fail turns the error of a request into the answer.
	fail := func(what string, err error) (json.RawMessage, *core.ServiceError, bool) {
		switch {
		case ctx.Err() != nil:
			return nil, nil, false
		case errors.As(err, &exception):
			return nil, failed(codeException, "property %q: %s refused: exception %d (%s)",
				id, what, exception.Code, modbus.ExceptionName(exception.Code)), true
		case unanswered(err):
			return nil, failed(codeNoAnswer, "property %q: %s got no answer; it may or may not have been carried out", id, what), true
		}
		return nil, nil, false
	}
	req := modbus.Request{Function: point.write, Address: point.span.Address}
	switch {
	case point.span.Function.Bits():
		req.Bits = []bool{w.bit}
	case point.format.Type == modbus.Bool:
		// The other bits of the register are written as they were just read.
		out, err := p.read(ctx, m, point.span, p.link.retries)
		if err != nil {
			return fail("reading the register before the write", err)
		}
		req.Registers = []uint16{point.format.SetBit(out.Registers[0], w.bit)}
	default:
		req.Registers = w.registers
	}
	_, sent := p.client.Do(m.unit, req)
	// Without an answer the read-back tells what happened.
	if sent != nil && !unanswered(sent) {
		return fail("the write", sent)
	}
	out, err := p.read(ctx, m, point.span, p.link.retries)
	if err != nil {
		if sent != nil {
			return fail("the write", sent)
		}
		return fail("reading back", err)
	}
	var matches bool
	switch {
	case point.span.Function.Bits():
		value, matches = json.RawMessage(strconv.FormatBool(out.Bits[0])), out.Bits[0] == w.bit
	default:
		value, err = point.format.Decode(out.Registers)
		if point.format.Type == modbus.Bool {
			// Only the bit: the device may change the others by itself.
			matches = err == nil && string(value) == strconv.FormatBool(w.bit)
		} else {
			matches = slices.Equal(out.Registers, w.registers)
		}
		if err != nil {
			value = nil
		}
	}
	if !matches {
		read := string(value)
		if value == nil {
			read = fmt.Sprintf("registers %04x", out.Registers)
		}
		wrote := strconv.FormatBool(w.bit)
		if w.registers != nil {
			if v, err := point.format.Decode(w.registers); err == nil {
				wrote = string(v)
			}
		}
		return value, failed(codeMismatch, "property %q: wrote %s, read back %s", id, wrote, read), true
	}
	return value, nil, true
}
