package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDashboardRoutes(t *testing.T) {
	assets, reports := t.TempDir(), t.TempDir()
	for path, value := range map[string]string{filepath.Join(assets, "index.html"): "dashboard", filepath.Join(reports, "dashboard-data.json"): "{}", filepath.Join(reports, "private.json"): "secret"} {
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	handler := Dashboard(NewHandler(), assets, reports)
	for route, want := range map[string]int{"/": 200, "/dashboard-data.json": 200, "/private.json": 404, "/healthz": 200} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", route, nil))
		if response.Code != want {
			t.Fatalf("%s: got %d want %d", route, response.Code, want)
		}
	}
}
