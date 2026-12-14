#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
case ${1:-} in
    ""|--worker-crash|--benchmark) ;;
    --database-outage)
        if [[ ! ${2:-} =~ ^qf-smoke-[a-z0-9]+$ || ${QF_PSQL_CONTAINER:-} != "$2" ]]; then
            echo 'Run the database outage drill through scripts/test-db.sh.' >&2
            exit 2
        fi
        ;;
    *) echo 'Usage: scripts/demo-job.sh [--worker-crash|--benchmark|--database-outage CONTAINER]' >&2; exit 2 ;;
esac
scratch=$(mktemp -d)
api_pid=
worker_pid=
cleanup() {
    for pid in "$api_pid" "$worker_pid"; do
        if [[ -n $pid ]]; then
            kill "$pid" 2>/dev/null || true
            wait "$pid" 2>/dev/null || true
        fi
    done
    rm -rf -- "$scratch"
}
trap cleanup EXIT

build/quantforge-api -port 0 -artifacts "$scratch/artifacts" > "$scratch/address" 2>"$scratch/api.log" &
api_pid=$!
worker_idle_poll=500ms
if [[ ${1:-} == --benchmark ]]; then
    worker_idle_poll=${QF_WORKER_IDLE_POLL:-500ms}
fi
start_worker() {
    build/quantforge-worker -engine "$1" -idle-poll "$worker_idle_poll" -artifacts "$scratch/artifacts" >"$scratch/worker.log" 2>&1 &
    worker_pid=$!
}
engine=build/engine/quantforge-engine
if [[ ${1:-} == --worker-crash ]]; then
    cat > "$scratch/hold-engine" <<'ENGINE'
#!/bin/sh
touch ../../claimed || exit 1
exec sleep 10
ENGINE
    start_worker "$scratch/hold-engine"
else
    start_worker "$engine"
fi
for ((attempt=1; attempt<=30; attempt++)); do
    if [[ -s "$scratch/address" ]]; then
        break
    fi
    sleep 0.1
done
if ! read -r address < "$scratch/address" || [[ ! $address =~ ^127\.0\.0\.1:[0-9]+$ ]]; then
    cat "$scratch/api.log" >&2
    exit 1
fi
base="http://$address"
curl --noproxy '*' --max-time 10 -fsS "$base/readyz" >/dev/null
if [[ ${1:-} == --benchmark ]]; then
    temporary_report=$(mktemp build/.job-benchmark.XXXXXX)
    if ! python3 scripts/benchmark-jobs.py "$base" --count "${QF_JOB_BENCHMARK_COUNT:-30}" --worker-idle-poll "$worker_idle_poll" > "$temporary_report"; then
        rm -f -- "$temporary_report"
        cat "$scratch/worker.log" >&2
        exit 1
    fi
    mv -- "$temporary_report" build/job-benchmark.json
    echo 'Job latency written to build/job-benchmark.json'
    exit 0
fi
verify_database_restart() {
    local container=$1 route code restored attempt
    docker stop --time 5 "$container" >/dev/null
    curl --noproxy '*' --max-time 5 -fsS "$base/healthz" >/dev/null
    for route in readyz "api/v1/runs/$run_id"; do
        code=$(curl --noproxy '*' --max-time 5 -sS -o /dev/null -w '%{http_code}' "$base/$route")
        if [[ $code != 503 ]]; then
            echo "Expected HTTP 503 while PostgreSQL was stopped for /$route, got $code." >&2
            return 1
        fi
    done
    docker start "$container" >/dev/null
    for ((attempt=1; attempt<=30; attempt++)); do
        if curl --noproxy '*' --max-time 5 -fsS "$base/readyz" >/dev/null 2>&1; then
            restored=$(curl --noproxy '*' --max-time 5 -fsS "$base/api/v1/runs/$run_id")
            if [[ $restored != "$response" ]]; then
                echo 'The restored run differs from its verified pre-outage result.' >&2
                return 1
            fi
            echo 'PostgreSQL restart restored readiness and the original simulation result.'
            return 0
        fi
        sleep 0.5
    done
    echo 'API readiness did not recover after PostgreSQL restart.' >&2
    return 1
}

accepted=$(curl --noproxy '*' --max-time 10 -fsS -H 'Idempotency-Key: demo-simulation' \
    -H 'Content-Type: application/json' --data-binary @testdata/simulation/one-asset.json \
    "$base/api/v1/simulations")
run_id=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["run_id"])' <<< "$accepted")
if [[ ${1:-} == --worker-crash ]]; then
    for ((attempt=1; attempt<=50; attempt++)); do
        [[ ! -f "$scratch/claimed" ]] || break
        sleep 0.1
    done
    if [[ ! -f "$scratch/claimed" ]]; then
        echo "Worker did not start the fixture engine." >&2
        cat "$scratch/worker.log" >&2
        exit 1
    fi
    kill -KILL "$worker_pid"
    wait "$worker_pid" 2>/dev/null || true
    worker_pid=
    start_worker "$engine"
fi
for ((attempt=1; attempt<=60; attempt++)); do
    response=$(curl --noproxy '*' --max-time 10 -fsS "$base/api/v1/runs/$run_id")
    status=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["status"])' <<< "$response")
    case "$status" in
        succeeded)
            python3 -c 'import json,sys; data=json.load(sys.stdin); assert data["result"]["schema_version"] == 1' <<< "$response"
            if [[ ${1:-} == --worker-crash ]]; then
                job_id=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])' <<< "$accepted")
                curl --noproxy '*' --max-time 10 -fsS "$base/api/v1/jobs/$job_id" |
                    python3 -c 'import json,sys; data=json.load(sys.stdin); assert data["attempt"] == 2 and data["status"] == "succeeded", data'
                echo "Replacement worker reclaimed the expired lease on attempt two."
            fi
            if [[ ${1:-} == --database-outage ]]; then
                verify_database_restart "$2"
            fi
            echo "Durable simulation completed and result verified: $run_id"
            exit 0
            ;;
        failed|cancelled)
            echo "Simulation ended with status $status" >&2
            exit 1
            ;;
    esac
    sleep 0.5
done
echo "Timed out waiting for simulation." >&2
cat "$scratch/worker.log" >&2
exit 1
