package compute

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

type limitedOutput struct {
	buffer    bytes.Buffer
	remaining int
}

func (b *limitedOutput) Write(data []byte) (int, error) {
	if len(data) > b.remaining {
		return 0, errors.New("subprocess output exceeds limit")
	}
	n, err := b.buffer.Write(data)
	b.remaining -= n
	return n, err
}

var (
	ErrRejected       = errors.New("engine rejected simulation input")
	ErrEngineMismatch = errors.New("replay requires the original engine binary")
)

type Engine struct {
	WorkRoot string
	binary   []byte
	id       string
	threads  uint32
}

func OpenEngine(path string, threads uint32) (*Engine, error) {
	if threads < 1 || threads > 4 {
		return nil, errors.New("worker allows 1 to 4 native threads")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const limit = 32 << 20
	binary, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if len(binary) == 0 || len(binary) > limit {
		return nil, errors.New("invalid engine binary size")
	}
	sum := sha256.Sum256(binary)
	return &Engine{binary: binary, id: hex.EncodeToString(sum[:]), threads: threads}, nil
}

func (e *Engine) ID() string { return e.id }

func (e *Engine) Run(ctx context.Context, input []byte, expectedEngine string) ([]byte, string, error) {
	if expectedEngine != "" && expectedEngine != e.id {
		return nil, "", ErrEngineMismatch
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp(e.WorkRoot, ".work-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, "", err
	}
	executable := filepath.Join(dir, "engine")
	snapshot := filepath.Join(dir, "input.json")
	if err = os.WriteFile(executable, e.binary, 0700); err != nil {
		return nil, "", err
	}
	if err = os.WriteFile(snapshot, input, 0600); err != nil {
		return nil, "", err
	}
	command := exec.CommandContext(ctx, executable, "simulate", snapshot, strconv.FormatUint(uint64(e.threads), 10))
	command.Dir = dir
	command.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
	command.WaitDelay = 2 * time.Second
	output := limitedOutput{remaining: 64 << 10}
	command.Stdout = &output
	command.Stderr = io.Discard
	if err := command.Run(); err != nil {
		var status *exec.ExitError
		if errors.As(err, &status) && status.ExitCode() == 2 {
			return nil, "", ErrRejected
		}
		return nil, "", fmt.Errorf("simulation subprocess failed: %w", err)
	}
	data := output.buffer.Bytes()
	if err := validateReport(data); err != nil {
		return nil, "", err
	}
	return data, e.id, nil
}

type report struct {
	Version  int      `json:"schema_version"`
	RNG      string   `json:"rng_version"`
	Model    string   `json:"model_version"`
	Mean     *float64 `json:"mean_terminal_wealth"`
	Variance *float64 `json:"terminal_variance"`
	Drawdown *float64 `json:"mean_max_drawdown"`
	VaR      *float64 `json:"var"`
	ES       *float64 `json:"es"`
	Rank     *int     `json:"covariance_rank"`
	Residual *float64 `json:"covariance_residual"`
}

func validateReport(data []byte) error {
	var value report
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&value) != nil || decoder.Decode(new(any)) != io.EOF ||
		value.Version != 1 || value.RNG != "philox4x32-10-box-muller-v1" || value.Model != "gbm-v1" ||
		value.Rank == nil || *value.Rank < 0 || *value.Rank > 32 {
		return errors.New("invalid result contract")
	}
	for _, field := range []*float64{value.Mean, value.Variance, value.Drawdown, value.VaR, value.ES, value.Residual} {
		if field == nil || math.IsNaN(*field) || math.IsInf(*field, 0) {
			return errors.New("invalid numerical result")
		}
	}
	if *value.Mean < 0 || *value.Variance < 0 || *value.Drawdown < 0 || *value.Drawdown > 1 || *value.Residual < 0 {
		return errors.New("result outside supported range")
	}
	return nil
}

type RiskSummary struct {
	Model    string  `json:"model"`
	RNG      string  `json:"rng"`
	VaR      float64 `json:"var"`
	ES       float64 `json:"es"`
	Mean     float64 `json:"mean_terminal_wealth"`
	Variance float64 `json:"terminal_variance"`
}

func DecodeSummary(data []byte) (RiskSummary, error) {
	if err := validateReport(data); err != nil {
		return RiskSummary{}, err
	}
	var value report
	if err := json.Unmarshal(data, &value); err != nil {
		return RiskSummary{}, err
	}
	return RiskSummary{Model: value.Model, RNG: value.RNG,
		VaR: *value.VaR, ES: *value.ES, Mean: *value.Mean, Variance: *value.Variance}, nil
}
