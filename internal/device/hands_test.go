package device_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// What the holder of a device is doing to it while it changes hands does not
// outlast the change: the transition waits for it, then ends it.
func TestChangeOfHandsWaitsForTheHolder(t *testing.T) {
	// d is the user's: bound by them, or behind their gateway g.
	type scene struct {
		w          *world
		user       uuid.UUID
		d, g       uuid.UUID
		otherGated uuid.UUID
	}
	move := func(to func(sc scene) *uuid.UUID, address string) func(scene) error {
		return func(sc scene) error {
			_, err := sc.w.r.Move(sc.w.ctx, sc.d, to(sc), address, true)
			return err
		}
	}
	unbind := func(of func(sc scene) uuid.UUID) func(scene) error {
		return func(sc scene) error {
			_, err := sc.w.r.Unbind(sc.w.ctx, sc.user, of(sc))
			return err
		}
	}
	other := func(sc scene) *uuid.UUID { return &sc.otherGated }
	for name, c := range map[string]struct {
		behind bool
		change func(scene) error
	}{
		"moved in":     {false, move(other, "2")},
		"moved out":    {true, move(func(scene) *uuid.UUID { return nil }, "")},
		"moved across": {true, move(other, "2")},
		"unbound":      {false, unbind(func(sc scene) uuid.UUID { return sc.d })},
		"gateway unbound (and so the account deleted)": {true, unbind(func(sc scene) uuid.UUID { return sc.g })},
		"reset": {false, func(sc scene) error {
			_, err := sc.w.r.Reset(sc.w.ctx, sc.d, iam.System, true)
			return err
		}},
		"reset behind a gateway": {true, func(sc scene) error {
			_, err := sc.w.r.Reset(sc.w.ctx, sc.d, iam.System, true)
			return err
		}},
		"deleted": {false, func(sc scene) error {
			_, err := sc.w.r.Delete(sc.w.ctx, sc.d, iam.System, true)
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			storetest.Each(t, func(t *testing.T, s *store.Store) {
				w := newWorld(t, s, device.Options{})
				p := w.preregistered(t)
				sc := scene{w: w, user: w.user(t)}
				sc.g, sc.otherGated = w.enter(t, p, nil, ""), w.enter(t, p, nil, "")
				w.bindAs(t, sc.g, sc.user, devicebinding.RoleOwner)
				w.bindAs(t, sc.otherGated, w.user(t), devicebinding.RoleOwner)
				if c.behind {
					sc.d = w.enter(t, p, &sc.g, "1")
				} else {
					sc.d = w.enter(t, p, nil, "")
					w.bindAs(t, sc.d, sc.user, devicebinding.RoleOwner)
				}

				changed := make(chan error, 1)
				require.NoError(t, w.r.WhileBound(w.ctx, sc.user, sc.d, false, func(ctx context.Context) error {
					go func() { changed <- c.change(sc) }()
					time.Sleep(300 * time.Millisecond)
					select {
					case err := <-changed:
						t.Errorf("did not wait: %v", err)
						changed <- err
					default:
					}
					return s.Client(ctx).PendingCommand.Create().SetDeviceID(sc.d).SetKind(pendingcommand.KindPropertySet).
						SetArguments([]byte(`{"relay":true}`)).SetCreatedBy(device.AppActor + sc.user.String()).
						SetExpiresAt(time.Now().Add(time.Hour)).Exec(ctx)
				}))
				require.NoError(t, <-changed)
				require.False(t, s.Client(w.ctx).PendingCommand.Query().Where(pendingcommand.DeviceID(sc.d),
					pendingcommand.StatusEQ(pendingcommand.StatusPending)).ExistX(w.ctx))
			})
		})
	}
}
