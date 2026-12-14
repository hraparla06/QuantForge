package portfolio

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/ledger"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

func TestLedgerPostgres(t *testing.T) {
	if os.Getenv("QF_TEST_POSTGRES") != "1" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db := scheduler.NewPostgres()
	store := Store{SQL: db}
	book := Book{Scope: "portfolio", ID: "race-test"}
	e := ledger.Event{ID: "initial", Kind: ledger.Deposit, Amount: 100}
	var group sync.WaitGroup
	submissions := make(chan error, 4)
	for range 4 {
		group.Go(func() {
			row, err := store.Post(ctx, book, e)
			if err == nil && row.Sequence != 1 {
				err = errors.New("duplicate got a different sequence")
			}
			submissions <- err
		})
	}
	group.Wait()
	close(submissions)
	for err := range submissions {
		if err != nil {
			t.Fatal(err)
		}
	}
	e.Amount = 200
	if _, err := store.Post(ctx, book, e); !errors.Is(err, ErrConflict) {
		t.Fatalf("different duplicate: %v", err)
	}
	fills := make(chan error, 2)
	for _, id := range []string{"trade1", "trade2"} {
		group.Go(func() {
			_, err := store.Post(ctx, book, ledger.Event{ID: id, Kind: ledger.Buy, Instrument: "abc", Price: 100, Quantity: ledger.ShareScale})
			fills <- err
		})
	}
	group.Wait()
	close(fills)
	success, refused := 0, 0
	for err := range fills {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ledger.ErrFunds):
			refused++
		default:
			t.Fatal(err)
		}
	}
	if success != 1 || refused != 1 {
		t.Fatalf("overspending race: success=%d refused=%d", success, refused)
	}
	projection, err := store.Verify(ctx, book)
	if err != nil || projection.Version != 2 || projection.State.Accounts[ledger.Cash] != 0 {
		t.Fatalf("projection: %+v %v", projection, err)
	}
	bad := ledger.Entry{Event: ledger.Event{ID: "bad", Kind: ledger.Deposit, Amount: 10},
		Postings: []ledger.Posting{{Account: ledger.Cash, Cents: 10}}}
	if _, err := store.append(ctx, book, 2, projection.State, bad, false); err == nil {
		t.Fatal("database accepted unbalanced postings")
	}
	firstBook := Book{Scope: "portfolio", ID: "invalid-first-post"}
	if _, err := store.append(ctx, firstBook, 0, ledger.State{Accounts: map[ledger.Account]int64{}, Positions: map[string]ledger.Position{}}, bad, true); err == nil {
		t.Fatal("invalid first append succeeded")
	}
	if _, err := store.Verify(ctx, firstBook); !errors.Is(err, ErrMissing) {
		t.Fatalf("invalid append left a book: %v", err)
	}
	if view, err := store.Verify(ctx, book); err != nil || view.Version != 2 {
		t.Fatalf("partial write survived: %+v %v", view, err)
	}
	if _, err := db.Query(ctx, "UPDATE quantforge.ledger_journal SET entry=entry WHERE book='race-test'"); err == nil {
		t.Fatal("posted journal was mutable")
	}
	if _, err := db.Query(ctx, `UPDATE quantforge.ledger_books SET state='{"accounts":{},"positions":{}}' WHERE book='race-test'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Verify(ctx, book); err == nil {
		t.Fatal("tampered projection passed verification")
	}
	run := Book{Scope: "run", ID: "race-test"}
	if _, err := store.Post(ctx, run, ledger.Event{ID: "initial", Kind: ledger.Deposit, Amount: 700}); err != nil {
		t.Fatal(err)
	}
	if view, err := store.Verify(ctx, run); err != nil || view.State.Accounts[ledger.Cash] != 700 {
		t.Fatalf("isolated run book: %+v %v", view, err)
	}
}
