package downlink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
)

// CommandTimeout is how long a device may take to answer a queued command.
const CommandTimeout = 30 * time.Second

// abandonedAfter is when a command that was claimed and has no outcome belongs
// to a node that has died. It leaves ample time for one that has not.
const abandonedAfter = 10 * CommandTimeout

// ReasonLost is the error of a command whose connection or node was lost between
// the claim and the reply.
const ReasonLost = "the connection was lost before the device answered; it may or may not have carried the command out, and the command is not sent again"

// Command is a request that may wait for its device.
type Command struct {
	// Message is a core.ServiceCall or a core.PropertySet without ID and Sub. For
	// a device behind a gateway, queue it for that device.
	Message core.Message
	// TTL is how long the command may wait to be sent.
	TTL time.Duration
	// CreatedBy says who asked, as free text.
	CreatedBy string
	// Subject names what the command delivers, so that whoever takes that back
	// can cancel the command while it waits; zero for most.
	Subject uuid.UUID
}

// Queue stores a command for a device and returns its id. If the device has a
// session, it is delivered right away, after those that already wait; otherwise
// when the device connects. The outcome is in the PendingCommand row. An error
// means that nothing was stored. Do not call it inside a transaction: the
// session could not see the command yet.
func (c *Client) Queue(ctx context.Context, device uuid.UUID, cmd Command) (uuid.UUID, error) {
	if c.store == nil {
		return uuid.Nil, errors.New("downlink: a client without a store cannot queue")
	}
	id, err := Enqueue(ctx, c.store, device, cmd)
	if err != nil {
		return uuid.Nil, err
	}
	// The session, if there is one, looks into the database itself, which keeps
	// the order and leaves a single way of delivery. If it cannot be told, the
	// command waits for the next connection.
	_, _ = c.do(ctx, device, OpPending, nil, defaultSendTimeout)
	return id, nil
}

// Enqueue is Queue for a process without a message bus, such as an operator
// command: it only stores the command. Nobody is told, so the node that holds
// the device finds it by itself (gateway.command_check_interval) or at the next
// connection.
func Enqueue(ctx context.Context, s *store.Store, device uuid.UUID, cmd Command) (uuid.UUID, error) {
	if cmd.TTL <= 0 {
		return uuid.Nil, errors.New("downlink: a queued command needs a time to live")
	}
	if core.SubOf(cmd.Message) != "" {
		return uuid.Nil, errors.New("downlink: queue a command for the device itself, not for its gateway with a Sub")
	}
	id := store.NewID()
	create := s.Client(ctx).PendingCommand.Create().SetID(id).SetDeviceID(device).
		SetExpiresAt(time.Now().Add(cmd.TTL)).SetCreatedBy(cmd.CreatedBy).SetNillableSubjectID(subject(cmd.Subject))
	switch m := cmd.Message.(type) {
	case core.ServiceCall:
		if m.Service == "" {
			return uuid.Nil, errors.New("downlink: a service call needs a service")
		}
		create.SetKind(pendingcommand.KindService).SetService(m.Service)
		if len(m.Arguments) > 0 {
			create.SetArguments(m.Arguments)
		}
	case core.PropertySet:
		if len(m.Values) == 0 {
			return uuid.Nil, errors.New("downlink: a property set needs values")
		}
		values, err := json.Marshal(m.Values)
		if err != nil {
			return uuid.Nil, fmt.Errorf("downlink: queue: %w", err)
		}
		create.SetKind(pendingcommand.KindPropertySet).SetArguments(values)
	default:
		return uuid.Nil, fmt.Errorf("%w: %T cannot be queued", core.ErrUnsupported, cmd.Message)
	}
	if err := create.Exec(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("downlink: queue: %w", err)
	}
	return id, nil
}

// SweepCommands marks waiting commands that have expired, and fails those that
// were claimed by a node that died before it could record the outcome. It returns
// how many it changed. What they were to set is not desired any more. It is for a periodic job: ctx is bound to a tenant, or a
// bypass to sweep all of them. Sessions never deliver an expired command, whether
// it has been swept or not.
func SweepCommands(ctx context.Context, s *store.Store) (int, error) {
	now := time.Now()
	expiring := pendingcommand.And(pendingcommand.StatusEQ(pendingcommand.StatusPending), pendingcommand.ExpiresAtLTE(now))
	lost := pendingcommand.And(pendingcommand.StatusEQ(pendingcommand.StatusDelivered),
		pendingcommand.DeliveredAtLTE(now.Add(-abandonedAfter)))
	ending, err := s.Client(ctx).PendingCommand.Query().
		Where(pendingcommand.KindEQ(pendingcommand.KindPropertySet), pendingcommand.Or(expiring, lost)).All(ctx)
	if err != nil {
		return 0, fmt.Errorf("downlink: sweep commands: %w", err)
	}
	for _, cmd := range ending {
		if err := Withdraw(ctx, s, cmd); err != nil {
			return 0, fmt.Errorf("downlink: sweep commands: %w", err)
		}
	}
	expired, err := s.Client(ctx).PendingCommand.Update().
		Where(expiring).
		SetStatus(pendingcommand.StatusExpired).SetFinishedAt(now).Save(ctx)
	if err != nil {
		return 0, fmt.Errorf("downlink: sweep commands: %w", err)
	}
	abandoned, err := s.Client(ctx).PendingCommand.Update().
		Where(lost).
		SetStatus(pendingcommand.StatusFailed).SetErrorCode(core.CodeConnectionLost).SetError(ReasonLost).SetFinishedAt(now).Save(ctx)
	if err != nil {
		return expired, fmt.Errorf("downlink: sweep commands: %w", err)
	}
	return expired + abandoned, nil
}

func subject(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}
