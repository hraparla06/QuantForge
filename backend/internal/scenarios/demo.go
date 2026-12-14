package scenarios

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/ingestion"
	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
	"github.com/hraparla06/QuantForge/backend/internal/research"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type Demo struct {
	Previous research.Receipt `json:"prior_research"`
	Current  research.Receipt `json:"current_research"`
	Scenario string           `json:"scenario_id"`
	Report   string           `json:"report_sha256"`
}

func Fixture(ctx context.Context, rss []byte, base Baseline, worker research.Worker, engine Native, artifacts *storage.Artifacts) (Demo, error) {
	if len(base.Assets) == 0 {
		return Demo{}, errors.New("fixture requires baseline assets")
	}
	// Synthetic acquisition is modeled after both publications. Each report
	// uses its separate issuer release, preserving the prior archived evidence.
	cutoff := time.Date(2024, 3, 5, 16, 0, 0, 0, time.UTC)
	revisions, err := ingestion.RSS(rss, marketdata.Instrument{ID: base.Assets[0], Currency: "USD", Calendar: "XNYS"},
		"issuer.example", cutoff, false)
	if err != nil {
		return Demo{}, err
	}
	if len(revisions) != 2 {
		return Demo{}, errors.New("fixture requires two separately published releases")
	}
	slices.SortFunc(revisions, func(a, b marketdata.Revision) int { return a.Published.Compare(b.Published) })
	prior, err := Analyze(ctx, worker, revisions[0], cutoff, "")
	if err != nil {
		return Demo{}, err
	}
	current, err := Analyze(ctx, worker, revisions[1], cutoff, prior.Report)
	if err != nil {
		return Demo{}, err
	}
	proof, err := research.LoadReport(worker.Artifacts, current.Report)
	if err != nil {
		return Demo{}, err
	}
	plan, altered, err := Prepare(proof, base, Assumption{Author: "synthetic-fixture", DriftShockBPS: -250, Confirmed: true})
	if err != nil {
		return Demo{}, err
	}
	hash, _, err := ExecuteLocal(ctx, plan, altered, engine, artifacts)
	if err != nil {
		return Demo{}, err
	}
	return Demo{Previous: prior, Current: current, Scenario: plan.ID, Report: hash}, nil
}
