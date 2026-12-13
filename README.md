# QuantForge

QuantForge is a backend-first project for portfolio risk, paper accounting, historical
replay, and evidence-backed financial research. The initial development setup provides build and smoke checks.

## Proposed architecture

The diagram describes the target system. The initial implementation provides a Go liveness route, a C++ engine version command, a Python reference package and a baseline database migration.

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
and Docker with Compose. [Native PostgreSQL setup](docs/architecture.md#native-postgresql)
is available for local development.

```sh
make doctor
make bootstrap
make check
make test
make demo
```

Bootstrap prepares the Python environment and fetches the PostgreSQL image.
Subsequent checks use local tools and a cached image. The demo starts a temporary
loopback API and runs the migration against a disposable PostgreSQL database.
No market-data keys or model downloads are needed. See [verification status](docs/progress.md)
for the checks exercised on the current machine.

## Documentation

- [Architecture and local setup](docs/architecture.md)
- [Architecture decisions](docs/adr/)
- [Data sources and rights](docs/data-sources.md)
- [Master implementation plan](docs/plans/master-plan.md)
- [Stage 0 plan](docs/superpowers/plans/stage-0.md)

The proposed system supports educational research and paper portfolios.
