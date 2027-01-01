"""Inspect a selected docs/plans package without executing its Markdown."""
import argparse
import hashlib
from graphlib import TopologicalSorter
import importlib.util
import json
import os
from pathlib import Path
import re
import subprocess
import sys

try:
    import yaml
except ImportError:
    sys.exit("Install PyYAML (python3-yaml) to read plan frontmatter.")

sys.path.insert(0, str(Path(__file__).resolve().parent))
import task_artifacts


class PlanLoader(yaml.SafeLoader):
    def construct_mapping(self, node, deep=False):
        fields = super().construct_mapping(node, deep)
        if len(fields) != len(node.value):
            raise ValueError("duplicate YAML field")
        return fields


PHASES = ("implement", "review", "delivery")
PHASE_RANK = {phase: index for index, phase in enumerate(PHASES)}
VERIFICATION_KINDS = {"local", "simulated", "independent_qa", "hosted", "staging", "device"}
EXTERNAL_KINDS = {"hosted", "staging", "device"}


def canonical_json(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def read(path, root):
    if path.is_symlink() or path.resolve() != path.absolute() or not path.resolve().is_relative_to(root) or not path.is_file():
        raise ValueError(f"Missing or out-of-scope file {path}")
    if path.stat().st_size > 2_000_000:
        raise ValueError("oversized document")
    before, header, body = re.split(r"^---[ \t]*$", path.read_text(), maxsplit=2, flags=re.M)
    data = yaml.load(header, Loader=PlanLoader)
    if before.strip() or not isinstance(data, dict):
        raise ValueError(f"Invalid frontmatter in {path}")
    return data, body


def strings(data, key, required=False):
    items = data.get(key, [])
    if not isinstance(items, list) or not all(isinstance(s, str) and s.strip() for s in items):
        raise ValueError(f"{key} needs a list of string IDs or paths")
    if len(set(items)) != len(items):
        raise ValueError(f"duplicate {key}")
    if required and not items:
        raise ValueError(f"Missing {key}")
    return items


def requirement_index(specs):
    index = {}
    heading = re.compile(r"^### (REQ-[A-Z0-9-]+)\b", re.M)
    for path in specs.glob("*/requirements/*.md"):
        if not path.resolve().is_relative_to(specs):
            raise ValueError(f"Out-of-scope requirement {path}")
        body = path.read_text()
        for req in heading.findall(body):
            index.setdefault(req, []).append(path)
    return index


def section(body, title):
    marker = "\n## " + title + "\n"
    if body.count(marker) > 1:
        raise ValueError(f"duplicate {title}")
    return body.partition(marker)[2].split("\n## ")[0].strip()


def records(body, title):
    block = section(body, title)
    if len(block) > 65536:
        raise ValueError(f"oversized {title}")
    matches = re.findall(r"^```json\n(.*?)\n```$", block, re.M | re.S)
    if len(matches) != 1:
        raise ValueError(f"expected one JSON block in {title}")
    return parse_json(matches[0], title)


def parse_json(text, title):
    def unique(pairs):
        obj = dict(pairs)
        if len(obj) != len(pairs):
            raise ValueError(f"duplicate JSON field in {title}")
        return obj
    return json.loads(text, object_pairs_hook=unique)


def require_text(obj, fields):
    for field in fields.split():
        if not isinstance(obj.get(field), str) or not obj[field].strip():
            raise ValueError(f"missing {field}")


def file_digest(path):
    content = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(65536), b""):
            content.update(chunk)
    return content.digest()


def proof_gap(name, hashes):
    path = Path(name).expanduser().absolute()
    roots = (Path.cwd(), *task_artifacts.proof_roots())
    if ".." in path.parts or not (
        any(path.is_relative_to(root) for root in roots) or task_artifacts.is_task_output(path)
    ):
        return f"unsafe proof {name}"
    try:
        if path.resolve() != path or not path.is_file() or not path.stat().st_size:
            return f"missing proof {name}"
        if not isinstance(hashes, dict) or hashes.get(name) != file_digest(path).hex():
            return f"changed proof or missing hash {name}"
    except OSError:
        return f"unreadable proof {name}"


def input_digest(path, order, linked_specs, historical=False):
    if path.absolute() in linked_specs:
        metadata, body = read(path.absolute(), Path.cwd() / "docs/specs")
        metadata.pop("status", None)
        return hashlib.sha256((path.as_posix() + "\0" + yaml.safe_dump(metadata) + body).encode()).digest()
    if path.absolute() not in (order, order.with_name("plan.md")):
        return file_digest(path)
    metadata, body = read(path, order.parent)
    for field in ("status", "pause_reason"):
        metadata.pop(field, None)
    sections = "Results|Resume"
    if not historical and path.name == "plan.md":
        sections += "|Verification results"
    body = re.sub(rf"^## (?:{sections})\n.*?(?=^## |\Z)", "", body, flags=re.M | re.S | (0 if historical else re.I))
    if path.name == "plan.md":
        body = re.sub(r"^- \[[xX ]\] (?=\[.*?\]\(task-)", "- ", body, flags=re.M)
    return hashlib.sha256((yaml.safe_dump(metadata) + body.strip()).encode()).digest()


def scoped_digests(config, scenarios, pieces):
    """Only explicitly disjoint focused checks may omit each other's inputs."""
    private = {}
    claimed = set()
    for key, scenario in scenarios.items():
        if "private_inputs" not in scenario:
            continue
        names = strings(scenario, "private_inputs", True)
        if (scenario.get("cadence", "focused") != "focused" or
                scenario.get("blocking_gate", "implement") != "implement" or
                scenario.get("phase", "implement") != "implement" or
                scenario.get("verification_kind", "local") != "local" or "ci" in scenario or
                claimed.intersection(names) or
                any(Path(n).as_posix() != n or n not in config.get("inputs", []) for n in names)):
            raise ValueError(f"invalid private_inputs for {key}")
        private[key] = set(names)
        claimed.update(names)

    result = {}
    for key, names in private.items():
        digest = hashlib.sha256(f"focused\0{key}\0".encode())
        for path, data in pieces:
            if path not in claimed or path in names:
                digest.update(data)
        result[key] = digest.hexdigest()
    return result


