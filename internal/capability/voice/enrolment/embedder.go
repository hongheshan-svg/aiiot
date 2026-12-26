package enrolment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

// ErrNotConfigured: the tenant has no speaker service, its own or the
// platform's.
var ErrNotConfigured = errors.New("voiceprint: no speaker service is configured")

// Services is the Embedder of the tenant a context is bound to: the set-up of
// the speaker service that applies to it, its own before the platform's. It is
// safe for concurrent use.
type Services struct {
	store  *store.Store
	sealer *crypto.Sealer
	env    provider.Env

	mu     sync.Mutex
	opened map[uuid.UUID]openedService
}

type openedService struct {
	changed  time.Time
	embedder speaker.Embedder
}

// NewServices returns the Services of a deployment.
func NewServices(i *infra.Infra) *Services {
	s := &Services{store: i.Store, sealer: i.Sealer, env: driver.Env{Logger: i.Log}, opened: map[uuid.UUID]openedService{}}
	if i.Config != nil {
		s.env.NodeID, s.env.DataDir = i.Config.Node.ID, i.Config.DataDir
	}
	return s
}

func (s *Services) row(ctx context.Context) (*ent.ProviderCredential, error) {
	sets, err := serviceconf.Load(ctx, s.store, service.Speaker)
	if err != nil {
		return nil, err
	}
	if r := sets[service.Speaker].Default(); r != nil {
		return r, nil
	}
	return nil, ErrNotConfigured
}

// Configured reports whether the tenant has a speaker service. It does not ask
// the service anything.
func (s *Services) Configured(ctx context.Context) (bool, error) {
	_, err := s.row(ctx)
	if errors.Is(err, ErrNotConfigured) {
		return false, nil
	}
	return err == nil, err
}

func (s *Services) embedder(ctx context.Context) (speaker.Embedder, error) {
	r, err := s.row(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	o, ok := s.opened[r.ID]
	s.mu.Unlock()
	if ok && o.changed.Equal(r.UpdatedAt) {
		return o.embedder, nil
	}
	secret, err := credential.OpenFor(s.sealer, serviceconf.Owner(r), r.ID, r.Secret)
	if err != nil {
		return nil, fmt.Errorf("voiceprint: open the secret of the speaker service: %w", err)
	}
	raw, err := json.Marshal(r.Config)
	if err != nil {
		return nil, fmt.Errorf("voiceprint: settings of the speaker service: %w", err)
	}
	e, err := speaker.Open(ctx, r.Provider, provider.Config{Settings: raw, Secret: secret, Platform: r.TenantID == nil}, s.env)
	if err != nil {
		return nil, fmt.Errorf("voiceprint: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opened[r.ID] = openedService{r.UpdatedAt, e}
	return e, nil
}

// Model implements speaker.Embedder.
func (s *Services) Model(ctx context.Context) (speaker.Model, error) {
	e, err := s.embedder(ctx)
	if err != nil {
		return speaker.Model{}, err
	}
	return e.Model(ctx)
}

// Embed implements speaker.Embedder.
func (s *Services) Embed(ctx context.Context, a speaker.Audio) (speaker.Embedding, error) {
	e, err := s.embedder(ctx)
	if err != nil {
		return speaker.Embedding{}, err
	}
	return e.Embed(ctx, a)
}
