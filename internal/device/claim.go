package device

// Claim codes: how an app user binds a device that an operator has entered
// beforehand, which gets no activation code. A code is long and random, shown
// once when it is made and kept only as a hash.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/claimcode"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
)

const (
	// claimAlphabet is Crockford's base32, without letters that read like
	// digits: 5 bits a character.
	claimAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	// claimLength characters are 100 bits: guessing is hopeless.
	claimLength = 20
	claimGroup  = 5
	// MaxClaimBatch bounds how many codes are made at once.
	MaxClaimBatch = 100
	// MaxClaimTTL bounds how long a code that expires lasts.
	MaxClaimTTL = 10 * 366 * 24 * time.Hour
)

// ErrBehindGateway: the device sits behind a gateway, and is its owner's.
var ErrBehindGateway = errors.New("device: it sits behind a gateway")

// Claim is a new claim code. Code is a secret: show it once, never log it.
type Claim struct {
	DeviceID  uuid.UUID
	DeviceKey string
	Code      string
	ExpiresAt *time.Time
}

// ClaimError says which device of a batch was refused.
type ClaimError struct {
	DeviceID uuid.UUID
	Err      error
}

func (e *ClaimError) Error() string { return fmt.Sprintf("device %s: %v", e.DeviceID, e.Err) }

// Unwrap makes errors.Is find the cause.
func (e *ClaimError) Unwrap() error { return e.Err }

// NormalizeClaimCode reads a code as a person types it: in either case, with
// or without hyphens and spaces, and with O, I and L taken for the digits they
// look like. It reports whether the text has the form of a claim code.
func NormalizeClaimCode(s string) (string, bool) {
	if len(s) > 2*claimLength {
		return "", false
	}
	out := make([]byte, 0, claimLength)
	for _, r := range strings.ToUpper(s) {
		switch r {
		case '-', ' ':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		if !strings.ContainsRune(claimAlphabet, r) {
			return "", false
		}
		out = append(out, byte(r))
	}
	return string(out), len(out) == claimLength
}

func newClaimCode() string {
	b := make([]byte, claimLength)
	// Never fails; 256 is a multiple of 32, so every character is as likely.
	_, _ = rand.Read(b)
	for i, v := range b {
		b[i] = claimAlphabet[int(v)%len(claimAlphabet)]
	}
	return string(b)
}

// grouped writes a code as it is shown.
func grouped(code string) string {
	var parts []string
	for i := 0; i < len(code); i += claimGroup {
		parts = append(parts, code[i:i+claimGroup])
	}
	return strings.Join(parts, "-")
}

func claimHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// NewClaimCodes makes a code for each of the devices, all or none, and
// withdraws the unused code a device had. The devices must be of
// preregistered products, without an owner and not behind a gateway. With a
// ttl of zero a code lasts until it is used or revoked. A refusal is a
// *ClaimError with ErrUnknownDevice, ErrNotPreregistered, ErrAlreadyBound or
// ErrBehindGateway. Each code is recorded in the audit log under actor.
func (r *Registry) NewClaimCodes(ctx context.Context, devices []uuid.UUID, ttl time.Duration,
	actor iam.Actor) (out []Claim, err error) {
	if len(devices) == 0 || len(devices) > MaxClaimBatch || ttl < 0 || ttl > MaxClaimTTL {
		return nil, fmt.Errorf("%w: 1 to %d devices, and a lifetime of at most ten years", ErrInvalid, MaxClaimBatch)
	}
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out = out[:0]
		var expires *time.Time
		now := r.now()
		if ttl > 0 {
			t := now.Add(ttl)
			expires = &t
		}
		seen := map[uuid.UUID]bool{}
		for _, id := range devices {
			if seen[id] {
				continue
			}
			seen[id] = true
			d, err := claimable(ctx, c, id, now)
			if err != nil {
				return &ClaimError{id, err}
			}
			owned, err := c.DeviceBinding.Query().
				Where(devicebinding.DeviceID(id), devicebinding.RoleEQ(devicebinding.RoleOwner)).Exist(ctx)
			if err != nil {
				return err
			}
			if owned {
				return &ClaimError{id, ErrAlreadyBound}
			}
			if _, err := revokeClaims(ctx, c, now, id); err != nil {
				return err
			}
			code := newClaimCode()
			if err := c.ClaimCode.Create().SetDeviceID(id).SetCodeHash(claimHash(code)).
				SetNillableExpiresAt(expires).Exec(ctx); err != nil {
				return err
			}
			if err := audit(ctx, c, "device.claim_code.create", id, actor, map[string]any{"expires_at": expires}); err != nil {
				return err
			}
			out = append(out, Claim{DeviceID: id, DeviceKey: d.DeviceKey, Code: grouped(code), ExpiresAt: expires})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("device: claim codes: %w", err)
	}
	return out, nil
}

// claimable locks a device and checks that a claim code can be of use for it.
func claimable(ctx context.Context, c *ent.Client, id uuid.UUID, now time.Time) (*ent.Device, error) {
	n, err := c.Device.Update().Where(entdevice.ID(id)).SetUpdatedAt(now).Save(ctx)
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, ErrUnknownDevice
	}
	d, err := c.Device.Query().Where(entdevice.ID(id)).WithProduct().Only(ctx)
	if err != nil {
		return nil, err
	}
	switch {
	case d.Edges.Product.Provisioning != category.ProvisioningPreregistered:
		return nil, ErrNotPreregistered
	case d.ParentID != nil:
		return nil, ErrBehindGateway
	}
	return d, nil
}

