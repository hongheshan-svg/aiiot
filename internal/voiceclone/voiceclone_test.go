package voiceclone_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	voicecap "github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/blob/localblob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
	"github.com/hongheshan-svg/aiiot/internal/voiceclone"
	"github.com/hongheshan-svg/aiiot/internal/voicelib"
)

// recording is speech-like: bursts of a tone with silence between them.
func recording(t *testing.T, length time.Duration) []byte {
	t.Helper()
	const rate = 16000
	pcm := make([]int16, int(length.Seconds()*rate))
	for i := range pcm {
		if i/(rate/2)%3 != 2 {
			pcm[i] = int16(8000 * math.Sin(float64(i)*0.2))
		}
	}
	var b strings.Builder
	require.NoError(t, audio.WriteWAV(&b, &audio.WAV{SampleRate: rate, Channels: 1, Samples: pcm}))
	return []byte(b.String())
}

type world struct {
	t       *testing.T
	store   *store.Store
	ctx     context.Context // bound to the tenant
	objects blob.Store
	held    *held
	trash   blobtrash.Bin
	library voicelib.Library
	account *ttsfake.Account
	cred    *ent.ProviderCredential
	offset  time.Duration
	mu      sync.Mutex
	// failFillers is how many syntheses of fillers fail.
	failFillers int
}

// flaky fails to say fillers as often as the world wants.
type flaky struct {
	core.CloneVendor
	w *world
}

func (f flaky) Sample(ctx context.Context, speaker, language, text string) ([]byte, error) {
	f.w.mu.Lock()
	fail := f.w.failFillers > 0 && !strings.Contains(text, "synthetic") && !strings.Contains(text, "合成")
	if fail {
		f.w.failFillers--
	}
	f.w.mu.Unlock()
	if fail {
		return nil, errors.New("no filler today")
	}
	return f.CloneVendor.Sample(ctx, speaker, language, text)
}

func (w *world) opener() core.CloneOpener {
	open := voicecap.CloneOpener(provider.Env{})
	return func(ctx context.Context, name string, settings []byte, secret string) (core.CloneVendor, error) {
		v, err := open(ctx, name, settings, secret)
		if v == nil || err != nil {
			return v, err
		}
		return flaky{v, w}, nil
	}
}

// vendor is the cloner of a set-up, as the console opens it.
func (w *world) vendor(r *ent.ProviderCredential) core.CloneVendor {
	raw, err := json.Marshal(r.Config)
	require.NoError(w.t, err)
	v, err := w.opener()(w.t.Context(), r.Provider, raw, "")
	require.NoError(w.t, err)
	return v
}

func newWorld(t *testing.T, s *store.Store, slots ...string) *world {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	dir := t.TempDir()
	objects, err := blob.Open(t.Context(), config.Blob{Driver: config.BlobLocal},
		blob.Env{DataDir: dir, PublicURL: "http://127.0.0.1", SigningKey: key})
	require.NoError(t, err)
	h := &held{Store: objects, keys: map[string]bool{}}
	w := &world{t: t, store: s, ctx: storetest.Tenant(t, s), objects: h, held: h}
	w.trash = blobtrash.Bin{Store: s, Blob: h}
	w.library = voicelib.Library{Store: s, Trash: w.trash}
	name := uuid.NewString()
	w.account = ttsfake.AccountNamed(name)
	w.account.Set(ttsfake.CloneScript{Slots: len(slots) > 0})
	w.cred = s.Client(w.ctx).ProviderCredential.Create().SetKind(providercredential.KindTts).SetProvider("fake").
		SetName("fake").SetConfig(map[string]any{"clone_account": name, "per_char_ms": 1}).SaveX(w.ctx)
	if len(slots) > 0 {
		tenant, _ := tenancy.Tenant(w.ctx)
		require.NoError(t, voiceclone.SetSlots(w.ctx, s, tenant, w.cred.ID, slots))
	}
	return w
}

// node is one server process.
func (w *world) node() *voiceclone.Service {
	sealer, err := crypto.NewSealer(make([]byte, crypto.KeySize))
	require.NoError(w.t, err)
	s, err := voiceclone.New(w.trash, func(r *ent.ProviderCredential) (string, error) {
		return credential.OpenFor(sealer, serviceconf.Owner(r), r.ID, r.Secret)
	}, w.opener(), voiceclone.Options{
		Quarantine: time.Second, Now: func() time.Time {
			w.mu.Lock()
			defer w.mu.Unlock()
			return time.Now().Add(w.offset)
		}})
	require.NoError(w.t, err)
	return s
}

func (w *world) pass(d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.offset += d
}

func (w *world) user() uuid.UUID {
	return w.store.Client(w.ctx).EndUser.Create().SetPhone(uuid.NewString()).SaveX(w.ctx).ID
}

