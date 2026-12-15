# QuantForge — master implementation plan

**Status:** Original scope implemented with release verification open. C++ expansion architecture approved. Stage 12 execution awaits plan approval. **Repository:** `https://github.com/hraparla06/QuantForge`. **Goal:** Backend-first financial intelligence and computation platform; no required paid subscriptions or hosted infrastructure.

## Instructions for Codex

Load the installed Superpowers skills for brainstorming, writing-plans, test-driven-development, executing-plans (or subagent-driven-development), systematic-debugging, requesting-code-review and verification-before-completion. Use worktrees only when appropriate and authorized. If skills are unavailable, report that and follow their documented methodology instead; do not claim native execution. Read this plan and inspect the actual repository, Git remote, current branch, working tree, available compilers, local hardware and dependencies. Preserve existing work. Before coding each stage, write a concrete, file-level task plan in `docs/superpowers/plans/` based on the actual tree. Each task specifies interfaces, failing tests, implementation, verification command, expected output and review. For the approved expansion, begin with Stage 12 after its file-level plan is reviewed. Present verification and request approval at each subsequent stage gate. No commits, pushes, branch creation or destructive operations without explicit approval; no AI attribution in code or commits. Do not fabricate benchmark results. Keep `docs/progress.md` updated with tests run, outcomes, blockers and design changes. Use red-green-refactor and review security, correctness, concurrency and complexity. If a test fails, reproduce and diagnose before modifying unrelated code.

Each implementation stage is split into two independently buildable commits with descriptive messages. Omit stage labels, stage numbers and attribution trailers from commit messages. Pushing remains a separate authorization.

## Architecture and scope

One Go application codebase, separate API and worker processes, standalone C++20 compute executable, Python reference/research process, one PostgreSQL database with optional pgvector, local artifact storage and thin React/TypeScript UI. Avoid Kafka, Redis, Kubernetes, paid services and unnecessary microservices. Explicit interfaces enable future scaling. Core scope: USD, daily US equity data, long-only cash portfolios, paper trades only; no broker connection or real orders. Derivatives are educational pricing experiments, not live positions. Prioritize correctness over feature count.

```mermaid
flowchart TD
    U((Researcher)) --> UI[React dashboard / CLI]
    UI -->|HTTP JSON| API[Go API: validation and ownership]
    subgraph Go[Go backend and workers]
      API --> P[Portfolio and ledger]
      API --> J[Job scheduler]
      API --> R[Research coordinator]
      I[Concurrent ingestion] --> N[Normalization and deduplication]
      W[Compute worker: leases and CPU budget]
      E[Historical event replay] --> P
      O[Outbox dispatcher] --> J
    end
    subgraph Sources[External sources optional]
      S[SEC EDGAR / company releases / permitted RSS]
      M[CSV / optional free market and macro APIs]
    end
    S --> I
    M --> I
    N -->|Atomic facts and outbox| DB[(PostgreSQL)]
    P -->|Atomic journal| DB
    J -->|Durable jobs| DB
    DB -->|Claim / renew lease| W
    DB --> O
    DB --> SN[(Immutable input snapshots)]
    SN --> W
    subgraph Compute[C++ numerical engine]
      C[Risk / Monte Carlo / optimization / pricing]
    end
    subgraph Intelligence[Python research]
      H[Hybrid retrieval: text + optional vectors] --> L[Local LLM / structured extraction]
      L --> V[Evidence validation and thesis revisions]
      V --> A[Bounded scenario proposals]
    end
    W -->|Managed subprocess| C
    W --> E
    W --> H
    R --> J
    DB --> H
    A -->|Validated assumptions| J
    C --> F[(Versioned result artifacts)]
    E --> F
    V --> F
    F --> API
    T[NumPy / SciPy reference] -. verifies .-> C
    classDef data fill:#fff1d9,stroke:#d8a34f,color:#775017
    classDef quant fill:#e5eaff,stroke:#798bd8,color:#293b80
    classDef ai fill:#f0e4ff,stroke:#ad83df,color:#58358a
    classDef backend fill:#def3f6,stroke:#4e9bad,color:#164b57
    class DB,SN,F data
    class C,T quant
    class H,L,V,A ai
    class API,P,J,R,I,N,W,E,O backend
```

Diagram is logical, not proof of deployed functionality. Workers own result publication and ledger writes; replay uses a run-scoped ledger, not the user's actual holdings. Subprocesses receive validated immutable inputs and never write directly to canonical DB. Research jobs cannot trigger real trades. Use an explicit dispatcher policy to prevent scenario-job loops.

