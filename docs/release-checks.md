# Release verification

## Clean checkout

From a clean checkout, install the native dependencies listed in the [build guide](financial-models.md#build-and-run), then run:

```sh
bash scripts/bootstrap.sh --no-db
make check QF_NATIVE_DB=1
make test
make test-dashboard
```

After bootstrap, the synthetic dashboard target builds reports and calls the
actual Go handler in-process. It checks HTML, JavaScript, CSS, report JSON,
and cache policy. For a browser check, run `make dashboard`, open
`http://127.0.0.1:8080`, and inspect the portfolio, replay, research, stress,
and benchmark panels.

With the local PostgreSQL prerequisites installed, run `make bootstrap`,
`make test-integration`, and `make demo`. The Docker integration harness uses
a disposable project and publishes no database port. For the native setup use
the [disposable database instructions](architecture.md#native-postgresql).

## Recovery coverage

| Fault | Invariant | Check |
| --- | --- | --- |
| Worker loses its lease | A stale attempt cannot publish | Go worker test and PostgreSQL integration |
| Input artifact is unavailable | The worker records the failure | Go worker test |
| Result bytes change at the stored digest | The API returns 503 until the valid bytes are restored | Go HTTP handler test |
| The result path cannot be written | No result is published, and a later attempt succeeds after the obstruction is removed | Go worker test with real artifact storage |
| Outbox event is delivered again | Duplicate and stale delivery cannot create another inbox entry | PostgreSQL market-data integration |
| Migration transaction fails | Partial writes roll back | PostgreSQL smoke harness |

Run `make test-recovery` to kill a worker after a fixture engine signals that
the lease was claimed. A replacement worker must wait for PostgreSQL lease
expiry, reclaim the same job, and publish a verified report on attempt two.
The fixture exits after a bounded sleep even when its parent exits abruptly.
Run `make test-database-outage` to stop and restart a disposable PostgreSQL
container after a verified simulation. The drill requires readiness and
report reads to return HTTP 503 during the outage, liveness to remain
available, and the original result to return unchanged once readiness recovers.
Disk exhaustion needs a separate fault run.
The HTTP smoke also leaves browser rendering and live Ollama inference to
separate checks. See [benchmark methods and results](benchmarks.md) for
numerical scaling, RSS, and fixture measurements.

## Native sanitizers

Run `make test-sanitizers` to build a separate Debug engine with
AddressSanitizer and UndefinedBehaviorSanitizer. On a Mac where Apple
Clang's AddressSanitizer aborts at startup, use a local LLVM installation:

```sh
make test-sanitizers CMAKE_ARGS=-DCMAKE_CXX_COMPILER="$(brew --prefix llvm)/bin/clang++"
```

CI runs the sanitizer build with Eigen required.
