package ingestion

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
)

func TestSECLinksAmendmentsToAccessionAcceptance(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/market/sec.json")
	if err != nil {
		t.Fatal(err)
	}
	request := SECRequest{CIK: "42", Taxonomy: "us-gaap", Tag: "Assets", Unit: "USD", Calendar: "XNYS", Currency: "USD"}
	observed := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	rows, err := SEC(raw, request, observed)
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows=%d: %v", len(rows), err)
	}
	earlier := time.Date(2024, 2, 5, 0, 0, 0, 0, time.UTC)
	display := func(rows []marketdata.Revision) string {
		for _, r := range rows {
			if r.Effective == "2023-12-31" {
				return r.Value["value"]
			}
		}
		return ""
	}
	if display(marketdata.Select(rows, earlier, marketdata.Public)) != "1000" ||
		display(marketdata.Select(rows, earlier, marketdata.Observed)) != "" ||
		display(marketdata.Select(rows, observed, marketdata.Observed)) != "950" {
		t.Fatal("publication or observation cutoff selected incorrect SEC value")
	}
}
func TestRSSPlainMetadata(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/market/issuer.xml")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := RSS(raw, marketdata.Instrument{ID: "synthetic:abc", Currency: "USD", Calendar: "XNYS"},
		"issuer.example", time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC), false)
	if err != nil || len(rows) != 1 || rows[0].Value["excerpt"] != "" {
		t.Fatalf("RSS policy failed: %+v %v", rows, err)
	}
	redacted, err := RSSArchive(raw, rows)
	if err != nil || bytes.Contains(redacted, []byte("describing an illustrative")) ||
		!bytes.Contains(redacted, []byte("original_sha256")) {
		t.Fatalf("RSS archive retained unapproved text or lost provenance: %s %v", redacted, err)
	}
}
