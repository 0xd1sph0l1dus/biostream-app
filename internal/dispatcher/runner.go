package dispatcher

import (
	"context"

	"github.com/biostream/biostream/pkg/bio"
	"github.com/biostream/biostream/pkg/domain"
)

// Runner schedules the alignment of a sample's shards. Implementations decide
// where the work runs (in-process goroutines vs Kubernetes Jobs) but share the
// same worker code, so results are identical.
type Runner interface {
	// Run schedules all shards. It must return quickly: the actual alignment
	// happens asynchronously (a goroutine pool, or pods scheduled by k8s).
	Run(ctx context.Context, sample domain.Sample, plan bio.ShardPlan) error
	// Name identifies the runner in events and logs.
	Name() string
}
