BEGIN;

CREATE SCHEMA IF NOT EXISTS quantforge;
CREATE TABLE IF NOT EXISTS quantforge.schema_migrations (
    version integer PRIMARY KEY CHECK (version > 0)
);

INSERT INTO quantforge.schema_migrations (version)
VALUES (1)
ON CONFLICT (version) DO NOTHING;

COMMIT;
