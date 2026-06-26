package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/biostream/biostream/pkg/bio"
	"github.com/biostream/biostream/pkg/objstore"
)

// BuildAligner loads a reference FASTA from object storage and builds the k-mer
// index once. The resulting aligner is safe to share across shards.
func BuildAligner(ctx context.Context, obj *objstore.Client, refKey string, k int, minIdentity float64) (*bio.Aligner, error) {
	data, err := obj.GetBytes(ctx, refKey)
	if err != nil {
		return nil, fmt.Errorf("load reference %s: %w", refKey, err)
	}
	ref, err := bio.ReadFASTA(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse reference: %w", err)
	}
	return bio.NewAligner(bio.BuildIndex(ref, k), minIdentity), nil
}

// LoadShardSpec reads the sample's manifest and resolves the byte range for the
// given shard index (used by the Kubernetes worker, which only knows its index).
func LoadShardSpec(ctx context.Context, obj *objstore.Client, sampleID, refKey string, index int) (ShardSpec, error) {
	data, err := obj.GetBytes(ctx, objstore.ManifestKey(sampleID))
	if err != nil {
		return ShardSpec{}, fmt.Errorf("load manifest: %w", err)
	}
	var plan bio.ShardPlan
	if err := json.Unmarshal(data, &plan); err != nil {
		return ShardSpec{}, fmt.Errorf("parse manifest: %w", err)
	}
	for _, sr := range plan.Shards {
		if sr.Index == index {
			return SpecFromRange(sampleID, refKey, sr), nil
		}
	}
	return ShardSpec{}, fmt.Errorf("shard index %d not found in manifest", index)
}
