//go:build demo

package main

// The development sender of text messages and mail: it writes them to a file
// instead of delivering them. Use it with sms.driver: fake. It must never be in
// a production binary.
import (
	_ "github.com/hongheshan-svg/aiiot/internal/infra/notify/fake"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/push/fake"
)
