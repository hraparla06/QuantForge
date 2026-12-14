# Worker attempt logs

- Add a test in `backend/internal/compute/worker_test.go` that checks a failed
  attempt's JSON event for job ID, attempt, failure code, and retry eligibility.
  Use private synthetic strings in the snapshot and engine error to test
  redaction.
- Add optional logging to the compute worker and enable JSON records on
  stderr in the worker command. Log claim, successful publication, and failure
  outcomes using fixed event names and stable identifiers.
- Preserve existing retry and lease semantics. Run the focused tests under
  the race detector and record the observed polling benchmark separately.
