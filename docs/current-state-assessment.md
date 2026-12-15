# QuantForge current-state assessment

**Recommendation.** Make C++ the home of replay computation, deterministic strategy kernels, and portfolio optimization. Keep Go as the service, job, data, and accounting layer. Start with independently testable numerical kernels and retain the Go replay path as a reference until a native engine matches its decisions, fills, and exact journal. Stabilize the existing release before changing the default execution path.

**Snapshot.** Local `main` at `c938073` with 49 commits, 12 ahead of the local `origin/main` tracking ref at `7865e7d`. The starting worktree was clean. This assessment uses tracked source, commit history, the master plan, saved benchmark results, and fresh local checks. The remote tracking ref is a local observation. Hosted CI was not independently checked.

## 1. Implementation progress

| Stage | State | Implemented scope and gaps |
| --- | --- | --- |
| 0. Foundation | Core complete | CMake, Go module, Python bootstrap, Compose PostgreSQL, migrations, CI configuration, offline fixtures and architecture records. |
| 1. Serial risk | Core complete | C++ historical risk CLI, independent Python reference and cross-language fixtures. A fresh local run exercised scalar covariance. Eigen is implemented and required in CI, with no fresh Eigen result here. |
| 2. Parallel Monte Carlo | Core complete | Deterministic correlated GBM, block bootstrap, paired comparisons, parallel chunks, scratch reuse and C++/NumPy benchmarks. ThreadSanitizer verification remains open. |
| 3. Durable runtime | Core complete for local use | Loopback HTTP, idempotency, cancellation, immutable artifact hashes, version-pinned replay, PostgreSQL leases and fenced publication. The worker uses one local process lock and bounded threads. Broader resource enforcement and multi-user operation are outside verified scope. |
| 4. Market data | Partial breadth and scale validation | CSV, SEC data and issuer/RSS inputs, timestamped revisions, immutable manifests, transactional outbox and deduplicated inbox. Broader provider coverage, historical universe data and the 1,000-row benchmark rerun remain open. |
| 5. Accounting | Core complete for USD paper books | Exact cents, fractional quantities, weighted-average basis, fees, dividends, splits, reversals, atomic journal persistence and reconciliation. |
| 6. Replay and backtesting | Core complete on fixtures | Causal market views, opening fills, costs, liquidity, rules, benchmark and walk-forward results. Coverage is synthetic. The market catalog and replay dataset use separate formats. |
| 7. Research | Partial live verification and coverage | Local Python extraction, spans, verification, abstention, thesis revisions, PostgreSQL FTS and digest-pinned Ollama with lexical fallback. Live inference and broader corpus evaluation are open. Embeddings are deferred. |
| 8. Evidence to risk | Core complete for the integrated demo | Watchlist inbox, verified evidence, explicit analyst confirmation, paired baseline and stress runs, hash-linked reports and VaR/ES changes. |
| 9. Advanced quant | Core complete | Python constrained allocation and DCF, C++ European pricing. Greeks, checkpoint/resume and accelerator work are deferred or optional. |
| 10. Dashboard and CLI | Functional with a design substitution | Go-served JavaScript/CSS dashboard, generated fixture panels, live job controls and `qfctl`. The shipped frontend uses browser modules in place of the planned React/Vite stack. Browser rendering was previously confirmed manually. Systematic browser automation remains open. |
| 11. Release | Partial | Clean offline check, race tests, sanitizers, benchmark harnesses, structured job logs and failure drills exist. Remaining areas include metrics breadth, live research, large market imports, browser automation, and the release security and dependency review. |

**Estimated completion: 85–90% of the original local-first plan.** All 12 stages have implementation, with end-to-end demo paths and most core capabilities present. The lower estimate accounts for the release checks and incomplete breadth in data, research, and frontend verification. This is a scope judgment, independent of the plan's unchecked Markdown boxes. A C++ replay migration would add work beyond the original scope.

## 2. Implemented architecture

