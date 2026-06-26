# worker

The CPU-bound unit of work: aligns **one shard**. The same code runs as a
Kubernetes Job pod (`cmd/worker`) and inside the dispatcher's local pool.

- **Input:** a `ShardSpec` (sample id, shard index, byte range, reference key)
- **Steps:** ranged GET of `[ByteStart, ByteEnd)` → parse FASTQ slice → align each read (shared `bio.Aligner`) → write `samples/{id}/shards/{index}.tsv` → report progress (HTTP) → emit `shard.completed`/`shard.failed` (NATS, dedup id)
- **Two channels:** best-effort HTTP progress to results; durable completion event on NATS
- **As a K8s Job:** reads its shard index from `JOB_COMPLETION_INDEX`; a non-zero exit fails the pod so the Job controller retries it
- **Key env (Job mode):** `SAMPLE_ID`, `REF_KEY`, `SHARD_INDEX`/`JOB_COMPLETION_INDEX`, `RESULTS_URL`, `ALIGN_K`, `ALIGN_MIN_IDENTITY`, `S3_*`, `NATS_URL`
- **Metrics:** `biostream_reads_aligned_total`, `biostream_shards_processed_total`, `biostream_shard_duration_seconds`
- **Files:** `worker.go` (`ProcessShard`/`Run`), `aligner.go`, `reporter.go`, `config.go`; entrypoint `cmd/worker`
