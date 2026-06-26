// Command dispatcher consumes validated samples, persists their shard plan and
// schedules alignment work via the configured runner (local or Kubernetes).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/biostream/biostream/internal/dispatcher"
	"github.com/biostream/biostream/internal/worker"
	"github.com/biostream/biostream/pkg/domain"
	"github.com/biostream/biostream/pkg/events"
	"github.com/biostream/biostream/pkg/httpx"
	"github.com/biostream/biostream/pkg/log"
	"github.com/biostream/biostream/pkg/objstore"
	"github.com/biostream/biostream/pkg/obs"
	"github.com/biostream/biostream/pkg/store"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "dispatcher error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := dispatcher.LoadConfig()
	if err != nil {
		return err
	}
	logger := log.New(log.Config{Level: cfg.Log.Level, Format: cfg.Log.Format, Service: "dispatcher", Version: version})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdown, err := obs.SetupTracing(ctx, cfg.OTel, "dispatcher", version)
	if err != nil {
		return err
	}
	defer func() { _ = shutdown(context.Background()) }()

	db, err := store.Connect(ctx, cfg.Postgres)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}

	bus, err := events.Connect(cfg.NATS)
	if err != nil {
		return err
	}
	defer bus.Close()
	bus.Logger = logger
	if err := bus.EnsureStream(ctx); err != nil {
		return err
	}

	obj, err := objstore.New(cfg.S3)
	if err != nil {
		return err
	}
	if err := obj.EnsureBucket(ctx); err != nil {
		return err
	}

	samples := store.NewSampleRepo(db)
	shards := store.NewShardRepo(db)

	var runner dispatcher.Runner
	switch cfg.RunnerType {
	case "kubernetes":
		runner, err = dispatcher.NewK8sRunner(cfg)
		if err != nil {
			return err
		}
	default:
		reporter := worker.NewHTTPReporter(cfg.ResultsURL, logger)
		runner = dispatcher.NewLocalRunner(obj, bus, reporter, cfg.LocalConcurrency, cfg.AlignK, cfg.MinIdentity, logger)
	}
	logger.Info("runner selected", "runner", runner.Name())

	svc := dispatcher.NewService(samples, shards, obj, bus, runner, logger)
	stopConsume, err := bus.Consume(ctx, "dispatcher", domain.SubjectSampleValidated, svc.HandleValidated)
	if err != nil {
		return err
	}
	defer stopConsume()

	health := httpx.NewHealth()
	health.Register("postgres", db.Ping)
	health.Register("object-store", obj.Ping)
	health.Register("nats", func(context.Context) error {
		if bus.Healthy() {
			return nil
		}
		return fmt.Errorf("nats disconnected")
	})

	srv := httpx.NewServer(cfg.HTTP, httpx.NewRouter("dispatcher", logger, health), logger)
	logger.Info("dispatcher started")
	return srv.Run(ctx)
}
