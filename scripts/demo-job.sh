#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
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
build/quantforge-worker -engine build/engine/quantforge-engine -artifacts "$scratch/artifacts" >"$scratch/worker.log" 2>&1 &
worker_pid=$!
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
accepted=$(curl --noproxy '*' --max-time 10 -fsS -H 'Idempotency-Key: demo-simulation' \
    -H 'Content-Type: application/json' --data-binary @testdata/simulation/one-asset.json \
    "$base/api/v1/simulations")
run_id=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["run_id"])' <<< "$accepted")
for ((attempt=1; attempt<=60; attempt++)); do
    response=$(curl --noproxy '*' --max-time 10 -fsS "$base/api/v1/runs/$run_id")
    status=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["status"])' <<< "$response")
    case "$status" in
        succeeded)
            python3 -c 'import json,sys; data=json.load(sys.stdin); assert data["result"]["schema_version"] == 1' <<< "$response"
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
