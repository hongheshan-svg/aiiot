package firmware

import (
	"context"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
)

// Due says, for many devices of the tenant of ctx at once, for which of them a
// decision could come out to do something. It only reads: whoever is due is
// decided about as usual. It is for those who hold many idle connections.
func (s *Service) Due(ctx context.Context, devices []uuid.UUID) (func(uuid.UUID) bool, error) {
	all := func(uuid.UUID) bool { return true }
	none := func(uuid.UUID) bool { return false }
	if !s.serves() {
		return none, nil
	}
	if s.loud {
		return all, nil
	}
	c := s.store.Client(ctx)
	running, err := c.OTACampaign.Query().Where(otacampaign.StatusEQ(otacampaign.StatusRunning)).Exist(ctx)
	if err != nil || running {
		return all, err
	}
	var rows []struct {
		DeviceID uuid.UUID `json:"device_id"`
	}
	if err := c.OTARecord.Query().Where(otarecord.DeviceIDIn(devices...),
		otarecord.Or(otarecord.Open(true), otarecord.Error(codeNoReturn))).
		Select(otarecord.FieldDeviceID).Scan(ctx, &rows); err != nil {
		return none, err
	}
	open := make(map[uuid.UUID]bool, len(rows))
	for _, r := range rows {
		open[r.DeviceID] = true
	}
	return func(id uuid.UUID) bool { return open[id] }, nil
}
