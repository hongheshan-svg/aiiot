package httpserver

import (
	"context"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra"
)

// Announcement is the first step of a shutdown, as an app component that has
// to be the last one: /readyz fails from then on, and the rest of the node is
// stopped only after a time in which balancers notice.
type Announcement struct {
	inf  *infra.Infra
	wait time.Duration
}

// NewAnnouncement returns the component.
func NewAnnouncement(inf *infra.Infra, wait time.Duration) *Announcement {
	return &Announcement{inf: inf, wait: wait}
}

// Name implements app.Component.
func (a *Announcement) Name() string { return "announcement" }

// Start implements app.Component.
func (a *Announcement) Start(context.Context) error { return nil }

// Stop implements app.Component.
func (a *Announcement) Stop(ctx context.Context) error {
	a.inf.Leave()
	select {
	case <-time.After(a.wait):
	case <-ctx.Done():
	}
	return nil
}
