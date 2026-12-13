# 0002 PostgreSQL queue and artifacts

Use PostgreSQL for durable jobs, short claim transactions and fenced publication keyed by attempt. Execution is at least once. Use versioned artifact files and publish the authoritative DB pointer only after validation and atomic file placement. Plan cleanup for files that survive a failed publication.

An external broker adds a consistency boundary between scheduling and storage. An in-memory queue loses work on restart. SQLite would require a different concurrent claim design. Queue implementation begins in Stage 3.