func (w *world) create(s *voiceclone.Service, user uuid.UUID) (*ent.Voice, error) {
	return s.Create(w.ctx, user, voiceclone.Request{Name: "mum", Language: "zh-CN", WAV: recording(w.t, 12*time.Second), Limit: 2})
}

func (w *world) voice(id uuid.UUID) *ent.Voice {
	return w.store.Client(w.ctx).Voice.Query().Where(voice.ID(id)).OnlyX(w.ctx)
}

func (w *world) files() []string { return w.held.list() }

// held knows which objects there are.
type held struct {
	blob.Store
	mu   sync.Mutex
	keys map[string]bool
}

func (h *held) Put(ctx context.Context, key string, r io.Reader, size int64, o blob.PutOptions) (blob.ObjectInfo, error) {
	info, err := h.Store.Put(ctx, key, r, size, o)
	if err == nil {
		h.mu.Lock()
		h.keys[key] = true
		h.mu.Unlock()
	}
	return info, err
}

func (h *held) Delete(ctx context.Context, key string) error {
	err := h.Store.Delete(ctx, key)
	if err == nil {
		h.mu.Lock()
		delete(h.keys, key)
		h.mu.Unlock()
	}
	return err
}

func (h *held) list() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Collect(maps.Keys(h.keys))
}

func (w *world) calls(verb string) (n int) {
	for _, c := range w.account.Calls() {
		if strings.HasPrefix(c, verb+" ") {
			n++
		}
	}
	return n
}

func (w *world) slots() voiceclone.SlotCounts {
	_, n, err := voiceclone.Slots(w.ctx, w.store, w.cred.ID)
	require.NoError(w.t, err)
	return n
}

func TestParallelClaimsOfSlots(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, "S_a", "S_b")
		nodes := []*voiceclone.Service{w.node(), w.node()}
		var mu sync.Mutex
		var made []string
		var refused int
		var wg sync.WaitGroup
		for i := range 8 {
			user := w.user()
			wg.Go(func() {
				v, err := w.create(nodes[i%2], user)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case errors.Is(err, voiceclone.ErrUnavailable):
					refused++
				case err != nil:
					t.Error(err)
				default:
					made = append(made, v.ProviderVoiceID)
				}
			})
		}
		wg.Wait()
		require.ElementsMatch(t, []string{"S_a", "S_b"}, made)
		require.Equal(t, 6, refused)
		require.Equal(t, voiceclone.SlotCounts{Total: 2, Used: 2}, w.slots())
		require.Len(t, w.files(), 2, "the refused recordings are gone")
	})
}

func TestParallelCallsKeepTheLimit(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		n, user := w.node(), w.user()
		var wg sync.WaitGroup
		var mu sync.Mutex
		made := 0
		for range 8 {
			wg.Go(func() {
				_, err := w.create(n, user)
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					made++
				} else if !errors.Is(err, voiceclone.ErrLimit) {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		require.Equal(t, 2, made)
	})
}

func TestARepeatedRequestMakesOneVoice(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	n, user := w.node(), w.user()
	r := voiceclone.Request{Name: "mum", Language: "en-US", WAV: recording(t, 12*time.Second), Limit: 3, Key: "key-1"}
	a, err := n.Create(w.ctx, user, r)
	require.NoError(t, err)
	b, err := w.node().Create(w.ctx, user, r)
	require.NoError(t, err)
	require.Equal(t, a.ID, b.ID)
	require.Len(t, w.files(), 1)
}

func TestRestartInTheMiddle(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, "S_a")
		hold := make(chan struct{})
		w.account.Set(ttsfake.CloneScript{Slots: true, Hold: hold})
		v, err := w.create(w.node(), w.user())
		require.NoError(t, err)

		// A node dies while the vendor has the call.
		dying, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); _ = w.node().Run(dying) }()
		require.Eventually(t, func() bool { return w.calls("create") == 1 }, 5*time.Second, 5*time.Millisecond)
		require.NoError(t, w.node().Run(t.Context()), "the lease keeps others off")
		require.Equal(t, 1, w.calls("create"))
		cancel()
		<-done

		w.account.Set(ttsfake.CloneScript{Slots: true})
		w.pass(3 * time.Minute)
		require.NoError(t, w.node().Run(t.Context()))
		require.Equal(t, voice.StatusTraining, w.voice(v.ID).Status)
		w.pass(time.Minute)
		require.NoError(t, w.node().Run(t.Context()))

		got := w.voice(v.ID)
		require.Equal(t, voice.StatusReady, got.Status)
		require.Empty(t, got.RecordingKey)
		require.Equal(t, []string{"S_a"}, w.account.Voices(), "one voice of one request")
		requireSpoken(t, w)
	})
}

