// Package fake is the development sender: it delivers nothing and appends each
// message to a file under the data directory, where a developer reads the code.
// It is linked into demo builds only, never into the normal binary.
package fake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
)

// Name is the driver name; File is the file it writes under the data directory.
const (
	Name = "fake"
	File = "dev-outbox.jsonl"
)

func init() {
	notify.RegisterSMS(Name, func(_ context.Context, env notify.Env) (notify.SMS, error) { return open(env) })
	notify.RegisterMail(Name, func(_ context.Context, env notify.Env) (notify.Mailer, error) { return open(env) })
}

type outbox struct {
	mu   sync.Mutex
	path string
}

func open(env notify.Env) (*outbox, error) {
	if env.DataDir == "" {
		return nil, errors.New("fake sender: no data directory")
	}
	o := &outbox{path: filepath.Join(env.DataDir, File)}
	if env.Logger != nil {
		env.Logger.Warn("development sender: nothing is delivered, messages are written to a file", "file", o.path)
	}
	return o, nil
}

func (o *outbox) SendCode(_ context.Context, m notify.Code) error {
	return o.add(map[string]string{"phone": m.Phone, "code": m.Code, "text": m.Text})
}

func (o *outbox) Send(_ context.Context, m notify.Mail) error {
	return o.add(map[string]string{"to": m.To, "subject": m.Subject, "text": m.Text})
}

func (o *outbox) add(entry map[string]string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	f, err := os.OpenFile(o.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("fake sender: %w", err)
	}
	return errors.Join(json.NewEncoder(f).Encode(entry), f.Close())
}
