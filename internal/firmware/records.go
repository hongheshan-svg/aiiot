package firmware

// The record of one device and one firmware, and every rule about who is
// offered what. A record goes
//
//	pending -> offered -> downloading -> succeeded
//	   ^___________|___________|  (an attempt failed and some are left)
//	                              -> failed    (none left, or no word in time)
//	any open one -> cancelled
//
// Whoever writes a record of a device locks the rows in this order: the device,
// the firmware, the campaign, the record.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entfirmware "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
)

// Why a record failed or was cancelled.
const (
	// The device fetched the image and came back with another version.
	codeNotInstalled = "not_installed"
	// The device came back without having fetched it.
	codeNotDownloaded = "not_downloaded"
	// Neither the version nor a word from the device in time.
	codeNoReturn = "no_return"
	// The device was told to restart and has not asked since.
	codeNoRestart = "no_return_after_restart"
	// The device never came for it.
	codeExpired = "expired"
	// The device said that it failed.
	codeDeviceFailed = "device_failed"
	// The link of the device is not encrypted and its product does not allow
	// control over such a link. Not a failure: the record waits.
	codeInsecure = "insecure_link"

	codeCancelled  = "cancelled" // by an operator
	codeSuperseded = "superseded"
	codeWithdrawn  = "withdrawn"
	codeEnded      = "campaign_ended"
	codeCurrent    = "already_current"
	codeChanged    = "device_changed_hands" // written by package device
)

// revivable: a campaign may take up a record cancelled for this reason. A
// failed or succeeded record is only started anew by somebody.
func revivable(code string) bool {
	return code == codeSuperseded || code == codeChanged || code == codeEnded || code == codeInsecure
}

// Offer is what a device is to install.
type Offer struct {
	Version, Component, SHA256 string
	Size                       int64
	// Force: install although the version is not newer.
	Force bool

	path, base string
}

// URL is the download link below base; the public URL of the node when base is
// empty.
func (o Offer) URL(base string) string {
	if base == "" {
		base = o.base
	}
	return strings.TrimSuffix(base, "/") + o.path
}

// Seen is what a device says it runs.
type Seen struct {
	Version, Board string
	// Components are the versions of the other parts, by component.
	Components map[string]string
	// Encrypted: the report came over an encrypted link.
	Encrypted bool
}

// Insecure is the reason of an upgrade that is withheld from an unencrypted link.
const Insecure = codeInsecure

// allows reports whether a device may be given firmware over a link: installing
// is control, so an unencrypted one needs the product's consent.
func allows(d *ent.Device, encrypted bool) bool {
	return encrypted || d.Edges.Product.AllowPlaintextControl
}

// withhold records, on what a device would be offered now, that its link does
// not allow it. A campaign gets a record to count the device by.
func (s *Service) withhold(ctx context.Context, c *ent.Client, d *ent.Device, component, board, version string) error {
	if d.Status != entdevice.StatusActive || d.ParentID != nil {
		return nil
	}
	r, err := openRecord(ctx, c, d.ID, component)
	if err != nil || r != nil && r.Status != otarecord.StatusPending {
		return err
	}
	ch, err := s.pick(ctx, c, d, r, component, board, version, false)
	if err != nil || ch == nil {
		return err
	}
	if ch.record != nil && ch.record.Status == otarecord.StatusPending && ch.record.Error == codeInsecure {
		return nil
	}
	if ok, err := s.hold(ctx, c, ch); err != nil || !ok {
		return err
	}
	_, err = s.write(ctx, c, d, ch, version, func(m *ent.OTARecordMutation) { m.SetError(codeInsecure) })
	return err
}

// version of a component, "" if unknown.
func running(d *ent.Device, component string) string {
	if component == "" {
		return d.FirmwareVersion
	}
	return d.ComponentVersions[component]
}

