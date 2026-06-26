package objstore

import "fmt"

// Object key layout. Keeping the scheme in one place lets every service agree
// on where inputs, manifests, shard outputs and final results live.

// InputKey is the uploaded FASTQ for a sample.
func InputKey(sampleID string) string {
	return fmt.Sprintf("samples/%s/input.fastq", sampleID)
}

// ManifestKey is the JSON shard plan written by validation.
func ManifestKey(sampleID string) string {
	return fmt.Sprintf("samples/%s/manifest.json", sampleID)
}

// ShardResultKey is the per-shard alignment output (TSV).
func ShardResultKey(sampleID string, index int) string {
	return fmt.Sprintf("samples/%s/shards/%05d.tsv", sampleID, index)
}

// ResultKey is the merged final alignment output (TSV).
func ResultKey(sampleID string) string {
	return fmt.Sprintf("samples/%s/result.tsv", sampleID)
}

// RefKey is a reference genome FASTA object.
func RefKey(name string) string {
	return fmt.Sprintf("references/%s.fasta", name)
}
