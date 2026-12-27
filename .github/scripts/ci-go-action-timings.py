#!/usr/bin/env python3
"""Summarize a `go -debug-actiongraph` file. A bad file is only a warning."""

import argparse
import json
import re
from collections import defaultdict
from datetime import datetime

SLOWEST = 10


def timestamp(value):
    # Go writes nanoseconds and uses year 1 for actions that never ran.
    if not value or value.startswith("0001-"):
        return None
    value = re.sub(r"(\.\d{6})\d+", r"\1", value).replace("Z", "+00:00")
    return datetime.fromisoformat(value)


def summarize(actions):
    seconds = defaultdict(float)
    analyzed = set()
    for action in actions:
        mode = action.get("Mode")
        start = timestamp(action.get("TimeStart"))
        done = timestamp(action.get("TimeDone"))
        if mode not in ("build", "vet") or start is None or done is None:
            continue
        # External test packages belong to the package they test.
        package = action.get("Package", "").removesuffix("_test")
        seconds[package] += (done - start).total_seconds()
        if mode == "vet" and not action.get("VetxOnly"):
            analyzed.add(package)
    slowest = sorted(seconds.items(), key=lambda item: item[1], reverse=True)
    return slowest[:SLOWEST], len(analyzed)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action_graph")
    parser.add_argument("--selected", type=int, required=True)
    parser.add_argument("--vet-status", type=int, required=True)
    args = parser.parse_args()
    try:
        with open(args.action_graph, encoding="utf-8") as graph:
            slowest, analyzed = summarize(json.load(graph))
    except (OSError, ValueError, TypeError, AttributeError) as error:
        print(f"::warning::No Go action timing summary: {error}")
        return
    print("Slowest packages (compile plus analysis):")
    for package, total in slowest:
        print(f"  {total:8.1f}s  {package}")
    # A failed run times its skipped actions too, so they cannot be told apart.
    if args.vet_status:
        print("analyzed count unavailable: Vet failed and may have skipped packages")
        return
    print(f"analyzed {analyzed} of {args.selected} selected packages")
    if analyzed < args.selected:
        print("::warning::Some selected packages were not analyzed")


if __name__ == "__main__":
    main()
