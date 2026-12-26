package voice

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	speakerfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

type family []speaker.Member

func (f family) Members(context.Context, core.DeviceRef) ([]speaker.Member, error) { return f, nil }

type lock speaker.Lock

func (l lock) Lock(context.Context, core.DeviceRef) (speaker.Lock, error) {
	return speaker.Lock(l), nil
}

type observer struct {
	mu    sync.Mutex
	delay time.Duration
	seen  []speaker.Observation
}

func (o *observer) Observe(_ context.Context, x speaker.Observation) {
	time.Sleep(o.delay)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.seen = append(o.seen, x)
}

var (
	mom = speaker.Member{ID: uuid.New(), Name: "Anna", Role: speaker.Adult, Model: speakerfake.Model, Vector: speaker.Vector{1, 0, 0}}
	mia = speaker.Member{ID: uuid.New(), Name: "Mia", Role: speaker.Child, Model: speakerfake.Model, Vector: speaker.Vector{0, 1, 0}}

	isMom    = speakerfake.Answer{Vector: speaker.Vector{1, 0, 0}}
	isMia    = speakerfake.Answer{Vector: speaker.Vector{0, 1, 0}}
	stranger = speakerfake.Answer{Vector: speaker.Vector{0, 0, 1}}
	tooSlow  = speakerfake.Answer{Vector: speaker.Vector{1, 0, 0}, Delay: 5 * time.Second}
)

// twice gives each answer to both comparisons of an utterance: the one while it
// is spoken and the one of all of it when the pause begins.
func twice(answers ...speakerfake.Answer) []speakerfake.Answer {
	var out []speakerfake.Answer
	for _, a := range answers {
		out = append(out, a, a)
	}
	return out
}

// converse has one turn for each reply.
func converse(t *testing.T, who []speakerfake.Answer, l speaker.Lock, replies []llmfake.Turn, turns int, prepare, check func(b *bench)) {
	synctest.Test(t, func(t *testing.T) {
		var says []asrfake.Script
		for range turns {
			says = append(says, asrfake.Say("Buy some toys"))
		}
		b := newBench(t, asrfake.New(says...), llmfake.New(replies...), nil)
		b.d.Embedder = speakerfake.New(who...)
		b.d.Members = family{mom, mia}
		b.d.Locks = lock(l)
		if prepare != nil {
			prepare(b)
		}
		b.connect()
		for range turns {
			b.open(core.ListenAuto)
			b.speak(1200 * ms)
			b.quiet(1200 * ms)
			time.Sleep(10 * time.Second)
		}
		b.close()
		check(b)
	})
}

func TestPersonalisation(t *testing.T) {
	obs := &observer{delay: 2 * time.Second}
	converse(t, twice(isMia, isMom, tooSlow), speaker.LockOff,
		[]llmfake.Turn{llmfake.Text("Hi!"), llmfake.Text("Hi!"), llmfake.Text("Hi!")}, 3,
		func(b *bench) { b.d.Observer = obs },
		func(b *bench) {
			r := b.llm.Requests()
			require.Contains(t, r[0].System, "Mia, a child of the family, is speaking")
			require.Contains(t, r[0].System, "Likes "+mia.ID.String()[:4])
			// All of what she said was compared as soon as she paused, so that
			// she is not taken for a child.
			require.Contains(t, r[1].System, "Anna, an adult of the family, is speaking")
			require.NotContains(t, r[1].System, "suitable for a young child")
			require.Equal(t, "[Mia] Buy some toys", r[1].Messages[0].Text)
			// The third voice takes long. The turn does not wait, and does not
			// take whoever it is for an adult.
			require.NotContains(t, r[2].System, "Anna")
			require.Contains(t, r[2].System, "most likely talking to a young child")
			require.Contains(t, r[2].System, "suitable for a young child")
			require.Equal(t, mia.ID, b.archive.entries[0].Member)
			require.Len(t, obs.seen, 3)
			require.Equal(t, mia.ID, obs.seen[0].MemberID)
			require.InDelta(t, 1, obs.seen[0].Score, 1e-6)
			require.Greater(t, obs.seen[0].Speech, time.Second)
		})
}

