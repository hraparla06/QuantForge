package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type runtimeAPI struct {
	queue     scheduler.Queue
	artifacts *storage.Artifacts
}

func NewRuntimeHandler(queue scheduler.Queue, artifacts *storage.Artifacts) http.Handler {
	service := runtimeAPI{queue: queue, artifacts: artifacts}
	mux := http.NewServeMux()
	mux.Handle("/", NewHandler())
	mux.HandleFunc("GET /readyz", service.ready)
	mux.HandleFunc("POST /api/v1/simulations", service.submit)
	mux.HandleFunc("GET /api/v1/jobs/{id}", service.job)
	mux.HandleFunc("POST /api/v1/jobs/{id}/cancel", service.cancel)
	mux.HandleFunc("GET /api/v1/runs/{id}", service.run)
	mux.HandleFunc("POST /api/v1/runs/{id}/replay", service.replay)
	return mux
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
	var request scheduler.Request
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || request.Validate() != nil {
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
	result(w, http.StatusAccepted, job, err)
}

func (a runtimeAPI) job(w http.ResponseWriter, r *http.Request) {
	job, err := a.queue.Job(r.Context(), r.PathValue("id"))
	result(w, http.StatusOK, job, err)
}

func (a runtimeAPI) cancel(w http.ResponseWriter, r *http.Request) {
	job, err := a.queue.Cancel(r.Context(), r.PathValue("id"))
	result(w, http.StatusOK, job, err)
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
	result(w, http.StatusAccepted, job, err)
}
