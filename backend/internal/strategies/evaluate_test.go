package strategies

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/replay"
)

func golden(t *testing.T) replay.Dataset {
	t.Helper()
	bytes, err := os.ReadFile("../../../testdata/golden/replay.json")
	if err != nil {
		t.Fatal(err)
	}
	var data replay.Dataset
	if err := json.Unmarshal(bytes, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReplayGoldenAndCanonicalOrdering(t *testing.T) {
	data := golden(t)
	config := replay.Config{InitialCash: 100000, FeeCents: 10, SlippageBPS: 10, ParticipationBPS: 1000}
	spec := Spec{Name: "momentum", Top: 1, Lookback: 3, Every: 2}
	first, err := BacktestRun(data, config, spec)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(data.Observations)
	slices.Reverse(data.Sessions)
	slices.Reverse(data.Assets)
	slices.Reverse(data.Actions)
	second, err := BacktestRun(data, config, spec)
	if err != nil {
		t.Fatal(err)
	}
	left, _ := json.Marshal(first)
	right, _ := json.Marshal(second)
	if !bytes.Equal(left, right) {
		t.Fatal("logical output changed after permuting dataset")
	}
	benchmark, err := BacktestRun(data, config, Spec{Name: "buy-hold"})
	if err != nil {
		t.Fatal(err)
	}
	if benchmark.TotalReturn != first.BenchmarkReturn || benchmark.TotalReturn != benchmark.BenchmarkReturn {
		t.Fatal("benchmark definition changed by selected strategy")
	}
	if len(first.Portfolio.Fills) == 0 || len(first.Portfolio.Decisions) == 0 || first.Portfolio.TotalFees == 0 {
		t.Fatal("strategy never executed cost-bearing fills")
	}
}

func TestWalkForwardFreezesSelectionBeforeHoldout(t *testing.T) {
	data := golden(t)
	config := replay.Config{InitialCash: 100000}
	candidates := []Spec{{Name: "equal-weight"}, {Name: "momentum", Top: 1, Lookback: 2}, {Name: "value-quality", Top: 1}}
	window := Window{Train: 4, Validation: 3, Holdout: 3, Step: 3}
	first, err := WalkForward(data, config, candidates, window)
	if err != nil || len(first) != 3 {
		t.Fatalf("walk-forward: %d %v", len(first), err)
	}
	holdoutStart := data.Sessions[7].Open
	for i := range data.Observations {
		event := &data.Observations[i]
		if !event.At.Before(holdoutStart) && event.Price > 0 {
			event.Price *= 2
		}
	}
	second, err := WalkForward(data, config, candidates, window)
	if err != nil {
		t.Fatal(err)
	}
	if first[0].Selected != second[0].Selected || !slices.Equal(first[0].Candidates, second[0].Candidates) {
		t.Fatal("holdout price changes influenced candidate selection")
	}
	if first[0].Holdout.TotalReturn == second[0].Holdout.TotalReturn {
		t.Fatal("holdout mutation did not exercise the evaluation path")
	}
}

func TestFuturePublicationCannotChangeEarlierDecision(t *testing.T) {
	data := golden(t)
	spec := Spec{Name: "value-quality", Top: 1}
	config := replay.Config{InitialCash: 100000}
	baseline, err := BacktestRun(data, config, spec)
	if err != nil {
		t.Fatal(err)
	}
	cutoff := data.Sessions[10].Close
	data.Observations = append(data.Observations, replay.Observation{ID: "future-amendment", Asset: data.Assets[0],
		Session: "2023-12-31", Kind: "fact", Field: "net_income", Value: 99999, At: cutoff.Add(time.Second)})
	altered, err := BacktestRun(data, config, spec)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for i, decision := range baseline.Portfolio.Decisions {
		if decision.At.After(cutoff) {
			break
		}
		a, _ := json.Marshal(decision)
		b, _ := json.Marshal(altered.Portfolio.Decisions[i])
		if !bytes.Equal(a, b) {
			t.Fatalf("future amendment changed %s", decision.Session)
		}
		count++
	}
	if count == 0 {
		t.Fatal("no earlier decisions verified")
	}
}

func TestWalkForwardRejectsMalformedEventBeyondLastFold(t *testing.T) {
	data := golden(t)
	data.Observations = append(data.Observations, replay.Observation{ID: "outside", Asset: data.Assets[0],
		Session: "2030-01-01", Kind: "close", At: time.Date(2030, 1, 1, 21, 0, 0, 0, time.UTC), Price: 100})
	_, err := WalkForward(data, replay.Config{InitialCash: 10000}, []Spec{{Name: "buy-hold"}},
		Window{Train: 4, Validation: 3, Holdout: 3, Step: 10})
	if err == nil {
		t.Fatal("invalid unused data tail was silently discarded")
	}
}
