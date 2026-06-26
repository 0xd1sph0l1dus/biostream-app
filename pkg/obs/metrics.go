package obs

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// RED metrics for HTTP plus BioStream pipeline business metrics. All counters
// and histograms register against the default Prometheus registry, which
// MetricsHandler exposes.
var (
	httpRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "biostream_http_requests_total",
		Help: "Total number of HTTP requests handled.",
	}, []string{"service", "method", "route", "status"})

	httpDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "biostream_http_request_duration_seconds",
		Help:    "HTTP request latency in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"service", "method", "route"})

	// EventsConsumed counts pipeline events, labelled by subject and result
	// (ack / nak / term) to surface retries and poison messages.
	EventsConsumed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "biostream_events_consumed_total",
		Help: "Total events consumed, by subject and result.",
	}, []string{"service", "subject", "result"})

	// ShardsProcessed counts shard outcomes (completed / failed).
	ShardsProcessed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "biostream_shards_processed_total",
		Help: "Total shards processed, by result.",
	}, []string{"service", "result"})

	// ShardDuration tracks how long each shard alignment takes.
	ShardDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "biostream_shard_duration_seconds",
		Help:    "Per-shard alignment duration in seconds.",
		Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
	})

	// ReadsAligned counts reads aligned across all workers.
	ReadsAligned = promauto.NewCounter(prometheus.CounterOpts{
		Name: "biostream_reads_aligned_total",
		Help: "Total reads aligned across all workers.",
	})

	// SamplesCompleted counts fully processed samples.
	SamplesCompleted = promauto.NewCounter(prometheus.CounterOpts{
		Name: "biostream_samples_completed_total",
		Help: "Total samples fully processed.",
	})
)

// RecordHTTP records RED metrics for a single HTTP request.
func RecordHTTP(service, method, route, status string, seconds float64) {
	httpRequests.WithLabelValues(service, method, route, status).Inc()
	httpDuration.WithLabelValues(service, method, route).Observe(seconds)
}

// MetricsHandler returns the Prometheus scrape handler.
func MetricsHandler() http.Handler { return promhttp.Handler() }
