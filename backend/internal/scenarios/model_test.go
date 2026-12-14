package scenarios

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/compute"
	"github.com/hraparla06/QuantForge/backend/internal/research"
	"testing"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

func TestPlanBindsAssumptionsToEvidence(t *testing.T) {
	report := researchFixture(t)
	base := Baseline{Assets: []string{"SYN", "PEER"}, Simulation: scheduler.Request{
		SchemaVersion: 1, AnnualDrift: []float64{0.06, 0.07}, AnnualCovariance: [][]float64{{.04, .01}, {.01, .09}},
		Weights: []float64{.6, .4}, Paths: 1000, Steps: 20, Seed: 42}}
	spec := Assumption{Author: "local-analyst", DriftShockBPS: -250, Event: 0}
	if _, _, err := Prepare(report, base, spec); err == nil {
		t.Fatal("unconfirmed assumption accepted")
	}
	spec.Confirmed = true
	first, paired, err := Prepare(report, base, spec)
	if err != nil {
		t.Fatal(err)
	}
	if paired.Seed != base.Simulation.Seed || math.Abs(paired.AnnualDrift[0]-.035) > 1e-14 ||
		paired.AnnualDrift[1] != .07 || base.Simulation.AnnualDrift[0] != .06 {
		t.Fatalf("stress changed unintended inputs: %+v", paired)
	}
	second, _, err := Prepare(report, base, spec)
	if err != nil || first.ID != second.ID {
		t.Fatal("same proposal changed identity")
	}
	spec.DriftShockBPS = 501
	if _, _, err := Prepare(report, base, spec); err == nil {
		t.Fatal("out-of-policy shock accepted")
	}
	bad := report
	bad.Events = append([]json.RawMessage(nil), report.Events...)
	bad.Events[0] = json.RawMessage(`{"status":"unverified"}`)
	spec.DriftShockBPS = -250
	if _, _, err := Prepare(bad, base, spec); err == nil {
		t.Fatal("unverified evidence accepted")
	}
}

func researchFixture(t *testing.T) research.VerifiedReport {
	t.Helper()
	h := strings.Repeat("a", 64)
	return research.VerifiedReport{Hash: h, Instrument: "SYN", Snapshot: h, Thesis: h,
		AsOf:   time.Date(2024, 3, 2, 0, 0, 0, 0, time.UTC),
		Events: []json.RawMessage{json.RawMessage(`{"kind":"guidance","metric":"revenue","period":"FY2024","status":"verified","instrument":"SYN","citation":{"id":"issuer","quote":"Guidance revenue FY2024 changed from 100 to 120 USD million.","known_at":"2024-03-01T00:00:00Z","start":0,"end":60,"text_sha256":"` + h + `"}}`)}}
}

func TestCompareRejectsMixedBuilds(t *testing.T) {
	base := Baseline{Assets: []string{"SYN"}, Simulation: scheduler.Request{
		SchemaVersion: 1, AnnualDrift: []float64{.05}, AnnualCovariance: [][]float64{{.04}},
		Weights: []float64{1}, Paths: 100, Steps: 5, Seed: 7}}
	plan, altered, err := Prepare(researchFixture(t), base, Assumption{Author: "test", Confirmed: true, DriftShockBPS: -100})
	if err != nil {
		t.Fatal(err)
	}
	one, two, err := inputBytes(plan, altered)
	if err != nil {
		t.Fatal(err)
	}
	summary := compute.RiskSummary{Model: "gbm-v1", RNG: "philox4x32-10-box-muller-v1", VaR: .1, ES: .15, Variance: .01}
	first := Run{Input: checksum(one), Result: strings.Repeat("a", 64), Engine: strings.Repeat("a", 64), Summary: summary}
	second := Run{Input: checksum(two), Result: strings.Repeat("b", 64), Engine: strings.Repeat("b", 64), Summary: summary}
	if _, err = Compare(plan, altered, first, second); err == nil {
		t.Fatal("mixed engine pair accepted")
	}
	second.Engine = first.Engine
	second.Summary.VaR = .12
	second.Summary.ES = .21
	report, err := Compare(plan, altered, first, second)
	if err != nil || math.Abs(report.DeltaVaR-.02) > 1e-14 || math.Abs(report.DeltaES-.06) > 1e-14 ||
		math.Abs(report.Exposure[0].VolatilityContribution-.2) > 1e-14 {
		t.Fatalf("risk comparison: %+v %v", report, err)
	}
}

func TestConfirmRejectsFallbackAndDifferentRandomStreams(t *testing.T) {
	proof := researchFixture(t)
	base := Baseline{Assets: []string{"SYN"}, Simulation: scheduler.Request{
		SchemaVersion: 1, AnnualDrift: []float64{.06}, AnnualCovariance: [][]float64{{.04}}, Weights: []float64{1},
		Paths: 1000, Steps: 20, Seed: 42}}
	assumption := Assumption{Author: "local", Confirmed: true, DriftShockBPS: -250}
	proof.Fallback = true
	if _, _, err := Prepare(proof, base, assumption); err == nil {
		t.Fatal("a failed model fallback silently authorized a scenario")
	}
	proof.Fallback = false
	plan, alternate, err := Prepare(proof, base, assumption)
	if err != nil {
		t.Fatal(err)
	}
	alternate.Seed++
	if _, _, err := inputBytes(plan, alternate); err == nil {
		t.Fatal("different random stream accepted")
	}
}
