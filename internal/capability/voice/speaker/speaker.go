// Package speaker recognises who is talking. An Embedder, a self-hosted
// service, turns audio into a vector; everything else happens here: comparing
// it with the family's enrolled members and deciding how sure that is.
//
// The package does not know the voice pipeline or a device session. The API
// uses the same Embedder on recordings from the phone, and the pipeline on what
// a toy hears.
package speaker

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Vector is a voiceprint. It is biometric data: never log it.
type Vector []float32

// String hides the content from logs.
func (Vector) String() string { return "[voiceprint]" }

// Audio is a recording of one person.
type Audio struct {
	PCM        []int16 // mono
	SampleRate int     // Hz; the embedder converts to what its model needs
}

// Duration returns the length of the recording.
func (a Audio) Duration() time.Duration {
	if a.SampleRate <= 0 {
		return 0
	}
	return time.Duration(len(a.PCM)) * time.Second / time.Duration(a.SampleRate)
}

// Model is what computes the vectors. Vectors of different models cannot be
// compared, so the name, which includes the version, is stored with each
// voiceprint.
type Model struct {
	Name string
	// Thresholds are those of this model; a zero value takes the Options'.
	Thresholds Thresholds
}

// Thresholds are cosine similarities. Each purpose has its own, because a wrong
// answer costs something different.
type Thresholds struct {
	// Accept is the least similarity that names a member, for greeting and
	// memory, and Margin by how much the best must beat the second.
	Accept, Margin float64
	// Adult is the least similarity of a whole utterance for what only adults
	// may do.
	Adult float64
	// Family is the least similarity with any member that passes a lock, which
	// asks only whether this is one of the family.
	Family float64
	// Same is the least similarity between the recordings of one enrolment, and
	// Similar the similarity from which two members cannot be told apart.
	Same, Similar float64
}

// KnownModel is the name under which the self-hosted service gives the model
// whose thresholds were measured: CAM++ Chinese-English, pinned by the hash of
// its file.
const KnownModel = "campplus-zh-en-16k@53cab20ba8f2"

// Known returns the measured thresholds of a model. Others need theirs to be
// given explicitly. See docs/voiceprint.md.
func Known(model string) (Thresholds, bool) {
	if model != KnownModel {
		return Thresholds{}, false
	}
	return Thresholds{Accept: 0.40, Margin: 0.05, Adult: 0.50, Family: 0.40, Same: 0.40, Similar: 0.50}, true
}

// Embedding is the voiceprint of one recording.
type Embedding struct {
	Model  Model
	Vector Vector
}

// Embedder computes voiceprints. It is safe for concurrent use. The context is
// that of the tenant asking. Failures are *provider.Error.
type Embedder interface {
	// Model names the model in use.
	Model(ctx context.Context) (Model, error)
	// Embed must not retain or change the audio.
	Embed(ctx context.Context, a Audio) (Embedding, error)
}

// Factory builds an embedder.
type Factory = driver.Factory[provider.Config, Embedder]

var registry = driver.NewRegistry[provider.Config, Embedder]("speaker")

// Register adds an embedder under name. It panics on a duplicate.
func Register(name string, f Factory) { registry.Register(name, f) }

// Open builds the embedder registered under name.
func Open(ctx context.Context, name string, cfg provider.Config, env provider.Env) (Embedder, error) {
	return registry.Open(ctx, name, cfg, env)
}

// Role tells adults from children.
type Role string

// The roles.
const (
	Adult Role = "adult"
	Child Role = "child"
)

// Member is an enrolled member of the family that owns a device.
type Member struct {
	ID    uuid.UUID
	Name  string
	Role  Role
	Model string // that computed Vector
	Vector
	// Revision counts the deletions of the member's voiceprint: what was
	// remembered by an earlier one is not this one's.
	Revision int
}

// Members is the source of a family's voiceprints.
type Members interface {
	// Members returns the enrolled members for a device. The pipeline calls it
	// when a device connects and again now and then, never while it answers.
	Members(ctx context.Context, d core.DeviceRef) ([]Member, error)
}

// Lock says whether a device answers people it does not know.
type Lock string

// The settings of the lock.
const (
	LockOff    Lock = "off"
	LockSoft   Lock = "soft"   // limited answers to strangers
	LockStrict Lock = "strict" // none
)

// Locks is the source of each device's setting.
type Locks interface {
	// Lock is called when Members is.
	Lock(ctx context.Context, d core.DeviceRef) (Lock, error)
}

// Status is the outcome of an identification.
type Status string

// The outcomes.
const (
	// Unknown: a voice that matches no member well enough.
	Unknown Status = "unknown"
	// Identified: Result.Member is speaking.
	Identified Status = "identified"
	// Unavailable: nobody could tell, because of a failure or a deadline.
	Unavailable Status = "unavailable"
)

