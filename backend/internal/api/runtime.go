package api

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type runtimeAPI struct {
	queue     scheduler.Queue
	artifacts *storage.Artifacts
	logger    *slog.Logger
}

func NewRuntimeHandler(queue scheduler.Queue, artifacts *storage.Artifacts) http.Handler {
	return NewLoggedRuntimeHandler(queue, artifacts, nil)
}

func NewLoggedRuntimeHandler(queue scheduler.Queue, artifacts *storage.Artifacts, logger *slog.Logger) http.Handler {
	service := runtimeAPI{queue: queue, artifacts: artifacts, logger: logger}
	mux := http.NewServeMux()
	mux.Handle("/", NewHandler())
	mux.HandleFunc("GET /readyz", service.ready)
	mux.HandleFunc("POST /api/v1/simulations", service.traceMutation(service.submit))
	mux.HandleFunc("GET /api/v1/jobs/{id}", service.job)
	mux.HandleFunc("POST /api/v1/jobs/{id}/cancel", service.traceMutation(service.cancel))
	mux.HandleFunc("GET /api/v1/runs/{id}", service.run)
	mux.HandleFunc("POST /api/v1/runs/{id}/replay", service.traceMutation(service.replay))
	return mux
}

func (a runtimeAPI) traceMutation(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.logger != nil {
			w.Header().Set("X-Request-ID", rand.Text())
		}
		next(w, r)
	}
}

func (a runtimeAPI) mutationResult(w http.ResponseWriter, r *http.Request, operation string, status int, job scheduler.Job, err error) {
	if a.logger != nil && err == nil {
		a.logger.InfoContext(r.Context(), "job_mutation",
			"request_id", w.Header().Get("X-Request-ID"), "operation", operation,
			"job_id", job.ID, "run_id", job.RunID, "attempt", job.Attempt, "status", job.Status)
	}
	result(w, status, job, err)
}

func send(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func sendError(w http.ResponseWriter, status int, code string) {
	send(w, status, map[string]string{"code": code})
}

func result(w http.ResponseWriter, status int, job scheduler.Job, err error) {
	switch {
	case err == nil:
		send(w, status, job)
	case errors.Is(err, scheduler.ErrMissing):
		sendError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, scheduler.ErrConflict):
		sendError(w, http.StatusConflict, "idempotency_conflict")
	default:
		sendError(w, http.StatusServiceUnavailable, "storage_unavailable")
	}
}

func (a runtimeAPI) ready(w http.ResponseWriter, r *http.Request) {
	if err := a.queue.Ping(r.Context()); err != nil {
		sendError(w, http.StatusServiceUnavailable, "database_unavailable")
		return
	}
	send(w, http.StatusOK, map[string]string{"status": "ready"})
}

func key(w http.ResponseWriter, r *http.Request) (string, bool) {
	value := r.Header.Get("Idempotency-Key")
	if value == "" || len(value) > 128 ||
		strings.IndexFunc(value, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		sendError(w, http.StatusBadRequest, "invalid_idempotency_key")
		return "", false
	}
	return value, true
}

func decodeRequest(body []byte) (scheduler.Request, error) {
	var request scheduler.Request
	decoder := json.NewDecoder(bytes.NewReader(body))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return request, scheduler.ErrInvalid
	}
	fields := make(map[string]json.RawMessage, 7)
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || fields[name] != nil {
			return request, scheduler.ErrInvalid
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil || bytes.Equal(value, []byte("null")) {
			return request, scheduler.ErrInvalid
		}
		fields[name] = value
	}
	if _, err := decoder.Token(); err != nil || decoder.Decode(new(any)) != io.EOF {
		return request, scheduler.ErrInvalid
	}
	for _, name := range []string{"schema_version", "annual_drift", "annual_covariance", "weights", "paths", "steps", "seed"} {
		if fields[name] == nil {
			return request, scheduler.ErrInvalid
		}
	}
	if len(fields) != 7 || json.Unmarshal(body, &request) != nil {
		return request, scheduler.ErrInvalid
	}
	return request, request.Validate()
}

func (a runtimeAPI) submit(w http.ResponseWriter, r *http.Request) {
	idempotency, ok := key(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			sendError(w, http.StatusRequestEntityTooLarge, "request_too_large")
		} else {
			sendError(w, http.StatusBadRequest, "invalid_body")
		}
		return
	}
	request, err := decodeRequest(body)
	if err != nil {
		sendError(w, http.StatusBadRequest, "invalid_simulation")
		return
	}
	canonical, err := json.Marshal(request)
	if err != nil {
		sendError(w, http.StatusBadRequest, "invalid_simulation")
		return
	}
	inputHash, err := a.artifacts.Put(canonical)
	if err != nil {
		sendError(w, http.StatusServiceUnavailable, "storage_unavailable")
		return
	}
	job, err := a.queue.Submit(r.Context(), "simulate", idempotency, inputHash)
	a.mutationResult(w, r, "submit", http.StatusAccepted, job, err)
}

func (a runtimeAPI) job(w http.ResponseWriter, r *http.Request) {
	job, err := a.queue.Job(r.Context(), r.PathValue("id"))
	result(w, http.StatusOK, job, err)
}

func (a runtimeAPI) cancel(w http.ResponseWriter, r *http.Request) {
	job, err := a.queue.Cancel(r.Context(), r.PathValue("id"))
	a.mutationResult(w, r, "cancel", http.StatusOK, job, err)
}

func (a runtimeAPI) run(w http.ResponseWriter, r *http.Request) {
	run, err := a.queue.Run(r.Context(), r.PathValue("id"))
	if err != nil || run.Status != "succeeded" {
		result(w, http.StatusOK, run, err)
		return
	}
	report, err := a.artifacts.Get(run.ResultHash)
	if err != nil || !json.Valid(report) {
		sendError(w, http.StatusServiceUnavailable, "artifact_unavailable")
		return
	}
	send(w, http.StatusOK, struct {
		scheduler.Job
		Result json.RawMessage `json:"result"`
	}{run, report})
}

func (a runtimeAPI) replay(w http.ResponseWriter, r *http.Request) {
	idempotency, ok := key(w, r)
	if !ok {
		return
	}
	run, err := a.queue.Run(r.Context(), r.PathValue("id"))
	if err != nil {
		result(w, http.StatusAccepted, scheduler.Job{}, err)
		return
	}
	if run.Status != "succeeded" {
		sendError(w, http.StatusConflict, "run_not_replayable")
		return
	}
	if _, err := a.artifacts.Get(run.InputHash); err != nil {
		sendError(w, http.StatusServiceUnavailable, "artifact_unavailable")
		return
	}
	job, err := a.queue.Submit(r.Context(), "replay:"+run.RunID+":"+run.EngineID, idempotency, run.InputHash)
	a.mutationResult(w, r, "replay", http.StatusAccepted, job, err)
}
