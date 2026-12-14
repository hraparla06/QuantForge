# QuantForge architecture

Stage 0 consists of a Go HTTP liveness endpoint, C++ version command, Python reference package and PostgreSQL migration harness. Stage 1 adds a serial C++ risk library and local file CLI, with an independent Python reference. The [job runtime](job-runtime.md) adds a PostgreSQL queue, Go worker, and immutable simulation artifacts. The [README](../README.md) shows the target architecture. [Progress](progress.md) records operational verification.

## Ownership and execution

Go owns request validation, canonical SQL writes and artifact publication. The worker claims jobs from PostgreSQL and gives C++ and Python versioned inputs in private working directories. Subprocesses produce candidate outputs. The worker validates those outputs and conditionally publishes the database pointer under the active attempt token. A failed publication can leave an orphan artifact for later collection. Process isolation does not constitute a security sandbox.

Replay uses a run-scoped ledger and an immutable snapshot. The Python reference implementation independently checks C++ numerical behavior. Future research may propose bounded scenarios through the Go coordinator, which will validate and deduplicate work before scheduling. Optional vector retrieval and advanced modules depend on demonstrated need.

## Native PostgreSQL

Use PostgreSQL 17 and its client tools. Start a local server with a Unix socket or loopback binding and create a dedicated empty database that you can discard after the smoke run. For example, with a local server and a role permitted to create databases:

```sh
createdb quantforge_smoke
QF_NATIVE_DB=1 PGDATABASE=quantforge_smoke make doctor
QF_NATIVE_DB=1 make bootstrap
QF_NATIVE_DB=1 make check
make test
QF_NATIVE_DB=1 PGDATABASE=quantforge_smoke make demo
```

The smoke run leaves the native database with its baseline migration applied.
Use a fresh empty database for each repeat. The Compose path automatically
creates and removes its own temporary database container and volume.
