#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ ${1:-} == --database-outage && ${QF_NATIVE_DB:-0} == 1 ]]; then
    echo 'The outage drill requires a disposable Docker PostgreSQL container.' >&2
    exit 2
fi

# Use a project-scoped temporary container, with no published host port.
if [[ ${QF_NATIVE_DB:-0} != 1 ]]; then
    temp=$(mktemp -d)
    project="qf-smoke-${temp##*.}"
    project=$(printf '%s' "$project" | tr '[:upper:]' '[:lower:]')
    compose=(docker compose -p "$project")
    trap 'status=$?; if [[ ${container_started:-0} == 1 ]]; then docker rm -fv "$project" >/dev/null || status=1; fi; "${compose[@]}" down --volumes >/dev/null || status=1; rmdir "$temp"; exit "$status"' EXIT
    "${compose[@]}" run --detach --no-deps --pull never --name "$project" db >/dev/null
    container_started=1
    export QF_PSQL_CONTAINER="$project"
    psql_cmd=(docker exec -i "$project" sh -c 'PGPASSWORD=$POSTGRES_PASSWORD PGCONNECT_TIMEOUT=3 PGOPTIONS="-c statement_timeout=5000" exec psql -X -h 127.0.0.1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"' sh)
else
    # The caller supplies a disposable, empty local database using standard PG variables.
    export PGCONNECT_TIMEOUT=3
    export PGOPTIONS="-c statement_timeout=5000"
    : "${PGDATABASE:?Set PGDATABASE to an empty, disposable local database}"
    case ${PGHOST:-} in
        ""|localhost|127.0.0.1|::1|/*) ;;
        *) echo 'Native database smoke testing requires a local PostgreSQL host.' >&2; exit 2 ;;
    esac
    if [[ -n ${PGHOSTADDR:-} || -n ${PGSERVICE:-} || ! $PGDATABASE =~ ^[[:alnum:]_][[:alnum:]_-]*$ ]]; then
        echo 'Use a plain database name and set the local server with PGHOST and PGPORT.' >&2
        exit 2
    fi
    psql_cmd=(psql -X)
fi

sql() {
    "${psql_cmd[@]}" -v ON_ERROR_STOP=1 -Atq "$@"
}

for ((attempt=1; attempt<=20; attempt++)); do
    if sql -c 'SELECT 1' >/dev/null 2>&1; then
        break
    fi
    if ((attempt == 20)); then
        echo 'PostgreSQL did not become ready within the smoke test retry limit.' >&2
        exit 1
    fi
    sleep 1
done

[[ $(sql -c "SELECT to_regnamespace('quantforge') IS NULL") == t ]] || {
    echo 'The migration smoke test requires an empty database.' >&2
    exit 1
}
if sql -c 'SELECT version FROM quantforge.schema_migrations' 2>/dev/null; then
    echo 'The baseline query unexpectedly succeeded before migration.' >&2
    exit 1
fi
for run in 1 2; do
    sql < database/migrations/0001_init.sql
    [[ $(sql -c 'SELECT version FROM quantforge.schema_migrations ORDER BY version') == 1 ]]
done
if sql 2>/dev/null <<'SQL'
BEGIN;
INSERT INTO quantforge.schema_migrations (version) VALUES (2);
SELECT 1 / 0;
COMMIT;
SQL
then
    echo 'The invalid transaction unexpectedly succeeded.' >&2
    exit 1
fi
[[ $(sql -c 'SELECT version FROM quantforge.schema_migrations ORDER BY version') == 1 ]]
echo 'PostgreSQL migration, reapplication and rollback passed.'

for run in 1 2; do
    sql < database/migrations/0002_jobs.sql
    [[ $(sql -c 'SELECT string_agg(version::text,chr(44) ORDER BY version) FROM quantforge.schema_migrations') == 1,2 ]]
done

root="$PWD"
(
    cd backend
    QF_TEST_POSTGRES=1 GOTOOLCHAIN=local GOCACHE="$root/build/go-cache" go test ./internal/scheduler -run '^TestPostgresQueue$' -count=1
)
case ${1:-} in
    --demo) bash scripts/demo-job.sh ;;
    --database-outage) bash scripts/demo-job.sh --database-outage "$project"; exit 0 ;;
    --benchmark) bash scripts/demo-job.sh --benchmark; exit 0 ;;
    --worker-crash) bash scripts/demo-job.sh --worker-crash; exit 0 ;;
esac

for run in 1 2; do
    sql < database/migrations/0003_market_data.sql
    [[ $(sql -c 'SELECT string_agg(version::text,chr(44) ORDER BY version) FROM quantforge.schema_migrations') == 1,2,3 ]]
done
if [[ ${1:-} == --benchmark-market ]]; then
    cd backend
    QF_TEST_POSTGRES=1 GOTOOLCHAIN=local GOCACHE="$root/build/go-cache" \
        go test ./internal/marketdata -run '^$' -bench '^BenchmarkMarketPostgres$' -benchtime=5x
    exit 0
fi
(
    cd backend
    QF_TEST_POSTGRES=1 GOTOOLCHAIN=local GOCACHE="$root/build/go-cache" go test ./internal/marketdata -run '^TestMarketPostgres$' -count=1 -v
)

for run in 1 2; do
    sql < database/migrations/0004_ledger.sql
    [[ $(sql -c 'SELECT string_agg(version::text,chr(44) ORDER BY version) FROM quantforge.schema_migrations') == 1,2,3,4 ]]
done
(
    cd backend
    QF_TEST_POSTGRES=1 GOTOOLCHAIN=local GOCACHE="$root/build/go-cache" go test -race ./internal/portfolio -run '^TestLedgerPostgres$' -count=1 -v
)

for run in 1 2; do
    sql < database/migrations/0005_research.sql
    [[ $(sql -c 'SELECT string_agg(version::text,chr(44) ORDER BY version) FROM quantforge.schema_migrations') == 1,2,3,4,5 ]]
done
(
    cd backend
    QF_TEST_POSTGRES=1 GOTOOLCHAIN=local GOCACHE="$root/build/go-cache" go test ./internal/research -run '^TestPostgresResearchFilters$' -count=1
)

for run in 1 2; do
    sql < database/migrations/0006_scenarios.sql
    [[ $(sql -c 'SELECT string_agg(version::text,chr(44) ORDER BY version) FROM quantforge.schema_migrations') == 1,2,3,4,5,6 ]]
done
(
    cd backend
    QF_TEST_ENGINE="$root/build/engine/quantforge-engine" QF_TEST_POSTGRES=1 GOTOOLCHAIN=local GOCACHE="$root/build/go-cache" go test -race ./internal/scenarios -run '^TestScenarioPostgresIntegration$' -count=1
)
