package scenarios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hraparla06/QuantForge/backend/internal/compute"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type SQL interface {
	Query(context.Context, string) ([]byte, error)
}
type Queue interface {
	Job(context.Context, string) (scheduler.Job, error)
}

type Store struct {
	SQL       SQL
	Queue     Queue
	Artifacts *storage.Artifacts
}

type Pair struct {
	ID          string `json:"id"`
	PlanHash    string `json:"plan_hash"`
	BaselineJob string `json:"baseline_job"`
	ScenarioJob string `json:"scenario_job"`
	ReportHash  string `json:"report_hash,omitempty"`
}

func (s Store) row(ctx context.Context, sql string) (Pair, error) {
	payload, err := s.SQL.Query(ctx, sql)
	if err != nil {
		return Pair{}, err
	}
	if len(payload) == 0 {
		return Pair{}, scheduler.ErrMissing
	}
	var pair Pair
	err = json.Unmarshal(payload, &pair)
	return pair, err
}

// Enqueue stores both inputs before atomically creating their independent jobs
// and the shared manifest. Conflict retries reuse the same two job identities.
func (s Store) Enqueue(ctx context.Context, plan Plan, altered scheduler.Request) (Pair, error) {
	if !hashID.MatchString(plan.Engine) {
		return Pair{}, errors.New("queueing requires a pinned engine binary")
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return Pair{}, err
	}
	planHash, err := s.Artifacts.Put(data)
	if err != nil {
		return Pair{}, err
	}
	baseline, scenario, err := inputBytes(plan, altered)
	if err != nil {
		return Pair{}, err
	}
	one, err := s.Artifacts.Put(baseline)
	if err != nil {
		return Pair{}, err
	}
	two, err := s.Artifacts.Put(scenario)
	if err != nil {
		return Pair{}, err
	}
	key := scheduler.SQLText(plan.ID)
	firstScope := scheduler.SQLText("scenario:baseline:" + plan.Engine)
	secondScope := scheduler.SQLText("scenario:stress:" + plan.Engine)
	query := fmt.Sprintf(`WITH submitted AS (
		INSERT INTO quantforge.jobs(id,run_id,scope,idempotency_key,input_hash)
		VALUES (gen_random_uuid(),gen_random_uuid(),%s,%s,%s),
		       (gen_random_uuid(),gen_random_uuid(),%s,%s,%s)
		ON CONFLICT (scope,idempotency_key) DO UPDATE SET idempotency_key=EXCLUDED.idempotency_key
		RETURNING id,scope,input_hash
	), paired AS (
		INSERT INTO quantforge.scenario_pairs(id,plan_hash,baseline_job,scenario_job)
		VALUES (%s,%s,
			(SELECT id FROM submitted WHERE scope=%s AND input_hash=%s),
			(SELECT id FROM submitted WHERE scope=%s AND input_hash=%s))
		ON CONFLICT (id) DO UPDATE SET id=EXCLUDED.id RETURNING *
	) SELECT row_to_json(paired) FROM paired`, firstScope, key, scheduler.SQLText(one), secondScope, key, scheduler.SQLText(two),
		key, scheduler.SQLText(planHash), firstScope, scheduler.SQLText(one), secondScope, scheduler.SQLText(two))
	pair, err := s.row(ctx, query)
	if err == nil && (pair.ID != plan.ID || pair.PlanHash != planHash) {
		return Pair{}, scheduler.ErrConflict
	}
	return pair, err
}

func (s Store) Pair(ctx context.Context, key string) (Pair, error) {
	if !hashID.MatchString(key) {
		return Pair{}, errors.New("invalid scenario identity")
	}
	return s.row(ctx, "SELECT row_to_json(p) FROM quantforge.scenario_pairs p WHERE id="+scheduler.SQLText(key))
}

func (s Store) run(ctx context.Context, id string) (Run, error) {
	job, err := s.Queue.Job(ctx, id)
	if err != nil {
		return Run{}, err
	}
	if job.Status != "succeeded" {
		return Run{}, fmt.Errorf("job %s status is %s", job.ID, job.Status)
	}
	data, err := s.Artifacts.Get(job.ResultHash)
	if err != nil {
		return Run{}, err
	}
	summary, err := compute.DecodeSummary(data)
	if err != nil {
		return Run{}, err
	}
	return Run{JobID: job.ID, RunID: job.RunID, Input: job.InputHash, Result: job.ResultHash, Engine: job.EngineID, Summary: summary}, nil
}

func (s Store) Collect(ctx context.Context, key string) (string, Report, error) {
	pair, err := s.Pair(ctx, key)
	if err != nil {
		return "", Report{}, err
	}
	if pair.ReportHash != "" {
		data, err := s.Artifacts.Get(pair.ReportHash)
		if err != nil {
			return "", Report{}, err
		}
		var result Report
		err = json.Unmarshal(data, &result)
		return pair.ReportHash, result, err
	}
	data, err := s.Artifacts.Get(pair.PlanHash)
	if err != nil {
		return "", Report{}, err
	}
	var plan Plan
	if err = json.Unmarshal(data, &plan); err != nil || plan.ID != pair.ID || plan.Version != ModelVersion {
		return "", Report{}, errors.New("scenario manifest does not match its pair")
	}
	index := -1
	for i, asset := range plan.Baseline.Assets {
		if asset == plan.Evidence.Instrument {
			index = i
			break
		}
	}
	if index < 0 || index >= len(plan.Baseline.Simulation.AnnualDrift) {
		return "", Report{}, errors.New("scenario instrument is missing")
	}
	altered, err := shock(plan.Baseline.Simulation, index, plan.Assumption.DriftShockBPS)
	if err != nil {
		return "", Report{}, err
	}
	first, err := s.run(ctx, pair.BaselineJob)
	if err != nil {
		return "", Report{}, err
	}
	second, err := s.run(ctx, pair.ScenarioJob)
	if err != nil {
		return "", Report{}, err
	}
	report, err := Compare(plan, altered, first, second)
	if err != nil {
		return "", Report{}, err
	}
	hash, report, err := saveReport(report, s.Artifacts)
	if err != nil {
		return "", Report{}, err
	}
	updated, err := s.row(ctx, `WITH published AS (
		UPDATE quantforge.scenario_pairs SET report_hash=COALESCE(report_hash,`+scheduler.SQLText(hash)+`)
		WHERE id=`+scheduler.SQLText(key)+` RETURNING *
	) SELECT row_to_json(published) FROM published`)
	if err != nil {
		return "", Report{}, err
	}
	if updated.ReportHash != hash {
		return "", Report{}, scheduler.ErrConflict
	}
	return hash, report, nil
}
