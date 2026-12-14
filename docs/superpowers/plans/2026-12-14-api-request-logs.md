# API request correlation

- Add an API handler test that submits the same simulation twice and checks
  distinct server-generated request IDs, a stable job ID, and no payload or
  idempotency key in JSON logs.
- Add a traced runtime constructor while keeping the existing test and
  benchmark entry point. Use fixed operation names for submit, cancel, and
  replay. Return the request ID as a response header for mutation routes,
  including validation failures.
- Wire the API binary to a JSON stderr logger. Verify race tests and document
  how to correlate successful API mutations with worker attempts.