// lock takes the row of a device for the transaction and reads it. It comes
// back with its product.
func (s *Service) lock(ctx context.Context, c *ent.Client, deviceID uuid.UUID) (*ent.Device, error) {
	n, err := c.Device.Update().Where(entdevice.ID(deviceID)).SetUpdatedAt(s.now()).Save(ctx)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrUnknownDevice
	}
	return c.Device.Query().Where(entdevice.ID(deviceID)).WithProduct().Only(ctx)
}

func openRecord(ctx context.Context, c *ent.Client, deviceID uuid.UUID, component string) (*ent.OTARecord, error) {
	r, err := c.OTARecord.Query().Where(otarecord.DeviceID(deviceID), otarecord.Component(component), otarecord.Open(true)).
		WithFirmware().WithCampaign().Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return r, err
}

func recordOf(ctx context.Context, c *ent.Client, deviceID, firmwareID uuid.UUID) (*ent.OTARecord, error) {
	r, err := c.OTARecord.Query().Where(otarecord.DeviceID(deviceID), otarecord.FirmwareID(firmwareID)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return r, err
}

// dormant: a record that waits for a campaign which offers nothing now. It does
// not stand in the way of anything else.
func dormant(r *ent.OTARecord) bool {
	return r.Status == otarecord.StatusPending && r.Source == otarecord.SourceCampaign &&
		(r.Edges.Campaign == nil || r.Edges.Campaign.Status != otacampaign.StatusRunning)
}

func cancel(ctx context.Context, c *ent.Client, id uuid.UUID, code string, at time.Time) error {
	return c.OTARecord.UpdateOneID(id).SetStatus(otarecord.StatusCancelled).SetOpen(false).SetError(code).
		SetFinishedAt(at).SetAwaitingRestart(false).Exec(ctx)
}

func (s *Service) succeed(ctx context.Context, c *ent.Client, r *ent.OTARecord) error {
	return c.OTARecord.UpdateOneID(r.ID).SetStatus(otarecord.StatusSucceeded).SetOpen(false).SetError("").
		SetFinishedAt(s.now()).SetAwaitingRestart(false).Exec(ctx)
}

// failAttempt counts an offer that came to nothing: the record waits for the
// next one, or fails when there is none left.
func (s *Service) failAttempt(ctx context.Context, c *ent.Client, r *ent.OTARecord, code string) error {
	u := c.OTARecord.UpdateOneID(r.ID).AddFailures(1).SetError(code).SetAwaitingRestart(false)
	ended := r.Source == otarecord.SourceCampaign && r.Edges.Campaign != nil &&
		r.Edges.Campaign.Status == otacampaign.StatusDone
	switch {
	case r.Attempts >= s.o.Attempts:
		u.SetStatus(otarecord.StatusFailed).SetOpen(false).SetFinishedAt(s.now())
	case ended:
		u.SetStatus(otarecord.StatusCancelled).SetOpen(false).SetFinishedAt(s.now()).SetError(codeEnded)
	default:
		u.SetStatus(otarecord.StatusPending).ClearOfferedAt().ClearFetchedAt().ClearRestartedAt()
	}
	return u.Exec(ctx)
}

// settle brings the record of a component up to date with the version that the
// device reports. restarted: the report is one that a device only makes when it
// starts, so an offer it was given before has come to nothing unless it now
// runs the version. It returns the campaign in which an attempt failed.
func (s *Service) settle(ctx context.Context, c *ent.Client, deviceID uuid.UUID, component, version string,
	restarted bool) (failedIn *uuid.UUID, err error) {
	r, err := openRecord(ctx, c, deviceID, component)
	if err != nil {
		return nil, err
	}
	if r == nil {
		// A device that comes back after it was given up on.
		late, err := c.OTARecord.Query().Where(otarecord.DeviceID(deviceID), otarecord.Component(component),
			otarecord.StatusEQ(otarecord.StatusFailed), otarecord.Error(codeNoReturn)).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, l := range late {
			if sameVersion(version, l.ToVersion) && (!sameVersion(l.FromVersion, l.ToVersion) || l.FetchedAt != nil) {
				return nil, s.succeed(ctx, c, l)
			}
		}
		return nil, nil
	}
	// The same version proves nothing about a reinstallation unless the image
	// was fetched.
	again := sameVersion(r.FromVersion, r.ToVersion)
	switch r.Status {
	case otarecord.StatusOffered, otarecord.StatusDownloading:
		switch {
		case sameVersion(version, r.ToVersion) && (!again || r.FetchedAt != nil):
			return nil, s.succeed(ctx, c, r)
		case restarted && version != "":
			code := codeNotDownloaded
			if r.FetchedAt != nil {
				code = codeNotInstalled
			}
			return r.CampaignID, s.failAttempt(ctx, c, r, code)
		}
	default: // pending
		switch {
		case r.Force && again:
		case sameVersion(version, r.ToVersion) && r.Attempts > 0:
			return nil, s.succeed(ctx, c, r)
		case sameVersion(version, r.ToVersion):
			return nil, cancel(ctx, c, r.ID, codeCurrent, s.now())
		case !r.Force && newer(version, r.ToVersion):
			return nil, cancel(ctx, c, r.ID, codeSuperseded, s.now())
		}
	}
	return nil, nil
}

// fits: whether a released firmware is for a device that runs version on board.
func fits(f *ent.Firmware, board, version string) bool {
	if f.BoardType != "" && f.BoardType != board {
		return false
	}
	return f.MinVersion == "" || sameVersion(version, f.MinVersion) || newer(version, f.MinVersion)
}

// better says which of two releases that both fit is preferred: the newer one,
// and of one version the one for this board alone.
func better(a, b *ent.Firmware) bool {
	if b == nil || newer(a.Version, b.Version) {
		return true
	}
	return sameVersion(a.Version, b.Version) && a.BoardType != "" && b.BoardType == ""
}

// available is the newest released firmware of a component that is newer than
// what the device runs, nil if there is none.
func available(ctx context.Context, c *ent.Client, d *ent.Device, component, board, version string) (*ent.Firmware, error) {
	rows, err := c.Firmware.Query().Where(entfirmware.ProductID(d.ProductID), entfirmware.Component(component),
		entfirmware.StatusEQ(entfirmware.StatusReleased), entfirmware.BoardTypeIn("", board)).All(ctx)
	if err != nil {
		return nil, err
	}
	var best *ent.Firmware
	for _, f := range rows {
		if fits(f, board, version) && newer(f.Version, version) && better(f, best) {
			best = f
		}
	}
	return best, nil
}

// choice is a firmware to offer, the record it goes into if there is one, and
// the campaign it is offered for.
type choice struct {
	firmware *ent.Firmware
	record   *ent.OTARecord
	campaign *ent.OTACampaign // nil for one that somebody started
	force    bool
}

// fromCampaigns picks what the running campaigns have for a device. restarting:
// only those that may tell a device to restart.
func (s *Service) fromCampaigns(ctx context.Context, c *ent.Client, d *ent.Device, component, board, version string,
	restarting bool) (*choice, error) {
	q := c.OTACampaign.Query().Where(otacampaign.StatusEQ(otacampaign.StatusRunning),
		otacampaign.HasFirmwareWith(entfirmware.ProductID(d.ProductID), entfirmware.Component(component),
			entfirmware.StatusEQ(entfirmware.StatusReleased)))
	if restarting {
		q.Where(otacampaign.Restart(true))
	}
	rows, err := q.WithFirmware().Order(ent.Desc(otacampaign.FieldID)).All(ctx)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	t, err := c.Tenant.Get(ctx, d.TenantID)
	if err != nil {
		return nil, err
	}
	var best *choice
	for _, k := range rows {
		f := k.Edges.Firmware
		isNewer := newer(f.Version, version)
		if version == "" || !fits(f, board, version) || !isNewer && !k.Reinstall ||
			!selected(k, d.ID) || !inWindow(k, t.Timezone, s.o.Now()) {
			continue
		}
		if best != nil && !better(f, best.firmware) {
			continue
		}
		r, err := recordOf(ctx, c, d.ID, f.ID)
		if err != nil {
			return nil, err
		}
		if r != nil && !(r.Status == otarecord.StatusCancelled && revivable(r.Error)) {
			continue // done, given up, or cancelled on purpose
		}
		best = &choice{firmware: f, record: r, campaign: k, force: !isNewer}
	}
	return best, nil
}

// pick decides what a device may be given for one component now: the record it
// waits for, or what a campaign has for it. r is its open record, which is not
// under way. restarting: only what may make the device restart.
func (s *Service) pick(ctx context.Context, c *ent.Client, d *ent.Device, r *ent.OTARecord, component, board, version string,
	restarting bool) (*choice, error) {
	if r == nil || dormant(r) {
		ch, err := s.fromCampaigns(ctx, c, d, component, board, version, restarting)
		if err != nil || ch == nil || r == nil {
			return ch, err
		}
		if ch.firmware.ID != r.FirmwareID {
			return ch, cancel(ctx, c, r.ID, codeSuperseded, s.now())
		}
		ch.record = r
		return ch, nil
	}
	f := r.Edges.Firmware
	if f.Status != entfirmware.StatusReleased || !fits(f, board, version) {
		return nil, nil
	}
	ch := &choice{firmware: f, record: r, force: r.Force}
	if r.Source == otarecord.SourceCampaign {
		t, err := c.Tenant.Get(ctx, d.TenantID)
		if err != nil {
			return nil, err
		}
		k := r.Edges.Campaign
		if !inWindow(k, t.Timezone, s.o.Now()) || restarting && !k.Restart {
			return nil, nil
		}
		ch.campaign = k
	}
	return ch, nil
}

// hold writes the firmware and the campaign of a choice, which is what makes a
// withdrawal or a pause wait for this transaction, or be seen by it. It reports
// false if either came first.
func (s *Service) hold(ctx context.Context, c *ent.Client, ch *choice) (bool, error) {
	n, err := c.Firmware.Update().Where(entfirmware.ID(ch.firmware.ID), entfirmware.StatusEQ(entfirmware.StatusReleased)).
		SetUpdatedAt(s.now()).Save(ctx)
	if err != nil || n == 0 || ch.campaign == nil {
		return n > 0, err
	}
	n, err = c.OTACampaign.Update().
		Where(otacampaign.ID(ch.campaign.ID), otacampaign.StatusEQ(otacampaign.StatusRunning)).
		SetUpdatedAt(s.now()).Save(ctx)
	return n > 0, err
}

// write puts a choice into its record, creating it if there is none. A record
// that a campaign takes up again starts afresh.
func (s *Service) write(ctx context.Context, c *ent.Client, d *ent.Device, ch *choice, version string,
	change func(*ent.OTARecordMutation)) (uuid.UUID, error) {
	if ch.record == nil {
		u := c.OTARecord.Create().SetDeviceID(d.ID).SetFirmwareID(ch.firmware.ID).SetComponent(ch.firmware.Component).
			SetCampaignID(ch.campaign.ID).SetSource(otarecord.SourceCampaign).SetForce(ch.force).
			SetFromVersion(version).SetToVersion(ch.firmware.Version).SetRequestedAt(s.now())
		change(u.Mutation())
		r, err := u.Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		return r.ID, nil
	}
	u := c.OTARecord.UpdateOneID(ch.record.ID).SetOpen(true).SetFromVersion(version)
	if ch.record.Error == codeInsecure {
		u.SetError("")
	}
	if ch.record.Status == otarecord.StatusCancelled {
		u.SetStatus(otarecord.StatusPending).SetAttempts(0).SetFailures(0).SetError("").
			SetSource(otarecord.SourceCampaign).SetCampaignID(ch.campaign.ID).SetForce(ch.force).
			SetRequestedAt(s.now()).ClearOfferedAt().ClearFetchedAt().ClearFinishedAt().ClearRestartedAt()
	}
	change(u.Mutation())
	return ch.record.ID, u.Exec(ctx)
}

// offer decides what a device is offered for one component now, and records it.
// resend: give an offer that was not fetched again, as to a device that has
// connected anew; it is no further attempt.
func (s *Service) offer(ctx context.Context, c *ent.Client, d *ent.Device, component, board, version string,
	resend bool) (*Offer, error) {
	if d.Status != entdevice.StatusActive || d.ParentID != nil {
		return nil, nil
	}
	r, err := openRecord(ctx, c, d.ID, component)
	if err != nil {
		return nil, err
	}
	switch {
	case r == nil:
	case r.Status == otarecord.StatusDownloading:
		return nil, nil
	case r.Status == otarecord.StatusOffered:
		if !resend || r.Edges.Firmware.Status != entfirmware.StatusReleased || !s.reserve(slotKey(d.ID, r.FirmwareID)) {
			return nil, nil
		}
		return s.issue(d, r.ID, r.Edges.Firmware, r.Force), nil
	}
	ch, err := s.pick(ctx, c, d, r, component, board, version, false)
	if err != nil || ch == nil {
		return nil, err
	}
	if ok, err := s.hold(ctx, c, ch); err != nil || !ok {
		return nil, err
	}
	// No place: the device is simply not offered it this time.
	if !s.reserve(slotKey(d.ID, ch.firmware.ID)) {
		return nil, nil
	}
	attempts := 1
	if ch.record != nil && ch.record.Status != otarecord.StatusCancelled {
		attempts = ch.record.Attempts + 1
	}
	id, err := s.write(ctx, c, d, ch, version, func(m *ent.OTARecordMutation) {
		m.SetStatus(otarecord.StatusOffered)
		m.SetAttempts(attempts)
		m.SetOfferedAt(s.now())
		m.ClearFetchedAt()
		m.SetAwaitingRestart(false)
	})
	if err != nil {
		return nil, err
	}
	return s.issue(d, id, ch.firmware, ch.force), nil
}

// issue makes the offer of a record, with a fresh link.
func (s *Service) issue(d *ent.Device, record uuid.UUID, f *ent.Firmware, force bool) *Offer {
	return &Offer{Version: f.Version, Component: f.Component, SHA256: f.Sha256, Size: f.Size, Force: force,
		path: s.link(d.TenantID, record), base: s.o.PublicURL}
}

// serves reports whether the service can offer anything.
func (s *Service) serves() bool { return s != nil && s.key != nil && s.blob != nil }

// idle reports, without locking anything, that there is nothing to settle or to
// offer for a device: the usual case.
func (s *Service) idle(ctx context.Context, deviceID uuid.UUID) (bool, error) {
	c := s.store.Client(ctx)
	busy, err := c.OTARecord.Query().Where(otarecord.DeviceID(deviceID),
		otarecord.Or(otarecord.Open(true), otarecord.Error(codeNoReturn))).Exist(ctx)
	if err != nil || busy {
		return false, err
	}
	running, err := c.OTACampaign.Query().Where(otacampaign.StatusEQ(otacampaign.StatusRunning)).Exist(ctx)
	return !running, err
}

// CheckIn is for a device that asks when it starts: it settles what the device
// was offered before against what it now runs, and returns what it is to
// install, nil for nothing.
func (s *Service) CheckIn(ctx context.Context, deviceID uuid.UUID, seen Seen) (*Offer, error) {
	if !s.serves() {
		return nil, nil
	}
	if idle, err := s.idle(ctx, deviceID); err != nil || idle {
		return nil, err
	}
	var out *Offer
	var failedIn *uuid.UUID
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) (err error) {
		out, failedIn = nil, nil
		d, err := s.lock(ctx, c, deviceID)
		if err != nil {
			return err
		}
		// It is back.
		if err := c.OTARecord.Update().Where(otarecord.DeviceID(deviceID), otarecord.AwaitingRestart(true)).
			SetAwaitingRestart(false).Exec(ctx); err != nil {
			return err
		}
		if failedIn, err = s.settle(ctx, c, deviceID, "", seen.Version, true); err != nil {
			return err
		}
		if !allows(d, seen.Encrypted) {
			return s.withhold(ctx, c, d, "", seen.Board, seen.Version)
		}
		out, err = s.offer(ctx, c, d, "", seen.Board, seen.Version, false)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("firmware: check in: %w", err)
	}
	s.autoPause(ctx, failedIn)
	return out, nil
}

