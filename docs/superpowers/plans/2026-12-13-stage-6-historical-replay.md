# Point-in-time historical replay

## Replay checkpoint

- Define bounded named sessions with explicit open/close instants and immutable raw opening prices, closing prices, publications, and corporate actions. A snapshot changes identity when its normalized records change.
- Sort the clock by instant, then data/publication, corporate action, open fill, and close decision, then stable ID. Expose only published observations through cutoff-scoped strategy views. Missing prices never generate synthetic fills.
- Route fills and actions through the existing fixed-point ledger. Use long-only cash, explicit liquidity and execution costs, deterministic sell-then-buy ordering, and run isolation. Demonstrate no lookahead with future observations and filing revisions.
- Test the replay engine before adding strategy selection.

## Strategy and evaluation checkpoint

- Add buy-and-hold, equal-weight, momentum and point-in-time value/quality rules. Wrap reports with reproducible snapshot, configuration and benchmark results.
- Add an offline CLI and golden data. Support chronological train/validation/holdout and walk-forward evaluation with selection frozen before each holdout. Document eligibility, corporate-action assumptions and survivorship.
- Run the existing test suites, the reproducibility demo and the database harness where available. Create two descriptive commits without stage labels or attribution trailers.