| Boundary | Responsibility |
| --- | --- |
| Browser and Go CLI | Read generated offline reports or call loopback HTTP. Local CLI entry points also invoke imports, ledger, replay, research, and scenario workflows. |
| Go API and worker | API validates, canonicalizes, and asynchronously submits simulation requests. A separate worker claims leases, renews them, runs a bounded subprocess, and publishes a result only while its attempt is current. |
| PostgreSQL and local artifacts | PostgreSQL holds queue state, revisions, journals, research index, and scenario/watchlist records. The filesystem holds SHA-256-addressed inputs, reports and manifests. Go accesses PostgreSQL through a bounded `psql` subprocess. |
| Quant computation | The C++20 executable handles risk, simulation and options. Go runs historical replay and its ledger. Python implements the independent risk reference, constrained allocation and DCF. |
| Research | Go coordinates ingestion and research; Python ranks evidence, verifies claims and scores theses. The optional localhost Ollama path proposes claims. Only verified evidence feeds the analyst-confirmed scenario workflow. |

```mermaid
flowchart TD
    Browser["Browser dashboard"] -->|"Loopback HTTP"| API["Go API"]
    CLI["Go CLI and local commands"] -->|"Jobs and runs"| API
    CLI -->|"Local execution"| Domain["Go market, ledger, replay, research and scenarios"]
    API -->|"Serve synthetic reports"| Demo["Generated offline JSON"]
    API -->|"Submit and inspect"| DB[("PostgreSQL")]
    Domain -->|"Revisions, journals and watchlist"| DB
    DB -->|"Claims and leases"| Worker["Go worker"]
    Worker -->|"Bounded JSON subprocess"| Native["C++ risk, simulation and options"]
    Domain -->|"Offline paired scenarios"| Native
    Domain -->|"JSON subprocess"| Python["Python research worker"]
    Python -.->|"Optional localhost inference"| Ollama["Ollama"]
    CLI -->|"Local quant commands"| Quant["Python allocation and DCF"]
    Worker -->|"Publish verified result"| Files[("SHA-256 artifacts")]
    Domain -->|"Persist inputs and reports"| Files
    API -->|"Verify and serve result"| Files
```

| Directory | Contents |
| --- | --- |
| `backend/cmd/` | Eight Go entry points for API, worker, market, ledger, backtest, research, scenario, and `qfctl`. |
| `backend/internal/` | API, compute orchestration, scheduler, storage, market data, ingestion, snapshots, ledger, portfolio persistence, replay, strategies, research and scenarios. |
| `engine/` | C++ public headers, implementations, CLI adapters, CMake, native tests and benchmark harness. |
| `research/` | Python reference risk, evidence/verification/thesis, quant tools and tests. |
| `frontend/` | Handwritten HTML, CSS and JavaScript. |
| `database/migrations/`, `contracts/` | Six SQL migrations and four versioned JSON contracts. |
| `scripts/`, `.github/workflows/` | Bootstrap, tests, smoke checks, performance harnesses and CI. |
| `testdata/`, `docs/`, `build/` | Tracked fixtures, design and benchmark evidence, and ignored build outputs respectively. |

## 3. Programming languages and code size

Counts come from the 207 paths tracked at the snapshot. Physical lines include blanks and comments. Test and benchmark columns are file-based. The two Go benchmark files are grouped with benchmarks even though one also has a fixture test. Runtime/tooling includes maintained source, build definitions and operations scripts.

| Language | Files | Runtime/tooling | Tests and smoke | Benchmarks/evaluation | Total lines | Bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Go | 69 | 5,590 | 1,987 | 156 | 7,733 | 246,971 |
| C++ | 24 | 1,554 | 291 | 75 | 1,920 | 72,029 |
| Python | 25 | 1,012 | 478 | 388 | 1,878 | 83,915 |
| Shell | 4 | 161 | 168 | 0 | 329 | 12,279 |
| SQL | 6 | 225 | 0 | 0 | 225 | 8,525 |
| JavaScript | 1 | 99 | 0 | 0 | 99 | 7,572 |
| HTML | 1 | 13 | 0 | 0 | 13 | 758 |
| CSS | 1 | 3 | 0 | 0 | 3 | 1,833 |
| CMake | 2 | 78 | 13 | 0 | 91 | 4,560 |
| Make | 1 | 159 | 0 | 0 | 159 | 5,948 |
| **Total** | **134** | **8,894** | **2,937** | **619** | **12,450** | **444,390** |

