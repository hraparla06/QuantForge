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

## Incremental native dependency check

After a simdjson upgrade, rerun `make benchmark-quant` using the existing
Release build directory. The resolved simdjson version and library path
are part of the native CLI's compile flags, so a change should recompile
the CLI objects as well as relink them. The option fixture must complete.
Repeat the command with the same dependency resolution and confirm the
native compile is a no-op. Use an isolated clean build as a comparison
when investigating an incremental failure.

## Stage 12 checks from a Mac terminal

Start Docker Desktop before the PostgreSQL checks. Each command gets its
own log and exit status. Existing benchmark output paths are left alone.

```bash
cd ~/QuantForge
bash <<'BASH'
set -o pipefail
log_dir=$(mktemp -d "${TMPDIR:-/tmp}/quantforge-stage12.XXXXXX")
printf 'Logs: %s\n' "$log_dir"
for target in test-integration test-recovery test-database-outage benchmark-market; do
  make "$target" 2>&1 | tee "$log_dir/$target.log"
  printf '%s exit=%s\n' "$target" "$?"
done
BASH
```

Install the free versioned Eigen package and check its specific CMake path.
The isolated build confirms the selected covariance path without changing
the repository's regular build cache.

```bash
cd ~/QuantForge
brew install eigen@3
qf_eigen_build=$(mktemp -d "${TMPDIR:-/tmp}/quantforge-eigen.XXXXXX")
cmake -S engine -B "$qf_eigen_build" -DCMAKE_BUILD_TYPE=Release \
  -DQF_REQUIRE_EIGEN=ON -DEigen3_DIR="$(brew --prefix eigen@3)/share/eigen3/cmake" &&
cmake --build "$qf_eigen_build" &&
ctest --test-dir "$qf_eigen_build" --output-on-failure &&
QF_TEST_ENGINE="$qf_eigen_build/quantforge-engine" PYTHONPATH=research \
  .venv/bin/python -m unittest discover -s research/tests -p test_risk_cli.py -v
```

Start the Ollama app first, or run `ollama serve` in a separate terminal.
The model pull is needed only if the model is absent. Inspect the artifact
license, obtain its full digest from the local tags response, and require
the live provider to succeed. The smoke exits with failure on lexical fallback.

```bash
cd ~/QuantForge
ollama show --license qwen2.5:1.5b >/dev/null || ollama pull qwen2.5:1.5b
ollama show --license qwen2.5:1.5b | head -12
qf_model_digest=$(curl -fsS --noproxy '*' http://127.0.0.1:11434/api/tags |
  .venv/bin/python -c 'import json, sys; print(next(m["digest"] for m in json.load(sys.stdin)["models"] if m["name"] == "qwen2.5:1.5b"))')
QF_OLLAMA_MODEL_DIGEST="$qf_model_digest" make test-ollama
```

For the browser check, use a temporary database and artifact folder.
Start with the worker off to make the cancellation check deterministic.
The API uses an ephemeral loopback port.

```bash
cd ~/QuantForge
bash <<'BASH'
set -e
qf_tmp=$(mktemp -d "${TMPDIR:-/tmp}/quantforge-ui.XXXXXX")
qf_project="qf-ui-$(basename "$qf_tmp" | tr '[:upper:]' '[:lower:]' | cut -d. -f2)"
qf_api=
qf_worker=
trap 'if [[ -n $qf_worker ]]; then kill "$qf_worker" 2>/dev/null || true; fi; if [[ -n $qf_api ]]; then kill "$qf_api" 2>/dev/null || true; fi; docker rm -fv "$qf_project" >/dev/null 2>&1 || true; docker compose -p "$qf_project" down --volumes; printf "Logs: %s\n" "$qf_tmp"' EXIT
make dashboard-data api worker
docker compose -p "$qf_project" run -d --no-deps --pull never --name "$qf_project" db
for ((i=0; i<30; i++)); do
  docker exec "$qf_project" pg_isready -h 127.0.0.1 -U quantforge -d quantforge >/dev/null && break
  sleep 1
done
for migration in database/migrations/000{1_init,2_jobs}.sql; do
  docker exec -i "$qf_project" psql -X -v ON_ERROR_STOP=1 -U quantforge -d quantforge < "$migration"
done
export QF_PSQL_CONTAINER="$qf_project"
build/quantforge-api -port 0 -dashboard frontend -reports build -artifacts "$qf_tmp/artifacts" > "$qf_tmp/address" 2> "$qf_tmp/api.log" &
qf_api=$!
for ((i=0; i<30; i++)); do [[ -s "$qf_tmp/address" ]] && break; sleep 1; done
qf_url="http://$(head -1 "$qf_tmp/address")"
curl -fsS --noproxy '*' "$qf_url/readyz"
open "$qf_url"
printf '\nOpen Simulations, select testdata/simulation/one-asset.json, submit, then cancel. Confirm cancelled.\n'
printf 'Open a named panel and confirm its fixture data renders. Press Return after these checks.\n'
read -r </dev/tty
build/quantforge-worker -engine build/engine/quantforge-engine -artifacts "$qf_tmp/artifacts" > "$qf_tmp/worker.log" 2>&1 &
qf_worker=$!
printf 'Submit the same file again. Confirm succeeded with VaR and ES. Press Return to clean up.\n'
read -r </dev/tty
BASH
```
