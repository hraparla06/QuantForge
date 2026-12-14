"""Measured fixture workloads, with no claim about production performance."""

import json
from pathlib import Path
import statistics
import subprocess
import sys
import time

from .allocation import optimize
from .dcf import dcf


def measure(operation, repeats):
    samples = []
    for _ in range(repeats):
        start = time.perf_counter()
        result = operation()
        samples.append((time.perf_counter() - start) * 1000)
    return {"median_ms": statistics.median(samples), "runs_ms": samples, "result": result}


if __name__ == "__main__":
    fixtures = Path("testdata/quant")
    allocation = json.loads((fixtures / "allocation.json").read_text())
    value = json.loads((fixtures / "dcf.json").read_text())
    engine = sys.argv[1]

    def options():
        result = subprocess.run([engine, "option", str(fixtures / "option.json")],
                                capture_output=True, check=True, timeout=30)
        return json.loads(result.stdout)

    print(json.dumps({"allocation": measure(lambda: optimize(allocation), 5),
                      "dcf": measure(lambda: dcf(value), 5),
                      "option_all_methods": measure(options, 5)}, indent=2, allow_nan=False))
