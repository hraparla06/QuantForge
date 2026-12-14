package scheduler

import (
	"context"
	"errors"
	"math"
)

type Request struct {
	SchemaVersion    int         `json:"schema_version"`
	AnnualDrift      []float64   `json:"annual_drift"`
	AnnualCovariance [][]float64 `json:"annual_covariance"`
	Weights          []float64   `json:"weights"`
	Paths            uint32      `json:"paths"`
	Steps            uint32      `json:"steps"`
	Seed             uint64      `json:"seed"`
}

func (r Request) Validate() error {
	n := len(r.Weights)
	if r.SchemaVersion != 1 || n == 0 || n > 32 || len(r.AnnualDrift) != n ||
		len(r.AnnualCovariance) != n || r.Paths == 0 || r.Paths > 100000 ||
		r.Steps == 0 || r.Steps > 252 || uint64(r.Paths)*uint64(r.Steps)*uint64(n)*uint64(n) > 500000000 {
		return ErrInvalid
	}
	sum := 0.0
	for i, weight := range r.Weights {
		if !finite(weight) || weight < 0 || weight > 1 || !finite(r.AnnualDrift[i]) ||
			math.Abs(r.AnnualDrift[i]) > 10 || len(r.AnnualCovariance[i]) != n {
			return ErrInvalid
		}
		sum += weight
		for _, value := range r.AnnualCovariance[i] {
			if !finite(value) || math.Abs(value) > 100 {
				return ErrInvalid
			}
		}
	}
	if math.Abs(sum-1) > 1e-12 {
		return ErrInvalid
	}
	return nil
}

func finite(value float64) bool { return !math.IsInf(value, 0) && !math.IsNaN(value) }

var (
	ErrInvalid  = errors.New("invalid simulation")
	ErrMissing  = errors.New("record not found")
	ErrConflict = errors.New("idempotency key already used with a different request")
	ErrStale    = errors.New("attempt lease is no longer active")
)

type Job struct {
	Scope      string `json:"-"`
	ID         string `json:"id"`
	RunID      string `json:"run_id"`
	Status     string `json:"status"`
	InputHash  string `json:"input_hash"`
	ResultHash string `json:"result_hash,omitempty"`
	Attempt    int    `json:"attempt"`
	Failure    string `json:"failure,omitempty"`
	EngineID   string `json:"engine_id,omitempty"`
}

type Queue interface {
	Ping(context.Context) error
	Submit(ctx context.Context, scope, key, inputHash string) (Job, error)
	Job(context.Context, string) (Job, error)
	Run(context.Context, string) (Job, error)
	Cancel(context.Context, string) (Job, error)
}
