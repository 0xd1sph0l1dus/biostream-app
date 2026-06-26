package httpx

import (
	"context"
	"net/http"
	"sync"

	"github.com/biostream/biostream/pkg/obs"
	"github.com/go-chi/chi/v5"
)

// Check is a readiness probe (e.g. database reachable).
type Check func(ctx context.Context) error

// Health holds named readiness checks and serves the probe endpoints.
type Health struct {
	mu     sync.RWMutex
	checks map[string]Check
}

// NewHealth returns an empty health registry.
func NewHealth() *Health { return &Health{checks: map[string]Check{}} }

// Register adds a readiness check.
func (h *Health) Register(name string, c Check) {
	h.mu.Lock()
	h.checks[name] = c
	h.mu.Unlock()
}

// Mount wires /healthz (liveness), /readyz (readiness) and /metrics.
func (h *Health) Mount(r chi.Router) {
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		h.mu.RLock()
		checks := make(map[string]Check, len(h.checks))
		for k, v := range h.checks {
			checks[k] = v
		}
		h.mu.RUnlock()

		results := make(map[string]string, len(checks))
		ready := true
		for name, c := range checks {
			if err := c(r.Context()); err != nil {
				ready = false
				results[name] = err.Error()
			} else {
				results[name] = "ok"
			}
		}
		status := http.StatusOK
		if !ready {
			status = http.StatusServiceUnavailable
		}
		WriteJSON(w, status, map[string]any{"ready": ready, "checks": results})
	})
	r.Handle("/metrics", obs.MetricsHandler())
}
