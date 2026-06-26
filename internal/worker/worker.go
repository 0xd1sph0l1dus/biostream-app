// Package worker holds the CPU-bound alignment work for one shard. The exact
// same code path runs both as a Kubernetes Job pod (cmd/worker) and inside the
// dispatcher's local runner, so behaviour is identical in dev and production.
package worker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/biostream/biostream/pkg/bio"
	"github.com/biostream/biostream/pkg/domain"
	"github.com/biostream/biostream/pkg/events"
	"github.com/biostream/biostream/pkg/objstore"
	"github.com/biostream/biostream/pkg/obs"
)

// progressEvery controls how often a running worker reports progress.
const progressEvery = 2000

// Deps are the collaborators a worker needs. Aligner is prebuilt (the reference
// index is loaded once) and shared across shards in the local runner.
type Deps struct {
	Obj      *objstore.Client
	Aligner  *bio.Aligner
	Events   *events.Bus
	Reporter ProgressReporter
	Service  string
	Log      *slog.Logger
}

// ShardSpec is the self-contained description of one unit of work.
type ShardSpec struct {
	SampleID   string
	Index      int
	InputKey   string
	RefKey     string
	ByteStart  int64
	ByteEnd    int64
	TotalReads int64
}

// SpecFromRange builds a ShardSpec from a planned byte range.
func SpecFromRange(sampleID, refKey string, sr bio.ShardRange) ShardSpec {
	return ShardSpec{
		SampleID:   sampleID,
		Index:      sr.Index,
		InputKey:   objstore.InputKey(sampleID),
		RefKey:     refKey,
		ByteStart:  sr.ByteStart,
		ByteEnd:    sr.ByteEnd,
		TotalReads: sr.Reads,
	}
}

// ProcessShard fetches only the shard's byte range (ranged GET), aligns every
// read, writes the per-shard result and reports progress. It does not touch the
// database or publish events; Run wraps it with those side effects.
func ProcessShard(ctx context.Context, deps Deps, spec ShardSpec) (domain.ShardCompletedEvent, error) {
	start := time.Now()

	rc, err := deps.Obj.GetRange(ctx, spec.InputKey, spec.ByteStart, spec.ByteEnd)
	if err != nil {
		return domain.ShardCompletedEvent{}, err
	}
	defer rc.Close()

	fr := bio.NewReader(rc)
	als := make([]bio.Alignment, 0, spec.TotalReads)
	var processed int64
	for {
		rec, err := fr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return domain.ShardCompletedEvent{}, fmt.Errorf("parse shard %d: %w", spec.Index, err)
		}
		als = append(als, deps.Aligner.Align(rec.ID, rec.Seq))
		processed++
		if processed%progressEvery == 0 && deps.Reporter != nil {
			deps.Reporter.Report(ctx, spec.SampleID, spec.Index, processed, spec.TotalReads)
		}
	}

	var buf bytes.Buffer
	summary, err := bio.WriteAlignmentsTSV(&buf, als)
	if err != nil {
		return domain.ShardCompletedEvent{}, fmt.Errorf("serialize shard %d: %w", spec.Index, err)
	}
	resultKey := objstore.ShardResultKey(spec.SampleID, spec.Index)
	if err := deps.Obj.PutBytes(ctx, resultKey, buf.Bytes(), "text/tab-separated-values"); err != nil {
		return domain.ShardCompletedEvent{}, err
	}
	if deps.Reporter != nil {
		deps.Reporter.Report(ctx, spec.SampleID, spec.Index, processed, processed)
	}

	obs.ShardDuration.Observe(time.Since(start).Seconds())
	obs.ReadsAligned.Add(float64(processed))

	return domain.ShardCompletedEvent{
		SampleID:    spec.SampleID,
		ShardIndex:  spec.Index,
		ResultKey:   resultKey,
		TotalReads:  summary.Total,
		MappedReads: summary.Mapped,
	}, nil
}

// Run executes a shard and publishes the completion (or failure) event with a
// deduplication id so retries are idempotent.
func Run(ctx context.Context, deps Deps, spec ShardSpec) error {
	ev, err := ProcessShard(ctx, deps, spec)
	if err != nil {
		obs.ShardsProcessed.WithLabelValues(deps.Service, "failed").Inc()
		if deps.Log != nil {
			deps.Log.ErrorContext(ctx, "shard failed", "sample", spec.SampleID, "index", spec.Index, "error", err)
		}
		fe := domain.ShardFailedEvent{SampleID: spec.SampleID, ShardIndex: spec.Index, Reason: err.Error()}
		if perr := deps.Events.Publish(ctx, domain.SubjectShardFailed, msgID(spec)+"-f", fe); perr != nil {
			return errors.Join(err, perr)
		}
		return err
	}

	obs.ShardsProcessed.WithLabelValues(deps.Service, "completed").Inc()
	if err := deps.Events.Publish(ctx, domain.SubjectShardCompleted, msgID(spec), ev); err != nil {
		return err
	}
	if deps.Log != nil {
		deps.Log.InfoContext(ctx, "shard completed",
			"sample", spec.SampleID, "index", spec.Index, "total", ev.TotalReads, "mapped", ev.MappedReads)
	}
	return nil
}

func msgID(spec ShardSpec) string { return fmt.Sprintf("%s-%d", spec.SampleID, spec.Index) }
