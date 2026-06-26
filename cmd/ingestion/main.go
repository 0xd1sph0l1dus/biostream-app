// Command ingestion runs the public façade service.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/biostream/biostream/internal/ingestion"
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
		fmt.Fprintln(os.Stderr, "ingestion error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := ingestion.LoadConfig()
	if err != nil {
		return err
	}
	logger := log.New(log.Config{Level: cfg.Log.Level, Format: cfg.Log.Format, Service: "ingestion", Version: version})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdown, err := obs.SetupTracing(ctx, cfg.OTel, "ingestion", version)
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

	svc := ingestion.NewService(store.NewSampleRepo(db), store.NewShardRepo(db), obj, bus, cfg.DefaultRef, cfg.PresignTTL)
	handler := ingestion.NewHandler(svc)

	health := httpx.NewHealth()
	health.Register("postgres", db.Ping)
	health.Register("object-store", obj.Ping)
	health.Register("nats", func(context.Context) error {
		if bus.Healthy() {
			return nil
		}
		return fmt.Errorf("nats disconnected")
	})

	router := httpx.NewRouter("ingestion", logger, health)
	handler.Routes(router)

	srv := httpx.NewServer(cfg.HTTP, router, logger)
	logger.Info("ingestion started")
	return srv.Run(ctx)
}