## Zero-required-cost policy

Default demo must work without network or API keys after dependencies/images have been installed. Ship deterministic synthetic data, generated filings/news fixtures and mock model outputs clearly labeled; do not redistribute restricted vendor data. No credit card, cloud account, premium API, paid LLM or brokerage credentials required. Optional local Ollama inference and embeddings use downloaded models with verified licenses, sized to actual RAM; default CPU-compatible mode, bounded context and concurrency. Lexical retrieval and deterministic extraction fallback when model unavailable; distinguish fallback/mock from genuine AI output. Real news mode: permitted RSS metadata, official company releases and SEC documents, respect rights, robots/access restrictions and quotas; do not bypass paywalls. Store URL, times, hash and permitted excerpt, not unauthorized full text. CSV market data baseline; optional Alpaca Basic if eligible and provider terms permit (coverage limitations); optional FRED/ALFRED free key and series-specific terms. SEC no API key, descriptive User-Agent and conservative rate limit below published maximum. External providers off by default; no automatic upgrade or charge. Local machine electricity, storage and internet are not literally costless. CI must also run locally; no reliance on paid CI minutes. Document hardware and dependency licenses.

## Proposed repository layout

`engine/{include/quantforge,src,tests,benchmarks}`, `backend/{cmd/api,cmd/worker,cmd/qfctl,internal/{api,storage,portfolio,ledger,scheduler,compute,ingestion,snapshots,replay,outbox,research}}`, `research/{reference,intelligence,tests}`, `database/{migrations,queries}`, `frontend/src`, `contracts/`, `testdata/`, `docs/`, `scripts/`, `compose.yaml`, `Makefile`. Create only as needed. Contract versions and errors documented. Proposed commands below must be implemented and verified, not assumed already present.

## Stage 0 — Design, tooling, and runnable skeleton

- [ ] Inspect repo and tools; record architecture decisions for Go/C++ boundary, PostgreSQL queue, money representation, temporal semantics, data sources, AI provider and scope. Compare subprocess vs cgo/gRPC, custom threads vs OpenMP, relational queue vs broker. Write `docs/architecture.md`, `docs/adr/`, `docs/progress.md` and concise README; diagram labels planned vs implemented.
- [ ] Scaffold builds only where necessary. CMake/CTest, Go module, Python venv/lock, local PostgreSQL compose service, `.env.example`, `.gitignore`; pin dependencies and provide reproducible bootstrap. Use secret-free fixtures. Establish format/lint and `make test`, `make demo`, `make benchmark` as stages become available. Add CI without external secrets.
- [ ] First smoke test: C++ binary builds and returns version; Go health handler returns success; Python reference imports; migration applies to clean database. Document native alternatives to Docker Desktop licensing if needed (e.g. Linux engine or compatible local runtime).

**Gate:** clean bootstrap and smoke commands work on actual machine; architecture and scoped milestones approved. No feature code before approval.

## Stage 1 — Numerical reference and serial C++ risk engine

Files: `research/reference/risk.py`, `research/tests/test_risk.py`, `engine/include/quantforge/risk.hpp`, `engine/src/risk.cpp`, `engine/tests/risk_test.cpp`, `contracts/risk-v1.json` (proposed paths).

- [ ] Define typed input: ordered instrument IDs, aligned prices, weights, date/frequency, missing-data policy, currency, confidence/horizon. Validate finite inputs, positive prices, dimensions, sample size, weights, no silent forward fill. Use float64 for analytics; monetary ledger uses exact decimals/fixed point separately.
- [ ] Python independent reference: simple/log returns explicitly distinguished, covariance with documented degrees of freedom, correlation, annualized volatility, max drawdown, historical VaR and expected shortfall with documented tail convention, risk contribution. Handle zero variance explicitly. Define risk-free-rate and annualization assumptions for Sharpe.
- [ ] Serial C++ implementation with Eigen. Expose narrow CLI `quantforge-engine risk --input ... --output ...`; typed failures, schema version, stable output ordering. Do not rely on shared Python calculations for correctness tests.
- [ ] Test analytical 1- and 2-asset cases, zero volatility, singular covariance, missing prices, invalid weights, nonfinite values, VaR/ES edge cases and risk contribution sum. Golden cross-language comparisons use absolute and relative tolerance documented per statistic.

**Verify:** `cmake -S engine -B build/engine && cmake --build build/engine && ctest --test-dir build/engine --output-on-failure`; `python -m pytest research/tests -q`; cross-language fixture command through `make test`. **Gate:** independently verified metrics; no NaN/Inf silently serialized; CLI works offline.

