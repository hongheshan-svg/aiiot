package enrolment

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

// Two voiceprints deleted at the same time leave no lock behind.
func TestConcurrentDeletionsTurnTheLockOff(t *testing.T) {
	st := storetest.NewPostgres(t)
	stuck := 0
	for range 40 {
		f := newFamily(t, st)
		a := f.enrol(t, "A", "adult", speaker.Vector{1, 0})
		b := f.enrol(t, "B", "adult", speaker.Vector{0, 1})
		require.NoError(t, f.s.SetLock(f.ctx, f.user, f.device.DeviceID, voiceprint.LockStrict))
		var wg sync.WaitGroup
		for _, id := range []uuid.UUID{a.ID, b.ID} {
			wg.Go(func() { require.NoError(t, f.s.Delete(f.ctx, f.user, id)) })
		}
		wg.Wait()
		l, err := f.s.Lock(f.ctx, f.device)
		require.NoError(t, err)
		if l != speaker.LockOff {
			stuck++
		}
	}
	require.Zero(t, stuck, "of 40: strict with no voiceprint left")
}

// A deletion answered while a re-enrolment runs stands.
func TestDeletionDuringAnEnrolmentStands(t *testing.T) {
	st := storetest.NewPostgres(t)
	survived := 0
	for i := range 80 {
		f := newFamily(t, st)
		m := f.enrol(t, "A", "adult", speaker.Vector{1, 0, 0, 0})
		rec := [][]byte{recording(), recording(), recording()}
		var wg sync.WaitGroup
		var enrolled, deleted time.Time
		wg.Go(func() {
			// The deletion wins when the enrolment began before it.
			if err := f.s.Enrol(f.ctx, f.user, m.ID, rec, time.Now()); err != nil {
				require.ErrorIs(t, err, voiceprint.ErrUnavailable)
			}
			enrolled = time.Now()
		})
		wg.Go(func() {
			time.Sleep(time.Duration(i%40) * 500 * time.Microsecond)
			require.NoError(t, f.s.Delete(f.ctx, f.user, m.ID))
			deleted = time.Now()
		})
		wg.Wait()
		n := st.Client(f.ctx).Voiceprint.Query().CountX(f.ctx)
		// The deletion answered after the enrolment had finished.
		if n > 0 && deleted.After(enrolled) {
			survived++
		}
	}
	require.Zero(t, survived, "voiceprints that survived a successful deletion")
}

type hung struct{ *fake.Embedder }

func (hung) Model(ctx context.Context) (speaker.Model, error) {
	<-ctx.Done()
	return speaker.Model{}, ctx.Err()
}

// Loading the family does not wait for a service that does not answer.
func TestHungServiceDoesNotDelayTheFamily(t *testing.T) {
	f := newFamily(t, storetest.New(t))
	f.enrol(t, "A", "adult", speaker.Vector{1, 0})
	f.s.Embedder = hung{fake.New()}
	start := time.Now()
	_, err := f.s.Members(f.ctx, f.device)
	require.NoError(t, err)
	require.Less(t, time.Since(start), time.Second)
}

func recording() []byte {
	n := 16000 * 3
	pcm := make([]int16, n)
	for i := range pcm {
		amp := 9000.0
		if (i/4000)%3 == 2 {
			amp = 20
		}
		pcm[i] = int16(amp * math.Sin(2*math.Pi*300*float64(i)/16000))
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+2*n))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(16000), uint32(32000), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(2*n))
	_ = binary.Write(&b, binary.LittleEndian, pcm)
	return b.Bytes()
}

// Where no app of the tenant has the feature, a conversation gets neither
// voiceprints nor a lock.
func TestFeatureOff(t *testing.T) {
	f := newFamily(t, storetest.New(t))
	f.enrol(t, "A", "adult", speaker.Vector{1, 0})
	require.NoError(t, f.s.SetLock(f.ctx, f.user, f.device.DeviceID, voiceprint.LockStrict))
	f.store.Client(f.ctx).Brand.Update().SetFeatures([]string{}).ExecX(f.ctx)
	members, err := f.s.Members(f.ctx, f.device)
	require.NoError(t, err)
	require.Empty(t, members)
	l, err := f.s.Lock(f.ctx, f.device)
	require.NoError(t, err)
	require.Equal(t, speaker.LockOff, l)
}

type deleting struct {
	*fake.Embedder
	do func()
}

func (d *deleting) Embed(ctx context.Context, a speaker.Audio) (speaker.Embedding, error) {
	if d.do != nil {
		d.do()
		d.do = nil
	}
	return d.Embedder.Embed(ctx, a)
}

// An enrolment overtaken by the deletion of the voiceprint asks to try again:
// the member is still there.
func TestEnrolmentOvertakenByADeletion(t *testing.T) {
	f := newFamily(t, storetest.New(t))
	m := f.enrol(t, "A", "adult", speaker.Vector{1, 0, 0, 0})
	f.s.Embedder = &deleting{Embedder: fake.New(fake.Answer{Vector: speaker.Vector{1, 0, 0, 0}}), do: func() {
		require.NoError(t, f.s.Delete(f.ctx, f.user, m.ID))
	}}
	err := f.s.Enrol(f.ctx, f.user, m.ID, [][]byte{recording(), recording(), recording()}, time.Now())
	require.ErrorIs(t, err, voiceprint.ErrUnavailable)
}
