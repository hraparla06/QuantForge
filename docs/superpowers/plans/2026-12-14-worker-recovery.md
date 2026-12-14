# Worker process recovery

- Extend `scripts/demo-job.sh` with a recovery mode. A temporary engine writes
  a marker after the worker claims the job. Kill only that worker, start a
  replacement with the real engine, and require a verified result on attempt two.
- Use the existing disposable PostgreSQL harness and API polling. Wait for lease
  expiry on the database clock without editing the lease or relying on progress
  through a large fixture.
- Expose `make test-recovery` and add it to CI. Check shell syntax, dependency
  builds, and the same recovery path against disposable PostgreSQL where allowed.
- Record the observed integration run and environment limits under `docs/`.
