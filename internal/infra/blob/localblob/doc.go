// Package localblob will implement the local directory blob driver.
package localblob

import (
	"context"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

func init() {
	blob.Register(config.BlobLocal, open)
}

func open(context.Context, config.Blob, blob.Env) (blob.Store, error) {
	return nil, driver.ErrNotImplemented
}
