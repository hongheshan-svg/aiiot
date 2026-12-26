package firmware

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entfirmware "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
)

const (
	// MaxTargetDevices is how many devices one campaign may list.
	MaxTargetDevices = 1000
	// PauseFailureRate is why a campaign paused by itself.
	PauseFailureRate = "failure_rate"
)

// CampaignSpec describes a campaign. Nil thresholds take the default.
type CampaignSpec struct {
	Name       string
	FirmwareID uuid.UUID
	// Target is "all", "percent" or "devices".
	Target    string
	Percent   int
	DeviceIDs []uuid.UUID
	// Reinstall also offers the version to devices that run it or a newer one.
	Reinstall bool
	// Restart tells idle connected devices to restart and fetch it.
	Restart bool
	// The window is "HH:MM" to "HH:MM" in Timezone, or in the tenant's; both
	// empty is any time. A window that ends before it starts spans midnight.
	WindowStart, WindowEnd, Timezone string
	FailurePercent, FailureMinimum   *int
}

func clock(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != 5 {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// inWindow reports whether a campaign offers at t, for a tenant of zone.
func inWindow(k *ent.OTACampaign, zone string, t time.Time) bool {
	from, okFrom := clock(k.WindowStart)
	to, okTo := clock(k.WindowEnd)
	if !okFrom || !okTo || from == to {
		return true
	}
	if k.Timezone != "" {
		zone = k.Timezone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	local := t.In(loc)
	now := local.Hour()*60 + local.Minute()
	if from < to {
		return now >= from && now < to
	}
	return now >= from || now < to
}

// openTime is how long, between a and b, a campaign's window was open for a
// tenant of zone. It stops counting at enough.
func openTime(k *ent.OTACampaign, zone string, a, b time.Time, enough time.Duration) time.Duration {
	from, okFrom := clock(k.WindowStart)
	to, okTo := clock(k.WindowEnd)
	if !okFrom || !okTo || from == to {
		return b.Sub(a)
	}
	if k.Timezone != "" {
		zone = k.Timezone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	if to < from {
		to += 24 * 60
	}
	var out time.Duration
	// From the day before a, whose window may span midnight.
	y, m, d := a.In(loc).Date()
	for i := -1; out < enough; i++ {
		start := time.Date(y, m, d+i, 0, from, 0, 0, loc)
		if !start.Before(b) {
			break
		}
		end := time.Date(y, m, d+i, 0, to, 0, 0, loc)
		if start.Before(a) {
			start = a
		}
		if end.After(b) {
			end = b
		}
		out += max(end.Sub(start), 0)
	}
	return out
}

// bucket places a device in one of a hundred for a campaign, always the same:
// raising the percentage only adds devices.
func bucket(campaign, device uuid.UUID) int {
	sum := sha256.Sum256(append(campaign[:], device[:]...))
	return int(binary.BigEndian.Uint64(sum[:8]) % 100)
}

func selected(k *ent.OTACampaign, device uuid.UUID) bool {
	switch k.Target {
	case otacampaign.TargetAll:
		return true
	case otacampaign.TargetPercent:
		return bucket(k.ID, device) < k.Percent
	default:
		return slices.Contains(k.DeviceIds, device)
	}
}

func between(field string, v *int, low, high int) error {
	if v != nil && (*v < low || *v > high) {
		return invalid(field, "out_of_range", fmt.Sprintf("%d to %d", low, high))
	}
	return nil
}

// CreateCampaign adds a draft campaign for a released firmware.
func (s *Service) CreateCampaign(ctx context.Context, q CampaignSpec) (*ent.OTACampaign, error) {
	c := s.store.Client(ctx)
	if utf8.RuneCountInString(q.Name) > maxName {
		return nil, invalid("name", Format, "too long")
	}
	f, err := s.Get(ctx, q.FirmwareID)
	if err != nil {
		return nil, err
	}
	if f.Status != entfirmware.StatusReleased {
		return nil, ErrState
	}
	switch otacampaign.Target(q.Target) {
	case otacampaign.TargetAll:
		q.Percent, q.DeviceIDs = 100, nil
	case otacampaign.TargetPercent:
		q.DeviceIDs = nil
		if err := between("percent", &q.Percent, 0, 100); err != nil {
			return nil, err
		}
	case otacampaign.TargetDevices:
		q.Percent = 100
		slices.SortFunc(q.DeviceIDs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		q.DeviceIDs = slices.Compact(q.DeviceIDs)
		if len(q.DeviceIDs) == 0 || len(q.DeviceIDs) > MaxTargetDevices {
			return nil, invalid("device_ids", "out_of_range", fmt.Sprintf("1 to %d devices", MaxTargetDevices))
		}
		n, err := c.Device.Query().Where(entdevice.IDIn(q.DeviceIDs...), entdevice.ProductID(f.ProductID),
			entdevice.ParentIDIsNil()).Count(ctx)
		if err != nil {
			return nil, fmt.Errorf("firmware: read the devices: %w", err)
		}
		if n != len(q.DeviceIDs) {
			return nil, invalid("device_ids", NotAllowed, "devices of the product of the firmware, none behind a gateway")
		}
	default:
		return nil, invalid("target", NotAllowed, "all, percent or devices")
	}
	if (q.WindowStart == "") != (q.WindowEnd == "") {
		return nil, invalid("window_end", Required, "a window has a start and an end")
	}
	for _, v := range []struct{ field, value string }{{"window_start", q.WindowStart}, {"window_end", q.WindowEnd}} {
		if _, ok := clock(v.value); !ok && v.value != "" {
			return nil, invalid(v.field, Format, "HH:MM")
		}
	}
	if q.Timezone != "" {
		if _, err := time.LoadLocation(q.Timezone); err != nil || q.Timezone == "Local" {
			return nil, invalid("timezone", Format, "an IANA time zone")
		}
	}
	if err := between("failure_percent", q.FailurePercent, 0, 100); err != nil {
		return nil, err
	}
	if err := between("failure_minimum", q.FailureMinimum, 1, 1_000_000); err != nil {
		return nil, err
	}
	u := c.OTACampaign.Create().SetName(q.Name).SetFirmwareID(f.ID).SetTarget(otacampaign.Target(q.Target)).
		SetPercent(q.Percent).SetReinstall(q.Reinstall).SetRestart(q.Restart).
		SetWindowStart(q.WindowStart).SetWindowEnd(q.WindowEnd).SetTimezone(q.Timezone).
		SetNillableFailurePercent(q.FailurePercent).SetNillableFailureMinimum(q.FailureMinimum)
	if q.DeviceIDs != nil {
		u.SetDeviceIds(q.DeviceIDs)
	}
	return u.Save(ctx)
}

// Campaign returns one campaign with its firmware.
func (s *Service) Campaign(ctx context.Context, id uuid.UUID) (*ent.OTACampaign, error) {
	k, err := s.store.Client(ctx).OTACampaign.Query().Where(otacampaign.ID(id)).WithFirmware().Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrCampaignNotFound
	}
	return k, err
}

// move changes the status of a campaign that has one of the statuses from. It
// is one statement, so an offer being made either comes before it or sees it.
// Moving a campaign to the status it has is nothing.
func (s *Service) move(ctx context.Context, id uuid.UUID, to otacampaign.Status, change func(*ent.OTACampaignUpdate),
	from ...otacampaign.Status) (*ent.OTACampaign, error) {
	u := s.store.Client(ctx).OTACampaign.Update().Where(otacampaign.ID(id), otacampaign.StatusIn(from...)).SetStatus(to)
	if change != nil {
		change(u)
	}
	n, err := u.Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("firmware: campaign: %w", err)
	}
	k, err := s.Campaign(ctx, id)
	if err == nil && n == 0 && k.Status != to {
		return nil, ErrState
	}
	return k, err
}

// StartCampaign sets a draft running.
func (s *Service) StartCampaign(ctx context.Context, id uuid.UUID) (*ent.OTACampaign, error) {
	return s.move(ctx, id, otacampaign.StatusRunning, func(u *ent.OTACampaignUpdate) { u.SetStartedAt(s.now()) },
		otacampaign.StatusDraft)
}

// PauseCampaign stops new offers at once.
func (s *Service) PauseCampaign(ctx context.Context, id uuid.UUID) (*ent.OTACampaign, error) {
	return s.move(ctx, id, otacampaign.StatusPaused, nil, otacampaign.StatusRunning)
}

// ResumeCampaign sets a paused campaign running again. The time that its
// devices have to come for the upgrade starts anew. One that paused by itself
// does so again at the next failure unless its thresholds are changed first
// (UpdateCampaign).
func (s *Service) ResumeCampaign(ctx context.Context, id uuid.UUID) (out *ent.OTACampaign, err error) {
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		was, err := s.Campaign(ctx, id)
		if err != nil {
			return err
		}
		out, err = s.move(ctx, id, otacampaign.StatusRunning,
			func(u *ent.OTACampaignUpdate) { u.SetPauseReason("") }, otacampaign.StatusPaused)
		if err != nil || was.Status != otacampaign.StatusPaused {
			return err
		}
		return c.OTARecord.Update().Where(otarecord.CampaignID(id), otarecord.Open(true),
			otarecord.SourceEQ(otarecord.SourceCampaign)).SetRequestedAt(s.now()).Exec(ctx)
	})
	return out, err
}

// CampaignChange changes what can be changed of a campaign that has not ended.
type CampaignChange struct {
	Name                                    *string
	Percent, FailurePercent, FailureMinimum *int
}

// UpdateCampaign changes a campaign.
func (s *Service) UpdateCampaign(ctx context.Context, id uuid.UUID, q CampaignChange) (*ent.OTACampaign, error) {
	k, err := s.Campaign(ctx, id)
	if err != nil {
		return nil, err
	}
	if q.Name != nil && utf8.RuneCountInString(*q.Name) > maxName {
		return nil, invalid("name", Format, "too long")
	}
	if q.Percent != nil && k.Target != otacampaign.TargetPercent {
		return nil, invalid("percent", NotAllowed, "only of a campaign by percentage")
	}
	for _, v := range []struct {
		field     string
		value     *int
		low, high int
	}{{"percent", q.Percent, 0, 100}, {"failure_percent", q.FailurePercent, 0, 100},
		{"failure_minimum", q.FailureMinimum, 1, 1_000_000}} {
		if err := between(v.field, v.value, v.low, v.high); err != nil {
			return nil, err
		}
	}
	n, err := s.store.Client(ctx).OTACampaign.Update().
		Where(otacampaign.ID(id), otacampaign.StatusNEQ(otacampaign.StatusDone)).
		SetNillableName(q.Name).SetNillablePercent(q.Percent).SetNillableFailurePercent(q.FailurePercent).
		SetNillableFailureMinimum(q.FailureMinimum).Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("firmware: campaign: %w", err)
	}
	if n == 0 {
		return nil, ErrState
	}
	return s.Campaign(ctx, id)
}

