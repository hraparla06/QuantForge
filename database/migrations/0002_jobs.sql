BEGIN;

CREATE TABLE IF NOT EXISTS quantforge.jobs (
    id uuid PRIMARY KEY,
    run_id uuid NOT NULL UNIQUE,
    scope text NOT NULL,
    idempotency_key text NOT NULL,
    input_hash text NOT NULL CHECK (input_hash ~ '^[0-9a-f]{64}$'),
    result_hash text CHECK (result_hash ~ '^[0-9a-f]{64}$'),
    status text NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
    attempt integer NOT NULL DEFAULT 0 CHECK (attempt BETWEEN 0 AND 3),
    lease_until timestamptz,
    available_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    failure text,
    engine_id text,
    UNIQUE (scope, idempotency_key),
    CHECK ((status = 'running') = (lease_until IS NOT NULL)),
    CHECK ((status = 'succeeded') = (result_hash IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS quantforge_jobs_claim ON quantforge.jobs (available_at, created_at, id)
    WHERE status IN ('queued', 'running');

INSERT INTO quantforge.schema_migrations (version) VALUES (2)
ON CONFLICT (version) DO NOTHING;

COMMIT;