// Restart decides that an idle connected device, of a protocol whose devices
// ask when they start, is told to restart now to fetch what waits for it. It
// records that before it says yes, so a device is told at most once for an
// attempt. encrypted says what the link of the device is.
func (s *Service) Restart(ctx context.Context, deviceID uuid.UUID, encrypted bool) (bool, error) {
	if !s.serves() {
		return false, nil
	}
	if idle, err := s.idle(ctx, deviceID); err != nil || idle {
		return false, err
	}
	var out bool
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out = false
		d, err := s.lock(ctx, c, deviceID)
		if err != nil {
			return err
		}
		if d.Status != entdevice.StatusActive || d.ParentID != nil {
			return nil
		}
		if !allows(d, encrypted) {
			return s.withhold(ctx, c, d, "", d.BoardType, d.FirmwareVersion)
		}
		r, err := openRecord(ctx, c, deviceID, "")
		if err != nil || r != nil && (r.Status != otarecord.StatusPending || r.RestartedAt != nil && !dormant(r)) {
			return err
		}
		ch, err := s.pick(ctx, c, d, r, "", d.BoardType, d.FirmwareVersion, true)
		if err != nil || ch == nil {
			return err
		}
		if ok, err := s.hold(ctx, c, ch); err != nil || !ok {
			return err
		}
		if !s.reserve(slotKey(d.ID, ch.firmware.ID)) {
			return nil
		}
		_, err = s.write(ctx, c, d, ch, d.FirmwareVersion, func(m *ent.OTARecordMutation) {
			m.SetRestartedAt(s.now())
			m.SetAwaitingRestart(true)
		})
		out = err == nil
		return err
	})
	if err != nil {
		return false, fmt.Errorf("firmware: restart: %w", err)
	}
	return out, nil
}

