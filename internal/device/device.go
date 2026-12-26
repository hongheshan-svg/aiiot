// Package device is the device registry: the first check-in of an unknown
// device, what a device reports about itself, activation codes and their
// confirmation, devices entered by an operator and the devices behind a gateway.
// It knows no device protocol, so that protocol adapters, the App
// API and command-line tools share the same rules.
//
// Every method needs a context bound to the tenant (tenancy.WithTenant).
//
// A device key, such as a MAC address, is not a secret. The rules therefore tie
// a device to the client id it showed when it was activated:
//
//   - While a device is inactive, whoever checks in last holds it: a check-in
//     with another client id withdraws the code of the one before. A code that
//     can be confirmed always belongs to the recorded client id.
//   - What is protected is a binding. A device that somebody is bound to is
//     only itself with the recorded client id: another one changes nothing and
//     gets no code; only proof of possession of the serial key (Reclaim)
//     replaces the client id, or an operator forgets the activation (Reset).
//   - An active device that nobody is bound to takes a new client id as it
//     comes, unless something else protects it: a serial number on record, a
//     product that requires proof or is preregistered, or a place behind a
//     gateway.
//   - An active device never becomes inactive here.
//   - A product can require proof of possession. Its inactive devices get a code
//     only once the recorded client id has proven to hold the key of a serial
//     number (Prove), and only then can they be confirmed. A check-in without
//     that proof cannot take the device away from a client that has given it.
//     Devices activated before the requirement was turned on stay active.
//
// A product says how its devices come into being. The rules above are those of
// activation_code. On a preregistered product an operator enters each device
// (Register): a check-in never creates one, no device gets a code, and the first
// authenticated connection activates it (Activate). Until then a check-in leaves
// it untouched.
//
// A device may sit behind a gateway, another device, under an address that is
// unique on that gateway. There is one level only. Its product uses the
// gateway's protocol and has only capabilities that serve such devices, and the
// address has the form that the protocol asks for.
package device

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/activationcode"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// Errors that callers may test with errors.Is.
var (
	// ErrUnknownDevice: there is no such device, or the client id is not its own.
	ErrUnknownDevice = errors.New("device: unknown device")
	// ErrRateLimited: the source has registered too many devices.
	ErrRateLimited = errors.New("device: too many registrations from this address")
	// ErrCodeNotFound: no device waits for this code.
	ErrCodeNotFound = errors.New("device: no such activation code")
	// ErrCodeExpired: the code was right but is too old.
	ErrCodeExpired = errors.New("device: activation code has expired")
	// ErrAlreadyBound: the device of the code is no longer waiting.
	ErrAlreadyBound = errors.New("device: already activated")
	// ErrTooManyAttempts: the user has tried too many wrong codes.
	ErrTooManyAttempts = errors.New("device: too many wrong activation codes")
	// ErrProofRequired: the product requires proof of possession, which the
	// device of the code has not given.
	ErrProofRequired = errors.New("device: the product requires proof of possession")
)

// Defaults of Options.
const (
	DefaultCodeTTL              = 10 * time.Minute
	DefaultRegistrationsPerHour = 30
	DefaultConfirmFailures      = 10

	registrationWindow = time.Hour
	confirmWindow      = 10 * time.Minute
	attempts           = 8
)

// Options are the limits of a Registry. Zero fields take the default.
type Options struct {
	// CodeTTL is how long an activation code can be confirmed.
	CodeTTL time.Duration
	// RegistrationsPerHour bounds the unknown devices one source may add.
	RegistrationsPerHour int
	// ConfirmFailures bounds the wrong codes one user may try in ten minutes.
	ConfirmFailures int
	// Now replaces time.Now in tests.
	Now func() time.Time
	// Plugins checks what an operator enters. Register, and SetParent with a
	// parent, fail with ErrNoPlugins without it.
	Plugins Plugins
}

// Registry is safe for concurrent use.
type Registry struct {
	store *store.Store
	kv    kv.Store
	// counts limits wrong codes and registrations, also while kv is away.
	counts *kv.Counter
	opts   Options
}

