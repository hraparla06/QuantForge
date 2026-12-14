# Double-entry accounting implementation plan

## Accounting checkpoint

- Add pure Go journal construction and independent replay tests. Use checked signed USD cents and unsigned-in-domain share millionths. Multiply and divide with exact integer intermediates, round half to even, and give the final sale all remaining basis.
- Model deposits, opening holdings, buys, sells, fees, dividends, splits and compensating reversals. Keep weighted-average book basis independent of market value. Reverse only the immediately preceding posting so later trades never silently inherit rewritten acquisition history.
- Verify account conservation, cost basis, overspending, fractional splits, reversal effects, and deterministic generated sequences.

## Persistence and reconciliation checkpoint

- Store immutable journal rows and versioned portfolio projections. Add PostgreSQL checks and an optimistic compare-and-swap transaction so the append and projection update succeed together. Uniqueness scopes external events to the portfolio or simulation run.
- Rebuild a portfolio from ordered events, compare expected postings to the immutable postings and separately compare the final projection. Report discrepancy without repair.
- Add an offline fixture CLI and PostgreSQL integration tests for idempotency, concurrent overspending, transaction rollback, immutable rows and tampered projections. Record blocked external checks.
- Prepare two descriptive commits. Omit stage labels, numbers and attribution trailers from commit messages.