## Stage 2 — Parallel Monte Carlo and performance engineering

Files: `engine/src/{simulation,random,concurrency}/`, corresponding headers/tests and `engine/benchmarks/`.

- [ ] Implement serial correlated GBM with documented drift/covariance assumptions, time units and initial holdings. Cholesky only when positive definite; handle PSD via validated eigendecomposition or explicit repair policy, report repair. Test analytical moments and zero-vol paths.
- [ ] Introduce deterministic counter-based RNG (e.g. Random123/Philox after license check); map seed/path/time/random draw to unique coordinates; version RNG and normal transformation. Fixed chunk boundaries independent of worker count. Stable aggregation and deterministic tie ordering; document platform-dependent tolerance rather than promise universal bitwise equality.
- [ ] Implement bounded `std::jthread` workers, reusable per-thread buffers and cooperative stop checks; avoid nested Eigen/BLAS thread oversubscription. Terminal-only results plus optional sampled paths and streaming path-dependent statistics. Quantiles/ES from terminal losses; do not discard tails needed by metric.
- [ ] Add historical block bootstrap and paired portfolio comparisons with common random numbers after baseline correctness. Explicitly distinguish model assumptions from forecasts.
- [ ] Benchmark serial C++, parallel C++ and optimized NumPy on equivalent workloads and precision. Start 10 assets/10k paths/30 steps; scale to 50 assets/100k paths/252 steps if feasible. Larger workloads optional. Report median, variance, paths/sec, peak RSS, scaling, hardware, build flags, algorithm and seed. Compare allocation-heavy vs rolling-buffer approach. No arbitrary speedup claims.

**Verify:** CTest, Python tests, thread count 1/2/4 equivalence, ASan/UBSan and supported TSan runs separately, cancellation and bounded allocation tests; `make benchmark`. **Gate:** repeatable results, no known races, measured performance table, documented limitations.

## Stage 3 — Go API, immutable artifacts and durable compute runtime

Files: `backend/internal/{api,scheduler,compute,storage,snapshots}`, `database/migrations/`, `contracts/job-v1.json`.

- [ ] Define HTTP endpoints: `POST /api/v1/simulations`, `GET /api/v1/jobs/{id}`, `POST /api/v1/jobs/{id}/cancel`, `GET /api/v1/runs/{id}`, `POST /api/v1/runs/{id}/replay`, `/healthz`, `/readyz`. Async submissions return 202 and run/job identifiers. Errors typed; bound input/body size, paths, asset count, time steps, execution time and artifact size. Single-user local mode binds loopback; if multi-user enabled, authenticate and enforce owner scoping on every endpoint.
- [ ] Persist jobs and immutable run manifests with input snapshot hash, parameters, RNG/model/engine versions, build metadata, status and result hash. Canonical serialization, atomic file rename and hash verification; do not hash ephemeral timestamps into logical result identity. Separate job attempts from run identity.
- [ ] Idempotency table unique by owner, endpoint and key; request hash; same key+payload returns original job; different payload returns conflict. Commit idempotency record and job in same transaction. Test concurrent requests and lost response retries.
- [ ] PostgreSQL queue claims via short transaction and `FOR UPDATE SKIP LOCKED`; lease deadline, heartbeat, attempt/fencing token, max attempts, retry backoff, terminal states. Execution at least once; result publication conditional on active token, atomic DB pointer to completed artifact; orphan artifact cleanup. Cancel queued/running jobs safely; terminal races have documented winner. Crash recovery reruns immutable work; no exactly-once execution claim.
- [ ] Go worker invokes C++ using safe argv (no shell), private workdir, timeouts, stderr bounds, process termination and cleanup. CPU-token budget across Go jobs and native threads; enforce memory limits where supported and document fallback. Separate API and worker processes; no network service per module.
- [ ] Fault tests: worker dies, lease expires, stale worker result rejected, duplicate submissions, cancellation race, oversized job, corrupt result, database unavailable and recovery. Test with real PostgreSQL, not just mocks.

**Verify:** `cd backend && go test ./... && go test -race ./...`; real-DB integration suite via `make test-integration`; `make demo` submits and retrieves a run. **Gate:** crash recovery and idempotent publication proven; resource budgets documented; no paid dependencies.

## Stage 4 — Financial data, temporal storage and ingestion

Files: `backend/internal/{ingestion,marketdata,snapshots}`, migrations, provider fixtures.

