package appapi

// Making a cloned voice of a recording. The slow part is the worker's: see
// package voiceclone.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/voiceclone"
)

const (
	maxVoiceName = 16
	// clonesPerDay bounds what one user costs: every attempt trains a slot,
	// which a vendor allows only a number of times.
	clonesPerDay = 10
)

// cloneError is the refusal of a recording or of making a voice of it.
func cloneError(err error) error {
	switch {
	case errors.Is(err, voiceclone.ErrFormat):
		return rest.E(http.StatusUnsupportedMediaType, "upload.unsupported_type")
	case errors.Is(err, voiceclone.ErrTooShort):
		return rest.E(http.StatusUnprocessableEntity, "audio.too_short")
	case errors.Is(err, voiceclone.ErrTooLong):
		return rest.E(http.StatusUnprocessableEntity, "audio.too_long")
	case errors.Is(err, voiceclone.ErrTooNoisy):
		return rest.E(http.StatusUnprocessableEntity, "audio.too_noisy")
	case errors.Is(err, voiceclone.ErrLimit):
		return rest.E(http.StatusConflict, "voice.limit_reached")
	case errors.Is(err, voiceclone.ErrUnavailable):
		return rest.E(http.StatusServiceUnavailable, "voice.clone_unavailable")
	case errors.Is(err, voiceclone.ErrLanguage):
		return rest.Field("language", iam.NotAllowed)
	}
	return err
}

// canClone reports whether voices can be made for the tenant of ctx: the server
// provides it, and there is a vendor that does.
func (d *Deps) canClone(ctx context.Context) (bool, error) {
	if !d.provides(featureVoiceClone) || d.svc.clones == nil {
		return false, nil
	}
	return d.svc.clones.Available(ctx)
}

// requestKey identifies an Idempotency-Key without keeping it.
func requestKey(userID uuid.UUID, key string) string {
	if key == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(userID.String() + "\x00" + key))
	return hex.EncodeToString(sum[:])
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodPost, "/voices/clone", func(c *UserCall) (rest.Response, error) {
			audio, form, err := c.Form("audio", voiceclone.MaxRecording, "upload.too_large", "name", "language", "consent")
			if err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.User.ID.String(), func() (rest.Response, error) {
				if ok, err := d.canClone(c.Context()); err != nil {
					return rest.Response{}, err
				} else if !ok || !d.enabled(c.Brand, featureVoiceClone) {
					return rest.Response{}, iam.ErrFeatureDisabled
				}
				var fields []rest.FieldError
				refuse := func(field, code string) { fields = append(fields, rest.FieldError{Field: field, Code: code}) }
				name := strings.TrimSpace(form["name"])
				switch n := len([]rune(name)); {
				case n == 0:
					refuse("name", iam.Required)
				case n > maxVoiceName:
					refuse("name", iam.TooLong)
				}
				language := core.ParseLanguage(form["language"])
				if language == "" {
					refuse("language", iam.InvalidFormat)
				}
				if form["consent"] != "true" {
					refuse("consent", iam.NotAllowed)
				}
				if len(fields) > 0 {
					return rest.Response{}, rest.Refused(fields...)
				}
				if err := voiceclone.Check(audio); err != nil {
					return rest.Response{}, cloneError(err)
				}
				// The name is met by children, as a member's is.
				if d.Moderator == nil {
					return rest.Response{}, errors.New("appapi: no content moderation is configured")
				}
				blocked, err := d.Moderator(c.Context(), name, c.language())
				if err != nil {
					return rest.Response{}, fmt.Errorf("appapi: moderate: %w", err)
				}
				if blocked {
					return rest.Response{}, rest.E(http.StatusUnprocessableEntity, "agent.content_rejected")
				}
				if err := d.IAM.Limit(c.Context(), "voice-clone", c.User.ID.String(), clonesPerDay, 24*time.Hour); err != nil {
					return rest.Response{}, err
				}
				ip := c.Client().IP()
				v, err := d.svc.clones.Create(c.Context(), c.User.ID, voiceclone.Request{
					Name: name, Language: language, WAV: audio, Limit: c.Brand.VoiceCloneLimit,
					Key: requestKey(c.User.ID, c.Header("Idempotency-Key")),
					Audit: func(ctx context.Context, id uuid.UUID) error {
						return d.IAM.Audit(ctx, iam.Event{ActorType: iam.ActorUser, ActorID: c.User.ID,
							Action: "voice.clone", TargetType: "voice", TargetID: id, IP: ip})
					},
				})
				if err != nil {
					return rest.Response{}, cloneError(err)
				}
				out, err := d.voiceView(c.Context(), v)
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Accepted(out)
			})
		})
	})
}
