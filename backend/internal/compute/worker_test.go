package compute

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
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
	retry     bool
}

func (s *stubLeases) Claim(context.Context) (scheduler.Job, error) { return s.job, nil }

func (s *stubLeases) Complete(_ context.Context, job scheduler.Job, hash, _ string) error {
	if s.stale || job.Attempt != s.job.Attempt {
		return scheduler.ErrStale
	}
	s.completed = hash
	return nil
}

func (s *stubLeases) Fail(_ context.Context, _ scheduler.Job, failure string, retry bool) error {
	s.failure = failure
	s.retry = retry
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

func TestWorkerRetriesAfterArtifactWriteFailure(t *testing.T) {
	root := t.TempDir()
	artifacts, err := storage.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	input, err := artifacts.Put([]byte("snapshot"))
	if err != nil {
		t.Fatal(err)
	}
	report := []byte("report")
	hash := fmt.Sprintf("%x", sha256.Sum256(report))
	path := filepath.Join(root, hash)
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	queue := &stubLeases{job: scheduler.Job{InputHash: input, Attempt: 1}}
	worker := Worker{Queue: queue, Artifacts: artifacts, Runner: runnerFunc(func(context.Context, []byte, string) ([]byte, string, error) {
		return report, "engine", nil
	})}
	if err := worker.Step(context.Background()); err != nil || queue.failure != "artifact_write_failed" || !queue.retry || queue.completed != "" {
		t.Fatalf("failed write: failure=%q retry=%t published=%q err=%v", queue.failure, queue.retry, queue.completed, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	queue.job.Attempt++
	if err := worker.Step(context.Background()); err != nil || queue.completed != hash {
		t.Fatalf("retry: published=%q err=%v", queue.completed, err)
	}
	if data, err := artifacts.Get(hash); err != nil || string(data) != string(report) {
		t.Fatalf("published report: %q %v", data, err)
	}
}

func TestWorkerLogsAttemptWithoutPayloads(t *testing.T) {
	artifacts, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	input, err := artifacts.Put([]byte("private holdings"))
	if err != nil {
		t.Fatal(err)
	}
	queue := &stubLeases{job: scheduler.Job{ID: "fixture-job", RunID: "fixture-run", InputHash: input, Attempt: 2}}
	var output bytes.Buffer
	worker := Worker{
		Queue: queue, Artifacts: artifacts,
		Logger: slog.New(slog.NewJSONHandler(&output, nil)),
		Runner: runnerFunc(func(context.Context, []byte, string) ([]byte, string, error) {
			return nil, "", errors.New("private engine diagnostics")
		}),
	}
	if err := worker.Step(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "private") || strings.Contains(output.String(), input) {
		t.Fatal("worker log included private data")
	}
	decoder := json.NewDecoder(&output)
	for _, event := range []string{"job_claimed", "job_failed"} {
		var record map[string]any
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		if record["msg"] != event || record["job_id"] != "fixture-job" || record["run_id"] != "fixture-run" || record["attempt"] != float64(2) {
			t.Fatalf("unexpected event: %v", record)
		}
		if event == "job_failed" && (record["failure"] != "compute_failed" || record["retry_eligible"] != true) {
			t.Fatalf("unexpected failure: %v", record)
		}
	}
}
