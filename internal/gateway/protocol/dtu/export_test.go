package dtu

import "github.com/hongheshan-svg/aiiot/internal/gateway/protocol"

// Address is where a started adapter listens.
func Address(a protocol.Adapter) string { return a.(*adapter).address() }

// TLSAddress is where a started adapter listens with TLS.
func TLSAddress(a protocol.Adapter) string {
	x := a.(*adapter)
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.secure.Addr().String()
}