// EndCampaign ends a campaign for good and cancels what of it is not yet on its
// way.
func (s *Service) EndCampaign(ctx context.Context, id uuid.UUID) (out *ent.OTACampaign, err error) {
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out, err = s.move(ctx, id, otacampaign.StatusDone,
			func(u *ent.OTACampaignUpdate) { u.SetFinishedAt(s.now()) },
			otacampaign.StatusDraft, otacampaign.StatusRunning, otacampaign.StatusPaused)
		if err != nil {
			return err
		}
		return c.OTARecord.Update().Where(otarecord.CampaignID(id), otarecord.StatusEQ(otarecord.StatusPending),
			otarecord.SourceEQ(otarecord.SourceCampaign)).
			SetStatus(otarecord.StatusCancelled).SetOpen(false).SetError(codeEnded).SetFinishedAt(s.now()).
			SetAwaitingRestart(false).Exec(ctx)
	})
	return out, err
}

// Progress is how a campaign is going.
type Progress struct {
	// ByStatus counts its records.
	ByStatus map[string]int
	// Failures counts, by code, the devices that are not upgraded and have had
	// an attempt fail.
	Failures map[string]int
	// Tried counts the devices of which a result is known, Failed those of them
	// that are not upgraded.
	Tried, Failed int
	// Insecure counts the devices that are offered nothing because their link
	// is not encrypted. They are neither tried nor failed.
	Insecure int
	// Unusable counts those for which there is no address to download from.
	Unusable int
}