The remaining tracked files include 1,933 Markdown lines, 1,486 JSON lines, and YAML, CSV, XML and configuration files. No tracked generated source was identified by inspection or standard generated-file markers. Build products, dashboard JSON, local database artifacts and the Python environment are ignored. The checked-in raw benchmark evidence includes two JSON job reports and one text API report. Those are measured outputs, not source.

Go is **55.6% of bytes** in this code-and-build inventory and **62.1% of physical lines**. C++ is **16.2% of bytes** and **15.4% of lines**. The 55.2% figure is consistent with a byte-weighted language bar using a different snapshot or classification. The local inventory does not reproduce that exact GitHub figure. Go owns the largest number of modules, including the market pipeline, accounting, replay, control plane, and much of the integration testing. Replay and strategies alone account for 948 non-test Go lines before counting CLI or ledger code. The native engine is narrower in scope, and its computational importance is larger than its language share suggests.

## 4. Current C++ implementation and growth opportunities

| Area | Verified from source |
| --- | --- |
| Historical risk | Simple/log returns, covariance, correlation with undefined cases represented explicitly, annualized volatility and Sharpe, max drawdown, historical VaR and expected shortfall, and annualized risk contributions. Scalar covariance and optional Eigen backend. |
| Simulation | Correlated GBM in log space, PSD-aware pivoted covariance factor and residual reporting, counter-based Philox4x32-10 with Box–Muller, historical block bootstrap, and paired portfolio comparisons using common random numbers. Terminal wealth/loss, variance, drawdown, tail estimates and optional sampled paths. |
| Concurrency and memory | Bounded `std::jthread` work, fixed path chunks, cancellation checks, stable output slots and ordered aggregation. Per-worker scratch reuse and rolling path state avoid materializing the full path cube. Terminal outcomes remain available for exact empirical tails. |
| Options | Dividend-aware European call/put Black–Scholes, CRR binomial tree, plain, antithetic and control-variate Monte Carlo, and standard errors and intervals where applicable. |
| Boundary and validation | C++20 CLI with `risk`, `simulate`, `option` and version entry points, simdjson parsing, validation and typed library results. CTest covers version, risk, simulation, parallel execution and options. Python tests cross-check the CLI and reference calculations. |

Substantial native work would come from array-oriented replay and factor kernels, parameter sweeps across independent folds, and a constrained portfolio optimizer checked against the existing Python and SciPy references. Profiling can motivate data-layout, batching, SIMD or checkpointing experiments. DCF is easy to port but small and currently inexpensive. GPU or distributed compute has weak justification at the measured workloads.

## 5. Architectural changes toward C++

| Component | Recommendation and boundary |
| --- | --- |
| Factor calculations and strategy ranking | Move pure momentum, value, quality, ranking and portfolio-target kernels first. Keep explicit snapshot eligibility and deterministic tie order. Strategy timing and execution policy remain in Go in the first cut. |
| Historical replay and backtesting | A good second C++ target. Keep first-pass threading at the independent strategy, fold or parameter-grid level. Preserve serial order inside each replay and keep Go as the authoritative book for the first native slice. |
| Execution simulation | Migrate quote selection, slippage, liquidity and proposed fills once there is parity. Use an explicit event and fill contract and preserve exact cent/quantity behaviour. Test cash bounds and ledger reconciliation after each transition. |
| Portfolio optimizer | Port production solver only after a scaling or integration case is defined. Retain Python as an independent oracle and SciPy as a cross-check where available. |
| Go ownership | Keep HTTP, CLI orchestration, queue leases, retry/idempotency, persistence, provenance, ingestion and provider I/O, exact journal ownership, and release observability in Go. These responsibilities gain little from a language port. |
| Python ownership | Keep evidence retrieval and verification, Ollama integration, reference models and evaluation in Python. |