def fingerprint(config, order, linked_specs, historical=False, *, pieces=None):
    digest = hashlib.sha256(json.dumps(config, sort_keys=True).encode())
    missing = []
    documents = {order.absolute(), order.with_name("plan.md").absolute()}
    if historical:
        documents.clear()
    for path in sorted(documents, key=lambda item: item.as_posix()):
        try:
            name = path.relative_to(Path.cwd()).as_posix()
        except ValueError as exc:
            raise ValueError(f"workflow document is outside the repository: {path}") from exc
        if path.resolve() != path:
            raise ValueError(f"unsafe workflow document {name}")
        if not path.is_file():
            missing.append(f"missing input {name}")
            continue
        digest.update(b"workflow-document\0" + name.encode() + b"\0")
        digest.update(input_digest(path, order, linked_specs))

    deleted = set(strings(config, "deleted"))
    inputs = set(strings(config, "inputs", not deleted))
    for name in deleted:
        path = Path(name)
        if path.is_absolute() or ".." in path.parts or path.as_posix() != name or path.resolve() != Path.cwd() / path:
            raise ValueError(f"unsafe deletion {name}")
        if path.exists() or path.is_symlink() or name in inputs:
            missing.append(f"expected deletion {name}")
    shared = {path.relative_to(Path.cwd()).as_posix() for path in linked_specs}
    inputs.update(shared)
    if pieces is not None:
        pieces.append((None, digest.digest()))
    for name in sorted(inputs):
        path = Path(name)
        if path.is_absolute() or ".." in path.parts or path.resolve() != Path.cwd() / path:
            raise ValueError(f"unsafe input {name}")
        if path.absolute() in documents:
            continue
        if not path.exists():
            missing.append(f"missing input {name}")
            continue
        if not path.is_file():
            raise ValueError(f"invalid input {name}")
        mode = b"executable\0" if path.stat().st_mode & 0o100 else b""
        data = mode + input_digest(path, order, linked_specs, historical)
        digest.update(data)
        if pieces is not None:
            pieces.append((None if name in shared else name, data))
    return digest.hexdigest(), missing


def evidence(task, content, order, linked_specs, archived=None):
    if "specification_version" in task and (type(task["specification_version"]) is not int or task["specification_version"] != 1):
        raise ValueError("unsupported work order version")
    if "specification_version" not in task:
        return None, ["legacy: unknown evidence"], None
    if not section(content, "Scenarios"):
        raise ValueError("Missing Scenarios")
    config = records(content, "Scenarios")
    if (type(config["version"]) is not int or config["version"] != 1
            or set(config) - {"deleted"} != {"version", "inputs", "scenarios"}):
        raise ValueError("invalid scenario contract")
    pieces = []
    digest, gaps = fingerprint(config, order, linked_specs, pieces=pieces)
    scenarios, covered = {}, set()
    for scenario in config["scenarios"]:
        require_text(scenario, "id owner setup action expected check")
        if scenario["id"] in scenarios:
            raise ValueError("duplicate scenario")
        covered.update(strings(scenario, "ac", True))
        if "surfaces" not in scenario:
            raise ValueError("missing surfaces")
        strings(scenario, "surfaces")
        phase = scenario.get("phase", "implement")
        gate = scenario.get("blocking_gate", "implement")
        kind = scenario.get("verification_kind", "local")
        cadence = scenario.get("cadence", "focused")
        risk = scenario.get("risk", "standard")
        if cadence not in ("focused", "early", "integrated"):
            raise ValueError(f"invalid cadence for {scenario['id']}")
        if risk not in ("lightweight", "standard", "high"):
            raise ValueError(f"invalid risk for {scenario['id']}")
        if risk == "high" and cadence != "early":
            raise ValueError("high risk requires an early checkpoint")
        if cadence == "early" and (phase != "implement" or gate != "implement"):
            raise ValueError("early checkpoints must pass in implement")
        if phase not in PHASE_RANK or gate not in PHASE_RANK:
            raise ValueError(f"invalid phase or blocking_gate for {scenario['id']}")
        if PHASE_RANK[gate] < PHASE_RANK[phase]:
            raise ValueError(f"blocking_gate precedes phase for {scenario['id']}")
        if kind not in VERIFICATION_KINDS:
            raise ValueError(f"invalid verification_kind for {scenario['id']}")
        if gate == "delivery" and kind == "simulated":
            raise ValueError(f"simulated proof cannot be assigned to delivery for {scenario['id']}")
        prerequisites = strings(scenario, "prerequisites")
        if kind in EXTERNAL_KINDS and not prerequisites:
            raise ValueError(f"external verification requires prerequisites for {scenario['id']}")
        deferred = phase != "implement" or gate != "implement"
        approval = scenario.get("approval")
        if deferred:
            if not isinstance(approval, dict) or set(approval) != {"approved_by", "rationale", "scope"}:
                raise ValueError(f"approval required for deferred scenario {scenario['id']}")
            require_text(approval, "approved_by rationale scope")
            if approval["scope"] != gate:
                raise ValueError(f"approval scope must match blocking_gate for {scenario['id']}")
        elif approval is not None:
            if not isinstance(approval, dict) or set(approval) != {"approved_by", "rationale", "scope"}:
                raise ValueError(f"invalid approval for {scenario['id']}")
            require_text(approval, "approved_by rationale scope")
            if approval["scope"] != gate:
                raise ValueError(f"approval scope must match blocking_gate for {scenario['id']}")
        if "ci" in scenario:
            import ci_evidence
            ci_evidence.validate(scenario["ci"])
            if gate != "implement" or kind != "local":
                raise ValueError("attach supplementary ci checks to a local implement scenario")
        scenarios[scenario["id"]] = scenario
    scoped = scoped_digests(config, scenarios, pieces)
    if covered != set(strings(task, "acceptance_criteria", True)):
        raise ValueError("scenario coverage mismatch")
    resume = section(content, "Resume")
    if task["status"] == "paused":
        require_text(records(content, "Resume"), "progress files evidence remaining next")
    elif resume and (task["status"] != "pending" or "```json" in resume):
        require_text(records(content, "Resume"), "progress files evidence remaining next")
    if "```json" not in section(content, "Results"):
        missing = {phase: [] for phase in PHASES}
        for key, scenario in scenarios.items():
            missing[scenario.get("blocking_gate", "implement")].append(key)
        flat = [phase + ": " + key for phase in PHASES for key in missing[phase]]
        return digest, gaps + flat, dict(config=config, scenarios=scenarios, scoped=scoped,
                                                    attempts={key: [] for key in scenarios},
                                                    scenario_gaps=missing, input_gaps=list(gaps), current=set())
    attempts = {key: [] for key in scenarios}
    for result in records(content, "Results"):
        key = result["id"]
        require_text(result, "observed revision digest verdict")
        strings(result, "evidence", True)
        expected_attempt = len(attempts.get(key, [])) + 1
        if key not in scenarios or type(result["attempt"]) is not int or result["attempt"] != expected_attempt:
            raise ValueError(f"unknown or duplicate attempt for {key}")
        if result["verdict"] not in ("pass", "fail", "blocked"):
            raise ValueError("invalid verdict")
        if "proof_kind" in result and result["proof_kind"] not in VERIFICATION_KINDS:
            raise ValueError(f"invalid proof_kind for {key}")
        if attempts[key]:
            require_text(result, "resolution")
        attempts[key].append(result)
    # Historical validation is read-only. Never grant a handoff or a new
    # execution decision from receipts that did not bind the workflow files.
    if archived is not None and task["status"] == "done" and all(
        history and history[-1]["digest"] != digest for history in attempts.values()
    ) and not any(set(s) & {"phase", "blocking_gate", "approval", "cadence", "risk",
                             "verification_kind", "prerequisites", "private_inputs"} for s in scenarios.values()):
        old, missing = fingerprint(config, order, linked_specs, historical=True)
        if not missing and all(h[-1]["digest"] == old for h in attempts.values()):
            archived.add(order)
            digest = old
    scenario_gaps = {phase: [] for phase in PHASES}
    current = set()
    for key, scenario in scenarios.items():
        history = attempts[key]
        result = history[-1] if history else None
        gate = scenario.get("blocking_gate", "implement")
        if result and result["verdict"] in ("fail", "blocked"):
            scenario_gaps["implement"].append(key + ": unsuccessful")
            continue
        if result and result["verdict"] == "pass" and result["digest"] not in (digest, scoped.get(key, digest)):
            scenario_gaps["implement"].append(key + ": stale")
            continue
        if not result:
            scenario_gaps[gate].append(key)
            continue
        kind = scenario.get("verification_kind", "local")
        if kind in EXTERNAL_KINDS and result.get("proof_kind") != kind:
            raise ValueError(f"proof_kind must be {kind} for {key}")
        before = len(scenario_gaps[gate])
        proof = set(strings(result, "evidence", True))
        for surface in strings(scenario, "surfaces"):
            review = result.get("review", {}).get(surface, {})
            if review.get("simplicity_verdict") != "pass" or review.get("visual_verdict") != "pass":
                scenario_gaps[gate].append(key + ": review " + surface)
            else:
                require_text(review, "capture simplicity visual")
                proof.add(review["capture"])
        for name in sorted(proof):
            gap = proof_gap(name, result.get("sha256"))
            if gap:
                scenario_gaps[gate].append(key + ": " + gap)
        if not gaps and len(scenario_gaps[gate]) == before:
            current.add(key)
    for phase in PHASES:
        gaps.extend(phase + ": " + item for item in scenario_gaps[phase])
    return digest, gaps, dict(config=config, scenarios=scenarios, scoped=scoped, attempts=attempts,
                              scenario_gaps=scenario_gaps, current=current, input_gaps=list(gaps[:len(gaps) - sum(map(len, scenario_gaps.values()))]))


