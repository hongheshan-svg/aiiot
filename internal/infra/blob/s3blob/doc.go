// Package s3blob will implement the S3-compatible blob driver.
package s3blob

import (
	"context"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

func init() {
	blob.Register(config.BlobS3, open)
}

func open(context.Context, config.Blob, blob.Env) (blob.Store, error) {
	return nil, driver.ErrNotImplemented
}
