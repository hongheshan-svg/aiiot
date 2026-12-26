package push

import (
	"context"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
)

// Counts say what became of the pushes of an alarm, in people, never who.
type Counts struct {
	Sent    int `json:"sent"`
	Failed  int `json:"failed"`
	Waiting int `json:"waiting"`
}

// Status counts the deliveries of alarms. An alarm without any is not in the
// result.
func Status(ctx context.Context, s *store.Store, alarms []uuid.UUID) (map[uuid.UUID]Counts, error) {
	rows, err := s.Client(ctx).PushDelivery.Query().Where(pushdelivery.AlarmIDIn(alarms...)).All(ctx)
	if err != nil {
		return nil, err
	}
	// The best that came of it, by alarm and person.
	const (
		none = iota
		failed
		waiting
		sent
	)
	type person struct{ alarm, user uuid.UUID }
	best := map[person]int{}
	for _, r := range rows {
		state := none
		switch {
		case r.SentAt != nil:
			state = sent
		case r.Status == pushdelivery.StatusPending:
			state = waiting
		case r.Status == pushdelivery.StatusFailed:
			state = failed
		}
		k := person{r.AlarmID, r.UserID}
		best[k] = max(best[k], state)
	}
	out := map[uuid.UUID]Counts{}
	for k, state := range best {
		c := out[k.alarm]
		switch state {
		case sent:
			c.Sent++
		case waiting:
			c.Waiting++
		case failed:
			c.Failed++
		}
		out[k.alarm] = c
	}
	return out, nil
}
