package scenarios

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/hraparla06/QuantForge/backend/internal/compute"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type Native interface {
	Run(context.Context, []byte, string) ([]byte, string, error)
}

func inputBytes(plan Plan, altered scheduler.Request) ([]byte, []byte, error) {
	identity, err := planIdentity(plan)
	if err != nil || identity != plan.ID || plan.Version != ModelVersion ||
		!plan.Assumption.Confirmed || plan.Evidence.Status != "verified" ||
		plan.Baseline.Simulation.Paths < 2 || len(plan.Baseline.Assets) != len(plan.Baseline.Simulation.Weights) ||
		plan.Assumption.DriftShockBPS == 0 || plan.Assumption.DriftShockBPS < -MaxShockBPS ||
		plan.Assumption.DriftShockBPS > MaxShockBPS {
		return nil, nil, errors.New("invalid confirmed scenario manifest")
	}
	index := slices.Index(plan.Baseline.Assets, plan.Evidence.Instrument)
	if index < 0 || index >= len(plan.Baseline.Simulation.AnnualDrift) {
		return nil, nil, errors.New("missing stress instrument")
	}
	expected, err := shock(plan.Baseline.Simulation, index, plan.Assumption.DriftShockBPS)
	if err != nil {
		return nil, nil, err
	}
	one, err := json.Marshal(plan.Baseline.Simulation)
	if err != nil {
		return nil, nil, err
	}
	two, err := json.Marshal(altered)
	if err != nil {
		return nil, nil, err
	}
	wanted, err := json.Marshal(expected)
	if err != nil || !bytes.Equal(two, wanted) {
		return nil, nil, errors.New("stressed input differs from confirmed hypothesis")
	}
	return one, two, nil
}

func localRun(ctx context.Context, engine Native, artifacts *storage.Artifacts, input []byte, expected string) (Run, error) {
	inputHash, err := artifacts.Put(input)
	if err != nil {
		return Run{}, err
	}
	data, binary, err := engine.Run(ctx, input, expected)
	if err != nil {
		return Run{}, err
	}
	summary, err := compute.DecodeSummary(data)
	if err != nil {
		return Run{}, err
	}
	digest, err := artifacts.Put(data)
	if err != nil {
		return Run{}, err
	}
	return Run{Input: inputHash, Result: digest, Engine: binary, Summary: summary}, nil
}

func ExecuteLocal(ctx context.Context, plan Plan, altered scheduler.Request, engine Native, artifacts *storage.Artifacts) (string, Report, error) {
	one, two, err := inputBytes(plan, altered)
	if err != nil {
		return "", Report{}, err
	}
	baseline, err := localRun(ctx, engine, artifacts, one, plan.Engine)
	if err != nil {
		return "", Report{}, err
	}
	scenario, err := localRun(ctx, engine, artifacts, two, baseline.Engine)
	if err != nil {
		return "", Report{}, err
	}
	report, err := Compare(plan, altered, baseline, scenario)
	if err != nil {
		return "", Report{}, err
	}
	return saveReport(report, artifacts)
}

func saveReport(report Report, artifacts *storage.Artifacts) (string, Report, error) {
	data, err := json.Marshal(report)
	if err != nil {
		return "", Report{}, err
	}
	digest, err := artifacts.Put(data)
	return digest, report, err
}
