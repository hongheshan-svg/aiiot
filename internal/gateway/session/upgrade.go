package session

// Firmware upgrades of connected devices. What a device is to get is decided in
// package firmware; here is only when to tell it.

import (
	"context"
	"errors"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

func (s *session) upgrades() (firmware.Support, bool) {
	u, ok := s.adapter.(protocol.Upgrader)
	if !ok || s.r.upgrades == nil {
		return firmware.Support{}, false
	}
	return u.Upgrades(), true
}

// controllable reports whether the link allows control, as permit does, but
// without counting a refusal: nothing has been tried yet.
func (s *session) controllable(ctx context.Context) (bool, error) {
	if s.conn.Encrypted() {
		return true, nil
	}
	return s.r.store.Client(ctx).Product.Query().
		Where(product.ID(s.peer.Product.ID), product.AllowPlaintextControl(true)).Exist(ctx)
}

// upgrade tells the device about its upgrade if now is the moment. A device
// that is told what to install gets it at once; one that asks when it starts is
// told to restart, but never while it is in a conversation unless that is
// ending. resend: the device has connected anew.
func (s *session) upgrade(resend, ending bool) {
	sup, ok := s.upgrades()
	if !ok || s.protocol() == nil || !sup.Push && (!sup.Restart || s.conversing.Load() && !ending) {
		return
	}
	if p, can := s.protocol().(protocol.UpgradeSession); can && !p.TakesUpgrades() {
		return
	}
	device := s.peer.Device.DeviceID
	err := s.stored(func(ctx context.Context) error {
		secure, err := s.controllable(ctx)
		if err != nil {
			return err
		}
		if !sup.Push {
			if !secure {
				s.log.Debug("not told to restart for an upgrade: the link is not encrypted")
				return nil
			}
			restart, err := s.r.upgrades.Restart(ctx, device)
			if err != nil || !restart {
				return err
			}
			s.log.Info("telling the device to restart for a firmware upgrade")
			return s.Send(core.FirmwareCheck{})
		}
		offers, err := s.r.upgrades.Offers(ctx, device, resend, secure)
		if err != nil {
			return err
		}
		for _, o := range offers {
			s.log.Info("offering a firmware upgrade", "version", o.Version, "component", o.Component)
			if err := s.Send(core.FirmwareUpgrade{Version: o.Version, Component: o.Component, URL: o.URL(""),
				Size: o.Size, SHA256: o.SHA256, Force: o.Force}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, transport.ErrClosed) {
		s.log.Warn("could not tell the device about a firmware upgrade", "error", err)
	}
}

// observe takes note of what a message from the device says about upgrades.
func (s *session) observe(m core.Message) {
	switch m := m.(type) {
	case core.MediaOpen, core.WakeWord:
		s.conversing.Store(true)
	case core.OTAStatus:
		if s.r.upgrades == nil {
			return
		}
		if err := s.stored(func(ctx context.Context) error {
			return s.r.upgrades.Report(ctx, s.peer.Device.DeviceID, m)
		}); err != nil {
			s.log.Warn("could not record the progress of an upgrade", "error", err)
		}
	}
}