// New returns a Registry.
func New(s *store.Store, k kv.Store, o Options) *Registry {
	if o.CodeTTL <= 0 {
		o.CodeTTL = DefaultCodeTTL
	}
	if o.RegistrationsPerHour <= 0 {
		o.RegistrationsPerHour = DefaultRegistrationsPerHour
	}
	if o.ConfirmFailures <= 0 {
		o.ConfirmFailures = DefaultConfirmFailures
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Registry{store: s, kv: k, counts: kv.NewCounter(k), opts: o}
}

func (r *Registry) now() time.Time { return r.opts.Now().UTC().Truncate(time.Microsecond) }

// Report is what a device says about itself when it checks in. Key and
// ClientID are required; the caller validates their format for its protocol.
// The other fields are cut to a bounded length, and empty ones leave the
// recorded value as it is, except Language.
type Report struct {
	Key             string // unique within the product, such as the MAC
	ClientID        string
	FirmwareVersion string
	BoardType       string
	Language        string // canonical BCP 47 tag, see core.ParseLanguage
	IP              string
	// Source is who the registration limit counts, such as the client address.
	Source string
}

// State is where a device stands towards the one who asks.
type State string

// The states.
const (
	// StateActive: activated, and the client id is its own.
	StateActive State = "active"
	// StatePending: waiting for somebody to confirm its code.
	StatePending State = "pending"
	// StateForeign: activated with another client id.
	StateForeign State = "foreign"
	// StateDisabled: the device has been disabled.
	StateDisabled State = "disabled"
	// StateUnproven: inactive, and its product requires a proof of possession
	// that this client has not given yet. It has no code.
	StateUnproven State = "unproven"
	// StateUnregistered: nobody has entered the device, and its product is
	// preregistered. Status.Device is nil.
	StateUnregistered State = "unregistered"
	// StateRegistered: entered by an operator and not yet connected. It has no
	// code; Activate makes it active.
	StateRegistered State = "registered"
)

// Activation is an activation code with the challenge that goes with it. Both
// are secrets of the device and its user: never log them.
type Activation struct {
	Code      string
	Challenge string
	ExpiresAt time.Time
	Used      bool
}

// Status is a device and its state. The device is nil in StateUnregistered
// only.
type Status struct {
	Device *ent.Device
	State  State
	// Activation is the code of a pending device. Lookup also returns the last
	// one of an active device, with Used set; it is nil when there is none.
	Activation *Activation
	// Bound says, of a StateForeign device from CheckIn, that somebody is bound
	// to it.
	Bound bool
}

// CheckIn records a device's report, registers the device if it is unknown, and
// makes sure that an inactive one has a code. A device that is disabled, or
// active with another client id and protected (see the package comment), is
// left untouched. On a preregistered product
// an unknown device is StateUnregistered and an inactive one StateRegistered,
// and nothing is written for either.
func (r *Registry) CheckIn(ctx context.Context, productID uuid.UUID, rep Report) (Status, error) {
	if rep.Key == "" || rep.ClientID == "" || len(rep.Key) > maxIdentity || len(rep.ClientID) > maxIdentity {
		return Status{}, errors.New("device: a report needs a device key and a client id of bounded length")
	}
	rep = rep.bounded()
	policy, err := r.policy(ctx, productID)
	if err != nil {
		return Status{}, err
	}
	counted := false
	var last error
	// A concurrent check-in, confirmation or code collision ends an attempt.
	for range attempts {
		d, err := r.find(ctx, productID, rep.Key)
		switch {
		case ent.IsNotFound(err):
			if policy.preregistered {
				return Status{State: StateUnregistered}, nil
			}
			if !counted {
				if err := r.count(ctx, "register", rep.Source, registrationWindow, r.opts.RegistrationsPerHour); err != nil {
					return Status{}, err
				}
				counted = true
			}
			create := r.store.Client(ctx).Device.Create().SetProductID(productID).SetDeviceKey(rep.Key).
				SetClientID(rep.ClientID).SetStatus(entdevice.StatusInactive)
			if err := create.Exec(ctx); err != nil && !store.IsDuplicate(err) {
				return Status{}, fmt.Errorf("device: register: %w", err)
			}
			continue
		case err != nil:
			return Status{}, fmt.Errorf("device: find: %w", err)
		}
		switch {
		case d.Status == entdevice.StatusDisabled:
			return Status{Device: d, State: StateDisabled}, nil
		case policy.preregistered && d.Status == entdevice.StatusInactive:
			return Status{Device: d, State: StateRegistered}, nil
		case d.Status == entdevice.StatusActive && d.ClientID != rep.ClientID:
			bound, err := r.store.Client(ctx).DeviceBinding.Query().Where(devicebinding.DeviceID(d.ID)).Exist(ctx)
			if err != nil {
				return Status{}, fmt.Errorf("device: binding: %w", err)
			}
			if bound || policy.preregistered || policy.requireProof || d.SerialNumber != "" || d.ParentID != nil {
				return Status{Device: d, State: StateForeign, Bound: bound}, nil
			}
			if err := r.adopt(ctx, d, rep.ClientID); err != nil {
				return Status{}, fmt.Errorf("device: adopt client: %w", err)
			}
			last = errChanged
			continue // read it again and record the report
		}
		unproven := policy.requireProof && d.Status == entdevice.StatusInactive &&
			(d.ClientID != rep.ClientID || d.SerialNumber == "")
		if unproven && d.SerialNumber != "" {
			return Status{Device: d, State: StateUnproven}, nil // another client has proven itself
		}
		st, err := r.record(ctx, d, rep, unproven)
		if err == nil {
			return st, nil
		}
		if !errors.Is(err, errChanged) && !store.IsDuplicate(err) {
			return Status{}, fmt.Errorf("device: check in: %w", err)
		}
		last = err
	}
	return Status{}, fmt.Errorf("device: check in: gave up: %w", last)
}

var errChanged = errors.New("device: changed concurrently")

// adopt gives an active device that nobody is bound to a new client id and
// revokes the tokens of the one before. It does nothing if the device has
// changed or been bound in the meantime.
func (r *Registry) adopt(ctx context.Context, d *ent.Device, clientID string) error {
	return r.store.Client(ctx).Device.Update().Where(
		entdevice.ID(d.ID), entdevice.StatusEQ(entdevice.StatusActive), entdevice.ClientID(d.ClientID),
		entdevice.SerialNumber(""), entdevice.Not(entdevice.HasBindings()),
	).SetClientID(clientID).AddCredentialEpoch(1).Exec(ctx)
}

// record writes the report of an active or inactive device d in one
// transaction. The device row is always written first, here and in Confirm, so
// that the two cannot deadlock. An unproven device gets no code and loses one it
// had from before its product required proof.
func (r *Registry) record(ctx context.Context, d *ent.Device, rep Report, unproven bool) (st Status, err error) {
	now := r.now()
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		u := c.Device.Update().Where(entdevice.ID(d.ID), entdevice.StatusEQ(d.Status), entdevice.ClientID(d.ClientID)).
			SetClientID(rep.ClientID).SetLanguage(rep.Language).SetLastSeenAt(now)
		if rep.FirmwareVersion != "" {
			u.SetFirmwareVersion(rep.FirmwareVersion)
		}
		if rep.BoardType != "" {
			u.SetBoardType(rep.BoardType)
		}
		if rep.IP != "" {
			u.SetIP(rep.IP)
		}
		changedClient := d.ClientID != rep.ClientID
		// An empty client id is that of no client: the serial number of a device
		// that has been reset stays.
		if changedClient && d.ClientID != "" {
			u.SetSerialNumber("") // proven by the client before
		}
		n, err := u.Save(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return errChanged
		}
		st.Device, err = c.Device.Get(ctx, d.ID)
		if err != nil {
			return err
		}
		if d.Status == entdevice.StatusActive {
			st.State = StateActive
			return nil
		}
		if unproven {
			st.State = StateUnproven
			return withdrawUnused(ctx, c, d.ID)
		}
		st.State = StatePending
		if !changedClient {
			live, err := c.ActivationCode.Query().
				// One that is about to expire is replaced: nobody could type it.
				Where(activationcode.DeviceID(d.ID), activationcode.UsedAtIsNil(),
					activationcode.ExpiresAtGT(now.Add(r.opts.CodeTTL/10))).
				Only(ctx)
			if err == nil {
				st.Activation = activation(live)
				return nil
			}
			if !ent.IsNotFound(err) {
				return err
			}
		}
		st.Activation, err = r.issue(ctx, c, d.ID, now)
		return err
	})
	return st, err
}