def has_verification_command(body):
    blocks = re.findall(r"^```(?:bash|sh)\n(.*?)^```$", section(body, "Verification"), re.M | re.S)
    return any(line.strip() and not line.lstrip().startswith("#")
               for block in blocks for line in block.splitlines())


def check_integrated(record, cache):
    details = record["details"]
    if not details or not any(s.get("cadence") == "integrated" for s in details["scenarios"].values()):
        return
    contributors = [cache[target] for kind, target, _ in record["dependencies"] if kind == "depends_on"]
    if not contributors:
        raise ValueError("integrated journeys require depends_on contributors")
    for prior in contributors:
        if not prior["details"]:
            raise ValueError("integrated journeys require versioned contributors")
        for field in ("inputs", "deleted"):
            missing = set(prior["details"]["config"].get(field, [])) - set(details["config"].get(field, []))
            if missing:
                raise ValueError(f"{record['task']['id']}: missing contributor {field}: {sorted(missing)}")


def inspect(folder, contracts=None, review_report=None, briefs=None, dependencies=None, archived=None, checking_ci=False):
    plans = Path("docs/plans").resolve()
    specs = Path("docs/specs").resolve()
    if folder.is_symlink() or folder.parent != plans or plans != Path.cwd() / "docs/plans" or specs != Path.cwd() / "docs/specs":
        raise ValueError("Select one initiative directly under docs/plans; pass <initiative> or docs/plans/<initiative>")
    if not folder.is_dir() or not (folder / "plan.md").is_file():
        raise ValueError("Unknown initiative; pass <initiative> or docs/plans/<initiative>")
    errors = []
    files = sorted(folder.glob("task-*.md"))
    graph = TopologicalSorter()
    cache = {}
    requirements = requirement_index(specs)
    packages = {}
    dependencies = dependencies or {}
    reviewed_scenarios = set()
    if isinstance(review_report, dict) and isinstance(review_report.get("reviewed_scenarios"), list):
        reviewed_scenarios = {
            (item.get("order"), item.get("scenario"))
            for item in review_report["reviewed_scenarios"]
            if isinstance(item, dict) and item.get("verdict") == "pass"
        }

    def package_for(directory):
        if directory not in packages:
            manifest, body = read(directory / "plan.md", plans)
            links = re.findall(r"^- \[([ xX])\] \[.*?\]\((task-[^)]*\.md)\)", body, re.M)
            checked = {filename: flag != " " for flag, filename in links}
            expected = {f.name for f in directory.glob("task-*.md")}
            if not expected or len(links) != len(checked) or set(checked) != expected:
                errors.append(f"{directory.name}: checklist must link every work order exactly once")
            packages[directory] = (manifest, checked)
        return packages[directory]

    package_for(folder)

    def visit(file):
        if file in cache:
            return cache[file]
        task, content = read(file, plans)
        package, flags = package_for(file.parent)
        if task.get("specification_version") == 1:
            allowed = {"id", "plan", "title", "status", "wave", "depends_on", "finishes_after",
                       "pause_reason", "requirements", "acceptance_criteria", "system_design",
                       "specification_version"}
            if set(task) - allowed:
                raise ValueError(f"{file.name}: unknown frontmatter field")
        if flags.get(file.name) != (task["status"] == "done"):
            errors.append(f"{file.name}: checklist disagrees with status")
        linked_specs = check_links(task, package, file.parent, specs, requirements, errors)
        name = task["id"]
        if file.name != f"task-{name}.md" or task["plan"] != "plan.md":
            raise ValueError(f"{file}: expected unique ID matching filename and plan.md")
        status = task["status"]
        if status not in ("pending", "in_progress", "done", "paused", "cancelled"):
            raise ValueError(f"{file}: invalid status")
        if type(task["wave"]) is not int or task["wave"] < 1:
            raise ValueError(f"{file}: invalid wave")
        if status == "paused" and (not isinstance(task.get("pause_reason"), str) or not task["pause_reason"].strip()):
            errors.append(f"{name}: missing pause_reason")
        result = section(content, "Results")
        if status in ("done", "cancelled") and result.lower().rstrip(".") in ("", "pending"):
            errors.append(f"{name}: missing Results")
        start, finish = (file, "start"), (file, "finish")
        graph.add(finish, start)
        order = dict(id=name, state=status, start_blockers=[], finish_blockers=[])
        digest, gaps, details = evidence(task, content, file, linked_specs, archived)
        if details and any("ci" in sc for sc in details["scenarios"].values()):
            details["needs_ci"] = True
            if file.parent == folder and not checking_ci:
                details["scenario_gaps"]["ci"] = [s["id"] for s in details["scenarios"].values() if "ci" in s]
        if review_report and details and file.parent == folder and status != "done":
            counts = review_report.get("reviewed_attempt_counts", {})
            for key, scenario in details["scenarios"].items():
                if scenario.get("blocking_gate") == "delivery" and (
                    len(details["attempts"][key]) == counts.get(name + "/" + key, 0)
                    and key not in details["scenario_gaps"]["delivery"]
                ):
                    details["scenario_gaps"]["delivery"].append(key + ": awaiting post-review proof")
        if contracts is not None and file.parent == folder:
            if not digest:
                errors.append(f"{name}: add specification_version 1 and scenarios")
            elif not has_verification_command(content):
                errors.append(f"{name}: add a shell command under Verification")
            else:
                contracts[name] = dict(file=file, content=content, linked_specs=linked_specs,
                                       task=task, details=details)
        order.update(reasons={}, digest=digest, evidence_gaps=gaps,
                     path=file.relative_to(plans).as_posix())
        if status == "paused":
            order["reason"] = str(task.get("pause_reason", ""))
        record = dict(file=file, task=task, content=content, manifest=package,
                      checked=flags.get(file.name, False), linked_specs=linked_specs,
                      details=details, digest=digest, order=order, dependencies=[])
        cache[file] = record
        for key, node in (("depends_on", start), ("finishes_after", finish)):
            for ref in strings(task, key):
                if "/" in ref and not re.fullmatch(r"\.\./[\w.-]+/task-[\w.-]+\.md", ref):
                    raise ValueError(f"Invalid dependency {ref}")
                target = file.parent / (ref if "/" in ref else f"task-{ref}.md")
                if target.is_symlink() or target.parent.is_symlink() or Path(ref).is_absolute():
                    raise ValueError(f"Invalid dependency {ref}")
                target = target.resolve()
                if target.parent.parent != plans or not target.match("task-*.md"):
                    raise ValueError(f"Invalid dependency {ref}")
                prior = visit(target)
                graph.add(node, (target, "finish"))
                if node == start and target.parent == file.parent and prior["task"]["wave"] >= task["wave"]:
                    errors.append(f"{name}: wave must follow {ref}")
                record["dependencies"].append((key, target, ref))
        return record

    for file in files:
        visit(file)
    graph.prepare()
    shared = set()
    for record in cache.values():
        check_integrated(record, cache)
        if record["details"]:
            for scenario in record["details"]["scenarios"].values():
                if scenario.get("cadence") == "integrated":
                    key = (record["file"].parent, scenario["id"])
                    if key in shared:
                        raise ValueError(f"duplicate integrated journey {scenario['id']}")
                    shared.add(key)

    def has_later_obligation(file, seen=None):
        seen = seen or set()
        if file in seen:
            return False
        seen.add(file)
        record = cache[file]
        details = record["details"]
        if details and any(PHASE_RANK[s.get("blocking_gate", "implement")] > 0
                           and isinstance(s.get("approval"), dict)
                           for s in details["scenarios"].values()):
            return True
        return any(has_later_obligation(target, seen)
                   for _, target, _ in record["dependencies"])

    def resume_valid(record):
        if record["task"]["status"] != "in_progress" or record["checked"]:
            return False
        try:
            require_text(records(record["content"], "Resume"), "progress files evidence remaining next")
            return True
        except (ValueError, KeyError, TypeError):
            return False

    satisfaction = {}

    def satisfies(file, gate, visiting=None):
        key = (file, gate)
        if key in satisfaction:
            return satisfaction[key]
        visiting = visiting or set()
        if key in visiting:
            return False
        visiting.add(key)
        record = cache[file]
        task, details = record["task"], record["details"]
        status = task["status"]
        valid = status not in ("paused", "cancelled")
        if details is None:
            valid = valid and status == "done" and record["checked"]
        else:
            if gate == "delivery" and details.get("needs_ci"):
                valid = valid and (checking_ci if file.parent == folder else
                                   dependencies.get(file.parent, {}).get("delivered", False))
            required = PHASES[:PHASE_RANK[gate] + 1]
            valid = valid and not details.get("input_gaps") and all(
                not unresolved_phase_gaps(file, details, phase) for phase in required
            )
            if status == "done":
                valid = valid and record["checked"] and all(
                    not unresolved_phase_gaps(file, details, phase) for phase in PHASES
                )
            elif status == "in_progress" and gate != "delivery":
                valid = valid and has_later_obligation(file) and resume_valid(record)
            else:
                valid = False
        if valid:
            for _, target, _ in record["dependencies"]:
                if not dependency_satisfied(file, target, gate, visiting):
                    valid = False
                    break
        visiting.remove(key)
        satisfaction[key] = valid
        return valid

    def dependency_satisfied(consumer, target, gate, visiting=None):
        if cache[consumer]["details"] is not None and cache[target]["details"] is None:
            return False
        if consumer.parent != target.parent and gate == "delivery" and cache[target]["details"] and any(
            scenario.get("blocking_gate", "implement") != "implement"
            for scenario in cache[target]["details"]["scenarios"].values()
        ):
            if not dependencies.get(target.parent, {}).get("delivered"):
                return False
        return satisfies(target, gate, visiting)

    def unresolved_phase_gaps(file, details, phase):
        gaps = details["scenario_gaps"][phase]
        if phase != "review":
            return gaps
        name = cache[file]["task"]["id"]
        approved = (reviewed_scenarios if file.parent == folder
                    else dependencies.get(file.parent, {}).get("reviewed", set()))
        return [gap for gap in gaps if not any(
            (name, scenario_id) in approved
            for scenario_id in details["scenarios"]
            if gap == scenario_id or gap.startswith(scenario_id + ":")
        )]

    orders = []
    for file in files:
        record = cache[file]
        task, order, details = record["task"], record["order"], record["details"]
        status = task["status"]
        for kind, target, ref in record["dependencies"]:
            blocked = not dependency_satisfied(file, target, "implement")
            if kind == "depends_on" and blocked:
                order["start_blockers"].append(ref)
            if kind == "finishes_after" and blocked:
                order["finish_blockers"].append(ref)
            if blocked:
                order["reasons"][ref] = cache[target]["order"].get(
                    "reason", cache[target]["order"]["state"]
                )
        waiting_dependency = any(
            not dependency_satisfied(file, target, "delivery")
            for _, target, _ in record["dependencies"]
        )
        if status == "pending":
            order["state"] = "blocked" if order["start_blockers"] else "ready"
        elif status == "in_progress":
            if order["start_blockers"]:
                order["state"] = "blocked"
            elif details and not details["input_gaps"] and not details["scenario_gaps"]["implement"] and (
                waiting_dependency or details["scenario_gaps"]["review"]
                or details["scenario_gaps"]["delivery"]
            ):
                order["state"] = "waiting"
            else:
                order["state"] = "resumable" if section(record["content"], "Resume") else "active"
        elif status == "done":
            order["state"] = "done"
        else:
            order["state"] = status
        # A scheduling hint only. Failed, stale and early checks stay urgent.
        if order["state"] == "resumable" and details and not details["input_gaps"]:
            checkpoint = records(record["content"], "Resume")
            pending = details["scenario_gaps"]["implement"]
            if (checkpoint.get("code_complete") is True and pending and
                    all(key in details["scenarios"] and not details["attempts"][key]
                        and details["scenarios"][key].get("cadence") != "early" for key in pending)):
                order["verification_pending"] = True
        visible_gaps = order["evidence_gaps"]
        if review_report and details:
            visible_gaps = list(details["input_gaps"]) + [
                phase + ": " + gap for phase in PHASES
                for gap in unresolved_phase_gaps(file, details, phase)
            ]
            order["evidence_gaps"] = visible_gaps
        order["can_finish"] = not (
            visible_gaps or waiting_dependency or status in ("paused", "cancelled")
        )
        if status == "done" and order["digest"] and visible_gaps:
            errors.append(f"{task['id']}: {visible_gaps}")
        elif status == "done" and not satisfies(file, "implement"):
            errors.append(f"{task['id']}: done with open dependencies")
        if briefs is not None:
            briefs[task["id"]] = details
        orders.append(order)

    diagnostics = []
    selected = set(files)
    for file in files:
        record = cache[file]
        for kind, target, ref in record["dependencies"]:
            if kind != "depends_on" or record["task"]["status"] != "pending":
                continue
            if dependency_satisfied(file, target, "implement"):
                continue
            prior = cache[target]
            predecessor_scenarios = prior["details"]["scenarios"] if prior["details"] else {}
            external_block = prior["task"]["status"] == "paused" or any(
                scenario.get("verification_kind", "local") in EXTERNAL_KINDS
                and prior["details"]["scenario_gaps"]["implement"]
                for scenario in predecessor_scenarios.values()
            )
            current_inputs = code_inputs(record["details"])
            prior_inputs = code_inputs(prior["details"])
            if external_block or not (current_inputs & prior_inputs):
                diagnostics.append(dict(
                    code="unnecessary_start_dependency", order=record["task"]["id"],
                    predecessor=prior["task"]["id"],
                    message=f"{record['task']['id']} cannot start until {prior['task']['id']} finishes; evaluate finishes_after so independent local work can proceed.",
                ))
    for file in files:
        record = cache[file]
        details = record["details"]
        if not details:
            continue
        scenarios = list(details["scenarios"].values())
        local = any(s.get("verification_kind", "local") in {"local", "simulated", "independent_qa"}
                    for s in scenarios)
        external = any(s.get("verification_kind", "local") in EXTERNAL_KINDS
                       and s.get("prerequisites")
                       and s.get("blocking_gate", "implement") == "implement"
                       for s in scenarios)
        downstream = any(target == file for other in cache.values()
                         for _, target, _ in other["dependencies"])
        if local and external and downstream:
            diagnostics.append(dict(
                code="external_verification_bottleneck", order=record["task"]["id"],
                message=f"{record['task']['id']} combines local checks with external implement-gated verification and blocks downstream work; split the checks or seek explicit later-gate approval.",
            ))
    diagnostics.sort(key=lambda item: (item["code"], item["order"], item.get("predecessor", "")))

    readiness = {}
    for gate in PHASES:
        not_ready = [record for file, record in cache.items()
                     if file in selected and not satisfies(file, gate)]
        name = "implementation" if gate == "implement" else gate
        readiness[name] = dict(
            ready=not not_ready,
            eligible=[order["id"] for order in orders if order["state"] in ("ready", "active", "resumable")
                      and not order["start_blockers"]],
            blockers=[dict(id=record["task"]["id"],
                           scenarios=(record["details"]["scenario_gaps"] if record["details"] else {}),
                           dependencies=[ref for _, target, ref in record["dependencies"]
                                         if not dependency_satisfied(record["file"], target, gate)])
                      for record in not_ready],
        )
    return orders, errors, diagnostics, readiness


