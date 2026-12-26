package session

// What is switched off for many devices at once reaches the nodes once, and
// each looks at its own connections.

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

// recheckBatch connections are asked at a time, every recheckPause.
const (
	recheckBatch = 100
	recheckPause = 100 * time.Millisecond
)

func (r *Runtime) rechecks(m *bus.Msg) {
	var what downlink.Recheck
	if err := json.Unmarshal(m.Data, &what); err != nil {
		r.log.Warn("malformed request to recheck connections", "error", err)
		return
	}
	var named []*session
	r.mu.Lock()
	for s := range r.sessions {
		p := s.peer
		if p.Device.TenantID != what.Tenant || what.Gateway != uuid.Nil && p.Device.DeviceID != what.Gateway {
			continue
		}
		// A device behind a gateway may be of any product of the tenant.
		s.children.stale.Store(true)
		if what.Gateway == uuid.Nil && (what.Product == uuid.Nil || p.Product.ID == what.Product) {
			named = append(named, s)
		}
	}
	r.mu.Unlock()
	if len(named) == 0 {
		return
	}
	go func() {
		for batch := range slices.Chunk(named, recheckBatch) {
			for _, s := range batch {
				s.receive(renewRequest) // one that is gone by now ignores it
			}
			select {
			case <-time.After(recheckPause):
			case <-r.empty:
				return
			}
		}
	}()
}
