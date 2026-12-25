package session

import (
	"context"
	"encoding/json"
	"errors"
	"maps"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

// Services implements capability.Session.
func (s *session) Services() []core.ServiceSpec {
	select {
	case <-s.ready:
	default: // own is not complete; what the device says is not known yet anyway
		return declared(s.peer.Product.Model)
	}
	var found []core.ServiceSpec
	known := false
	for _, h := range s.own {
		if source, ok := h.(capability.ServiceSource); ok {
			if list, ok := source.DiscoveredServices(); ok {
				found, known = append(found, list...), true
			}
		}
	}
	if !known {
		return declared(s.peer.Product.Model)
	}
	return s.peer.Product.Model.WithDiscovered(found).Services
}

// declared is the services of a model without those that depend on what the
// device has yet to report.
func declared(m core.ThingModel) []core.ServiceSpec {
	return m.WithDiscovered(nil).Services
}

// set has properties changed by whoever backs them: the first handler that does,
// or the protocol. Most sets go to one of them, as they are. One that is divided
// is worked through part by part; a part that fails does not keep the others
// from being tried, unless ctx has ended.
func (s *session) set(ctx context.Context, set core.PropertySet, handlers []capability.Handler) (core.ServiceReply, error) {
	type part struct {
		by     capability.PropertyHandler // nil for the protocol
		values map[string]json.RawMessage
	}
	var parts []*part
	left := maps.Clone(set.Values)
	for _, h := range handlers {
		by, ok := h.(capability.PropertyHandler)
		if !ok {
			continue
		}
		p := &part{by: by, values: map[string]json.RawMessage{}}
		for id, v := range left {
			if by.Backs(set.Sub, id) {
				p.values[id] = v
				delete(left, id)
			}
		}
		if len(p.values) > 0 {
			parts = append(parts, p)
		}
	}
	if len(left) > 0 || len(parts) == 0 {
		parts = append(parts, &part{values: left})
	}
	run := func(p *part) (core.ServiceReply, error) {
		one := set
		one.Values = p.values
		if p.by != nil {
			return p.by.SetProperties(ctx, one)
		}
		return s.exchange(ctx, set.ID, one)
	}
	if len(parts) == 1 {
		return run(parts[0])
	}
	taken := map[string]json.RawMessage{}
	var failure *core.ServiceError
	for i, p := range parts {
		reply, err := run(p)
		if i == 0 && errors.Is(err, core.ErrNotReady) {
			return core.ServiceReply{}, err // nothing was sent yet, so all of it can wait
		}
		if ctx.Err() != nil {
			return core.ServiceReply{}, ctx.Err()
		}
		if err != nil {
			code, text := commandFailure(s.code(err))
			reply.Error = &core.ServiceError{Code: code, Message: text}
		}
		if reply.Error != nil && failure == nil {
			failure = reply.Error
		}
		var result core.SetResult
		if len(reply.Result) > 0 && json.Unmarshal(reply.Result, &result) == nil && result.Values != nil {
			maps.Copy(taken, result.Values)
		} else if reply.Error == nil {
			maps.Copy(taken, p.values)
		}
	}
	result, err := json.Marshal(core.SetResult{Values: taken})
	return core.ServiceReply{Result: result, Error: failure}, err
}