def code_inputs(details):
    if not details:
        return set()
    return {name for name in details["config"].get("inputs", [])
            if not name.endswith(".md") and not name.startswith("docs/plans/")}


def check_links(task, manifest, folder, specs, requirements, errors):
    mapped = {}
    linked_specs = set()
    reqs = strings(task, "requirements", True)
    for ref in strings(task, "system_design", True):
        design = (folder / ref).resolve()
        if ref not in strings(manifest, "system_design") or design.parent.name != "system-design":
            raise ValueError(f"Undeclared system design {ref}")
        header, _ = read(design, specs)
        linked_specs.add(design)
        for req in strings(header, "requirements"):
            matches = requirements.get(req, [])
            if req in reqs and len(matches) == 1:
                _, mapped[req] = read(matches[0], specs)
                linked_specs.add(matches[0])
    for req in reqs:
        if req not in mapped or req not in strings(manifest, "requirements"):
            errors.append(f"{task['id']}: unmapped {req}")
    for ac in strings(task, "acceptance_criteria", True):
        owner = "REQ-" + ac[3:].split(".")[0]
        declared = re.search(r"^[-*] \*\*" + re.escape(ac) + r"[:*]", mapped.get(owner, ""), re.M)
        if not ac.startswith("AC-") or owner not in reqs or not declared:
            errors.append(f"{task['id']}: invalid {ac}")
    return linked_specs


