// Package domain holds the core business types shared by every BioStream
// service: samples, shards and the events that flow between services. It has no
// dependency on infrastructure (DB, S3, NATS) so it can be imported anywhere.
package domain

import "time"

// SampleStatus is the lifecycle state of a sequencing sample.
type SampleStatus string

const (
	SampleUploaded   SampleStatus = "uploaded"
	SampleValidating SampleStatus = "validating"
	SampleValidated  SampleStatus = "validated"
	SampleAligning   SampleStatus = "aligning"
	SampleMerging    SampleStatus = "merging"
	SampleCompleted  SampleStatus = "completed"
	SampleFailed     SampleStatus = "failed"
)

// Sample is a submitted FASTQ dataset and the result of its alignment pipeline.
type Sample struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Status      SampleStatus `json:"status"`
	InputKey    string       `json:"input_key"`
	RefKey      string       `json:"ref_key"`
	ManifestKey string       `json:"manifest_key,omitempty"`
	ResultKey   string       `json:"result_key,omitempty"`
	ReadCount   int64        `json:"read_count"`
	ShardCount  int          `json:"shard_count"`
	MappedReads int64        `json:"mapped_reads"`
	Error       string       `json:"error,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// ShardStatus is the lifecycle state of a single alignment shard.
type ShardStatus string

const (
	ShardPending   ShardStatus = "pending"
	ShardRunning   ShardStatus = "running"
	ShardCompleted ShardStatus = "completed"
	ShardFailed    ShardStatus = "failed"
)

// Shard is one unit of parallel alignment work: a byte range of the input
// FASTQ that a single worker aligns independently.
type Shard struct {
	ID          string      `json:"id"`
	SampleID    string      `json:"sample_id"`
	Index       int         `json:"index"`
	Status      ShardStatus `json:"status"`
	ByteStart   int64       `json:"byte_start"`
	ByteEnd     int64       `json:"byte_end"`
	ReadStart   int64       `json:"read_start"`
	ReadEnd     int64       `json:"read_end"`
	TotalReads  int64       `json:"total_reads"`
	DoneReads   int64       `json:"done_reads"`
	MappedReads int64       `json:"mapped_reads"`
	ResultKey   string      `json:"result_key,omitempty"`
	Attempt     int         `json:"attempt"`
	Error       string      `json:"error,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// SampleProgress returns the fraction of reads processed across all shards.
func SampleProgress(shards []Shard) float64 {
	var total, done int64
	for _, s := range shards {
		total += s.TotalReads
		done += s.DoneReads
	}
	if total == 0 {
		return 0
	}
	return float64(done) / float64(total)
}

// AllShardsTerminal reports whether every shard has reached a terminal state,
// and how many completed vs failed.
func AllShardsTerminal(shards []Shard) (done bool, completed, failed int) {
	for _, s := range shards {
		switch s.Status {
		case ShardCompleted:
			completed++
		case ShardFailed:
			failed++
		}
	}
	return completed+failed == len(shards) && len(shards) > 0, completed, failed
}
