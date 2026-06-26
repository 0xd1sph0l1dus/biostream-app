package httpx

import (
	"log/slog"

	"github.com/go-chi/chi/v5"
)

// NewRouter builds a chi router with the standard middleware chain (request id,
// panic recovery, tracing, RED metrics + access log) and the health/metrics
// endpoints mounted. Services add their own routes to the returned router.
func NewRouter(service string, logger *slog.Logger, health *Health) *chi.Mux {
	r := chi.NewRouter()
	r.Use(RequestID)
	r.Use(Recoverer(logger))
	r.Use(Tracing(service))
	r.Use(Observe(service, logger))
	health.Mount(r)
	return r
}