// Progress counts the records of a campaign.
func (s *Service) Progress(ctx context.Context, id uuid.UUID) (Progress, error) {
	out := Progress{ByStatus: map[string]int{}, Failures: map[string]int{}}
	c := s.store.Client(ctx)
	var statuses []struct {
		Status string `json:"status"`
		Count  int    `json:"count"`
	}
	if err := c.OTARecord.Query().Where(otarecord.CampaignID(id)).GroupBy(otarecord.FieldStatus).
		Aggregate(ent.Count()).Scan(ctx, &statuses); err != nil {
		return out, fmt.Errorf("firmware: progress: %w", err)
	}
	for _, r := range statuses {
		out.ByStatus[r.Status] = r.Count
	}
	var codes []struct {
		Error string `json:"error"`
		Count int    `json:"count"`
	}
	if err := c.OTARecord.Query().Where(otarecord.CampaignID(id), otarecord.FailuresGT(0),
		otarecord.StatusNotIn(otarecord.StatusSucceeded, otarecord.StatusUnverified),
		otarecord.ErrorNotIn(codeInsecure, UnusableAddress)).GroupBy(otarecord.FieldError).
		Aggregate(ent.Count()).Scan(ctx, &codes); err != nil {
		return out, fmt.Errorf("firmware: progress: %w", err)
	}
	for _, r := range codes {
		out.Failures[r.Error] = r.Count
		out.Failed += r.Count
	}
	out.Tried = out.Failed + out.ByStatus[string(otarecord.StatusSucceeded)] +
		out.ByStatus[string(otarecord.StatusUnverified)]
	for code, n := range map[string]*int{codeInsecure: &out.Insecure, UnusableAddress: &out.Unusable} {
		var err error
		if *n, err = c.OTARecord.Query().Where(otarecord.CampaignID(id), otarecord.Error(code)).Count(ctx); err != nil {
			return out, fmt.Errorf("firmware: progress: %w", err)
		}
	}
	return out, nil
}