def git(*args):
    result = subprocess.run(["git", *args], capture_output=True)
    if result.returncode:
        raise ValueError(f"git {args[0]} failed: {os.fsdecode(result.stderr).strip()}")
    return result.stdout


def paths(*args):
    return {os.fsdecode(p) for p in git(*args).split(b"\0") if p}


def check_changes(base, declared, deleted, *, check_format=False):
    if not base:
        raise ValueError("supply --base with the reviewed branch or commit")
    commit = git("rev-parse", "--verify", "--end-of-options", base + "^{commit}").strip().decode()
    start = git("merge-base", commit, "HEAD").strip().decode()
    diff = ("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z")
    committed = paths(*diff, start, "HEAD", "--")
    staged = paths(*diff, "--cached", "HEAD", "--")
    unstaged = paths(*diff, "--")
    untracked = paths("ls-files", "-z", "--others", "--exclude-standard")
    changed = committed | staged | unstaged | untracked
    unknown = changed - declared - deleted
    if unknown:
        raise ValueError(f"declare changed inputs or isolate unrelated changes: {sorted(unknown)}")
    if deleted:
        absent = deleted - paths("ls-tree", "-r", "--name-only", "-z", start)
        if absent:
            raise ValueError(f"deletions missing from base: {sorted(absent)}")
    partial = staged & (unstaged | untracked)
    if partial:
        raise ValueError(f"reconcile partial staging: {sorted(partial)}")
    if check_format:
        from verification_format import format_files
        format_files(changed - deleted)
    return start


