// Package serviceconf decides which set-up of an outside service applies to a
// tenant.
//
// A tenant's own set-ups of a kind come first. Only a tenant that has none of a
// kind uses the platform's, and only if the platform allows it: those cost the
// platform money. An own one that is switched off, broken or refused by the
// vendor still counts as the tenant's own, so nothing falls back to the
// platform's by itself.
package serviceconf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// Source says whose a set-up is.
type Source string

// The sources.
const (
	None     Source = ""
	Own      Source = "tenant"
	Platform Source = "platform"
)

// Set is what applies to a tenant for one kind.
type Set struct {
	Source Source
	// Rows are the usable set-ups, ordered by age. A tenant whose own are all
	// switched off has none, with Source Own.
	Rows []*ent.ProviderCredential
}

// Default is the set-up to use where nothing else chooses: the default one, or
// the oldest. Nil if there is none.
func (s Set) Default() *ent.ProviderCredential {
	for _, r := range s.Rows {
		if r.IsDefault {
			return r
		}
	}
	if len(s.Rows) == 0 {
		return nil
	}
	return s.Rows[0]
}

// Kind is the kind of the database for a kind of service.
func Kind(k service.Kind) providercredential.Kind { return providercredential.Kind(k) }

// Load returns what applies to the tenant that ctx is bound to, for each kind
// asked for. Vision falls back to the language model, the tenant's own of
// either before the platform's.
func Load(ctx context.Context, s *store.Store, kinds ...service.Kind) (map[service.Kind]Set, error) {
	if _, bound := tenancy.Tenant(ctx); !bound {
		return nil, errors.New("serviceconf: the context is not bound to a tenant")
	}
	want := map[providercredential.Kind]bool{}
	for _, k := range kinds {
		want[Kind(k)] = true
		if k == service.Vision {
			want[providercredential.KindLlm] = true
		}
	}
	list := make([]providercredential.Kind, 0, len(want))
	for k := range want {
		list = append(list, k)
	}
	c := s.Client(ctx)
	own, err := c.ProviderCredential.Query().Where(providercredential.KindIn(list...)).
		Order(providercredential.ByID()).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("serviceconf: load the tenant's services: %w", err)
	}
	sets := map[providercredential.Kind]Set{}
	for _, r := range own {
		set := sets[r.Kind]
		set.Source = Own
		if r.Enabled {
			set.Rows = append(set.Rows, r)
		}
		sets[r.Kind] = set
	}
	missing := slices.DeleteFunc(slices.Clone(list), func(k providercredential.Kind) bool { return sets[k].Source == Own })
	if len(missing) > 0 {
		t, err := c.Tenant.Query().Only(ctx)
		if err != nil {
			return nil, fmt.Errorf("serviceconf: load the tenant: %w", err)
		}
		if t.PlatformServices {
			rows, err := PlatformRows(ctx, s, missing...)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				set := sets[r.Kind]
				set.Source = Platform
				set.Rows = append(set.Rows, r)
				sets[r.Kind] = set
			}
		}
	}
	out := map[service.Kind]Set{}
	for _, k := range kinds {
		set := sets[Kind(k)]
		if k == service.Vision {
			language := sets[providercredential.KindLlm]
			if set.Source != Own && (language.Source == Own || set.Source == None) {
				set = language
			}
		}
		out[k] = set
	}
	return out, nil
}

// PlatformRows reads the platform's switched-on set-ups of the kinds, ordered by
// age. It does not ask whether anybody may use them.
func PlatformRows(ctx context.Context, s *store.Store, kinds ...providercredential.Kind) ([]*ent.ProviderCredential, error) {
	ctx = tenancy.Bypass(ctx, tenancy.ServiceDefaults)
	rows, err := s.Client(ctx).ProviderCredential.Query().
		Where(providercredential.TenantIDIsNil(), providercredential.KindIn(kinds...), providercredential.Enabled(true)).
		Order(providercredential.ByID()).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("serviceconf: load the platform's services: %w", err)
	}
	return rows, nil
}

// Owner is the tenant of a set-up, uuid.Nil for one of the platform.
func Owner(r *ent.ProviderCredential) uuid.UUID {
	if r.TenantID == nil {
		return uuid.Nil
	}
	return *r.TenantID
}

// Opener opens the sealed secret of a set-up.
type Opener func(r *ent.ProviderCredential) (string, error)

// Config is what the provider of a set-up is opened with.
func Config(r *ent.ProviderCredential, open Opener) (service.Config, error) {
	raw, err := json.Marshal(r.Config)
	if err != nil {
		return service.Config{}, fmt.Errorf("serviceconf: settings of %s: %w", r.ID, err)
	}
	var secret string
	if len(r.Secret) > 0 {
		if open == nil {
			return service.Config{}, errors.New("serviceconf: no way to open secrets is configured")
		}
		if secret, err = open(r); err != nil {
			return service.Config{}, err
		}
	}
	return service.Config{Settings: raw, Secret: secret, Platform: r.TenantID == nil}, nil
}
