# QuantForge progress

## Stage 0

The full local test suite and two demo runs passed on macOS arm64. The second demo was submitted in response to the offline verification instructions. The terminal output does not independently show network state.

| Check | Result |
| --- | --- |
| Go health test before implementation | Failed on undefined NewHandler. A fresh writable Go cache resolved an initial standard-library lookup failure. |
| Python import test before implementation | Failed because the reference package had no concrete module file. |
| Go unit tests and race detector | Passed on macOS arm64 with Go 1.27.4. |
| Python bootstrap and import test | Passed using Python 3.14.7 and a local venv with no third-party packages. |
| Direct C++ compile and argument smoke | Passed with Apple Clang 15 in C++20 mode. |
| Formatting, Go vet, shell syntax and Compose validation | Passed via make check. |
| CMake and CTest | Passed on macOS with CMake 4.5.1 and Apple Clang 15. CTest reported 1/1 passing. |
| Migration and Compose lifecycle | Passed on the Mac using Compose 5.8.1, Docker Engine 29.10.1 and postgres:17.9-bookworm. The disposable run verified migration, reapplication and rollback, and Compose reported network removal. The image digest was not captured. |
| Live loopback HTTP and offline demo | The engine, Python import, loopback API and PostgreSQL integration passed again after bootstrap. The rerun showed no image pull. Offline acceptance assumes the Mac was disconnected as instructed. |
| Hosted CI, README rendering | Pending. The workflow has not run remotely and the README source was checked locally. |

The branch, commits and remote were left untouched. Stage 1 is pending Stage 0 verification and approval.

## Stage 1

The serial risk library, versioned JSON CLI, independent Python reference, synthetic fixtures and risk demo are implemented. Go scheduling and Stage 2 are outside this change.

| Check | Result |
| --- | --- |
| TDD red | Python import failed before implementation. Native analytical tests failed to link before the risk core existed. CLI tests failed against the version-only engine. Review regression cases reproduced numeric parity failures before fixes. |
| CTest and Python/CLI | 2 CTest cases and 12 Python tests passed on macOS arm64. Tests cover binary64 conversion of large integers, duplicate and trailing JSON, cancellation in portfolio weights, signed tails and output preservation. |
| Go and local checks | go vet, Go unit and race tests, Compose config, and shell syntax passed via make check and make test. |
| Risk demo | make demo-risk produced build/risk-report.json using local inputs and installed dependencies, with no database or network dependency. A fresh source copy in a path containing spaces also passed no-DB bootstrap, check, test and demo-risk. |
| UndefinedBehaviorSanitizer | Both CTest cases and the Python/CLI suite passed in a separate UBSan build. |
| AddressSanitizer | The Apple Clang 15 runtime aborted during initialization. The same abort reproduced on a standalone empty main. |
| Eigen build and CI | The Eigen branch is implemented but was not exercised because no Eigen development package was available. The forced-Eigen configure failed as expected, and CI is set to require Eigen. Hosted CI has not run. |
| Stage 0 demo regression | The API rebuilt, but the workspace sandbox denied binding to loopback and connecting to Docker. Prior user-run Stage 0 demo results are recorded above. |

Dependency choice differs from the proposed pinned-download bootstrap. The implementation uses system simdjson for JSON parsing and chooses Eigen for covariance when its CMake package is available. The scalar covariance fallback was verified with simdjson 4.2.4. CMake configures using installed packages and never fetches dependencies.

## Stage 2

Implemented serial and bounded parallel correlated GBM, deterministic Philox and
Box–Muller streams, moving-block bootstrap, paired portfolios, terminal loss
statistics and optional path samples. The local benchmark covers the native
library. Asynchronous Go submission and worker integration remain future work.

- `make check`, `make test` and `make demo-risk` passed. Four native tests,
  12 Python/CLI tests, and Go unit and race tests passed. Native tests cover
  analytical one- and two-asset moments, covariance rank and invalidity,
  worker-count determinism, bootstrap bounds, cancellation and extreme wealth scaling.
- The four native tests passed under UBSan. ASan and TSan runtimes could not
  start standalone probes in this session. ThreadSanitizer verification remains pending.
- Independent review found extreme holding scaling, residual reporting,
  cancellation-latching and benchmark output preservation issues. These were
  corrected before the final runs.
- [Benchmarks](benchmarks.md) records repeated Release builds and a completed
  50-asset, 100,000-path, 252-step scale run. Apple Clang 15 used the joined
  std::thread path. The std::jthread path and Stage 1 Eigen build remain unverified locally.

## Stage 3

Implemented the loopback Go API, canonical snapshot and result storage, PostgreSQL
queue, standalone native worker, replay and offline orphan maintenance. The
local PostgreSQL adapter uses psql subprocesses and fixed SQL with hex-encoded
values. It requires no additional Go modules and has per-operation startup cost.

