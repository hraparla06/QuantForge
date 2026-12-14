"""Bounded JSON input entry point for the offline quant models."""

import json
from pathlib import Path
import sys

from .allocation import optimize
from .dcf import dcf


def main():
    commands = {"allocate": optimize, "dcf": dcf}
    if len(sys.argv) != 3 or sys.argv[1] not in commands:
        raise ValueError("expected allocate FILE or dcf FILE")
    with Path(sys.argv[2]).open("rb") as source:
        data = source.read((1 << 20) + 1)
    if len(data) > 1 << 20:
        raise ValueError("quant request exceeds 1 MiB")
    print(json.dumps(commands[sys.argv[1]](json.loads(data)), allow_nan=False))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, OverflowError) as error:
        print(error, file=sys.stderr)
        raise SystemExit(2) from None