// autoPause pauses a campaign in which too many devices have failed.
func (s *Service) autoPause(ctx context.Context, id *uuid.UUID) {
	if id == nil {
		return
	}
	ctx, done := background(ctx)
	defer done()
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// Writing it first makes the counts of those who fail at once follow on
		// one another.
		n, err := c.OTACampaign.Update().Where(otacampaign.ID(*id), otacampaign.StatusEQ(otacampaign.StatusRunning)).
			SetUpdatedAt(s.now()).Save(ctx)
		if err != nil || n == 0 {
			return err
		}
		k, err := s.Campaign(ctx, *id)
		if err != nil {
			return err
		}
		p, err := s.Progress(ctx, *id)
		if err != nil {
			return err
		}
		if p.Tried < k.FailureMinimum || p.Failed*100 <= k.FailurePercent*p.Tried {
			return nil
		}
		s.o.Log.Warn("campaign paused by its failure rate", "campaign", id.String(), "tried", p.Tried, "failed", p.Failed)
		return c.OTACampaign.UpdateOneID(*id).SetStatus(otacampaign.StatusPaused).SetPauseReason(PauseFailureRate).Exec(ctx)
	})
	if err != nil {
		s.o.Log.Warn("could not look at the failure rate of a campaign", "campaign", id.String(), "error", err)
	}
}
