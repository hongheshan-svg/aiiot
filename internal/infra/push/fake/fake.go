// Package fake is the development sender of notifications: it delivers nothing
// and appends each message to a file under the data directory. It serves every
// channel that has no set-up of its own. It is linked into demo builds only.
package fake

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Name is the provider name; File is the file it writes under the data
// directory.
const (
	Name = "fake"
	File = "dev-push.jsonl"
)

var mu sync.Mutex

func init() {
	push.Register(Name, func(_ context.Context, _ push.Config, env push.Env) (push.Sender, error) {
		if env.DataDir == "" {
			return nil, errors.New("fake push: no data directory")
		}
		if env.Logger != nil {
			env.Logger.Warn("development sender: nothing is delivered, notifications are written to a file")
		}
		return outbox(filepath.Join(env.DataDir, File)), nil
	})
	service.Describe(service.Provider{Name: Name, Kinds: []service.Kind{service.Push}, Testable: true,
		Title: service.T("演示推送（写入文件）", "Demo push (written to a file)"),
		Purpose: service.T("不发送任何内容，只写入数据目录下的文件。仅用于开发。",
			"Delivers nothing and writes to a file under the data directory. For development only."),
		Fields: []service.Field{}})
}

type outbox string

// Send implements push.Sender. The token is not written.
func (o outbox) Send(_ context.Context, m push.Message) push.Result {
	mu.Lock()
	defer mu.Unlock()
	f, err := os.OpenFile(string(o), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		err = errors.Join(json.NewEncoder(f).Encode(map[string]any{"title": m.Title, "body": m.Body, "data": m.Data}), f.Close())
	}
	if err != nil {
		return push.Result{Status: push.Retry, Reason: service.Unavailable}
	}
	return push.Result{Status: push.Sent}
}
