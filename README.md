# BioStream

> A distributed **genomics secondary-analysis** pipeline in Go — a reference
> project for studying real-world scatter/gather, dynamic Kubernetes Jobs,
> ranged object reads, event-driven orchestration and full observability.

BioStream ingests raw sequencing reads (FASTQ), validates them, **splits the work
into hundreds of shards aligned in parallel** by ephemeral workers, then merges
the per-shard results into a final alignment table. It is the *scatter/gather*
pattern used by industrial genomics pipelines (GATK / nf-core), rebuilt cleanly
in Go so you can read every line.

This repository is meant to be **studied**, not just run. Start with this file,
then [`ARCHITECTURE.md`](ARCHITECTURE.md), then the guided
[`docs/STUDY_GUIDE.md`](docs/STUDY_GUIDE.md).

---

## What it demonstrates

1. **Scatter/gather** (fan-out / fan-in) to parallelise a heavy, splittable job.
2. **Dynamic Kubernetes Jobs** created from Go (`client-go`) as **Indexed Jobs**, with a tightly-scoped RBAC Role.
3. **Ranged object reads** — each worker fetches only its shard's byte range from S3 instead of the whole multi-GB file.
4. **Event-driven orchestration** over **NATS JetStream**: durable consumers, dedup, retry/backoff, poison handling.
5. **Two execution backends behind one interface** — an in-process goroutine pool (dev) and Kubernetes Indexed Jobs (prod) running the *same* worker code.
6. **Distributed tracing end-to-end** (OpenTelemetry across HTTP *and* NATS), RED metrics, and trace-correlated structured logs.
7. **Distributed state tracking + idempotency** — progress, retries, and a single-merge guarantee under concurrency.

No genomics background needed: FASTQ, reads and alignment are introduced as you go.

---

## Architecture

```
                                    ┌──────────────┐
   Client / bioctl ──REST──▶        │  INGESTION   │  POST /v1/samples  (streamed upload)
                                    │   (façade)   │  GET  /v1/samples/{id}
                                    └──────┬───────┘  GET  /v1/samples/{id}/result
                                           │ publish sample.uploaded
                                           ▼
                                  ╔═════════════════╗
                  ┌───────────────║  NATS JetStream ║───────────────┐
                  │               ╚═════════════════╝               │
   sample.uploaded▼                                                 │ shard.completed / failed
            ┌─────────────┐  sample.validated   ┌──────────────────┴──┐
            │ VALIDATION  │────────────────────▶│      RESULTS         │
            │ QC+sharding │                      │  aggregate + merge   │
            └─────────────┘                      └──────────┬──────────┘
                  │ writes manifest (byte ranges)           │ HTTP progress ◀── workers
       sample.validated                                     │ merge when all shards done
                  ▼                                         ▼
          ┌─────────────────┐   local pool OR        ┌──────────┐
          │   DISPATCHER    │   K8s Indexed Job       │  MinIO   │ (input / manifest /
          │ shard + schedule│────────────────────────│   (S3)   │  shard outputs / result)
          └────────┬────────┘                         └────▲─────┘
                   │ scatter (1 pod / shard)                │ ranged GET of shard bytes
        ┌──────────┼──────────┬──────────┐                 │
        ▼          ▼          ▼          ▼                  │
     ┌──────┐  ┌──────┐  ┌──────┐  ┌──────┐                 │
     │WORKER│  │WORKER│  │WORKER│  │WORKER│ ── align ───────┘
     └──────┘  └──────┘  └──────┘  └──────┘

   PostgreSQL ◀── samples / shards / status / progress (all stages)
```

**Sample lifecycle:** `uploaded → validating → validated → aligning → merging → completed`
(`failed` on any unrecoverable error).

---

## Quickstart (local, docker-compose)

Requires Docker + Docker Compose and Go ≥ 1.24 (for `bioctl`).

```bash
make dev-up     # build images, start postgres/nats/minio + the 4 services
make e2e        # generate a reference + 5000 reads, submit, wait, download result
make dev-down   # tear everything down (removes volumes)
```

