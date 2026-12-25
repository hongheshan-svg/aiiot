// Package fake is the capability "probe" for end-to-end tests: it writes what
// the devices behind a gateway report to the log, where the test reads it. It
// is only linked into the demo build.
package fake

import (
	"context"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

// Name of the capability.
const Name = "probe"

func init() {
	capability.Register(Name, func(capability.Env) (capability.Capability, error) { return probe{}, nil })
}

type probe struct{}

func (probe) Name() string { return Name }

func (probe) Attach(_ context.Context, s capability.Session) (capability.Handler, error) {
	return handler{s, s.Log()}, nil
}

type handler struct {
	s   capability.Session
	log *slog.Logger
}

func (h handler) Handle(_ context.Context, m core.Message) {
	// Only test data passes through here: the values are logged as they are.
	switch m := m.(type) {
	case core.PropertyReport:
		ref, ok := h.s.Sub(m.Sub)
		h.log.Info("probe report", "sub", m.Sub, "known", ok, "sub_key", ref.DeviceKey, "values", m.Values, "quality", m.Quality)
	case core.Presence:
		h.log.Info("probe presence", "sub", m.Sub, "online", m.Online)
	}
}

func (handler) Close() {}
