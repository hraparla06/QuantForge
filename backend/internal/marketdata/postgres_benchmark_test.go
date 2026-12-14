package marketdata

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

func benchmarkBars(instrument string, count int) ([]Revision, time.Time) {
	start := time.Date(2018, 1, 1, 21, 0, 0, 0, time.UTC)
	bars := make([]Revision, count)
	for i := range bars {
		published := start.AddDate(0, 0, i)
		bars[i] = Revision{
			Instrument: Instrument{ID: instrument, Currency: "USD", Calendar: "XNYS"},
			Provider:   "synthetic", ProviderID: published.Format(time.DateOnly),
			ProviderRevision: "initial", Kind: "bar", Series: "raw",
			Effective: published.Format(time.DateOnly), Published: published,
			Known: published.Add(time.Minute), Value: map[string]string{"close": "100"},
		}
	}
	return bars, bars[count/2-1].Known
}

func TestMarketBenchmarkFixture(t *testing.T) {
	for _, count := range []int{100, MaxBatch} {
		bars, cutoff := benchmarkBars("benchmark:fixture", count)
		ids := make(map[string]bool)
		eligible := 0
		for _, bar := range bars {
			revision, err := bar.Normalize()
			if err != nil || ids[revision.ID] {
				t.Fatalf("invalid or duplicate revision: %+v %v", bar, err)
			}
			ids[revision.ID] = true
			if !revision.Known.After(cutoff) {
				eligible++
			}
		}
		if eligible != count/2 {
			t.Fatalf("eligible revisions: got %d want %d", eligible, count/2)
		}
	}
}

func BenchmarkMarketPostgres(b *testing.B) {
	if os.Getenv("QF_TEST_POSTGRES") != "1" {
		b.Skip("requires disposable migrated PostgreSQL")
	}
	store := Store{SQL: scheduler.NewPostgres()}
	for _, count := range []int{100, MaxBatch} {
		b.Run(fmt.Sprintf("import_%d", count), func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				instrument := "benchmark:" + rand.Text()
				bars, _ := benchmarkBars(instrument, count)
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(instrument)))
				b.StartTimer()
				inserted, err := store.Import(context.Background(), hash, bars)
				if err != nil || inserted != count {
					b.Fatalf("import: inserted %d, want %d: %v", inserted, count, err)
				}
			}
			b.ReportMetric(float64(count*b.N)/b.Elapsed().Seconds(), "rows/s")
		})
		b.Run(fmt.Sprintf("asof_%d", count), func(b *testing.B) {
			ctx := context.Background()
			instrument := "benchmark:" + rand.Text()
			bars, cutoff := benchmarkBars(instrument, count)
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte(instrument)))
			if inserted, err := store.Import(ctx, hash, bars); err != nil || inserted != count {
				b.Fatalf("seed: inserted %d, want %d: %v", inserted, count, err)
			}
			ids, err := store.IDs(ctx, instrument)
			if err != nil || len(ids) != count {
				b.Fatalf("pin: got %d IDs, want %d: %v", len(ids), count, err)
			}
			for b.Loop() {
				rows, err := store.AsOf(ctx, instrument, ids, cutoff, Observed)
				if err != nil || len(rows) != count/2 {
					b.Fatalf("as-of: got %d rows, want %d: %v", len(rows), count/2, err)
				}
				for _, row := range rows {
					if row.Known.After(cutoff) || row.Published.After(cutoff) {
						b.Fatalf("future revision: %s", row.ID)
					}
				}
			}
		})
	}
}
