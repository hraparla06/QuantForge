package research

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

const MaxRequest = 2 << 20

var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

type outputLimit struct{ buffer bytes.Buffer }

func (w *outputLimit) Write(data []byte) (int, error) {
	if len(data) > storage.MaxArtifact-w.buffer.Len() {
		return 0, errors.New("research worker output exceeds cap")
	}
	return w.buffer.Write(data)
}

type Receipt struct {
	Request  string `json:"request_sha256"`
	Report   string `json:"report_sha256"`
	Snapshot string `json:"snapshot_sha256"`
	Thesis   string `json:"thesis_sha256"`
}

type Worker struct {
	Python     string
	ModuleRoot string
	Artifacts  *storage.Artifacts
}

func (w Worker) call(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	if len(input) > MaxRequest || !json.Valid(input) {
		return nil, errors.New("invalid bounded research input")
	}
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	python, err := filepath.Abs(w.Python)
	if err != nil {
		return nil, err
	}
	command := exec.CommandContext(ctx, python, append([]string{"-B", "-m", "intelligence.worker"}, args...)...)
	command.Dir = w.ModuleRoot
	command.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "PYTHONUTF8=1"}
	command.Stdin = bytes.NewReader(input)
	var output outputLimit
	command.Stdout = &output
	command.Stderr = io.Discard
	command.WaitDelay = time.Second
	if err = command.Run(); err != nil {
		return nil, fmt.Errorf("research worker failed: %w", err)
	}
	return output.buffer.Bytes(), nil
}

type span struct {
	ID       string `json:"id"`
	TextHash string `json:"text_sha256"`
	Quote    string `json:"quote"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
}

type manifest struct {
	AsOf       time.Time         `json:"as_of"`
	Retrieved  []span            `json:"retrieved"`
	Version    int               `json:"version"`
	Instrument string            `json:"instrument"`
	Snapshot   string            `json:"snapshot_sha256"`
	Events     []json.RawMessage `json:"events"`
	Thesis     json.RawMessage   `json:"thesis"`
}

func validate(data []byte) (manifest, string, error) {
	var result manifest
	if err := json.Unmarshal(data, &result); err != nil || result.Version != 1 || result.Instrument == "" ||
		!digest.MatchString(result.Snapshot) || result.Events == nil || len(result.Events) > 12 {
		return manifest{}, "", errors.New("invalid worker result contract")
	}
	if result.AsOf.IsZero() || len(result.Retrieved) > 12 {
		return manifest{}, "", errors.New("invalid result scope")
	}
	offered := make(map[span]bool)
	for _, item := range result.Retrieved {
		offered[item] = true
	}
	for _, value := range result.Events {
		var event struct {
			Status     string `json:"status"`
			Instrument string `json:"instrument"`
			Citation   span   `json:"citation"`
		}
		if err := json.Unmarshal(value, &event); err != nil || event.Status != "verified" || event.Instrument != result.Instrument ||
			!digest.MatchString(event.Citation.TextHash) || event.Citation.ID == "" ||
			event.Citation.Start < 0 || event.Citation.End <= event.Citation.Start ||
			len(event.Citation.Quote) == 0 || !offered[event.Citation] {
			return manifest{}, "", errors.New("invalid result evidence")
		}
	}
	var thesis struct {
		Version    int    `json:"version"`
		Hash       string `json:"sha256"`
		Snapshot   string `json:"snapshot_sha256"`
		Instrument string `json:"instrument"`
	}
	if err := json.Unmarshal(result.Thesis, &thesis); err != nil || thesis.Version != 1 ||
		!digest.MatchString(thesis.Hash) || thesis.Snapshot != result.Snapshot || thesis.Instrument != result.Instrument {
		return manifest{}, "", errors.New("invalid thesis contract")
	}
	return result, thesis.Hash, nil
}

func (w Worker) Run(ctx context.Context, input []byte, previous string) (Receipt, error) {
	var request map[string]json.RawMessage
	if len(input) > MaxRequest || json.Unmarshal(input, &request) != nil || request == nil || request["previous"] != nil {
		return Receipt{}, errors.New("invalid research request or untrusted previous revision")
	}
	var scope struct {
		Instrument string    `json:"instrument"`
		AsOf       time.Time `json:"as_of"`
	}
	if err := json.Unmarshal(input, &scope); err != nil || scope.Instrument == "" || scope.AsOf.IsZero() {
		return Receipt{}, errors.New("invalid research request scope")
	}
	if previous != "" {
		old, err := w.Artifacts.Get(previous)
		if err != nil {
			return Receipt{}, err
		}
		parent, _, err := validate(old)
		if err != nil {
			return Receipt{}, err
		}
		request["previous"] = parent.Thesis
	}
	bound, err := json.Marshal(request)
	if err != nil {
		return Receipt{}, err
	}
	output, err := w.call(ctx, bound)
	if err != nil {
		return Receipt{}, err
	}
	report, thesis, err := validate(output)
	if err != nil {
		return Receipt{}, err
	}
	if report.Instrument != scope.Instrument || !report.AsOf.Equal(scope.AsOf) {
		return Receipt{}, errors.New("worker result differs from requested research scope")
	}
	requestHash, err := w.Artifacts.Put(bound)
	if err != nil {
		return Receipt{}, err
	}
	reportHash, err := w.Artifacts.Put(output)
	if err != nil {
		return Receipt{}, err
	}
	return Receipt{requestHash, reportHash, report.Snapshot, thesis}, nil
}

func (w Worker) Index(ctx context.Context, input []byte) ([]byte, error) {
	return w.call(ctx, input, "index")
}

// VerifiedReport is a validated immutable research artifact. Events still
// carry individual verification and citation metadata.
type VerifiedReport struct {
	Hash       string
	Instrument string
	AsOf       time.Time
	Snapshot   string
	Thesis     string
	Events     []json.RawMessage
	Fallback   bool
}

func LoadReport(artifacts *storage.Artifacts, hash string) (VerifiedReport, error) {
	data, err := artifacts.Get(hash)
	if err != nil {
		return VerifiedReport{}, err
	}
	value, thesis, err := validate(data)
	if err != nil {
		return VerifiedReport{}, err
	}
	var provenance struct {
		Provider struct {
			Fallback string `json:"fallback"`
		} `json:"provider"`
	}
	if err = json.Unmarshal(data, &provenance); err != nil {
		return VerifiedReport{}, err
	}
	return VerifiedReport{Hash: hash, Instrument: value.Instrument, AsOf: value.AsOf, Snapshot: value.Snapshot,
		Thesis: thesis, Events: value.Events, Fallback: provenance.Provider.Fallback != ""}, nil
}
