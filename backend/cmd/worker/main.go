package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/compute"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

const defaultPollInterval = 500 * time.Millisecond

func main() {
	enginePath := flag.String("engine", "build/engine/quantforge-engine", "native engine binary")
	root := flag.String("artifacts", "build/artifacts", "shared local artifact root")
	prune := flag.Bool("prune", false, "list old unreferenced artifacts while the runtime is stopped")
	applyPrune := flag.Bool("apply-prune", false, "remove listed artifacts when used with -prune")
	threads := flag.Uint("threads", 2, "native worker threads per process, between 1 and 4")
	idlePoll := flag.Duration("idle-poll", defaultPollInterval, "delay before polling an empty queue again")
	flag.Parse()
	if *idlePoll < 50*time.Millisecond || *idlePoll > 5*time.Second {
		log.Fatal("idle-poll must be between 50ms and 5s")
	}
	if *threads < 1 || *threads > 4 {
		log.Fatal("threads must be between 1 and 4")
	}
	artifacts, err := storage.Open(*root)
	if err != nil {
		log.Fatal(err)
	}
	if *applyPrune && !*prune {
		log.Fatal("-apply-prune requires -prune")
	}
	runtimeLock, err := artifacts.LockRuntime(*prune)
	if err != nil {
		log.Fatal(err)
	}
	defer runtimeLock.Close()
	queue := scheduler.NewPostgres()
	if *prune {
		referenced, err := queue.Referenced(context.Background())
		if err != nil {
			log.Fatal(err)
		}
		removed, err := artifacts.Prune(referenced, time.Now().Add(-time.Hour), *applyPrune)
		if err != nil {
			log.Fatal(err)
		}
		for _, hash := range removed {
			log.Print(hash)
		}
		return
	}

	workerLock, err := artifacts.LockWorker()
	if err != nil {
		log.Fatal(err)
	}
	defer workerLock.Close()
	engine, err := compute.OpenEngine(*enginePath, uint32(*threads))
	if err != nil {
		log.Fatal(err)
	}
	engine.WorkRoot = *root
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	worker := compute.Worker{Queue: queue, Artifacts: artifacts, Runner: engine, Logger: logger}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for ctx.Err() == nil {
		err := worker.Step(ctx)
		if err == nil {
			continue
		}
		if !errors.Is(err, scheduler.ErrMissing) && !errors.Is(err, scheduler.ErrStale) && ctx.Err() == nil {
			logger.ErrorContext(ctx, "worker_step_failed")
		}
		delay := defaultPollInterval
		if errors.Is(err, scheduler.ErrMissing) {
			delay = *idlePoll
		}
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
	}
}
