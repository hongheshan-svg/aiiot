package wakeword

// What concerns one device: its sensitivity, what is to be done when it wakes,
// and the delivery of a model.

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakeconsent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakemodel"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakesample"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// Profile is what holds for a device at one wake-up.
type Profile struct {
	DeviceID  uuid.UUID
	ProductID uuid.UUID
	// Day is that of the tenant.
	Day      string
	Firmware string
	// ModelVersion, Phrase and Language are those of the model the product
	// uses, empty if it uses none. Whether the device runs it, nothing says.
	ModelVersion, Phrase, Language string
	// Sensitivity in force, and Chosen, the owner's, which may be empty.
	Sensitivity, Chosen, Default string
	SecondCheck                  bool
	// ConsentID and UserID are set while the wake words of the device may be
	// recorded.
	ConsentID, UserID uuid.UUID
}

// Profile reads it.
func (s *Service) Profile(ctx context.Context, deviceID uuid.UUID) (Profile, error) {
	c := s.store.Client(ctx)
	fail := func(err error) (Profile, error) { return Profile{}, fmt.Errorf("wakeword: profile: %w", err) }
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
	if err != nil {
		return fail(err)
	}
	zone, err := s.zone(ctx, c)
	if err != nil {
		return fail(err)
	}
	out := Profile{DeviceID: deviceID, ProductID: d.ProductID, Day: time.Now().In(zone).Format(time.DateOnly),
		Firmware: d.FirmwareVersion}
	ps, err := s.product(ctx, c, d.ProductID)
	if err != nil {
		return fail(err)
	}
	out.Default, out.Sensitivity, out.SecondCheck = ps.sensitivity, ps.sensitivity, ps.secondCheck
	out.ModelVersion, out.Phrase, out.Language = ps.version, ps.phrase, ps.language
	own, err := c.VoiceDeviceSetting.Query().Where(voicedevicesetting.DeviceID(deviceID)).Only(ctx)
	switch {
	case ent.IsNotFound(err):
	case err != nil:
		return fail(err)
	case own.WakeSensitivity != nil:
		out.Chosen = string(*own.WakeSensitivity)
		out.Sensitivity = out.Chosen
	}
	if s.opts.ConsentVersion != "" {
		consent, err := c.WakeConsent.Query().Where(wakeconsent.DeviceID(deviceID), wakeconsent.RevokedAtIsNil(),
			wakeconsent.Version(s.opts.ConsentVersion)).Only(ctx)
		switch {
		case ent.IsNotFound(err):
		case err != nil:
			return fail(err)
		default:
			out.ConsentID, out.UserID = consent.ID, consent.UserID
		}
	}
	return out, nil
}

// cached is a value and when it was read.
type cached[T any] struct {
	at    time.Time
	value T
}

// recall returns what is kept under the tenant's key for no longer than
// SettingsMaxAge, and reads it otherwise.
func recall[T any](ctx context.Context, m *sync.Map, maxAge time.Duration, id uuid.UUID, read func() (T, error)) (T, error) {
	var none T
	scope, err := tenancy.FromContext(ctx)
	if err != nil {
		return none, err
	}
	tenant, _ := scope.Tenant()
	key := [2]uuid.UUID{tenant, id}
	if v, ok := m.Load(key); ok {
		if c := v.(cached[T]); time.Since(c.at) < maxAge {
			return c.value, nil
		}
	}
	v, err := read()
	if err != nil {
		return none, err
	}
	if maxAge > 0 {
		m.Store(key, cached[T]{time.Now(), v})
	}
	return v, nil
}

func (s *Service) zone(ctx context.Context, c *ent.Client) (*time.Location, error) {
	return recall(ctx, &s.zones, s.opts.SettingsMaxAge, uuid.Nil, func() (*time.Location, error) {
		t, err := c.Tenant.Query().Only(ctx)
		if err != nil {
			return nil, err
		}
		zone, err := time.LoadLocation(t.Timezone)
		if err != nil {
			zone = time.UTC
		}
		return zone, nil
	})
}

// productProfile is what holds for every device of a product.
type productProfile struct {
	sensitivity               string
	secondCheck               bool
	version, phrase, language string
}

func (s *Service) product(ctx context.Context, c *ent.Client, id uuid.UUID) (productProfile, error) {
	return recall(ctx, &s.products, s.opts.SettingsMaxAge, id, func() (productProfile, error) {
		ps, err := productSettings(ctx, c, id)
		if err != nil {
			return productProfile{}, err
		}
		out := productProfile{sensitivity: ps.Sensitivity, secondCheck: ps.SecondCheck}
		if ps.ModelID != uuid.Nil {
			m, err := c.WakeModel.Query().Where(wakemodel.ID(ps.ModelID)).WithWakeWord().Only(ctx)
			if err != nil {
				return out, err
			}
			out.version, out.phrase, out.language = m.Version, m.Edges.WakeWord.Text, m.Edges.WakeWord.Language
		}
		return out, nil
	})
}

// SetSensitivity records the choice of the owner of a device; empty goes back
// to the product's default.
func (s *Service) SetSensitivity(ctx context.Context, userID, deviceID uuid.UUID, level string) error {
	do := func() error {
		return s.devices.WhileBound(ctx, userID, deviceID, true, func(ctx context.Context) error {
			c := s.store.Client(ctx)
			if err := voiceDevice(ctx, c, deviceID); err != nil {
				return err
			}
			u := c.VoiceDeviceSetting.Update().Where(voicedevicesetting.DeviceID(deviceID))
			if level == "" {
				return u.ClearWakeSensitivity().Exec(ctx)
			}
			n, err := u.SetWakeSensitivity(voicedevicesetting.WakeSensitivity(level)).Save(ctx)
			if err != nil || n > 0 {
				return err
			}
			return c.VoiceDeviceSetting.Create().SetDeviceID(deviceID).
				SetWakeSensitivity(voicedevicesetting.WakeSensitivity(level)).Exec(ctx)
		})
	}
	err := do()
	if store.IsDuplicate(err) {
		err = do()
	}
	return err
}

// voiceDevice checks that the product of the device holds conversations.
func voiceDevice(ctx context.Context, c *ent.Client, deviceID uuid.UUID) error {
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).WithProduct().Only(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(d.Edges.Product.Capabilities, voiceCapability) {
		return ErrNoVoice
	}
	return nil
}

// Recordings returns how many recordings are kept of a device.
func (s *Service) Recordings(ctx context.Context, deviceID uuid.UUID) (int, error) {
	return s.store.Client(ctx).WakeSample.Query().
		Where(wakesample.DeviceID(deviceID), wakesample.ExpiresAtGT(now())).Count(ctx)
}