func TestAdultOnlyTools(t *testing.T) {
	for name, tt := range map[string]struct {
		who   speakerfake.Answer
		calls int
	}{
		"adult":       {isMom, 1},
		"child":       {isMia, 0},
		"stranger":    {stranger, 0},
		"in time":     {speakerfake.Answer{Vector: mom.Vector, Delay: time.Second}, 1},
		"not in time": {tooSlow, 0},
	} {
		t.Run(name, func(t *testing.T) {
			tools := &fakeTools{list: []Tool{tool("shop", true)}, call: func(context.Context, llm.ToolCall) (string, error) { return "bought", nil }}
			converse(t, []speakerfake.Answer{tt.who}, speaker.LockOff,
				[]llmfake.Turn{llmfake.Calls(llm.ToolCall{ID: "1", Name: "shop"}), llmfake.Text("All right.")}, 1,
				func(b *bench) { b.d.Tools = tools },
				func(b *bench) {
					require.EqualValues(t, tt.calls, tools.calls.Load())
					require.Contains(t, b.script(), "assistant: All right.")
				})
		})
	}
}

func TestLock(t *testing.T) {
	who := phraseWho.say("en-US")
	for name, tt := range map[string]struct {
		lock speaker.Lock
		who  speakerfake.Answer
		want string // that the toy says
		in   string // that the model is told
	}{
		"off, stranger":       {speaker.LockOff, stranger, "Hi!", "most likely talking to a young child"},
		"soft, member":        {speaker.LockSoft, isMia, "Hi!", "Mia"},
		"soft, stranger":      {speaker.LockSoft, stranger, "Hi!", "You do not know this voice"},
		"soft, unavailable":   {speaker.LockSoft, tooSlow, "Hi!", "You do not know this voice"},
		"strict, member":      {speaker.LockStrict, isMia, "Hi!", "Mia"},
		"strict, stranger":    {speaker.LockStrict, stranger, "", ""},
		"strict, unavailable": {speaker.LockStrict, tooSlow, who, ""},
	} {
		t.Run(name, func(t *testing.T) {
			converse(t, []speakerfake.Answer{tt.who}, tt.lock, []llmfake.Turn{llmfake.Text("Hi!")}, 1, nil, func(b *bench) {
				if tt.want == "" {
					require.Zero(t, b.count(isStart))
				} else {
					require.Contains(t, b.script(), "assistant: "+tt.want)
				}
				if tt.in == "" {
					require.Empty(t, b.llm.Requests())
				} else {
					require.Contains(t, b.llm.Requests()[0].System, tt.in)
				}
			})
		})
	}
	t.Run("nobody enrolled", func(t *testing.T) {
		converse(t, nil, speaker.LockStrict, []llmfake.Turn{llmfake.Text("Hi!")}, 1,
			func(b *bench) { b.d.Members = family{} },
			func(b *bench) { require.Contains(t, b.script(), "assistant: Hi!") })
	})
}

// changing is a family that can change under a running conversation.
type changing struct {
	mu       sync.Mutex
	members  family
	revision uint64
}

func (c *changing) Members(context.Context, core.DeviceRef) ([]speaker.Member, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.members, nil
}

func (c *changing) Revision(uuid.UUID) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.revision
}

func (c *changing) set(members family) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.members = members
	c.revision++
}

// A member who is deleted is not recognised from the next utterance on, long
// before the settings are read again of themselves.
func TestDeletedMemberIsForgottenAtOnce(t *testing.T) {
	members := &changing{members: family{mom, mia}}
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Hello"), asrfake.Say("Hello again"), asrfake.Say("Yes")),
			llmfake.New(llmfake.Text("Hi!"), llmfake.Text("Hi!"), llmfake.Text("Hi!")), nil)
		b.d.Embedder = speakerfake.New(isMom)
		b.d.Members = members
		b.d.Locks = lock(speaker.LockOff)
		b.d.Config.SettingsMaxAge = time.Hour
		b.connect()
		turn := func(length time.Duration) {
			b.open(core.ListenAuto)
			b.speak(length)
			b.quiet(1200 * ms)
			time.Sleep(5 * time.Second)
		}
		turn(1200 * ms)
		members.set(family{mia})
		turn(1200 * ms)
		turn(600 * ms) // too short: who spoke before is forgotten too
		b.close()
		r := b.llm.Requests()
		require.Len(t, r, 3)
		require.Contains(t, r[0].System, "Anna, an adult of the family")
		require.NotContains(t, r[1].System, "Anna")
		require.NotContains(t, r[2].System, "Anna")
	})
}

