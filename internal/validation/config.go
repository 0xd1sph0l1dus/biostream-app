package validation

import "github.com/biostream/biostream/pkg/config"

// Config is the validation service configuration.
type Config struct {
	HTTP          config.HTTP
	S3            config.S3
	NATS          config.NATS
	Postgres      config.Postgres
	OTel          config.OTel
	Log           config.Log
	ReadsPerShard int
}

// LoadConfig reads validation configuration from the environment.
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
		HTTP:          config.HTTPFromEnv(":8080"),
		S3:            s3,
		NATS:          config.NATSFromEnv(),
		Postgres:      pg,
		OTel:          config.OTelFromEnv(),
		Log:           config.LogFromEnv(),
		ReadsPerShard: config.Int("READS_PER_SHARD", 1000),
	}, nil
}
