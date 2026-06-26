// Package results aggregates shard outcomes: it tracks progress, and once every
// shard of a sample is done it merges the per-shard outputs into a final result.
package results

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"

	"github.com/biostream/biostream/pkg/domain"
	"github.com/biostream/biostream/pkg/events"
	"github.com/biostream/biostream/pkg/objstore"
	"github.com/biostream/biostream/pkg/obs"
	"github.com/biostream/biostream/pkg/store"
	"github.com/go-chi/chi/v5"
)

// Service implements results aggregation.
type Service struct {
	samples *store.SampleRepo
	shards  *store.ShardRepo
	obj     *objstore.Client
	events  *events.Bus
	log     *slog.Logger
	locks   sync.Map // sampleID -> *sync.Mutex
}

// NewService builds the results service.
func NewService(samples *store.SampleRepo, shards *store.ShardRepo, obj *objstore.Client, bus *events.Bus, log *slog.Logger) *Service {
	return &Service{samples: samples, shards: shards, obj: obj, events: bus, log: log}
}

func (s *Service) lockFor(sampleID string) *sync.Mutex {
	v, _ := s.locks.LoadOrStore(sampleID, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// HandleShardCompleted reacts to a shard.completed event.
func (s *Service) HandleShardCompleted(ctx context.Context, subject string, data []byte) error {
	var ev domain.ShardCompletedEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		obs.EventsConsumed.WithLabelValues("results", subject, "term").Inc()
		return fmt.Errorf("%w: unmarshal completed event: %v", events.ErrPermanent, err)
	}
	mu := s.lockFor(ev.SampleID)
	mu.Lock()
	defer mu.Unlock()

	if err := s.shards.MarkCompleted(ctx, ev.SampleID, ev.ShardIndex, ev.ResultKey, ev.TotalReads, ev.MappedReads); err != nil {
		return err
	}
	obs.EventsConsumed.WithLabelValues("results", subject, "ack").Inc()
	return s.maybeFinish(ctx, ev.SampleID)
}

// HandleShardFailed reacts to a shard.failed event.
func (s *Service) HandleShardFailed(ctx context.Context, subject string, data []byte) error {
	var ev domain.ShardFailedEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		obs.EventsConsumed.WithLabelValues("results", subject, "term").Inc()
		return fmt.Errorf("%w: unmarshal failed event: %v", events.ErrPermanent, err)
	}
	mu := s.lockFor(ev.SampleID)
	mu.Lock()
	defer mu.Unlock()

	if err := s.shards.MarkFailed(ctx, ev.SampleID, ev.ShardIndex, ev.Reason); err != nil {
		return err
	}
	obs.EventsConsumed.WithLabelValues("results", subject, "ack").Inc()
	return s.maybeFinish(ctx, ev.SampleID)
}

// maybeFinish merges results (or fails the sample) once all shards are terminal.
// The per-sample lock plus the ClaimMerge CAS guarantee the merge runs once.
func (s *Service) maybeFinish(ctx context.Context, sampleID string) error {
	shards, err := s.shards.ListBySample(ctx, sampleID)
	if err != nil {
		return err
	}
	done, _, failed := domain.AllShardsTerminal(shards)
	if !done {
		return nil
	}
	if failed > 0 {
		return s.samples.UpdateStatus(ctx, sampleID, domain.SampleFailed,
			fmt.Sprintf("%d shard(s) failed", failed))
	}

	claimed, err := s.samples.ClaimMerge(ctx, sampleID)
	if err != nil {
		return err
	}
	if !claimed {
		return nil // already merged or being merged
	}
	return s.merge(ctx, sampleID, shards)
}

// merge concatenates per-shard TSV outputs into one result object.
func (s *Service) merge(ctx context.Context, sampleID string, shards []domain.Shard) error {
	sample, err := s.samples.Get(ctx, sampleID)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	var mapped int64
	for i, sh := range shards {
		data, err := s.obj.GetBytes(ctx, sh.ResultKey)
		if err != nil {
			_ = s.samples.UpdateStatus(ctx, sampleID, domain.SampleFailed,
				fmt.Sprintf("merge: read shard %d: %v", sh.Index, err))
			return fmt.Errorf("merge read shard %d: %w", sh.Index, err)
		}
		if i == 0 {
			buf.Write(data) // keep header from first shard
		} else {
			buf.Write(stripHeader(data))
		}
		mapped += sh.MappedReads
	}

	resultKey := objstore.ResultKey(sampleID)
	if err := s.obj.PutBytes(ctx, resultKey, buf.Bytes(), "text/tab-separated-values"); err != nil {
		_ = s.samples.UpdateStatus(ctx, sampleID, domain.SampleFailed, "merge: write result: "+err.Error())
		return fmt.Errorf("merge write result: %w", err)
	}
	if err := s.samples.SetCompleted(ctx, sampleID, resultKey, mapped); err != nil {
		return err
	}
	obs.SamplesCompleted.Inc()
	s.log.InfoContext(ctx, "sample completed", "sample", sampleID, "reads", sample.ReadCount, "mapped", mapped)
	return s.events.Publish(ctx, domain.SubjectResultsReady, sampleID, domain.ResultsReadyEvent{
		SampleID: sampleID, ResultKey: resultKey, ReadCount: sample.ReadCount, MappedReads: mapped,
	})
}

func stripHeader(data []byte) []byte {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return data[i+1:]
	}
	return nil
}

// Routes mounts the internal progress endpoint used by workers.
func (s *Service) Routes(r chi.Router) {
	r.Post("/internal/v1/samples/{id}/shards/{index}/progress", s.handleProgress)
}

func (s *Service) handleProgress(w http.ResponseWriter, r *http.Request) {
	sampleID := chi.URLParam(r, "id")
	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil {
		http.Error(w, "bad index", http.StatusBadRequest)
		return
	}
	var p struct {
		Done  int64 `json:"done"`
		Total int64 `json:"total"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	if err := s.shards.UpdateProgress(r.Context(), sampleID, index, p.Done); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