def retained_proof(folder, result, proof_hashes):
    """Recognize saved artifacts without granting an exemption to their directory."""
    proofs = set(result["evidence"])
    for review in result.get("review", {}).values():
        if review.get("capture"):
            proofs.add(review["capture"])
    for path in proofs:
        hashes = result.get("sha256", {})
        if isinstance(hashes.get(path), str):
            proof_hashes.add(hashes[path])
        proof = Path(path).expanduser().absolute()
        if (proof.is_relative_to(folder / "evidence")
                and proof.suffix in {".png", ".jpg", ".txt", ".json", ".webm"}
                and not proof_gap(path, hashes)):
            yield proof.relative_to(Path.cwd()).as_posix()


def retained_evidence(folder, result):
    """Include referenced, verified Markdown receipts in the package change scope."""
    for name in result["evidence"]:
        proof = Path(name).expanduser().absolute()
        if (proof.is_relative_to(folder / "evidence") and proof.suffix == ".md"
                and not proof_gap(name, result.get("sha256", {}))):
            yield proof.relative_to(Path.cwd()).as_posix()


def carried_obligations(contracts):
    result = []
    for name, contract in contracts.items():
        for scenario in contract["details"]["scenarios"].values():
            if "ci" in scenario:
                result.append(dict(order=name, scenario=scenario["id"], blocking_gate="delivery",
                                   verification_kind="ci", ci=scenario["ci"]))
            if scenario.get("blocking_gate", "implement") == "delivery":
                result.append(dict(
                    order=name,
                    scenario=scenario["id"],
                    blocking_gate="delivery",
                    verification_kind=scenario.get("verification_kind", "local"),
                    prerequisites=strings(scenario, "prerequisites"),
                    approval=scenario["approval"],
                ))
    return sorted(result, key=lambda item: (item["order"], item["scenario"]))


def reviewed_results(contracts, attempt_counts=None):
    result, counts = [], {}
    for name, contract in sorted(contracts.items()):
        details = contract["details"]
        for scenario_id, history in sorted(details["attempts"].items()):
            scenario = details["scenarios"][scenario_id]
            gate = scenario.get("blocking_gate", "implement")
            key = name + "/" + scenario_id
            if gate == "delivery" and attempt_counts is not None and key not in attempt_counts:
                raise ValueError(f"missing reviewed attempt count for {key}")
            locked = attempt_counts[key] if gate == "delivery" and attempt_counts is not None else None
            count = len(history) if locked is None else locked
            if type(count) is not int or count < 0 or count > len(history):
                raise ValueError(f"invalid reviewed attempt count for {key}")
            if gate == "delivery":
                counts[key] = count
            result.extend(dict(order=name, scenario=scenario_id, attempt=item)
                          for item in history[:count])
    if attempt_counts is not None and set(attempt_counts) != set(counts):
        raise ValueError("reviewed_attempt_counts has missing or extra entries")
    return result, counts


def reviewed_identity(start, manifest_path, orders, contracts, attempt_counts=None):
    obligations = carried_obligations(contracts)
    prefix, counts = reviewed_results(contracts, attempt_counts)
    payload = [start, manifest_path,
               [[order["id"], order["digest"]] for order in orders],
               obligations, prefix]
    return hashlib.sha256(canonical_json(payload).encode()).hexdigest(), obligations, counts, prefix


def read_review_report(path):
    if not path:
        raise ValueError("delivery handoff requires --report <review.json>")
    report_path = Path(path).expanduser().absolute()
    if report_path.resolve() != report_path or not report_path.is_file() or report_path.stat().st_size > 1_000_000:
        raise ValueError("expected a local review JSON file up to 1 MB without symlinks")
    return parse_json(report_path.read_text(), "review")


def verify_delivery_report(report_data, contracts, identity, obligations, orders, implementation, allow_pending=False):
    review_script = Path(__file__).with_name("review-handoff.py")
    spec = importlib.util.spec_from_file_location("kdev_review_handoff", review_script)
    if spec is None or spec.loader is None:
        raise ValueError("could not load review report validator")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    module.validate_approved(implementation, report_data)
    if report_data.get("action") != "approved":
        raise ValueError("review report is not approved")
    if report_data.get("identity") != identity:
        raise ValueError("reviewed_identity changed after independent review")
    counts = report_data.get("reviewed_attempt_counts")
    if not isinstance(counts, dict) or any(type(value) is not int or value < 0 for value in counts.values()):
        raise ValueError("invalid reviewed_attempt_counts")
    _, exact_counts = reviewed_results(contracts, counts)
    if counts != exact_counts:
        raise ValueError("reviewed_attempt_counts do not match the reviewed prefix")
    if canonical_json(report_data.get("outstanding_delivery_obligations")) != canonical_json(obligations):
        raise ValueError("review report dropped or altered a delivery obligation")
    order_map = {order["id"]: order for order in orders}
    appended = []
    for obligation in obligations:
        if obligation["verification_kind"] == "ci":
            continue  # Checked live after validating the approved report.
        name, scenario_id = obligation["order"], obligation["scenario"]
        key = name + "/" + scenario_id
        count = counts[key]
        history = contracts[name]["details"]["attempts"][scenario_id]
        attempts = history[count:]
        if not attempts:
            if allow_pending and contracts[name]["task"]["status"] == "in_progress":
                continue
            raise ValueError(f"missing delivery proof for {key}")
        expected_kind = obligation["verification_kind"]
        for result in attempts:
            if result["digest"] != order_map[name]["digest"]:
                raise ValueError(f"stale delivery proof for {key}")
            if result.get("proof_kind", "local") != expected_kind:
                raise ValueError(f"invalid delivery proof_kind for {key}")
        if attempts[-1]["verdict"] != "pass":
            raise ValueError(f"delivery obligation remains unresolved for {key}")
        appended.extend(dict(order=name, scenario=scenario_id, attempt=result)
                        for result in attempts)
    reviewed_scenarios = report_data.get("reviewed_scenarios", [])
    if not isinstance(reviewed_scenarios, list):
        raise ValueError("invalid reviewed_scenarios")
    verified = {(item.get("order"), item.get("scenario")) for item in reviewed_scenarios
                if isinstance(item, dict) and item.get("verdict") == "pass"}
    for name, contract in contracts.items():
        for scenario_id, scenario in contract["details"]["scenarios"].items():
            if scenario.get("blocking_gate", "implement") == "review" and (name, scenario_id) not in verified:
                raise ValueError(f"missing independent review proof for {name}/{scenario_id}")
    return appended


