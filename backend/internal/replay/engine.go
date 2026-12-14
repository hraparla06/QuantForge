package replay

import (
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/ledger"
)

const (
	inputEvent = iota
	splitEvent
	dividendEvent
	openEvent
	closeEvent
)

type event struct {
	at          time.Time
	priority    int
	id          string
	session     string
	observation Observation
	action      Action
}

type recordedFact struct {
	effective string
	value     float64
}

type engine struct {
	config  Config
	state   ledger.State
	result  Result
	assets  []string
	history map[string]map[string]ClosePoint
	facts   map[string]map[string]recordedFact
	marks   map[string]ClosePoint
	opening map[string]map[string]int64
	pending Targets
}

func Run(dataset Dataset, config Config, strategy Strategy) (Result, error) {
	if err := validate(dataset, config); err != nil {
		return Result{}, err
	}
	if strategy == nil {
		return Result{}, errors.New("missing replay strategy")
	}
	e := engine{config: config, assets: slices.Clone(dataset.Assets),
		history: make(map[string]map[string]ClosePoint), facts: make(map[string]map[string]recordedFact),
		marks: make(map[string]ClosePoint), opening: make(map[string]map[string]int64)}
	slices.Sort(e.assets)
	if err := e.post(ledger.Event{Kind: ledger.Deposit, Amount: config.InitialCash}); err != nil {
		return Result{}, err
	}
	sessionByDate := make(map[string]Session)
	var events []event
	for _, session := range dataset.Sessions {
		sessionByDate[session.Date] = session
		events = append(events, event{at: session.Open, priority: openEvent, id: session.Date, session: session.Date},
			event{at: session.Close, priority: closeEvent, id: session.Date, session: session.Date})
	}
	for _, obs := range dataset.Observations {
		events = append(events, event{at: obs.At, priority: inputEvent, id: obs.ID, observation: obs})
	}
	for _, action := range dataset.Actions {
		priority := dividendEvent
		if action.Kind == "split" {
			priority = splitEvent
		}
		events = append(events, event{at: sessionByDate[action.Session].Open, priority: priority, id: action.ID, action: action})
	}
	slices.SortFunc(events, func(a, b event) int {
		if order := a.at.Compare(b.at); order != 0 {
			return order
		}
		if a.priority != b.priority {
			return a.priority - b.priority
		}
		return strings.Compare(a.id, b.id)
	})
	for _, tick := range events {
		var err error
		switch tick.priority {
		case inputEvent:
			e.receive(tick.observation)
		case splitEvent, dividendEvent:
			err = e.action(tick.action)
		case openEvent:
			err = e.execute(tick.session)
		case closeEvent:
			err = e.decide(tick, strategy)
		}
		if err != nil {
			return Result{}, fmt.Errorf("replay event %s: %w", tick.id, err)
		}
	}
	if err := ledger.Reconcile(e.result.Journal, e.state); err != nil {
		return Result{}, err
	}
	e.result.FinalCash = e.state.Accounts[ledger.Cash]
	e.result.Positions = e.state.Positions
	return e.result, nil
}

func (e *engine) post(input ledger.Event) error {
	input.ID = fmt.Sprintf("replay:%d", len(e.result.Journal)+1)
	state, entry, err := ledger.Apply(e.state, input, nil)
	if err != nil {
		return err
	}
	e.state = state
	e.result.Journal = append(e.result.Journal, ledger.Record{Sequence: int64(len(e.result.Journal) + 1), ExternalID: input.ID, Entry: entry})
	return nil
}

func (e *engine) receive(obs Observation) {
	switch obs.Kind {
	case "open":
		if e.opening[obs.Session] == nil {
			e.opening[obs.Session] = make(map[string]int64)
		}
		e.opening[obs.Session][obs.Asset] = obs.Price
	case "close":
		if e.history[obs.Asset] == nil {
			e.history[obs.Asset] = make(map[string]ClosePoint)
		}
		point := ClosePoint{obs.Session, obs.Price, obs.Volume}
		e.history[obs.Asset][obs.Session] = point
		if obs.Session >= e.marks[obs.Asset].Session {
			e.marks[obs.Asset] = point
		}
	case "fact":
		if e.facts[obs.Asset] == nil {
			e.facts[obs.Asset] = make(map[string]recordedFact)
		}
		if obs.Session >= e.facts[obs.Asset][obs.Field].effective {
			e.facts[obs.Asset][obs.Field] = recordedFact{obs.Session, obs.Value}
		}
	}
}

