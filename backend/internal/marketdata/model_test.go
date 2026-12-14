package marketdata

import (
	"testing"
	"time"
)

func TestRevisionIdentityAndAvailability(t *testing.T) {
	published := time.Date(2024, 1, 2, 21, 0, 0, 0, time.UTC)
	revision := Revision{
		Instrument: Instrument{ID: "synthetic:abc", Currency: "USD", Calendar: "XNYS"},
		Provider:   "synthetic", ProviderID: "ABC", ProviderRevision: "r1",
		Kind: "bar", Series: "raw", Effective: "2024-01-02", Published: published,
		Known: published.Add(time.Hour), Value: map[string]string{"close": "100"},
	}
	first, err := revision.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	revision.Known = published.Add(2 * time.Hour)
	second, err := revision.Normalize()
	if err != nil || first.ID != second.ID {
		t.Fatalf("re-observation changed identity: %v", err)
	}
	if !first.AvailableAt(published, Public) || first.AvailableAt(published, Observed) ||
		!first.AvailableAt(first.Known, Observed) {
		t.Fatal("incorrect publication and observation cutoffs")
	}
	revision.Published = published.Add(time.Nanosecond)
	if _, err := revision.Normalize(); err == nil {
		t.Fatal("unsafe sub-microsecond publication accepted")
	}
	revision.Published = published
	revision.Value["close"] = "NaN"
	if _, err := revision.Normalize(); err == nil {
		t.Fatal("accepted an invalid bar")
	}
}