func revokeClaims(ctx context.Context, c *ent.Client, now time.Time, ids ...uuid.UUID) (int, error) {
	return c.ClaimCode.Update().Where(claimcode.DeviceIDIn(ids...), claimcode.UsedAtIsNil(), claimcode.RevokedAtIsNil()).
		SetRevokedAt(now).Save(ctx)
}

// RevokeClaimCode withdraws the unused code of a device and reports whether it
// had one. ErrUnknownDevice if there is no such device.
func (r *Registry) RevokeClaimCode(ctx context.Context, deviceID uuid.UUID, actor iam.Actor) (revoked bool, err error) {
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		ok, err := c.Device.Query().Where(entdevice.ID(deviceID)).Exist(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return ErrUnknownDevice
		}
		n, err := revokeClaims(ctx, c, r.now(), deviceID)
		if err != nil {
			return err
		}
		revoked = n > 0
		return audit(ctx, c, "device.claim_code.revoke", deviceID, actor, map[string]any{"revoked": revoked})
	})
	if err != nil {
		return false, wrap("revoke a claim code", err)
	}
	return revoked, nil
}

// redeem binds the device of a claim code to a user. A code that is wrong,
// used, expired, revoked or of a device that cannot be claimed is
// ErrCodeNotFound; a code of a device that somebody owns is ErrAlreadyBound.
// The user who used a code and still owns the device gets it back as it is.
func (r *Registry) redeem(ctx context.Context, code string, userID uuid.UUID, name string) (d *ent.Device, err error) {
	now := r.now()
	hash := claimHash(code)
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// First the user: nothing is bound to an account that is being deleted.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		row, err := c.ClaimCode.Query().Where(claimcode.CodeHash(hash)).Only(ctx)
		if ent.IsNotFound(err) {
			return ErrCodeNotFound
		}
		if err != nil {
			return err
		}
		owns := func() (bool, error) {
			return c.DeviceBinding.Query().Where(devicebinding.DeviceID(row.DeviceID), devicebinding.UserID(userID),
				devicebinding.RoleEQ(devicebinding.RoleOwner)).Exist(ctx)
		}
		if row.UsedAt != nil {
			mine := row.UsedBy != nil && *row.UsedBy == userID
			if mine {
				if mine, err = owns(); err != nil {
					return err
				}
			}
			if !mine {
				return ErrCodeNotFound
			}
			if d, err = c.Device.Get(ctx, row.DeviceID); err == nil && d.Status == entdevice.StatusDisabled {
				return ErrDisabled
			}
			return err
		}
		if row.RevokedAt != nil || row.ExpiresAt != nil && !row.ExpiresAt.After(now) {
			return ErrCodeNotFound
		}
		// Device before code: the lock order of record, which changeHands keeps.
		_, err = r.changeHands(ctx, c, row.DeviceID, handing{}, func() error {
			waiting, err := claimable(ctx, c, row.DeviceID, now)
			if errors.Is(err, ErrBehindGateway) || errors.Is(err, ErrNotPreregistered) || errors.Is(err, ErrUnknownDevice) {
				return ErrCodeNotFound
			}
			if err != nil {
				return err
			}
			if waiting.Status == entdevice.StatusDisabled {
				return ErrDisabled
			}
			owned, err := c.DeviceBinding.Query().
				Where(devicebinding.DeviceID(row.DeviceID), devicebinding.RoleEQ(devicebinding.RoleOwner)).Exist(ctx)
			if err != nil {
				return err
			}
			if owned {
				return ErrAlreadyBound
			}
			n, err := c.ClaimCode.Update().Where(claimcode.ID(row.ID), claimcode.UsedAtIsNil(), claimcode.RevokedAtIsNil()).
				SetUsedAt(now).SetUsedBy(userID).Save(ctx)
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrCodeNotFound
			}
			// A binding as a member, if there is one, becomes the owner's.
			if _, err := c.DeviceBinding.Delete().
				Where(devicebinding.DeviceID(row.DeviceID), devicebinding.UserID(userID)).Exec(ctx); err != nil {
				return err
			}
			if err := c.DeviceBinding.Create().SetDeviceID(row.DeviceID).SetUserID(userID).
				SetRole(devicebinding.RoleOwner).Exec(ctx); err != nil {
				return err
			}
			if name != "" {
				if err := c.Device.UpdateOneID(row.DeviceID).SetName(name).Exec(ctx); err != nil {
					return err
				}
			}
			return nil
		})
		if errors.Is(err, ErrUnknownDevice) {
			return ErrCodeNotFound
		}
		if err != nil {
			return err
		}
		d, err = c.Device.Get(ctx, row.DeviceID)
		return err
	})
	switch {
	case err == nil:
		return d, nil
	case errors.Is(err, ErrCodeNotFound), errors.Is(err, ErrAlreadyBound), errors.Is(err, ErrDisabled):
		return nil, err
	}
	return nil, fmt.Errorf("device: claim: %w", err)
}
