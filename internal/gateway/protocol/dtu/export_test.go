package dtu

import "github.com/hongheshan-svg/aiiot/internal/gateway/protocol"

// Address is where a started adapter listens.
func Address(a protocol.Adapter) string { return a.(*adapter).address() }
