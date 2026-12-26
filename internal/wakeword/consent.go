package wakeword

// Recording with consent. Whoever records or takes consent back writes the
// consent row, so that the two happen one after the other: after Revoke nothing
// is added, and what was added before is deleted by it. A change of hands does
// the same (package device).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakecheckconsent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakeconsent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakesample"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// Consent returns the consent of a device that is in force, nil if none. One
// given to an earlier text is not.
func (s *Service) Consent(ctx context.Context, deviceID uuid.UUID) (*ent.WakeConsent, error) {
	if s.opts.ConsentVersion == "" {
		return nil, nil
	}
	row, err := s.store.Client(ctx).WakeConsent.Query().Where(wakeconsent.DeviceID(deviceID),
		wakeconsent.RevokedAtIsNil(), wakeconsent.Version(s.opts.ConsentVersion)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

// Lapse says why a consent that was not withdrawn no longer counts; "" if
// there is none such.
type Lapse string

// The reasons.
const (
	TextChanged     Lapse = "text_changed"
	ProviderChanged Lapse = "provider_changed"
)

// Lapsed reports why the consent of a device to recordings no longer counts.
func (s *Service) Lapsed(ctx context.Context, deviceID uuid.UUID) (Lapse, error) {
	row, err := s.store.Client(ctx).WakeConsent.Query().Where(wakeconsent.DeviceID(deviceID),
		wakeconsent.RevokedAtIsNil()).Only(ctx)
	switch {
	case ent.IsNotFound(err):
		return "", nil
	case err != nil:
		return "", err
	case row.Version != s.opts.ConsentVersion:
		return TextChanged, nil
	}
	return "", nil
}

// Grant records that the owner of a device agrees to the text of version. then
// runs in the same transaction, if something was recorded.
func (s *Service) Grant(ctx context.Context, userID, deviceID uuid.UUID, version string, includeEarlier bool, then func(context.Context) error) (out *ent.WakeConsent, err error) {
	switch {
	case s.opts.ConsentVersion == "":
		return nil, ErrUnavailable
	case version != s.opts.ConsentVersion:
		return nil, ErrOutdated
	}
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// First the user, as everywhere: nothing is added to an account that is
		// being deleted or has been disabled.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		return s.devices.WhileBound(ctx, userID, deviceID, true, func(ctx context.Context) error {
			c := s.store.Client(ctx)
			if err := voiceDevice(ctx, c, deviceID); err != nil {
				return err
			}
			row, err := c.WakeConsent.Query().Where(wakeconsent.DeviceID(deviceID), wakeconsent.RevokedAtIsNil()).Only(ctx)
			switch {
			case err == nil && row.Version == version && row.UserID == userID:
				out = row
				return s.cover(ctx, deviceID, out, includeEarlier)
			case err == nil:
				if err := c.WakeConsent.UpdateOne(row).SetRevokedAt(now()).Exec(ctx); err != nil {
					return err
				}
			case !ent.IsNotFound(err):
				return err
			}
			if out, err = c.WakeConsent.Create().SetDeviceID(deviceID).SetUserID(userID).SetVersion(version).
				SetGrantedAt(now()).Save(ctx); err != nil {
				return err
			}
			if err := s.cover(ctx, deviceID, out, includeEarlier); err != nil {
				return err
			}
			return then(ctx)
		})
	})
	return out, err
}

// earlier selects the recordings of a device that were made under another text
// than the one in force.
func (s *Service) earlier(deviceID uuid.UUID) predicate.WakeSample {
	return wakesample.And(wakesample.DeviceID(deviceID), wakesample.ExpiresAtGT(now()),
		wakesample.HasConsentWith(wakeconsent.VersionNEQ(s.opts.ConsentVersion)))
}

// cover lets consent hold for the earlier recordings too, if the owner asked
// for that. What each was made under stays as it is.
func (s *Service) cover(ctx context.Context, deviceID uuid.UUID, consent *ent.WakeConsent, asked bool) error {
	if !asked {
		return nil
	}
	return s.store.Client(ctx).WakeSample.Update().Where(s.earlier(deviceID)).SetCoveredByID(consent.ID).Exec(ctx)
}

// Earlier counts the recordings of a device that were made under an earlier
// text, and says whether the consent in force covers all of them. Without that
// they are kept until they expire and are not exported.
func (s *Service) Earlier(ctx context.Context, deviceID uuid.UUID) (n int, covered bool, err error) {
	c := s.store.Client(ctx)
	if n, err = c.WakeSample.Query().Where(s.earlier(deviceID)).Count(ctx); err != nil || n == 0 {
		return n, false, err
	}
	left, err := c.WakeSample.Query().Where(s.earlier(deviceID), wakesample.Not(wakesample.HasCoveredByWith(
		wakeconsent.RevokedAtIsNil(), wakeconsent.Version(s.opts.ConsentVersion)))).Count(ctx)
	return n, err == nil && left == 0 && s.opts.ConsentVersion != "", err
}

