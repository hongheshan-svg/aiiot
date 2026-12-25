package infra

import (
	"io"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

// NewLogger builds the process logger described by cfg.
func NewLogger(cfg config.Log, w io.Writer) (*slog.Logger, error) {
	level, err := cfg.SlogLevel()
	if err != nil {
		return nil, err
	}
	opts := &slog.HandlerOptions{Level: level}
	if cfg.Format == "json" {
		return slog.New(slog.NewJSONHandler(w, opts)), nil
	}
	return slog.New(slog.NewTextHandler(w, opts)), nil
}
