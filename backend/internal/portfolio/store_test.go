package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/hraparla06/QuantForge/backend/internal/ledger"
)

type queryFunc func(context.Context, string) ([]byte, error)

func (f queryFunc) Query(ctx context.Context, sql string) ([]byte, error) { return f(ctx, sql) }

func TestPostRecomputesAfterLostVersion(t *testing.T) {
	initial, _, err := ledger.Apply(ledger.State{}, ledger.Event{ID: "deposit", Kind: ledger.Deposit, Amount: 100}, nil)
	if err != nil {
		t.Fatal(err)
	}
	winner, entry, err := ledger.Apply(initial, ledger.Event{ID: "winner", Kind: ledger.Buy, Instrument: "abc",
		Price: 100, Quantity: ledger.ShareScale}, nil)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	repository := Store{SQL: queryFunc(func(_ context.Context, sql string) ([]byte, error) {
		calls++
		switch calls {
		case 1:
			return json.Marshal(current{Projection: Projection{Version: 1, State: initial}, Last: &ledger.Entry{}})
		case 2:
			if !strings.Contains(sql, "AND version=1") {
				t.Fatal("append had no version guard")
			}
			return []byte("0"), nil
		case 3:
			return json.Marshal(current{Projection: Projection{Version: 2, State: winner}, Last: &entry})
		default:
			t.Fatal("attempted append after cash was exhausted")
			return nil, nil
		}
	})}
	_, err = repository.Post(context.Background(), Book{Scope: "portfolio", ID: "books"},
		ledger.Event{ID: "loser", Kind: ledger.Buy, Instrument: "abc", Price: 100, Quantity: ledger.ShareScale})
	if !errors.Is(err, ledger.ErrFunds) || calls != 3 {
		t.Fatalf("append after contention: calls=%d error=%v", calls, err)
	}
}
