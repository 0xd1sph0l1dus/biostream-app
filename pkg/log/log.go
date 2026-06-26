// Package log builds the structured (slog) logger used across BioStream.
//
// It stays dependency-free: instead of importing OpenTelemetry directly, it
// exposes the ContextAttrs hook that the obs package wires up to inject
// trace_id / span_id into every log line (dependency inversion).
package log

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

// Config configures the logger.
type Config struct {
	Level   string
	Format  string // "json" (default) or "text"
	Service string
	Version string
}

// ContextAttrs, when set, is called on every log record to derive extra
// attributes from the context (e.g. trace correlation). The obs package
// installs an implementation; until then logging works with no correlation.
var ContextAttrs func(ctx context.Context) []slog.Attr

// New builds a slog.Logger writing to stdout.
func New(cfg Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(cfg.Level)}
	var base slog.Handler
	if strings.EqualFold(cfg.Format, "text") {
		base = slog.NewTextHandler(os.Stdout, opts)
	} else {
		base = slog.NewJSONHandler(os.Stdout, opts)
	}
	logger := slog.New(&contextHandler{Handler: base})
	if cfg.Service != "" {
		logger = logger.With(slog.String("service", cfg.Service))
	}
	if cfg.Version != "" {
		logger = logger.With(slog.String("version", cfg.Version))
	}
	return logger
}

// contextHandler enriches every record with attributes derived from its context.
type contextHandler struct{ slog.Handler }

func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if ContextAttrs != nil {
		if attrs := ContextAttrs(ctx); len(attrs) > 0 {
			r.AddAttrs(attrs...)
		}
	}
	return h.Handler.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithGroup(name)}
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