// A lock asks only whether this is one of the family: a voice between two
// members passes, without a name and as a child.
func TestLockWithAVoiceBetweenMembers(t *testing.T) {
	between := speakerfake.Answer{Vector: speaker.Vector{0.7, 0.7, 0}}
	for _, l := range []speaker.Lock{speaker.LockSoft, speaker.LockStrict} {
		converse(t, []speakerfake.Answer{between}, l, []llmfake.Turn{llmfake.Text("Hi!")}, 1, nil, func(b *bench) {
			r := b.llm.Requests()
			require.Len(t, r, 1, l)
			require.NotContains(t, r[0].System, "You do not know this voice")
			require.Contains(t, r[0].System, "most likely talking to a young child")
		})
	}
}

// With a soft lock a short word long after a member spoke is a guest's.
func TestSoftLockAndShortUtterances(t *testing.T) {
	for name, c := range map[string]struct {
		after time.Duration
		guest bool
	}{"at once": {3 * time.Second, false}, "much later": {20 * time.Second, true}} {
		t.Run(name, func(t *testing.T) {
			utterances(t, []speakerfake.Answer{isMia}, speaker.LockSoft, false,
				[]said{{1200 * ms, c.after}, {600 * ms, 3 * time.Second}},
				func(b *bench) {
					r := b.llm.Requests()
					require.Len(t, r, 2)
					require.Equal(t, c.guest, strings.Contains(r[1].System, "You do not know this voice"))
				})
		})
	}
}

// With a lock an answer is made ahead too: under a strict one only for a voice
// that passes, under a soft one a guest's for any other.
func TestAnswerAheadWithALock(t *testing.T) {
	for _, l := range []speaker.Lock{speaker.LockSoft, speaker.LockStrict} {
		for name, c := range map[string]struct {
			voice speakerfake.Answer
			used  float64
		}{"family": {isMom, 1}, "stranger": {stranger, 0}} {
			synctest.Test(t, func(t *testing.T) {
				b := quick(t, asrfake.New(asrfake.Say("Tell me about dogs")),
					llmfake.New(llmfake.Text("Dogs bark."), llmfake.Text("Dogs bark.")))
				b.d.Embedder = speakerfake.New(twice(c.voice)...)
				b.d.Members = family{mom, mia}
				b.d.Locks = lock(l)
				b.connect()
				b.open(core.ListenAuto)
				b.speak(1200 * ms)
				b.quiet(1500 * ms)
				time.Sleep(5 * time.Second)
				b.close()
				want := c.used
				if l == speaker.LockSoft {
					want = 1
				}
				require.Equal(t, want, b.speculations("used"), "%s %s", name, l)
				switch {
				case c.used == 1:
					require.Contains(t, b.llm.Requests()[0].System, "Anna", "%s %s", name, l)
				case l == speaker.LockStrict:
					require.Empty(t, b.llm.Requests(), "%s %s", name, l)
					require.NotContains(t, b.script(), "Dogs")
				default:
					r := b.llm.Requests()
					require.Len(t, r, 1, "%s %s", name, l)
					require.Contains(t, r[0].System, "You do not know this voice")
				}
			})
		}
	}
}

// One of the family starts and a stranger finishes: the answer made ahead for
// the first does not get past the lock.
func TestAnswerAheadIsNotKeptWhenAStrangerGoesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("Tell me about dogs")), llmfake.New(llmfake.Text("Dogs bark.")))
		b.d.Embedder = speakerfake.New(isMom, isMom, stranger)
		b.d.Members = family{mom, mia}
		b.d.Locks = lock(speaker.LockStrict)
		b.connect()
		b.open(core.ListenAuto)
		b.speak(1200 * ms)
		b.quiet(240 * ms)
		b.speak(900 * ms)
		b.quiet(1500 * ms)
		time.Sleep(5 * time.Second)
		b.close()
		require.Zero(t, b.speculations("used"))
		require.NotContains(t, b.script(), "Dogs")
	})
}
