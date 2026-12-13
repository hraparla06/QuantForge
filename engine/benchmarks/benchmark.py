"""Measure simulation modes in fresh processes, including process high-water RSS."""

import argparse
import json
import math
import os
from pathlib import Path
import platform
import resource
import statistics
import subprocess
import sys
import tempfile
import time


def numpy_trial(assets, paths, steps):
    import numpy as np

    dt = 1 / 252
    covariance = np.full((assets, assets), 0.01)
    np.fill_diagonal(covariance, 0.04)
    rng = np.random.default_rng(42)

    started = time.perf_counter()
    factors = np.linalg.cholesky(covariance) * math.sqrt(dt)
    logs = np.zeros((paths, assets))
    prices = np.empty_like(logs)
    peak = np.ones(paths)
    drawdown = np.zeros(paths)
    for _ in range(steps):
        logs += (0.07 - 0.04 / 2) * dt + rng.standard_normal(logs.shape) @ factors.T
        np.exp(logs, out=prices)
        wealth = prices.mean(axis=1)
        np.maximum(peak, wealth, out=peak)
        np.maximum(drawdown, 1 - wealth / peak, out=drawdown)

    sorted_losses = np.sort(1 - wealth)
    risk = sorted_losses[math.ceil(paths * 0.95) - 1]
    tail = paths * (1 - 0.95)
    full = int(tail)
    es = sorted_losses[paths - full:].sum() / tail
    if full < paths:
        es += (tail - full) / tail * sorted_losses[paths - full - 1]
    report = {
        "workers": 1, "mean_terminal_wealth": float(wealth.mean()),
        "variance": float(wealth.var(ddof=1)) if paths > 1 else 0.0,
        "mean_max_drawdown": float(drawdown.mean()),
        "var": float(risk), "es": float(es), "numpy_version": np.__version__,
    }
    report["seconds"] = time.perf_counter() - started
    report["peak_rss_bytes"] = resource.getrusage(resource.RUSAGE_SELF).ru_maxrss
    if sys.platform != "darwin":
        report["peak_rss_bytes"] *= 1024
    print(json.dumps(report))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--engine", type=Path)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--assets", type=int, default=10)
    parser.add_argument("--paths", type=int, default=10000)
    parser.add_argument("--steps", type=int, default=30)
    parser.add_argument("--workers", type=int, default=4)
    parser.add_argument("--repeats", type=int, default=5)
    parser.add_argument("--numpy-trial", action="store_true", help=argparse.SUPPRESS)
    parser.add_argument("--cpp-only", action="store_true")
    args = parser.parse_args()
    if (not 1 <= args.assets <= 64 or not 1 <= args.paths <= 1000000
            or not 1 <= args.steps <= 10000 or not 1 <= args.workers <= 64
            or not 2 <= args.repeats <= 30
            or args.assets * args.paths * args.steps > 2000000000):
        parser.error("Workload or repeat count is outside the supported range")
    dimensions = (args.assets, args.paths, args.steps)
    if args.numpy_trial:
        numpy_trial(*dimensions)
        return
    if not args.engine:
        parser.error("--engine is required")
    exe = str(args.engine.resolve())
    work = list(map(str, dimensions))
    commands = {
        "cpp_serial_rolling": [exe, *work, "1", "rolling"],
        "cpp_parallel_rolling": [exe, *work, str(args.workers), "rolling"],
        "cpp_serial_allocated": [exe, *work, "1", "allocated"],
    }
    if not args.cpp_only:
        commands["numpy_vectorized"] = [
            sys.executable, __file__, "--numpy-trial", "--assets", work[0],
            "--paths", work[1], "--steps", work[2],
        ]

    # Keep the NumPy baseline single-worker even when multiple BLAS runtimes are installed.
    env = dict(os.environ, OPENBLAS_NUM_THREADS="1", OMP_NUM_THREADS="1",
               MKL_NUM_THREADS="1", VECLIB_MAXIMUM_THREADS="1", BLIS_NUM_THREADS="1")
    trials = {name: [] for name in commands}
    for _ in range(args.repeats):
        for name, command in commands.items():
            try:
                result = subprocess.run(command, check=True, capture_output=True, text=True,
                                        env=env, timeout=300)
            except subprocess.CalledProcessError as error:
                raise SystemExit(f"{name} failed: {error.stderr.strip()}") from error
            trials[name].append(json.loads(result.stdout))
    summaries = {}
    for name, runs in trials.items():
        times = [run["seconds"] for run in runs]
        median = statistics.median(times)
        summaries[name] = {
            "median_seconds": median, "time_sample_variance_s2": statistics.variance(times),
            "paths_per_second": args.paths / median,
            "peak_rss_bytes": max(run["peak_rss_bytes"] for run in runs),
            "trials": runs,
        }
    reference = summaries["cpp_serial_rolling"]["median_seconds"]
    for summary in summaries.values():
        summary["speedup_vs_serial_rolling"] = reference / summary["median_seconds"]
    report = json.dumps({
        "platform": platform.platform(), "machine": platform.machine(),
        "logical_cpus": os.cpu_count(), "seed": 42,
        "workload": {"assets": args.assets, "paths": args.paths, "steps": args.steps},
        "repeats": args.repeats, "modes": summaries,
    }, indent=2, allow_nan=False)
    if args.output is None:
        print(report)
        return
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(mode="w", dir=args.output.parent,
                                         encoding="utf-8", delete=False) as handle:
            temporary = Path(handle.name)
            handle.write(report + "\n")
        os.replace(temporary, args.output)
    finally:
        if temporary:
            temporary.unlink(missing_ok=True)


if __name__ == "__main__":
    main()
