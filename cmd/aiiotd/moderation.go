package main

import (
	"context"
	"fmt"
	"os"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/enrolment"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/moderation"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

// appAPIOptions gives the app API the content moderation of the voice
// capability: the texts that a parent enters are heard by the child too. It
// also gives it the sealing and opening of the secrets of services, which the
// pipeline opens too, and how to test them.
func appAPIOptions(inf *infra.Infra) ([]api.Option, error) {
	dir := inf.Config.Voice.WordsDir
	var keywords *moderation.Keywords
	var err error
	if dir != "" {
		// os.DirFS reports a missing directory as an empty one.
		if _, err := os.Stat(dir); err != nil {
			return nil, fmt.Errorf("voice.words_dir: %w", err)
		}
		keywords, err = moderation.NewKeywords(os.DirFS(dir))
	} else {
		keywords, err = moderation.NewKeywords(nil)
	}
	if err != nil {
		return nil, fmt.Errorf("moderation: %w", err)
	}
	sealer := func(tenantID, credentialID uuid.UUID, secret string) ([]byte, error) {
		return credential.SealFor(inf.Sealer, tenantID, credentialID, secret)
	}
	opener := openSecrets(inf)
	env := driver.Env{NodeID: inf.Config.Node.ID, DataDir: inf.Config.DataDir, Logger: inf.Log.With("component", "services")}
	probe := func(ctx context.Context, kind service.Kind, name string, cfg service.Config, in serviceconf.ProbeInput) serviceconf.ProbeResult {
		return voice.Probe(ctx, kind, name, cfg, env, in)
	}
	trial := voice.NewTrial(inf)
	prints := enrolment.New(inf.Store, inf.Sealer, inf.Bus, enrolment.NewServices(inf), nil,
		inf.Log.With("component", "voiceprint"))
	return []api.Option{api.WithProvided("voice_clone"), api.WithCloneVendors(openSecrets(inf), voice.CloneOpener(env)), api.WithSpeechProvider(voice.SpeechProvider(inf)), api.WithCredentialSealer(sealer), api.WithSecrets(opener),
		api.WithProbe(probe, trial.Run), api.WithCredentialCheck(credentialCheck(inf.Sealer, env)),
		api.WithVoiceprints(prints),
		api.WithModerator(func(ctx context.Context, text, language string) (bool, error) {
			v, err := keywords.Check(ctx, moderation.Request{Direction: moderation.Heard, Text: text, Language: language, Child: true})
			return v.Blocked, err
		})}, nil
}

// cloneVendors opens the synthesisers that clone voices.
func cloneVendors(inf *infra.Infra) core.CloneOpener {
	return voice.CloneOpener(driver.Env{NodeID: inf.Config.Node.ID, DataDir: inf.Config.DataDir, Logger: inf.Log.With("component", "voiceclone")})
}

// openSecrets opens the sealed secrets of services, for the roles that call
// them.
func openSecrets(inf *infra.Infra) serviceconf.Opener {
	return func(r *ent.ProviderCredential) (string, error) {
		return credential.OpenFor(inf.Sealer, serviceconf.Owner(r), r.ID, r.Secret)
	}
}
