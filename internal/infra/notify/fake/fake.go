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
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Name is the driver name; File is the file it writes under the data directory.
const (
	Name = "fake"
	File = "dev-outbox.jsonl"
)

func init() {
	notify.RegisterSMS(Name, func(_ context.Context, _ notify.Config, env notify.Env) (notify.SMS, error) { return open(env) })
	notify.RegisterMail(Name, func(_ context.Context, _ notify.Config, env notify.Env) (notify.Mailer, error) { return open(env) })
	notify.RegisterPush(Name, func(_ context.Context, _ notify.Config, env notify.Env) (notify.Pusher, error) { return open(env) })
	for kind, title := range map[service.Kind]service.Text{
		service.SMS:   service.T("演示短信（写入文件）", "Demo text messages (written to a file)"),
		service.Email: service.T("演示邮件（写入文件）", "Demo mail (written to a file)"),
		service.Push:  service.T("演示推送（写入文件）", "Demo push (written to a file)"),
	} {
		service.Describe(service.Provider{Name: Name, Kinds: []service.Kind{kind}, Title: title, Testable: true,
			Purpose: service.T("不发送任何内容，只写入数据目录下的文件。仅用于开发。",
				"Delivers nothing and writes to a file under the data directory. For development only."),
			Fields: []service.Field{}})
	}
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

// Push implements notify.Pusher.
func (o *outbox) Push(_ context.Context, m notify.Push) error {
	return o.add(map[string]string{"token": m.Token, "title": m.Title, "body": m.Body})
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
