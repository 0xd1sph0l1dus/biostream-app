# ingestion

Public HTTP façade. Streams uploaded FASTQ into object storage, records the
sample and starts the pipeline; serves status and result links.

- **Produces:** `sample.uploaded`
- **Storage:** writes `samples/{id}/input.fastq`; reads samples/shards from Postgres
- **Endpoints**
  - `POST /v1/samples?name=&ref=` — body is the FASTQ (streamed upload) → `202` + sample JSON
  - `GET  /v1/samples` — recent samples
  - `GET  /v1/samples/{id}` — sample + progress + shard stats
  - `GET  /v1/samples/{id}/result[?redirect=1]` — presigned download URL (`409` if not ready)
  - `GET  /healthz` `/readyz` `/metrics`
- **Key env:** `DATABASE_URL`, `NATS_URL`, `S3_*`, `DEFAULT_REF`, `PRESIGN_TTL`
- **Metrics:** `biostream_http_*` (RED)
- **Files:** `service.go` (use cases), `handler.go` (HTTP), `config.go`; entrypoint `cmd/ingestion`
