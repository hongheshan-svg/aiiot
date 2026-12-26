// Package notify is the contract for sending text messages and mail; package
// push is the one for notifications on phones. Vendors differ by region, so each is a driver that registers
// itself; which one is used is set up in the console.
package notify

import (
	"context"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Code is a verification code to deliver by text message. Vendors that only
// send approved templates use the fields; the others send Text.
type Code struct {
	Phone string // E.164
	Code  string // a secret: never log it
	TTL   time.Duration
	// Locale is the BCP 47 language of the recipient.
	Locale string
	// Text is the whole message in that language. It holds the code.
	Text string
}

// SMS sends text messages. It is safe for concurrent use.
type SMS interface {
	// SendCode returns once the provider has accepted the message.
	SendCode(ctx context.Context, m Code) error
}

// Mail is one message to deliver.
type Mail struct {
	To            string
	Locale        string
	Subject, Text string
}

// Mailer sends mail. It is safe for concurrent use.
type Mailer interface {
	Send(ctx context.Context, m Mail) error
}

// Env is what drivers get besides their config.
type Env = driver.Env

// Config is what a driver is opened with.
type Config = service.Config

var (
	smsDrivers  = driver.NewRegistry[Config, SMS]("sms")
	mailDrivers = driver.NewRegistry[Config, Mailer]("email")
)

// RegisterSMS makes a driver available to OpenSMS. It panics on a duplicate.
func RegisterSMS(name string, f driver.Factory[Config, SMS]) { smsDrivers.Register(name, f) }

// RegisterMail makes a driver available to OpenMail. It panics on a duplicate.
func RegisterMail(name string, f driver.Factory[Config, Mailer]) { mailDrivers.Register(name, f) }

// OpenSMS opens the named driver. An empty name means none: it returns nil, and
// whatever needs text messages is then unavailable.
func OpenSMS(ctx context.Context, name string, cfg Config, env Env) (SMS, error) {
	if name == "" {
		return nil, nil
	}
	return smsDrivers.Open(ctx, name, cfg, env)
}

// OpenMail is OpenSMS for mail.
func OpenMail(ctx context.Context, name string, cfg Config, env Env) (Mailer, error) {
	if name == "" {
		return nil, nil
	}
	return mailDrivers.Open(ctx, name, cfg, env)
}
