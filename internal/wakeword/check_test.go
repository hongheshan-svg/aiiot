package wakeword_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

const checkVersion, vendor = "check-1", "doubao"

func checkOptions() wakeword.Options {
	o := options()
	o.CheckConsentVersion, o.SettingsMaxAge = checkVersion, time.Hour
	return o
}

func (w *world) secondCheck(t *testing.T, on bool) {
	t.Helper()
	require.NoError(t, w.wakes.SetSettings(w.ctx, w.product,
		wakeword.ProductSettings{Sensitivity: wakeword.Medium, SecondCheck: on}, nothing))
}

func (w *world) agree(t *testing.T) {
	t.Helper()
	_, err := w.wakes.GrantCheck(w.ctx, w.user, w.device, checkVersion, vendor, vendor, nothing)
	require.NoError(t, err)
}

func (w *world) may(t *testing.T) bool {
	t.Helper()
	ok, err := w.wakes.MayCheck(w.ctx, w.device, vendor)
	require.NoError(t, err)
	return ok
}

func TestTheSecondCheckNeedsItsOwnConsent(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, checkOptions())
		_, err := w.wakes.GrantCheck(w.ctx, w.user, w.device, checkVersion, vendor, vendor, nothing)
		require.ErrorIs(t, err, wakeword.ErrUnavailable, "not offered while the product has the check off")
		w.secondCheck(t, true)
		require.False(t, w.may(t), "off by default")
		w.grant(t)
		require.False(t, w.may(t), "agreeing to recordings is not agreeing to the check")
		_, err = w.wakes.GrantCheck(w.ctx, w.user, w.device, "check-0", vendor, vendor, nothing)
		require.ErrorIs(t, err, wakeword.ErrOutdated)
		w.agree(t)
		require.True(t, w.may(t))
		c, err := w.wakes.CheckConsent(w.ctx, w.device, vendor)
		require.NoError(t, err)
		require.Equal(t, checkVersion, c.Version)
		require.False(t, c.GrantedAt.IsZero())
		counts, err := w.wakes.Collected(w.ctx, w.product)
		require.NoError(t, err)
		require.Equal(t, 1, counts.CheckConsentingDevices)

		// Neither the product's switch nor the owner's answer waits for a cache.
		_, err = w.wakes.Profile(w.ctx, w.device)
		require.NoError(t, err)
		w.secondCheck(t, false)
		require.False(t, w.may(t))
		w.secondCheck(t, true)
		require.NoError(t, w.wakes.RevokeCheck(w.ctx, w.user, w.device, nothing))
		require.False(t, w.may(t))
		require.NoError(t, w.wakes.RevokeCheck(w.ctx, w.user, w.device, nothing))

		// A new text asks again; without one nothing is offered or sent.
		w.agree(t)
		for _, v := range []string{"check-2", ""} {
			o := checkOptions()
			o.CheckConsentVersion = v
			next := wakeword.New(s, w.blob, nil, w.devices, nil, o)
			ok, err := next.MayCheck(w.ctx, w.device, vendor)
			require.NoError(t, err)
			require.False(t, ok, "version %q", v)
		}
	})
}

func TestChangeOfHandsEndsCheckConsent(t *testing.T) {
	for name, change := range map[string]func(w *world) error{
		"unbound": func(w *world) error { _, err := w.devices.Unbind(w.ctx, w.user, w.device); return err },
		"reset":   func(w *world) error { _, err := w.devices.Reset(w.ctx, w.device, iam.System, true); return err },
	} {
		t.Run(name, func(t *testing.T) {
			storetest.Each(t, func(t *testing.T, s *store.Store) {
				w := newWorld(t, s, checkOptions())
				w.secondCheck(t, true)
				w.agree(t)
				require.NoError(t, change(w))
				require.False(t, w.may(t))
			})
		})
	}
}

func TestAnotherProviderNeedsAgreeingAgain(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, checkOptions())
		w.secondCheck(t, true)
		w.agree(t)
		may := func(provider string) bool {
			ok, err := w.wakes.MayCheck(w.ctx, w.device, provider)
			require.NoError(t, err)
			return ok
		}
		require.True(t, may(vendor))
		require.False(t, may("another"))
		require.False(t, may(""))
		c, err := w.wakes.CheckConsent(w.ctx, w.device, "another")
		require.NoError(t, err)
		require.Nil(t, c)
		_, err = w.wakes.GrantCheck(w.ctx, w.user, w.device, checkVersion, "another", "another", nothing)
		require.NoError(t, err)
		require.True(t, may("another"))
		require.False(t, may(vendor))
		_, err = w.wakes.GrantCheck(w.ctx, w.user, w.device, checkVersion, "", "", nothing)
		require.ErrorIs(t, err, wakeword.ErrUnavailable, "nobody to name, nothing to agree to")
	})
}

