package scenarios

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/compute"
	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
	"github.com/hraparla06/QuantForge/backend/internal/research"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

func TestScenarioPostgresIntegration(t *testing.T) {
	if os.Getenv("QF_TEST_POSTGRES") != "1" {
		t.Skip("requires migrated disposable PostgreSQL")
	}
	_, here, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(here), "../../.."))
	python := filepath.Join(root, ".venv", "bin", "python")
	enginePath := os.Getenv("QF_TEST_ENGINE")
	if _, err := os.Stat(python); err != nil || enginePath == "" {
		t.Skip("requires bootstrap and make engine for the end-to-end test")
	}
	if _, err := os.Stat(enginePath); err != nil {
		t.Skip("requires make engine for the end-to-end test")
	}
	native, err := compute.OpenEngine(enginePath, 2)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db := scheduler.NewPostgres()
	artifacts, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := Store{SQL: db, Queue: db, Artifacts: artifacts}
	if err = service.Watch(ctx, "SYN", true); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	revision, err := (marketdata.Revision{Instrument: marketdata.Instrument{ID: "SYN", Currency: "USD", Calendar: "XNYS"},
		Provider: "fixture", ProviderID: "issuer", ProviderRevision: "r1", Kind: "news", Series: "guidance",
		Effective: "2024-03-01", Known: now, Published: now, SourceURL: "https://issuer.example/release",
		Value: map[string]string{"title": "Guidance revenue FY2024 changed from 100 to 120 USD million."}}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	market := marketdata.Store{SQL: db}
	if count, err := market.Import(ctx, strings.Repeat("a", 64), []marketdata.Revision{revision}); err != nil || count != 1 {
		t.Fatalf("imported %d events: %v", count, err)
	}
	for range 10 {
		next, err := market.ClaimEvent(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err = market.Deliver(ctx, next); err != nil {
			t.Fatal(err)
		}
		if next.ID == revision.ID {
			break
		}
	}
	got, err := service.Delivered(ctx, revision.ID)
	if err != nil || got.ID != revision.ID {
		t.Fatalf("research inbox: %+v %v", got, err)
	}
	watch, err := service.WatchEvents(ctx, "SYN")
	if err != nil || !strings.Contains(string(watch), revision.ID) {
		t.Fatalf("watchlist: %s %v", watch, err)
	}
	if err = service.Watch(ctx, "SYN", false); err != nil {
		t.Fatal(err)
	}
	watch, err = service.WatchEvents(ctx, "SYN")
	if err != nil || string(watch) != "[]" {
		t.Fatalf("disabled watchlist: %s %v", watch, err)
	}

	base := Baseline{Assets: []string{"SYN"}, Simulation: scheduler.Request{SchemaVersion: 1,
		AnnualDrift: []float64{.07}, AnnualCovariance: [][]float64{{.04}}, Weights: []float64{1}, Paths: 1000, Steps: 10, Seed: 42}}
	researchFiles, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	researcher := research.Worker{Python: python, ModuleRoot: filepath.Join(root, "research"), Artifacts: researchFiles}
	receipt, err := service.AnalyzeDelivered(ctx, researcher, got.ID, now, "")
	if err != nil {
		t.Fatal(err)
	}
	cached := researcher
	cached.Python = "/invalid/python"
	duplicate, err := service.AnalyzeDelivered(ctx, cached, got.ID, now, "")
	if err != nil || duplicate != receipt {
		t.Fatalf("analysis did not reuse the immutable receipt: %v", err)
	}
	evidence, err := research.LoadReport(researchFiles, receipt.Report)
	if err != nil {
		t.Fatal(err)
	}
	plan, altered, err := Prepare(evidence, base, Assumption{Author: "test", Confirmed: true, DriftShockBPS: -100})
	if err != nil {
		t.Fatal(err)
	}
	plan, err = BindEngine(plan, native.ID())
	if err != nil {
		t.Fatal(err)
	}
	var pairs [2]Pair
	var failures [2]error
	var group sync.WaitGroup
	for i := range pairs {
		group.Go(func() { pairs[i], failures[i] = service.Enqueue(ctx, plan, altered) })
	}
	group.Wait()
	if failures[0] != nil || failures[1] != nil || pairs[0] != pairs[1] {
		t.Fatalf("duplicate scheduling: %+v %v", pairs, failures)
	}
	first, err := db.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Query(ctx, "UPDATE quantforge.jobs SET lease_until=clock_timestamp()-interval '20 seconds',available_at=clock_timestamp()-interval '1 hour' WHERE id::text="+scheduler.SQLText(first.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Complete(ctx, first, strings.Repeat("a", 64), native.ID()); !errors.Is(err, scheduler.ErrStale) {
		t.Fatalf("stale publication: %v", err)
	}
	worker := compute.Worker{Queue: db, Artifacts: artifacts, Runner: native}
	for range 2 {
		if err = worker.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	recovered, err := db.Job(ctx, first.ID)
	if err != nil || recovered.Attempt != first.Attempt+1 || recovered.Status != "succeeded" {
		t.Fatalf("recovered job: %+v %v", recovered, err)
	}
	digest, report, err := service.Collect(ctx, plan.ID)
	if err != nil || report.Baseline.RunID == report.Scenario.RunID {
		t.Fatalf("collect: %+v %v", report, err)
	}
	repeat, again, err := service.Collect(ctx, plan.ID)
	a, _ := json.Marshal(report)
	b, _ := json.Marshal(again)
	if err != nil || digest != repeat || string(a) != string(b) {
		t.Fatal("changed collected report")
	}
}
