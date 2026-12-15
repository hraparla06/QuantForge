# Stage 13 implementation plan — historical benchmarks

**Status** — Proposed for review. Begin after Stage 12 verification and
review. Use the existing Go replay as the baseline. Preserve its constraints,
CLI, accounting, and default execution. [Master plan](../../plans/master-plan.md)

## 1. Approve sources and pin the corpus

**Files** — Extend `docs/data-sources.md` and add
`docs/benchmarks/historical-corpus.md` and a versioned manifest schema at
`contracts/historical-benchmark-v1.json`. Store private source files and
generated manifests under ignored `build/`. Check in only small permitted
fixtures, rights metadata, and reproducibility instructions.

- Prefer freely accessible sources with verifiable usage rights or
  authorized user-supplied CSV. Record exact source version, covered dates,
  source permissions, whether redistribution is allowed, fetch method, and
  SHA-256. If no source qualifies at the desired scale, report the coverage
  achieved and support the authorized input path.
- Record stable instrument identity and ticker history, calendar, currency,
  adjustment basis, open and close availability, missing observations,
  splits/dividends and revisions. Stamp bars and facts with documented
  availability fields. Treat uncertain availability conservatively.
- Target ten years, 500 unique equity tickers, and roughly 1.26 million
  daily observations. Report actual distinct counts, gaps and universe bias.

**Test first** — Add fixture checks for unsupported rights status, mismatched
digest, duplicate observation identity, unknown opening availability, reverse
chronology and split adjustment. Verify each with a focused test before
writing the adapter and verify that failed validation leaves the pinned
manifest unpublished.

## 2. Assemble replay inputs and establish the Go baseline

**Files** — Inspect `backend/internal/replay/model.go`,
`backend/internal/replay/engine.go`, `backend/internal/strategies/` and
`backend/cmd/backtest/main.go`. Add a benchmark-only adapter in
`scripts/prepare-historical-benchmark.py` and focused tests under
`research/tests/`. Add a Make target such as `benchmark-replay` when the
runner works. Reuse existing replay formats and commands.

- The current replay dataset limits are 64 assets, 1,500 sessions, and
  100,000 observations. Partition deterministically by time and fixed
  universe with documented warm-up, boundaries and fold selection.
  Report corpus totals, per-shard size and separate aggregate throughput.
  A sharded benchmark cannot demonstrate a single 500-ticker portfolio.
- Assert the output counts and snapshot digest, no future observations,
  deterministic decisions/fills and exact Go ledger reconciliation on pinned
  inputs. Include a comparison with the existing golden fixture.
- Time dataset preparation separately from replay. Use fresh processes and
  record machine, binary digest, scenario, warm-up policy, repeat count,
  runtime, observed throughput and peak RSS. Report replay throughput with
  units and the counted input events.

## 3. Ingest SEC filings and measure evaluated claims

**Files** — Inspect `backend/internal/ingestion/sec.go`,
`backend/cmd/market/`, `research/intelligence/evaluation.py` and
`contracts/research-v1.json`. Add a benchmark-only accession manifest,
evaluation fixture and runner under `research/` as needed. Reuse the existing
SEC adapter and local provider boundary.

- Target 10,000 unique ingested filings where permitted and practical.
  Document actual counts for discovered, fetched, accepted and rejected
  accessions. Maintain a separate digest-linked ledger of completed Ollama
  analyses. A filing discovered, fetched, or indexed does not count as
  analyzed. Respect source access policies and existing provider budgets.
- Build a separately reviewed, independently labeled 200-claim corpus
  spanning supported, unsupported, contradictory, and temporally ineligible
  claims. Pin citations and availability cutoffs before freezing evaluation.
  Use separate tuning/evaluation sets. Report lexical and genuine model
  precision, recall, citation validity, abstention and elapsed time.

**Test first** — Duplicate accessions cannot inflate counts. Lexical fallback
cannot inflate the Ollama count. A future citation must not count as supported.

## 4. Extend native and NumPy benchmark workloads

**Files** — Reuse `engine/benchmarks/simulation_benchmark.cpp`,
`engine/benchmarks/benchmark.py` and `make benchmark`. Extend arguments or
report metadata only where existing support is insufficient. Preserve the
existing 100k-path service CLI cap. The native library permits up to 1 million
paths subject to other work bounds.

- Run a bounded one-million-path native configuration and record seed, assets,
  time steps, workers, runtime, throughput, peak RSS and finite summaries.
- Add larger shared C++/NumPy workloads where both fit the local memory budget.
  Record equivalent model parameters, precision, BLAS thread limits, seed
  and RNG policy, medians, distributions, and resource failures. Report
  native-only large runs independently of cross-language speedup claims.

**Test first** — Reject unsafe dimensions and incomplete or invalid output
in the benchmark harness. Run a small shared fixture before starting scale
runs, then pin raw successful output under a new benchmark evidence path.

## Review gate

A fresh checkout can rerun a small permitted or synthetic fixture without
a paid service. Publish actual coverage, measured baselines, methodology,
rights limitations and open gaps. Keep historical and synthetic results in
separate rows and report filings ingested separately from those analyzed.
Review correctness and resource bounds before preparing two descriptive
commits, subject to explicit authorization. Do not start native migration
until this benchmark stage is reviewed.
