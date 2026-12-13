#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

[[ $(build/engine/quantforge-engine --version) == 'quantforge-engine 0.0.0' ]]
PYTHONPATH=research .venv/bin/python -c 'import reference'

temp=$(mktemp -d)
build/quantforge-api -port 0 > "$temp/address" 2> "$temp/error" &
pid=$!
cleanup() {
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
    rm -f "$temp/address" "$temp/error"
    rmdir "$temp"
}
trap cleanup EXIT

for ((attempt=1; attempt<=50; attempt++)); do
    if [[ -s "$temp/address" ]]; then
        break
    fi
    if ! kill -0 "$pid" 2>/dev/null; then
        cat "$temp/error" >&2
        exit 1
    fi
    sleep 0.1
done
if ! read -r address < "$temp/address" || [[ ! $address =~ ^127\.0\.0\.1:[0-9]+$ ]]; then
    echo 'The API did not publish a loopback address.' >&2
    exit 1
fi
[[ $(curl --noproxy '*' -fsS --max-time 5 "http://$address/healthz") == '{"status":"ok"}' ]]
echo 'Engine, Python and loopback API smoke passed.'
