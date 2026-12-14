# Artifact failure checks

- In `backend/internal/api/runtime_test.go`, publish a valid artifact, replace
  it with different valid JSON, and verify the run endpoint returns HTTP 503
  with `artifact_unavailable`. Restore the original bytes and verify HTTP 200.
- In `backend/internal/compute/worker_test.go`, block a result write at the
  digest path, require a retryable failure without publication, then clear
  the obstruction and verify that the next attempt publishes the report.
- Run both checks under the Go race detector and include them in the existing
  release suite. A filesystem obstruction provides a deterministic fault on
  macOS and Linux without filling a disk or changing its permissions.