- [ ] Canonical instruments with stable identifiers, ticker history, currency, trading calendar, daily raw/adjusted bars and corporate actions. Explicit adjustment basis; never double count dividends or splits. Preserve effective, published, known and ingested timestamps and revision identity. Separate public availability from actual system-observed availability. Keep original provider identifiers, source URL and content hashes.
- [ ] CSV price/portfolio adapters first, SEC submissions/companyfacts and filing accession linkage next; bounded workers, quotas, deadlines, jittered retries, dedupe, pagination, caching and schema drift detection. Store permitted raw artifacts; quarantine invalid inputs. Optional free market provider and macro adapter behind explicit configuration.
- [ ] For point-in-time queries select only revisions available at decision timestamp and contained in pinned dataset snapshot. Preserve amendments; reject or mark uncertain availability. Do not infer exact availability solely from quarter end or date-only records. Document historical universe coverage and survivorship limitations.
- [ ] News adapter for permitted RSS and issuer releases, metadata and short licensed excerpts; safe URLs, restrict redirects and private addresses, size/time limits, sanitize text. No unauthorized scraping. Fixture news sources synthetic.
- [ ] Transactional outbox: insert normalized fact/event and outbox entry in same database transaction; dispatcher retries with leases; per-consumer inbox/dedupe unique event ID and side effect in same transaction. External actions cannot assume atomicity; no duplicate logical jobs, no feedback loops.

**Verify:** reimport fixtures twice produces same canonical records; amended facts invisible before known date; snapshot unchanged after correction; timeout/429 retry bounded; crash before/after outbox dispatch recovers; query plans measured using `EXPLAIN ANALYZE`. **Gate:** fully offline fixture replay plus optional SEC ingestion smoke; source and freshness visible.

## Stage 5 — Double-entry accounting and reconciliation

Files: `backend/internal/{ledger,portfolio}`, migrations, `contracts/ledger-v1.json`.

- [ ] Define chart of accounts for cash, equity cost basis, contributions, fees, realized gain/loss and dividend income. Fixed-point integers or PostgreSQL NUMERIC with explicit scales, currency, rounding and overflow checks; asset quantity precision separately. USD only initially. Journal transaction and postings immutable; balanced by currency; validate within atomic DB transaction, concurrency-safe balances/positions; unique external event ID. No direct edits or deletion of posted journals; corrections via reversals.
- [ ] Model initial deposit, buy, sell, fees, dividend, split, reversal. Specify FIFO or weighted-average cost basis in ADR; realized gains/losses from cost basis. Market valuation separate from accounting cost basis; no silent mixing. Splits change quantity/cost per share but preserve total basis; fractional rules explicit. Cash cannot go negative in long-only no-margin mode.
- [ ] Ledger projection and reconciliation rebuild holdings/cash from immutable events; verify postings balance, cost basis, position quantity, external reference completeness and projected vs reconstructed balances. Flag discrepancies without silently repairing. Run-scoped simulation journals separate from imported portfolios. Import holdings with explicit initial basis assumptions and opening entries.
- [ ] Test exact cent rounding, overspending race, concurrent duplicate transaction, partial rollback, reversed transaction, fees, split, dividend, realized gains and independent reconciliation; property tests generate valid sequences and verify invariants.

**Verify:** Go unit/race/integration tests; fixture journal reconciles exactly; injected projection discrepancy is detected. **Gate:** no unbalanced postings or duplicate logical transactions; accounting assumptions documented.

## Stage 6 — Deterministic historical replay and factor backtesting

Files: `backend/internal/{replay,strategies}`, `testdata/golden/`.

- [ ] Event queue ordered by availability timestamp, event priority and stable ID; simulated clock; strategies receive only as-of view, never arbitrary future dataset. Implement daily market calendar, publication events, corporate actions, decisions, orders and fills. Signal at close executes next eligible open or documented later price, not same close. Missing price means no fill under explicit rules.
- [ ] Implement buy-and-hold, equal-weight and momentum baseline; then point-in-time value/quality factors. Configurable fees, slippage, liquidity assumptions, turnover, benchmark total returns, cash/position ledger and run manifests. Handle delistings if available; otherwise restrict universe and label survivorship bias. Separate strategy decisions from executions and account for costs.
- [ ] Chronological train/validation/holdout and walk-forward evaluation; freeze parameters before test; report unsuccessful strategies too. No modern LLM-derived historical signals in verified no-lookahead mode (pretraining can contain future facts); deterministic rules only for verified baseline.
- [ ] Test future-event injection, amended filing, same-timestamp ordering, split preservation, missing prices, costs, insufficient cash, repeatability, benchmark consistency and ledger isolation.

**Verify:** `make test` and integration suite; two identical runs produce matching logical results; future fixture changes do not affect earlier decisions. **Gate:** reproducible backtest with explicit coverage and modeling limitations.