- `make check`, `make test`, and both Go binary builds passed. This covers the
  four CTest cases, 12 Python tests, Go unit/race tests, and Go-driven native
  simulations, replay, subprocess output bounds, deadline/kill and artifact checks.
- Independent review identified an output-cap bypass, a lock-sensitive expiry
  cleanup, and a time-of-check issue in fencing. These were corrected before the
  final run.
- `make test-integration` could not start PostgreSQL. The workspace denied access
  to the Docker socket. Real SQL contention, worker crash/restart and the full
  API–worker–PostgreSQL demo remain unverified here. The PostgreSQL test covers
  forced expiry and stale-attempt fencing when executed. Replay pins the binary
  digest while requiring a compatible dynamic dependency environment.

## Stage 4

Implemented revision-aware market storage, CSV import and offline fixture
inspection, immutable snapshot membership, public and observed availability
queries, SEC accession-linked facts, permitted RSS metadata, and leased outbox
delivery to a deduplicated internal inbox. The market CLI and artifacts remain
local. Optional FRED and market-vendor adapters were deferred.

- `make check`, `make test`, `make market` and offline CSV inspection passed.
  Go tests cover revision identity and availability boundaries, adjustment
  validation, SEC amendment linkage, provider retry/cache policy and RSS
  redaction. Independent review findings on timestamp precision, stored feed
  content, item edits and snapshot membership were addressed.
- `make test-integration` was blocked by Docker socket permissions. Real
  PostgreSQL ingestion, lease recovery, dedupe and fixture EXPLAIN ANALYZE
  remain pending. The integration harness contains these checks. Live SEC and
  RSS fetching was not exercised in this session.

## Stage 5

Implemented USD double-entry accounting with checked integer cents, share
millionths, weighted-average book basis, immutable journal appends, and
reconciliation. Books are separated between portfolio and run scopes.

- `make check`, `make test` and `make demo-ledger` passed. Tests cover cent
  ties, exact splits, opening basis, fees, realized gains, reversal, randomized
  trade replay, balance and journal discrepancies, and retry after a lost
  projection version. The nine-event fixture reconciles to $75.15 cash and
  $47.00 book basis.
- Independent review identified implicit zero opening basis and a split first
  write that could leave an empty book. The JSON contract now requires an
  explicit opening basis, and book creation plus initial append is atomic.
- `make test-integration` was blocked by Docker socket permissions. PostgreSQL
  concurrency, rollback, immutability and run isolation cases are implemented
  in the disposable database tests and remain unverified in this session.

## Stage 6

Implemented offline historical replay, four deterministic strategy rules,
reconciled run-local journals, benchmark comparison and chronological
walk-forward evaluation. Pinned replay JSON is separate from the PostgreSQL
market catalog because opening-price availability must be explicit.

- `make check`, `make test` and `make demo-backtest` passed. Tests cover
  future publications, holdout isolation, split-adjusted factors, fractional
  liquidation, costs, missing opening quotes, and pinned-run reproducibility.
- `make test-integration` remains blocked by Docker socket permissions.

## Stage 7

Implemented a point-in-time evidence worker with content hashes, line-addressed
citations, exact-match proposals, abstention, deterministic ratio-based thesis
revisions, optional digest-pinned local Ollama proposals, and a PostgreSQL FTS
index. Model output remains unverified until its offered source span supports it.
The offline fixture path uses the standard library. Optional embeddings and a
broader filing corpus are deferred.

- `make check`, `make test`, `make demo-research` and `make eval-research`
  passed. The Go suite verified deterministic immutable receipts and linked
  thesis revisions. The five-case synthetic evaluation had two expected
  extractions, zero false positives, and full citation support.
- Review-driven tests cover hidden HTML, hypothetical framing, timestamp
  precision, unsupported numbers and citations outside the model prompt.
- Docker socket and Ollama loopback access were denied in this session. The
  PostgreSQL FTS test is gated on disposable PostgreSQL, and the genuine
  Ollama path remains unverified. The model-unavailable fallback passed.

## Stage 8

Implemented confirmed evidence-linked stress plans, common-random-number
baseline and scenario simulation, hash-linked reports, a durable paired queue,
deduplicated inbox analysis, and an opt-in local watchlist. The user chooses
the signed drift assumption. No report or model output automatically schedules it.

- `make check`, `make test`, and `make demo-scenario` passed. The native fixture
  used 10,000 paths over 30 steps. Tests covered changed streams, failed-model
  rejection, worker failure and retry, immutable earlier research, and repeated
  report identity.
- Review identified pairing and worker-version issues. The confirmed alternate
  must match the derived input byte-for-byte, and durable jobs pin the same
  engine executable digest. The PostgreSQL end-to-end test exists but did not
  run because Docker socket access was denied.

