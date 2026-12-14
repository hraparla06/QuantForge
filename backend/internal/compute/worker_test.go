package compute

import (
	"context"
	"errors"
	"testing"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type stubLeases struct {
	scheduler.Leases
	job       scheduler.Job
	completed string
	failure   string
	stale     bool
}

func (s *stubLeases) Claim(context.Context) (scheduler.Job, error) { return s.job, nil }

func (s *stubLeases) Complete(_ context.Context, job scheduler.Job, hash, _ string) error {
	if s.stale || job.Attempt != s.job.Attempt {
		return scheduler.ErrStale
	}
	s.completed = hash
	return nil
}

func (s *stubLeases) Fail(_ context.Context, _ scheduler.Job, failure string, _ bool) error {
	s.failure = failure
	return nil
}

type runnerFunc func(context.Context, []byte, string) ([]byte, string, error)

func (f runnerFunc) Run(ctx context.Context, data []byte, expected string) ([]byte, string, error) {
	return f(ctx, data, expected)
}

func TestWorkerUsesSnapshotAndFencedPublication(t *testing.T) {
	artifacts, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	input, err := artifacts.Put([]byte("snapshot"))
	if err != nil {
		t.Fatal(err)
	}
	queue := &stubLeases{job: scheduler.Job{InputHash: input, Scope: "replay:id:engine", Attempt: 2}}
	worker := Worker{Queue: queue, Artifacts: artifacts, Runner: runnerFunc(func(_ context.Context, data []byte, expected string) ([]byte, string, error) {
		if string(data) != "snapshot" || expected != "engine" {
			t.Fatalf("wrong snapshot or engine requirement: %q %q", data, expected)
		}
		return []byte("report"), "engine", nil
	})}
	if err := worker.Step(context.Background()); err != nil {
		t.Fatal(err)
	}
	result, err := artifacts.Get(queue.completed)
	if err != nil || string(result) != "report" {
		t.Fatalf("wrong published result: %q %v", result, err)
	}
	queue.stale = true
	queue.completed = ""
	if err := worker.Step(context.Background()); !errors.Is(err, scheduler.ErrStale) || queue.completed != "" {
		t.Fatalf("stale attempt published: %v", err)
	}
	queue.job.InputHash = "unreadable"
	if err := worker.Step(context.Background()); err != nil || queue.failure != "snapshot_unavailable" {
		t.Fatalf("corrupt input was not recorded: %s %v", queue.failure, err)
	}
}
