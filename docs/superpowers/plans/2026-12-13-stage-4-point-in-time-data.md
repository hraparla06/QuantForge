# Point-in-time market data implementation plan

## Storage and CSV checkpoint

- Define canonical instruments and typed revisions for price bars, sessions, ticker assignments, corporate actions, portfolio imports and external facts. Keep exact decimal text, stable IDs, provider provenance, effective dates, publication timestamps, first-observed timestamps and database ingestion time.
- Normalize CSV files into bounded atomic batches. Preserve source bytes by hash and quarantine invalid input. Use explicit raw or adjusted price bases and keep actions separate.
- Add immutable dataset manifests and as-of filters for source-public and system-observed views. Prove amendment and pinned-snapshot behavior using local tests and a gated PostgreSQL suite.

## Provider and delivery checkpoint

- Link SEC company-facts numbers to exact accession acceptance timestamps from recent and bounded historical submissions. Skip data with uncertain publication timestamps. Add an explicit, bounded HTTPS fetcher with quota control, retry handling and permitted-host checks. Add limited RSS metadata and excerpts.
- Insert outbox entries in the same database statement as novel revisions. Claim deliveries with leases and finalize into a deduplicated internal inbox, with no external side effects.
- Verify offline fixtures, transient provider responses, deduplication, lease reclaim and EXPLAIN ANALYZE. Record unavailable real-service checks. Keep both commits descriptive and local.
