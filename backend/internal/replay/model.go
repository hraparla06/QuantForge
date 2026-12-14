package replay

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/ledger"
)

type Session struct {
	Date  string    `json:"date"`
	Open  time.Time `json:"open"`
	Close time.Time `json:"close"`
}

type Observation struct {
	ID      string    `json:"id"`
	Asset   string    `json:"asset"`
	Session string    `json:"session"`
	Kind    string    `json:"kind"`
	At      time.Time `json:"available_at"`
	Price   int64     `json:"price_cents,omitempty"`
	Volume  int64     `json:"volume_shares,omitempty"`
	Field   string    `json:"field,omitempty"`
	Value   float64   `json:"value,omitempty"`
}

type Action struct {
	ID            string    `json:"id"`
	Asset         string    `json:"asset"`
	Session       string    `json:"session"`
	Known         time.Time `json:"known_at"`
	Kind          string    `json:"kind"`
	Numerator     int64     `json:"numerator,omitempty"`
	Denominator   int64     `json:"denominator,omitempty"`
	CentsPerShare int64     `json:"cents_per_share,omitempty"`
}

type Dataset struct {
	Sessions     []Session     `json:"sessions"`
	Assets       []string      `json:"assets"`
	Observations []Observation `json:"observations"`
	Actions      []Action      `json:"actions,omitempty"`
}

type Config struct {
	InitialCash      int64  `json:"initial_cash_cents"`
	FeeCents         int64  `json:"fee_cents"`
	SlippageBPS      int64  `json:"slippage_bps"`
	ParticipationBPS int64  `json:"participation_bps"`
	FirstDecision    string `json:"first_decision,omitempty"`
}

type ClosePoint struct {
	Session string `json:"session"`
	Price   int64  `json:"price_cents"`
	Volume  int64  `json:"volume_shares"`
}

type View struct {
	At          time.Time
	Session     string
	Assets      []string
	History     map[string][]ClosePoint
	Facts       map[string]map[string]float64
	FactPeriods map[string]map[string]string
}

type Targets map[string]int64
type Strategy func(View) (Targets, error)

type Decision struct {
	At      time.Time `json:"at"`
	Session string    `json:"session"`
	Targets Targets   `json:"targets_bps"`
}

type Fill struct {
	QuantityMicros int64       `json:"quantity_micros"`
	Session        string      `json:"session"`
	Asset          string      `json:"asset"`
	Side           ledger.Kind `json:"side"`
	Shares         int64       `json:"shares"`
	Price          int64       `json:"price_cents"`
	Fee            int64       `json:"fee_cents"`
}

type Mark struct {
	Session string   `json:"session"`
	Equity  int64    `json:"equity_cents"`
	Cash    int64    `json:"cash_cents"`
	Stale   []string `json:"stale,omitempty"`
}

type Result struct {
	Decisions     []Decision                 `json:"decisions"`
	Fills         []Fill                     `json:"fills"`
	Curve         []Mark                     `json:"curve"`
	Journal       []ledger.Record            `json:"journal"`
	FinalCash     int64                      `json:"final_cash_cents"`
	Positions     map[string]ledger.Position `json:"positions"`
	TurnoverCents int64                      `json:"turnover_cents"`
	TotalFees     int64                      `json:"fees_cents"`
}

func validDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() > 0
}

// Validate checks input bounds and timeline consistency without running a strategy.
func Validate(dataset Dataset, config Config) error {
	if len(dataset.Sessions) == 0 || len(dataset.Sessions) > 1500 || len(dataset.Assets) == 0 ||
		len(dataset.Assets) > 64 || len(dataset.Observations) > 100000 || len(dataset.Actions) > 10000 ||
		config.InitialCash <= 0 || config.InitialCash > ledger.Limit || config.FeeCents < 0 ||
		config.FeeCents > ledger.Limit || config.SlippageBPS < 0 || config.SlippageBPS >= 10000 ||
		config.ParticipationBPS < 0 || config.ParticipationBPS > 10000 ||
		(config.FirstDecision != "" && !validDate(config.FirstDecision)) {
		return errors.New("invalid replay bounds")
	}
	assets := make(map[string]bool)
	for _, asset := range dataset.Assets {
		if !ledger.ValidID(asset) || assets[asset] {
			return errors.New("invalid or duplicate asset")
		}
		assets[asset] = true
	}
	sessions := make(map[string]Session)
	ordered := slices.Clone(dataset.Sessions)
	slices.SortFunc(ordered, func(a, b Session) int { return strings.Compare(a.Date, b.Date) })
	for i, session := range ordered {
		if !validDate(session.Date) || !session.Open.Before(session.Close) ||
			session.Open.IsZero() || (i > 0 && (ordered[i-1].Date == session.Date ||
			!ordered[i-1].Close.Before(session.Open))) {
			return errors.New("invalid or overlapping trading sessions")
		}
		sessions[session.Date] = session
	}
	ids := make(map[string]bool)
	opens := make(map[[2]string]bool)
	for _, obs := range dataset.Observations {
		if !ledger.ValidID(obs.ID) || ids[obs.ID] || !assets[obs.Asset] || obs.At.IsZero() ||
			!validDate(obs.Session) {
			return fmt.Errorf("invalid observation %q", obs.ID)
		}
		ids[obs.ID] = true
		session, found := sessions[obs.Session]
		switch obs.Kind {
		case "open", "close":
			if !found || obs.Price <= 0 || obs.Price > ledger.Limit || obs.Volume < 0 ||
				obs.Volume > ledger.Limit {
				return errors.New("invalid observed price or volume")
			}
			if obs.Kind == "open" {
				key := [2]string{obs.Session, obs.Asset}
				if !obs.At.Equal(session.Open) || opens[key] {
					return errors.New("invalid opening quote timestamp or duplicate")
				}
				opens[key] = true
			} else if obs.At.Before(session.Close) {
				return errors.New("close published before session close")
			}
		case "fact":
			if obs.Session > obs.At.UTC().Format(time.DateOnly) || !ledger.ValidID(obs.Field) || math.IsInf(obs.Value, 0) || math.IsNaN(obs.Value) {
				return errors.New("invalid factor publication")
			}
		default:
			return errors.New("unknown observation kind")
		}
	}
	actionKeys := make(map[[3]string]bool)
	for _, action := range dataset.Actions {
		session, found := sessions[action.Session]
		key := [3]string{action.Session, action.Asset, action.Kind}
		if !found || !assets[action.Asset] || !ledger.ValidID(action.ID) || ids[action.ID] || actionKeys[key] ||
			action.Known.IsZero() || action.Known.After(session.Open) {
			return errors.New("invalid, late or duplicate corporate action")
		}
		ids[action.ID], actionKeys[key] = true, true
		if action.Kind == "split" && action.Numerator > 0 && action.Numerator <= ledger.Limit &&
			action.Denominator > 0 && action.Denominator <= ledger.Limit && action.CentsPerShare == 0 {
			continue
		}
		if action.Kind != "dividend" || action.CentsPerShare <= 0 || action.CentsPerShare > ledger.Limit ||
			action.Numerator != 0 || action.Denominator != 0 {
			return errors.New("invalid corporate action terms")
		}
	}
	return nil
}