func (e *engine) action(action Action) error {
	if action.Kind == "split" {
		// Pre-split raw prices are expressed in pre-split units. Adjust the
		// already observed price history in the view, never a future quote.
		for day, point := range e.history[action.Asset] {
			price, err := ratio(point.Price, action.Denominator, action.Numerator, true)
			if err != nil || price == 0 {
				return errors.New("split-adjusted price outside cent range")
			}
			volume, err := ratio(point.Volume, action.Numerator, action.Denominator, false)
			if err != nil {
				return err
			}
			point.Price, point.Volume = price, volume
			e.history[action.Asset][day] = point
		}
		if point := e.marks[action.Asset]; point.Price > 0 {
			price, err := ratio(point.Price, action.Denominator, action.Numerator, true)
			if err != nil || price == 0 {
				return errors.New("split-adjusted mark outside cent range")
			}
			point.Price = price
			e.marks[action.Asset] = point
		}
	}
	position := e.state.Positions[action.Asset]
	if position.Quantity == 0 {
		return nil
	}
	if action.Kind == "split" {
		return e.post(ledger.Event{Kind: ledger.Split, Instrument: action.Asset, Numerator: action.Numerator, Denominator: action.Denominator})
	}
	cash, err := ratio(position.Quantity, action.CentsPerShare, ledger.ShareScale, true)
	if err != nil || cash == 0 {
		return err
	}
	return e.post(ledger.Event{Kind: ledger.Dividend, Instrument: action.Asset, Amount: cash})
}

func ratio(a, b, c int64, round bool) (int64, error) {
	value := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	div := big.NewInt(c)
	var quotient, remainder big.Int
	quotient.QuoRem(value, div, &remainder)
	comparison := remainder.Lsh(&remainder, 1).Cmp(div)
	if round && (comparison > 0 || comparison == 0 && quotient.Bit(0) == 1) {
		quotient.Add(&quotient, big.NewInt(1))
	}
	if !quotient.IsInt64() || quotient.Int64() > ledger.Limit {
		return 0, ledger.ErrLimit
	}
	return quotient.Int64(), nil
}

func (e *engine) equity() (int64, error) {
	value := e.state.Accounts[ledger.Cash]
	for _, asset := range e.assets {
		position := e.state.Positions[asset]
		if position.Quantity == 0 {
			continue
		}
		mark := e.marks[asset].Price
		if mark <= 0 {
			return 0, errors.New("position has no available mark")
		}
		gross, err := ratio(position.Quantity, mark, ledger.ShareScale, true)
		if err != nil || gross > ledger.Limit-value {
			return 0, ledger.ErrLimit
		}
		value += gross
	}
	return value, nil
}

