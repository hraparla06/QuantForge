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

func TestSplitNormalizesBookValueAndLiquidatesFractionalResidual(t *testing.T) {
	data := example()
	data.Actions = []Action{{ID: "split", Asset: "abc", Session: "2024-01-03", Known: data.Sessions[0].Close,
		Kind: "split", Numerator: 3, Denominator: 2}}
	open := data.Sessions[1].Open
	// Move the split to a new session after the initial fill, but before a
	// later zero-weight decision and its fill at the next eligible open.
	data.Sessions = append(data.Sessions, Session{"2024-01-05", data.Sessions[2].Open.Add(24 * time.Hour), data.Sessions[2].Close.Add(24 * time.Hour)})
	data.Actions[0].Session = "2024-01-04"
	data.Observations = append(data.Observations,
		Observation{ID: "open-2", Asset: "abc", Session: "2024-01-03", Kind: "open", At: open, Price: 1000},
		Observation{ID: "open-4", Asset: "abc", Session: "2024-01-05", Kind: "open", At: data.Sessions[3].Open, Price: 1000},
		Observation{ID: "close-4", Asset: "abc", Session: "2024-01-05", Kind: "close", At: data.Sessions[3].Close, Price: 1000, Volume: 100},
		Observation{ID: "book", Asset: "abc", Session: "2023-12-31", Kind: "fact", At: data.Sessions[0].Close,
			Field: "book_value_per_share_cents", Value: 1500})
	result, err := Run(data, Config{InitialCash: 1000}, func(view View) (Targets, error) {
		switch view.Session {
		case "2024-01-02":
			return Targets{"abc": 10000}, nil
		case "2024-01-04":
			if view.Facts["abc"]["book_value_per_share_cents"] != 1000 {
				t.Fatal("per-share book value did not follow share units")
			}
			return Targets{}, nil
		default:
			return nil, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Fills) != 2 || result.Fills[1].QuantityMicros != 1500000 || len(result.Positions) != 0 {
		t.Fatalf("fractional liquidation failed: %+v", result.Fills)
	}
}
