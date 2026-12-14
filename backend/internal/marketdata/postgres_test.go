package marketdata

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

func TestMarketPostgres(t *testing.T) {
	if os.Getenv("QF_TEST_POSTGRES") != "1" {
		t.Skip("requires disposable migrated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db := scheduler.NewPostgres()
	store := Store{SQL: db}
	published := time.Date(2024, 1, 2, 21, 0, 0, 0, time.UTC)
	initial := Revision{Instrument: Instrument{ID: "test:market", Currency: "USD", Calendar: "XNYS"},
		Provider: "test", ProviderID: "abc", ProviderRevision: "r1", Kind: "bar", Series: "raw",
		Effective: "2024-01-02", Published: published, Known: published.Add(time.Hour),
		Value: map[string]string{"close": "100"}}
	correction := initial
	correction.ProviderRevision = "r2"
	correction.Published = published.Add(24 * time.Hour)
	correction.Known = correction.Published.Add(time.Hour)
	correction.Value = map[string]string{"close": "101"}
	hash := strings.Repeat("a", 64)
	for i, want := range []int{1, 0} {
		if got, err := store.Import(ctx, hash, []Revision{initial, initial}); err != nil || got != want {
			t.Fatalf("import %d: %d %v", i, got, err)
		}
	}
	pinned, err := store.IDs(ctx, initial.Instrument.ID)
	if err != nil || len(pinned) != 1 {
		t.Fatalf("pin: %v %v", pinned, err)
	}
	snapshotHash := strings.Repeat("c", 64)
	if err := store.RegisterSnapshot(ctx, snapshotHash, len(pinned)); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckSnapshot(ctx, snapshotHash, initial.Instrument.ID, pinned); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckSnapshot(ctx, snapshotHash, initial.Instrument.ID, []string{strings.Repeat("f", 64)}); err == nil {
		t.Fatal("missing snapshot member was silently accepted")
	}
	if got, err := store.Import(ctx, strings.Repeat("b", 64), []Revision{correction}); err != nil || got != 1 {
		t.Fatalf("correction: %d %v", got, err)
	}
	all, err := store.IDs(ctx, initial.Instrument.ID)
	if err != nil || len(all) != 2 {
		t.Fatalf("current ids: %v %v", all, err)
	}
	cutoff := correction.Published.Add(time.Minute)
	for _, check := range []struct {
		ids   []string
		mode  Availability
		close string
	}{
		{pinned, Public, "100"}, {all, Public, "101"}, {all, Observed, "100"},
	} {
		rows, err := store.AsOf(ctx, initial.Instrument.ID, check.ids, cutoff, check.mode)
		if err != nil || len(rows) != 1 || rows[0].Value["close"] != check.close {
			t.Fatalf("asof %s: %+v %v", check.mode, rows, err)
		}
	}
	query, err := asOfSQL(initial.Instrument.ID, all, cutoff, Observed)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := db.Query(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+query)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("point-in-time fixture plan: %s", plan)
	first, err := store.ClaimEvent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Model a dispatcher exiting after claim without making an inbox write.
	_, err = db.Query(ctx, "UPDATE quantforge.market_outbox SET lease_until=clock_timestamp()-interval '20 seconds' WHERE event_id="+scheduler.SQLText(first.ID))
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.ClaimEvent(ctx)
	if err != nil || second.ID != first.ID || second.Attempt != first.Attempt+1 {
		t.Fatalf("reclaim: %+v %v", second, err)
	}
	if err := store.Deliver(ctx, first); !errors.Is(err, ErrStaleEvent) {
		t.Fatalf("stale delivery: %v", err)
	}
	if err := store.Deliver(ctx, second); err != nil {
		t.Fatal(err)
	}
	if err := store.Deliver(ctx, second); !errors.Is(err, ErrStaleEvent) {
		t.Fatalf("duplicate delivery: %v", err)
	}
	deliveries, err := db.Query(ctx, "SELECT count(*) FROM quantforge.market_inbox WHERE event_id="+scheduler.SQLText(first.ID))
	if err != nil || string(deliveries) != "1" {
		t.Fatalf("inbox count: %q %v", deliveries, err)
	}
}