// issue replaces the unused code of a device. A collision with the live code of
// another device is a duplicate error, after which the caller starts over.
func (r *Registry) issue(ctx context.Context, c *ent.Client, id uuid.UUID, now time.Time) (*Activation, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return nil, err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	if _, err := c.ActivationCode.Delete().Where(activationcode.UsedAtIsNil(), activationcode.Or(
		activationcode.DeviceID(id),
		activationcode.And(activationcode.Code(code), activationcode.ExpiresAtLTE(now)),
	)).Exec(ctx); err != nil {
		return nil, err
	}
	row, err := c.ActivationCode.Create().SetDeviceID(id).SetCode(code).SetChallenge(uuid.NewString()).
		SetExpiresAt(now.Add(r.opts.CodeTTL)).Save(ctx)
	if err != nil {
		return nil, err
	}
	return activation(row), nil
}

func activation(a *ent.ActivationCode) *Activation {
	return &Activation{Code: a.Code, Challenge: a.Challenge, ExpiresAt: a.ExpiresAt, Used: a.UsedAt != nil}
}

// Lookup returns the state of a device towards a client id without writing. An
// unknown device is ErrUnknownDevice; on a preregistered product the error is
// ErrNotRegistered, which matches it, and the state is StateUnregistered.
func (r *Registry) Lookup(ctx context.Context, productID uuid.UUID, key, clientID string) (Status, error) {
	d, err := r.find(ctx, productID, key)
	if ent.IsNotFound(err) {
		policy, err := r.policy(ctx, productID)
		if err != nil {
			return Status{}, err
		}
		if policy.preregistered {
			return Status{State: StateUnregistered}, ErrNotRegistered
		}
		return Status{}, ErrUnknownDevice
	}
	if err != nil {
		return Status{}, fmt.Errorf("device: find: %w", err)
	}
	var policy productPolicy
	if d.Status == entdevice.StatusInactive {
		if policy, err = r.policy(ctx, productID); err != nil {
			return Status{}, err
		}
	}
	st := Status{Device: d}
	switch {
	case d.Status == entdevice.StatusDisabled:
		st.State = StateDisabled
		return st, nil
	case policy.preregistered:
		st.State = StateRegistered
		return st, nil
	case d.ClientID != clientID:
		st.State = StateForeign
		return st, nil
	case d.Status == entdevice.StatusActive:
		st.State = StateActive
	default:
		st.State = StatePending
		if d.SerialNumber == "" && policy.requireProof {
			st.State = StateUnproven
			return st, nil
		}
	}
	row, err := r.store.Client(ctx).ActivationCode.Query().Where(activationcode.DeviceID(d.ID)).
		Order(ent.Desc(activationcode.FieldCreatedAt, activationcode.FieldID)).First(ctx)
	switch {
	case ent.IsNotFound(err):
	case err != nil:
		return Status{}, fmt.Errorf("device: activation code: %w", err)
	case st.State == StateActive || (row.UsedAt == nil && row.ExpiresAt.After(r.now())):
		st.Activation = activation(row)
	}
	return st, nil
}

