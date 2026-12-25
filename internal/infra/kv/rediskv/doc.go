// Package rediskv will implement the Redis kv driver.
package rediskv

import (
	"context"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

func init() {
	kv.Register(config.KVRedis, open)
}

func open(context.Context, config.KV, kv.Env) (kv.Store, error) {
	return nil, driver.ErrNotImplemented
}
