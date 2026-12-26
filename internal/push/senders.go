package push

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

// development is the provider that serves every channel in demo builds.
const development = "fake"

// Senders resolves channels from the push services that are set up, the
// tenant's own or the platform's. open opens their secrets.
func Senders(s *store.Store, open serviceconf.Opener, env channel.Env) Resolver {
	type opened struct {
		at     time.Time
		sender channel.Sender
	}
	var mu sync.Mutex
	cache := map[uuid.UUID]opened{}
	return func(ctx context.Context, name string) (channel.Sender, error) {
		sets, err := serviceconf.Load(ctx, s, service.Push)
		if err != nil {
			return nil, err
		}
		var row *ent.ProviderCredential
		for _, r := range sets[service.Push].Rows {
			if r.Provider == name && (row == nil || r.IsDefault || row.Provider != name) {
				row = r
			} else if r.Provider == development && row == nil {
				row = r
			}
		}
		if row == nil {
			return nil, nil
		}
		mu.Lock()
		defer mu.Unlock()
		if have, ok := cache[row.ID]; ok && have.at.Equal(row.UpdatedAt) {
			return have.sender, nil
		}
		cfg, err := serviceconf.Config(row, open)
		if err != nil {
			return nil, err
		}
		sender, err := channel.Open(ctx, row.Provider, cfg, env)
		if err != nil {
			return nil, err
		}
		cache[row.ID] = opened{row.UpdatedAt, sender}
		return sender, nil
	}
}
