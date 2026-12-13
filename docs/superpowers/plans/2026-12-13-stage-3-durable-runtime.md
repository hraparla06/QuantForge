# Durable compute runtime

## Submission checkpoint

- Add PostgreSQL migration 0002 for versioned run/job identities, idempotency keys, claim state, attempts and result pointer.
- Add content-addressed artifacts and typed simulation normalization in Go. Start with tests for canonical identity, tampering, invalid models and same-key retry conflicts.
- Add loopback HTTP routes for submissions, jobs, cancellation, runs, replay, liveness and readiness. Keep HTTP tests independent of PostgreSQL with a small store test double.
- Use psql for local PostgreSQL access with fixed argv and SQL over stdin. Encode data as hex and decode it as UTF-8 in fixed SQL expressions. Avoid a bespoke wire implementation and keep an interface that permits replacing the transport with a pooled driver later.

## Execution checkpoint

- Add short claims with SKIP LOCKED, attempt fencing, authoritative database clock, retry backoff and terminal cancellation. Race state changes with attempt predicates.
- Add standalone worker and C++ file-in/file-out adapter for versioned GBM requests. Bound model dimensions and steps, subprocess deadline, output bytes, stderr, and per-worker CPU slots. Use private per-attempt inputs and verify result schema before publication.
- Verify duplicate submissions, reclaim, stale publication, cancellation and DB recovery against a disposable PostgreSQL server. Test HTTP, files, and subprocess behavior independently even if the workspace denies Docker or localhost networking.
- Preserve the two-commit convention and the current branch. Defer provider ingestion, public deployment and portfolio accounting.
