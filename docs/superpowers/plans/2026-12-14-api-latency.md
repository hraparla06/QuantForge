# API latency baseline

- Add in-process Go benchmarks for the health route and a successful run
  lookup in `backend/internal/api/runtime_benchmark_test.go`. Use the actual
  router, a fixed queue response, and the on-disk artifact store.
- Report allocation counts and p50/p95 handler latency. Keep only the most
  recent 2,048 samples so adaptive benchmark runs use bounded memory.
- Add `make benchmark-api` with fixed iteration and repeat counts. Verify all
  requests succeed and document measured results separately from the harness
  commit. The fixture isolates HTTP handling and artifact retrieval from job
  execution, PostgreSQL, and TCP.
