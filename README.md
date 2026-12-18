# QuantForge

QuantForge is a local quantitative finance engine with AI-assisted filing research for evaluating paper portfolios. Use it to measure downside risk, replay a strategy using the data available at each decision, and test how a portfolio responds to a stress scenario drawn from company filings. The browser dashboard brings the resulting risk, backtest, research, and stress reports together. You can opt into watchlist alerts in the research inbox and connect an external SMS integration to receive them on your phone.

The **C++20 engine** runs parallel simulations and option pricing. **Go and PostgreSQL** handle durable jobs, point-in-time market data, and double-entry accounting. **Python** verifies filing evidence and supports portfolio allocation and valuation.

[Quick start](#quick-start) · [Workflows](#workflows) · [AI-assisted research](#ai-assisted-research) · [Engineering](#engineering) · [Architecture](#system-architecture) · [Tests and benchmarks](#tests-and-benchmarks)

## Quick start

Install Go 1.27.4, Python 3.14.7, CMake 3.25+, a C++20 compiler, Make, curl, and simdjson 3.6+. See the [native build guide](docs/financial-models.md#build-and-run).

```sh
bash scripts/bootstrap.sh --no-db
make dashboard
```

Open [localhost:8080](http://127.0.0.1:8080) to browse portfolio, backtest, research, and stress reports generated from synthetic data. After dependency setup, this demo runs offline without PostgreSQL, API keys, or model downloads.

For live job submission and cancellation, use Docker Compose or [native PostgreSQL](docs/architecture.md#native-postgresql) and run the [Go worker](docs/job-runtime.md).

## Workflows

| To explore | Run | What to look for |
| --- | --- | --- |
| Portfolio risk | `make demo-risk` | Historical VaR and expected shortfall, correlated Monte Carlo, and block bootstrap |
| Paper accounting | `make demo-ledger` | Double-entry postings, exact USD cents, cost basis, and reconciliation |
| Historical replay | `make demo-backtest` | Point-in-time inputs, opening fills, transaction costs, and walk-forward evaluation |
| Filing research | `make demo-research` | Optional local AI extraction, verified citations, and a versioned thesis |
| Stress testing | `make demo-scenario` | An analyst-confirmed stress compared against a baseline with the same seed |
| Quantitative models | `make demo-quant` | Sector-constrained allocation, DCF sensitivity, and European option pricing |

Build the CLI with `make qfctl` for imports, job control, backtests, research, and replay.

## AI-assisted research

QuantForge retrieves filing evidence available as of the research date. An optional local language model running through Ollama proposes facts and citations. The Python research pipeline checks the cited text, values, units, and dates before adding a fact to a versioned thesis. It can abstain when evidence is missing or conflicting, and it falls back to lexical extraction if local inference is unavailable or its response is invalid.

An analyst can use the thesis to confirm a bounded stress scenario. The C++20 engine then runs the baseline and stressed portfolio simulations with the same seed and reports how value at risk and expected shortfall change. Run `make demo-research` and `make demo-scenario` to see the workflow with offline fixtures. See the [research guide](docs/research.md#optional-ollama) to enable local inference.

## Watchlist alerts

Subscribe to issuers to receive new company news and financial facts in QuantForge’s local research inbox. Review an event to decide whether it warrants a thesis update or a portfolio stress test. Sending watchlist alerts to your phone by SMS would require a separate notification integration. See the [watchlist setup guide](docs/scenarios.md#opt-in-market-watchlist).

## Engineering

| Design | What it protects |
| --- | --- |
| Bounded C++20 simulation with deterministic random streams | Repeatable risk runs and configurable CPU use |
| PostgreSQL job leases and fenced result publication | A replacement worker can reclaim an expired job. A stale worker cannot publish a result after losing its lease. |
| Double-entry ledger with integer-cent accounting | Exact cash postings, traceable cost basis, and reconciliation |
| Availability-aware replay and verified filing citations | Strategies see observations available at decision time. Stress reports link back to the evidence used. |

## System architecture

Go handles the API, jobs, accounting, and replay. PostgreSQL stores transactional state. The C++20 engine runs risk and pricing calculations. Python handles evidence verification, allocation, and DCF, with optional local inference through Ollama. Go serves the dashboard.

### Entry points, computation, and storage

```mermaid
flowchart TD
    User["Researcher"] --> UI["Browser dashboard<br/>frontend/"]
    User --> CLI["qfctl and local commands<br/>backend/cmd/"]
    UI -->|"Loopback HTTP · same origin"| API["Go API · validation, job status, cancellation<br/>backend/internal/api"]
    CLI -->|"HTTP · submit, status, replay"| API
    CLI -->|"Local commands"| Domain["Go domain modules<br/>ingestion, ledger, replay, research"]
    API -->|"Serve generated JSON"| Demo["Offline reports · build/"]
    API -->|"SQL · submit, cancel, inspect"| DB[("PostgreSQL<br/>jobs, revisions, journal, research inbox")]
    Domain -->|"SQL · persist and query"| DB
    DB -->|"Lease, heartbeat, attempt fence"| Worker["Go compute worker<br/>backend/internal/compute"]
    Worker -->|"Bounded subprocess · request JSON"| Native["C++20 engine<br/>risk, simulation, option pricing"]
    Domain -->|"Bounded subprocess · research JSON"| Python["Python evidence worker<br/>retrieval, verification, thesis"]
    Python -.->|"Optional localhost inference"| Model["Ollama · digest-pinned model"]
    CLI -->|"Offline allocation and DCF"| Quant["Python quantitative tools"]
    Worker -->|"Publish validated output"| Files[("SHA-256 artifact directories<br/>inputs, manifests, results")]
    Domain -->|"Store snapshots and research reports"| Files
    API -->|"Read and verify result hash"| Files
    Native -->|"Generated fixture results"| Demo
    Domain -->|"Generated fixture results"| Demo
    classDef client fill:#e8f2fc,stroke:#5687b0,color:#16334f
    classDef service fill:#daf2eb,stroke:#498f77,color:#173d32
    classDef data fill:#fff0d7,stroke:#b68638,color:#4a330e
    classDef compute fill:#e9ecff,stroke:#727eb2,color:#272d59
    class User,UI,CLI client
    class API,Domain,Worker service
    class Demo,DB,Files data
    class Native,Python,Model,Quant compute
```

### Market evidence to paired stress report

```mermaid
flowchart TD
    Source["Permitted CSV, SEC, RSS, or synthetic fixture"] --> Import["Normalize revisions<br/>effective, published, and first-known timestamps"]
    Import -->|"Atomic revision and event"| Outbox["PostgreSQL outbox<br/>leased claims and fenced delivery"]
    Outbox --> Inbox["Deduplicated research inbox<br/>opt-in local watchlist"]
    Inbox -->|"Explicit analysis"| Verify["Point-in-time retrieval<br/>verify citation spans and units"]
    Verify -->|"Verified facts"| Thesis["Versioned thesis and evidence hashes"]
    Verify -->|"Missing or conflicting evidence"| Abstain["Abstain"]
    Thesis --> Confirm["Analyst confirms bounded drift stress"]
    Confirm --> Pair["Atomic baseline and stress submission<br/>same covariance, seed, horizon, and engine digest"]
    Pair --> Native["Native Monte Carlo"]
    Native --> Report["Immutable paired report<br/>delta VaR, delta ES, exposures, and limitations"]
```

### Durable compute and recovery

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Go API
    participant P as PostgreSQL
    participant W as Go worker
    participant A as Artifact store
    C->>G: Submit JSON and idempotency key
    G->>A: Persist input by hash
    G->>P: Insert or recover job
    G-->>C: Return job and run IDs
    W->>P: Claim job with lease and attempt token
    W->>A: Verify and load input
    Note over W: Run bounded C++ subprocess
    W->>P: Renew active lease
    W->>A: Persist and validate result
    W->>P: Publish result hash if attempt is current
    alt Lease lost before publication
        Note over P,W: Reject stale attempt and allow reclaim
    else Publication accepted
        C->>G: Read run
        G->>A: Verify referenced artifact
        G-->>C: Return report
    end
```

## Tests and benchmarks

On an Apple M4, a four-worker C++ Monte Carlo run simulated **10,000 paths across 10 assets and 30 steps in 18.2 ms median**, a **3.74× speedup over serial C++**. A separate earlier run on the same workload size measured **1.67× over NumPy**. [Benchmark results and methodology](docs/benchmarks.md)

| Command | What it checks |
| --- | --- |
| `make check test` | Lint and the Go, C++, and Python suites |
| `make bootstrap && make demo` | PostgreSQL setup, loopback API, and durable worker |
| `make test-integration` | Disposable PostgreSQL integration harness |
| `make benchmark-quant` | Advanced quant fixture benchmarks |

QuantForge is for research and paper portfolios. The baseline assumes long-only USD cash holdings and daily US-equity data. Historical coverage can introduce survivorship bias. Review [data-source permissions](docs/data-sources.md) before importing external data.

## Documentation

| Area | Details |
| --- | --- |
| System design | [Architecture](docs/architecture.md) · [Design decisions](docs/adr/) |
| Runtime | [Job API, leases, artifacts, and recovery](docs/job-runtime.md) |
| Data and accounting | [Point-in-time ingestion](docs/market-data.md) · [Ledger and reconciliation](docs/accounting.md) · [Historical replay](docs/backtesting.md) |
| Research and risk | [Evidence and thesis](docs/research.md) · [Scenarios and watchlist](docs/scenarios.md) · [Risk models](docs/financial-models.md) |
| Advanced quant | [Allocation, valuation, and options](docs/advanced-quant.md) |
