package voice

import (
	"context"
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
	converse(t, []speakerfake.Answer{isMia, isMom, tooSlow}, speaker.LockOff,
		[]llmfake.Turn{llmfake.Text("Hi!"), llmfake.Text("Hi!"), llmfake.Text("Hi!")}, 3,
		func(b *bench) { b.d.Observer = obs },
		func(b *bench) {
			r := b.llm.Requests()
			require.Contains(t, r[0].System, "Mia, a child of the family, is speaking")
			require.Contains(t, r[0].System, "Likes "+mia.ID.String()[:4])
			// Her voice was compared before she had finished.
			require.Contains(t, r[1].System, "Anna began to speak, but")
			require.Contains(t, r[1].System, "suitable for a young child")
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
