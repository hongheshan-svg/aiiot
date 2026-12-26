package wakeword

// The second check of a wake-up sends its audio to a speech provider; the
// platform does not keep it. It is done only for a device whose present owner
// has agreed to that provider getting it, apart from any consent to recordings.
// Nothing here is cached: taking the consent back, or switching the check off,
// holds at once on every node.

import (
	"context"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakecheckconsent"
)

// CheckConsent returns the consent of a device to the second check that is in
// force while provider is the one in use, nil if none. One given to an earlier
// text, or for another provider, is not.
func (s *Service) CheckConsent(ctx context.Context, deviceID uuid.UUID, provider string) (*ent.WakeCheckConsent, error) {
	if s.opts.CheckConsentVersion == "" {
		return nil, nil
	}
	row, err := s.store.Client(ctx).WakeCheckConsent.Query().Where(wakecheckconsent.DeviceID(deviceID),
		wakecheckconsent.RevokedAtIsNil(), wakecheckconsent.Version(s.opts.CheckConsentVersion),
		wakecheckconsent.Provider(provider)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

// CheckLapsed reports why the consent of a device to the second check no longer
// counts while provider is the one in use. A new text is named before another
// provider.
func (s *Service) CheckLapsed(ctx context.Context, deviceID uuid.UUID, provider string) (Lapse, error) {
	row, err := s.store.Client(ctx).WakeCheckConsent.Query().Where(wakecheckconsent.DeviceID(deviceID),
		wakecheckconsent.RevokedAtIsNil()).Only(ctx)
	switch {
	case ent.IsNotFound(err):
		return "", nil
	case err != nil:
		return "", err
	case row.Version != s.opts.CheckConsentVersion:
		return TextChanged, nil
	case row.Provider != provider:
		return ProviderChanged, nil
	}
	return "", nil
}

// MayCheck reports whether the audio of a wake word of the device may be sent
// to the provider now: the product has the check on and the owner has agreed to
// the text in force, for that provider. Ask right before sending.
func (s *Service) MayCheck(ctx context.Context, deviceID uuid.UUID, provider string) (bool, error) {
	consent, err := s.CheckConsent(ctx, deviceID, provider)
	if err != nil || consent == nil {
		return false, err
	}
	c := s.store.Client(ctx)
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
	if err != nil {
		return false, err
	}
	settings, err := productSettings(ctx, c, d.ProductID)
	return err == nil && settings.SecondCheck, err
}

// GrantCheck records that the owner of a device agrees to the text of version
// and to the provider that they were shown getting the audio; provider is the
// one in use. It is offered only while the product has
// the check on and a provider is in use. then runs in the same
// transaction, if something was recorded.
func (s *Service) GrantCheck(ctx context.Context, userID, deviceID uuid.UUID, version, shown, provider string,
	then func(context.Context) error) (out *ent.WakeCheckConsent, err error) {
	if s.opts.CheckConsentVersion == "" || provider == "" {
		return nil, ErrUnavailable
	}
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// First the user: nothing is agreed to by an account that is being
		// deleted or has been disabled.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		return s.devices.WhileBound(ctx, userID, deviceID, true, func(ctx context.Context) error {
			c := s.store.Client(ctx)
			if err := voiceDevice(ctx, c, deviceID); err != nil {
				return err
			}
			d, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
			if err != nil {
				return err
			}
			settings, err := productSettings(ctx, c, d.ProductID)
			switch {
			case err != nil:
				return err
			case !settings.SecondCheck:
				return ErrUnavailable
			case version != s.opts.CheckConsentVersion:
				return ErrOutdated
			case shown != provider:
				return ErrProviderChanged
			}
			row, err := c.WakeCheckConsent.Query().Where(wakecheckconsent.DeviceID(deviceID),
				wakecheckconsent.RevokedAtIsNil()).Only(ctx)
			switch {
			case err == nil && row.Version == version && row.UserID == userID && row.Provider == provider:
				out = row
				return nil
			case err == nil:
				if err := c.WakeCheckConsent.UpdateOne(row).SetRevokedAt(now()).Exec(ctx); err != nil {
					return err
				}
			case !ent.IsNotFound(err):
				return err
			}
			if out, err = c.WakeCheckConsent.Create().SetDeviceID(deviceID).SetUserID(userID).SetVersion(version).
				SetProvider(provider).SetGrantedAt(now()).Save(ctx); err != nil {
				return err
			}
			return then(ctx)
		})
	})
	return out, err
}

// RevokeCheck takes the consent to the second check back. It may be called
// when there is none. then runs in the same transaction, if there was one.
func (s *Service) RevokeCheck(ctx context.Context, userID, deviceID uuid.UUID, then func(context.Context) error) error {
	return s.devices.WhileBound(ctx, userID, deviceID, true, func(ctx context.Context) error {
		n, err := s.store.Client(ctx).WakeCheckConsent.Update().Where(wakecheckconsent.DeviceID(deviceID),
			wakecheckconsent.RevokedAtIsNil()).SetRevokedAt(now()).Save(ctx)
		if err != nil || n == 0 {
			return err
		}
		return then(ctx)
	})
}
