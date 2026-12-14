"""Hand-labeled fixture evaluation for the local lexical research baseline."""

import json
from pathlib import Path
import statistics
import sys
import time

from .documents import normalize_document
from .evidence import research


def signature(event):
    return tuple(event[key] for key in ("kind", "metric", "period", "old", "new", "unit"))


def evaluate(cases, proposer=None):
    correct = proposed = expected = recalled = relevant = citations = supported = abstained = 0
    outcomes, latencies = [], []
    for case in cases:
        request = case["request"]
        started = time.perf_counter()
        report = research(request, proposer)
        latencies.append(1000 * (time.perf_counter() - started))
        wanted = {tuple(row) for row in case["wanted"]}
        actual = {signature(row) for row in report["events"]}
        hits = {chunk["id"] for chunk in report["retrieved"]}
        relevant_documents = set(case["relevant"])
        correct += len(actual & wanted)
        proposed += len(actual)
        expected += len(wanted)
        recalled += len(hits & relevant_documents)
        relevant += len(relevant_documents)
        abstained += (not actual) == case["abstains"]
        docs = {doc["id"]: normalize_document(doc) for doc in request["documents"]}
        for row in report["events"]:
            claim = row["citation"]
            doc = docs[claim["id"]]
            citations += 1
            supported += (claim["text_sha256"] == doc["text_sha256"] and
                          doc["text"][claim["start"]:claim["end"]] == claim["quote"])
        outcomes.append({"case": case["name"], "expected": len(wanted),
                         "actual": len(actual), "false_positives": len(actual - wanted),
                         "retrieved_relevant": len(hits & relevant_documents),
                         "abstentions": report["abstentions"]})
    return {"cases": len(cases),
            "retrieval_recall_at_k": recalled/relevant if relevant else None,
            "extraction_precision": correct/proposed if proposed else None,
            "extraction_recall": correct/expected if expected else None,
            "citation_support": supported/citations if citations else None,
            "abstention_accuracy": abstained/len(cases) if cases else None,
            "false_positives": proposed-correct,
            "latency_ms_median": statistics.median(latencies) if latencies else None,
            "results": outcomes}


if __name__ == "__main__":
    samples = json.loads(Path(sys.argv[1]).read_text())
    print(json.dumps(evaluate(samples), indent=2, allow_nan=False))
