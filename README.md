# QuantForge

QuantForge is a backend-first project for portfolio risk, paper accounting, historical
replay, and evidence-backed financial research. The serial risk engine analyzes aligned local price data. The native simulation library runs correlated GBM and historical block bootstrap in parallel.

## Proposed architecture

The diagram describes the target system. The serial risk CLI and Python reference run locally. The loopback Go API submits durable simulation jobs to PostgreSQL, and a separate worker runs the native engine.

```mermaid
flowchart TD
    subgraph Client["Client"]
        UI["CLI and thin web UI"]
    end
    subgraph Go["Go backend"]
        API["API · ledger and job submission"]
        WORKER["Worker · ingestion, replay and jobs"]
    end
    subgraph Storage["Local storage"]
        DB[("PostgreSQL · journals, snapshots, jobs")]
        FILES[("Versioned artifacts")]
    end
    subgraph Compute["Numerical compute"]
        CPP["C++ risk and simulation"]
    end
    subgraph Research["Research"]
        PY["Python retrieval and evidence checks"]
        LLM["Optional local Ollama"]
    end
    UI -->|HTTP JSON| API
    API -->|SQL transactions| DB
    WORKER -->|SQL claim and renew async jobs| DB
    WORKER -->|Versioned file IPC| CPP
    WORKER -->|Versioned file IPC| PY
    PY -->|Local inference| LLM
    WORKER -->|Publish validated artifacts| FILES
    API -->|Read referenced results| FILES
    style Client fill:#e8f2fc,stroke:#5687b0,color:#16334f
    style Go fill:#daf2eb,stroke:#498f77,color:#173d32
    style Storage fill:#fff0d7,stroke:#b68638,color:#4a330e
    style Compute fill:#e9ecff,stroke:#727eb2,color:#272d59
    style Research fill:#f2e7fb,stroke:#9b74ad,color:#472655
```

## Local quickstart

Use Go 1.27.4, Python 3.14.7, CMake 3.25+, a C++20 compiler, Make, curl,
simdjson 3.6 or newer, and Docker with Compose. Install Eigen 3.4 or newer to enable
the Eigen covariance path. See the [native dependency commands](docs/financial-models.md#build-and-run) and
[native PostgreSQL setup](docs/architecture.md#native-postgresql).

```sh
make doctor
make bootstrap
make check
make test
make demo
make demo-risk
```

Bootstrap prepares the Python environment and fetches the PostgreSQL image.
Subsequent checks use local tools and a cached image. The demo starts a temporary
loopback API and worker, migrates a disposable PostgreSQL database, and retrieves a completed simulation.
No market-data keys or model downloads are needed. See [verification status](docs/progress.md)
for the checks exercised on the current machine. `make demo-risk` writes a synthetic
risk report to `build/risk-report.json` and needs neither a running database nor a model.

## Documentation

- [Portfolio optimization, DCF, and option pricing](docs/advanced-quant.md)
- [Evidence-linked risk scenarios and watchlist](docs/scenarios.md)
- [Local evidence research and thesis revisions](docs/research.md)
- [Historical replay and backtesting](docs/backtesting.md)
- [Portfolio accounting and reconciliation](docs/accounting.md)
- [Point-in-time market data and ingestion](docs/market-data.md)
- [Durable job API and runtime](docs/job-runtime.md)
- [Simulation benchmarks](docs/benchmarks.md)
- [Risk model, contract and native dependencies](docs/financial-models.md)
- [Architecture and local setup](docs/architecture.md)
- [Architecture decisions](docs/adr/)
- [Data sources and rights](docs/data-sources.md)
- [Master implementation plan](docs/plans/master-plan.md)
- [Stage 0 plan](docs/superpowers/plans/stage-0.md)

The proposed system supports educational research and paper portfolios.
