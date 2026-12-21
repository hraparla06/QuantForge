# QuantForge

QuantForge is a local-first financial research and paper trading platform for stocks and crypto. It streams public crypto market data, simulates spot orders, monitors on-chain wallet activity, and measures risk across mixed portfolios. Its AI research assistant connects company filings, market updates, and supported on-chain activity to the stocks and crypto you follow. It helps you see what changed, why it matters to your portfolio, and what to stress-test next. The browser dashboard brings together market activity, portfolio reports, backtests, and opt-in watchlist alerts, with phone delivery through a configured SMS provider.

The **C++20 engine** runs deterministic simulations, order matching, and pricing. It uses a vectorized CPU backend by default and supports optional AMD HIP/ROCm acceleration for correlated Monte Carlo risk simulations. **Go and PostgreSQL** handle ingestion, chain indexing, durable jobs, and exact multi-asset accounting. **Python** handles evidence verification, portfolio analytics, and local AI research.

### Product walkthrough

[![Play the QuantForge product walkthrough](docs/videos/quantforge-walkthrough-poster.png)](https://cdn.jsdelivr.net/gh/hraparla06/QuantForge@d31b2f99e75fc2587617492c42944426c87e297f/docs/videos/quantforge-product-walkthrough.mp4)

[▶ Play the product walkthrough (0:46)](https://cdn.jsdelivr.net/gh/hraparla06/QuantForge@d31b2f99e75fc2587617492c42944426c87e297f/docs/videos/quantforge-product-walkthrough.mp4)

![Market workstation interface preview](docs/images/quantforge-terminal-markets.png)

*Interface concept previews use illustrative data.*

[View all seven interface previews](docs/images/README.md)

[Quick start](#quick-start) · [Workflows](#workflows) · [AI-assisted research](#ai-assisted-research) · [Engineering](#engineering) · [Architecture](#system-architecture)

## Quick start

Install Go 1.27.4, Python 3.14.7, CMake 3.25+, a C++20 compiler, Make, curl, and simdjson 3.6+. See the [native build guide](docs/financial-models.md#build-and-run).

```sh
bash scripts/bootstrap.sh --no-db
make dashboard
```

Open [localhost:8080](http://127.0.0.1:8080) to browse portfolio, backtest, research, and stress reports generated from synthetic data. After dependency setup, this demo runs offline without PostgreSQL, API keys, or model downloads.

The offline quick start uses the CPU. The optional HIP backend runs on compatible AMD GPUs on Linux with ROCm.

For live job submission and cancellation, use Docker Compose or [native PostgreSQL](docs/architecture.md#native-postgresql) and run the [Go worker](docs/job-runtime.md).

## Workflows

| To explore | Run | What to look for |
| --- | --- | --- |
| Portfolio risk | `make demo-risk` | Historical VaR and expected shortfall, correlated Monte Carlo, and block bootstrap. Eligible Monte Carlo jobs can run on an AMD GPU. |
| Paper accounting | `make demo-ledger` | Double-entry postings, exact USD cents, cost basis, and reconciliation |
| Historical replay | `make demo-backtest` | Point-in-time inputs, opening fills, transaction costs, and walk-forward evaluation |
| Filing research | `make demo-research` | Optional local AI extraction, verified citations, and a versioned thesis |
| Stress testing | `make demo-scenario` | An analyst-confirmed stress compared against a baseline with the same seed |
| Quantitative models | `make demo-quant` | Sector-constrained allocation, DCF sensitivity, and European option pricing |
| Crypto market data | Crypto workspace | Public spot prices, trades, and order books. Reconnect and snapshot recovery keep stale books out of execution. |
| Paper exchange | Simulated orders | Price-time priority, partial fills, cancellations, fees, and balance reconciliation. |
| Wallet monitoring | Watch-only wallet activity | Native balances, supported token transfers, Bitcoin UTXOs, confirmations, and finality updates. |
| Mixed portfolios | Portfolio and research reports | Equity and crypto exposures, historical replay, and paired stress tests with explicit valuation timestamps. |

Build the CLI with `make qfctl` for imports, job control, backtests, research, and replay.

![Quantitative risk lab interface preview](docs/images/quantforge-terminal-risk.png)

## AI-assisted research

When a company cuts its outlook or a watched wallet makes a significant transfer, the AI research assistant summarizes what changed, cites the source, and shows which holdings or thesis assumptions it could affect. QuantForge checks the cited text, values, units, and dates and can abstain if the evidence is missing or conflicting. On-chain findings include the network and observation time or block reference so you can distinguish provisional activity from confirmed events.

Review a proposed stress scenario and approve it before QuantForge runs it. The C++20 engine compares baseline and stressed portfolios using the same seed and reports changes in value at risk and expected shortfall. The research notebook keeps the evidence, assumptions, and results together.

Try the filing-to-stress workflow offline with `make demo-research` and `make demo-scenario`. Local inference through Ollama is optional. QuantForge falls back to rule-based extraction if local inference is unavailable or returns an invalid response. See the [research guide](docs/research.md#optional-ollama) for setup.

[View the AI research interface preview](docs/images/README.md#ai-research)

## Watchlist alerts

Follow issuers, crypto markets, and wallet addresses to receive alerts for company updates, price moves, supported transfers, and confirmation or finality changes. The research inbox is the default. To get texts on your phone, configure an external SMS provider, verify your number, and opt in to SMS delivery. You can set quiet hours and turn delivery off. If a chain reorganization invalidates an alert, QuantForge records a correction.

## Engineering

![Compute infrastructure interface preview](docs/images/quantforge-terminal-compute.png)

QuantForge defaults to CPU execution and uses bounded GPU batches when HIP is selected for eligible simulations. CPU and HIP use the same model inputs and are checked against numerical tolerances. Results record the backend, precision, and seed. ROCm profiling separates kernel execution and memory transfers from end-to-end job time.

| Design | What it protects |
| --- | --- |
| Bounded C++20 simulation with deterministic random streams | Repeatable risk runs and configurable CPU use |
| PostgreSQL job leases and fenced result publication | A replacement worker can reclaim an expired job. A stale worker cannot publish a result after losing its lease. |
| Double-entry ledger with integer-cent accounting | Exact cash postings, traceable cost basis, and reconciliation |
| Availability-aware replay and verified filing citations | Strategies see observations available at decision time. Stress reports link back to the evidence used. |

## System architecture

Go ingests equity data, public spot exchange feeds, and read-only blockchain data. PostgreSQL stores point-in-time market revisions, chain checkpoints, watchlists, job state, and journal entries. The C++20 engine matches simulated orders and calculates risk. Python verifies research evidence and produces reports for the browser dashboard.

Wallet monitoring covers native balances and supported ERC-20 activity on Ethereum, watched scripts and UTXOs on Bitcoin, and accounts and SPL tokens on Solana. Polygon PoS, Arbitrum One, and Base use the same EVM interfaces with network-specific finality rules. Wallet tracking uses public addresses and read-only RPC. All orders and fills are simulated.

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
    Market["Public spot exchange feeds"] -->|WebSocket| Domain
    Chains["Blockchain providers"] -->|"Read-only RPC"| Domain
    Domain -->|"Opt-in delivery"| SMS["External SMS provider"]
    Domain -->|"Simulated orders"| Native
    DB -->|"Lease, heartbeat, attempt fence"| Worker["Go compute worker<br/>backend/internal/compute"]
    Worker -->|"Bounded subprocess · request JSON"| Native["C++20 engine<br/>risk, simulation, option pricing<br/>CPU SIMD and optional AMD HIP"]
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

## Documentation

| Area | Details |
| --- | --- |
| System design | [Architecture](docs/architecture.md) · [Design decisions](docs/adr/) |
| Runtime | [Job API, leases, artifacts, and recovery](docs/job-runtime.md) |
| Data and accounting | [Point-in-time ingestion](docs/market-data.md) · [Ledger and reconciliation](docs/accounting.md) · [Historical replay](docs/backtesting.md) |
| Research and risk | [Evidence and thesis](docs/research.md) · [Scenarios and watchlist](docs/scenarios.md) · [Risk models](docs/financial-models.md) |
| Advanced quant | [Allocation, valuation, and options](docs/advanced-quant.md) |

QuantForge is for research and paper portfolios. Historical data coverage can introduce survivorship bias. Review [data-source permissions](docs/data-sources.md) before importing external data.
