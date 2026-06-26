# results

Aggregator. Tracks shard outcomes and progress, and merges the per-shard outputs
into a final result exactly once.

- **Consumes:** `shard.completed`, `shard.failed`
- **Produces:** `results.ready`; writes `samples/{id}/result.tsv`; sets sample `completed`/`failed`
- **Internal endpoint:** `POST /internal/v1/samples/{id}/shards/{index}/progress` (workers report progress here)
- **Single-merge guarantee:** when all shards are terminal, an atomic CAS `aligning → merging` (`ClaimMerge`) ensures only one caller merges, even under concurrent events; a per-sample mutex serialises in-instance handling
- **Key env:** `DATABASE_URL`, `NATS_URL`, `S3_*`
- **Metrics:** `biostream_samples_completed_total`, `biostream_events_consumed_total{service="results"}`
- **Files:** `service.go` (handlers, merge, progress), `config.go`; entrypoint `cmd/results`
