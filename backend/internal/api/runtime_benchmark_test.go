package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

func BenchmarkAPIHandler(b *testing.B) {
	artifacts, err := storage.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	hash, err := artifacts.Put([]byte(`{"schema_version":1,"mean_terminal_wealth":1.02}`))
	if err != nil {
		b.Fatal(err)
	}
	queue := completedRunQueue{run: scheduler.Job{RunID: "fixture", Status: "succeeded", ResultHash: hash}}
	handler := NewRuntimeHandler(queue, artifacts)
	for _, route := range []struct {
		name string
		path string
	}{
		{"health", "/healthz"},
		{"completed_run", "/api/v1/runs/fixture"},
	} {
		b.Run(route.name, func(b *testing.B) {
			b.ReportAllocs()
			const capacity = 2048
			samples := make([]time.Duration, capacity)
			count := 0
			for b.Loop() {
				request := httptest.NewRequest(http.MethodGet, route.path, nil)
				response := httptest.NewRecorder()
				start := time.Now()
				handler.ServeHTTP(response, request)
				samples[count%capacity] = time.Since(start)
				count++
				if response.Code != http.StatusOK {
					b.Fatalf("HTTP %d: %s", response.Code, response.Body)
				}
			}
			samples = samples[:min(count, capacity)]
			slices.Sort(samples)
			for _, percentile := range []struct {
				rank int
				unit string
			}{{50, "p50-ns"}, {95, "p95-ns"}} {
				index := (len(samples)*percentile.rank+99)/100 - 1
				b.ReportMetric(float64(samples[index].Nanoseconds()), percentile.unit)
			}
		})
	}
}