// What was agreed to and no longer counts says why, until it is withdrawn.
func TestLapsedCheckConsent(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, checkOptions())
		w.secondCheck(t, true)
		lapsed := func(svc *wakeword.Service, provider string) wakeword.Lapse {
			l, err := svc.CheckLapsed(w.ctx, w.device, provider)
			require.NoError(t, err)
			return l
		}
		require.Empty(t, lapsed(w.wakes, vendor), "nothing was agreed to")
		w.agree(t)
		require.Empty(t, lapsed(w.wakes, vendor))
		require.Equal(t, wakeword.ProviderChanged, lapsed(w.wakes, "another"))
		require.Equal(t, wakeword.ProviderChanged, lapsed(w.wakes, ""))
		for _, version := range []string{"check-2", ""} {
			o := checkOptions()
			o.CheckConsentVersion = version
			next := wakeword.New(s, w.blob, nil, w.devices, nil, o)
			require.Equal(t, wakeword.TextChanged, lapsed(next, vendor))
			require.Equal(t, wakeword.TextChanged, lapsed(next, "another"), "a new text is read first")
		}

		_, err := w.wakes.GrantCheck(w.ctx, w.user, w.device, checkVersion, vendor, "another", nothing)
		require.ErrorIs(t, err, wakeword.ErrProviderChanged, "another than the one that was shown")
		c, err := w.wakes.CheckConsent(w.ctx, w.device, "another")
		require.NoError(t, err)
		require.Nil(t, c, "and nothing was recorded")
		require.Equal(t, wakeword.ProviderChanged, lapsed(w.wakes, "another"))

		require.NoError(t, w.wakes.RevokeCheck(w.ctx, w.user, w.device, nothing))
		require.Empty(t, lapsed(w.wakes, "another"))
	})
}

// disable does what disabling an account does to what concerns wake words.
func (w *world) disable(ctx context.Context) error {
	return w.s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := c.EndUser.UpdateOneID(w.user).SetStatus(enduser.StatusDisabled).Exec(ctx); err != nil {
			return err
		}
		_, err := w.devices.EndWakeConsentsOf(ctx, w.user)
		return err
	})
}

// trash removes what disabling has discarded, as the worker does.
func (w *world) trash(t *testing.T) {
	t.Helper()
	for _, r := range w.s.Client(w.ctx).BlobDeletion.Query().AllX(w.ctx) {
		require.NoError(t, w.blob.Delete(w.ctx, r.BlobKey))
		w.s.Client(w.ctx).BlobDeletion.DeleteOne(r).ExecX(w.ctx)
	}
}

func TestDisablingEndsBothConsentsAndDeletes(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, checkOptions())
		w.secondCheck(t, true)
		w.agree(t)
		p := w.grant(t)
		require.True(t, w.record(t, p))
		require.NoError(t, w.disable(w.ctx))
		require.Len(t, w.s.Client(w.ctx).BlobDeletion.Query().AllX(w.ctx), 1, "recorded for the trash worker")
		w.trash(t)
		w.nothingLeft(t)
		w.s.Client(w.ctx).EndUser.UpdateOneID(w.user).SetStatus(enduser.StatusActive).ExecX(w.ctx)
		require.False(t, w.may(t), "the parent must agree anew")
		require.False(t, w.record(t, p))
		c, err := w.wakes.Consent(w.ctx, w.device)
		require.NoError(t, err)
		require.Nil(t, c)
		w.nothingLeft(t)
	})
}

func TestDisablingDuringARecording(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, checkOptions())
		p := w.grant(t)
		w.blob.put = func() { require.NoError(t, w.disable(w.ctx)) }
		require.False(t, w.record(t, p))
		w.trash(t)
		w.nothingLeft(t)
	})
	t.Run("at the same time", func(t *testing.T) {
		storetest.Each(t, func(t *testing.T, s *store.Store) {
			w := newWorld(t, s, checkOptions())
			p := w.grant(t)
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() {
					for range 3 {
						_, err := w.wakes.Record(w.ctx, p, pcm(), 16000)
						require.NoError(t, err)
					}
				})
			}
			wg.Go(func() { require.NoError(t, w.disable(w.ctx)) })
			wg.Wait()
			w.trash(t)
			w.nothingLeft(t)
		})
	})
}
