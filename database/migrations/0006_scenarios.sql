BEGIN;

CREATE TABLE IF NOT EXISTS quantforge.scenario_pairs (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{64}$'),
    plan_hash text NOT NULL CHECK (plan_hash ~ '^[0-9a-f]{64}$'),
    baseline_job uuid NOT NULL UNIQUE REFERENCES quantforge.jobs(id),
    scenario_job uuid NOT NULL UNIQUE REFERENCES quantforge.jobs(id),
    report_hash text CHECK (report_hash ~ '^[0-9a-f]{64}$'),
    CHECK (baseline_job <> scenario_job)
);

CREATE TABLE IF NOT EXISTS quantforge.local_watchlist (
    instrument text PRIMARY KEY,
    enabled boolean NOT NULL,
    enabled_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE TABLE IF NOT EXISTS quantforge.market_research_analyses (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{64}$'),
    event_id text NOT NULL REFERENCES quantforge.market_revisions(id),
    receipt jsonb NOT NULL
);

INSERT INTO quantforge.schema_migrations (version) VALUES (6)
ON CONFLICT (version) DO NOTHING;
COMMIT;
