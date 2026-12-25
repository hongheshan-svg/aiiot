package session

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
)

// maxCommandError bounds the recorded error text, in bytes.
const maxCommandError = 1024

// flush starts to deliver the commands that wait for the device and those behind
// it, or makes a running delivery look again. Only the goroutine of run calls it.
func (s *session) flush() {
	select {
	case s.queued <- struct{}{}:
	default: // a look that has not begun yet will find them
	}
	if !s.flushing.CompareAndSwap(false, true) {
		return
	}
	s.flushes.Go(func() {
		defer func() {
			if v := recover(); v != nil {
				s.panicked(v)
			}
		}()
		for {
			select {
			case <-s.queued:
				s.deliverCommands()
				continue
			default:
			}
			s.flushing.Store(false)
			// A flush between the last look and the store has left it to us.
			if len(s.queued) == 0 || !s.flushing.CompareAndSwap(false, true) {
				return
			}
		}
	})
}

// deliverCommands works through the waiting commands, oldest first, one at a
// time, until the session ends. Commands added meanwhile come with a new flush.
func (s *session) deliverCommands() {
	ids, err := s.waitingCommands()
	for _, id := range ids {
		if s.ctx.Err() != nil {
			return
		}
		if err = s.deliverCommand(id); err != nil {
			break // the database is in trouble: the rest waits for the next flush
		}
	}
	if err != nil && s.ctx.Err() == nil {
		s.log.Warn("could not deliver the waiting commands", "error", err)
	}
}