Use versioned subprocess contracts first. Send complete snapshots or batches to avoid process launch and serialization costs per event. Reuse the existing bounded worker model and keep Go and C++ implementations selectable during rollout. Evaluate native process overhead with a multi-run sweep before considering cgo or a dedicated native service.

The hard migration risks are time and tie ordering, availability leakage, split adjustment, cash-constrained fill sequencing, rounding and overflow, cross-platform floating-point drift, and contract/replay compatibility. Begin with golden parity for decisions, fills, cash, positions and postings. Use tolerance only for floating-point analytics and exact equality for accounting. Add differential tests over generated edge cases, shadow evaluation on pinned datasets, and a fallback to the current Go runner until parity and performance gates pass. Preserve existing CLI commands, report schema/version behavior and immutable identifiers. The factor slice is lower cost, full replay is medium to high cost, and porting control-plane or accounting ownership would raise risk considerably.

## 6. Benchmarks, coverage and defects

### Recorded performance

The C++ comparison used Apple M4, macOS arm64, Apple Clang 15 Release, float64, seed 42 and NumPy 1.26.4 with one BLAS thread. C++ and NumPy use different random streams. Ratios below are computed from recorded medians.

| Workload | C++ serial | C++ 4 workers | NumPy | Parallel C++ vs NumPy | Peak RSS, parallel C++ / NumPy |
| --- | ---: | ---: | ---: | ---: | ---: |
| 10 assets, 10k paths, 30 steps, five trials | 65.7 ms | 19.5 ms | 32.6 ms | 1.67× | 1.59 / 43.55 MiB |
| 50 assets, 10k paths, 60 steps, three trials | 951.7 ms | 247.7 ms | 327.0 ms | 1.32× | 1.77 / 84.44 MiB |
| 50 assets, 100k paths, 252 steps, one smoke | — | 12.26 s | — | — | 3.45 MiB / — |

Parallel C++ was 3.37× and 3.84× faster than serial C++ on the repeated cases. NumPy beat serial C++ in both. Rolling buffers improved serial timings from 74.1 to 65.7 ms and from 974.8 to 951.7 ms. The large smoke recorded 8,154 paths/s and has no NumPy counterpart. These are fixture results rather than throughput guarantees.

| Other workload | Recorded result |
| --- | --- |
| Option pricing | 18.01 ms median for all methods including process launch. 100,000 payoffs per Monte Carlo mode. Standard errors 0.04619 plain, 0.03272 antithetic, 0.01892 control. Black–Scholes 10.45058 and 1,024-step CRR 10.44863. |
| Allocation and valuation | Four-asset constrained allocation 8.66 ms median and five-year DCF with 3×3 sensitivity 0.013 ms median. The documented SciPy check agreed in objective within 1.2e-14 on the four- and eight-asset fixtures. |
| Go HTTP handler | Health p50/p95 1.125/1.625 µs and completed run lookup 16.750/39.792 µs. In-process with a fixed queue response and real filesystem artifact verification. |
| Durable simulation | Thirty serial jobs per setting, each 1 asset, 1,000 paths and 10 steps. Acceptance p50/p95 53.683/67.050 ms at 500 ms worker polling and 54.696/65.415 ms at 100 ms. Observed completion fell from 851.766/966.509 ms to 421.208/580.863 ms. One run per setting with no query-load measurement. |
| Market SQL | Prior Mac run measured 1,410 rows/s and 60.1 ms per as-of read for 100-row cases. Both 1,000-row cases hit the client timeout during import or setup. The staged SQL change awaits a Docker-backed rerun. |
| Research | Fresh offline evaluation passed five synthetic cases with two expected claims, zero false positives and full measured retrieval recall, extraction precision/recall, citation support and abstention accuracy on that corpus. Median around 0.06 ms. Genuine model resources, latency and quality remain unmeasured here. |

