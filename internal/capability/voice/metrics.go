package voice

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
)

// The stages of a turn, as they appear in latency_ms and as metric labels.
// Except for the first, all are measured from the end of speech, so the last is
// what the child waits.
const (
	stageFirstPartial = "asr_first_partial" // from the start of speech
	stageEndpoint     = "end_of_utterance"  // the end of speech was noticed
	stageTranscript   = "transcript"
	stageSpeaker      = "speaker" // the speaker was identified
	stageFirstText    = "llm_first_text"
	stageFirstAudio   = "tts_first_audio"
	stageFirstFrame   = "first_frame"
)

type metrics struct {
	stages   *prometheus.HistogramVec
	turns    *prometheus.CounterVec
	ends     *prometheus.CounterVec
	failures *prometheus.CounterVec
	lost     *prometheus.CounterVec
	wake     prometheus.Counter
	// wakeDropped counts wake words whose session was still busy with another.
	wakeDropped prometheus.Counter

	speculation *prometheus.CounterVec
	wasted      prometheus.Counter // characters synthesised for nothing
	fallbacks   *prometheus.CounterVec
	firstSound  *prometheus.HistogramVec
	missing     *prometheus.CounterVec // answers that firstSound does not tell of
}

func newMetrics(r prometheus.Registerer) (*metrics, error) {
	opts := func(name, help string) prometheus.Opts {
		return prometheus.Opts{Namespace: "aiiot", Subsystem: "voice", Name: name, Help: help}
	}
	counter := func(name, help string, labels ...string) *prometheus.CounterVec {
		return prometheus.NewCounterVec(prometheus.CounterOpts(opts(name, help)), labels)
	}
	m := &metrics{
		stages: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "aiiot", Subsystem: "voice", Name: "stage_seconds",
			Help:    "Time from the end of speech to each stage of a turn (asr_first_partial: from its start).",
			Buckets: []float64{.05, .1, .2, .3, .5, .75, 1, 1.5, 2, 3, 5, 10},
		}, []string{"stage"}),
		turns:    counter("turns_total", "Answers by outcome.", "outcome"),
		ends:     counter("utterances_total", "Utterances by what ended them.", "end"),
		failures: counter("provider_errors_total", "Failures of vendors.", "kind", "provider", "error"),
		lost:     counter("records_lost_total", "Records that could not be stored.", "kind"),
		wake: prometheus.NewCounter(prometheus.CounterOpts(opts("wake_word_frames_dropped_total",
			"Audio frames of a wake word, sent before the device listens, that were not heard."))),
		wakeDropped: prometheus.NewCounter(prometheus.CounterOpts(opts("wake_work_dropped_total",
			"Wake words that were not taken note of: the session was still busy with others."))),
		speculation: counter("speculation_total",
			"Answers made ahead of the end of speech: used, discarded (with why), or none for an answer.", "result", "reason"),
		wasted: prometheus.NewCounter(prometheus.CounterOpts(opts("speculation_wasted_characters_total",
			"Characters synthesised for answers that were thrown away."))),
		missing: counter("first_sound_missing_total",
			"Answers that first_sound_seconds does not include: no_sound (none was sent, with the outcome), or no_voice (the end of speech was not detected).", "reason", "outcome"),
		fallbacks: counter("cloned_voice_fallbacks_total",
			"Replies for which a cloned voice failed and the default voice took over.", "reason"),
		firstSound: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "aiiot", Subsystem: "voice", Name: "first_sound_seconds",
			Help:    "Time from the end of speech to the first audio of the answer, by service and by what it had to wait for.",
			Buckets: []float64{.3, .5, .7, .9, 1, 1.5, 2, 3, 5, 10},
		}, []string{"asr", "llm", "tts", "waited"}),
	}
	m.fallbacks = counter("cloned_voice_fallbacks_total",
		"Replies for which a cloned voice failed and the default voice took over.", "reason")
	for _, c := range []prometheus.Collector{m.stages, m.turns, m.ends, m.failures, m.lost, m.wake, m.wakeDropped,
		m.speculation, m.wasted, m.firstSound, m.missing, m.fallbacks} {
		if err := r.Register(c); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (m *metrics) stage(name string, d time.Duration) {
	m.stages.WithLabelValues(name).Observe(d.Seconds())
}

func (m *metrics) failure(kind, vendor string, err error) {
	if vendor == "" {
		vendor = "none"
	}
	m.failures.WithLabelValues(kind, vendor, errorLabel(err)).Inc()
}

func errorLabel(err error) string {
	for _, e := range []struct {
		err   error
		label string
	}{
		{errNotConfigured, "not_configured"}, {errSlow, "timeout"},
		{provider.ErrAuth, "auth"}, {provider.ErrRateLimited, "rate_limited"}, {provider.ErrTimeout, "timeout"},
		{provider.ErrOverloaded, "overloaded"}, {provider.ErrInvalidRequest, "invalid_request"},
		{provider.ErrBadResponse, "bad_response"}, {provider.ErrUnsupportedLanguage, "unsupported_language"},
		{provider.ErrUnavailable, "unavailable"}, {context.DeadlineExceeded, "timeout"},
	} {
		if errors.Is(err, e.err) {
			return e.label
		}
	}
	return "other"
}
