package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra"
)

const readyTimeout = 3 * time.Second

func healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type readyBody struct {
	Status  string   `json:"status"`
	Failing []string `json:"failing,omitempty"`
	// Warnings are shown with the details only; they do not make a node unready.
	Warnings []string `json:"warnings,omitempty"`
}

// readyz answers whether the infrastructure is usable. With details, the body
// names the failing components; the reasons only go to the log, because they
// may contain addresses.
func readyz(inf *infra.Infra, log *slog.Logger, details bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		err := inf.Ready(ctx)
		body := readyBody{Status: "ok"}
		if details {
			body.Warnings = inf.Warnings()
		}
		if err == nil {
			writeJSON(w, http.StatusOK, body)
			return
		}
		log.Warn("not ready", "error", err)
		body.Status = "unavailable"
		if re, ok := errors.AsType[*infra.ReadyError](err); ok && details {
			body.Failing = re.Components()
		}
		writeJSON(w, http.StatusServiceUnavailable, body)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the client is gone if this fails
}