def dependency_reports(entries, pr=None):
    """Validate predecessor approvals in dependency order, scoped by manifest and original base."""
    verified = {}
    for package, base, path in entries or []:
        folder = Path(package).absolute()
        if folder in verified or folder.resolve() != folder:
            raise ValueError(f"duplicate or unsafe dependency {package}")
        report = read_review_report(Path(path))
        result = handoff(folder, "closure", base, dependencies=verified,
                         approved=report, predecessor=True, pr=pr)
        verified[folder] = dict(
            delivered=result["readiness"]["delivery"]["ready"],
            reviewed={(item["order"], item["scenario"]) for item in report["reviewed_scenarios"]},
        )
    return verified


def handoff(folder, phase, base=None, report=None, dependencies=None, approved=None, predecessor=False,
            include_captures=False, check_format=False, pr=None):
    report_data = read_review_report(report) if phase == "delivery" else approved
    contracts = {}
    orders, errors, diagnostics, readiness = inspect(
        folder, contracts, report_data, dependencies=dependencies,
        checking_ci=phase == "delivery" or (phase == "closure" and bool(pr)))
    if errors:
        raise ValueError(" / ".join(errors))
    if phase == "plan":
        ready = [o["id"] for o in orders if o["state"] == "ready"]
        return dict(action="ready" if ready else "blocked", eligible=ready,
                    diagnostics=diagnostics, readiness=readiness)
    if phase not in ("implement", "delivery", "closure"):
        raise ValueError("choose --phase plan, implement or delivery")
    gate = {"delivery": "delivery", "implement": "implementation", "closure": "review"}[phase]
    if not readiness[gate]["ready"]:
        blocked = [item["id"] for item in readiness[gate]["blockers"]]
        raise ValueError(f"{gate} gate blocked: {blocked}")

    manifest = folder / "plan.md"
    declared = {manifest.relative_to(Path.cwd()).as_posix()}
    deleted, scenarios, proof_hashes = set(), {}, set()
    for name, contract in contracts.items():
        file, specs, details = contract["file"], contract["linked_specs"], contract["details"]
        declared.update(p.relative_to(Path.cwd()).as_posix() for p in specs | {file})
        config = details["config"]
        declared.update(config["inputs"])
        deleted.update(config.get("deleted", []))
        scenarios[name] = details["scenarios"]
        for history in details["attempts"].values():
            for result in history:
                declared.update(retained_evidence(folder, result))
                declared.update(retained_proof(folder, result, proof_hashes))
    if predecessor:
        # The consumer has its own diff. Recheck the predecessor's bound files
        # and approval against its original ancestor, not the consumer's base.
        start = git("rev-parse", "--verify", "--end-of-options", base + "^{commit}").strip().decode()
        git("merge-base", "--is-ancestor", start, "HEAD")
    else:
        start = check_changes(base, declared, deleted, check_format=check_format)
    manifest_path = manifest.relative_to(Path.cwd()).as_posix()
    reviewed, obligations, counts, prefix = reviewed_identity(
        start, manifest_path, orders, contracts,
        report_data.get("reviewed_attempt_counts") if report_data else None,
    )
    result = dict(action="complete", base=start, identity=reviewed,
                  reviewed_identity=reviewed, carried_obligations=obligations,
                  reviewed_attempt_counts=counts, scenarios=scenarios,
                  implementation_hashes=sorted(proof_hashes), diagnostics=diagnostics,
                  readiness=readiness)
    if include_captures or phase != "implement":
        # Internal only. Never expose private evidence paths in CLI handoffs.
        result["_captures"] = {(row["order"], row["scenario"]): row["attempt"] for row in prefix}
    if phase == "implement":
        return result
    appended = verify_delivery_report(report_data, contracts, reviewed, obligations, orders, result,
                                      allow_pending=phase == "closure")
    del result["_captures"]
    checks = [item for item in obligations if item["verification_kind"] == "ci"]
    if checks and (phase == "delivery" or pr):
        import ci_evidence
        result["ci_evidence"] = ci_evidence.collect(pr, checks)
        appended.extend(result["ci_evidence"])
    if phase == "closure":
        return result
    report_digest = hashlib.sha256(canonical_json(report_data).encode()).hexdigest()
    delivery_identity = hashlib.sha256(canonical_json(
        [reviewed, report_digest, appended]).encode()).hexdigest()
    result.update(identity=delivery_identity, delivery_identity=delivery_identity,
                  review_report_digest=report_digest, delivery_attempts=appended)
    return result


def next_work(orders):
    eligible = [o for o in orders if o["state"] in ("ready", "active", "resumable")
                and not o["start_blockers"]]
    pending = [o["id"] for o in eligible if o.get("verification_pending")]
    coding = [o["id"] for o in eligible if not o.get("verification_pending")]
    resume = [o["id"] for o in eligible if o["state"] == "resumable" and not o.get("verification_pending")]
    return coding + pending, pending, next(iter(resume or coding or pending), None)