func TestDeletedWhileTraining(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, "S_a")
		hold := make(chan struct{})
		w.account.Set(ttsfake.CloneScript{Slots: true, Hold: hold})
		user := w.user()
		n := w.node()
		v, err := w.create(n, user)
		require.NoError(t, err)
		done := make(chan error)
		go func() { done <- w.node().Run(context.Background()) }()
		require.Eventually(t, func() bool { return w.calls("create") == 1 }, 5*time.Second, 5*time.Millisecond)

		require.NoError(t, w.library.Delete(w.ctx, user, v.ID))
		require.Empty(t, w.files(), "nothing of the person stays")
		n.Release(w.ctx, v.ID)
		require.Zero(t, w.calls("delete"), "the vendor is still being told about it")
		_, err = w.create(n, w.user())
		require.ErrorIs(t, err, voiceclone.ErrUnavailable)

		close(hold)
		require.NoError(t, <-done)
		require.Zero(t, w.store.Client(w.ctx).Voice.Query().CountX(w.ctx))
		w.pass(3 * time.Minute)
		require.NoError(t, n.Run(t.Context()))
		require.Empty(t, w.account.Voices())
		w.pass(time.Minute)
		require.Equal(t, voiceclone.SlotCounts{Total: 1, Free: 1}, w.slots())
		require.Empty(t, w.files())
	})
}

func TestVendorAwayAtDeletion(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, "S_a")
		n, user := w.node(), w.user()
		v, err := w.create(n, user)
		require.NoError(t, err)
		require.NoError(t, n.Run(t.Context()))
		w.pass(time.Minute)
		require.NoError(t, n.Run(t.Context()))
		require.Equal(t, voice.StatusReady, w.voice(v.ID).Status)

		w.account.Set(ttsfake.CloneScript{Slots: true, Away: true})
		require.NoError(t, w.library.Delete(w.ctx, user, v.ID))
		require.Empty(t, w.files())
		require.Error(t, n.Run(t.Context()))
		require.Equal(t, 1, w.slots().Used, "not given out before the vendor has let go")
		_, err = w.create(n, w.user())
		require.ErrorIs(t, err, voiceclone.ErrUnavailable)

		w.account.Set(ttsfake.CloneScript{Slots: true})
		w.pass(2 * time.Hour)
		require.NoError(t, n.Run(t.Context()))
		require.Empty(t, w.account.Voices())
		w.pass(time.Minute)
		_, err = w.create(n, w.user())
		require.NoError(t, err)
	})
}

func TestFailuresFreeTheSlotAndTheLimit(t *testing.T) {
	w := newWorld(t, storetest.New(t), "S_a", "S_b")
	n, user := w.node(), w.user()

	// A slot that takes no voice is passed over.
	w.account.Set(ttsfake.CloneScript{Slots: true, Unusable: map[string]bool{"S_a": true}})
	v, err := w.create(n, user)
	require.NoError(t, err)
	require.NoError(t, n.Run(t.Context()))
	require.Equal(t, "S_b", w.voice(v.ID).ProviderVoiceID)
	require.Equal(t, 1, w.slots().Spent)

	// The vendor never answers: a day later the voice has failed.
	w.account.Set(ttsfake.CloneScript{Slots: true, Away: true})
	w.pass(25 * time.Hour)
	require.Error(t, n.Run(t.Context()), "the slot cannot be released yet")
	got := w.voice(v.ID)
	require.Equal(t, voice.StatusFailed, got.Status)
	require.Equal(t, "timeout", got.FailureCode)
	require.Empty(t, w.files())

	// The vendor cannot learn the recording. (Another world: the clock of the
	// first one is a day ahead of what is made now.)
	w = newWorld(t, storetest.New(t), "S_a")
	n, user = w.node(), w.user()
	w.account.Set(ttsfake.CloneScript{Slots: true, Fail: "audio_unusable"})
	v, err = w.create(n, user)
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, n.Run(t.Context()))
		w.pass(time.Minute)
	}
	require.Equal(t, "audio_unusable", w.voice(v.ID).FailureCode)
}

func TestCheck(t *testing.T) {
	require.NoError(t, voiceclone.Check(recording(t, 10*time.Second)))
	require.ErrorIs(t, voiceclone.Check(recording(t, 9*time.Second)), voiceclone.ErrTooShort)
	require.ErrorIs(t, voiceclone.Check(recording(t, 61*time.Second)), voiceclone.ErrTooLong)
	require.ErrorIs(t, voiceclone.Check([]byte("not audio")), voiceclone.ErrFormat)
	noise := func(amplitude int) []byte {
		pcm := make([]int16, 16000*12)
		seed := uint32(1)
		for i := range pcm {
			seed = seed*1103515245 + 12345
			pcm[i] = int16(int(seed>>16)%(2*amplitude+1) - amplitude)
		}
		var b strings.Builder
		require.NoError(t, audio.WriteWAV(&b, &audio.WAV{SampleRate: 16000, Channels: 1, Samples: pcm}))
		return []byte(b.String())
	}
	require.ErrorIs(t, voiceclone.Check(noise(3000)), voiceclone.ErrTooNoisy)
	require.ErrorIs(t, voiceclone.Check(noise(1)), voiceclone.ErrTooNoisy, "silence")
}
