# QuantForge Stage 0 implementation plan

**Status** Proposed. Awaiting explicit approval before implementation.

**Goal** Establish a reproducible, offline-capable development skeleton and document the proposed architecture. The source of scope is [the master plan](../../plans/master-plan.md). Stage 0 ends at a version command, an HTTP liveness check, a Python import, and a clean PostgreSQL migration.

## Inspection

- The workspace is `/Users/harivallabhraparla/QuantForge`. Local `main` and the cached `origin/main` both point to `9eed5b3`. Fetch and push URLs are `https://github.com/hraparla06/QuantForge.git`. A live remote check failed because the shell could not resolve GitHub.
- `README.md` is the only tracked file. The master plan was already untracked at the start of inspection. No application code or automated tests existed.
- All 15 Superpowers skill definitions are readable via `~/.agents/skills/superpowers`, linked to the upstream clone. Planning and verification guidance was read from disk. Load the execution, TDD, debugging and review workflows when implementing.
- Apple M4, arm64, 10 CPU cores, 16 GB unified memory and about 150 GiB available disk. Detected Go 1.27.4, Apple Clang 15, GNU Make 3.81, Python 3.14.7, Node 25.6.1, Homebrew, Docker Compose 5.7.0 and the Ollama CLI. CMake, Ninja, Graphviz and native PostgreSQL tools were absent from PATH.
- A basic C++20 syntax probe passed. A separate probe failed because this Clang/libc++ combination lacked `std::jthread` and `std::stop_token`. Docker's selected socket was absent. Ollama's model list could not be verified because the sandbox denied the localhost connection.

## Proposed architecture decisions

| Area | Proposal | Alternatives and trade-offs |
| --- | --- | --- |
| Service boundaries | Keep one Go module. Use native Go API and worker processes, PostgreSQL locally, and versioned file-based JSON across managed C++ and Python subprocesses. Go owns validation and canonical publication. | cgo reduces serialization overhead but adds ABI/build coupling and shares the Go process failure domain. gRPC supports remote workers but adds a service lifecycle and transport; reconsider only after measuring subprocess costs. |
| Concurrency | Use serial C++ in Stage 1. Before Stage 2, verify a newer arm64 compiler and standard library for `jthread` and cancellation. Use bounded workers and one CPU budget across Go jobs and native threads. | OpenMP offers convenient loop parallelism but adds runtime/toolchain setup and leaves cancellation and deterministic reduction as separate work. Joined `std::thread` with cooperative stop is a fallback if the portable toolchain proves unsuitable. |
| Durable jobs | Start with one PostgreSQL queue in Stage 3. Use short claim transactions, leases and fenced publication. Use the DB as the authoritative artifact index. | A broker adds another failure boundary between job creation and database commit. An in-memory queue is simple but cannot prove restart recovery. SQLite is useful for embedded apps, but would require a different concurrent claim design. |
| Money | Represent USD journal totals as checked signed integer cents and share quantities at a separate fixed scale. Use exact intermediate decimal/rational arithmetic for price × quantity and allocate rounding residuals explicitly. Propose weighted-average basis for the paper ledger. | PostgreSQL NUMERIC gives flexible precision but needs matching Go and serialization semantics. FIFO requires lot tracking and can be added if lot-level accounting becomes a goal. |
| Temporal data | Keep effective, published, first-observed and ingested times and immutable revision IDs. Replay selects by an explicit availability policy and pinned snapshot. Coarse source dates become conservative availability bounds. | Overwriting corrected facts is simpler but makes historical results depend on when they are reproduced. Effective dates alone admit future information. |
| Data and AI | Ship synthetic daily CSV and release fixtures as stages need them. Use opt-in SEC ingestion, optional source-approved macro/pricing adapters, PostgreSQL text search, deterministic extraction and optional local Ollama. | Hosted LLMs and paid data conflict with the demo. Vector search, embedding models and a separate index add cost and complexity; adopt only after evaluation shows an improvement. |
| Product scope | USD, daily US equities, long-only cash and paper activity. Launch with CLI-driven backend demos and a thin UI later. Build one visible integrated demo through Stage 8 before treating advanced pricing and optimization as release goals. | Launching with all advanced modules would delay a demonstrable accounting, replay and evidence-to-risk workflow. |

### Dependencies and data availability

- Use the Go standard library and Python standard library for Stage 0. Pin the verified toolchain versions, use an empty third-party Python lock until Stage 1, and verify macOS arm64 and Linux wheels for NumPy/SciPy before selecting the Stage 1 Python minor and locks. Add Eigen, RNG and frontend packages when a stage first uses them.
- Use CMake/CTest and a pinned supported PostgreSQL major and patch image with an arm64 manifest. Record the tested image digest during bootstrap and use a cached image during offline runs. Docker Desktop permits personal use under its current terms. Native PostgreSQL is the account-free, non-container alternative.
- EDGAR offers unauthenticated submissions and XBRL facts. Respect the published 10 requests/s ceiling, use a descriptive User-Agent and configure a lower local limit. Preserve accession and availability provenance. EDGAR does not provide equity price history.
- FRED/ALFRED is optional, requires an API key for API use, and has series-specific rights and vintage coverage. Alpaca free access has feed and account limitations. Verify coverage and redistribution rights before enabling either. Store only allowed metadata/excerpts for news and issuer releases.
- Ollama inference is optional. Qwen2.5 1.5B is an Apache-2.0 candidate. Pin the actual model artifact and license before use. Measure runtime memory on the 16 GB Mac with one bounded context and inference slot. The offline demo must pass with the model service absent.

## Tasks after approval

### 1. Document the approved design

