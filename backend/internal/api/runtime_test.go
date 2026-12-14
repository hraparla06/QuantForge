package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type queueStub struct {
	scheduler.Queue
	hash string
}

func (q *queueStub) Submit(_ context.Context, _, _, hash string) (scheduler.Job, error) {
	if q.hash != "" && q.hash != hash {
		return scheduler.Job{}, scheduler.ErrConflict
	}
	q.hash = hash
	return scheduler.Job{ID: "job", RunID: "run", InputHash: hash, Status: "queued"}, nil
}

func TestAsyncSubmission(t *testing.T) {
	artifacts, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler := NewRuntimeHandler(&queueStub{}, artifacts)
	body := `{"schema_version":1,"annual_drift":[0.05],"annual_covariance":[[0.04]],"weights":[1],"paths":10,"steps":2,"seed":42}`
	post := func(key, payload string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/simulations", strings.NewReader(payload))
		request.Header.Set("Idempotency-Key", key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	for _, request := range []struct {
		key, payload string
		status       int
	}{
		{"", body, 400}, {"same", body, 202}, {"same", "\n" + body, 202},
		{"same", strings.Replace(body, "42", "43", 1), 409},
		{"bad", body + "{}", 400},
		{"bad", strings.Replace(body, ",\"seed\":42", "", 1), 400},
		{"bad", strings.Replace(body, "\"seed\":42", "\"seed\":42,\"seed\":43", 1), 400}, {"bad", strings.Repeat(" ", 65537) + body, 413},
	} {
		response := post(request.key, request.payload)
		if response.Code != request.status {
			t.Fatalf("got %d, want %d: %s", response.Code, request.status, response.Body)
		}
		if response.Code == 202 {
			var job scheduler.Job
			if err := json.Unmarshal(response.Body.Bytes(), &job); err != nil || job.RunID != "run" {
				t.Fatalf("invalid accepted response: %s", response.Body)
			}
		}
	}
}

type completedRunQueue struct {
	scheduler.Queue
	run scheduler.Job
}

func (q completedRunQueue) Run(context.Context, string) (scheduler.Job, error) {
	return q.run, nil
}

func TestRunRejectsCorruptReportUntilRestored(t *testing.T) {
	root := t.TempDir()
	artifacts, err := storage.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	report := []byte(`{"schema_version":1}`)
	hash, err := artifacts.Put(report)
	if err != nil {
		t.Fatal(err)
	}
	queue := completedRunQueue{run: scheduler.Job{RunID: "run", Status: "succeeded", ResultHash: hash}}
	handler := NewRuntimeHandler(queue, artifacts)
	for _, check := range []struct {
		bytes  []byte
		status int
		want   string
	}{
		{[]byte(`{"schema_version":999}`), http.StatusServiceUnavailable, `{"code":"artifact_unavailable"}`},
		{report, http.StatusOK, `"result":{"schema_version":1}`},
	} {
		if err := os.WriteFile(filepath.Join(root, hash), check.bytes, 0600); err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/runs/run", nil))
		if response.Code != check.status || !strings.Contains(response.Body.String(), check.want) {
			t.Fatalf("got HTTP %d: %s", response.Code, response.Body)
		}
	}
}

func TestMutationLogsCorrelateWithoutRequestData(t *testing.T) {
	artifacts, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	handler := NewLoggedRuntimeHandler(&queueStub{}, artifacts, slog.New(slog.NewJSONHandler(&logs, nil)))
	body := `{"schema_version":1,"annual_drift":[0.05],"annual_covariance":[[0.04]],"weights":[1],"paths":10,"steps":2,"seed":941128}`
	ids := make(map[string]bool)
	for range 2 {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/simulations?private-query", strings.NewReader(body))
		request.Header.Set("Idempotency-Key", "private-key")
		request.Header.Set("X-Request-ID", "private-client-id")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		id := response.Header().Get("X-Request-ID")
		if response.Code != http.StatusAccepted || id == "" || id == "private-client-id" || ids[id] {
			t.Fatalf("unexpected response: status=%d id=%q", response.Code, id)
		}
		ids[id] = true
	}
	if strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), "941128") {
		t.Fatal("mutation logs included request data")
	}
	decoder := json.NewDecoder(&logs)
	for range 2 {
		var record map[string]any
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		id, _ := record["request_id"].(string)
		if !ids[id] || record["operation"] != "submit" || record["job_id"] != "job" || record["run_id"] != "run" {
			t.Fatalf("unexpected mutation log: %v", record)
		}
		delete(ids, id)
	}
}
