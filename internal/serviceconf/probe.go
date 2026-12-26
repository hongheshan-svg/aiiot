package serviceconf

import (
	"context"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// ProbeInput is what a connection test may be given besides the set-up.
type ProbeInput struct {
	// To is who receives a test message: a mail address, a phone number or a
	// push token.
	To string
	// Voice is the voice to synthesise with; empty uses the provider's sample
	// voice.
	Voice    string
	Language string
	// Audio is the operator's own recording, mono at 16 kHz; empty uses a
	// built-in sample.
	Audio []int16
}

// ProbeResult is what a connection test found.
type ProbeResult struct {
	// Reason is empty when the test passed. Message is what the service said,
	// cleaned of the secret and bounded.
	Reason   service.Reason
	Message  string
	Duration time.Duration
	// First and TooSlow are as in TryStage.
	First   time.Duration
	TooSlow bool
	// Text is what was recognised or answered.
	Text string
	// Audio is what was synthesised, mono at 16 kHz.
	Audio []int16
}

// ProbeNotify tests a set-up for text messages, mail or notifications by
// sending one message.
func ProbeNotify(ctx context.Context, kind service.Kind, name string, cfg service.Config, env notify.Env, in ProbeInput) error {
	invalid := func(err error) error { return &service.Failure{Reason: service.Invalid, Err: err} }
	if in.To == "" {
		return invalid(nil)
	}
	switch kind {
	case service.Email:
		d, err := notify.OpenMail(ctx, name, cfg, env)
		if err != nil || d == nil {
			return invalid(err)
		}
		return d.Send(ctx, notify.Mail{To: in.To, Locale: in.Language, Subject: "Test message / 测试邮件",
			Text: "This is a test of the mail settings.\n这是一封邮件配置测试。\n"})
	case service.SMS:
		d, err := notify.OpenSMS(ctx, name, cfg, env)
		if err != nil || d == nil {
			return invalid(err)
		}
		return d.SendCode(ctx, notify.Code{Phone: in.To, Code: "000000", TTL: 5 * time.Minute, Locale: in.Language,
			Text: "Test 000000"})
	case service.Push:
		d, err := push.Open(ctx, name, cfg, env)
		if err != nil {
			return invalid(err)
		}
		return d.Send(ctx, push.Message{Token: in.To, Title: "Test", Body: "Test"}).Err()
	}
	return invalid(nil)
}
