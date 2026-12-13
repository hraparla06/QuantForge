#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

case ${1:-} in
    ""|--no-db) ;;
    *) echo 'Usage: scripts/bootstrap.sh [--no-db]' >&2; exit 2 ;;
esac

mkdir -p build/go-cache
python3 -m venv .venv
.venv/bin/python -m pip install --no-cache-dir --no-index --require-hashes -r research/requirements.lock
if [[ ${1:-} != --no-db && ${QF_NATIVE_DB:-0} != 1 ]]; then
    docker compose pull --policy always db
fi
