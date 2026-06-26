# BioStream — Architecture

This document explains *why* BioStream is built the way it is. For a guided
reading order see [`docs/STUDY_GUIDE.md`](docs/STUDY_GUIDE.md).

## 1. The problem

Genomics *secondary analysis* takes raw reads (short DNA fragments in FASTQ
format) and aligns each one against a reference genome to find where it came
from. A real run has tens to hundreds of millions of reads — far too many for one
machine in reasonable time, but **embarrassingly parallel**: reads are
independent. The industry pattern (GATK best practices, nf-core) is
**scatter/gather**: split the reads into chunks, align chunks in parallel, then
gather the partial results.

BioStream models exactly this with a small, readable Go codebase.

## 2. Services and responsibilities

| Service | Kind | Responsibility |
|---|---|---|
| **ingestion** | HTTP façade | Stream-upload FASTQ to object storage, create the sample, emit `sample.uploaded`. Serve status & result. |
| **validation** | event consumer | Parse/validate FASTQ, compute the **shard plan** (byte ranges), write a manifest, emit `sample.validated`. |
| **dispatcher** | event consumer | Persist shards, mark `aligning`, **schedule** the work via a `Runner`, emit `alignment.dispatched`. |
| **worker** | batch (Job/pool) | Align *one* shard: ranged-read its bytes, align, write a partial result, report progress, emit `shard.completed`/`failed`. |
| **results** | consumer + internal HTTP | Track shard outcomes & progress; when all shards finish, **merge once** and emit `results.ready`. |

Only **ingestion** is public. **results** exposes an internal-only progress
endpoint. The split is a light CQRS: writes (upload) on ingestion, the merge
worker on results, reads (status) on ingestion.

## 3. Event flow

```
ingestion --sample.uploaded-->  validation
validation --sample.validated--> dispatcher
dispatcher --alignment.dispatched--> (informational)
worker    --shard.completed / shard.failed--> results
results   --results.ready--> (informational / downstream consumers)
```

One JetStream stream (`BIOSTREAM`, subjects `biostream.>`) carries everything;
each service binds a **durable consumer filtered to one subject**. Retention is
`limits` so multiple consumers each see their subject's messages (fan-out).

## 4. The key pattern: ranged shard reads

The interesting trick is *how* a worker gets only its slice of a huge file
without downloading the whole thing.

1. **validation** streams the FASTQ once (constant memory) and produces a
   `ShardPlan`: for every `READS_PER_SHARD` records it records a byte range
   `[ByteStart, ByteEnd)` that begins exactly on a record boundary
   (`pkg/bio/fastq.go: PlanShards`). The plan is stored as a JSON **manifest** in
   object storage.
2. **dispatcher** turns each range into a `shards` row and schedules the workers.
3. each **worker** issues an **S3 ranged GET** for just its `[ByteStart, ByteEnd)`
   (`pkg/objstore.GetRange`) and parses that slice as a standalone FASTQ.

Because boundaries fall on record starts, every slice is independently parseable.
This is the genuine random-access-into-object-storage pattern; it requires the
object to be **uncompressed** (byte offsets in a gzip stream don't map to record
boundaries). Production genomics solves this with **BGZF** (block-gzip) indexing —
left as an extension here.

## 5. One worker, two runners

`internal/dispatcher.Runner` has two implementations behind one interface:

- **LocalRunner** — a bounded goroutine pool inside the dispatcher process. No
  Kubernetes needed; ideal for docker-compose and tests.
- **K8sRunner** — creates a Kubernetes **Indexed Job** (`completions = shardCount`,
  `parallelism = N`, `completionMode: Indexed`). Each pod reads
  `JOB_COMPLETION_INDEX` to know which shard it owns. The Job controller handles
  parallelism and per-pod retries (`backoffLimit`).

Crucially both call the **same** `internal/worker.Run`, so dev and prod produce
identical results. The runner is chosen by the `RUNNER` env var.

Scheduling is **fire-and-forget**: `Runner.Run` returns once work is scheduled,
so the dispatcher can ack the triggering event quickly. Completion is observed
later through `shard.completed` events, not by waiting on the runner.

## 6. Two channels for worker→results communication

- **Progress** (high frequency, best-effort) goes over **HTTP**:
  `POST /internal/v1/samples/{id}/shards/{index}/progress`. Losing a ping is
  harmless, so it never fails a shard.
- **Completion** (durable, exactly-once-ish) goes over **NATS** as
  `shard.completed` with a dedup id.

This separation is intentional: don't put high-frequency telemetry on the durable
bus, and don't make durable state depend on best-effort HTTP.

## 7. Idempotency, dedup and the single-merge guarantee

Distributed pipelines redeliver. BioStream stays correct under retries:

