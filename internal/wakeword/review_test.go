package wakeword_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakemodel"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

// late is a blob store whose Put gives up and whose object appears afterwards.
type late struct {
	*objects
	puts     int
	stall    bool
	key      string
	contents []byte
}

func (l *late) Put(ctx context.Context, key string, r io.Reader, n int64, o blob.PutOptions) (blob.ObjectInfo, error) {
	l.puts++
	if !l.stall {
		return l.objects.Put(ctx, key, r, n, o)
	}
	l.key = key
	l.contents, _ = io.ReadAll(r)
	return blob.ObjectInfo{}, context.DeadlineExceeded
}

func (l *late) service(t *testing.T, w *world, o wakeword.Options) *wakeword.Service {
	sealer, err := crypto.NewSealer(bytes.Repeat([]byte{7}, 32))
	require.NoError(t, err)
	return wakeword.New(w.s, l, sealer, w.devices, nil, o)
}

func TestNoUploadAtTheLimit(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		o := options()
		o.MaxSamples = 1
		w := newWorld(t, s, o)
		p := w.grant(t)
		require.True(t, w.record(t, p))
		l := &late{objects: w.blob}
		saved, err := l.service(t, w, o).Record(w.ctx, p, pcm(), 16000)
		require.NoError(t, err)
		require.False(t, saved)
		require.Zero(t, l.puts)
	})
}

func TestAnUploadThatArrivesLateIsRemoved(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, options())
		p := w.grant(t)
		l := &late{objects: w.blob, stall: true}
		_, err := l.service(t, w, options()).Record(w.ctx, p, pcm(), 16000)
		require.Error(t, err)
		// The write completes after whatever was deleted.
		_, err = w.blob.Put(w.ctx, l.key, bytes.NewReader(l.contents), int64(len(l.contents)), blob.PutOptions{})
		require.NoError(t, err)
		rows := s.Client(w.ctx).BlobDeletion.Query().AllX(w.ctx)
		require.Len(t, rows, 1, "the removal is still on record")
		require.True(t, rows[0].UpdatedAt.After(time.Now().Add(5*time.Minute)), "due long after an upload may take")
		s.Client(w.ctx).BlobDeletion.UpdateOne(rows[0]).SetUpdatedAt(time.Now().Add(-time.Second)).ExecX(w.ctx)
		_, err = blobtrash.Sweep(tenancy.Bypass(t.Context(), tenancy.Background), s, w.blob)
		require.NoError(t, err)
		require.Zero(t, w.blob.count())
	})
}

func TestEarlierConsentTextIsNotExported(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, options())
		p := w.grant(t)
		require.True(t, w.record(t, p))
		id := s.Client(w.ctx).WakeSample.Query().OnlyIDX(w.ctx)
		o := options()
		o.ConsentVersion = "2028-01"
		sealer, err := crypto.NewSealer(bytes.Repeat([]byte{7}, 32))
		require.NoError(t, err)
		next := wakeword.New(s, w.blob, sealer, w.devices, nil, o)
		list := func() int {
			rows, err := next.Samples(w.ctx, w.product, [16]byte{}, 10)
			require.NoError(t, err)
			return len(rows)
		}
		require.Zero(t, list())
		lapsed := func(svc *wakeword.Service) wakeword.Lapse {
			l, err := svc.Lapsed(w.ctx, w.device)
			require.NoError(t, err)
			return l
		}
		require.Empty(t, lapsed(w.wakes))
		require.Equal(t, wakeword.TextChanged, lapsed(next))
		_, _, err = next.Export(w.ctx, id)
		require.ErrorIs(t, err, wakeword.ErrNoSample)
		counts, err := next.Collected(w.ctx, w.product)
		require.NoError(t, err)
		require.Equal(t, 1, counts.Recordings, "still kept")

		original := s.Client(w.ctx).WakeSample.GetX(w.ctx, id).ConsentID
		earlier := func() (int, bool) {
			n, covered, err := next.Earlier(w.ctx, w.device)
			require.NoError(t, err)
			return n, covered
		}
		agree := func(svc *wakeword.Service, version string, include bool) {
			_, err := svc.Grant(w.ctx, w.user, w.device, version, include, nothing)
			require.NoError(t, err)
		}
		n, covered := earlier()
		require.Equal(t, 1, n, "told before anybody agrees")
		require.False(t, covered)

		agree(next, "2028-01", false)
		require.Empty(t, lapsed(next))
		require.Zero(t, list(), "agreeing anew does not cover them")
		n, covered = earlier()
		require.Equal(t, 1, n)
		require.False(t, covered)

		agree(next, "2028-01", true)
		require.Equal(t, 1, list())
		_, _, err = next.Export(w.ctx, id)
		require.NoError(t, err)
		_, covered = earlier()
		require.True(t, covered)
		require.Equal(t, original, s.Client(w.ctx).WakeSample.GetX(w.ctx, id).ConsentID, "what it was made under stays")

		o.ConsentVersion = "2029-01"
		third := wakeword.New(s, w.blob, sealer, w.devices, nil, o)
		agree(third, "2029-01", false)
		rows, err := third.Samples(w.ctx, w.product, [16]byte{}, 10)
		require.NoError(t, err)
		require.Empty(t, rows, "covering holds only for the consent that asked for it")
	})
}

func TestProfileKeepsProductSettingsForAWhile(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		o := options()
		o.SettingsMaxAge = time.Hour
		w := newWorld(t, s, o)
		first, err := w.wakes.Profile(w.ctx, w.device)
		require.NoError(t, err)
		s.Client(w.ctx).VoiceProductSetting.Create().SetProductID(w.product).SetWakeSecondCheck(true).ExecX(w.ctx)
		again, err := w.wakes.Profile(w.ctx, w.device)
		require.NoError(t, err)
		require.Equal(t, first.SecondCheck, again.SecondCheck, "not read again")
		require.False(t, again.SecondCheck)
	})
}

func TestWithdrawingTakesTheModelBack(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, options())
		c := s.Client(w.ctx)
		word, err := w.wakes.AddWord(w.ctx, w.product, "Momo", "en-US")
		require.NoError(t, err)
		m, err := w.wakes.AddModel(w.ctx, word.ID, wakeword.NewModel{Version: "1", Engine: "multinet_assets", Chip: "esp32s3"})
		require.NoError(t, err)
		m, err = w.wakes.Upload(w.ctx, m.ID, []byte("pack"), nothing)
		require.NoError(t, err)
		released := wakemodel.StateReleased
		_, err = w.wakes.ChangeModel(w.ctx, m.ID, &released, nil)
		require.NoError(t, err)
		queue := func(subject uuid.UUID) {
			c.PendingCommand.Create().SetDeviceID(w.device).SetService(wakeword.AssetsTool).SetSubjectID(subject).
				SetExpiresAt(time.Now().Add(time.Hour)).ExecX(w.ctx)
		}
		queue(m.ID)
		queue(uuid.New())

		withdrawn := wakemodel.StateWithdrawn
		_, err = w.wakes.ChangeModel(w.ctx, m.ID, &withdrawn, nil)
		require.NoError(t, err)
		require.Equal(t, 1, c.PendingCommand.Query().Where(pendingcommand.StatusEQ(pendingcommand.StatusCancelled)).CountX(w.ctx))
		require.Equal(t, 1, c.PendingCommand.Query().Where(pendingcommand.StatusEQ(pendingcommand.StatusPending)).CountX(w.ctx))
		_, _, err = w.blob.Get(w.ctx, m.BlobKey)
		require.True(t, errors.Is(err, blob.ErrNotFound), "no link to it works: %v", err)
	})
}
