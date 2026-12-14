"""Assemble only generated demo reports for the local dashboard."""
import hashlib
import json
from pathlib import Path

build = Path("build")


def load(name):
    return json.loads((build / name).read_bytes())


def artifact(directory, digest):
    if len(digest) != 64 or any(c not in "0123456789abcdef" for c in digest):
        raise ValueError("invalid artifact digest")
    data = (build / directory / digest).read_bytes()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError("artifact hash mismatch")
    return json.loads(data)


receipt = load("scenario-receipt.json")
reports = {
    "portfolio": load("dashboard-portfolio.json"),
    "backtest": load("backtest-report.json"),
    "research": [artifact("research-artifacts", receipt[key]["report_sha256"])
                 for key in ("prior_research", "current_research")],
    "scenario": artifact("scenario-artifacts", receipt["report_sha256"]),
    "benchmark": load("advanced-quant-benchmark.json"),
}
temporary = build / "dashboard-data.tmp"
temporary.write_text(json.dumps(reports, allow_nan=False))
temporary.replace(build / "dashboard-data.json")
