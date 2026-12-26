package serviceconf

import (
	"context"
	"errors"

	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
)

// ErrNotConfigured: no set-up of the kind applies to the tenant.
var ErrNotConfigured = errors.New("serviceconf: the service is not configured")

// Sender sends text messages and mail through whatever is set up for the tenant
// a call is bound to.
type Sender struct {
	Store *store.Store
	Open  Opener
	Env   notify.Env
	// FallbackSMS serves a tenant for which nothing is set up: the development
	// sender that the server's configuration names.
	FallbackSMS notify.SMS
}

var (
	_ notify.SMS    = (*Sender)(nil)
	_ notify.Mailer = (*Sender)(nil)
)

// find returns the driver and its config; name is empty where the fallback is
// to serve.
func (s *Sender) find(ctx context.Context, kind service.Kind, fallback bool) (name string, cfg service.Config, err error) {
	sets, err := Load(ctx, s.Store, kind)
	if err != nil {
		return "", cfg, err
	}
	set := sets[kind]
	row := set.Default()
	switch {
	case row != nil:
		cfg, err = Config(row, s.Open)
		return row.Provider, cfg, err
	case set.Source == None && fallback:
		return "", cfg, nil
	}
	return "", cfg, ErrNotConfigured
}

// SMSAvailable reports whether a text message can be sent for the tenant.
func (s *Sender) SMSAvailable(ctx context.Context) bool {
	sets, err := Load(ctx, s.Store, service.SMS)
	if err != nil {
		return false
	}
	set := sets[service.SMS]
	return set.Default() != nil || set.Source == None && s.FallbackSMS != nil
}

// SendCode implements notify.SMS.
func (s *Sender) SendCode(ctx context.Context, m notify.Code) error {
	name, cfg, err := s.find(ctx, service.SMS, s.FallbackSMS != nil)
	if err != nil {
		return err
	}
	if name == "" {
		return s.FallbackSMS.SendCode(ctx, m)
	}
	driver, err := notify.OpenSMS(ctx, name, cfg, s.Env)
	if err != nil {
		return err
	}
	return driver.SendCode(ctx, m)
}

// Send implements notify.Mailer.
func (s *Sender) Send(ctx context.Context, m notify.Mail) error {
	name, cfg, err := s.find(ctx, service.Email, false)
	if err != nil {
		return err
	}
	driver, err := notify.OpenMail(ctx, name, cfg, s.Env)
	if err != nil {
		return err
	}
	return driver.Send(ctx, m)
}
