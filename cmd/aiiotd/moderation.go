package main

import (
	"context"
	"fmt"
	"os"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/moderation"
	"github.com/hongheshan-svg/aiiot/internal/infra"
)

// appAPIOptions gives the app API the content moderation of the voice
// capability: the texts that a parent enters are heard by the child too. It
// also gives it the sealing of vendor credentials, which the pipeline opens.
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
		return credential.Seal(inf.Sealer, tenantID, credentialID, secret)
	}
	return []api.Option{api.WithSpeechProvider(voice.SpeechProvider(inf)), api.WithCredentialSealer(sealer), api.WithCredentialCheck(credentialCheck(inf.Sealer)), api.WithModerator(func(ctx context.Context, text, language string) (bool, error) {
		v, err := keywords.Check(ctx, moderation.Request{Direction: moderation.Heard, Text: text, Language: language, Child: true})
		return v.Blocked, err
	})}, nil
}
