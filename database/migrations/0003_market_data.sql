BEGIN;

CREATE TABLE IF NOT EXISTS quantforge.instruments (
    id text PRIMARY KEY,
    currency text NOT NULL,
    calendar text NOT NULL
);

CREATE TABLE IF NOT EXISTS quantforge.market_revisions (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{64}$'),
    instrument text NOT NULL REFERENCES quantforge.instruments (id),
    provider text NOT NULL,
    provider_revision text NOT NULL,
    kind text NOT NULL,
    series text NOT NULL,
    effective date NOT NULL,
    published timestamptz NOT NULL,
    known timestamptz NOT NULL CHECK (known >= published),
    ingested timestamptz NOT NULL DEFAULT clock_timestamp(),
    raw_hash text NOT NULL CHECK (raw_hash ~ '^[0-9a-f]{64}$'),
    document jsonb NOT NULL,
    UNIQUE (instrument, provider, kind, series, effective, provider_revision)
);

CREATE INDEX IF NOT EXISTS market_revisions_asof
    ON quantforge.market_revisions (instrument, provider, kind, series, effective, published DESC, id DESC)
    INCLUDE (known);

CREATE TABLE IF NOT EXISTS quantforge.market_outbox (
    event_id text PRIMARY KEY REFERENCES quantforge.market_revisions (id),
    attempt integer NOT NULL DEFAULT 0 CHECK (attempt BETWEEN 0 AND 5),
    lease_until timestamptz,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','leased','delivered','failed')),
    CHECK ((status = 'leased') = (lease_until IS NOT NULL))
);

CREATE TABLE IF NOT EXISTS quantforge.market_inbox (
    consumer text NOT NULL,
    event_id text NOT NULL REFERENCES quantforge.market_revisions (id),
    received_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (consumer,event_id)
);

CREATE TABLE IF NOT EXISTS quantforge.market_imports (
    raw_hash text NOT NULL CHECK (raw_hash ~ '^[0-9a-f]{64}$'),
    outcome text NOT NULL CHECK (outcome IN ('staged','accepted','quarantined')),
    ingested timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (raw_hash,outcome)
);

CREATE TABLE IF NOT EXISTS quantforge.market_snapshots (
    manifest_hash text PRIMARY KEY CHECK (manifest_hash ~ '^[0-9a-f]{64}$'),
    revised_count integer NOT NULL CHECK (revised_count >= 0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

INSERT INTO quantforge.schema_migrations (version) VALUES (3)
ON CONFLICT (version) DO NOTHING;
COMMIT;