// Result is who said an utterance.
type Result struct {
	Status Status
	Member Member // of an identified speaker
	// Score is the cosine similarity with the member's voiceprint.
	Score float64
	// Sure: the score is high enough for what only adults may do.
	Sure bool
	// Family: the voice is close enough to some member to pass a lock, whether
	// or not it can be told which.
	Family bool
	// Vector is that of this utterance. It is nil when Reused.
	Vector Vector
	// Reused: the utterance was too short to tell, so this is who spoke before.
	Reused bool
}

// Adult reports whether an adult is known to be speaking. When in doubt it is a
// child, also after an utterance too short to compare: a child may call out a
// word right after a parent has spoken.
func (r Result) Adult() bool {
	return r.Status == Identified && !r.Reused && r.Sure && r.Member.Role == Adult
}

// Observation is an identified utterance.
type Observation struct {
	Device   core.DeviceRef
	MemberID uuid.UUID
	Model    string
	Vector   Vector
	Score    float64
	// Speech is how much voice was compared, and Whole whether that was all of
	// the utterance.
	Speech time.Duration
	Whole  bool
}

// Observer learns of identified utterances after their turn, for example to
// refine a voiceprint that was enrolled with another microphone. Reused results
// are not reported.
type Observer interface {
	// Observe runs outside the conversation, with a context that ends after a
	// few seconds.
	Observe(ctx context.Context, o Observation)
}

// Options tunes a Recognizer. The thresholds are for a model that does not come
// with its own.
type Options struct {
	// Accept is the least similarity that identifies a member. Default 0.6.
	Accept float64
	// Margin is by how much the best must beat the second. Default 0.05.
	Margin float64
	// MinSpeech is the shortest utterance worth comparing. Default 1 s.
	MinSpeech time.Duration
}

// Recognizer identifies the speakers of one conversation. It is safe for
// concurrent use.
type Recognizer struct {
	embedder Embedder
	opts     Options

	mu   sync.Mutex
	last *Result
}

// NewRecognizer returns a Recognizer for a new conversation.
func NewRecognizer(e Embedder, o Options) *Recognizer {
	if o.Accept == 0 {
		o.Accept = 0.6
	}
	if o.Margin == 0 {
		o.Margin = 0.05
	}
	if o.MinSpeech == 0 {
		o.MinSpeech = time.Second
	}
	return &Recognizer{embedder: e, opts: o}
}

// Last returns the member who was identified last in this conversation.
func (r *Recognizer) Last() (Result, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		return Result{}, false
	}
	res := *r.last
	res.Vector, res.Reused = nil, true
	return res, true
}

// Forget drops who spoke last, for when the family has changed.
func (r *Recognizer) Forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last = nil
}

// Identify finds out who among members is speaking. speech is how much of the
// audio is voice. An error comes with an Unavailable result.
func (r *Recognizer) Identify(ctx context.Context, a Audio, speech time.Duration, members []Member) (Result, error) {
	if speech < r.opts.MinSpeech {
		if last, ok := r.Last(); ok {
			return last, nil
		}
		return Result{Status: Unknown}, nil
	}
	e, err := r.embedder.Embed(ctx, a)
	if err == nil && len(e.Vector) == 0 {
		err = errors.New("speaker: empty vector")
	}
	if err != nil {
		return Result{Status: Unavailable}, err
	}
	res := match(e.Vector, e.Model.Name, members, r.thresholds(e.Model.Thresholds))
	r.mu.Lock()
	defer r.mu.Unlock()
	if res.Status == Identified {
		r.last = &res
	} else {
		r.last = nil // somebody else took over
	}
	return res, nil
}

// thresholds completes those of a model with the options'.
func (r *Recognizer) thresholds(t Thresholds) Thresholds {
	if t.Accept == 0 {
		t.Accept = r.opts.Accept
	}
	if t.Margin == 0 {
		t.Margin = r.opts.Margin
	}
	if t.Adult == 0 {
		t.Adult = t.Accept
	}
	if t.Family == 0 {
		t.Family = t.Accept
	}
	return t
}

func match(v Vector, model string, members []Member, t Thresholds) Result {
	best, second := -1.0, -1.0
	var who Member
	comparable := false
	for _, m := range members {
		if m.Model != model {
			continue
		}
		comparable = true
		switch s := Similarity(v, m.Vector); {
		case s > best:
			if m.ID != who.ID {
				second = best
			}
			best, who = s, m
		case s > second && m.ID != who.ID:
			second = s
		}
	}
	// Voiceprints of another model say nothing about who this is.
	if !comparable && len(members) > 0 {
		return Result{Status: Unavailable, Vector: v}
	}
	res := Result{Status: Unknown, Score: best, Vector: v, Family: best >= t.Family}
	if best >= t.Accept && best-second >= t.Margin {
		res.Status, res.Member, res.Sure = Identified, who, best >= t.Adult
	}
	return res
}

// Similarity is the cosine similarity of two voiceprints, from -1 to 1. Vectors
// that cannot be compared are as different as can be.
func Similarity(a, b Vector) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return -1
	}
	var dot, na, nb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return -1
	}
	return dot / math.Sqrt(na*nb)
}
