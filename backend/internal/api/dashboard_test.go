package api

import (
	"encoding/json"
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

func TestGeneratedDashboard(t *testing.T) {
	root := os.Getenv("QF_TEST_DASHBOARD_ROOT")
	if root == "" {
		t.Skip("run make test-dashboard to test generated reports")
	}
	handler := Dashboard(NewHandler(), filepath.Join(root, "frontend"), filepath.Join(root, "build"))
	for _, route := range []string{"/", "/dashboard.js", "/dashboard.css", "/dashboard-data.json"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", route, nil))
		if response.Code != 200 || response.Body.Len() == 0 {
			t.Fatalf("%s: status %d, %d bytes", route, response.Code, response.Body.Len())
		}
		if route != "/dashboard-data.json" {
			continue
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("dashboard reports cache policy: %q", got)
		}
		var sections map[string]json.RawMessage
		if err := json.Unmarshal(response.Body.Bytes(), &sections); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"portfolio", "backtest", "research", "scenario", "benchmark"} {
			if section := sections[name]; len(section) == 0 || string(section) == "null" {
				t.Errorf("dashboard report is missing %s", name)
			}
		}
	}
}
