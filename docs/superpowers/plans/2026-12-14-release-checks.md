# Release checks

## Offline dashboard

- Extend `backend/internal/api/dashboard_test.go` to exercise the real frontend and synthetic report bundle through the Go handler. Assert that the page and assets load, all five report sections are present, and the report response disables caching.
- Run the test with a missing report directory and expect a failure. Generate reports with the existing build pipeline, then rerun against those files.
- Add `make test-dashboard` and run it in the existing GitHub Actions workflow. An in-process HTTP test covers routing without requiring a port or browser dependency.

## Verification and recovery

- Run the Go race suite, C++ tests, Python tests, offline dashboard smoke, and PostgreSQL integration harness. Record environment restrictions in `docs/progress.md`.
- Document repeatable local release checks and existing recovery coverage in `docs/release-checks.md`. Keep live browser and process-level faults separate from in-process checks.
