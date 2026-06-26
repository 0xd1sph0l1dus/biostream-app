// Package ingestion is the public façade: it streams uploaded FASTQ files into
// object storage, records the sample and kicks off the pipeline, and serves
// read-only status and result endpoints.
package ingestion

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/biostream/biostream/pkg/domain"
	"github.com/biostream/biostream/pkg/events"
	"github.com/biostream/biostream/pkg/objstore"
	"github.com/biostream/biostream/pkg/store"
)

// Service implements ingestion use cases.
type Service struct {
	samples    *store.SampleRepo
	shards     *store.ShardRepo
	obj        *objstore.Client
	events     *events.Bus
	defaultRef string
	presignTTL time.Duration
}

// NewService builds the ingestion service.
func NewService(samples *store.SampleRepo, shards *store.ShardRepo, obj *objstore.Client, bus *events.Bus, defaultRef string, presignTTL time.Duration) *Service {
	return &Service{samples: samples, shards: shards, obj: obj, events: bus, defaultRef: defaultRef, presignTTL: presignTTL}
}

// Create streams the FASTQ body to object storage, records the sample and
// publishes sample.uploaded. The body is streamed (multipart upload) so large
// files never sit fully in memory.
func (s *Service) Create(ctx context.Context, name, ref string, body io.Reader) (*domain.Sample, error) {
	id := domain.NewID()
	if name == "" {
		name = id
	}
	if ref == "" {
		ref = s.defaultRef
	}
	inputKey := objstore.InputKey(id)
	refKey := objstore.RefKey(ref)

	if err := s.obj.PutStream(ctx, inputKey, body, -1, "text/plain; charset=utf-8"); err != nil {
		return nil, fmt.Errorf("store input: %w", err)
	}

	sample := &domain.Sample{
		ID:       id,
		Name:     name,
		Status:   domain.SampleUploaded,
		InputKey: inputKey,
		RefKey:   refKey,
	}
	if err := s.samples.Create(ctx, sample); err != nil {
		return nil, err
	}
	if err := s.events.Publish(ctx, domain.SubjectSampleUploaded, id, domain.SampleUploadedEvent{
		SampleID: id, Name: name, InputKey: inputKey, RefKey: refKey,
	}); err != nil {
		return nil, err
	}
	return sample, nil
}

// Get returns a sample with its shards.
func (s *Service) Get(ctx context.Context, id string) (*domain.Sample, []domain.Shard, error) {
	sample, err := s.samples.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	shards, err := s.shards.ListBySample(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return sample, shards, nil
}

// List returns recent samples.
func (s *Service) List(ctx context.Context, limit int) ([]domain.Sample, error) {
	return s.samples.List(ctx, limit)
}

// ResultURL returns a presigned download URL once the sample is completed.
func (s *Service) ResultURL(ctx context.Context, id string) (string, error) {
	sample, err := s.samples.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if sample.Status != domain.SampleCompleted || sample.ResultKey == "" {
		return "", ErrNotReady
	}
	return s.obj.PresignedGet(ctx, sample.ResultKey, s.presignTTL)
}

// ErrNotReady is returned when a result is requested before completion.
var ErrNotReady = fmt.Errorf("result not ready")