// Confirm activates the device that waits for code. With a userID, as from the
// App, that user becomes the owner and wrong codes are counted against them;
// without one, as from a command-line tool, the device is activated unowned.
func (r *Registry) Confirm(ctx context.Context, code string, userID *uuid.UUID) (*ent.Device, error) {
	if _, ok := tenancy.Tenant(ctx); !ok {
		// Codes are only unique within a tenant.
		return nil, errors.New("device: confirm needs a context bound to a tenant")
	}
	if userID == nil {
		return r.confirm(ctx, strings.TrimSpace(code), nil, "")
	}
	return r.confirmAs(ctx, code, *userID, "")
}

// confirmAs is Confirm for a user, with a name for the device unless it is
// empty. It takes claim codes too, under the same limit of wrong codes.
func (r *Registry) confirmAs(ctx context.Context, code string, userID uuid.UUID, name string) (*ent.Device, error) {
	// The attempt is counted before it is made, so that guesses made at the
	// same time cannot pass the limit together.
	tenant, _ := tenancy.Tenant(ctx)
	guesses := "device:confirm:" + tenant.String() + ":" + userID.String()
	n, err := r.counts.Incr(ctx, guesses, 1, confirmWindow)
	if err != nil {
		return nil, fmt.Errorf("device: count attempt: %w", err)
	}
	if n > int64(r.opts.ConfirmFailures) {
		return nil, ErrTooManyAttempts
	}
	var d *ent.Device
	if claim, ok := NormalizeClaimCode(code); ok {
		d, err = r.redeem(ctx, claim, userID, name)
	} else {
		d, err = r.confirm(ctx, strings.TrimSpace(code), &userID, name)
	}
	if !errors.Is(err, ErrCodeNotFound) { // only wrong codes count
		// Best effort: a count that stays too high only limits this user.
		_, _ = r.counts.Incr(ctx, guesses, -1, confirmWindow)
	}
	return d, err
}