`make e2e` prints something like:

```
==> submitting sample
    sample id: 2c6dc5cc-...
==> waiting for completion
status=completed progress=100% reads=5000 mapped=5000
==> done: 5000 alignments, 5000 mapped
read000000_reference_23824_-   reference  23824  -  120  120  120  60  1
```

The read id encodes the *true* origin (`..._23824_-`), and the aligner recovers
exactly that position and strand — proof the whole distributed chain is correct.

### Driving it by hand

```bash
export S3_ENDPOINT=localhost:9000 S3_BUCKET=biostream \
       S3_ACCESS_KEY=minioadmin S3_SECRET_KEY=minioadmin S3_USE_SSL=false

go run ./cmd/bioctl ref    --name reference --length 50000
go run ./cmd/bioctl reads  --ref-name reference --n 5000 --out testdata/reads.fastq
go run ./cmd/bioctl submit --url http://localhost:8080 --name run1 testdata/reads.fastq
go run ./cmd/bioctl status --url http://localhost:8080 --id <ID> --wait
go run ./cmd/bioctl get    --id <ID> --out testdata/result.tsv
```

---

## Observability

```bash
make obs-up     # adds Prometheus (:9090), Grafana (:3000), Tempo (traces)
```

Open Grafana at <http://localhost:3000> (anonymous admin) → the **BioStream**
dashboard shows request rate, latency, reads aligned/s, shard outcomes and
completions. With the observability stack up, services export traces to Tempo —
a single sample's journey is one trace spanning ingestion → NATS → validation →
dispatcher → workers → results.

---

## Kubernetes

```bash
make k8s-render                 # render the dev overlay (kustomize)
kubectl apply -k deploy/k8s/overlays/dev    # kind/k3d: app + in-cluster deps
```

In Kubernetes the dispatcher runs with `RUNNER=kubernetes` and creates an
**Indexed Job** per sample (one pod per shard, `JOB_COMPLETION_INDEX` → shard
index). Build and load the worker image first (e.g. `kind load docker-image
biostream/worker:latest`). The `prod` overlay adds restricted Pod Security, two
replicas per service and a Prometheus `ServiceMonitor`.

---

## Project layout

```
cmd/            service entrypoints (ingestion, validation, dispatcher, worker, results) + bioctl CLI
internal/       per-service application logic
pkg/
  bio/          FASTQ parsing, reference k-mer index, seed-and-extend aligner, shard planner  (no deps)
  domain/       core types: Sample, Shard, events, lifecycle
  config/       12-factor env configuration
  log/          slog logger (trace-correlated via a hook)
  obs/          OpenTelemetry tracing + Prometheus RED/business metrics
  httpx/        HTTP server, middleware (request-id, recover, tracing, metrics), health
  objstore/     S3/MinIO client: streaming upload + ranged GET
  events/       NATS JetStream: publish (dedup + trace), durable consume (retry/poison)
  store/        PostgreSQL (pgx) + migrations + repositories
deploy/k8s/     Kustomize base + dev/prod overlays
observability/  Prometheus, alerts, Grafana dashboards, Tempo
build/          multi-stage distroless Dockerfile
```

## Make targets

Run `make help` for the full list. Highlights: `test`, `cover`, `vet`, `lint`,
`build`, `dev-up`/`dev-down`, `e2e`, `obs-up`/`obs-down`, `k8s-render`/`k8s-deploy`.

## Design notes

Two deliberate choices keep the project fully reproducible with no external
toolchain (both detailed in [`ARCHITECTURE.md`](ARCHITECTURE.md)):

- **Worker progress is reported over HTTP** (not gRPC), so there is no `protoc`
  build dependency. Durable completion still flows as a NATS event.
- **Sharding uses ranged reads over plain (uncompressed) FASTQ**, the real
  random-access pattern; BGZF/gzip block indexing is left as an exercise.

The alignment algorithm is a genuine but **pedagogical** seed-and-extend aligner
(k-mer seeding + ungapped extension) implemented in `pkg/bio` — real CPU-bound
work, deterministic, and dependency-free (it is not BWA).
