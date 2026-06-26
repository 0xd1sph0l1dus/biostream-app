# dispatcher

Event consumer + scheduler. Persists the shard rows and schedules the alignment
work through a pluggable `Runner`.

- **Consumes:** `sample.validated`
- **Produces:** `alignment.dispatched`; creates `shards` rows; marks sample `aligning`
- **Runners** (`RUNNER` env)
  - `local` — bounded goroutine pool in-process (`local_runner.go`), for docker-compose
  - `kubernetes` — one **Indexed Job** per sample (`k8s_runner.go`), one pod per shard
- **Idempotent:** ack-skips samples already `aligning`/`merging`/`completed`; shard inserts use `ON CONFLICT DO NOTHING`
- **Key env:** `RUNNER`, `LOCAL_CONCURRENCY`, `RESULTS_URL`, `ALIGN_K`, `ALIGN_MIN_IDENTITY`, `WORKER_IMAGE`, `WORKER_PARALLELISM`, `K8S_NAMESPACE` (downward API)
- **RBAC (k8s):** ServiceAccount `biostream-dispatcher` may manage `jobs` in its namespace
- **Files:** `service.go`, `runner.go`, `local_runner.go`, `k8s_runner.go`, `config.go`; entrypoint `cmd/dispatcher`
