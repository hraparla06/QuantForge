package research

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

func TestPostgresResearchFilters(t *testing.T) {
	if os.Getenv("QF_TEST_POSTGRES") != "1" {
		t.Skip("requires migrated disposable PostgreSQL")
	}
	search := Search{SQL: scheduler.NewPostgres()}
	snapshot := strings.Repeat("d", 64)
	data := []byte(`{"version":1,"snapshot_sha256":"` + snapshot + `","documents":[
		{"id":"applicable","instrument":"SYN","known_at":"2024-01-01T15:00:00Z","published_at":"2024-01-01T15:00:00Z","text":"revenue margin"},
		{"id":"future","instrument":"SYN","known_at":"2025-01-01T15:00:00Z","published_at":"2024-01-01T15:00:00Z","text":"revenue margin"},
		{"id":"different","instrument":"OTHER","known_at":"2024-01-01T15:00:00Z","published_at":"2024-01-01T15:00:00Z","text":"revenue margin"}]}`)
	for range 2 {
		if _, err := search.Index(context.Background(), data); err != nil {
			t.Fatal(err)
		}
	}
	output, err := search.Find(context.Background(), snapshot, "SYN", time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), "revenue", 8)
	var records []struct {
		ID string `json:"id"`
	}
	if err != nil || json.Unmarshal(output, &records) != nil || len(records) != 1 || records[0].ID != "applicable" {
		t.Fatalf("point-in-time search: %s %v", output, err)
	}
}
