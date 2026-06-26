// Command results runs the aggregation consumers and the internal progress API.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/biostream/biostream/internal/results"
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
		fmt.Fprintln(os.Stderr, "results error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := results.LoadConfig()
	if err != nil {
		return err
	}
	logger := log.New(log.Config{Level: cfg.Log.Level, Format: cfg.Log.Format, Service: "results", Version: version})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdown, err := obs.SetupTracing(ctx, cfg.OTel, "results", version)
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

	svc := results.NewService(store.NewSampleRepo(db), store.NewShardRepo(db), obj, bus, logger)

	stopCompleted, err := bus.Consume(ctx, "results-completed", domain.SubjectShardCompleted, svc.HandleShardCompleted)
	if err != nil {
		return err
	}
	defer stopCompleted()

	stopFailed, err := bus.Consume(ctx, "results-failed", domain.SubjectShardFailed, svc.HandleShardFailed)
	if err != nil {
		return err
	}
	defer stopFailed()

	health := httpx.NewHealth()
	health.Register("postgres", db.Ping)
	health.Register("object-store", obj.Ping)
	health.Register("nats", func(context.Context) error {
		if bus.Healthy() {
			return nil
		}
		return fmt.Errorf("nats disconnected")
	})

	router := httpx.NewRouter("results", logger, health)
	svc.Routes(router)

	srv := httpx.NewServer(cfg.HTTP, router, logger)
	logger.Info("results started")
	return srv.Run(ctx)
}
