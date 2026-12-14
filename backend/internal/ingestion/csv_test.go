package ingestion

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
)

func TestFixtureAmendment(t *testing.T) {
	initial, err := os.ReadFile("../../../testdata/market/initial.csv")
	if err != nil {
		t.Fatal(err)
	}
	correction, err := os.ReadFile("../../../testdata/market/correction.csv")
	if err != nil {
		t.Fatal(err)
	}
	old, err := CSV(strings.NewReader(string(initial)))
	if err != nil {
		t.Fatal(err)
	}
	newer, err := CSV(strings.NewReader(string(correction)))
	if err != nil {
		t.Fatal(err)
	}
	find := func(entries []marketdata.Revision, cutoff string, mode marketdata.Availability) string {
		timestamp, err := time.Parse(time.RFC3339, cutoff)
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range marketdata.Select(entries, timestamp, mode) {
			if record.Kind == "bar" {
				return record.Value["close"]
			}
		}
		return ""
	}
	all := append(append([]marketdata.Revision(nil), old...), newer...)
	cutoff := "2024-01-03T12:04:00Z"
	if find(all, cutoff, marketdata.Public) != "103" || find(all, cutoff, marketdata.Observed) != "104" ||
		find(old, "2024-01-04T12:00:00Z", marketdata.Observed) != "104" {
		t.Fatal("amendment leaked into an earlier observation or pinned universe")
	}
	if _, err := CSV(strings.NewReader(strings.Replace(string(initial), "2024-01-02T21:00:00Z", "2024-01-02", 1))); err == nil {
		t.Fatal("date-only publication accepted")
	}
}