// Revoke takes the consent of a device back and deletes every recording of it.
// It may be called when there is none. then runs in the same transaction, if
// there was one.
func (s *Service) Revoke(ctx context.Context, userID, deviceID uuid.UUID, then func(context.Context) error) error {
	var keys []string
	err := s.devices.WhileBound(ctx, userID, deviceID, true, func(ctx context.Context) error {
		c := s.store.Client(ctx)
		n, err := c.WakeConsent.Update().Where(wakeconsent.DeviceID(deviceID), wakeconsent.RevokedAtIsNil()).
			SetRevokedAt(now()).Save(ctx)
		if err != nil {
			return err
		}
		of := wakesample.DeviceID(deviceID)
		if keys, err = c.WakeSample.Query().Where(of).Select(wakesample.FieldBlobKey).Strings(ctx); err != nil {
			return err
		}
		if err := s.trash.Discard(ctx, keys...); err != nil {
			return err
		}
		if _, err := c.WakeSample.Delete().Where(of).Exec(ctx); err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		return then(ctx)
	})
	if err != nil {
		return err
	}
	s.empty(ctx, keys...)
	return nil
}

// errNotWanted: the recording is dropped, for no fault of anybody.
var errNotWanted = errors.New("wakeword: not to be recorded")

func sampleAAD(tenant, id uuid.UUID) []byte {
	return []byte("wake_sample/" + tenant.String() + "/" + id.String())
}

// Record keeps the audio of a wake word, mono PCM at rate, if the consent of p
// still holds, its account is active and there is room. saved is false, without
// an error, if not.
func (s *Service) Record(ctx context.Context, p Profile, pcm []int16, rate int) (saved bool, err error) {
	if p.ConsentID == uuid.Nil || s.opts.ConsentVersion == "" || len(pcm) == 0 {
		return false, nil
	}
	scope, err := tenancy.FromContext(ctx)
	if err != nil {
		return false, err
	}
	tenant, _ := scope.Tenant()
	// Nothing is uploaded only to be deleted; the commit checks again.
	kept, err := s.Recordings(ctx, p.DeviceID)
	if err != nil {
		return false, fmt.Errorf("wakeword: record: %w", err)
	}
	if kept >= s.opts.MaxSamples {
		return false, nil
	}
	var wav bytes.Buffer
	if err := audio.WriteWAV(&wav, &audio.WAV{SampleRate: rate, Channels: 1, Samples: pcm}); err != nil {
		return false, fmt.Errorf("wakeword: record: %w", err)
	}
	id := store.NewID()
	sealed, err := s.sealer.Seal(wav.Bytes(), sampleAAD(tenant, id))
	if err != nil {
		return false, fmt.Errorf("wakeword: record: %w", err)
	}
	// The key is a random id: it says nothing about the device or its owner.
	key := "wake-samples/" + tenant.String() + "/" + id.String()
	if err := s.trash.Reserve(ctx, key, now().Add(reserveFor)); err != nil {
		return false, err
	}
	put, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()
	if _, err := s.blob.Put(put, key, bytes.NewReader(sealed), int64(len(sealed)), blob.PutOptions{}); err != nil {
		s.abandon(ctx, key)
		return false, fmt.Errorf("wakeword: record: %w", err)
	}
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// The order of the locks: user, device, consent.
		if err := iam.LockUser(ctx, c, p.UserID); err != nil {
			if errors.Is(err, iam.ErrTokenInvalid) {
				return errNotWanted
			}
			return err
		}
		if _, err := store.Share(s.store, c.Device.Query().Where(entdevice.ID(p.DeviceID))).OnlyID(ctx); err != nil {
			if ent.IsNotFound(err) {
				return errNotWanted
			}
			return err
		}
		n, err := c.WakeConsent.Update().Where(wakeconsent.ID(p.ConsentID), wakeconsent.RevokedAtIsNil(),
			wakeconsent.Version(s.opts.ConsentVersion)).SetUpdatedAt(now()).Save(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return errNotWanted
		}
		kept, err := c.WakeSample.Query().Where(wakesample.DeviceID(p.DeviceID), wakesample.ExpiresAtGT(now())).Count(ctx)
		if err != nil {
			return err
		}
		if kept >= s.opts.MaxSamples {
			return errNotWanted
		}
		if err := c.WakeSample.Create().SetID(id).SetDeviceID(p.DeviceID).SetConsentID(p.ConsentID).SetBlobKey(key).
			SetSize(int64(len(sealed))).SetDurationMs(int64(len(pcm)) * 1000 / int64(rate)).SetLanguage(p.Language).
			SetModelVersion(p.ModelVersion).SetSensitivity(p.Sensitivity).
			SetExpiresAt(now().Add(s.opts.Retention)).Exec(ctx); err != nil {
			return err
		}
		return s.trash.Keep(ctx, key)
	})
	if err != nil {
		s.empty(ctx, key)
		if errors.Is(err, errNotWanted) {
			return false, nil
		}
		return false, fmt.Errorf("wakeword: record: %w", err)
	}
	return true, nil
}

// expireBatch is how many recordings one call of Expire removes.
const expireBatch = 100

