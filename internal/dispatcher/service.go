// Package dispatcher consumes validated samples, persists their shard plan and
// schedules the alignment work through a pluggable Runner (local or Kubernetes).
package dispatcher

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

// Service holds the dispatcher's collaborators.
type Service struct {
	samples *store.SampleRepo
	shards  *store.ShardRepo
	obj     *objstore.Client
	events  *events.Bus
	runner  Runner
	log     *slog.Logger
}

// NewService builds the dispatcher service.
func NewService(samples *store.SampleRepo, shards *store.ShardRepo, obj *objstore.Client, bus *events.Bus, runner Runner, log *slog.Logger) *Service {
	return &Service{samples: samples, shards: shards, obj: obj, events: bus, runner: runner, log: log}
}

// HandleValidated reacts to a sample.validated event.
func (s *Service) HandleValidated(ctx context.Context, subject string, data []byte) error {
	var ev domain.SampleValidatedEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		obs.EventsConsumed.WithLabelValues("dispatcher", subject, "term").Inc()
		return fmt.Errorf("%w: unmarshal validated event: %v", events.ErrPermanent, err)
	}

	sample, err := s.samples.Get(ctx, ev.SampleID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			obs.EventsConsumed.WithLabelValues("dispatcher", subject, "term").Inc()
			return fmt.Errorf("%w: sample %s not found", events.ErrPermanent, ev.SampleID)
		}
		return err
	}

	// Idempotency: if we already moved past validation, ack and move on.
	switch sample.Status {
	case domain.SampleAligning, domain.SampleMerging, domain.SampleCompleted:
		obs.EventsConsumed.WithLabelValues("dispatcher", subject, "ack").Inc()
		return nil
	}

	manifest, err := s.obj.GetBytes(ctx, ev.ManifestKey)
	if err != nil {
		return fmt.Errorf("load manifest: %w", err)
	}
	var plan bio.ShardPlan
	if err := json.Unmarshal(manifest, &plan); err != nil {
		obs.EventsConsumed.WithLabelValues("dispatcher", subject, "term").Inc()
		return fmt.Errorf("%w: parse manifest: %v", events.ErrPermanent, err)
	}
	if len(plan.Shards) == 0 {
		obs.EventsConsumed.WithLabelValues("dispatcher", subject, "term").Inc()
		return fmt.Errorf("%w: empty shard plan", events.ErrPermanent)
	}

	shards := make([]domain.Shard, 0, len(plan.Shards))
	for _, sr := range plan.Shards {
		shards = append(shards, domain.Shard{
			ID:         domain.NewID(),
			SampleID:   sample.ID,
			Index:      sr.Index,
			Status:     domain.ShardPending,
			ByteStart:  sr.ByteStart,
			ByteEnd:    sr.ByteEnd,
			ReadStart:  sr.ReadStart,
			ReadEnd:    sr.ReadEnd,
			TotalReads: sr.Reads,
		})
	}
	if err := s.shards.BulkCreate(ctx, shards); err != nil {
		return err
	}
	if err := s.samples.UpdateStatus(ctx, sample.ID, domain.SampleAligning, ""); err != nil {
		return err
	}

	if err := s.runner.Run(ctx, *sample, plan); err != nil {
		obs.EventsConsumed.WithLabelValues("dispatcher", subject, "nak").Inc()
		return fmt.Errorf("schedule alignment: %w", err)
	}

	if err := s.events.Publish(ctx, domain.SubjectAlignmentDispatched, sample.ID, domain.AlignmentDispatchedEvent{
		SampleID:   sample.ID,
		ShardCount: len(plan.Shards),
		Runner:     s.runner.Name(),
	}); err != nil {
		return err
	}

	obs.EventsConsumed.WithLabelValues("dispatcher", subject, "ack").Inc()
	s.log.InfoContext(ctx, "alignment dispatched",
		"sample", sample.ID, "shards", len(plan.Shards), "runner", s.runner.Name())
	return nil
}
