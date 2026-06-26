# BioStream — Study Guide

A guided tour for reading the codebase. Pair it with
[`ARCHITECTURE.md`](../ARCHITECTURE.md).

## Recommended reading order

1. **[`README.md`](../README.md)** — the big picture, then run `make dev-up && make e2e` once so you have a working system to poke at.
2. **`pkg/domain/`** — the vocabulary: `Sample`, `Shard`, statuses, events. Everything else refers to these.
3. **`pkg/bio/`** — the compute core, dependency-free and fully unit-tested:
   - `dna.go` (encoding, reverse complement, k-mers)
   - `reference.go` (k-mer index) → `align.go` (seed-and-extend)
   - `fastq.go` (`PlanShards` — the byte-range sharding)
4. **The simplest service — `internal/validation/`** then `internal/ingestion/`.
5. **The heart — `internal/worker/`** (`worker.go`, `aligner.go`, `reporter.go`).
6. **The orchestrator — `internal/dispatcher/`**: `service.go`, then `local_runner.go` vs `k8s_runner.go`.
7. **The aggregator — `internal/results/`** (merge + the single-merge CAS).
8. **The plumbing — `pkg/events`, `pkg/objstore`, `pkg/store`, `pkg/obs`, `pkg/httpx`.**
9. **Operations — `deploy/k8s/`, `observability/`, `.github/workflows/ci.yml`.**

## Concepts by file

| File | Concept illustrated |
|---|---|
| `pkg/bio/align.go` | Seed-and-extend alignment (k-mer voting + ungapped extension) |
| `pkg/bio/fastq.go` (`PlanShards`) | Splitting a file into record-aligned **byte ranges** |
| `pkg/objstore/objstore.go` (`GetRange`) | **Ranged GET** — read only a shard's bytes |
| `pkg/objstore/objstore.go` (`PutStream`) | Streaming/multipart upload of large files |
| `pkg/events/events.go` (`Publish`) | JetStream **dedup id** namespaced by subject + trace injection |
| `pkg/events/events.go` (`Consume`) | Durable consumer, ack/nak/term, retry backoff, poison path |
| `internal/dispatcher/k8s_runner.go` | Creating a Kubernetes **Indexed Job** from Go (`client-go`) |
| `internal/dispatcher/local_runner.go` | Bounded goroutine **worker pool** (fan-out/fan-in) |
| `internal/worker/worker.go` | The shared shard pipeline (read → align → write → emit) |
| `internal/worker/reporter.go` | Best-effort HTTP progress vs durable NATS completion |
| `internal/results/service.go` (`ClaimMerge`) | **Single-merge guarantee** via atomic CAS under concurrency |
| `pkg/store/store.go` (`Migrate`) | Embedded, advisory-locked, forward-only migrations |
| `pkg/obs/tracing.go` + `pkg/log/log.go` | Log/trace correlation via dependency inversion |
| `pkg/httpx/middleware.go` | Request-id, panic recovery, tracing, RED metrics |
| `deploy/k8s/base/rbac.yaml` | Least-privilege RBAC for dynamic Job creation |
| `deploy/k8s/base/networkpolicy.yaml` | Zero-trust default-deny networking |

## Questions to ask while exploring

- Why is progress sent over **HTTP** but completion over **NATS**? What breaks if you swap them?
- The dispatcher marks the sample `aligning` **before** scheduling work. Why that order?
- What exactly makes a redelivered `sample.validated` safe to process twice?
- How does `ClaimMerge` prevent a double merge when 5 `shard.completed` events land simultaneously?
- Why must the input FASTQ be uncompressed for ranged sharding? What would BGZF change?
- In the K8s runner, how does a pod know which shard it owns? What sets `JOB_COMPLETION_INDEX`?
- Trace a request: where does the `trace_id` cross from HTTP into a NATS message and back out?
- If NATS is down when a worker finishes, what happens to that shard's completion?

## Extension exercises

1. **gRPC progress.** Replace the HTTP progress channel with a gRPC stream from worker → results (you'll add `protoc` to the toolchain). Keep NATS for completion.
2. **BGZF sharding.** Support block-gzipped FASTQ so ranged reads work on compressed input; build/store a block index in validation.
3. **Variant calling stage.** Add a `variants` service consuming `results.ready` to call simple variants (positions where many reads disagree with the reference) and produce a VCF-like output.
4. **Dead-letter queue.** Route `Term`-ed messages to a dedicated DLQ stream + a small inspector endpoint.
5. **Shard retry from results.** On `shard.failed` in local mode, have the dispatcher re-run just that shard (bounded attempts) instead of failing the sample.
6. **KEDA autoscaling.** Scale a (future) pull-based worker Deployment on NATS pending messages with KEDA, and compare with the Indexed-Job model.
7. **Custom metric + dashboard panel.** Add `biostream_unmapped_reads_total` and surface mapped vs unmapped on the Grafana dashboard.