- [ ] Update `README.md` with a short project summary, verified quickstart and test commands, current status, and a compact top-down Mermaid diagram. Use distinct colors for client, Go backend, storage, C++ compute and Python research. Label HTTP, SQL, asynchronous jobs and subprocess IPC. Keep proposed components clearly marked.
- [ ] Create `docs/architecture.md`, `docs/data-sources.md`, `docs/progress.md` and these ADRs under `docs/adr/`: `0001-process-boundaries.md`, `0002-queue-and-artifacts.md`, `0003-money-and-scope.md`, `0004-point-in-time-data.md`, `0005-offline-data-and-local-ai.md` and `0006-native-toolchain-and-concurrency.md`. Define component ownership and record alternatives, decisions, consequences and deferred validations.
- [ ] Review the rendered README at desktop and narrow widths. Check labels and contrast, verify links, and execute every advertised command from a fresh project copy after the remaining tasks. Record output and platform in the progress log.

### 2. Add the native build smoke test

- [ ] Create `engine/tests/version.cmake` and register a CTest named `engine_version` in `engine/CMakeLists.txt`. Expect exit 0, one line `quantforge-engine 0.0.0`, and empty stderr for `--version`. Assert an unknown flag exits 2 and emits a usage message on stderr. Run once against a temporary stub and observe failure for the output/exit assertions.
- [ ] Implement the minimal argument handling in `engine/src/main.cpp`. Use C++20 without requiring the Stage 2 threading facilities. Build with `cmake -S engine -B build/engine && cmake --build build/engine`.
- [ ] Run `ctest --test-dir build/engine --output-on-failure`. Expect the smoke test to pass. Review build paths containing spaces, no configure-time downloads, and the distinction between binary version and future contract version.

### 3. Add the Go liveness smoke test

- [ ] Create `backend/go.mod` and `backend/internal/api/health_test.go`. Specify `NewHandler() http.Handler` and use `httptest` to assert GET `/healthz` returns 200, JSON content type and payload `{"status":"ok"}`. Assert unknown path returns 404 and unsupported method returns 405. Observe red with an empty mux.
- [ ] Implement `backend/internal/api/health.go` and `backend/cmd/api/main.go`. Bind to loopback by default, apply HTTP timeouts and expose liveness without requiring a database. Reserve readiness for Stage 3 when the API has DB dependencies.
- [ ] Run `cd backend && GOTOOLCHAIN=local go test ./...` and the same with `-race`. Verify actual loopback binding with the Stage 0 demo and leave public binding outside the default configuration.

### 4. Add the Python reference import smoke test

- [ ] Create `research/tests/test_import.py` and first verify it fails with the reference package missing. Add `research/reference/__init__.py` and `research/requirements.lock` with zero package requirements. Create the venv during bootstrap.
- [ ] Run `PYTHONPATH=research .venv/bin/python -m unittest discover -s research/tests -v`. Expect a clean import using the venv and no third-party packages. Review that the test imports the checked-out package and still works from a fresh checkout.

### 5. Verify a real PostgreSQL migration

- [ ] Create `compose.yaml`, `.env.example`, `database/migrations/0001_init.sql` and `scripts/test-db.sh`. The SQL creates only a project-owned schema and a minimal migration-history table with a version primary key. Apply with PostgreSQL's SQL client and stop on errors. Use a disposable local database and loopback-only published port. Support an explicitly selected native test database through the same assertions.
- [ ] Run the assertion before applying SQL and expect the migration table to be absent. Apply the migration in one transaction and assert exactly one baseline version row. Rerun the migration and verify it is a no-op. Feed invalid SQL in a separate disposable transaction and verify rollback. Check that a stopped DB fails within a bounded timeout and that teardown only removes resources created by the smoke run.
- [ ] Run `make test-integration` after initial image installation. Expect the migration assertions to pass against real PostgreSQL. Review that sample credentials are local development values, connection strings stay out of logs, and the offline test uses the cached image without a pull.

### 6. Combine local checks and prove offline operation

- [ ] Create `Makefile`, `.gitignore`, `scripts/bootstrap.sh` and `scripts/smoke.sh`. Keep recipes compatible with GNU Make 3.81. Provide `make doctor`, `make bootstrap`, `make check`, `make test`, `make test-integration` and `make demo`. Bootstrap creates the venv and explicitly prepares the optional Compose image. Doctor reports concrete missing tools. Check runs Go formatting/vet and local config validation. Demo runs the version command, Python import, loopback HTTP check and migration smoke with bounded cleanup. Reserve `make benchmark` for the first measured workload.
- [ ] Add `.github/workflows/ci.yml` with read-only repository permissions and pinned setup actions. Run the same local test commands on Linux, with disposable PostgreSQL for integration, and no custom credentials. CI is optional for users running all checks locally. No push is needed for the Stage 0 gate.
- [ ] From a fresh copy, run bootstrap and then run check, test, integration and demo with outbound internet unavailable, loopback enabled and external credentials absent. Verify repeated demo runs, a port collision with actionable output, no automatic downloads, and cleanup of only the demo's own processes and DB resources. Test on the actual arm64 Mac and record any environment restriction separately from app failures.

## Review and approval gate

Record the observed red and green results, tool versions, exact commands, offline proof, and any failures or deviations in `docs/progress.md`. Review loopback defaults, migration rollback, path handling, resource cleanup, dependency pins and licenses. Defer real queues, analytics, UI, data ingestion and model downloads to their approved stages. Stage 0 completion requires a successful clean bootstrap and smoke run on the Mac. Stop for approval before Stage 1. Branch creation, commits and pushes require explicit approval.
