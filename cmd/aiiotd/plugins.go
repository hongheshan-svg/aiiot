package main

// Drivers register themselves. This is the only place that imports them.
import (
	_ "github.com/hongheshan-svg/aiiot/internal/infra/blob/localblob"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/blob/s3blob"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/kv/memkv"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/kv/rediskv"
)
