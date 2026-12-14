// Package scenarios records explicitly confirmed research-linked hypotheses.
package scenarios

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/compute"
	"github.com/hraparla06/QuantForge/backend/internal/research"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

const ModelVersion = "gbm-drift-stress-v1"
const MaxShockBPS = 500

var id = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._/-]{0,127}$`)
var hashID = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Baseline struct {
	Assets     []string          `json:"assets"`
	Simulation scheduler.Request `json:"simulation"`
}

type Assumption struct {
	Author        string `json:"author"`
	Event         int    `json:"event_index"`
	DriftShockBPS int64  `json:"annual_drift_shock_bps"`
	Confirmed     bool   `json:"confirmed"`
}

type Evidence struct {
	Kind       string `json:"kind"`
	Metric     string `json:"metric"`
	Period     string `json:"period"`
	Instrument string `json:"instrument"`
	Status     string `json:"status"`
	Citation   struct {
		ID       string `json:"id"`
		URL      string `json:"url"`
		Quote    string `json:"quote"`
		TextHash string `json:"text_sha256"`
		Known    string `json:"known_at"`
		Start    int    `json:"start"`
		End      int    `json:"end"`
	} `json:"citation"`
}

type Plan struct {
	Engine           string     `json:"engine_sha256,omitempty"`
	ID               string     `json:"id,omitempty"`
	Version          string     `json:"version"`
	Research         string     `json:"research_report_sha256"`
	ResearchSnapshot string     `json:"research_snapshot_sha256"`
	Thesis           string     `json:"thesis_sha256"`
	EvidenceID       string     `json:"evidence_sha256"`
	Evidence         Evidence   `json:"evidence"`
	Assumption       Assumption `json:"assumption"`
	Baseline         Baseline   `json:"baseline"`
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func shock(base scheduler.Request, index int, bps int64) (scheduler.Request, error) {
	altered := base
	altered.AnnualDrift = slices.Clone(base.AnnualDrift)
	altered.AnnualDrift[index] += float64(bps) / 10000
	if err := altered.Validate(); err != nil {
		return scheduler.Request{}, err
	}
	return altered, nil
}

func Prepare(report research.VerifiedReport, base Baseline, assumption Assumption) (Plan, scheduler.Request, error) {
	reject := func(message string) (Plan, scheduler.Request, error) {
		return Plan{}, scheduler.Request{}, errors.New(message)
	}
	if !assumption.Confirmed || !id.MatchString(assumption.Author) || assumption.DriftShockBPS == 0 ||
		assumption.DriftShockBPS < -MaxShockBPS || assumption.DriftShockBPS > MaxShockBPS {
		return reject("an identified analyst must confirm a nonzero shock of at most 500 basis points")
	}
	if report.Fallback || !hashID.MatchString(report.Hash) || !hashID.MatchString(report.Snapshot) ||
		!hashID.MatchString(report.Thesis) || !id.MatchString(report.Instrument) || report.AsOf.IsZero() ||
		assumption.Event < 0 || assumption.Event >= len(report.Events) {
		return reject("a verified research event without model fallback is required")
	}
	var evidence Evidence
	raw := report.Events[assumption.Event]
	if err := json.Unmarshal(raw, &evidence); err != nil || evidence.Instrument != report.Instrument ||
		evidence.Status != "verified" || !id.MatchString(evidence.Citation.ID) ||
		!hashID.MatchString(evidence.Citation.TextHash) || evidence.Citation.Start < 0 ||
		evidence.Citation.End <= evidence.Citation.Start || evidence.Citation.Quote == "" {
		return reject("the selected event lacks verified source evidence")
	}
	known, err := time.Parse(time.RFC3339Nano, evidence.Citation.Known)
	if err != nil || known.After(report.AsOf) {
		return reject("evidence was unavailable at the report cutoff")
	}
	switch evidence.Kind {
	case "guidance", "earnings", "margin":
	default:
		return reject("the event type has no approved drift-stress mapping")
	}
	if err := base.Simulation.Validate(); err != nil || base.Simulation.Paths < 2 || len(base.Assets) != len(base.Simulation.Weights) {
		return reject("invalid baseline simulation")
	}
	seen := make(map[string]bool)
	for _, asset := range base.Assets {
		if !id.MatchString(asset) || seen[asset] {
			return reject("baseline assets must have unique identities")
		}
		seen[asset] = true
	}
	index := slices.Index(base.Assets, report.Instrument)
	if index < 0 {
		return reject("the cited instrument is absent from the baseline")
	}
	altered, err := shock(base.Simulation, index, assumption.DriftShockBPS)
	if err != nil {
		return reject("shock exceeds the native model limits")
	}
	plan := Plan{Version: ModelVersion, Research: report.Hash, ResearchSnapshot: report.Snapshot, Thesis: report.Thesis,
		EvidenceID: checksum(raw), Evidence: evidence, Assumption: assumption, Baseline: base}
	plan.ID, err = planIdentity(plan)
	return plan, altered, err
}

func planIdentity(plan Plan) (string, error) {
	plan.ID = ""
	data, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	return checksum(data), nil
}

func BindEngine(plan Plan, engine string) (Plan, error) {
	identity, err := planIdentity(plan)
	if err != nil || identity != plan.ID || (plan.Engine != "" && plan.Engine != engine) {
		return Plan{}, errors.New("cannot bind a changed manifest")
	}
	if !hashID.MatchString(engine) {
		return Plan{}, errors.New("invalid engine identity")
	}
	plan.Engine = engine
	plan.ID, err = planIdentity(plan)
	return plan, err
}

type Exposure struct {
	Asset                  string  `json:"asset"`
	InitialWeight          float64 `json:"initial_weight"`
	BaselineHorizonWeight  float64 `json:"baseline_expected_value_weight"`
	ScenarioHorizonWeight  float64 `json:"scenario_expected_value_weight"`
	VolatilityContribution float64 `json:"initial_annual_volatility_contribution"`
}

type Run struct {
	JobID   string              `json:"job_id,omitempty"`
	RunID   string              `json:"run_id,omitempty"`
	Input   string              `json:"input_sha256"`
	Result  string              `json:"result_sha256"`
	Engine  string              `json:"engine_sha256"`
	Summary compute.RiskSummary `json:"summary"`
}

type Report struct {
	Plan                  Plan       `json:"plan"`
	Baseline              Run        `json:"baseline"`
	Scenario              Run        `json:"scenario"`
	DeltaVaR              float64    `json:"delta_var"`
	DeltaES               float64    `json:"delta_es"`
	Exposure              []Exposure `json:"exposure"`
	Paths                 uint32     `json:"paths"`
	HorizonSteps          uint32     `json:"horizon_steps"`
	Confidence            float64    `json:"confidence"`
	MeanDeltaSEUpperBound float64    `json:"mean_terminal_difference_se_upper_bound"`
	Limitations           string     `json:"limitations"`
}

func exposures(plan Plan, altered scheduler.Request) []Exposure {
	base := plan.Baseline.Simulation
	horizon := float64(base.Steps) / 252
	n := len(base.Weights)
	loadings := make([]float64, n)
	one, two := make([]float64, n), make([]float64, n)
	var variance, sumOne, sumTwo float64
	for i, weight := range base.Weights {
		for j, other := range base.Weights {
			loadings[i] += base.AnnualCovariance[i][j] * other
		}
		variance += weight * loadings[i]
		one[i] = weight * math.Exp(base.AnnualDrift[i]*horizon)
		two[i] = weight * math.Exp(altered.AnnualDrift[i]*horizon)
		sumOne += one[i]
		sumTwo += two[i]
	}
	sigma := math.Sqrt(max(0, variance))
	result := make([]Exposure, n)
	for i, asset := range plan.Baseline.Assets {
		value := Exposure{Asset: asset, InitialWeight: base.Weights[i],
			BaselineHorizonWeight: one[i] / sumOne, ScenarioHorizonWeight: two[i] / sumTwo}
		if sigma > 0 {
			value.VolatilityContribution = base.Weights[i] * loadings[i] / sigma
		}
		result[i] = value
	}
	return result
}

func Compare(plan Plan, altered scheduler.Request, baseline, scenario Run) (Report, error) {
	one, two, err := inputBytes(plan, altered)
	if err != nil {
		return Report{}, err
	}
	if checksum(one) != baseline.Input || checksum(two) != scenario.Input {
		return Report{}, errors.New("paired results do not match the confirmed inputs")
	}
	for _, run := range []Run{baseline, scenario} {
		if !hashID.MatchString(run.Engine) || !hashID.MatchString(run.Result) || !hashID.MatchString(run.Input) ||
			run.Summary.Model != "gbm-v1" || !strings.HasPrefix(run.Summary.RNG, "philox") {
			return Report{}, errors.New("run lacks required version and artifact references")
		}
	}
	if baseline.Engine != scenario.Engine || baseline.Summary.RNG != scenario.Summary.RNG ||
		plan.Engine != "" && baseline.Engine != plan.Engine {
		return Report{}, errors.New("paired results require the same native engine and RNG")
	}
	n := plan.Baseline.Simulation.Paths
	return Report{Plan: plan, Baseline: baseline, Scenario: scenario,
		DeltaVaR: scenario.Summary.VaR - baseline.Summary.VaR, DeltaES: scenario.Summary.ES - baseline.Summary.ES,
		Exposure: exposures(plan, altered), Paths: n, HorizonSteps: plan.Baseline.Simulation.Steps, Confidence: .95,
		MeanDeltaSEUpperBound: (math.Sqrt(baseline.Summary.Variance) + math.Sqrt(scenario.Summary.Variance)) / math.Sqrt(float64(n)),
		Limitations:           "Hypothetical drift stress, not a forecast. Conditional empirical loss tails at 95%; no VaR/ES confidence interval. Exposure ratios use expected asset values. Initial volatility contributions use the unchanged input covariance."}, nil
}
