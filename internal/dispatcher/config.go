package dispatcher

import "github.com/biostream/biostream/pkg/config"

// Config is the dispatcher's environment configuration.
type Config struct {
	HTTP     config.HTTP
	S3       config.S3
	NATS     config.NATS
	Postgres config.Postgres
	OTel     config.OTel
	Log      config.Log

	// Runner selection and shared alignment parameters.
	RunnerType       string // "local" | "kubernetes"
	LocalConcurrency int
	ResultsURL       string
	AlignK           int
	MinIdentity      float64

	// Kubernetes runner settings.
	K8sNamespace       string
	WorkerImage        string
	WorkerParallelism  int32
	WorkerBackoffLimit int32
	ServiceAccount     string
	EnvConfigMap       string
	EnvSecret          string
}

// LoadConfig reads the dispatcher configuration from the environment.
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
		HTTP:               config.HTTPFromEnv(":8080"),
		S3:                 s3,
		NATS:               config.NATSFromEnv(),
		Postgres:           pg,
		OTel:               config.OTelFromEnv(),
		Log:                config.LogFromEnv(),
		RunnerType:         config.String("RUNNER", "local"),
		LocalConcurrency:   config.Int("LOCAL_CONCURRENCY", 4),
		ResultsURL:         config.String("RESULTS_URL", "http://results:8080"),
		AlignK:             config.Int("ALIGN_K", 14),
		MinIdentity:        config.Float("ALIGN_MIN_IDENTITY", 0.7),
		K8sNamespace:       config.String("K8S_NAMESPACE", "biostream"),
		WorkerImage:        config.String("WORKER_IMAGE", "biostream/worker:latest"),
		WorkerParallelism:  int32(config.Int("WORKER_PARALLELISM", 4)),
		WorkerBackoffLimit: int32(config.Int("WORKER_BACKOFF_LIMIT", 3)),
		ServiceAccount:     config.String("WORKER_SERVICE_ACCOUNT", "biostream-worker"),
		EnvConfigMap:       config.String("WORKER_ENV_CONFIGMAP", "biostream-config"),
		EnvSecret:          config.String("WORKER_ENV_SECRET", "biostream-secrets"),
	}, nil
}
