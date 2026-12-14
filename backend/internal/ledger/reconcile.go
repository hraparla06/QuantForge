package ledger

import (
	"fmt"
	"maps"
	"slices"
)

type Record struct {
	Sequence   int64  `json:"sequence"`
	ExternalID string `json:"external_id"`
	Entry      Entry  `json:"entry"`
}

func validAccount(account Account) bool {
	switch account {
	case Cash, Equity, Contributions, Fees, Realized, DividendIncome:
		return true
	default:
		return false
	}
}

func validState(state State) bool {
	var sum int64
	for account, value := range state.Accounts {
		if !validAccount(account) || value < -Limit || value > Limit {
			return false
		}
		sum += value
	}
	if sum != 0 || state.Accounts[Cash] < 0 {
		return false
	}
	var basis int64
	for id, position := range state.Positions {
		if !ValidID(id) || position.Quantity <= 0 || position.Quantity > Limit ||
			position.Basis < 0 || position.Basis > Limit-basis {
			return false
		}
		basis += position.Basis
	}
	return basis == state.Accounts[Equity]
}

// Reconcile checks the stored postings against a replay of the original events,
// independently totals the immutable postings, and compares the projection.
func Reconcile(records []Record, projected State) error {
	state := State{}
	accountTotals := make(map[Account]int64)
	seen := make(map[string]bool)
	var previous *Entry
	for i, record := range records {
		entry := record.Entry
		if record.Sequence != int64(i)+1 || record.ExternalID != entry.Event.ID || seen[record.ExternalID] {
			return fmt.Errorf("invalid journal identity at sequence %d", i+1)
		}
		seen[record.ExternalID] = true
		next, expected, err := Apply(state, entry.Event, previous)
		if err != nil {
			return fmt.Errorf("replay sequence %d: %w", record.Sequence, err)
		}
		if expected.Instrument != entry.Instrument || expected.PositionDelta != entry.PositionDelta ||
			!slices.Equal(expected.Postings, entry.Postings) {
			return fmt.Errorf("stored postings differ from replay at sequence %d", record.Sequence)
		}
		for _, posting := range entry.Postings {
			accountTotals[posting.Account] += posting.Cents
		}
		state = next
		previous = &entry
	}
	if !maps.Equal(state.Accounts, accountTotals) || !maps.Equal(state.Accounts, projected.Accounts) ||
		!maps.Equal(state.Positions, projected.Positions) || !validState(projected) {
		return fmt.Errorf("projected balances or holdings differ from the journal")
	}
	return nil
}
