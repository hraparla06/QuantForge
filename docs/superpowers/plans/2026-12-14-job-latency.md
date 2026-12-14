# Durable job latency benchmark

- Add a Python benchmark client that submits distinct jobs, polls until a
  verified result arrives, and records HTTP acceptance and observed completion
  times. Bound every request and the overall time per job.
- Reuse the disposable PostgreSQL, API, and worker startup in the existing
  shell harness. Expose `make benchmark-jobs` and publish JSON only after a
  complete successful run.
- Test percentile selection, duplicate-run rejection, and failed jobs without
  network access. Run the full harness where Docker and loopback are available.
