package scenarios

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/hraparla06/QuantForge/backend/internal/compute"
	"github.com/hraparla06/QuantForge/backend/internal/research"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type failSecond struct {
	engine Native
	calls  int
}

func (f *failSecond) Run(ctx context.Context, data []byte, expected string) ([]byte, string, error) {
	f.calls++
	if f.calls == 2 {
		return nil, "", errors.New("injected stress worker failure")
	}
	return f.engine.Run(ctx, data, expected)
}

func TestNativeEvidenceScenarioAndRetry(t *testing.T) {
	_, here, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(here), "../../.."))
	python := filepath.Join(root, ".venv", "bin", "python")
	enginePath := os.Getenv("QF_TEST_ENGINE")
	if _, err := os.Stat(python); err != nil || enginePath == "" {
		t.Skip("requires local Python and built engine")
	}
	engine, err := compute.OpenEngine(enginePath, 2)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	worker := research.Worker{Python: python, ModuleRoot: filepath.Join(root, "research"), Artifacts: evidence}
	rss, err := os.ReadFile(filepath.Join(root, "testdata", "scenario", "issuer.xml"))
	if err != nil {
		t.Fatal(err)
	}
	baseJSON, err := os.ReadFile(filepath.Join(root, "testdata", "scenario", "baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	var base Baseline
	if err = json.Unmarshal(baseJSON, &base); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	unstable := &failSecond{engine: engine}
	if _, err := Fixture(ctx, rss, base, worker, unstable, artifacts); err == nil || unstable.calls != 2 {
		t.Fatalf("worker failure was not exercised: %v", err)
	}
	first, err := Fixture(ctx, rss, base, worker, engine, artifacts)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Fixture(ctx, rss, base, worker, engine, artifacts)
	if err != nil || first != second || first.Previous.Thesis == first.Current.Thesis {
		t.Fatalf("retry or thesis revision is not immutable: %+v %+v %v", first, second, err)
	}
	prior, err := research.LoadReport(evidence, first.Previous.Report)
	if err != nil || prior.Thesis != first.Previous.Thesis {
		t.Fatalf("prior record changed: %v", err)
	}
	payload, err := artifacts.Get(first.Report)
	var report Report
	if err != nil || json.Unmarshal(payload, &report) != nil || report.DeltaES <= 0 ||
		report.Baseline.Engine != report.Scenario.Engine || report.Plan.Research != first.Current.Report {
		t.Fatalf("unexpected joint report: %+v %v", report, err)
	}
}
