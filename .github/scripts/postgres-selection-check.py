#!/usr/bin/env python3
"""Fail when a test skipped for lack of PostgreSQL is missing from the PostgreSQL selection."""
import argparse
import json
from pathlib import Path
import re
import sys

MODULE = "github.com/kandev/kandev/"
REASON = re.compile(r"KANDEV_TEST_POSTGRES_DSN|postgres", re.IGNORECASE)


def events(results):
    for path in sorted(results.rglob("*.json*")):
        if path.name in ("selection.json", "inventory.jsonl"):
            continue
        with path.open(encoding="utf-8", errors="replace") as stream:
            for line in stream:
                if not line.startswith("{"):
                    continue
                try:
                    yield json.loads(line)
                except json.JSONDecodeError:
                    continue


def postgres_skips(results):
    output, skipped, tests = {}, set(), 0
    for event in events(results):
        name = event.get("Test")
        if not name:
            continue
        key = (event.get("Package"), name)
        if event.get("Action") == "output":
            output.setdefault(key, []).append(event.get("Output", ""))
        elif event.get("Action") in ("pass", "skip"):
            tests += 1
            if event["Action"] == "skip":
                skipped.add(key)
            else:
                output.pop(key, None)
    if not tests:
        raise ValueError("no test results found")
    return {key for key in skipped if REASON.search("".join(output.get(key, [])))}


def unselected(skips, selection, packages):
    selected = {tuple(line.split()) for line in selection.splitlines() if line}
    covered = {MODULE + line for line in packages.split()}
    if not selected or not covered:
        raise ValueError("empty PostgreSQL selection or package list")
    top = {(package, name.split("/", 1)[0]) for package, name in skips if package in covered}
    return sorted(top - selected)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--selection", type=Path, required=True)
    parser.add_argument("--packages", type=Path, required=True)
    parser.add_argument("--results", type=Path, required=True)
    args = parser.parse_args()
    skips = postgres_skips(args.results)
    missing = unselected(skips, args.selection.read_text(encoding="utf-8"),
                         args.packages.read_text(encoding="utf-8"))
    if missing:
        for package, name in missing:
            print(f"::error::{package} {name} skips without PostgreSQL but is not selected for it")
        raise ValueError(f"{len(missing)} PostgreSQL tests are not selected")
    print(f"All {len(skips)} PostgreSQL skips belong to selected tests or unlisted packages")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError) as error:
        print(error, file=sys.stderr)
        sys.exit(1)
