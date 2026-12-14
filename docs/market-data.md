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
zones and no more than six fractional digits. SQL decisions use microsecond precision. Publication and observation times differ from the effective date. An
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
not create a ledger entry. Permitted input bytes are staged by hash before import so validation or database conflicts retain provenance. Parsing failures are cataloged as quarantined.

## SEC filings, issuer feeds, and delivery

SEC ingestion joins a requested taxonomy/tag/unit to the acceptance time of its
accession. The published instant comes from the exact SEC acceptance timestamp.
Company-facts rows lacking an exact match are skipped. No quarter-end or
date-only filing timestamp substitutes for publication. Each requested series is
bounded to 1,000 rows. Additional historical submissions pages are opt-in and
limited to four. Raw pages and facts are retained together as a bounded archive.

```sh
build/quantforge-market import-sec 42 us-gaap Assets USD testdata/market/sec.json
build/quantforge-market import-rss synthetic:abc issuer.example testdata/market/issuer.xml
build/quantforge-market dispatch
```

For live use, `fetch-sec` requires an explicit contact User-Agent. `fetch-rss`
requires a permissioned HTTPS URL and its exact issuer hostname. Requests are
serialized per client, paced at no more than four starts per second, have a
deadline and size cap, and allow at most two transient retries with jitter.
The client does not follow redirects or dial resolved private or loopback
addresses. The cache is local, short-lived and bounded. Run a single provider
client for a local feed; the quota is per process.

RSS defaults to titles and source links. Original feed text is not archived. A metadata envelope records the original feed digest. An edit with the same GUID and unchanged publication timestamp conflicts with the existing immutable revision. Licensed plain-text excerpts require `-rss-excerpts`; HTML excerpts
are omitted. This implementation covers RSS 2.0 and bounded EDGAR submissions
and company-facts JSON. FRED and third-party market adapters remain optional
future integrations.

Import writes each novel revision and its outbox event in the same transaction.
Dispatch claims up to 25 events per invocation. Delivery atomically acknowledges
the fenced lease and writes the internal research inbox, where consumer and event
identity are unique. A process can stop after a claim and leave it for recovery.
Repeated claims follow bounded attempts and a delay after expiry. Dispatch
produces no network notification or simulation job.

`make test-integration` applies the migration twice and exercises reimport,
amendment visibility, pinned membership, lease recovery, and inbox deduplication.
It also emits `EXPLAIN ANALYZE` for the fixture as-of query. Small fixture plans
are a correctness baseline, not a production throughput measurement.
