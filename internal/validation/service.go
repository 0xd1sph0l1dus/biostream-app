// Package validation parses an uploaded FASTQ, computes its shard plan (byte
// ranges) and writes a manifest, so the dispatcher can fan the work out.
package validation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/biostream/biostream/pkg/bio"
	"github.com/biostream/biostream/pkg/domain"
	"github.com/biostream/biostream/pkg/events"
	"github.com/biostream/biostream/pkg/objstore"
	"github.com/biostream/biostream/pkg/obs"
	"github.com/biostream/biostream/pkg/store"
)

// Service implements validation.
type Service struct {
	samples       *store.SampleRepo
	obj           *objstore.Client
	events        *events.Bus
	readsPerShard int
	log           *slog.Logger
}

// NewService builds the validation service.
func NewService(samples *store.SampleRepo, obj *objstore.Client, bus *events.Bus, readsPerShard int, log *slog.Logger) *Service {
	if readsPerShard <= 0 {
		readsPerShard = 1000
	}
	return &Service{samples: samples, obj: obj, events: bus, readsPerShard: readsPerShard, log: log}
}

// HandleUploaded reacts to a sample.uploaded event.
func (s *Service) HandleUploaded(ctx context.Context, subject string, data []byte) error {
	var ev domain.SampleUploadedEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		obs.EventsConsumed.WithLabelValues("validation", subject, "term").Inc()
		return fmt.Errorf("%w: unmarshal uploaded event: %v", events.ErrPermanent, err)
	}

	sample, err := s.samples.Get(ctx, ev.SampleID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			obs.EventsConsumed.WithLabelValues("validation", subject, "term").Inc()
			return fmt.Errorf("%w: sample %s not found", events.ErrPermanent, ev.SampleID)
		}
		return err
	}
	// Idempotency: skip if already past validation.
	switch sample.Status {
	case domain.SampleValidated, domain.SampleAligning, domain.SampleMerging, domain.SampleCompleted:
		obs.EventsConsumed.WithLabelValues("validation", subject, "ack").Inc()
		return nil
	}

	if err := s.samples.UpdateStatus(ctx, ev.SampleID, domain.SampleValidating, ""); err != nil {
		return err
	}

	rc, err := s.obj.Get(ctx, ev.InputKey)
	if err != nil {
		return fmt.Errorf("open input: %w", err) // transient: retry
	}
	defer rc.Close()

	plan, err := bio.PlanShards(rc, s.readsPerShard)
	if err != nil {
		return s.fail(ctx, subject, ev.SampleID, fmt.Sprintf("invalid FASTQ: %v", err))
	}
	if plan.TotalReads == 0 {
		return s.fail(ctx, subject, ev.SampleID, "FASTQ contains no reads")
	}

	manifest, err := json.Marshal(plan)
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	manifestKey := objstore.ManifestKey(ev.SampleID)
	if err := s.obj.PutBytes(ctx, manifestKey, manifest, "application/json"); err != nil {
		return fmt.Errorf("store manifest: %w", err)
	}
	if err := s.samples.SetValidated(ctx, ev.SampleID, plan.TotalReads, len(plan.Shards), manifestKey); err != nil {
		return err
	}
	if err := s.events.Publish(ctx, domain.SubjectSampleValidated, ev.SampleID, domain.SampleValidatedEvent{
		SampleID:    ev.SampleID,
		ReadCount:   plan.TotalReads,
		InputKey:    ev.InputKey,
		RefKey:      ev.RefKey,
		ManifestKey: manifestKey,
	}); err != nil {
		return err
	}

	obs.EventsConsumed.WithLabelValues("validation", subject, "ack").Inc()
	s.log.InfoContext(ctx, "sample validated",
		"sample", ev.SampleID, "reads", plan.TotalReads, "shards", len(plan.Shards))
	return nil
}

// fail marks the sample failed, emits sample.failed and terminates the message
// (the input is permanently invalid, so retrying would not help).
func (s *Service) fail(ctx context.Context, subject, sampleID, reason string) error {
	_ = s.samples.UpdateStatus(ctx, sampleID, domain.SampleFailed, reason)
	_ = s.events.Publish(ctx, domain.SubjectSampleFailed, sampleID, domain.SampleFailedEvent{
		SampleID: sampleID, Stage: "validation", Reason: reason,
	})
	obs.EventsConsumed.WithLabelValues("validation", subject, "term").Inc()
	s.log.WarnContext(ctx, "sample validation failed", "sample", sampleID, "reason", reason)
	return fmt.Errorf("%w: %s", events.ErrPermanent, reason)
}
