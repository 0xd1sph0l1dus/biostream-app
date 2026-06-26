# validation

Event consumer. Parses and validates the uploaded FASTQ, computes the shard plan
(record-aligned byte ranges) and writes it as a manifest.

- **Consumes:** `sample.uploaded`
- **Produces:** `sample.validated` (or `sample.failed` for invalid input)
- **Storage:** reads `input.fastq` (streamed); writes `samples/{id}/manifest.json`; updates the sample row
- **Behaviour:** invalid FASTQ → mark `failed` + `ErrPermanent` (terminated, not retried); already-validated samples are ack-skipped (idempotent)
- **Key env:** `DATABASE_URL`, `NATS_URL`, `S3_*`, `READS_PER_SHARD` (default 1000)
- **Metrics:** `biostream_events_consumed_total{service="validation"}`
- **Files:** `service.go` (`HandleUploaded`), `config.go`; entrypoint `cmd/validation`. Sharding logic lives in `pkg/bio.PlanShards`.