func (r *Registry) confirm(ctx context.Context, code string, userID *uuid.UUID, name string) (d *ent.Device, err error) {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return nil, ErrCodeNotFound
	}
	now := r.now()
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// First the user: nothing is bound to an account that is being deleted.
		if userID != nil {
			if err := iam.LockUser(ctx, c, *userID); err != nil {
				return err
			}
		}
		row, err := c.ActivationCode.Query().Where(activationcode.Code(code), activationcode.UsedAtIsNil()).Only(ctx)
		if ent.IsNotFound(err) {
			used, err := c.ActivationCode.Query().
				Where(activationcode.Code(code), activationcode.UsedAtNotNil(), activationcode.ExpiresAtGT(now)).Exist(ctx)
			if err != nil {
				return err
			}
			if used {
				return ErrAlreadyBound
			}
			return ErrCodeNotFound
		}
		if err != nil {
			return err
		}
		if !row.ExpiresAt.After(now) {
			return ErrCodeExpired
		}
		waiting, err := c.Device.Query().Where(entdevice.ID(row.DeviceID)).WithProduct().Only(ctx)
		if err != nil {
			return err
		}
		// A code from before the product became preregistered.
		if waiting.Edges.Product.Provisioning == category.ProvisioningPreregistered {
			return ErrCodeNotFound
		}
		where := []predicate.Device{entdevice.ID(row.DeviceID), entdevice.StatusEQ(entdevice.StatusInactive)}
		if waiting.Edges.Product.RequireProof {
			if waiting.Status == entdevice.StatusInactive && waiting.SerialNumber == "" {
				return ErrProofRequired
			}
			where = append(where, entdevice.SerialNumberNEQ(""))
		}
		// Device before code: the lock order of record, which changeHands keeps.
		if _, err := r.changeHands(ctx, c, row.DeviceID, handing{}, func() error {
			activate := c.Device.Update().Where(where...).SetStatus(entdevice.StatusActive).SetActivatedAt(now)
			if name != "" {
				activate.SetName(name)
			}
			n, err := activate.Save(ctx)
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrAlreadyBound
			}
			u := c.ActivationCode.Update().
				Where(activationcode.ID(row.ID), activationcode.UsedAtIsNil(), activationcode.ExpiresAtGT(now)).SetUsedAt(now)
			if userID != nil {
				u.SetUsedBy(*userID)
			}
			if n, err = u.Save(ctx); err != nil {
				return err
			}
			if n != 1 { // withdrawn in the meantime
				return ErrCodeNotFound
			}
			if userID != nil {
				owned, err := c.DeviceBinding.Query().
					Where(devicebinding.DeviceID(row.DeviceID), devicebinding.RoleEQ(devicebinding.RoleOwner)).Exist(ctx)
				if err != nil {
					return err
				}
				if owned {
					return ErrAlreadyBound
				}
				if err := c.DeviceBinding.Create().SetDeviceID(row.DeviceID).SetUserID(*userID).
					SetRole(devicebinding.RoleOwner).Exec(ctx); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		d, err = c.Device.Get(ctx, row.DeviceID)
		return err
	})
	switch {
	case err == nil:
		return d, nil
	case errors.Is(err, ErrCodeNotFound), errors.Is(err, ErrCodeExpired), errors.Is(err, ErrAlreadyBound),
		errors.Is(err, ErrProofRequired):
		return nil, err
	}
	return nil, fmt.Errorf("device: confirm: %w", err)
}

// SetSerial records the serial number that the client of a device has proven to
// hold the key of. It does nothing when the client id has changed since, or
// another serial number is already recorded for an active device.
func (r *Registry) SetSerial(ctx context.Context, id uuid.UUID, clientID, serial string) error {
	err := r.store.Client(ctx).Device.Update().Where(
		entdevice.ID(id), entdevice.ClientID(clientID),
		entdevice.Or(entdevice.StatusEQ(entdevice.StatusInactive), entdevice.SerialNumber("")),
	).SetSerialNumber(serial).Exec(ctx)
	if err != nil {
		return fmt.Errorf("device: set serial number: %w", err)
	}
	return nil
}

