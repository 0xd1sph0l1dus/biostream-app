// Command validation runs the FASTQ validation / sharding consumer.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/biostream/biostream/internal/validation"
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
		fmt.Fprintln(os.Stderr, "validation error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := validation.LoadConfig()
	if err != nil {
		return err
	}
	logger := log.New(log.Config{Level: cfg.Log.Level, Format: cfg.Log.Format, Service: "validation", Version: version})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdown, err := obs.SetupTracing(ctx, cfg.OTel, "validation", version)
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

	svc := validation.NewService(store.NewSampleRepo(db), obj, bus, cfg.ReadsPerShard, logger)
	stopConsume, err := bus.Consume(ctx, "validation", domain.SubjectSampleUploaded, svc.HandleUploaded)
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

	srv := httpx.NewServer(cfg.HTTP, httpx.NewRouter("validation", logger, health), logger)
	logger.Info("validation started", "reads_per_shard", cfg.ReadsPerShard)
	return srv.Run(ctx)
}
