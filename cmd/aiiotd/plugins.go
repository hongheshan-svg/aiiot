package main

// Drivers, protocol adapters, capabilities, product categories and vendor
// adapters register themselves. Apart from plugins_demo.go, this is the only place that imports
// them.
import (
	_ "github.com/hongheshan-svg/aiiot/internal/capability/mcp"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/telemetry"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/doubao"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/anthropic"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/openaicompat"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/httpembed"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/doubao"
	_ "github.com/hongheshan-svg/aiiot/internal/category/aitoy"
	_ "github.com/hongheshan-svg/aiiot/internal/category/industrial"
	_ "github.com/hongheshan-svg/aiiot/internal/gateway/protocol/dtu"
	_ "github.com/hongheshan-svg/aiiot/internal/gateway/protocol/xiaozhi"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/blob/localblob"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/blob/s3blob"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/kv/memkv"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/kv/rediskv"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/notify/smtp"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/push/apns"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/push/fcm"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/push/jpush"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
)
