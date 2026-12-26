package dtu

// Firmware upgrades of DTUs with firmware of their own, specified in
// docs/protocol-dtu.md. A transparent DTU does none of this: it does not say
// "upgrade" in its opening, so it is sent nothing but Modbus.

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// Like the keep-alive, both lines start with 0xFF, which is no unit address.
var (
	upgradePrefix = []byte{0xFF, 'U', 'G', ' '}
	reportPrefix  = []byte{0xFF, 'O', 'T', ' '}
)

const (
	// maxReport bounds a report of a DTU, its newline included.
	maxReport     = 256
	maxComponents = 4
)

var _ protocol.Upgrader = (*adapter)(nil)

// Upgrades implements protocol.Upgrader.
func (a *adapter) Upgrades() firmware.Support {
	return firmware.Support{Push: true, Kinds: []string{firmware.KindESP, firmware.KindBinary}}
}

func (h hello) validFirmware() bool {
	ok := func(s string, max int) bool { return len(s) <= max && printable(s) }
	if h.Upgrade < 0 || h.Upgrade > 1 || !ok(h.Firmware, 32) || !ok(h.Board, 64) || len(h.Components) > maxComponents {
		return false
	}
	for name, version := range h.Components {
		if name == "" || !ok(name, 32) || !ok(version, 32) {
			return false
		}
	}
	return true
}

// TakesUpgrades implements protocol.UpgradeSession.
func (s *session) TakesUpgrades() bool { return s.upgradable }

// sendUpgrade writes the line between two requests: every request is one frame,
// as this is.
func (s *session) sendUpgrade(u core.FirmwareUpgrade) error {
	if !s.upgradable {
		return core.ErrUnsupported
	}
	body, err := json.Marshal(u)
	if err != nil {
		return err
	}
	line := append(append(append([]byte(nil), upgradePrefix...), body...), '\n')
	return s.c.Send(transport.Frame{Lane: transport.Control, Data: line})
}

// interjection recognises the reports of an upgrade, beside the keep-alive.
func (s *session) interjection(ctx context.Context) func([]byte) (int, bool) {
	return func(b []byte) (int, bool) {
		n := min(len(b), len(reportPrefix))
		if !s.upgradable || !bytes.Equal(b[:n], reportPrefix[:n]) || n < 2 {
			return interjection(b)
		}
		if n < len(reportPrefix) {
			return 0, true
		}
		end := bytes.IndexByte(b[:min(len(b), maxReport)], '\n')
		if end < 0 {
			if len(b) < maxReport {
				return 0, true
			}
			return 1, false // too long for a report
		}
		var report core.OTAStatus
		// The client may ask about the same bytes again before dropping them.
		if line := string(b[:end]); line != s.lastReport && json.Unmarshal(b[len(reportPrefix):end], &report) == nil {
			s.lastReport = line
			select {
			case s.msgs <- report:
			case <-ctx.Done():
			}
		}
		return end + 1, false
	}
}
