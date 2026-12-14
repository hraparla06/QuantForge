# USD portfolio accounting

The ledger records signed debit-positive USD cents. Each entry balances to zero.
Cash and equity cost basis are asset accounts, and fees are expenses.
Contributions, realized gain and dividend income normally carry credit balances.
A realized loss carries a debit balance.

Quantity is integer share-millionths. Price is integer cents per whole share.
Amounts, balances, basis and quantities are bounded by 10^15 in their respective
units. Trade gross and distributed basis use exact intermediate integers and
round half to even at the cent boundary. Selling the entire position releases
all remaining basis, including any accumulated rounding residual.

| Event | Accounting treatment |
| --- | --- |
| Deposit | Increases cash and credits contributions |
| Opening holding | Adds an instrument and explicitly supplied historical basis, credited to contributions. Use one opening entry per initial instrument |
| Buy | Adds gross trade value to equity basis and debits fees separately |
| Sell | Releases proportional weighted-average basis, records gross realized gain or loss and expenses the fee separately |
| Fee | Pays an expense from available cash |
| Dividend | Books explicit cash received for the identified instrument |
| Split | Multiplies quantity by a whole-number ratio and preserves aggregate basis. Rejects a fractional-millionth result |
| Reversal | Appends the exact inverse of the immediately preceding non-reversal entry. Corrected events use new external IDs |

Cash cannot become negative and a sale cannot exceed the recorded position.
Book basis excludes fees under this paper-ledger convention. Market valuation,
tax lots, dividend entitlement calculations, settlement timing, and cash in
lieu are separate concerns. Opening value is a user-supplied basis, including
an explicit zero-basis assumption when appropriate. Import CSV holdings only after
translating quantities and supplying the corresponding initial basis.

Reconciliation replays original events, validates their stored postings,
independently totals posted entries, and compares balances and positions.
A discrepancy is reported without changing the journal or projection.

## Local usage and durability

`make demo-ledger` applies and reconciles the synthetic fixture without
PostgreSQL. It reports USD 75.15 cash and USD 47.00 aggregate equity cost
basis after nine events. The fixture includes an opening holding transferred
with its historical basis.

For persistence, apply migration 0004 after the preceding migrations. Build the
CLI with `make ledger` and use the same PostgreSQL environment as the runtime:

```sh
build/quantforge-ledger post portfolio demo event.json
build/quantforge-ledger verify portfolio demo
```

The event format is documented in [the ledger contract](../contracts/ledger-v1.json).
For a simulated portfolio, use scope `run` and the run ID as the book name. These
books use a separate namespace and do not alter imported portfolio holdings.
The version limit of 10,000 events per book bounds by-book reconstruction.

The store reads the projection version and retries if a concurrent writer wins.
The version update and journal insertion are a single database statement. PostgreSQL
enforces journal key uniqueness and balanced integer-cent postings. Triggers reject
journal update, deletion and truncation. An identical external ID and event returns
the original record; a different payload conflicts. A timeout during submission
can be retried with the same external ID to recover the result.

`make test-integration` includes a disposable PostgreSQL test for duplicate
submissions, competing purchases, rollback after rejected postings, immutable
journal rows, isolated run books, and projection tamper detection.