// Connected records what a device that is told to upgrade says it runs when it
// connects, and settles its records.
func (s *Service) Connected(ctx context.Context, deviceID uuid.UUID, seen Seen) error {
	if s == nil {
		return nil
	}
	var failed []*uuid.UUID
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		failed = nil
		d, err := s.lock(ctx, c, deviceID)
		if err != nil {
			return err
		}
		u := c.Device.UpdateOneID(deviceID)
		if seen.Version != "" {
			u.SetFirmwareVersion(seen.Version)
		}
		if seen.Board != "" {
			u.SetBoardType(seen.Board)
		}
		if seen.Components != nil {
			u.SetComponentVersions(seen.Components)
		}
		if err := u.Exec(ctx); err != nil {
			return err
		}
		versions := map[string]string{"": seen.Version}
		for k, v := range seen.Components {
			versions[k] = v
		}
		if seen.Version == "" {
			versions[""] = d.FirmwareVersion
		}
		for component, version := range versions {
			id, err := s.settle(ctx, c, deviceID, component, version, false)
			if err != nil {
				return err
			}
			failed = append(failed, id)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("firmware: connected: %w", err)
	}
	for _, id := range failed {
		s.autoPause(ctx, id)
	}
	return nil
}

// Offers returns what a connected device is to be told to install, one for each
// of its components at most. resend is true for the first call of a
// connection. encrypted says what the link of the device is; see allows.
func (s *Service) Offers(ctx context.Context, deviceID uuid.UUID, resend, encrypted bool) ([]Offer, error) {
	if !s.serves() {
		return nil, nil
	}
	if idle, err := s.idle(ctx, deviceID); err != nil || idle {
		return nil, err
	}
	var out []Offer
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out = nil
		d, err := s.lock(ctx, c, deviceID)
		if err != nil {
			return err
		}
		components := []string{""}
		for k := range d.ComponentVersions {
			components = append(components, k)
		}
		for _, component := range components {
			if !allows(d, encrypted) {
				if err := s.withhold(ctx, c, d, component, d.BoardType, running(d, component)); err != nil {
					return err
				}
				continue
			}
			o, err := s.offer(ctx, c, d, component, d.BoardType, running(d, component), resend)
			if err != nil {
				return err
			}
			if o != nil {
				out = append(out, *o)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("firmware: offers: %w", err)
	}
	return out, nil
}

// Report takes what a device says about an upgrade under way.
func (s *Service) Report(ctx context.Context, deviceID uuid.UUID, m core.OTAStatus) error {
	if s == nil {
		return nil
	}
	var failedIn *uuid.UUID
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		failedIn = nil
		if _, err := s.lock(ctx, c, deviceID); err != nil {
			return err
		}
		r, err := openRecord(ctx, c, deviceID, m.Component)
		if err != nil || r == nil || !sameVersion(r.ToVersion, m.Version) ||
			r.Status != otarecord.StatusOffered && r.Status != otarecord.StatusDownloading {
			return err
		}
		switch m.State {
		case core.OTADownloading:
			// A word from the device: the time it has starts again.
			return c.OTARecord.UpdateOneID(r.ID).SetStatus(otarecord.StatusDownloading).SetOfferedAt(s.now()).Exec(ctx)
		case core.OTAFailed:
			failedIn = r.CampaignID
			return s.failAttempt(ctx, c, r, codeDeviceFailed)
		case core.OTASucceeded:
			return s.succeed(ctx, c, r)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("firmware: report: %w", err)
	}
	s.autoPause(ctx, failedIn)
	return nil
}

// Request is somebody asking for the upgrade of one device.
type Request struct {
	// FirmwareID is what to install; uuid.Nil is the newest release of the main
	// firmware.
	FirmwareID uuid.UUID
	// Reinstall allows a version that is not newer than the present one.
	Reinstall bool
	// Owner: the user who holds the device asks, not an operator.
	Owner bool
}

// upgradable says whether a device can be upgraded at all.
func (s *Service) upgradable(d *ent.Device) (Support, error) {
	if d.ParentID != nil {
		return Support{}, ErrBehindGateway
	}
	if s.o.Support != nil {
		if sup, ok := s.o.Support(d.Edges.Product.Protocol); ok {
			return sup, nil
		}
	}
	return Support{}, ErrUnsupported
}

// Start starts an upgrade of one device, anew if it had failed.
func (s *Service) Start(ctx context.Context, deviceID uuid.UUID, q Request) (row *ent.OTARecord, err error) {
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		d, err := s.lock(ctx, c, deviceID)
		if err != nil {
			return err
		}
		if d.Status == entdevice.StatusDisabled {
			return ErrDisabled
		}
		if _, err := s.upgradable(d); err != nil {
			return err
		}
		var f *ent.Firmware
		if q.FirmwareID == uuid.Nil {
			if f, err = available(ctx, c, d, "", d.BoardType, d.FirmwareVersion); err != nil {
				return err
			}
		} else if f, err = s.Get(ctx, q.FirmwareID); err != nil {
			return err
		}
		if f == nil {
			r, err := openRecord(ctx, c, deviceID, "")
			switch {
			case err != nil:
				return err
			case r != nil && !dormant(r):
				return ErrInProgress
			}
			return ErrNothing
		}
		if f.Status != entfirmware.StatusReleased {
			return ErrState
		}
		current := running(d, f.Component)
		if f.ProductID != d.ProductID || !fits(f, d.BoardType, current) {
			return ErrMismatch
		}
		force := !newer(f.Version, current)
		if force && !q.Reinstall {
			return ErrNotNewer
		}
		open, err := openRecord(ctx, c, deviceID, f.Component)
		if err != nil {
			return err
		}
		if open != nil {
			if !dormant(open) {
				return ErrInProgress
			}
			if open.FirmwareID != f.ID {
				if err := cancel(ctx, c, open.ID, codeSuperseded, s.now()); err != nil {
					return err
				}
			}
		}
		source := otarecord.SourceOperator
		if q.Owner {
			source = otarecord.SourceOwner
		}
		old, err := recordOf(ctx, c, deviceID, f.ID)
		if err != nil {
			return err
		}
		if old == nil {
			row, err = c.OTARecord.Create().SetDeviceID(deviceID).SetFirmwareID(f.ID).SetComponent(f.Component).
				SetSource(source).SetForce(force).SetFromVersion(current).SetToVersion(f.Version).
				SetRequestedAt(s.now()).Save(ctx)
			return err
		}
		row, err = c.OTARecord.UpdateOneID(old.ID).SetStatus(otarecord.StatusPending).SetOpen(true).SetSource(source).
			SetForce(force).SetFromVersion(current).SetAttempts(0).SetFailures(0).SetError("").
			SetRequestedAt(s.now()).ClearOfferedAt().ClearFetchedAt().ClearFinishedAt().
			ClearRestartedAt().SetAwaitingRestart(false).Save(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("firmware: start: %w", err)
	}
	return row, nil
}

// Cancel cancels the upgrades of a device that are under way. A download that
// is running is cut off.
func (s *Service) Cancel(ctx context.Context, deviceID uuid.UUID) error {
	return s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if _, err := s.lock(ctx, c, deviceID); err != nil {
			return err
		}
		n, err := c.OTARecord.Update().Where(otarecord.DeviceID(deviceID), otarecord.Open(true)).
			SetStatus(otarecord.StatusCancelled).SetOpen(false).SetError(codeCancelled).SetFinishedAt(s.now()).
			SetAwaitingRestart(false).Save(ctx)
		if err == nil && n == 0 {
			return ErrNothing
		}
		return err
	})
}