## Stage 7 — Local AI financial intelligence

Files: `research/intelligence/{providers,retrieval,extraction,verification,thesis,evaluation}/`, contracts and Go research coordinator.

- [ ] Define Python worker CLI with structured JSON request/result; local Ollama provider plus deterministic fixture provider and lexical fallback. No paid API calls. Select model after RAM/license review, pin model digest, prompt/schema/version, temperature and retrieval settings; no claim of exact LLM regeneration. Store original result and evidence for replay.
- [ ] Parse SEC HTML/XBRL and permitted release/news content; chunk by document sections, retain source spans, accession, URL, timestamp and hashes. PostgreSQL full-text search baseline, optional local embeddings + pgvector, metadata/known-at/snapshot filter before ranking; reciprocal rank fusion and optional reranking only if evaluation improves. No remote embeddings required.
- [ ] Extract typed events: guidance, earnings, margin, debt, dividends, buybacks, regulation. Schema includes instrument, event kind, units, period, old/new values if stated, citations/span offsets, uncertainty and verification status. Verify numeric units and values with structured facts/source spans; reject hallucinated citations, contradictory facts and unsupported claims. Distinguish reported fact, opinion and scenario assumption. Abstain on insufficient evidence. Treat all fetched text as untrusted; model cannot run tools, SQL, shell, trades or unrestricted URLs.
- [ ] Versioned thesis with deterministic factor scores (value, quality, growth, momentum, risk), source-backed bull/bear narrative and change explanations. Compute ratios outside LLM. Never substitute model's subjective score for financial factor. Optional experimental labels with explicit limitations, no real trading or personal advice.
- [ ] Build hand-labeled synthetic/public-permitted evaluation corpus; measure retrieval recall@k, numeric extraction precision/recall, citation support, abstention, false positives and inference latency. Include prompt injection, misleading dates, missing figures, conflicting reports and model unavailable cases. Establish baseline before optimizing.

**Verify:** `python -m pytest research/tests -q`, offline deterministic fixture evaluation, optional genuine local-model evaluation reported separately; Go contract integration tests. **Gate:** verified source spans and structured events, unsupported claims rejected, offline path functional, real local AI demonstrated when hardware permits.

## Stage 8 — Evidence-to-risk integration and watchlist

- [ ] Use verified financial event to update factors/thesis and propose bounded scenario parameters. Explicit mapping rules from event type to assumptions; no direct conversion of LLM sentiment into market return forecast. Validate schema/ranges and require user confirmation for hypothetical shock inputs where appropriate. Store evidence IDs, scenario author, baseline and shock assumptions, model version and run manifest.
- [ ] Schedule paired baseline/scenario runs against same snapshot and random streams. Compute delta VaR/ES, exposures and asset risk contributions; show uncertainty, horizon and model limitations. Persist research report with links to exact evidence and compute run. Failed or unverified events must not silently schedule simulations. Add opt-in local watchlist events; no paid notification service, no external messaging required.
- [ ] Test end-to-end synthetic guidance revision: ingestion -> outbox -> verified extraction -> thesis revision -> validated scenario -> C++ job -> versioned report. Duplicate event does not duplicate analysis; later revision does not mutate earlier report. Test failed AI and worker recovery.

**Gate:** one reproducible integrated demo connecting financial research to numerical analysis; no unsupported causal or predictive claims.

## Stage 9 — Advanced quantitative modules

- [ ] Constrained mean-variance optimization with tested solver; long-only, sum-to-one, bounds, optional sector constraints, turnover cost. Infeasible inputs explicitly rejected; compare equal-weight and current allocation; verify against SciPy and small analytical solutions. Document estimation sensitivity.
- [ ] DCF valuation and sensitivity with explicit revenue/growth/margin/discount assumptions; terminal growth less than discount rate; distinguish valuation assumptions from actual facts.
- [ ] European option pricing: Black-Scholes reference, binomial tree, Monte Carlo; test put-call parity, zero-vol/expiry limits and convergence; compare antithetic/control-variate variance reduction under equivalent compute budget and confidence intervals. Greeks optional after pricing verified. No live options feed needed.
- [ ] Optional checkpoint/resume using deterministic chunk IDs, versioned manifests and atomic progress. Prove interrupted run matches fresh run; add only after profiling. SIMD, GPU, distributed workers and streaming are stretch experiments, not release blockers.

**Gate:** each advanced module independently verified and benchmarked; defer incomplete extensions rather than claim them.

## Stage 10 — Thin frontend and CLI

