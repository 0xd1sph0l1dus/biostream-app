package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

// ProgressReporter receives fine-grained shard progress. This is the
// high-frequency, best-effort channel (HTTP), kept separate from the durable
// completion events on NATS.
type ProgressReporter interface {
	Report(ctx context.Context, sampleID string, index int, done, total int64)
}

// NopReporter discards progress (used in tests).
type NopReporter struct{}

// Report implements ProgressReporter.
func (NopReporter) Report(context.Context, string, int, int64, int64) {}

type progressPayload struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// HTTPReporter posts progress to the results service. Failures are swallowed:
// losing a progress ping must never fail a shard.
type HTTPReporter struct {
	BaseURL string
	Client  *http.Client
	Log     *slog.Logger
}

// NewHTTPReporter builds an HTTP progress reporter targeting the results service.
func NewHTTPReporter(baseURL string, log *slog.Logger) *HTTPReporter {
	return &HTTPReporter{BaseURL: baseURL, Client: &http.Client{Timeout: 5 * time.Second}, Log: log}
}

// Report posts one progress update, propagating the trace context.
func (h *HTTPReporter) Report(ctx context.Context, sampleID string, index int, done, total int64) {
	body, _ := json.Marshal(progressPayload{Done: done, Total: total})
	url := fmt.Sprintf("%s/internal/v1/samples/%s/shards/%d/progress", h.BaseURL, sampleID, index)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := h.Client.Do(req)
	if err != nil {
		if h.Log != nil {
			h.Log.WarnContext(ctx, "progress report failed", "error", err)
		}
		return
	}
	_ = resp.Body.Close()
}
