"""Check a private review record against the current implementation."""
import argparse
import json
import math
from pathlib import Path
import sys

sys.dont_write_bytecode = True
import plan


def exact(record, fields, label):
    if not isinstance(record, dict) or set(record) != set(fields):
        raise ValueError(f"{label}: expected exactly {sorted(fields)}")


def passing(record, label):
    if record.get("verdict") != "pass":
        raise ValueError(f"{label}: unresolved verdict")


def judgment(record, label):
    exact(record, ("verdict", "reason"), label)
    passing(record, label)
    plan.require_text(record, "reason")


def artifact(record, used, label):
    exact(record, ("path", "sha256"), label)
    plan.require_text(record, "path sha256")
    name, digest = record["path"], record["sha256"]
    gap = plan.proof_gap(name, {name: digest})
    if gap:
        raise ValueError(f"{label}: {gap}")
    if digest in used:
        raise ValueError(f"{label}: provide distinct reviewer evidence")
    used.add(digest)


def layout(record, used, label):
    exact(record, ("environment", "capture", "simplicity", "visual", "clipped",
                   "obstructed", "reachable", "control_bottom", "visible_bottom"), label)
    plan.require_text(record, "environment")
    if record["clipped"] is not False or record["obstructed"] is not False or record["reachable"] is not True:
        raise ValueError(f"{label}: control must be visible and reachable")
    for key in ("control_bottom", "visible_bottom"):
        value = record[key]
        if type(value) not in (int, float) or not 0 < value < math.inf:
            raise ValueError(f"{label}: expected a positive finite {key} in CSS pixels")
    if record["control_bottom"] > record["visible_bottom"]:
        raise ValueError(f"{label}: control extends below visible area")
    for key in ("simplicity", "visual"):
        judgment(record[key], f"{label} {key}")
    artifact(record["capture"], used, label)


def observation(record, used, label):
    passing(record, label)
    plan.require_text(record, "action expected observed")
    if "input" in record:
        plan.require_text(record, "input")
    artifact(record["proof"], used, label)


def scenario(record, expected, used, label):
    fields = {"action", "expected", "observed", "verdict", "proof", "layouts"}
    fields.update({"findings", "input"}.intersection(record))
    exact(record, fields, label)
    observation(record, used, label)
    exact(record["layouts"], expected["surfaces"], f"{label} layouts")
    for key, state in record["layouts"].items():
        layout(state, used, f"{label} {key}")
    findings = record.get("findings", [])
    if not isinstance(findings, list):
        raise ValueError(f"{label}: expected findings array")
    for finding in findings:
        exact(finding, ("issue", "verdict", "correction", "recheck", "proof"), label)
        passing(finding, label)
        plan.require_text(finding, "issue correction recheck")
        artifact(finding["proof"], used, f"{label} recheck")


def validate(implementation, report):
    exact(report, ("version", "identity", "judgments", "orders", "probe"), "review")
    if type(report["version"]) is not int or report["version"] != 1:
        raise ValueError("expected review version 1")
    if report["identity"] != implementation["identity"]:
        raise ValueError("reviewed inputs changed")
    exact(report["judgments"], ("correctness", "coverage", "regression", "evidence"), "judgments")
    for key, value in report["judgments"].items():
        judgment(value, key)
    used = set(implementation["implementation_hashes"])
    contracts = implementation["scenarios"]
    exact(report["orders"], contracts, "orders")
    for order, scenarios in contracts.items():
        cases = report["orders"][order]
        exact(cases, scenarios, order)
        for key, expected in scenarios.items():
            scenario(cases[key], expected, used, f"{order}/{key}")

    probe = report["probe"]
    fields = {"order", "scenario", "action", "expected", "observed", "verdict", "proof"}
    if "input" in probe:
        fields.add("input")
    exact(probe, fields, "probe")
    observation(probe, used, "probe")
    plan.require_text(probe, "order scenario")
    order, key = probe["order"], probe["scenario"]
    if key not in contracts.get(order, {}):
        raise ValueError(f"probe: unknown scenario {order}/{key}")
    primary = report["orders"][order][key]
    if all(probe.get(k, "").strip().casefold() == primary.get(k, "").strip().casefold()
           for k in ("input", "action", "observed")):
        raise ValueError("probe: describe a different interaction, input or observation")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--base", required=True)
    parser.add_argument("--report", type=Path, required=True)
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args()
    try:
        path = args.report.expanduser().absolute()
        if path.resolve() != path or not path.is_file() or path.stat().st_size > 1_000_000:
            raise ValueError("expected a local review JSON file up to 1 MB without symlinks")
        report = plan.parse_json(path.read_text(), "review")
        implementation = plan.handoff(args.folder.absolute(), "implement", args.base)
        validate(implementation, report)
        result = dict(action="approved", identity=implementation["identity"])
    except (ValueError, KeyError, TypeError, AttributeError, OSError, RuntimeError, plan.yaml.YAMLError) as exc:
        result = dict(action="blocked", errors=[str(exc)])
    print(json.dumps(result) if args.json else result.get("errors", ["approved"])[0])
    return int(result["action"] != "approved")


if __name__ == "__main__":
    sys.exit(main())
