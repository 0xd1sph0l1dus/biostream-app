package worker

import (
	"fmt"
	"os"
	"strconv"

	"github.com/biostream/biostream/pkg/config"
)

// Config is the environment configuration for a worker Job pod.
type Config struct {
	SampleID    string
	ShardIndex  int
	RefKey      string
	ResultsURL  string
	AlignK      int
	MinIdentity float64
	S3          config.S3
	NATS        config.NATS
	OTel        config.OTel
	Log         config.Log
}

// LoadConfig reads worker configuration from the environment. The shard index
// comes from SHARD_INDEX or, in a Kubernetes Indexed Job, JOB_COMPLETION_INDEX.
func LoadConfig() (Config, error) {
	sampleID, err := config.Require("SAMPLE_ID")
	if err != nil {
		return Config{}, err
	}
	refKey, err := config.Require("REF_KEY")
	if err != nil {
		return Config{}, err
	}
	idxStr := config.String("SHARD_INDEX", os.Getenv("JOB_COMPLETION_INDEX"))
	if idxStr == "" {
		return Config{}, fmt.Errorf("missing SHARD_INDEX or JOB_COMPLETION_INDEX")
	}
	idx, err := strconv.Atoi(idxStr)
	if err != nil {
		return Config{}, fmt.Errorf("invalid shard index %q: %w", idxStr, err)
	}
	s3, err := config.S3FromEnv()
	if err != nil {
		return Config{}, err
	}
	return Config{
		SampleID:    sampleID,
		ShardIndex:  idx,
		RefKey:      refKey,
		ResultsURL:  config.String("RESULTS_URL", "http://results:8080"),
		AlignK:      config.Int("ALIGN_K", 14),
		MinIdentity: config.Float("ALIGN_MIN_IDENTITY", 0.7),
		S3:          s3,
		NATS:        config.NATSFromEnv(),
		OTel:        config.OTelFromEnv(),
		Log:         config.LogFromEnv(),
	}, nil
}
