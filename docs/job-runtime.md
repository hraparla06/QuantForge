# Durable simulation runtime

`make demo` runs the loopback smoke, applies both migrations to a disposable
PostgreSQL database, exercises the real queue, and runs an API–worker simulation.
`make test` exercises HTTP, artifacts, failure handling and the native process
without connecting to PostgreSQL. `make test-integration` exercises migrations and
queue semantics. The Docker route reuses the cached PostgreSQL image. Native
mode uses local PostgreSQL and psql with standard PG environment variables.

## HTTP API

| Method and path | Behavior |
| --- | --- |
| GET /healthz | Process liveness |
| GET /readyz | Checks connectivity and migration version |
| POST /api/v1/simulations | Validates [GBM input](../contracts/job-v1.json), stores the snapshot and returns 202 with job and run IDs |
| GET /api/v1/jobs/{id} | Reads job status and attempt count |
| POST /api/v1/jobs/{id}/cancel | Cancels queued or running work and returns its state |
| GET /api/v1/runs/{id} | Reads the run manifest and verifies the result digest before returning a completed report |
| POST /api/v1/runs/{id}/replay | Submits another run from the same snapshot with the original executable hash |

Submission and replay require an `Idempotency-Key`. A retry with the same
canonical input returns the existing job. A different input with the same key
and endpoint scope returns 409. The submission is a single PostgreSQL upsert
with unique key arbitration. This local runtime has one implicit owner. It binds
to loopback, accepts only localhost hostnames, and rejects browser Origin headers.
It requires authentication and owner scoping before hosting for other users.

## Storage, leases and execution

Snapshots and result artifacts are keyed by SHA-256. The store syncs a private
staging file and atomically links it to its digest path without replacing an
existing file, then syncs the root directory before publication. Use an existing
durable parent directory in environments concerned with initial root creation
and power loss. Go checks result identity on reads. The job row stores immutable
input identity separately from mutable status and the fenced result pointer.
Result JSON carries model and RNG versions. The manifest records the exact
executable digest. Replay also requires a compatible local dynamic dependency
environment. The manifest does not pin dynamic libraries or OS builds.

PostgreSQL row locks with SKIP LOCKED claim eligible work. Claims expire after
ten seconds, renew every two seconds, and use the monotonically incremented
attempt as fencing token. After a lost lease, a later worker can reclaim the same
run with increasing delay. Each logical job has at most three attempts. Cancel
and completion serialize on the job row. Whichever terminal transition commits
first wins. Execution is at least once. Only the current running attempt can
publish its result pointer.

The worker copies the executable and snapshot into a private work directory and
spawns the engine via fixed arguments. API and worker use the same artifact root.
One worker per root is enforced by a process lock. The worker processes one job
at a time with at most four native threads. It enforces a 45-second deadline
and 64 KiB result capture. Native Linux sets a 512 MiB address-space ceiling.
macOS uses the validated workload bound in place of a hard memory ceiling.
A native alarm also bounds a child surviving abrupt worker termination. Graceful
termination cancels current work; an interrupted attempt is reclaimed by lease.

A process crash can leave an unpublished file or a private work directory.
After stopping API and worker, `build/quantforge-worker -prune` lists
unreferenced artifacts older than an hour. Add `-apply-prune` to remove them.
Maintenance takes an exclusive runtime lock and reads live references from
PostgreSQL before deletion. Use the same root and database settings as the runtime.

The PostgreSQL adapter launches psql once per short operation. It avoids extra Go
dependencies for the local demo. Per-operation startup costs affect throughput.
For native mode supply local `PGDATABASE`, role and connection settings. For
Compose mode `QF_PSQL_CONTAINER` selects the existing trusted PostgreSQL container.

## Worker attempt logs

The worker writes JSON events to stderr for claimed jobs, confirmed
publications, and recorded failures. Records carry `job_id`, `run_id`, and
`attempt`. Failure records include a fixed failure code and
`retry_eligible`. The worker reports unexpected step errors with a generic
event. The events omit input holdings, idempotency keys, and raw engine or
database diagnostics.

## API request correlation

The API assigns a fresh `X-Request-ID` to each request handled by the
submit, cancel, or replay routes, including validation failures. Successful
job mutations emit a JSON `job_mutation` event on stderr with the request
ID, operation, job ID, run ID, attempt, and resulting status. Look up
`job_id` in the worker logs to follow claims and publication. An idempotent
retry may have a new request ID and return the same job ID. Caller-supplied
IDs, query strings, holdings, and idempotency keys are omitted from events.