- [ ] React/TypeScript/Vite with simple navigation: Portfolio (holdings/exposure/ledger reconciliation), Simulations (parameters, progress, distributions), Backtests (equity/drawdown/benchmark/fills), Research (citations, evidence, thesis timeline and scenarios), Engine (job status, measured benchmark results). Use lightweight charts; responsive accessible layout; no complex animation/state stack. All numerical calculations from backend; clearly distinguish synthetic and live sources, stale data, uncertainty and model unavailable states.
- [ ] CLI `qfctl` supports demo, import, simulate, job status, backtest, research and replay; CLI usable without frontend. UI polls bounded intervals or SSE only if justified; cancellation and error states. Build one vertical slice early after Stage 3 if helpful, full UI here.
- [ ] Add browser smoke tests against offline demo; verify frontend builds, API contracts, loading/error states, source links and no secrets in client. Local loopback defaults; no public deployment assumed.

**Gate:** recruiter can run demo without credentials; UI shows actual backend results, not hardcoded success metrics.

## Stage 11 — Release, performance, fault injection and documentation

- [ ] Benchmark numerical scaling, p50/p95 job/API latency, peak RSS, ingestion throughput, as-of query latency, recovery time, AI quality and inference resource usage. Document hardware, seeds, compiler, dataset sizes, baseline, methodology, raw output and limitations in `docs/benchmarks.md`. Measure realistic workloads and report regressions.
- [ ] Structured logs with request/job/attempt IDs; redact holdings and keys. Metrics queue depth, job duration, retries, leases, failures, CPU budget, provider freshness. Optional local Prometheus/Grafana. Fault injection worker kill, provider failure, duplicate/out-of-order events, DB outage and disk/artifact corruption; prove recovery and invariants. Security review dependency licenses, secrets, input limits, SSRF, ownership, model injection, local storage and deletion/export. Document limitations rather than claim production-grade security.
- [ ] Clean-clone verification: dependency bootstrap, offline demo after setup, all tests, sanitizers where supported, race tests, benchmark smoke, frontend build. Record actual commands and output. No real-money execution, billing, or external credentials required.

**Gate:** independently runnable demo, truthful documentation, reproducible benchmark data and all critical tests passing. Stop and request approval before final commit/push.

## Approved expansion — stages 12–23

The original local-first plan is estimated at **85–90% complete** as of the
[current-state assessment](../current-state-assessment.md). Stages 0–11 above
are the historical scope and retain their original acceptance criteria.
Implementation and verification evidence lives in [progress](../progress.md).
Stage 12 closes outstanding release work before the computation expansion.
The new stages add scope and do not change that original-scope estimate.

### Target architecture for the expansion

| Layer | Ownership |
| --- | --- |
| C++20 computation plane | Financial kernels, numerical algorithms, strategy evaluation, causal replay, execution proposals, optimization, derivatives, and isolated synthetic market simulation. |
| Go control and financial state | REST, CLI, concurrent ingestion, provenance, resource management, idempotency, cancellation, durable jobs, leases, retries, fencing, outbox, persistence, and authoritative exact accounting and reconciliation. |
| Python research and references | Financial news and filing research, evidence retrieval and verification, optional local Ollama, independent numerical references and evaluation. |
| PostgreSQL and local artifacts | Transactional persistence and immutable content-addressed inputs, manifests and results. Go owns writes and validates proposed output before publishing. |
| Browser | Existing lightweight JavaScript dashboard. Add React or TypeScript only to satisfy a concrete functional requirement. |

```mermaid
flowchart TD
    UI["JavaScript dashboard and Go CLI"] -->|"Loopback API and local commands"| Go["Go control plane"]
    Go -->|"Bounded versioned batches"| CPP["C++20 computation plane"]
    CPP -->|"Analytics and fill proposals"| Go
    Go -->|"Validated journal commands"| Ledger["Go accounting and reconciliation"]
    Ledger -->|"Atomic persistence"| DB[("PostgreSQL")]
    Go -->|"Jobs, revisions and outbox"| DB
    Go -->|"Immutable artifacts"| Store[("Local content-addressed storage")]
    Go -->|"Versioned evidence requests"| Py["Python research and references"]
    Py -.->|"Optional localhost inference"| Ollama["Ollama"]
```

Use one bounded subprocess per batch. Pin contracts, inputs, availability
policies and model/engine versions. Retain Go replay and existing Python
numerical implementations as references and fallbacks where appropriate.
Use exact comparisons for cents, share quantities, postings and identifiers.
Specify numerical tolerances and tie-break rules before implementing kernels.
Require measured end-to-end performance and correctness gates before changing
defaults. Keep the project usable offline, with local PostgreSQL and optional
local inference. Use permitted data and synthetic fixtures without paid
services or hosted infrastructure. Evaluate C++ work by workload and
engineering benefit.

