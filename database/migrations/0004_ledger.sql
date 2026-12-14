BEGIN;

CREATE TABLE IF NOT EXISTS quantforge.ledger_books (
    scope text NOT NULL CHECK (scope IN ('portfolio','run')),
    book text NOT NULL CHECK (book ~ '^[A-Za-z0-9][A-Za-z0-9:._/-]{0,127}$'),
    version bigint NOT NULL DEFAULT 0 CHECK (version BETWEEN 0 AND 10000),
    state jsonb NOT NULL DEFAULT '{"accounts":{},"positions":{}}',
    PRIMARY KEY (scope,book),
    CHECK (jsonb_typeof(state->'accounts') IS NOT DISTINCT FROM 'object'),
    CHECK (jsonb_typeof(state->'positions') IS NOT DISTINCT FROM 'object'),
    CHECK (COALESCE((state->'accounts'->>'cash')::numeric,0) BETWEEN 0 AND 1000000000000000)
);

CREATE OR REPLACE FUNCTION quantforge.ledger_valid_postings(postings jsonb)
RETURNS boolean LANGUAGE plpgsql IMMUTABLE STRICT AS $$
DECLARE
    posting jsonb;
    cents numeric;
    amount numeric := 0;
    accounts text[] := ARRAY[]::text[];
    account text;
BEGIN
    IF jsonb_typeof(postings) <> 'array' OR jsonb_array_length(postings) > 6 THEN
        RETURN false;
    END IF;
    FOR posting IN SELECT value FROM jsonb_array_elements(postings) LOOP
        account := posting->>'account';
        IF account IS NULL OR account NOT IN ('cash','equity_cost_basis','contributions','fees','realized_gain_loss','dividend_income')
            OR account = ANY(accounts)
            OR jsonb_typeof(posting->'cents') IS DISTINCT FROM 'number'
            OR posting->>'cents' !~ '^-?[0-9]+$' THEN
            RETURN false;
        END IF;
        cents := (posting->>'cents')::numeric;
        IF cents = 0 OR abs(cents) > 1000000000000000 THEN
            RETURN false;
        END IF;
        accounts := array_append(accounts,account);
        amount := amount + cents;
    END LOOP;
    RETURN amount = 0;
END;
$$;

CREATE TABLE IF NOT EXISTS quantforge.ledger_journal (
    scope text NOT NULL,
    book text NOT NULL,
    sequence bigint NOT NULL CHECK (sequence BETWEEN 1 AND 10000),
    external_id text NOT NULL CHECK (external_id ~ '^[A-Za-z0-9][A-Za-z0-9:._/-]{0,127}$'),
    entry jsonb NOT NULL,
    posted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (scope,book,sequence),
    UNIQUE (scope,book,external_id),
    FOREIGN KEY (scope,book) REFERENCES quantforge.ledger_books (scope,book),
    CHECK (entry->'event'->>'id' IS NOT DISTINCT FROM external_id),
    CHECK (COALESCE(quantforge.ledger_valid_postings(entry->'postings'),false))
);

CREATE OR REPLACE FUNCTION quantforge.ledger_immutable()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'posted ledger entries are immutable';
END;
$$;

DROP TRIGGER IF EXISTS ledger_no_change ON quantforge.ledger_journal;
CREATE TRIGGER ledger_no_change BEFORE UPDATE OR DELETE ON quantforge.ledger_journal
    FOR EACH ROW EXECUTE FUNCTION quantforge.ledger_immutable();
DROP TRIGGER IF EXISTS ledger_no_truncate ON quantforge.ledger_journal;
CREATE TRIGGER ledger_no_truncate BEFORE TRUNCATE ON quantforge.ledger_journal
    FOR EACH STATEMENT EXECUTE FUNCTION quantforge.ledger_immutable();

INSERT INTO quantforge.schema_migrations (version) VALUES (4)
ON CONFLICT (version) DO NOTHING;

COMMIT;
