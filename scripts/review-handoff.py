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
    fields.update({"proof_kind"}.intersection(record))
    exact(record, fields, label)
    kind = expected.get("verification_kind", "local")
    if kind in plan.EXTERNAL_KINDS and record.get("proof_kind") != kind:
        raise ValueError(f"{label}: proof_kind must be {kind}; local or simulated proof cannot satisfy it")
    if "proof_kind" in record and record["proof_kind"] not in plan.VERIFICATION_KINDS:
        raise ValueError(f"{label}: invalid proof_kind")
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


def review_contracts(implementation):
    return {
        order: {
            key: scenario
            for key, scenario in scenarios.items()
            if scenario.get("blocking_gate", "implement") in ("implement", "review")
        }
        for order, scenarios in implementation["scenarios"].items()
        if any(scenario.get("blocking_gate", "implement") in ("implement", "review")
               for scenario in scenarios.values())
    }


def validate(implementation, report):
    required = {"version", "identity", "judgments", "orders", "probe"}
    carried = implementation.get("carried_obligations", [])
    allowed = required | ({"deferred_obligations"} if carried else set())
    if set(report) - (required | {"deferred_obligations"}) or not required.issubset(report):
        raise ValueError(f"review: expected fields {sorted(allowed)}")
    if carried:
        if "deferred_obligations" not in report:
            raise ValueError("review: missing deferred_obligations")
        if plan.canonical_json(report["deferred_obligations"]) != plan.canonical_json(carried):
            raise ValueError("review: deferred_obligations dropped or altered an approved delivery obligation")
    elif report.get("deferred_obligations", []) != []:
        raise ValueError("review: unexpected deferred_obligations")
    if type(report["version"]) is not int or report["version"] != 1:
        raise ValueError("expected review version 1")
    if report["identity"] != implementation["identity"]:
        raise ValueError("reviewed inputs changed")
    exact(report["judgments"], ("correctness", "coverage", "regression", "evidence"), "judgments")
    for key, value in report["judgments"].items():
        judgment(value, key)
    used = set(implementation["implementation_hashes"])
    contracts = review_contracts(implementation)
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
    if not contracts:
        # Probe a local prerequisite without certifying the deferred outcome.
        deferred = implementation["scenarios"].get(order, {}).get(key)
        if not deferred:
            raise ValueError(f"probe: unknown scenario {order}/{key}")
        if probe["action"].strip().casefold() == deferred["action"].strip().casefold():
            raise ValueError("probe: exercise a different action before delivery")
        return
    if key not in contracts.get(order, {}):
        raise ValueError(f"probe: unknown scenario {order}/{key}")
    primary = report["orders"][order][key]
    if all(probe.get(k, "").strip().casefold() == primary.get(k, "").strip().casefold()
           for k in ("input", "action", "observed")):
        raise ValueError("probe: describe a different interaction, input or observation")


def reviewed_scenarios(implementation, report):
    result = []
    contracts = implementation["scenarios"]
    for order, scenarios in contracts.items():
        for key, expected in scenarios.items():
            if expected.get("blocking_gate", "implement") != "review":
                continue
            record = report["orders"][order][key]
            entry = dict(order=order, scenario=key, verdict=record["verdict"], proof=record["proof"])
            if "proof_kind" in record:
                entry["proof_kind"] = record["proof_kind"]
            result.append(entry)
    return sorted(result, key=lambda item: (item["order"], item["scenario"]))


def approved_output(implementation, report):
    validate(implementation, report)
    output = dict(report)
    output.update(
        action="approved",
        identity=implementation["reviewed_identity"],
        reviewed_attempt_counts=implementation["reviewed_attempt_counts"],
        outstanding_delivery_obligations=implementation["carried_obligations"],
        reviewed_scenarios=reviewed_scenarios(implementation, report),
    )
    return output


def require_review_readiness(folder, report, dependencies=None):
    _, errors, _, readiness = plan.inspect(folder, review_report=report, dependencies=dependencies)
    if errors:
        raise ValueError("review readiness invalid: " + "; ".join(errors))
    review = readiness["review"]
    if not review["ready"]:
        raise ValueError("review gate blocked: " + json.dumps(review["blockers"], sort_keys=True))


def validate_approved(implementation, report):
    fields = {"action", "version", "identity", "judgments", "orders", "probe",
              "reviewed_attempt_counts", "outstanding_delivery_obligations", "reviewed_scenarios"}
    if implementation.get("carried_obligations") or "deferred_obligations" in report:
        fields.add("deferred_obligations")
    exact(report, fields, "approved review")
    if report["action"] != "approved":
        raise ValueError("review report is not approved")
    source = {key: report[key] for key in ("version", "identity", "judgments", "orders", "probe")}
    if "deferred_obligations" in report:
        source["deferred_obligations"] = report["deferred_obligations"]
    validate(implementation, source)
    if report["reviewed_attempt_counts"] != implementation["reviewed_attempt_counts"]:
        raise ValueError("reviewed_attempt_counts changed after Review")
    if plan.canonical_json(report["outstanding_delivery_obligations"]) != plan.canonical_json(
            implementation["carried_obligations"]):
        raise ValueError("outstanding_delivery_obligations changed after Review")
    if plan.canonical_json(report["reviewed_scenarios"]) != plan.canonical_json(
            reviewed_scenarios(implementation, source)):
        raise ValueError("reviewed_scenarios changed after Review")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--base", required=True)
    parser.add_argument("--report", type=Path, required=True)
    parser.add_argument("--json", action="store_true")
    plan.add_dependency_argument(parser)
    args = parser.parse_args()
    try:
        path = args.report.expanduser().absolute()
        if path.resolve() != path or not path.is_file() or path.stat().st_size > 1_000_000:
            raise ValueError("expected a local review JSON file up to 1 MB without symlinks")
        report = plan.parse_json(path.read_text(), "review")
        dependencies = plan.dependency_reports(args.dependency_report)
        implementation = plan.handoff(args.folder.absolute(), "implement", args.base, dependencies=dependencies)
        result = approved_output(implementation, report)
        require_review_readiness(args.folder.absolute(), result, dependencies)
    except (ValueError, KeyError, TypeError, AttributeError, OSError, RuntimeError, plan.yaml.YAMLError) as exc:
        result = dict(action="blocked", errors=[str(exc)])
    print(json.dumps(result) if args.json else result.get("errors", ["approved"])[0])
    return int(result["action"] != "approved")


if __name__ == "__main__":
    sys.exit(main())
