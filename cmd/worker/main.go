// Command worker aligns a single shard and exits. It is the container image run
// by Kubernetes Indexed Jobs; a non-zero exit makes the pod fail so the Job
// controller retries it (backoffLimit).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/biostream/biostream/internal/worker"
	"github.com/biostream/biostream/pkg/events"
	"github.com/biostream/biostream/pkg/log"
	"github.com/biostream/biostream/pkg/objstore"
	"github.com/biostream/biostream/pkg/obs"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := worker.LoadConfig()
	if err != nil {
		return err
	}
	logger := log.New(log.Config{Level: cfg.Log.Level, Format: cfg.Log.Format, Service: "worker", Version: version})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdown, err := obs.SetupTracing(ctx, cfg.OTel, "worker", version)
	if err != nil {
		return err
	}
	defer func() { _ = shutdown(context.Background()) }()

	obj, err := objstore.New(cfg.S3)
	if err != nil {
		return err
	}
	bus, err := events.Connect(cfg.NATS)
	if err != nil {
		return err
	}
	defer bus.Close()
	bus.Logger = logger

	aligner, err := worker.BuildAligner(ctx, obj, cfg.RefKey, cfg.AlignK, cfg.MinIdentity)
	if err != nil {
		return err
	}
	spec, err := worker.LoadShardSpec(ctx, obj, cfg.SampleID, cfg.RefKey, cfg.ShardIndex)
	if err != nil {
		return err
	}

	deps := worker.Deps{
		Obj:      obj,
		Aligner:  aligner,
		Events:   bus,
		Reporter: worker.NewHTTPReporter(cfg.ResultsURL, logger),
		Service:  "worker",
		Log:      logger,
	}
	logger.InfoContext(ctx, "worker starting", "sample", cfg.SampleID, "index", cfg.ShardIndex)
	return worker.Run(ctx, deps, spec)
}
