package scheduler

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPostgresQueue(t *testing.T) {
	if os.Getenv("QF_TEST_POSTGRES") != "1" {
		t.Skip("requires disposable migrated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	queue := NewPostgres()
	if err := queue.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	const count = 8
	jobs := make(chan Job, count)
	failures := make(chan error, count)
	var group sync.WaitGroup
	for range count {
		group.Go(func() {
			job, err := queue.Submit(ctx, "simulate", "pg-idempotency-test", hash)
			if err != nil {
				failures <- err
				return
			}
			jobs <- job
		})
	}
	group.Wait()
	close(jobs)
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	var original Job
	for job := range jobs {
		if original.ID != "" && job.ID != original.ID {
			t.Fatal("concurrent retries yielded different job IDs")
		}
		original = job
	}
	if _, err := queue.Submit(ctx, "simulate", "pg-idempotency-test", strings.Repeat("b", 64)); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflicting payload: %v", err)
	}
	first, err := queue.Claim(ctx)
	if err != nil || first.ID != original.ID || first.Attempt != 1 {
		t.Fatalf("first attempt: %+v %v", first, err)
	}
	if err := queue.Renew(ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.query(ctx, "UPDATE quantforge.jobs SET lease_until=clock_timestamp()-interval '10 seconds' WHERE id::text="+sqlText(first.ID)); err != nil {
		t.Fatal(err)
	}
	second, err := queue.Claim(ctx)
	if err != nil || second.ID != first.ID || second.Attempt != 2 {
		t.Fatalf("reclaimed attempt: %+v %v", second, err)
	}
	if err := queue.Complete(ctx, first, hash, hash); !errors.Is(err, ErrStale) {
		t.Fatalf("stale attempt published: %v", err)
	}
	var finishErr, cancelErr error
	group.Go(func() { finishErr = queue.Complete(ctx, second, hash, hash) })
	group.Go(func() { _, cancelErr = queue.Cancel(ctx, second.ID) })
	group.Wait()
	if cancelErr != nil {
		t.Fatal(cancelErr)
	}
	final, err := queue.Run(ctx, original.RunID)
	if err != nil {
		t.Fatal(err)
	}
	switch final.Status {
	case "succeeded":
		if finishErr != nil || final.ResultHash != hash {
			t.Fatal("success lost its artifact pointer")
		}
	case "cancelled":
		if !errors.Is(finishErr, ErrStale) || final.ResultHash != "" {
			t.Fatal("cancelled attempt published")
		}
	default:
		t.Fatal(fmt.Sprintf("unexpected terminal status %q", final.Status))
	}

	unavailable := &Postgres{argv: []string{"/nonexistent/psql"}}
	if unavailable.Ping(ctx) == nil || queue.Ping(ctx) != nil {
		t.Fatal("database failure or recovery was not observable")
	}
}
