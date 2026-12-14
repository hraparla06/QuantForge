package ledger

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
)

func TestWeightedAverageJournal(t *testing.T) {
	state := State{}
	var previous *Entry
	for _, event := range []Event{
		{ID: "open", Kind: Deposit, Amount: 10000},
		{ID: "buy1", Kind: Buy, Instrument: "abc", Quantity: 1000000, Price: 3000, Fee: 25},
		{ID: "buy2", Kind: Buy, Instrument: "abc", Quantity: 1000000, Price: 4000},
		{ID: "sell", Kind: Sell, Instrument: "abc", Quantity: 1000000, Price: 4500, Fee: 50},
		{ID: "dividend", Kind: Dividend, Instrument: "abc", Amount: 100},
	} {
		next, entry, err := Apply(state, event, previous)
		if err != nil {
			t.Fatal(err)
		}
		state, previous = next, &entry
	}
	if state.Accounts[Cash] != 7525 || state.Accounts[Realized] != -1000 ||
		state.Accounts[Fees] != 75 || state.Accounts[DividendIncome] != -100 ||
		state.Positions["abc"] != (Position{Quantity: 1000000, Basis: 3500}) {
		t.Fatalf("unexpected ledger state: %+v", state)
	}
	next, _, err := Apply(state, Event{ID: "undo-dividend", Kind: Reversal, Reverses: "dividend"}, previous)
	if err != nil || next.Accounts[Cash] != 7425 || next.Accounts[DividendIncome] != 0 {
		t.Fatalf("reversal: %+v %v", next, err)
	}
	if state.Accounts[Cash] != 7525 {
		t.Fatal("mutated previous projection")
	}
}

func TestExactRoundingSplitAndCashLimits(t *testing.T) {
	state, _, err := Apply(State{}, Event{ID: "opening", Kind: Opening, Instrument: "abc", Quantity: 1000001, Amount: 101}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = Apply(state, Event{ID: "split", Kind: Split, Instrument: "abc", Numerator: 1, Denominator: 2}, nil); !errors.Is(err, ErrFractional) {
		t.Fatalf("expected a fractional-millionth rejection: %v", err)
	}
	split, _, err := Apply(state, Event{ID: "split", Kind: Split, Instrument: "abc", Numerator: 2, Denominator: 1}, nil)
	if err != nil || split.Positions["abc"] != (Position{Quantity: 2000002, Basis: 101}) {
		t.Fatalf("split: %+v %v", split, err)
	}
	if _, _, err = Apply(state, Event{ID: "overspend", Kind: Buy, Instrument: "abc", Price: 100, Quantity: 1000000}, nil); !errors.Is(err, ErrFunds) {
		t.Fatalf("expected insufficient cash: %v", err)
	}
	for _, input := range []struct{ price, want int64 }{{1, 0}, {3, 2}, {5, 2}, {7, 4}} {
		got, err := roundedProduct(500000, input.price, ShareScale)
		if err != nil || got != input.want {
			t.Fatalf("rounding %d: got %d %v", input.price, got, err)
		}
	}
}

func TestReconciliationGeneratedTrades(t *testing.T) {
	state := State{}
	var entries []Record
	var previous *Entry
	appendEvent := func(event Event) {
		next, entry, err := Apply(state, event, previous)
		if err != nil {
			t.Fatal(err)
		}
		state, previous = next, &entry
		entries = append(entries, Record{int64(len(entries) + 1), event.ID, entry})
	}
	appendEvent(Event{ID: "deposit", Kind: Deposit, Amount: 1000000})
	random := rand.New(rand.NewPCG(4, 7))
	for i := 0; i < 200; i++ {
		kind := Buy
		if state.Positions["abc"].Quantity >= ShareScale && random.IntN(2) == 0 {
			kind = Sell
		}
		appendEvent(Event{ID: fmt.Sprintf("trade-%d", i), Kind: kind, Instrument: "abc",
			Quantity: ShareScale, Price: int64(random.IntN(4000)) + 1, Fee: int64(random.IntN(10))})
	}
	if err := Reconcile(entries, state); err != nil {
		t.Fatal(err)
	}
	state.Accounts[Cash]++
	if err := Reconcile(entries, state); err == nil {
		t.Fatal("tampered projection passed")
	}
	state.Accounts[Cash]--
	entries[1].Entry.Postings[0].Cents++
	if err := Reconcile(entries, state); err == nil {
		t.Fatal("tampered journal passed")
	}
}

func TestOpeningBasisIsExplicitInJSON(t *testing.T) {
	for _, raw := range []string{
		`{"id":"opening","kind":"opening","instrument":"abc","quantity":1}`,
		`{"id":"opening","kind":"opening","instrument":"abc","quantity":1,"amount":null}`,
	} {
		var event Event
		if err := json.Unmarshal([]byte(raw), &event); err == nil {
			t.Fatal("implicit zero opening basis accepted")
		}
	}
	event := Event{ID: "opening", Kind: Opening, Instrument: "abc", Quantity: 1}
	encoded, err := json.Marshal(event)
	if err != nil || !bytes.Contains(encoded, []byte(`"amount":0`)) {
		t.Fatalf("missing explicit basis: %s %v", encoded, err)
	}
	var decoded Event
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded != event {
		t.Fatalf("round trip: %+v %v", decoded, err)
	}
}