- **Publish dedup.** Every publish carries a JetStream `Nats-Msg-Id`, namespaced
  by subject: `subject + ":" + businessKey`. Re-publishing the same logical event
  is dropped within the dedup window.
  > Lesson baked into the code: an early version reused the bare sample id as the
  > id for *every* event type, so `sample.validated` was silently deduplicated
  > against `sample.uploaded` and the pipeline stalled. Namespacing by subject
  > fixed it. See `pkg/events.Publish`.
- **Idempotent handlers.** Validation/dispatcher check the sample's current
  status and ack-skip if already past their stage. Shard inserts use
  `ON CONFLICT DO NOTHING`.
- **Single merge.** When all shards are terminal, results performs an atomic CAS
  `aligning → merging` (`SampleRepo.ClaimMerge`); only the one caller that wins
  runs the merge, even if several `shard.completed` events arrive at once. A
  per-sample in-process mutex serialises handling within an instance.

## 8. Failure handling

- **Transient handler errors** → `Nak` with backoff (JetStream redelivers up to
  `MaxDeliver`). Logged with the consumer + subject.
- **Poison messages** (bad JSON, missing sample) → handler returns
  `events.ErrPermanent` → message is `Term`-ed (a production system would route it
  to a DLQ stream). Logged at warn.
- **Shard failures** → the worker emits `shard.failed`; in Kubernetes the Indexed
  Job retries the pod (`backoffLimit`). If a shard is ultimately failed, results
  marks the sample `failed` (and never merges, thanks to the `aligning`-only CAS).

## 9. Observability

- **Tracing.** OpenTelemetry with W3C TraceContext propagation across **HTTP**
  (middleware) *and* **NATS** (headers carrier in `pkg/events`). A sample's whole
  journey is one trace.
- **Metrics.** Prometheus RED for HTTP plus business metrics
  (`biostream_reads_aligned_total`, `biostream_shards_processed_total`,
  `biostream_shard_duration_seconds`, `biostream_events_consumed_total`,
  `biostream_samples_completed_total`).
- **Logs.** `log/slog` JSON. The logger has no OTel dependency; instead the obs
  package installs a hook (`log.ContextAttrs`) that injects `trace_id`/`span_id`
  from the context — clean dependency inversion, fully correlated logs.

## 10. Security (DevSecOps)

- **Images**: multi-stage build → static binary on `distroless/static:nonroot`
  (uid 65532, no shell).
- **Pods**: `runAsNonRoot`, `readOnlyRootFilesystem`, `allowPrivilegeEscalation:
  false`, `drop: ["ALL"]`, seccomp `RuntimeDefault`. Prod namespace enforces the
  **restricted** Pod Security Standard.
- **RBAC**: the dispatcher's ServiceAccount may only manage `jobs` in its own
  namespace; workers run as a separate SA with no API access.
- **Network**: default-deny NetworkPolicies + explicit allows (DNS,
  intra-namespace, external ingress to ingestion only).
- **Secrets**: dev uses a committed Secret; prod uses an **ExternalSecret**
  (External Secrets Operator → Vault) example.
- **Supply chain (CI)**: Trivy image scan + Syft SBOM per service; notes on SHA-
  pinning actions and cosign signing.

## 11. Data model

```
samples(id, name, status, input_key, ref_key, manifest_key, result_key,
        read_count, shard_count, mapped_reads, error, created_at, updated_at)

shards(id, sample_id→samples, idx, status, byte_start, byte_end,
       read_start, read_end, total_reads, done_reads, mapped_reads,
       result_key, attempt, error, created_at, updated_at,
       UNIQUE(sample_id, idx))
```

Migrations are embedded (`pkg/store/migrations`) and applied forward-only under a
pg advisory lock, so every service can call `Migrate` safely at startup.

## 12. Key decisions & trade-offs

| Decision | Why | Trade-off / alternative |
|---|---|---|
| **Single Go module** (monorepo) | Trivial cross-package refactor, one build, easy study | `go.work` + module-per-service is more isolated but heavier |
| **NATS JetStream** (not Kafka) | Lightweight, JetStream gives durability + dedup; right weight for this | Kafka for very high throughput / ecosystem |
| **HTTP progress, NATS completion** | Keep best-effort telemetry off the durable bus; no `protoc` dependency | gRPC streaming progress (an extension) |
| **Ranged reads on plain FASTQ** | The real random-access pattern, fully reproducible | BGZF block-gzip for compressed random access |
| **Local + K8s runners, shared worker** | Run end-to-end with just docker-compose; prod path is real | Local runner loses in-flight work if the process dies |
| **Pedagogical aligner in Go** | Real CPU-bound, deterministic, zero external binaries | Not BWA/minimap2; no gapped alignment |
| **`pkg/bio` is dependency-free** | Studiable & testable in isolation | — |
