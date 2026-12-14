"""JSON-only worker entry point for the local research coordinator."""

import json
import sys

from .documents import instant
from .evidence import canonical, research, snapshot_digest, snapshot_documents
from .providers import propose
from .thesis import score

MAX_REQUEST = 2 << 20


def main():
    raw = sys.stdin.buffer.read(MAX_REQUEST + 1)
    if len(raw) > MAX_REQUEST:
        raise ValueError("research request exceeds size limit")
    request = json.loads(raw)
    if sys.argv[1:] == ["index"]:
        documents = snapshot_documents(request["documents"], request["snapshot_ids"])
        sys.stdout.buffer.write(canonical({"version": 1,
                                          "snapshot_sha256": snapshot_digest(documents),
                                          "documents": documents}) + b"\n")
        return
    if sys.argv[1:]:
        raise ValueError("unexpected research worker arguments")
    result = research(request, propose)
    previous = request.get("previous")
    if previous is not None:
        if (not isinstance(previous, dict) or previous.get("version") != 1
                or previous.get("instrument") != result["instrument"]
                or instant(previous["as_of"]) > instant(result["as_of"])
                or not isinstance(previous.get("factors"), dict)
                or not isinstance(previous.get("sha256"), str)):
            raise ValueError("invalid previous thesis")
        result["prior_thesis_sha256"] = previous["sha256"]
    result["thesis"] = score(result, previous)
    sys.stdout.buffer.write(canonical(result) + b"\n")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, TypeError, KeyError, ArithmeticError) as error:
        print(str(error), file=sys.stderr)
        raise SystemExit(2) from None
