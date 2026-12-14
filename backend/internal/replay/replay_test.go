package replay

import (
	"testing"
	"time"
)

func example() Dataset {
	at := func(day, hour int) time.Time { return time.Date(2024, 1, day, hour, 0, 0, 0, time.UTC) }
	return Dataset{
		Sessions: []Session{{"2024-01-02", at(2, 14), at(2, 21)}, {"2024-01-03", at(3, 14), at(3, 21)}, {"2024-01-04", at(4, 14), at(4, 21)}},
		Assets:   []string{"abc"},
		Observations: []Observation{
			{ID: "close-1", Asset: "abc", Session: "2024-01-02", Kind: "close", At: at(2, 21), Price: 1000, Volume: 100},
			{ID: "open-3", Asset: "abc", Session: "2024-01-04", Kind: "open", At: at(4, 14), Price: 1200},
			{ID: "close-3", Asset: "abc", Session: "2024-01-04", Kind: "close", At: at(4, 21), Price: 1300, Volume: 100},
			{ID: "original", Asset: "abc", Session: "2023-12-31", Kind: "fact", At: at(2, 20), Field: "quality", Value: 2},
			{ID: "amended", Asset: "abc", Session: "2023-12-31", Kind: "fact", At: at(4, 20), Field: "quality", Value: 4},
		},
	}
}

func TestClockSeparatesSignalsAndFills(t *testing.T) {
	dataset := example()
	var first View
	results, err := Run(dataset, Config{InitialCash: 12000}, func(view View) (Targets, error) {
		if len(view.History["abc"]) == 1 && first.At.IsZero() {
			first = view
			return Targets{"abc": 10000}, nil
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Facts["abc"]["quality"] != 2 || len(first.History["abc"]) != 1 {
		t.Fatal("initial view saw later data or was mutated after decision")
	}
	if len(results.Fills) != 1 || results.Fills[0].Session != "2024-01-04" ||
		results.Fills[0].Price != 1200 || results.FinalCash != 0 {
		t.Fatalf("missing-open carry forward or cash accounting failed: %+v", results)
	}
}

func TestExecutionCostsLiquidityAndActions(t *testing.T) {
	dataset := example()
	start := dataset.Sessions[0].Close
	open := dataset.Sessions[1].Open
	dataset.Observations = append(dataset.Observations, Observation{ID: "open-2", Asset: "abc", Session: "2024-01-03", Kind: "open", At: open, Price: 1000},
		Observation{ID: "close-2", Asset: "abc", Session: "2024-01-03", Kind: "close", At: dataset.Sessions[1].Close, Price: 1000, Volume: 100})
	dataset.Actions = []Action{{ID: "split", Asset: "abc", Session: "2024-01-04", Known: start, Kind: "split", Numerator: 2, Denominator: 1}}
	result, err := Run(dataset, Config{InitialCash: 12000, FeeCents: 20, SlippageBPS: 100, ParticipationBPS: 500}, func(view View) (Targets, error) {
		if view.At.Equal(start) {
			return Targets{"abc": 10000}, nil
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Fills) != 1 || result.Fills[0].Shares != 5 || result.Fills[0].Price != 1010 ||
		result.FinalCash != 6930 || result.Positions["abc"].Quantity != 10000000 ||
		result.Positions["abc"].Basis != 5050 {
		t.Fatalf("unexpected cost, participation or split: %+v", result)
	}
}
