package compute

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type Runner interface {
	Run(context.Context, []byte, string) ([]byte, string, error)
}

type Worker struct {
	Queue     scheduler.Leases
	Artifacts *storage.Artifacts
	Runner    Runner
}

func (w Worker) Step(ctx context.Context) error {
	job, err := w.Queue.Claim(ctx)
	if err != nil {
		return err
	}
	input, err := w.Artifacts.Get(job.InputHash)
	if err != nil {
		return w.Queue.Fail(ctx, job, "snapshot_unavailable", !errors.Is(err, storage.ErrCorrupt) && !errors.Is(err, os.ErrNotExist))
	}
	expected := ""
	if strings.HasPrefix(job.Scope, "replay:") || strings.HasPrefix(job.Scope, "scenario:") {
		expected = job.Scope[strings.LastIndexByte(job.Scope, ':')+1:]
	}
	attempt, cancel := context.WithCancel(ctx)
	defer cancel()
	heartbeat := make(chan error, 1)
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-attempt.Done():
				heartbeat <- nil
				return
			case <-tick.C:
				if err := w.Queue.Renew(attempt, job); err != nil && attempt.Err() == nil {
					cancel()
					heartbeat <- err
					return
				}
			}
		}
	}()
	data, engine, runErr := w.Runner.Run(attempt, input, expected)
	cancel()
	if err := <-heartbeat; err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if runErr != nil {
		switch {
		case errors.Is(runErr, ErrRejected):
			return w.Queue.Fail(ctx, job, "invalid_model", false)
		case errors.Is(runErr, ErrEngineMismatch):
			return w.Queue.Fail(ctx, job, "engine_version_unavailable", false)
		default:
			return w.Queue.Fail(ctx, job, "compute_failed", true)
		}
	}
	hash, err := w.Artifacts.Put(data)
	if err != nil {
		return w.Queue.Fail(ctx, job, "artifact_write_failed", true)
	}
	return w.Queue.Complete(ctx, job, hash, engine)
}
