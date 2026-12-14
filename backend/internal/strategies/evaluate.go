package strategies

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/hraparla06/QuantForge/backend/internal/replay"
)

type Backtest struct {
	Snapshot        string        `json:"snapshot_sha256"`
	Strategy        Spec          `json:"strategy"`
	Config          replay.Config `json:"config"`
	ReplayVersion   string        `json:"replay_version"`
	Coverage        string        `json:"coverage"`
	TotalReturn     float64       `json:"total_return"`
	BenchmarkReturn float64       `json:"benchmark_total_return"`
	MaxDrawdown     float64       `json:"max_drawdown"`
	Turnover        float64       `json:"turnover"`
	Portfolio       replay.Result `json:"portfolio"`
	Benchmark       replay.Result `json:"benchmark"`
}

func Canonical(dataset replay.Dataset) ([]byte, error) {
	dataset.Assets = slices.Clone(dataset.Assets)
	dataset.Sessions = slices.Clone(dataset.Sessions)
	dataset.Observations = slices.Clone(dataset.Observations)
	dataset.Actions = slices.Clone(dataset.Actions)
	slices.Sort(dataset.Assets)
	for i, session := range dataset.Sessions {
		session.Open = session.Open.UTC()
		session.Close = session.Close.UTC()
		dataset.Sessions[i] = session
	}
	for i, observed := range dataset.Observations {
		observed.At = observed.At.UTC()
		dataset.Observations[i] = observed
	}
	for i, action := range dataset.Actions {
		action.Known = action.Known.UTC()
		dataset.Actions[i] = action
	}
	slices.SortFunc(dataset.Sessions, func(a, b replay.Session) int { return strings.Compare(a.Date, b.Date) })
	slices.SortFunc(dataset.Observations, func(a, b replay.Observation) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(dataset.Actions, func(a, b replay.Action) int { return strings.Compare(a.ID, b.ID) })
	return json.Marshal(dataset)
}

func reportMetrics(result replay.Result, config replay.Config) (total, drawdown float64) {
	peak := config.InitialCash
	last := peak
	for _, day := range result.Curve {
		last = day.Equity
		peak = max(peak, last)
		drawdown = max(drawdown, 1-float64(last)/float64(peak))
	}
	return float64(last)/float64(config.InitialCash) - 1, drawdown
}

func BacktestRun(dataset replay.Dataset, config replay.Config, spec Spec) (Backtest, error) {
	strategy, err := New(spec)
	if err != nil {
		return Backtest{}, err
	}
	portfolio, err := replay.Run(dataset, config, strategy)
	if err != nil {
		return Backtest{}, err
	}
	baseline, err := New(Spec{Name: "buy-hold"})
	if err != nil {
		return Backtest{}, err
	}
	benchmark, err := replay.Run(dataset, config, baseline)
	if err != nil {
		return Backtest{}, err
	}
	canonical, err := Canonical(dataset)
	if err != nil {
		return Backtest{}, err
	}
	hash := sha256.Sum256(canonical)
	returnValue, drawdown := reportMetrics(portfolio, config)
	benchmarkReturn, _ := reportMetrics(benchmark, config)
	return Backtest{Snapshot: hex.EncodeToString(hash[:]), Strategy: spec, Config: config, ReplayVersion: "daily-replay-v1",
		Coverage:    "fixed input universe; delisting proceeds and historical universe membership are not modeled",
		TotalReturn: returnValue, BenchmarkReturn: benchmarkReturn, MaxDrawdown: drawdown,
		Turnover:  float64(portfolio.TurnoverCents) / float64(config.InitialCash),
		Portfolio: portfolio, Benchmark: benchmark}, nil
}

type Window struct {
	Train      int `json:"train_sessions"`
	Validation int `json:"validation_sessions"`
	Holdout    int `json:"holdout_sessions"`
	Step       int `json:"step_sessions"`
}

type Candidate struct {
	Strategy         Spec    `json:"strategy"`
	TrainReturn      float64 `json:"train_return"`
	ValidationReturn float64 `json:"validation_return"`
}

type Fold struct {
	TrainStart      string      `json:"train_start"`
	ValidationStart string      `json:"validation_start"`
	HoldoutStart    string      `json:"holdout_start"`
	HoldoutEnd      string      `json:"holdout_end"`
	Candidates      []Candidate `json:"candidates"`
	Selected        Spec        `json:"selected"`
	Holdout         Backtest    `json:"holdout"`
}

func through(dataset replay.Dataset, ordered []replay.Session, end int) replay.Dataset {
	result := replay.Dataset{Assets: dataset.Assets, Sessions: ordered[:end+1]}
	cutoff := ordered[end].Close
	last := ordered[end].Date
	for _, obs := range dataset.Observations {
		if obs.Session <= last && !obs.At.After(cutoff) {
			result.Observations = append(result.Observations, obs)
		}
	}
	for _, action := range dataset.Actions {
		if action.Session <= last {
			result.Actions = append(result.Actions, action)
		}
	}
	return result
}

func scoreWindow(dataset replay.Dataset, config replay.Config, spec Spec) (float64, error) {
	strategy, err := New(spec)
	if err != nil {
		return 0, err
	}
	result, err := replay.Run(dataset, config, strategy)
	if err != nil {
		return 0, err
	}
	total, _ := reportMetrics(result, config)
	return total, nil
}

// WalkForward evaluates every candidate in train and validation periods. The
// best validation return wins (train and input order break ties) before the
// held-out data is passed to the selected strategy.
func WalkForward(dataset replay.Dataset, config replay.Config, candidates []Spec, window Window) ([]Fold, error) {
	if err := replay.Validate(dataset, config); err != nil {
		return nil, err
	}
	n := len(dataset.Sessions)
	if n > 1500 || window.Train < 2 || window.Validation < 2 || window.Holdout < 2 ||
		window.Train > n || window.Validation > n || window.Holdout > n ||
		window.Step < window.Holdout || window.Step > n ||
		window.Train+window.Validation+window.Holdout > n || len(candidates) == 0 || len(candidates) > 12 {
		return nil, errors.New("invalid chronological window or candidate count")
	}
	ordered := slices.Clone(dataset.Sessions)
	slices.SortFunc(ordered, func(a, b replay.Session) int { return strings.Compare(a.Date, b.Date) })
	var folds []Fold
	for start := 0; start+window.Train+window.Validation+window.Holdout <= n; start += window.Step {
		if len(folds) >= 32 {
			return nil, errors.New("walk-forward exceeds 32 folds")
		}
		validation := start + window.Train
		holdout := validation + window.Validation
		end := holdout + window.Holdout - 1
		fold := Fold{TrainStart: ordered[start].Date, ValidationStart: ordered[validation].Date,
			HoldoutStart: ordered[holdout].Date, HoldoutEnd: ordered[end].Date}
		best := 0
		trainData := through(dataset, ordered, validation-1)
		validateData := through(dataset, ordered, holdout-1)
		for _, spec := range candidates {
			config.FirstDecision = fold.TrainStart
			train, err := scoreWindow(trainData, config, spec)
			if err != nil {
				return nil, err
			}
			config.FirstDecision = fold.ValidationStart
			validationScore, err := scoreWindow(validateData, config, spec)
			if err != nil {
				return nil, err
			}
			fold.Candidates = append(fold.Candidates, Candidate{spec, train, validationScore})
			previous := fold.Candidates[best]
			if validationScore > previous.ValidationReturn ||
				validationScore == previous.ValidationReturn && train > previous.TrainReturn {
				best = len(fold.Candidates) - 1
			}
		}
		fold.Selected = fold.Candidates[best].Strategy
		config.FirstDecision = fold.HoldoutStart
		heldOut, err := BacktestRun(through(dataset, ordered, end), config, fold.Selected)
		if err != nil {
			return nil, err
		}
		fold.Holdout = heldOut
		folds = append(folds, fold)
	}
	return folds, nil
}
