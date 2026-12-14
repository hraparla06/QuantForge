// Package ledger implements a USD cash, long-only, weighted-average book ledger.
package ledger

import (
	"errors"
	"maps"
	"math/big"
	"regexp"
)

const ShareScale int64 = 1_000_000

// Bounds leave headroom for validated event deltas and PostgreSQL totals.
const Limit int64 = 1_000_000_000_000_000

type Account string

const (
	Cash           Account = "cash"
	Equity         Account = "equity_cost_basis"
	Contributions  Account = "contributions"
	Fees           Account = "fees"
	Realized       Account = "realized_gain_loss"
	DividendIncome Account = "dividend_income"
)

type Kind string

const (
	Deposit  Kind = "deposit"
	Opening  Kind = "opening"
	Buy      Kind = "buy"
	Sell     Kind = "sell"
	Fee      Kind = "fee"
	Dividend Kind = "dividend"
	Split    Kind = "split"
	Reversal Kind = "reversal"
)

var (
	ErrInvalid    = errors.New("invalid ledger event")
	ErrFunds      = errors.New("insufficient cash")
	ErrShares     = errors.New("insufficient shares")
	ErrFractional = errors.New("split does not yield an exact share-millionth quantity")
	ErrLimit      = errors.New("ledger precision limit exceeded")
	ErrReversal   = errors.New("reversal requires the immediately preceding non-reversal entry")
)

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._/-]{0,127}$`)

func ValidID(id string) bool { return identifier.MatchString(id) }

type Event struct {
	ID          string `json:"id"`
	Kind        Kind   `json:"kind"`
	Instrument  string `json:"instrument,omitempty"`
	Amount      int64  `json:"amount,omitempty"`
	Quantity    int64  `json:"quantity,omitempty"`
	Price       int64  `json:"price,omitempty"`
	Fee         int64  `json:"fee,omitempty"`
	Numerator   int64  `json:"numerator,omitempty"`
	Denominator int64  `json:"denominator,omitempty"`
	Reverses    string `json:"reverses,omitempty"`
}

type Position struct {
	Quantity int64 `json:"quantity"`
	Basis    int64 `json:"basis"`
}

type State struct {
	Accounts  map[Account]int64   `json:"accounts"`
	Positions map[string]Position `json:"positions"`
}

type Posting struct {
	Account Account `json:"account"`
	Cents   int64   `json:"cents"`
}

type Entry struct {
	Event         Event     `json:"event"`
	Postings      []Posting `json:"postings"`
	Instrument    string    `json:"instrument,omitempty"`
	PositionDelta Position  `json:"position_delta"`
}

func roundedProduct(a, b, divisor int64) (int64, error) {
	product := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	div := big.NewInt(divisor)
	var result, remainder big.Int
	result.QuoRem(product, div, &remainder)
	twice := remainder.Lsh(&remainder, 1)
	if comparison := twice.Cmp(div); comparison > 0 || comparison == 0 && result.Bit(0) == 1 {
		result.Add(&result, big.NewInt(1))
	}
	if !result.IsInt64() || result.Int64() > Limit {
		return 0, ErrLimit
	}
	return result.Int64(), nil
}

func exactSplit(quantity, numerator, denominator int64) (int64, error) {
	product := new(big.Int).Mul(big.NewInt(quantity), big.NewInt(numerator))
	var result, remainder big.Int
	result.QuoRem(product, big.NewInt(denominator), &remainder)
	if remainder.Sign() != 0 {
		return 0, ErrFractional
	}
	if !result.IsInt64() || result.Int64() > Limit {
		return 0, ErrLimit
	}
	return result.Int64(), nil
}

func (e Event) valid() bool {
	if !ValidID(e.ID) {
		return false
	}
	for _, value := range []int64{e.Amount, e.Quantity, e.Price, e.Fee, e.Numerator, e.Denominator} {
		if value < 0 || value > Limit {
			return false
		}
	}
	unused := e
	unused.ID = ""
	unused.Kind = ""
	switch e.Kind {
	case Deposit, Fee:
		if e.Amount <= 0 {
			return false
		}
		unused.Amount = 0
	case Buy, Sell:
		if !ValidID(e.Instrument) || e.Quantity <= 0 || e.Price <= 0 {
			return false
		}
		unused.Instrument, unused.Quantity, unused.Price, unused.Fee = "", 0, 0, 0
	case Opening:
		if !ValidID(e.Instrument) || e.Quantity <= 0 {
			return false
		}
		unused.Instrument, unused.Quantity, unused.Amount = "", 0, 0
	case Dividend:
		if !ValidID(e.Instrument) || e.Amount <= 0 {
			return false
		}
		unused.Instrument, unused.Amount = "", 0
	case Split:
		if !ValidID(e.Instrument) || e.Numerator <= 0 || e.Denominator <= 0 {
			return false
		}
		unused.Instrument, unused.Numerator, unused.Denominator = "", 0, 0
	case Reversal:
		if !ValidID(e.Reverses) || e.ID == e.Reverses {
			return false
		}
		unused.Reverses = ""
	default:
		return false
	}
	return unused == (Event{})
}

func reversible(entry Entry) bool {
	if !entry.Event.valid() || len(entry.Postings) > 6 ||
		entry.PositionDelta.Quantity < -Limit || entry.PositionDelta.Quantity > Limit ||
		entry.PositionDelta.Basis < -Limit || entry.PositionDelta.Basis > Limit {
		return false
	}
	if (entry.Instrument != "" && !ValidID(entry.Instrument)) ||
		(entry.Instrument == "" && entry.PositionDelta != (Position{})) {
		return false
	}
	var total int64
	seen := make(map[Account]bool)
	for _, posting := range entry.Postings {
		if !validAccount(posting.Account) || seen[posting.Account] ||
			posting.Cents < -Limit || posting.Cents > Limit || posting.Cents == 0 {
			return false
		}
		seen[posting.Account] = true
		total += posting.Cents
	}
	return total == 0
}

func build(state State, event Event, previous *Entry) (Entry, error) {
	if !event.valid() {
		return Entry{}, ErrInvalid
	}
	entry := Entry{Event: event, Postings: []Posting{}}
	position := state.Positions[event.Instrument]
	post := func(account Account, cents int64) {
		if cents != 0 {
			entry.Postings = append(entry.Postings, Posting{account, cents})
		}
	}
	switch event.Kind {
	case Deposit:
		post(Cash, event.Amount)
		post(Contributions, -event.Amount)
	case Opening:
		if position != (Position{}) {
			return Entry{}, ErrInvalid
		}
		entry.Instrument = event.Instrument
		entry.PositionDelta = Position{event.Quantity, event.Amount}
		post(Equity, event.Amount)
		post(Contributions, -event.Amount)
	case Fee:
		post(Fees, event.Amount)
		post(Cash, -event.Amount)
	case Dividend:
		entry.Instrument = event.Instrument
		post(Cash, event.Amount)
		post(DividendIncome, -event.Amount)
	case Buy, Sell:
		gross, err := roundedProduct(event.Quantity, event.Price, ShareScale)
		if err != nil {
			return Entry{}, err
		}
		entry.Instrument = event.Instrument
		if event.Kind == Buy {
			entry.PositionDelta = Position{event.Quantity, gross}
			post(Equity, gross)
			post(Cash, -gross-event.Fee)
		} else {
			if event.Quantity > position.Quantity {
				return Entry{}, ErrShares
			}
			basis, err := roundedProduct(position.Basis, event.Quantity, position.Quantity)
			if err != nil {
				return Entry{}, err
			}
			entry.PositionDelta = Position{-event.Quantity, -basis}
			post(Equity, -basis)
			post(Cash, gross-event.Fee)
			post(Realized, basis-gross)
		}
		post(Fees, event.Fee)
	case Split:
		if position.Quantity == 0 {
			return Entry{}, ErrShares
		}
		quantity, err := exactSplit(position.Quantity, event.Numerator, event.Denominator)
		if err != nil {
			return Entry{}, err
		}
		entry.Instrument = event.Instrument
		entry.PositionDelta.Quantity = quantity - position.Quantity
	case Reversal:
		if previous == nil || previous.Event.ID != event.Reverses || previous.Event.Kind == Reversal || !reversible(*previous) {
			return Entry{}, ErrReversal
		}
		entry.Instrument = previous.Instrument
		entry.PositionDelta = Position{-previous.PositionDelta.Quantity, -previous.PositionDelta.Basis}
		for _, posting := range previous.Postings {
			post(posting.Account, -posting.Cents)
		}
	}
	return entry, nil
}

func Apply(state State, event Event, previous *Entry) (State, Entry, error) {
	if !validState(state) {
		return State{}, Entry{}, ErrInvalid
	}
	entry, err := build(state, event, previous)
	if err != nil {
		return State{}, Entry{}, err
	}
	next := State{Accounts: maps.Clone(state.Accounts), Positions: maps.Clone(state.Positions)}
	if next.Accounts == nil {
		next.Accounts = make(map[Account]int64)
	}
	if next.Positions == nil {
		next.Positions = make(map[string]Position)
	}
	var total int64
	for _, posting := range entry.Postings {
		balance := next.Accounts[posting.Account] + posting.Cents
		if balance < -Limit || balance > Limit {
			return State{}, Entry{}, ErrLimit
		}
		next.Accounts[posting.Account] = balance
		total += posting.Cents
	}
	if total != 0 {
		return State{}, Entry{}, ErrInvalid
	}
	if next.Accounts[Cash] < 0 {
		return State{}, Entry{}, ErrFunds
	}
	if entry.Instrument != "" {
		position := next.Positions[entry.Instrument]
		position.Quantity += entry.PositionDelta.Quantity
		position.Basis += entry.PositionDelta.Basis
		if position.Quantity < 0 || position.Basis < 0 {
			return State{}, Entry{}, ErrShares
		}
		if position.Quantity > Limit || position.Basis > Limit {
			return State{}, Entry{}, ErrLimit
		}
		if position.Quantity == 0 {
			if position.Basis != 0 {
				return State{}, Entry{}, ErrInvalid
			}
			delete(next.Positions, entry.Instrument)
		} else {
			next.Positions[entry.Instrument] = position
		}
	}
	if !validState(next) {
		return State{}, Entry{}, ErrLimit
	}
	return next, entry, nil
}
