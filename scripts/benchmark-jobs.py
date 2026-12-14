"""Measure serial simulation submissions through the local durable runtime."""

import argparse
import json
import math
import time
from pathlib import Path
from urllib.request import ProxyHandler, Request, build_opener
from uuid import uuid4

POLL_SECONDS = 0.05
JOB_TIMEOUT_SECONDS = 15


def summarize(samples):
    ordered = sorted(samples)
    return {
        "p50": ordered[math.ceil(len(ordered) * 0.50) - 1],
        "p95": ordered[math.ceil(len(ordered) * 0.95) - 1],
        "samples": samples,
    }


def collect(request, fixture, count, worker_idle_poll="500ms"):
    submissions, completions = [], []
    run_ids = set()
    prefix = uuid4().hex
    for index in range(count):
        start = time.perf_counter()
        deadline = start + JOB_TIMEOUT_SECONDS
        accepted = request(
            "/api/v1/simulations", deadline, fixture, f"benchmark-{prefix}-{index}"
        )
        submissions.append((time.perf_counter() - start) * 1000)
        run_id = accepted["run_id"]
        if run_id in run_ids:
            raise RuntimeError("submission reused an existing run")
        run_ids.add(run_id)
        while time.perf_counter() < deadline:
            run = request(f"/api/v1/runs/{run_id}", deadline)
            status = run["status"]
            if status == "succeeded":
                if run["run_id"] != run_id or run["result"]["schema_version"] != 1:
                    raise RuntimeError("unexpected simulation result")
                completions.append((time.perf_counter() - start) * 1000)
                break
            if status not in ("queued", "running"):
                raise RuntimeError(f"simulation ended with status {status}")
            time.sleep(min(POLL_SECONDS, max(0, deadline - time.perf_counter())))
        else:
            raise TimeoutError("simulation did not complete before its deadline")
    return {
        "count": count,
        "worker_idle_poll": worker_idle_poll,
        "poll_interval_ms": POLL_SECONDS * 1000,
        "acceptance_ms": summarize(submissions),
        "observed_completion_ms": summarize(completions),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("base_url")
    parser.add_argument("--count", type=int, choices=range(2, 201), metavar="2..200", default=30)
    parser.add_argument("--worker-idle-poll", default="500ms", help="worker configuration recorded in the report")
    args = parser.parse_args()
    opener = build_opener(ProxyHandler({}))

    def request(path, deadline, payload=None, key=None):
        headers = {}
        if key is not None:
            headers = {"Content-Type": "application/json", "Idempotency-Key": key}
        remaining = deadline - time.perf_counter()
        if remaining <= 0:
            raise TimeoutError("request deadline expired")
        expected_status = 202 if payload is not None else 200
        with opener.open(Request(args.base_url + path, payload, headers), timeout=min(3, remaining)) as response:
            if response.status != expected_status:
                raise RuntimeError(f"expected HTTP {expected_status}, got {response.status}")
            return json.load(response)

    fixture = Path("testdata/simulation/one-asset.json").read_bytes()
    print(json.dumps(collect(request, fixture, args.count, args.worker_idle_poll), indent=2))


if __name__ == "__main__":
    main()
