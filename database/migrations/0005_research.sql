BEGIN;

CREATE TABLE IF NOT EXISTS quantforge.research_documents (
    snapshot text NOT NULL CHECK (snapshot ~ '^[0-9a-f]{64}$'),
    id text NOT NULL,
    instrument text NOT NULL,
    known_at timestamptz NOT NULL,
    published_at timestamptz NOT NULL,
    document jsonb NOT NULL,
    search tsvector GENERATED ALWAYS AS (to_tsvector('simple'::regconfig,document->>'text')) STORED,
    PRIMARY KEY (snapshot,id),
    CHECK (known_at >= published_at)
);

CREATE INDEX IF NOT EXISTS research_documents_fts
    ON quantforge.research_documents USING gin(search);

CREATE INDEX IF NOT EXISTS research_documents_asof
    ON quantforge.research_documents(snapshot,instrument,known_at);

INSERT INTO quantforge.schema_migrations (version) VALUES (5)
ON CONFLICT (version) DO NOTHING;
COMMIT;
