// Package push is the contract for notifications to the phones of app users.
// Each channel is a driver that registers itself; which of them are used is set
// up in the console, under the push service.
package push

import (
	"context"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// The channels. A phone registers with one of them; the name is also that of the
// provider that serves it.
const (
	APNs  = "apns"  // iPhone
	FCM   = "fcm"   // Android abroad
	JPush = "jpush" // Android in China, an aggregator
)

// Channels lists them.
func Channels() []string { return []string{APNs, FCM, JPush} }

// Message is one notification to one phone.
type Message struct {
	// Token is a secret: never log it.
	Token       string
	Title, Body string
	// Data reaches the app with the notification.
	Data map[string]string
	// CollapseID makes a repeated sending replace the first one, where the
	// channel can do that. At most 64 bytes.
	CollapseID string
	// TTL is how long the channel may keep it for a phone that is off.
	TTL time.Duration
}

// Status says what became of a message.
type Status int

// The statuses.
const (
	// Sent: the channel accepted it.
	Sent Status = iota
	// InvalidToken: the token is of no use any more and is to be forgotten.
	InvalidToken
	// Retry: it may work later.
	Retry
	// Permanent: trying again cannot help.
	Permanent
	// NotConfigured: nothing is set up for the channel.
	NotConfigured
)

func (s Status) String() string {
	switch s {
	case Sent:
		return "sent"
	case InvalidToken:
		return "invalid_token"
	case Retry:
		return "retry"
	case Permanent:
		return "permanent"
	case NotConfigured:
		return "not_configured"
	}
	return "unknown"
}

// Result is the outcome of a Send.
type Result struct {
	Status Status
	// RetryAfter is what the channel asked for, zero if it did not say.
	RetryAfter time.Duration
	// Reason and Detail describe a failure. Detail is a code of the vendor,
	// never free text, so that it cannot quote a token or a key.
	Reason service.Reason
	Detail string
}

// Err is the failure of a result, nil if the message was accepted.
func (r Result) Err() error {
	if r.Status == Sent {
		return nil
	}
	reason := r.Reason
	if reason == "" {
		reason = service.Unknown
	}
	return &service.Failure{Reason: reason, Message: r.Detail}
}

// Sender sends notifications through one channel. It is safe for concurrent
// use.
type Sender interface {
	Send(ctx context.Context, m Message) Result
}

// Env is what drivers get besides their config.
type Env = driver.Env

// Config is what a driver is opened with.
type Config = service.Config

var drivers = driver.NewRegistry[Config, Sender]("push")

// Register makes a driver available to Open. It panics on a duplicate.
func Register(name string, f driver.Factory[Config, Sender]) { drivers.Register(name, f) }

// Open opens the named driver. It does not call the vendor.
func Open(ctx context.Context, name string, cfg Config, env Env) (Sender, error) {
	return drivers.Open(ctx, name, cfg, env)
}
