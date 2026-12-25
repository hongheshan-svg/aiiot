// Package memkv will implement the in-memory kv driver.
package memkv

import (
	"context"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

func init() {
	kv.Register(config.KVMemory, open)
}

func open(context.Context, config.KV, kv.Env) (kv.Store, error) {
	return nil, driver.ErrNotImplemented
}