def compact_context(orders, briefs, readiness, phase, errors):
    # A navigation hint only. Handoff still checks the entire package and diff.
    eligible, pending, selected = next_work(orders)
    if phase != "implement":
        selected = None
    result = dict(phase=phase, errors=errors, next=selected, eligible=eligible, advisory=True,
                  verification_pending=pending,
                  ready={k: v["ready"] and not errors for k, v in readiness.items()},
                  orders=[dict(id=o["id"], state=o["state"], path="docs/plans/" + o["path"],
                               gaps=o["evidence_gaps"], start=o["start_blockers"], finish=o["finish_blockers"])
                          for o in orders])
    if selected and briefs[selected]:
        order = next(o for o in orders if o["id"] == selected)
        brief = briefs[selected]
        result["focus"] = dict(digest=order["digest"], scenarios=[
            dict(id=s["id"], cadence=s.get("cadence", "focused"), risk=s.get("risk", "standard"),
                 gate=s.get("blocking_gate", "implement"), owner=s["owner"],
                 evidence="current" if key in brief["current"] else
                 "refresh" if brief["attempts"][key] else "missing",
                 **({"digest": brief["scoped"][key]} if key in brief["scoped"] else {}))
            for key, s in brief["scenarios"].items()])
    if phase in ("review", "delivery"):
        result["blockers"] = readiness[phase]["blockers"]
    return result


def add_dependency_argument(parser):
    parser.add_argument("--dependency-report", nargs=3, action="append",
                        metavar=("PACKAGE", "BASE", "APPROVAL"),
                        help="Revalidate a predecessor (repeat in dependency order)")


def resolve_folder_argument(folder):
    folder = Path(folder)
    if not folder.is_absolute() and len(folder.parts) == 1:
        folder = Path("docs/plans") / folder
    return folder.absolute()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["validate", "next", "handoff", "context", "ci-evidence"])
    parser.add_argument("--phase", choices=["plan", *PHASES])
    parser.add_argument("--pr", type=int, help="Verify CI on this Kandev PR at the local head")
    parser.add_argument("--check-format", action="store_true",
                        help="Run repository formatters only in a trusted implementation checkout")
    parser.add_argument("--base")
    parser.add_argument("--report", type=Path)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--json", action="store_true")
    parser.add_argument("--summary", action="store_true",
                        help="Return compact JSON for implementation or delivery handoff")
    parser.add_argument("--only", action="append", help="Limit continuation to this authorized ID (repeatable)")
    add_dependency_argument(parser)
    args = parser.parse_args()
    folder = resolve_folder_argument(args.folder)
    briefs = {}
    diagnostics, readiness = [], {phase: dict(ready=False, eligible=[], blockers=[]) for phase in PHASES}
    try:
        if args.summary and (args.command != "handoff" or args.phase not in ("implement", "delivery")):
            raise ValueError("--summary requires an implement or delivery handoff")
        if args.check_format and (args.command != "handoff" or args.phase != "implement"):
            raise ValueError("--check-format requires implementation handoff")
        if args.pr is not None and not (args.command == "ci-evidence" or
                                       (args.command == "handoff" and args.phase == "delivery")):
            raise ValueError("--pr requires ci-evidence or delivery handoff")
        dependencies = dependency_reports(args.dependency_report, args.pr)
        if args.command == "ci-evidence":
            import ci_evidence
            if args.only or args.report or args.phase:
                raise ValueError("ci-evidence checks the entire package")
            contracts = {}
            _, errors, _, _ = inspect(folder, contracts, dependencies=dependencies)
            if errors:
                raise ValueError(" / ".join(errors))
            checks = [c for c in carried_obligations(contracts) if c["verification_kind"] == "ci"]
            print(json.dumps(dict(action="verified", checks=ci_evidence.collect(args.pr, checks))))
            return 0
        if args.command == "handoff":
            if args.only:
                raise ValueError("handoff requires the entire package")
            result = handoff(folder, args.phase, args.base, args.report, dependencies,
                             check_format=args.check_format, pr=args.pr)
            if args.summary:
                fields = ("action", "base", "identity", "reviewed_identity", "delivery_identity",
                          "review_report_digest", "carried_obligations", "diagnostics", "ci_evidence")
                result = {key: result[key] for key in fields if key in result}
            print(json.dumps(result) if args.json or args.summary else result["action"])
            return 0
        if args.phase and (args.command != "context" or args.phase == "plan"):
            raise ValueError("use an execution phase with context or handoff")
        if bool(args.report) != bool(args.base):
            raise ValueError("inspection requires --base and --report together")
        approved = read_review_report(args.report) if args.report else None
        if args.report:
            handoff(folder, "closure", args.base, dependencies=dependencies,
                    approved=approved)
        archived = set() if args.command == "validate" and not approved else None
        orders, errors, diagnostics, readiness = inspect(
            folder, archived=archived, review_report=approved, dependencies=dependencies,
            briefs=briefs if args.command == "context" else None)
        if archived:
            diagnostics.append(dict(code="historical_receipts",
                message="Refresh historical receipts before execution: " +
                        ", ".join(sorted(path.name for path in archived))))
            for gate in readiness.values():
                gate.update(ready=False, eligible=[])
            for order in orders:
                order["can_finish"] = False
        all_ids = {order["id"] for order in orders}
        partial_selection = bool(args.only and set(args.only) != all_ids)
    except (TypeError, AttributeError, RuntimeError, OSError, KeyError, ValueError, yaml.YAMLError) as exc:
        orders, errors = [], [str(exc)]
        partial_selection = False
    if not errors and args.only:
        unknown = set(args.only) - {o["id"] for o in orders}
        if unknown:
            errors.append("Unknown work orders: " + ", ".join(sorted(unknown)))
        orders = [o for o in orders if o["id"] in args.only]
    if errors:
        orders = []
    if args.summary or args.command == "ci-evidence":
        print(json.dumps(dict(action="invalid", errors=errors)))
    elif args.command == "context":
        print(json.dumps(compact_context(orders, briefs, readiness, args.phase or "implement", errors)))
    elif args.json:
        eligible, pending, selected = next_work(orders)
        if any(item["code"] == "historical_receipts" for item in diagnostics):
            eligible, pending, selected, partial_selection = [], [], None, False
        action = "invalid" if errors else "blocked"
        if eligible:
            action = "continue"
        elif orders and all(o["state"] == "done" for o in orders) and (
            partial_selection or readiness["delivery"]["ready"]
        ):
            action = "complete"
        print(json.dumps(dict(version=1, eligible=eligible, action=action,
                              next=selected, verification_pending=pending, orders=orders, errors=errors,
                              diagnostics=diagnostics, readiness=readiness)))
    elif errors:
        print(*errors, sep="\n", file=sys.stderr)
    elif args.command == "validate":
        print(f"Validated {len(orders)} work orders")
        for diagnostic in diagnostics:
            print(f"{diagnostic['code']}: {diagnostic['message']}")
    else:
        for item in orders:
            print(item["id"], item["state"], item.get("reason", ""), *(
                f"{key}={','.join(item[key])}" for key in ("start_blockers", "finish_blockers") if item[key]))
    return int(bool(errors))


if __name__ == "__main__":
    sys.exit(main())