// waitingCommands returns the commands that wait for the connected device and
// those behind it, oldest first: ids grow with time. Neither a join nor an order
// is left to the database, because either makes SQLite read all commands of the
// tenant, for every device that connects. (It still does for a gateway, whose
// query names several devices; PostgreSQL uses the index on device and status.)
func (s *session) waitingCommands() ([]uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(s.ctx, storeTimeout)
	defer cancel()
	self := s.peer.Device.DeviceID
	devices, err := s.r.store.Client(ctx).Device.Query().
		Where(entdevice.ParentID(self), entdevice.StatusNEQ(entdevice.StatusDisabled)).IDs(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := s.r.store.Client(ctx).PendingCommand.Query().Where(
		pendingcommand.DeviceIDIn(append(devices, self)...), pendingcommand.StatusEQ(pendingcommand.StatusPending),
	).IDs(ctx)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return ids, err
}

// waitingCommand reads a command with its device, or returns nil if it no longer
// waits.
func (s *session) waitingCommand(id uuid.UUID) (*ent.PendingCommand, error) {
	ctx, cancel := context.WithTimeout(s.ctx, storeTimeout)
	defer cancel()
	cmd, err := s.r.store.Client(ctx).PendingCommand.Query().
		Where(pendingcommand.ID(id), pendingcommand.StatusEQ(pendingcommand.StatusPending)).
		WithDevice(func(q *ent.DeviceQuery) {
			q.Select(entdevice.FieldID, entdevice.FieldParentID, entdevice.FieldAddress, entdevice.FieldCredentialEpoch)
		}).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return cmd, err
}

func (s *session) deliverCommand(id uuid.UUID) error {
	cmd, err := s.waitingCommand(id)
	if err != nil || cmd == nil {
		return err
	}
	if !cmd.ExpiresAt.After(time.Now()) {
		return s.stored(func(ctx context.Context) error {
			if err := downlink.Withdraw(ctx, s.r.store, cmd); err != nil {
				return err
			}
			return s.r.store.Client(ctx).PendingCommand.Update().
				Where(pendingcommand.ID(cmd.ID), pendingcommand.StatusEQ(pendingcommand.StatusPending)).
				SetStatus(pendingcommand.StatusExpired).SetFinishedAt(time.Now()).Exec(ctx)
		})
	}
	// A delivery counts as one of the calls that the device handles at once.
	select {
	case s.calls <- struct{}{}:
		defer func() { <-s.calls }()
	case <-s.ctx.Done():
		return nil
	}
	claimed, err := s.claimCommand(cmd)
	if err != nil || !claimed {
		return err
	}
	resp := downlink.Response{Code: downlink.CodeFailed}
	if m, err := commandMessage(cmd); err == nil {
		again := false
		if resp, again = s.attempt(m, downlink.CommandTimeout); again {
			if back, err := s.putBack(cmd); back || err != nil {
				return err
			}
		}
	} else { // it must not stand in the way of the others
		s.log.Warn("malformed command", "command", cmd.ID.String(), "error", err)
	}
	err = s.stored(func(ctx context.Context) error {
		if resp.Reply == nil || resp.Reply.Error != nil {
			// First, so that nobody finds the command failed and its values still
			// desired. If this node dies in between, the sweep does it again.
			if err := downlink.Withdraw(ctx, s.r.store, cmd); err != nil {
				return err
			}
		}
		return s.finishCommand(ctx, cmd.ID, resp)
	})
	if err == nil && cmd.Kind == pendingcommand.KindPropertySet {
		s.flushes.Go(func() { s.settle(cmd.DeviceID) })
	}
	return err
}

// putBack has a claimed command of which nothing was sent wait again: for the
// next look at the waiting commands, or the next connection. It is false if the
// device has been reset for another owner meanwhile, who must not get it.
func (s *session) putBack(cmd *ent.PendingCommand) (bool, error) {
	n := 0
	err := s.stored(func(ctx context.Context) (err error) {
		n, err = s.r.store.Client(ctx).PendingCommand.Update().Where(
			pendingcommand.ID(cmd.ID), pendingcommand.StatusEQ(pendingcommand.StatusDelivered),
			pendingcommand.HasDeviceWith(entdevice.CredentialEpoch(cmd.Edges.Device.CredentialEpoch)),
		).SetStatus(pendingcommand.StatusPending).ClearDeliveredAt().Save(ctx)
		return err
	})
	return n == 1, err
}

// settleDelay leaves the value that a device reports after a change time to be
// stored.
const settleDelay = 2 * time.Second

// settle clears the desired values of a device that it has confirmed. They are
// not shown any more, but would be again once the device changes by itself.
func (s *session) settle(device uuid.UUID) {
	select {
	case <-time.After(settleDelay):
	case <-s.ctx.Done():
	}
	if err := s.stored(func(ctx context.Context) error { return downlink.Settle(ctx, s.r.store, device) }); err != nil {
		s.log.Warn("could not clear confirmed values", "error", err)
	}
}

// commandMessage is the command as it goes to the device.
func commandMessage(cmd *ent.PendingCommand) (core.Message, error) {
	sub := cmd.Edges.Device.Address // empty for the connected device
	if cmd.Kind == pendingcommand.KindPropertySet {
		set := core.PropertySet{Sub: sub}
		if err := json.Unmarshal(cmd.Arguments, &set.Values); err != nil {
			return nil, fmt.Errorf("values: %w", err)
		}
		return set, nil
	}
	return core.ServiceCall{Sub: sub, Service: cmd.Service, Arguments: cmd.Arguments}, nil
}

// claimCommand takes the command for this session, and is false if it is gone or
// no longer ours to deliver. A session that has been replaced claims nothing: its
// connection may be dead, and the command would be lost with it.
func (s *session) claimCommand(cmd *ent.PendingCommand) (bool, error) {
	d := cmd.Edges.Device
	place := []predicate.Device{entdevice.ID(d.ID), entdevice.Address(d.Address)}
	if d.ParentID == nil {
		place = append(place, entdevice.ConnectionID(s.ID()))
	} else {
		place = append(place, entdevice.ParentID(s.peer.Device.DeviceID),
			entdevice.HasParentWith(entdevice.ConnectionID(s.ID())))
	}
	n := 0
	now := time.Now()
	err := s.stored(func(ctx context.Context) (err error) {
		n, err = s.r.store.Client(ctx).PendingCommand.Update().Where(
			pendingcommand.ID(cmd.ID), pendingcommand.StatusEQ(pendingcommand.StatusPending),
			pendingcommand.ExpiresAtGT(now), pendingcommand.HasDeviceWith(place...),
		).SetStatus(pendingcommand.StatusDelivered).SetDeliveredAt(now).Save(ctx)
		return err
	})
	return n == 1, err
}

// finishCommand records the outcome of a claimed command.
func (s *session) finishCommand(ctx context.Context, id uuid.UUID, r downlink.Response) error {
	update := func() *ent.PendingCommandUpdate {
		return s.r.store.Client(ctx).PendingCommand.Update().
			Where(pendingcommand.ID(id), pendingcommand.StatusEQ(pendingcommand.StatusDelivered)).
			SetFinishedAt(time.Now())
	}
	if e := replyError(r); r.Code == downlink.CodeLinkNotEncrypted || e != nil && e.Code == core.CodeLinkNotEncrypted {
		// Nothing was sent, so the command was not delivered.
		text := core.CodeLinkNotEncrypted
		if e != nil {
			text += ": " + e.Message
		}
		return update().ClearDeliveredAt().SetStatus(pendingcommand.StatusFailed).
			SetErrorCode(core.CodeLinkNotEncrypted).SetError(text).Exec(ctx)
	}
	if r.Reply == nil {
		code, text := commandFailure(r.Code)
		return update().SetStatus(pendingcommand.StatusFailed).SetErrorCode(code).SetError(text).Exec(ctx)
	}
	status, code, text := pendingcommand.StatusSucceeded, "", ""
	if e := r.Reply.Error; e != nil {
		status, text = pendingcommand.StatusFailed, e.Message
		// A code that is not one is only kept in the text.
		if errorCodeRE.MatchString(e.Code) {
			code = e.Code
		}
		if e.Code != "" {
			text = e.Code + ": " + text
		}
	}
	u := update().SetStatus(status).SetErrorCode(code).SetError(recordable(text))
	if len(r.Reply.Result) > 0 {
		u.SetResult(r.Reply.Result)
	}
	err := u.Exec(ctx)
	if err == nil || len(r.Reply.Result) == 0 {
		return err
	}
	// PostgreSQL refuses some valid JSON, such as an escaped NUL.
	return update().SetStatus(status).SetErrorCode(code).SetError("the result of the device could not be stored").Exec(ctx)
}

// errorCodeRE is the form of an error code that is recorded as one.
var errorCodeRE = regexp.MustCompile(`^[a-z][a-z0-9_.]{0,63}$`)

func replyError(r downlink.Response) *core.ServiceError {
	if r.Reply == nil {
		return nil
	}
	return r.Reply.Error
}

// commandFailure is what is recorded of a command without a reply.
func commandFailure(c downlink.Code) (code, text string) {
	switch c {
	case downlink.CodeUnsupported:
		return core.CodeUnsupported, "the device cannot take this command"
	case downlink.CodeLost:
		return core.CodeConnectionLost, downlink.ReasonLost
	case downlink.CodeTimeout:
		return core.CodeNoReply, "the device did not answer in time; it may or may not have carried the command out"
	}
	return core.CodePlatformError, "the platform failed to run the command"
}

// recordable makes a text from a device fit for both databases.
func recordable(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	if len(s) > maxCommandError {
		s = strings.ToValidUTF8(s[:maxCommandError], "")
	}
	return s
}