## Stage 12 — Stabilize existing release

Follow the [file-level plan](../superpowers/plans/2026-12-14-stage-12-release-stabilization.md).
Reproduce the existing Release option crash against isolated controls, verify
the latest bulk PostgreSQL transport with all four benchmark cases, exercise
Eigen and ASan/UBSan, attempt separate TSan, inventory license evidence, run
the local model smoke, and strengthen release verification. Preserve raw
historical benchmark evidence.

**Gate** — Record confirmed cause or bounded unresolved reproduction, regression
tests where applicable, measured database results or explicit blockers, and a
release matrix with pass, fail, and blocked outcomes. Resolve or obtain an
explicit disposition for blockers before advancing.

## Stage 13 — Historical benchmark dataset

Follow the [file-level benchmark plan](../superpowers/plans/2026-12-14-stage-13-historical-benchmarks.md)
after Stage 12 is verified and reviewed. Use freely available and permitted
data or authorized user-supplied CSV. Pin sources, rights, dated instrument
membership, revisions, observations, missingness, corporate actions and
availability policy. Record actual historical coverage and keep synthetic
workloads clearly labeled.

| Target workload | Measurement or acceptance evidence |
| --- | --- |
| 10 years and 500 unique equity tickers | Report the actual interval, stable instrument count, historical membership coverage and any gaps. |
| Approximately 1.26 million daily price observations | Report accepted and rejected observations by source and coverage. The estimate assumes about 252 sessions per year for each ticker. |
| 10,000 SEC filings ingested where permitted and practical | Count unique accessions successfully persisted. Report the separate set of filings actually analyzed by Ollama. |
| 200 independently labeled financial claims | Pin reference labels, evidence and cutoffs and measure model and lexical results separately. |
| 1 million Monte Carlo paths | Report a native-library workload with dimensions, seed, runtime, throughput, peak memory and completion status. Preserve existing service limits. |
| Larger C++ versus NumPy comparisons | Compare equivalent workloads and precision with reproducible settings, including failures and memory limits. |
| Go historical replay baseline | Record runtime, throughput, peak memory, correctness and staging overhead before migrating replay. |

**Gate** — A reproducible benchmark manifest, documented rights and coverage,
and measured Go and numerical baselines with raw evidence. Report achieved
sizes and explain partial workloads. Targets are goals rather than guarantees.

## Stage 14 — Native financial factor engine

Implement pure C++20 rolling returns, momentum, volatility, moving averages,
factor normalization, ranking and target weights. Define a versioned batch
contract with explicit observation availability, missing-value semantics,
stable tie-breaking, units and tolerances. Compare with Go where equivalent
kernels exist and independent Python computations elsewhere.

**Gate** — Pinned and generated cases demonstrate causal eligibility, stable
rank order, and numerical parity. Measure serialization and batch overhead.

## Stage 15 — Native strategy execution

Define a deterministic strategy interface over eligible views. Implement
momentum, equal-weight, mean reversion and supported fundamental factors.
Shadow comparable Go strategies and use independent fixtures for new ones.

**Gate** — Equivalent rules produce equivalent signals and targets within
documented tolerances and with the same deterministic tie order. New rules
pass analytical fixtures. Keep Go as the default until parity and end-to-end
performance gates are met.

## Stage 16 — Native historical replay

Replay deterministic event order, simulated time, causal observations,
corporate actions and native strategy invocation. Retain Go as fallback and
differential oracle. Use identical snapshots and availability policies.

**Gate** — Golden and generated differential tests compare events, decisions,
fills, holdings and reports. Moving future observations cannot affect an
earlier decision. Monetary and quantity states match exactly where compared.

## Stage 17 — Native execution simulation

Move proposed fill computation, slippage, liquidity and modeled execution
costs into C++. Return typed proposals with versioned exact monetary and
quantity representations. Go validates proposals and owns atomic journal
posting, reversals and reconciliation.

**Gate** — Compare no-fill, partial fill, cash-limit, split, fee and rounding
cases. Require exact accounting parity and reject invalid proposals without
changing the journal.

## Stage 18 — Parallel strategy evaluation

Run independent backtests, walk-forward folds and parameter combinations
concurrently. Reuse bounded native thread budgets and deterministic random
streams. Coordinate Go workers with native threads.

