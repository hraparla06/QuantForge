# Point-in-time market data

The market CLI accepts authored or permissioned CSV. Instrument IDs are stable
within a dataset. A ticker is a dated assignment. Sessions record the supplied
trading calendar, and currency and calendar stay fixed for a canonical instrument.
CSV values preserve decimal text. Bars distinguish raw, split-adjusted and
total-return bases. The importer stores dividends and split ratios separately.
A consumer should apply corporate actions to raw prices or use an adjusted series
according to its contract. Combining both can double count the action.

Every revision has an effective date, a source publication instant, a first-observed
instant, and database ingestion time. Use RFC 3339 instants with explicit time
zones. Publication and observation times differ from the effective date. An
uncertain publication date alone is insufficient. The public replay mode uses
publication time. Observed mode requires both publication and first-observed
time by the decision cutoff. The database retains the first observation for a
reimported revision and rejects conflicting content for the same provider revision.

A pin writes a sorted revision membership list to the content-addressed store.
Later data corrections leave the existing membership unchanged. An as-of lookup
selects one eligible revision per provider, kind, series and effective date.
For equal publication instants, digest order is only a deterministic tie-breaker.
No provider merge precedence or availability of historical delisted securities is
implied. Synthetic coverage is deliberately small.

## Local commands

```sh
make market
build/quantforge-market inspect-csv testdata/market/initial.csv
build/quantforge-market import-csv testdata/market/initial.csv
build/quantforge-market pin synthetic:abc
build/quantforge-market asof SNAPSHOT_HASH 2024-01-03T12:04:00Z observed
```

Only the inspect command requires no database. The other commands use the same
PostgreSQL and artifact configuration as the job runtime. Apply migration 0003
after the earlier migrations. The CSV header is fixed. A bar uses OHLCV or a
single close. A ticker, session, action, financial fact or holding uses the value
column. The fixture holding is a source record for later accounting and does
not create a ledger entry. Valid raw input and quarantine catalog entries remain
content-addressed for provenance.
