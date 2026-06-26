package dispatcher

import (
	"context"
	"log/slog"
	"sync"

	"github.com/biostream/biostream/internal/worker"
	"github.com/biostream/biostream/pkg/bio"
	"github.com/biostream/biostream/pkg/domain"
	"github.com/biostream/biostream/pkg/events"
	"github.com/biostream/biostream/pkg/objstore"
)

// LocalRunner aligns shards with a bounded goroutine pool in the dispatcher
// process. It is meant for local development (docker-compose), where there is
// no Kubernetes API, and exercises the exact same worker code as production.
type LocalRunner struct {
	obj         *objstore.Client
	events      *events.Bus
	reporter    worker.ProgressReporter
	concurrency int
	alignK      int
	minIdentity float64
	log         *slog.Logger
}

// NewLocalRunner builds a local runner.
func NewLocalRunner(obj *objstore.Client, bus *events.Bus, reporter worker.ProgressReporter, concurrency, alignK int, minIdentity float64, log *slog.Logger) *LocalRunner {
	if concurrency <= 0 {
		concurrency = 4
	}
	return &LocalRunner{
		obj: obj, events: bus, reporter: reporter,
		concurrency: concurrency, alignK: alignK, minIdentity: minIdentity, log: log,
	}
}

// Name implements Runner.
func (r *LocalRunner) Name() string { return "local" }

// Run builds the shared aligner then launches a background pool; it returns once
// the work is scheduled so the dispatcher can ack the triggering event.
func (r *LocalRunner) Run(ctx context.Context, sample domain.Sample, plan bio.ShardPlan) error {
	aligner, err := worker.BuildAligner(ctx, r.obj, sample.RefKey, r.alignK, r.minIdentity)
	if err != nil {
		return err
	}
	deps := worker.Deps{
		Obj:      r.obj,
		Aligner:  aligner,
		Events:   r.events,
		Reporter: r.reporter,
		Service:  "dispatcher-local",
		Log:      r.log,
	}
	// Detach from the handler's lifetime but keep trace values for correlation.
	bg := context.WithoutCancel(ctx)
	go r.runPool(bg, sample, plan, deps)
	return nil
}

func (r *LocalRunner) runPool(ctx context.Context, sample domain.Sample, plan bio.ShardPlan, deps worker.Deps) {
	sem := make(chan struct{}, r.concurrency)
	var wg sync.WaitGroup
	for _, sr := range plan.Shards {
		sem <- struct{}{}
		wg.Add(1)
		go func(sr bio.ShardRange) {
			defer wg.Done()
			defer func() { <-sem }()
			spec := worker.SpecFromRange(sample.ID, sample.RefKey, sr)
			if err := worker.Run(ctx, deps, spec); err != nil {
				r.log.ErrorContext(ctx, "local shard run failed",
					"sample", sample.ID, "index", sr.Index, "error", err)
			}
		}(sr)
	}
	wg.Wait()
	r.log.InfoContext(ctx, "local alignment finished", "sample", sample.ID, "shards", len(plan.Shards))
}
