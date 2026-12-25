// Package notify is the contract for sending text messages and mail. Vendors
// differ by region, so both are drivers that register themselves; which one a
// deployment uses is configuration.
package notify

import (
	"context"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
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

// Env is what drivers get besides their name.
type Env = driver.Env

var (
	smsDrivers  = driver.NewRegistry[struct{}, SMS]("sms")
	mailDrivers = driver.NewRegistry[struct{}, Mailer]("email")
)

// RegisterSMS makes a driver available to OpenSMS. It panics on a duplicate.
func RegisterSMS(name string, f func(ctx context.Context, env Env) (SMS, error)) {
	smsDrivers.Register(name, func(ctx context.Context, _ struct{}, env Env) (SMS, error) { return f(ctx, env) })
}

// RegisterMail makes a driver available to OpenMail. It panics on a duplicate.
func RegisterMail(name string, f func(ctx context.Context, env Env) (Mailer, error)) {
	mailDrivers.Register(name, func(ctx context.Context, _ struct{}, env Env) (Mailer, error) { return f(ctx, env) })
}

// OpenSMS opens the named driver. An empty name means none: it returns nil, and
// whatever needs text messages is then unavailable.
func OpenSMS(ctx context.Context, name string, env Env) (SMS, error) {
	if name == "" {
		return nil, nil
	}
	return smsDrivers.Open(ctx, name, struct{}{}, env)
}

// OpenMail is OpenSMS for mail.
func OpenMail(ctx context.Context, name string, env Env) (Mailer, error) {
	if name == "" {
		return nil, nil
	}
	return mailDrivers.Open(ctx, name, struct{}{}, env)
}
