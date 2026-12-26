package speaker_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
)

func TestIdentify(t *testing.T) {
	mum := speaker.Member{ID: uuid.New(), Name: "Mum", Role: speaker.Adult, Model: fake.Model, Vector: speaker.Vector{1, 0}}
	kid := speaker.Member{ID: uuid.New(), Name: "Kid", Role: speaker.Child, Model: fake.Model, Vector: speaker.Vector{0, 1}}
	old := speaker.Member{ID: uuid.New(), Name: "Old", Role: speaker.Adult, Model: "other", Vector: speaker.Vector{1, 0}}
	family := []speaker.Member{mum, kid, old}
	e := fake.New(
		fake.Answer{Vector: speaker.Vector{0.9, 0.1}},
		fake.Answer{Vector: speaker.Vector{0.7, 0.7}},
		fake.Answer{Vector: speaker.Vector{0.1, 0.9}},
		fake.Answer{Err: errors.New("down")},
	)
	r := speaker.NewRecognizer(e, speaker.Options{})
	audio := speaker.Audio{PCM: make([]int16, 32000), SampleRate: 16000}
	require.Equal(t, 2*time.Second, audio.Duration())

	res, err := r.Identify(t.Context(), audio, 300*time.Millisecond, family)
	require.NoError(t, err)
	require.Equal(t, speaker.Unknown, res.Status, "too short and nobody before")
	require.Empty(t, e.Calls())

	res, err = r.Identify(t.Context(), audio, 2*time.Second, family)
	require.NoError(t, err)
	require.Equal(t, mum.ID, res.Member.ID)
	require.True(t, res.Adult())
	require.NotNil(t, res.Vector)

	res, err = r.Identify(t.Context(), audio, 300*time.Millisecond, family)
	require.NoError(t, err)
	require.Equal(t, mum.ID, res.Member.ID)
	require.True(t, res.Reused)
	require.False(t, res.Adult(), "a child may call out right after a parent")
	require.Nil(t, res.Vector)

	res, err = r.Identify(t.Context(), audio, 2*time.Second, family)
	require.NoError(t, err)
	require.Equal(t, speaker.Unknown, res.Status, "between two members")
	_, ok := r.Last()
	require.False(t, ok, "a stranger does not inherit the name")

	res, err = r.Identify(t.Context(), audio, 2*time.Second, family)
	require.NoError(t, err)
	require.Equal(t, kid.ID, res.Member.ID)
	require.False(t, res.Adult())

	res, err = r.Identify(t.Context(), audio, 2*time.Second, family)
	require.Error(t, err)
	require.Equal(t, speaker.Unavailable, res.Status)
}

func TestSimilarityAndSecrecy(t *testing.T) {
	require.InDelta(t, 1, speaker.Similarity(speaker.Vector{2, 0}, speaker.Vector{5, 0}), 1e-9)
	require.InDelta(t, -1, speaker.Similarity(speaker.Vector{1}, speaker.Vector{1, 0}), 1e-9)
	require.InDelta(t, -1, speaker.Similarity(speaker.Vector{0, 0}, speaker.Vector{1, 0}), 1e-9)
	require.Equal(t, "[voiceprint]", fmt.Sprintf("%v", speaker.Vector{0.25}))
}

func TestRegistry(t *testing.T) {
	e, err := speaker.Open(t.Context(), "fake", provider.Config{}, provider.Env{})
	require.NoError(t, err)
	m, err := e.Model(t.Context())
	require.NoError(t, err)
	require.Equal(t, fake.Model, m.Name)
}

// The thresholds come with the model, one for each purpose.
func TestPurposes(t *testing.T) {
	at := func(a, b float64) speaker.Vector { return speaker.Vector{float32(a), float32(b)} }
	mum := speaker.Member{ID: uuid.New(), Role: speaker.Adult, Model: "m", Vector: at(1, 0)}
	sister := speaker.Member{ID: uuid.New(), Role: speaker.Child, Model: "m", Vector: at(0.8, 0.6)}
	audio := speaker.Audio{PCM: make([]int16, 32000), SampleRate: 16000}
	limits := speaker.Thresholds{Accept: 0.4, Margin: 0.05, Adult: 0.5, Family: 0.4}
	identify := func(v speaker.Vector, family ...speaker.Member) speaker.Result {
		e := fake.New(fake.Answer{Vector: v})
		e.Use(speaker.Model{Name: "m", Thresholds: limits})
		res, err := speaker.NewRecognizer(e, speaker.Options{}).Identify(t.Context(), audio, 2*time.Second, family)
		require.NoError(t, err)
		return res
	}
	// 0.45 with the only member: named, one of the family, not surely an adult.
	res := identify(at(0.45, 0.893), mum)
	require.Equal(t, speaker.Identified, res.Status)
	require.True(t, res.Family)
	require.False(t, res.Adult())
	res = identify(at(0.55, 0.835), mum)
	require.True(t, res.Adult())
	// Between two members: nobody is named, and it is one of the family.
	res = identify(at(0.95, 0.312), mum, sister)
	require.Equal(t, speaker.Unknown, res.Status)
	require.True(t, res.Family)
	res = identify(at(0.3, -0.954), mum, sister)
	require.False(t, res.Family)

	known, ok := speaker.Known(speaker.KnownModel)
	require.True(t, ok)
	require.Equal(t, speaker.Thresholds{Accept: 0.4, Margin: 0.05, Adult: 0.5, Family: 0.4, Same: 0.4, Similar: 0.5}, known)
	_, ok = speaker.Known("another")
	require.False(t, ok)
}