// Prove records that clientID holds the key of serial, after the caller has
// verified it, for an inactive device of a product that requires proof. The
// device becomes that client's: a code issued to another one is withdrawn, and
// the next check-in gets one.
func (r *Registry) Prove(ctx context.Context, id uuid.UUID, clientID, serial string) error {
	if clientID == "" || !ValidSerial(serial) {
		return ErrUnknownDevice
	}
	err := r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// Device before code: the lock order of record.
		n, err := c.Device.Update().Where(entdevice.ID(id), entdevice.StatusEQ(entdevice.StatusInactive)).
			SetClientID(clientID).SetSerialNumber(serial).Save(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrUnknownDevice
		}
		return withdrawUnused(ctx, c, id)
	})
	if err != nil && !errors.Is(err, ErrUnknownDevice) {
		return fmt.Errorf("device: prove: %w", err)
	}
	return err
}

func withdrawUnused(ctx context.Context, c *ent.Client, ids ...uuid.UUID) error {
	_, err := c.ActivationCode.Delete().Where(activationcode.DeviceIDIn(ids...), activationcode.UsedAtIsNil()).Exec(ctx)
	return err
}

// productPolicy is what a product asks of the registry.
type productPolicy struct{ requireProof, preregistered bool }

// policy reads it. A product that does not exist asks for nothing: what follows
// fails on the missing reference.
func (r *Registry) policy(ctx context.Context, productID uuid.UUID) (productPolicy, error) {
	p, err := r.store.Client(ctx).Product.Query().Where(product.ID(productID)).
		Select(product.FieldRequireProof, product.FieldProvisioning).Only(ctx)
	if ent.IsNotFound(err) {
		return productPolicy{}, nil
	}
	if err != nil {
		return productPolicy{}, fmt.Errorf("device: read product: %w", err)
	}
	return productPolicy{
		requireProof:  p.RequireProof,
		preregistered: p.Provisioning == category.ProvisioningPreregistered,
	}, nil
}

// Withdraw deletes the unused code with that challenge, for a device whose
// proof was wrong: it can then not be confirmed.
func (r *Registry) Withdraw(ctx context.Context, id uuid.UUID, challenge string) error {
	_, err := r.store.Client(ctx).ActivationCode.Delete().Where(
		activationcode.DeviceID(id), activationcode.Challenge(challenge), activationcode.UsedAtIsNil()).Exec(ctx)
	if err != nil {
		return fmt.Errorf("device: withdraw code: %w", err)
	}
	return nil
}

// Reclaim gives an active device a new client id, after the caller has verified
// that it holds the key of serial, which must be the recorded one. It raises
// the credential epoch, which revokes the tokens of the client before.
func (r *Registry) Reclaim(ctx context.Context, id uuid.UUID, serial, clientID string) error {
	if serial == "" || clientID == "" {
		return ErrUnknownDevice
	}
	n, err := r.store.Client(ctx).Device.Update().Where(
		entdevice.ID(id), entdevice.StatusEQ(entdevice.StatusActive), entdevice.SerialNumber(serial),
	).SetClientID(clientID).AddCredentialEpoch(1).Save(ctx)
	if err != nil {
		return fmt.Errorf("device: reclaim: %w", err)
	}
	if n != 1 {
		return ErrUnknownDevice
	}
	return nil
}

func (r *Registry) find(ctx context.Context, productID uuid.UUID, key string) (*ent.Device, error) {
	return r.store.Client(ctx).Device.Query().
		Where(entdevice.ProductID(productID), entdevice.DeviceKey(key)).Only(ctx)
}

// count adds one to a windowed counter and refuses above limit.
func (r *Registry) count(ctx context.Context, what, who string, window time.Duration, limit int) error {
	n, err := r.counts.Incr(ctx, "device:"+what+":"+who, 1, window)
	if err != nil {
		return fmt.Errorf("device: count %s: %w", what, err)
	}
	if n > int64(limit) {
		return ErrRateLimited
	}
	return nil
}

// Limits of reported values, in bytes.
const (
	maxVersion = 64
	maxBoard   = 64
	maxIP      = 45
	maxTag     = 35
	// A key or client id over this is refused rather than cut.
	maxIdentity = 128
)

func (r Report) bounded() Report {
	r.FirmwareVersion = clean(r.FirmwareVersion, maxVersion)
	r.BoardType = clean(r.BoardType, maxBoard)
	r.IP = clean(r.IP, maxIP)
	if len(r.Language) > maxTag || core.ParseLanguage(r.Language) != r.Language {
		r.Language = "" // unknown
	}
	return r
}

// clean drops control characters and invalid UTF-8, and cuts to max bytes.
func clean(s string, max int) string {
	s = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || c == utf8.RuneError {
			return -1
		}
		return c
	}, strings.ToValidUTF8(s, ""))
	for len(s) > max {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
	}
	return s
}