**Gate** — Results remain stable across supported worker counts. Publish
end-to-end throughput, peak memory and subprocess overhead, with a serial
baseline and workload sizes.

## Stage 19 — Native portfolio optimization

Implement a constrained C++ solver after comparing open-source solvers and
numerical algorithms. Retain Python and SciPy as independent references.
Cover constraints, turnover, convergence and infeasibility.

**Gate** — Verify feasibility and objective values on analytical and
reference fixtures and document convergence, failures and scaling.

## Stage 20 — Advanced derivatives

Extend existing European pricing with analytical and numerical Greeks,
implied volatility, convergence tests, and justified additional pricing
models. Define domains, bounds and numerical behavior at edge cases.

**Gate** — Compare analytical, finite-difference, tree and Monte Carlo
results where applicable. Verify implied-volatility round trips and
out-of-domain errors.

## Stage 21 — CPU and memory optimization

Profile before selecting contiguous layouts, SIMD, preallocation, batch
execution or scratch-buffer improvements. Retain portable scalar paths.

**Gate** — Verify parity on supported architectures and record baseline and
candidate timings and memory, including neutral or negative results.

## Stage 22 — Limit order book simulation

Implement an isolated C++ matching engine for synthetic events. Support
price-time priority, limit and market orders, cancellation and partial fills.

**Gate** — Demonstrate deterministic replay, quantity conservation and no
crossed resting book after matching. Publish synthetic event throughput and
latency with workload details. Keep results scoped to simulation.

## Stage 23 — Integration and release

Run numerical, differential, integration, race, sanitizer, recovery and
end-to-end checks. Verify a clean offline demo and preserve API and CLI
behavior unless a documented versioned change is needed. Reconcile architecture,
README, source rights and benchmark documentation with the shipped system.

**Gate** — Publish a verified release matrix, measured benchmark evidence
and scoped limitations for the actual supported system. Ask for explicit
approval before commits or push.

## README contract — concise, useful, honest

Keep roughly 60–100 lines where practical. Header: `# QuantForge`, one paragraph describing backend-first financial research and computation. Include one readable system architecture diagram (Mermaid in README or `docs/architecture/system.svg`, generated from editable source). Group Go API/worker, data ingestion + PostgreSQL, ledger/replay, C++ engine, Python local AI, artifact store and thin client. Label HTTP, SQL, asynchronous jobs and subprocess boundary; avoid spaghetti arrows, decorative badges and imaginary services. Prefer a light neutral background and readable subsystem colors similar to the supplied example. Keep detailed sequences, schema, failure handling and ADRs under docs; link them. Keep the visible README diagram and features focused on the implemented C++ computation plane, Go control plane, Python research and persistent financial infrastructure. Put planned changes and progress in docs. Add 4–6 feature bullets, stack, verified quickstart (offline, no API keys), actual test/benchmark commands, link to measured benchmarks, data/licensing and educational limitations. Do not claim performance before measuring or list unused technologies. No AI attribution. Update diagram when implementation changes. Do not commit generated large datasets/models or secrets.

Suggested documentation files: `docs/architecture.md`, `docs/architecture/system.mmd` or `.dot` + `.svg`, `docs/architecture/job-lifecycle.mmd`, `docs/architecture/evidence-to-risk.mmd`, `docs/financial-models.md`, `docs/data-sources.md`, `docs/benchmarks.md`, `docs/adr/`, `docs/progress.md`.

## Sources to consult

- Superpowers: https://github.com/obra/superpowers (writing-plans, TDD, execution and verification skills)
- SEC: https://www.sec.gov/search-filings/edgar-application-programming-interfaces and https://www.sec.gov/developer
- FRED/ALFRED: https://fred.stlouisfed.org/docs/api/fred/ and https://alfred.stlouisfed.org/
- Optional Alpaca market data: https://docs.alpaca.markets/us/docs/market-data-faq (verify eligibility, free coverage and terms before use)
- Ollama: https://github.com/ollama/ollama (local inference and structured output)
- PostgreSQL: https://www.postgresql.org/docs/current/sql-select.html (SKIP LOCKED)
- pgvector: https://github.com/pgvector/pgvector
- Random123: https://github.com/DEShawResearch/random123
- Original RiskLab Engineering Roadmap (provided by user), especially data provenance, numerical validation, historical replay and benchmark acceptance criteria.

## Original kickoff record

The original kickoff required a repository and toolchain inventory and Stage 0 plan before implementation. The current checkpoint is the Stage 12 plan. At each later gate provide files changed, test results, benchmark results if applicable, limitations, deviations from plan and next-stage proposal. Ask before any commit or push.