func (e *engine) decide(tick event, strategy Strategy) error {
	equity, err := e.equity()
	if err != nil {
		return err
	}
	var stale []string
	for _, asset := range e.assets {
		if e.state.Positions[asset].Quantity > 0 {
			if _, found := e.history[asset][tick.session]; !found {
				stale = append(stale, asset)
			}
		}
	}
	e.result.Curve = append(e.result.Curve, Mark{tick.session, equity, e.state.Accounts[ledger.Cash], stale})
	if tick.session < e.config.FirstDecision {
		return nil
	}
	view := View{At: tick.at, Session: tick.session, Assets: slices.Clone(e.assets),
		History: make(map[string][]ClosePoint), Facts: make(map[string]map[string]float64)}
	for asset, history := range e.history {
		view.History[asset] = make([]ClosePoint, 0, len(history))
		for _, point := range history {
			view.History[asset] = append(view.History[asset], point)
		}
		slices.SortFunc(view.History[asset], func(a, b ClosePoint) int { return strings.Compare(a.Session, b.Session) })
	}
	for asset, fields := range e.facts {
		view.Facts[asset] = make(map[string]float64)
		for field, fact := range fields {
			view.Facts[asset][field] = fact.value
		}
	}
	targets, err := strategy(view)
	if err != nil || targets == nil {
		return err
	}
	total := int64(0)
	for asset, weight := range targets {
		if !slices.Contains(e.assets, asset) || weight < 0 || weight > 10000 {
			return errors.New("invalid target weights")
		}
		total += weight
	}
	if total > 10000 {
		return errors.New("target weights exceed fully invested cap")
	}
	e.pending = make(Targets, len(e.assets))
	for _, asset := range e.assets {
		e.pending[asset] = targets[asset]
	}
	e.result.Decisions = append(e.result.Decisions, Decision{tick.at, tick.session, maps.Clone(targets)})
	return nil
}

func (e *engine) execute(day string) error {
	quotes := e.opening[day]
	for asset, price := range quotes {
		e.marks[asset] = ClosePoint{Session: day, Price: price}
	}
	delete(e.opening, day)
	if len(e.pending) == 0 || len(quotes) == 0 {
		return nil
	}
	equity, err := e.equity()
	if err != nil {
		return err
	}
	type order struct {
		asset  string
		shares int64
	}
	var orders []order
	for _, asset := range e.assets {
		weight, pending := e.pending[asset]
		price := quotes[asset]
		if !pending || price == 0 {
			continue
		}
		value, err := ratio(equity, weight, 10000, false)
		if err != nil {
			return err
		}
		shares := value/price - e.state.Positions[asset].Quantity/ledger.ShareScale
		if e.config.ParticipationBPS > 0 {
			var latest ClosePoint
			for dayOf, point := range e.history[asset] {
				if dayOf < day && dayOf > latest.Session {
					latest = point
				}
			}
			if latest.Session == "" {
				continue
			}
			limit, err := ratio(latest.Volume, e.config.ParticipationBPS, 10000, false)
			if err != nil {
				return err
			}
			shares = max(-limit, min(limit, shares))
		}
		delete(e.pending, asset)
		if shares != 0 {
			orders = append(orders, order{asset, shares})
		}
	}
	for _, buy := range []bool{false, true} {
		for _, order := range orders {
			if (order.shares > 0) != buy {
				continue
			}
			if err := e.fill(day, order.asset, order.shares, quotes[order.asset]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *engine) fill(day, asset string, signedShares, quote int64) error {
	side := ledger.Sell
	bps := 10000 - e.config.SlippageBPS
	shares := -signedShares
	if signedShares > 0 {
		side = ledger.Buy
		bps = 10000 + e.config.SlippageBPS
		shares = signedShares
	}
	price, err := ratio(quote, bps, 10000, true)
	if err != nil {
		return err
	}
	if price == 0 {
		return nil
	}
	cash := e.state.Accounts[ledger.Cash]
	if side == ledger.Buy {
		shares = min(shares, max(0, cash-e.config.FeeCents)/price)
	}
	shares = min(shares, ledger.Limit/ledger.ShareScale)
	if shares == 0 {
		return nil
	}
	gross, err := ratio(shares, price, 1, false)
	if err != nil {
		return err
	}
	if side == ledger.Sell && e.config.FeeCents > cash+gross {
		return nil
	}
	if e.result.TurnoverCents > ledger.Limit-gross || e.result.TotalFees > ledger.Limit-e.config.FeeCents {
		return ledger.ErrLimit
	}
	if err = e.post(ledger.Event{Kind: side, Instrument: asset, Quantity: shares * ledger.ShareScale, Price: price, Fee: e.config.FeeCents}); err != nil {
		return err
	}
	e.result.Fills = append(e.result.Fills, Fill{day, asset, side, shares, price, e.config.FeeCents})
	e.result.TurnoverCents += gross
	e.result.TotalFees += e.config.FeeCents
	return nil
}