// State is what the holder of a device sees of its main firmware.
type State struct {
	Current string
	// Available is the release the device can have, or is getting.
	Available *ent.Firmware
	// Automatic: it installs without anybody asking.
	Automatic bool
	// Record is the upgrade to Available, nil if none was started.
	Record *ent.OTARecord
}

// State reads the state of a device.
func (s *Service) State(ctx context.Context, deviceID uuid.UUID) (State, error) {
	c := s.store.Client(ctx)
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).WithProduct().Only(ctx)
	if ent.IsNotFound(err) {
		return State{}, ErrUnknownDevice
	}
	if err != nil {
		return State{}, fmt.Errorf("firmware: state: %w", err)
	}
	if _, err := s.upgradable(d); err != nil {
		return State{}, err
	}
	out := State{Current: d.FirmwareVersion}
	open, err := openRecord(ctx, c, deviceID, "")
	if err != nil {
		return State{}, fmt.Errorf("firmware: state: %w", err)
	}
	if open != nil && !dormant(open) && open.Edges.Firmware.Status == entfirmware.StatusReleased {
		out.Available, out.Record, out.Automatic = open.Edges.Firmware, open, open.Source != otarecord.SourceOwner
		return out, nil
	}
	f, err := available(ctx, c, d, "", d.BoardType, d.FirmwareVersion)
	if err != nil || f == nil {
		return out, err
	}
	out.Available = f
	r, err := recordOf(ctx, c, deviceID, f.ID)
	if err != nil {
		return State{}, fmt.Errorf("firmware: state: %w", err)
	}
	// What an earlier holder did is not this one's to see.
	if r != nil && (d.HeldSince == nil || !r.RequestedAt.Before(*d.HeldSince)) {
		out.Record = r
	}
	if r == nil || r.Status == otarecord.StatusCancelled && revivable(r.Error) {
		ch, err := s.fromCampaigns(ctx, c, d, "", d.BoardType, d.FirmwareVersion, false)
		if err != nil {
			return State{}, fmt.Errorf("firmware: state: %w", err)
		}
		out.Automatic = ch != nil && ch.firmware.ID == f.ID
	}
	return out, nil
}
