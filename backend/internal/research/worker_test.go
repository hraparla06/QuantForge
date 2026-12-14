package research

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

func TestWorkerFixtureArchivedDeterministically(t *testing.T) {
	_, here, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(here), "../../.."))
	python := filepath.Join(root, ".venv", "bin", "python")
	if _, err := os.Stat(python); err != nil {
		t.Skip("run make bootstrap to create the Python environment")
	}
	data, err := os.ReadFile(filepath.Join(root, "testdata", "intelligence", "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	worker := Worker{Python: python, ModuleRoot: filepath.Join(root, "research"), Artifacts: artifacts}
	first, err := worker.Run(context.Background(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := worker.Run(context.Background(), data, "")
	if err != nil || first != second {
		t.Fatalf("changed immutable receipt: %+v %+v %v", first, second, err)
	}
	revised, err := worker.Run(context.Background(), data, first.Report)
	if err != nil || revised.Thesis == first.Thesis || revised.Snapshot != first.Snapshot {
		t.Fatalf("revision did not link to the prior thesis: %+v %v", revised, err)
	}
	report, err := artifacts.Get(revised.Report)
	if err != nil || !bytes.Contains(report, []byte(first.Thesis)) {
		t.Fatalf("prior identity missing: %v", err)
	}
}
