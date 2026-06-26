package domain

// JetStream stream definition. A single stream captures the whole pipeline;
// each service binds a durable consumer to the subjects it cares about.
const (
	StreamName     = "BIOSTREAM"
	StreamSubjects = "biostream.>"
)

// Event subjects, one per pipeline transition.
const (
	SubjectSampleUploaded      = "biostream.sample.uploaded"
	SubjectSampleValidated     = "biostream.sample.validated"
	SubjectSampleFailed        = "biostream.sample.failed"
	SubjectAlignmentDispatched = "biostream.alignment.dispatched"
	SubjectShardCompleted      = "biostream.shard.completed"
	SubjectShardFailed         = "biostream.shard.failed"
	SubjectResultsReady        = "biostream.results.ready"
)

// SampleUploadedEvent is emitted by the ingestion service once a FASTQ object
// has been stored.
type SampleUploadedEvent struct {
	SampleID string `json:"sample_id"`
	Name     string `json:"name"`
	InputKey string `json:"input_key"`
	RefKey   string `json:"ref_key"`
}

// SampleValidatedEvent is emitted by the validation service once the FASTQ has
// been parsed and a shard plan written.
type SampleValidatedEvent struct {
	SampleID    string `json:"sample_id"`
	ReadCount   int64  `json:"read_count"`
	InputKey    string `json:"input_key"`
	RefKey      string `json:"ref_key"`
	ManifestKey string `json:"manifest_key"`
}

// SampleFailedEvent is emitted when a sample cannot proceed.
type SampleFailedEvent struct {
	SampleID string `json:"sample_id"`
	Stage    string `json:"stage"`
	Reason   string `json:"reason"`
}

// AlignmentDispatchedEvent is emitted by the dispatcher once shard work has
// been scheduled.
type AlignmentDispatchedEvent struct {
	SampleID   string `json:"sample_id"`
	ShardCount int    `json:"shard_count"`
	Runner     string `json:"runner"`
}

// ShardCompletedEvent is emitted by a worker when it finishes a shard.
type ShardCompletedEvent struct {
	SampleID    string `json:"sample_id"`
	ShardIndex  int    `json:"shard_index"`
	ResultKey   string `json:"result_key"`
	TotalReads  int64  `json:"total_reads"`
	MappedReads int64  `json:"mapped_reads"`
}

// ShardFailedEvent is emitted by a worker when a shard cannot be processed.
type ShardFailedEvent struct {
	SampleID   string `json:"sample_id"`
	ShardIndex int    `json:"shard_index"`
	Reason     string `json:"reason"`
}

// ResultsReadyEvent is emitted by the results service once all shards are merged.
type ResultsReadyEvent struct {
	SampleID    string `json:"sample_id"`
	ResultKey   string `json:"result_key"`
	ReadCount   int64  `json:"read_count"`
	MappedReads int64  `json:"mapped_reads"`
}