## Stage 9

Implemented long-only mean-variance allocation with disjoint sector limits and
turnover, a DCF sensitivity grid, and native European option pricing using
Black–Scholes, CRR and three Monte Carlo estimators.

- `make check`, `make test`, `make demo-quant` and `make benchmark-quant` passed.
  The native option test also passed under UBSan.
- SciPy SLSQP independently agreed with the four- and eight-asset fixture
  optimizer objectives within 1.2e-14. Review regression tests cover fixed
  coordinates, decimal sector boundaries, and unavailable intervals for
  stochastic zero-variance samples.
- [Fixture benchmarks](benchmarks.md#advanced-quant-fixture-measurements)
  record measured timings and equal-budget pricing uncertainty.
  Checkpoint/resume, accelerators and live feeds remain deferred.

## Stage 10

Added the local workbench and qfctl. The workbench uses standard browser
modules and CSS served by Go. The planned React/Vite build was not used
because the installed Node binary failed to load llhttp. The dashboard
reads generated synthetic reports and uses the existing job API for live
submissions. The Go handler test, full test suite, CLI build, and report
generation passed. The sandbox denied loopback binds, so browser smoke
testing remains pending.

## Release verification

- `make check test` passed, including the Go race suite, native CTest, and 25
  Python tests.
- `make test-dashboard` passed with generated reports through the real Go
  handler. The test failed as expected with HTTP 404 when the reports were absent.
- `make test-integration` could not reach the Docker socket from the sandbox.
  Browser rendering was confirmed by the user on the Mac. Fresh PostgreSQL,
  live Ollama, and process-level fault runs are still open.

### Worker crash drill

The Mac integration run passed, and the dashboard and release-check commits
were pushed through `b9be3ff`. Added a worker crash drill that uses a real
worker and disposable PostgreSQL. `make check` passed and the recovery target
built the engine, API, and worker. The sandbox denied access to the Docker
socket before the new crash drill could run.

### Artifact failure coverage

The Mac worker crash drill passed. The replacement worker reclaimed the
expired lease on attempt two and the API returned the verified report. Both
recovery commits were pushed through `cd58171`.

The new race-tested checks verify that the API rejects modified report bytes
until the original bytes are restored, and that the worker requests a retry
without publishing when the output path is obstructed. After the obstruction
is removed, a second attempt publishes a valid artifact. The worker test
uses a queue stub and real filesystem storage.

A fresh checkout with the artifact tests passed `bash scripts/bootstrap.sh
--no-db` and `make check test test-dashboard QF_NATIVE_DB=1` on macOS.
The native build used the scalar covariance fallback because Eigen was
unavailable. This run also regenerated the advanced quant benchmark report.

### Native sanitizers

All five CTest cases passed with AddressSanitizer and UndefinedBehaviorSanitizer
under Homebrew Clang 23.1.7 on macOS arm64, using scalar covariance. The
Python suite also passed all 25 tests with the instrumented CLI. Apple Clang
15's AddressSanitizer runtime aborted during initialization in this environment,
including for a standalone empty program. `make check` passed. The Linux
Eigen sanitizer configuration is wired into CI.

### Durable job latency benchmark

The benchmark client passed its success, duplicate-run, and failed-job tests.
The full target built the API, worker, and engine, then stopped at Docker socket
access in the sandbox. No end-to-end latency data was collected here. A
three-job smoke run is configured in CI.

### Database restart drill

Added a disposable PostgreSQL stop/start drill to the release checks and CI.
`make check` passed, and the guard rejected the native database path and
a direct invocation with an unrelated container. The engine, API, and worker
built. Sandbox Docker socket access blocked the integration run before the
database was created.

### Live research verification

The PostgreSQL outage drill passed on the Mac. Liveness remained available
during the restart, readiness recovered, and the verified run result was
unchanged.

`make check eval-research` passed. The five-case synthetic evaluation
returned zero false positives. The new live smoke refused a malformed
digest and returned a failing status on lexical fallback. A successful
live generation remains unverified because the sandbox denied the local
Ollama connection.

### Market database benchmark

`make check` and the market-data Go race suite passed, including fixture
validation for both benchmark sizes. `make benchmark-market` reached the
Docker startup step and was blocked by the sandbox socket permissions.
No database timing or throughput was measured in this run.

## Stage 12 release stabilization

### Incremental Release crash

The existing arm64 Release binary reproduced exit 139 on the options
fixture and `make benchmark-quant` failed before the fix. Its library
dependency resolved to simdjson 5.4.1 (`libsimdjson.39`). A fresh Apple
Clang Release with the same fixture and current package passed. Swapping
only the existing `options_cli.cpp.o` into that fresh link reproduced
a signal. Independently compiling only that object with 4.2.4 headers
and linking it into the 5.4.1 build also produced a signal. Full matched
4.2.4 and 5.4.1 builds both produced the option report. LLDB could not
launch the suspect under the sandbox, so there is no debugger stack.

The failure mechanism is a stale CLI object crossing simdjson's
header/library ABI boundary after package resolution changed. The
original object's include path used Homebrew's stable include location.
CMake now records the resolved simdjson version and imported library in
the CLI compile flags. The incremental Release target rebuilt and passed.
A repeat with unchanged resolution passed without recompiling the native
CLI. An existing-build package switch from 4.2.4 to 5.4.1 also passed.
Numerical implementations did not need edits.

### Verification matrix

| Check | Result |
| --- | --- |
| `make check test test-dashboard eval-research QF_NATIVE_DB=1` | Passed with the fix in the working checkout and a fresh tracked-source extraction with only the CMake fix applied. Go unit and race suites, five native checks, 28 Python tests, generated dashboard handler, and five offline evaluation cases passed. The offline corpus recorded zero false positives. |
| Incremental `make benchmark-quant` | Failed before the fix. Passed after rebuilding, then passed on a no-op native rebuild. |
| C++ simulation benchmark | Passed three trials per C++ mode at 10 assets, 10,000 paths and 30 steps. [Results](benchmarks.md#release-stabilization-rerun). |
| Scalar Release + optimized ASan/UBSan | Five native tests passed in each build. The Release option fixture also produced valid JSON under optimized ASan/UBSan with Homebrew LLVM 23.1.7. |
| TSan | Homebrew LLVM 23.1.7 probe launched successfully. `engine_simulation` and `engine_parallel` passed in a separate TSan build. |
| Eigen | Forced-Eigen configuration failed because no Eigen3 package was installed. No Eigen results were inferred from scalar tests. |
| `make benchmark-market`, `make test-integration`, `make test-recovery`, `make test-database-outage` | Docker socket access was denied before container creation. The staged 1,000-row transport remains unverified on real PostgreSQL. Previous Mac integration and failure-drill evidence stands. |
| `make demo` and live browser check | Loopback bind was denied. The in-process dashboard smoke passed. |
| `make test-ollama` | The local Ollama connection was denied. The negative smoke returned a failing status for lexical fallback. Genuine generation remains unverified. |
| Dependency review | [Inventory](dependency-inventory.md) records dependency sources and open artifact-license checks. A project license remains an owner decision. |

The tracked benchmark evidence was preserved. Standard Make benchmark
targets refreshed the ignored scratch reports in `build/`. New tracked
snapshots distinguish these reruns from the original results.

Stage 12 has an incremental build fix and verified local checks. The
Docker, Eigen and live-model gates remain open pending an environment
that can exercise them or an explicit disposition. Stage 13 planning
is recorded separately and implementation has not started.

### Mac follow-up handoff

Rechecked this workspace after approval. Docker socket and Ollama loopback
remain inaccessible, and Homebrew reports no installed Eigen package.
`make check QF_NATIVE_DB=1`, all five native CTest cases and the generated
dashboard handler test passed again. The four [Mac command blocks](release-checks.md#stage-12-checks-from-a-mac-terminal)
passed Bash syntax validation. Actual Mac browser and service results are
pending. The published Ollama model license and current Eigen formula
notices are linked in the inventory. The installed model artifact, image
notices and exact CI-action revision license files remain open where
unavailable.

### Mac verification results

The supplied Mac transcript records exit 0 for `test-integration`,
`test-recovery`, `test-database-outage` and `benchmark-market`. The replacement
worker reclaimed the expired lease on attempt two. PostgreSQL restart restored
readiness and the original verified result. Docker Compose printed cleanup
warnings and removed the test networks.

The isolated Release build with Eigen 3.4.1 selected Eigen covariance and
passed all five CTest cases and four Python risk CLI tests. The Ollama
transcript ends during the model download. Live generation, installed model
license output and the browser live job check remain pending.

The follow-up Mac transcript confirms real Ollama generation through the
strict smoke for `qwen2.5:1.5b` at digest
`65ec06548149b04c096a120e4a6da9d4017ea809c91734ea5631e89f96ddc57b`.
Elapsed time was 6.791 s, with zero verified events and one abstention
on the synthetic fixture. The installed model displayed Apache License
2.0. The dashboard transcript reaches the Release build and does not
record cancellation or successful completion of a live job.

The Mac browser screenshots confirm that the Portfolio fixture rendered
and a live submission of `one-asset.json` reached `succeeded`, displaying
VaR 5.89% and ES 7.82%. The user confirmed that the first job displayed
`cancelled` before the worker started. Both live dashboard checks passed.
