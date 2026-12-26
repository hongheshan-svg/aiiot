package wakeword

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakestat"
)

// Counts is what became of wake-ups.
type Counts struct {
	Wakes           int64
	FollowedSpeech  int64
	FollowedSilence int64
	// What the second check said; none of it stops a wake-up.
	CheckAccepted, CheckRejected, CheckFailed int64
}

// Add adds o.
func (c *Counts) Add(o Counts) {
	c.Wakes += o.Wakes
	c.FollowedSpeech += o.FollowedSpeech
	c.FollowedSilence += o.FollowedSilence
	c.CheckAccepted += o.CheckAccepted
	c.CheckRejected += o.CheckRejected
	c.CheckFailed += o.CheckFailed
}

// Count adds to the counts of the day, product and versions of a profile.
func (s *Service) Count(ctx context.Context, p Profile, n Counts) error {
	c := s.store.Client(ctx)
	// Update first, create if there is nothing yet, and if somebody else was
	// faster update after all.
	for range 2 {
		rows, err := c.WakeStat.Update().Where(wakestat.ProductID(p.ProductID), wakestat.Day(p.Day),
			wakestat.ModelVersion(p.ModelVersion), wakestat.FirmwareVersion(p.Firmware), wakestat.Sensitivity(p.Sensitivity)).
			AddWakes(n.Wakes).AddFollowedSpeech(n.FollowedSpeech).AddFollowedSilence(n.FollowedSilence).
			AddCheckAccepted(n.CheckAccepted).AddCheckRejected(n.CheckRejected).AddCheckFailed(n.CheckFailed).Save(ctx)
		if err != nil || rows > 0 {
			return err
		}
		err = c.WakeStat.Create().SetProductID(p.ProductID).SetDay(p.Day).SetModelVersion(p.ModelVersion).
			SetFirmwareVersion(p.Firmware).SetSensitivity(p.Sensitivity).
			SetWakes(n.Wakes).SetFollowedSpeech(n.FollowedSpeech).SetFollowedSilence(n.FollowedSilence).
			SetCheckAccepted(n.CheckAccepted).SetCheckRejected(n.CheckRejected).SetCheckFailed(n.CheckFailed).Exec(ctx)
		if !store.IsDuplicate(err) {
			return err
		}
	}
	return errors.New("wakeword: the counts keep changing")
}

// Statistics returns the rows of a product for the days from to to, both
// included, by day and then by version.
func (s *Service) Statistics(ctx context.Context, productID uuid.UUID, from, to string) ([]*ent.WakeStat, error) {
	c := s.store.Client(ctx)
	if err := voiceProduct(ctx, c, productID); err != nil {
		return nil, err
	}
	rows, err := c.WakeStat.Query().Where(wakestat.ProductID(productID), wakestat.DayGTE(from), wakestat.DayLTE(to)).
		Order(wakestat.ByDay(), wakestat.ByModelVersion(), wakestat.ByFirmwareVersion(), wakestat.BySensitivity()).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("wakeword: statistics: %w", err)
	}
	return rows, nil
}
