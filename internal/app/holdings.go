package app

import "sync"

// Holdings says which device connections this process holds, for the roles that
// do not hold connections themselves. The zero value holds nothing, and a nil
// one may be used.
type Holdings struct {
	mu      sync.Mutex
	sources []func() []string
}

// Add registers something that holds connections; source returns their ids.
func (h *Holdings) Add(source func() []string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sources = append(h.sources, source)
}

// Held returns the ids of the connections that are open now.
func (h *Holdings) Held() map[string]struct{} {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	sources := h.sources
	h.mu.Unlock()
	held := map[string]struct{}{}
	for _, source := range sources {
		for _, id := range source() {
			held[id] = struct{}{}
		}
	}
	return held
}
