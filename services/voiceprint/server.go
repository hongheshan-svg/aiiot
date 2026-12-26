package main

import (
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"
)

// The audio accepted: 16 kHz mono signed 16-bit little-endian PCM.
const (
	sampleRate = 16000
	minSamples = sampleRate / 2
	maxSamples = sampleRate * 30
	maxBody    = maxSamples * 2
)

// errTooShort: the model cannot make anything of this little audio.
var errTooShort = errors.New("voiceprint: audio too short")

// engine computes a voiceprint. It is safe for concurrent use.
type engine interface {
	Embed(samples []float32) ([]float32, error)
	Dim() int
}

type server struct {
	engine engine
	model  string
	token  []byte
	// accepted bounds the requests whose audio is held in memory, computing
	// those that are computed at the same time.
	accepted, computing chan struct{}
	// wait is how long a request waits for a computing slot.
	wait time.Duration
	log  *slog.Logger
}

func newServer(e engine, model, token string, concurrency int, log *slog.Logger) *server {
	return &server{engine: e, model: model, token: []byte(token), log: log, wait: 500 * time.Millisecond,
		accepted: make(chan struct{}, 4*concurrency), computing: make(chan struct{}, concurrency)}
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /v1/model", s.authorized(func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"model": s.model, "dim": s.engine.Dim()})
	}))
	mux.HandleFunc("POST /v1/embed", s.authorized(s.embed))
	return mux
}

func (s *server) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(token), s.token) != 1 {
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	}
}

func (s *server) embed(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	if r.URL.Query().Get("rate") != "16000" {
		fail(w, http.StatusBadRequest, "rate must be 16000")
		return
	}
	if r.ContentLength > maxBody {
		fail(w, http.StatusRequestEntityTooLarge, "too long")
		return
	}
	select {
	case s.accepted <- struct{}{}:
		defer func() { <-s.accepted }()
	default:
		busy(w)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	switch {
	case errors.As(err, new(*http.MaxBytesError)):
		fail(w, http.StatusRequestEntityTooLarge, "too long")
		return
	case err != nil || len(body)%2 != 0:
		fail(w, http.StatusBadRequest, "not 16-bit PCM")
		return
	case len(body)/2 < minSamples:
		fail(w, http.StatusUnprocessableEntity, "too short")
		return
	}
	samples := make([]float32, len(body)/2)
	for i := range samples {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(body[2*i:]))) / 32768
	}
	wait := time.NewTimer(s.wait)
	defer wait.Stop()
	select {
	case s.computing <- struct{}{}:
	case <-wait.C:
		busy(w)
		return
	case <-r.Context().Done():
		return
	}
	v, err := s.engine.Embed(samples)
	<-s.computing
	switch {
	case errors.Is(err, errTooShort):
		fail(w, http.StatusUnprocessableEntity, "too short")
		return
	case err != nil || !normalize(v):
		// Neither the audio nor what came out of it is logged.
		s.log.Error("no voiceprint could be computed", "error", err)
		fail(w, http.StatusInternalServerError, "failed")
		return
	}
	s.log.Debug("embedded", "audio_ms", len(samples)*1000/sampleRate, "took_ms", time.Since(started).Milliseconds())
	reply(w, http.StatusOK, map[string]any{"model": s.model, "dim": len(v), "vector": v,
		"duration_ms": len(samples) * 1000 / sampleRate})
}

// normalize scales v to unit length and reports whether it could.
func normalize(v []float32) bool {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	n := math.Sqrt(sum)
	if !(n > 0) || math.IsInf(n, 0) {
		return false
	}
	for i := range v {
		v[i] = float32(float64(v[i]) / n)
	}
	return true
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}

func busy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "1")
	fail(w, http.StatusServiceUnavailable, "busy")
}
