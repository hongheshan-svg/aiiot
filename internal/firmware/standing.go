package firmware

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entfirmware "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
)

// Why nothing is offered to a device. A link or an address that is not enough is
// Insecure or UnusableAddress, as on a record.
const (
	BlockedDisabled      = "disabled"
	BlockedInactive      = "not_active"
	BlockedBehindGateway = "behind_gateway"
	// The protocol of its product cannot upgrade it.
	BlockedUnsupported = "unsupported"
	// What it runs cannot be read, so nothing is known to be newer.
	BlockedNoVersion = "no_version"
	// The version has failed or was cancelled for it, and is not sent again
	// until somebody starts it.
	BlockedGivenUp        = "given_up"
	BlockedCampaignPaused = "campaign_paused"
	BlockedOutsideWindow  = "outside_window"
)

// unfit says why a device is given nothing, whatever there is to give.
func unfit(d *ent.Device) string {
	switch {
	case d.Status == entdevice.StatusDisabled:
		return BlockedDisabled
	case d.Status != entdevice.StatusActive:
		return BlockedInactive
	case d.ParentID != nil:
		return BlockedBehindGateway
	}
	return ""
}

// Standing is what an operator is told about the firmware of a device.
type Standing struct {
	// Available is, for each component that can have a newer release or is
	// getting one, that release; the main firmware first.
	Available []*ent.Firmware
	// Blocked is why nothing is offered, "" if nothing stands in the way.
	Blocked string
}

// Standing reads how a device stands, by the rules of a check-in.
func (s *Service) Standing(ctx context.Context, deviceID uuid.UUID) (Standing, error) {
	var out Standing
	c := s.store.Client(ctx)
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).WithProduct().Only(ctx)
	if ent.IsNotFound(err) {
		return out, ErrUnknownDevice
	}
	if err != nil {
		return out, fmt.Errorf("firmware: standing: %w", err)
	}
	var sup Support
	supported := false
	if s.o.Support != nil {
		sup, supported = s.o.Support(d.Edges.Product.Protocol)
	}
	if !supported {
		out.Blocked = BlockedUnsupported
		return out, nil
	}
	components := []string{""}
	for name := range d.ComponentVersions {
		components = append(components, name)
	}
	slices.Sort(components)
	var reasons []string // of the records, the main firmware first
	for _, component := range components {
		f, reason, err := s.standing(ctx, c, d, component)
		if err != nil {
			return out, fmt.Errorf("firmware: standing: %w", err)
		}
		if f != nil {
			out.Available = append(out.Available, f)
		}
		if reason != "" {
			reasons = append(reasons, reason)
		}
	}
	out.Blocked = unfit(d)
	if _, readable := parseVersion(d.FirmwareVersion); out.Blocked == "" && !readable {
		out.Blocked = BlockedNoVersion
	}
	if out.Blocked == "" {
		out.Blocked, err = s.linkBlocked(ctx, c, d, sup)
		if err != nil {
			return out, fmt.Errorf("firmware: standing: %w", err)
		}
	}
	if out.Blocked == "" && len(reasons) > 0 {
		out.Blocked = reasons[0]
	}
	return out, nil
}

// linkBlocked is the barrier of a device as far as it is known without it
// calling: what its connection is, and what its last call was refused for.
func (s *Service) linkBlocked(ctx context.Context, c *ent.Client, d *ent.Device, sup Support) (string, error) {
	// Connected, the link is known; away, only a record says.
	if d.Online {
		reason := s.restartBarrier(d, d.LinkEncrypted)
		if sup.Push {
			reason = barrier(d, d.LinkEncrypted, s.o.PublicURL)
		}
		if reason != "" {
			return reason, nil
		}
	} else if sup.Push && !d.Edges.Product.AllowPlaintextControl {
		if reason := barrier(d, true, s.o.PublicURL); reason != "" {
			return reason, nil
		}
	}
	if d.Edges.Product.AllowPlaintextControl {
		return "", nil
	}
	r, err := openRecord(ctx, c, d.ID, "")
	if err != nil || r == nil || !waiting(r.Error) || r.Error == codeInsecure && d.Online && d.LinkEncrypted {
		return "", err
	}
	return r.Error, nil
}

// standing is the release that one component has or can have, and why the
// records keep it from being offered.
func (s *Service) standing(ctx context.Context, c *ent.Client, d *ent.Device, component string) (*ent.Firmware, string, error) {
	version := running(d, component)
	r, err := openRecord(ctx, c, d.ID, component)
	if err != nil {
		return nil, "", err
	}
	if r != nil && r.Edges.Firmware.Status == entfirmware.StatusReleased {
		f := r.Edges.Firmware
		if !dormant(r) {
			if r.Source != otarecord.SourceCampaign || r.Status != otarecord.StatusPending {
				return f, "", nil
			}
			t, err := c.Tenant.Get(ctx, d.TenantID)
			if err != nil || inWindow(r.Edges.Campaign, t.Timezone, s.o.Now()) {
				return f, "", err
			}
			return f, BlockedOutsideWindow, nil
		}
		// Another campaign may have something while this one rests.
		ch, err := s.fromCampaigns(ctx, c, d, component, d.BoardType, version, false)
		if err != nil || ch != nil {
			if ch != nil {
				f = ch.firmware
			}
			return f, "", err
		}
		return f, BlockedCampaignPaused, nil
	}
	f, err := available(ctx, c, d, component, d.BoardType, version)
	if err != nil || f == nil {
		return nil, "", err
	}
	old, err := recordOf(ctx, c, d.ID, f.ID)
	if err != nil {
		return nil, "", err
	}
	if old != nil && !old.Open && !(old.Status == otarecord.StatusCancelled && revivable(old.Error)) {
		return f, BlockedGivenUp, nil
	}
	return f, "", nil
}
