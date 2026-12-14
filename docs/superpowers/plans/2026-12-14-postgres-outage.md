# PostgreSQL outage drill

- Reuse the disposable Docker integration database and durable-job demo.
  After a completed simulation, stop that database and require API readiness
  and report retrieval to return 503 while liveness still succeeds.
- Restart the same container and wait for readiness to return. Read the same
  run without restarting the API or worker and verify the report is unchanged.
- Guard the drill against the native database path and run it in CI.
- Run the lint and existing tests, and document which fault assertions were
  exercised locally.
