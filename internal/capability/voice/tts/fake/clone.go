package fake

import (
	"bytes"
	"context"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
)

// Account is a fake vendor account that clones voices. The providers that are
// configured with its name share it, so that a test can control it while the
// server runs. It is safe for concurrent use.
type Account struct {
	mu     sync.Mutex
	script CloneScript
	voices map[string]*fakeVoice
	used   map[string]int // trainings by speaker id
	calls  []string
}

// CloneScript is how the fake's cloning behaves.
type CloneScript struct {
	// Training is how long a voice takes.
	Training time.Duration
	// Fail ends every training with this failure code.
	Fail string
	// Away fails every call as if the vendor could not be reached.
	Away bool
	// Slots requires speaker ids bought beforehand.
	Slots bool
	// Keeps: the vendor offers no deletion.
	Keeps bool
	// Unusable are speaker ids that take no voice.
	Unusable map[string]bool
	// Trainings is how often a speaker id can be trained; zero means that the
	// vendor does not say.
	Trainings int
	// LosesAnswers: a recording is taken, and the answer is lost on the way.
	LosesAnswers bool
	// Overwrites: deleting a voice trains the speaker id over it, which uses a
	// training.
	Overwrites bool
	// Hold, if set, is waited for inside CreateClone before it answers.
	Hold <-chan struct{}
}

type fakeVoice struct {
	ready    time.Time
	failure  string
	language string
}

var accounts = struct {
	sync.Mutex
	m map[string]*Account
}{m: map[string]*Account{}}

// AccountNamed returns the account of a name, made on first use.
func AccountNamed(name string) *Account {
	accounts.Lock()
	defer accounts.Unlock()
	a := accounts.m[name]
	if a == nil {
		a = &Account{voices: map[string]*fakeVoice{}}
		accounts.m[name] = a
	}
	return a
}

// Set changes the behaviour.
func (a *Account) Set(s CloneScript) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.script = s
}

// Calls lists what has been asked, as "create id", "status id", "delete id".
func (a *Account) Calls() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.calls...)
}

// Voices lists the speaker ids the vendor holds a voice for.
func (a *Account) Voices() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for id := range a.voices {
		out = append(out, id)
	}
	return out
}

var errAway = &provider.Error{Kind: provider.KindUnavailable, Provider: "fake", Message: "away"}

// NeedsSlots implements tts.Cloner.
func (p *Provider) NeedsSlots() bool {
	p.account.mu.Lock()
	defer p.account.mu.Unlock()
	return p.account.script.Slots
}

// CloneLanguage implements tts.Cloner.
func (p *Provider) CloneLanguage(tag string) bool { return tag != "" }

// CreateClone implements tts.Cloner.
func (p *Provider) CreateClone(ctx context.Context, req tts.CloneRequest) (tts.CloneStatus, error) {
	a := p.account
	a.mu.Lock()
	a.calls = append(a.calls, "create "+req.Speaker)
	s := a.script
	a.mu.Unlock()
	if s.Hold != nil {
		select {
		case <-s.Hold:
		case <-ctx.Done():
			return tts.CloneStatus{}, provider.ContextError("fake", ctx.Err())
		}
	}
	if s.Away {
		return tts.CloneStatus{}, errAway
	}
	if s.Unusable[req.Speaker] {
		return tts.CloneStatus{}, tts.ErrSlotUnusable
	}
	if _, err := audio.ReadWAV(bytes.NewReader(req.WAV)); err != nil {
		return tts.CloneStatus{State: tts.CloneFailed, Failure: tts.CloneAudioUnusable, TrainingsLeft: -1}, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.used == nil {
		a.used = map[string]int{}
	}
	if s.Trainings > 0 && a.used[req.Speaker] >= s.Trainings {
		return tts.CloneStatus{}, tts.ErrSlotUnusable
	}
	a.used[req.Speaker]++
	a.voices[req.Speaker] = &fakeVoice{ready: time.Now().Add(s.Training), failure: s.Fail, language: req.Language}
	if s.LosesAnswers {
		return tts.CloneStatus{}, errAway
	}
	return tts.CloneStatus{State: tts.CloneTraining, TrainingsLeft: a.left(req.Speaker)}, nil
}

// left is called with a.mu held.
func (a *Account) left(speaker string) int {
	if a.script.Trainings == 0 {
		return -1
	}
	return max(a.script.Trainings-a.used[speaker], 0)
}

// CloneStatus implements tts.Cloner. A voice the account does not know is
// ready: a vendor keeps what it made across a restart of its clients.
func (p *Provider) CloneStatus(_ context.Context, speaker string) (tts.CloneStatus, error) {
	a := p.account
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, "status "+speaker)
	out := tts.CloneStatus{State: tts.CloneReady, TrainingsLeft: a.left(speaker)}
	switch v := a.voices[speaker]; {
	case a.script.Away:
		return tts.CloneStatus{}, errAway
	case a.script.Unusable[speaker]:
		return tts.CloneStatus{}, tts.ErrSlotUnusable
	case v == nil:
		out.Absent = true
	case time.Now().Before(v.ready):
		out.State = tts.CloneTraining
	case v.failure != "":
		out.State, out.Failure = tts.CloneFailed, v.failure
	}
	return out, nil
}

// DeleteClone implements tts.Cloner.
func (p *Provider) DeleteClone(_ context.Context, speaker string) error {
	a := p.account
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, "delete "+speaker)
	switch {
	case a.script.Away:
		return errAway
	case a.script.Keeps:
		return tts.ErrCloneKept
	}
	delete(a.voices, speaker)
	if a.script.Overwrites {
		if a.used == nil {
			a.used = map[string]int{}
		}
		a.used[speaker]++
		if a.script.LosesAnswers {
			return errAway
		}
	}
	return nil
}

var _ tts.Cloner = (*Provider)(nil)
