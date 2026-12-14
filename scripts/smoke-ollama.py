"""Exercise the pinned Ollama path through the normal research worker."""

import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time


def main():
    digest = os.environ.get("QF_OLLAMA_MODEL_DIGEST", "")
    if not re.fullmatch(r"[0-9a-f]{64}", digest):
        raise SystemExit("Set QF_OLLAMA_MODEL_DIGEST to the full lowercase model digest.")

    fixture = Path("testdata/intelligence/request.json")
    request = json.loads(fixture.read_bytes())
    request.update(provider="ollama", model="qwen2.5:1.5b", model_digest=digest)

    start = time.perf_counter()
    try:
        result = subprocess.run(
            [sys.executable, "-m", "intelligence.worker"],
            input=json.dumps(request),
            stdout=subprocess.PIPE,
            text=True,
            check=True,
            timeout=120,
        )
    except subprocess.TimeoutExpired:
        raise SystemExit("Research worker timed out.") from None
    elapsed_seconds = time.perf_counter() - start
    report = json.loads(result.stdout)
    provider = report["provider"]
    if provider["used"] != "ollama":
        raise SystemExit(f"Live Ollama smoke failed: {provider.get('fallback', 'unknown fallback')}")
    print(json.dumps({
        "model": provider["model"],
        "model_digest": provider["model_digest"],
        "elapsed_seconds": elapsed_seconds,
        "verified_events": len(report["events"]),
        "abstentions": len(report["abstentions"]),
    }, indent=2))


if __name__ == "__main__":
    main()
