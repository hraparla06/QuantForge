package main

import (
	"testing"

	"github.com/hraparla06/QuantForge/backend/internal/ledger"
)

func TestOfflineFixture(t *testing.T) {
	output, err := replay("../../../testdata/ledger/portfolio.json")
	if err != nil {
		t.Fatal(err)
	}
	state := output.Projection.State
	if output.Projection.Version != 9 || state.Accounts[ledger.Cash] != 7515 ||
		state.Accounts[ledger.Equity] != 4700 ||
		state.Accounts[ledger.DividendIncome] != -90 ||
		state.Positions["synthetic:abc"] != (ledger.Position{Quantity: 2000000, Basis: 3500}) {
		t.Fatalf("unexpected fixture balance: %+v", state)
	}
}