// Expire deletes recordings past their time, a batch at a time, and returns how
// many. ctx bypasses the tenants.
func (s *Service) Expire(ctx context.Context) (int, error) {
	due := wakesample.ExpiresAtLTE(now())
	rows, err := s.store.Client(ctx).WakeSample.Query().Where(due).Order(wakesample.ByExpiresAt()).Limit(expireBatch).All(ctx)
	if err != nil {
		return 0, fmt.Errorf("wakeword: expire: %w", err)
	}
	removed := 0
	for _, r := range rows {
		ctx := tenancy.WithTenant(ctx, r.TenantID)
		err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
			n, err := c.WakeSample.Delete().Where(wakesample.ID(r.ID)).Exec(ctx)
			if err != nil || n == 0 {
				return err
			}
			removed++
			return s.trash.Discard(ctx, r.BlobKey)
		})
		if err != nil {
			return removed, fmt.Errorf("wakeword: expire: %w", err)
		}
		s.empty(ctx, r.BlobKey)
	}
	return removed, nil
}

// Collected is what has been recorded of the devices of a product: counts only.
type Collected struct {
	// ConsentingDevices have a consent in force.
	ConsentingDevices      int
	CheckConsentingDevices int
	Recordings             int
	Bytes                  int64
}

// Collected counts for a product.
func (s *Service) Collected(ctx context.Context, productID uuid.UUID) (Collected, error) {
	c := s.store.Client(ctx)
	var out Collected
	if err := voiceProduct(ctx, c, productID); err != nil {
		return out, err
	}
	var err error
	if s.opts.ConsentVersion != "" {
		out.ConsentingDevices, err = c.WakeConsent.Query().Where(wakeconsent.RevokedAtIsNil(),
			wakeconsent.Version(s.opts.ConsentVersion), wakeconsent.HasDeviceWith(entdevice.ProductID(productID))).Count(ctx)
		if err != nil {
			return out, fmt.Errorf("wakeword: count consents: %w", err)
		}
	}
	if s.opts.CheckConsentVersion != "" {
		out.CheckConsentingDevices, err = c.WakeCheckConsent.Query().Where(wakecheckconsent.RevokedAtIsNil(),
			wakecheckconsent.Version(s.opts.CheckConsentVersion),
			wakecheckconsent.HasDeviceWith(entdevice.ProductID(productID))).Count(ctx)
		if err != nil {
			return out, fmt.Errorf("wakeword: count consents: %w", err)
		}
	}
	var sums []struct {
		Count int    `json:"count"`
		Sum   *int64 `json:"sum"`
	}
	err = c.WakeSample.Query().Where(wakesample.ExpiresAtGT(now()), wakesample.HasDeviceWith(entdevice.ProductID(productID))).
		Aggregate(ent.Count(), ent.Sum(wakesample.FieldSize)).Scan(ctx, &sums)
	if err != nil {
		return out, fmt.Errorf("wakeword: count recordings: %w", err)
	}
	if len(sums) > 0 {
		out.Recordings = sums[0].Count
		if sums[0].Sum != nil {
			out.Bytes = *sums[0].Sum
		}
	}
	return out, nil
}

// exportable is what may be taken out: not past its time, and of a device whose
// owner agrees to the text now in force.
func (s *Service) exportable() predicate.WakeSample {
	current := []predicate.WakeConsent{wakeconsent.RevokedAtIsNil(), wakeconsent.Version(s.opts.ConsentVersion)}
	return wakesample.And(wakesample.ExpiresAtGT(now()),
		wakesample.Or(wakesample.HasConsentWith(current...), wakesample.HasCoveredByWith(current...)))
}

// Samples lists the exportable recordings of a product by id, from the one
// after after.
func (s *Service) Samples(ctx context.Context, productID, after uuid.UUID, limit int) ([]*ent.WakeSample, error) {
	c := s.store.Client(ctx)
	if err := voiceProduct(ctx, c, productID); err != nil {
		return nil, err
	}
	q := c.WakeSample.Query().Where(s.exportable(), wakesample.HasDeviceWith(entdevice.ProductID(productID))).
		Order(wakesample.ByID()).Limit(limit)
	if after != uuid.Nil {
		q.Where(wakesample.IDGT(after))
	}
	return q.All(ctx)
}

// Export returns one recording with its audio as a WAV file.
func (s *Service) Export(ctx context.Context, id uuid.UUID) (*ent.WakeSample, []byte, error) {
	row, err := s.store.Client(ctx).WakeSample.Query().Where(wakesample.ID(id), s.exportable()).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil, ErrNoSample
	}
	if err != nil {
		return nil, nil, err
	}
	get, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	r, _, err := s.blob.Get(get, row.BlobKey)
	if errors.Is(err, blob.ErrNotFound) {
		return nil, nil, ErrNoSample // deleted just now
	}
	if err != nil {
		return nil, nil, fmt.Errorf("wakeword: export: %w", err)
	}
	defer r.Close()
	sealed, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, fmt.Errorf("wakeword: export: %w", err)
	}
	wav, err := s.sealer.Open(sealed, sampleAAD(row.TenantID, row.ID))
	if err != nil {
		return nil, nil, fmt.Errorf("wakeword: export: %w", err)
	}
	return row, wav, nil
}
