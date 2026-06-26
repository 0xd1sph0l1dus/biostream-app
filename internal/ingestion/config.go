package ingestion

import (
	"time"

	"github.com/biostream/biostream/pkg/config"
)

// Config is the ingestion service configuration.
type Config struct {
	HTTP       config.HTTP
	S3         config.S3
	NATS       config.NATS
	Postgres   config.Postgres
	OTel       config.OTel
	Log        config.Log
	DefaultRef string
	PresignTTL time.Duration
}

// LoadConfig reads ingestion configuration from the environment.
func LoadConfig() (Config, error) {
	pg, err := config.PostgresFromEnv()
	if err != nil {
		return Config{}, err
	}
	s3, err := config.S3FromEnv()
	if err != nil {
		return Config{}, err
	}
	return Config{
		HTTP:       config.HTTPFromEnv(":8080"),
		S3:         s3,
		NATS:       config.NATSFromEnv(),
		Postgres:   pg,
		OTel:       config.OTelFromEnv(),
		Log:        config.LogFromEnv(),
		DefaultRef: config.String("DEFAULT_REF", "reference"),
		PresignTTL: config.Duration("PRESIGN_TTL", 15*time.Minute),
	}, nil
}