The backtest fixture contains **two synthetic instruments**, **16 sessions from January 2–23, 2024**, **75 observations** (31 opening quotes, 32 closes and 12 facts), and **two corporate actions** (split and dividend). Walk-forward output has three folds. This provides no multi-year or real-ticker benchmark. There is no measured C++ versus Go backtest result because the native replay engine is not implemented.

### Fresh verification and earlier integration evidence

- `make check` and the test portion of `make check test test-dashboard eval-research` passed. CTest passed five cases, Go unit and race suites passed, and Python passed 28 tests. The separate offline research evaluation passed.
- Fresh Go coverage using `go test ./... -count=1 -coverpkg=./... -coverprofile=…` was **53.2% statement coverage**. Environment-gated PostgreSQL tests were excluded from this run. No aggregate C++ or Python line-coverage measurement was taken.
- Homebrew Clang 23.1.7 ASan/UBSan passed all five CTest cases on the scalar path. Existing Apple Clang 15 sanitizer startup incompatibility and missing local Eigen/TSan results remain environment limitations.
- The initial dashboard build stopped when the existing Release binary in `build/benchmark` segfaulted on the option fixture. Direct invocation reproduced exit 139. The default binary and sanitizer binary passed the fixture, as did a fresh standalone Apple Clang Release build. A fresh tracked-source checkout also passed offline bootstrap and the full dashboard report generation and handler smoke. The cause of the existing-build crash is undetermined.
- Earlier Mac evidence shows passing PostgreSQL integration, worker crash/reclaim, database stop/start with unchanged results, and durable job latency. Docker socket access blocked a fresh market benchmark in this workspace. The latest large-query transport is covered by a simulated Docker command test, with no verified 1,000-row run yet.

### Technical debt and release gaps

The major current concerns are the existing-build crash, large Docker query timing, and absent real replay scale evidence. The `psql` subprocess and idle polling both impose runtime overhead. A faster engine cannot improve those costs directly. Replay opens require a separately timestamped dataset, and historical membership and delistings are unavailable. Execution approximates daily opening fills and omits settlement, full entitlements and order-book effects. Research quality evidence is fixture-sized. The service is loopback-oriented and single-user. Hosted CI, the dependency and license inventory, operational metrics coverage and production security posture remain unverified. No top-level project license was present in the snapshot.

## 7. Remaining work and recommended order

1. **Finish release verification.** Resolve or document the reproducible existing-build crash, rerun the 1,000-row market suite, check hosted Eigen CI, verify live Ollama and record available resource measurements, and close the browser and dependency review. Add missing operational measurements where they answer a question, especially queue depth, job and recovery duration, retry/lease statistics and provider freshness. Existing drills cover several failures. Actual disk exhaustion and broader real provider fault coverage remain open.
2. **Build a credible backtesting benchmark.** Pin a permitted, multi-year, multi-instrument dataset with explicit open availability, source coverage, corporate actions and revision metadata. Measure Go replay runtime/RSS and use the same workload for future native comparisons. Keep analytical synthetic cases for correctness.
3. **Deliver a native factor and strategy slice.** Specify the versioned inputs and expected outputs. Port pure kernels and preserve Go's temporal controls. Compare exact ranks and decisions, numeric tolerances, and elapsed time and RSS end to end.
4. **Extend C++ to replay batches.** Port the replay hot path only after profiling and parity gates. Preserve Go orchestration and the exact journal. Parallelize independent runs first, then evaluate an optimizer port.
5. **Present the evidence by role.** Quant engineering gets native numerics, deterministic streams, causal backtests and measured runtime/RSS. Stripe and fintech get exact double-entry accounting, reconciliation, idempotency and fault recovery. Big tech SWE gets a clear process boundary, race-tested concurrency, observable jobs and reproducible benchmark methodology. Lead with those outcomes over a target language percentage.

Primary repository evidence includes [master plan](plans/master-plan.md), [progress](progress.md), [architecture](architecture.md), [runtime](job-runtime.md), [backtesting](backtesting.md), [benchmarks](benchmarks.md), [research](research.md) and [release checks](release-checks.md).
