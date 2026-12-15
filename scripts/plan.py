"""Inspect a selected docs/plans package without executing its Markdown."""
import argparse
import hashlib
from graphlib import TopologicalSorter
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


class PlanLoader(yaml.SafeLoader):
    def construct_mapping(self, node, deep=False):
        fields = super().construct_mapping(node, deep)
        if len(fields) != len(node.value):
            raise ValueError("duplicate YAML field")
        return fields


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
    roots = (Path.cwd(), Path.home() / ".cache/kdev-control/runs")
    if ".." in path.parts or not any(path.is_relative_to(root) for root in roots):
        return f"unsafe proof {name}"
    try:
        if path.resolve() != path or not path.is_file() or not path.stat().st_size:
            return f"missing proof {name}"
        if not isinstance(hashes, dict) or hashes.get(name) != file_digest(path).hex():
            return f"changed proof or missing hash {name}"
    except OSError:
        return f"unreadable proof {name}"


def input_digest(path, order, linked_specs):
    if path.absolute() in linked_specs:
        metadata, body = read(path.absolute(), Path.cwd() / "docs/specs")
        metadata.pop("status", None)
        return hashlib.sha256((path.as_posix() + "\0" + yaml.safe_dump(metadata) + body).encode()).digest()
    if path.absolute() not in (order, order.with_name("plan.md")):
        return file_digest(path)
    metadata, body = read(path, order.parent)
    for field in ("status", "pause_reason"):
        metadata.pop(field, None)
    body = re.sub(r"^## (Results|Resume)\n.*?(?=^## |\Z)", "", body, flags=re.M | re.S)
    if path.name == "plan.md":
        body = re.sub(r"^- \[[xX ]\] (?=\[.*?\]\(task-)", "- ", body, flags=re.M)
    return hashlib.sha256((yaml.safe_dump(metadata) + body.strip()).encode()).digest()


def fingerprint(config, order, linked_specs):
    digest = hashlib.sha256(json.dumps(config, sort_keys=True).encode())
    missing = []
    deleted = set(strings(config, "deleted"))
    inputs = set(strings(config, "inputs", not deleted))
    for name in deleted:
        path = Path(name)
        if path.is_absolute() or ".." in path.parts or path.as_posix() != name or path.resolve() != Path.cwd() / path:
            raise ValueError(f"unsafe deletion {name}")
        if path.exists() or path.is_symlink() or name in inputs:
            missing.append(f"expected deletion {name}")
    inputs.update(path.relative_to(Path.cwd()).as_posix() for path in linked_specs)
    for name in sorted(inputs):
        path = Path(name)
        if path.is_absolute() or ".." in path.parts or path.resolve() != Path.cwd() / path:
            raise ValueError(f"unsafe input {name}")
        if not path.exists():
            missing.append(f"missing input {name}")
            continue
        if not path.is_file():
            raise ValueError(f"invalid input {name}")
        if path.stat().st_mode & 0o100:
            digest.update(b"executable\0")
        digest.update(input_digest(path, order, linked_specs))
    return digest.hexdigest(), missing


def evidence(task, content, order, linked_specs):
    if "specification_version" in task and (type(task["specification_version"]) is not int or task["specification_version"] != 1):
        raise ValueError("unsupported work order version")
    if "specification_version" not in task:
        return None, ["legacy: unknown evidence"]
    if not section(content, "Scenarios"):
        raise ValueError("Missing Scenarios")
    config = records(content, "Scenarios")
    if (type(config["version"]) is not int or config["version"] != 1
            or set(config) - {"deleted"} != {"version", "inputs", "scenarios"}):
        raise ValueError("invalid scenario contract")
    digest, gaps = fingerprint(config, order, linked_specs)
    scenarios, covered = {}, set()
    for scenario in config["scenarios"]:
        require_text(scenario, "id owner setup action expected check")
        if scenario["id"] in scenarios:
            raise ValueError("duplicate scenario")
        covered.update(strings(scenario, "ac", True))
        if "surfaces" not in scenario:
            raise ValueError("missing surfaces")
        strings(scenario, "surfaces")
        scenarios[scenario["id"]] = scenario
    if covered != set(strings(task, "acceptance_criteria", True)):
        raise ValueError("scenario coverage mismatch")
    if task["status"] == "paused":
        require_text(records(content, "Resume"), "progress files evidence remaining next")
    if "```json" not in section(content, "Results"):
        return digest, gaps + list(scenarios)
    attempts = {}
    for result in records(content, "Results"):
        key = result["id"]
        require_text(result, "observed revision digest verdict")
        strings(result, "evidence", True)
        expected_attempt = attempts.get(key, {}).get("attempt", 0) + 1
        if key not in scenarios or type(result["attempt"]) is not int or result["attempt"] != expected_attempt:
            raise ValueError(f"unknown or duplicate attempt for {key}")
        if result["verdict"] not in ("pass", "fail", "blocked"):
            raise ValueError("invalid verdict")
        if key in attempts:
            require_text(result, "resolution")
        attempts[key] = result
    for key, scenario in scenarios.items():
        result = attempts.get(key, {})
        if result.get("verdict") != "pass":
            gaps.append(key + ": missing or unsuccessful")
        elif result["digest"] != digest:
            gaps.append(key + ": stale")
        else:
            proof = set(result["evidence"])
            for surface in strings(scenario, "surfaces"):
                review = result.get("review", {}).get(surface, {})
                if review.get("simplicity_verdict") != "pass" or review.get("visual_verdict") != "pass":
                    gaps.append(key + ": review " + surface)
                else:
                    require_text(review, "capture simplicity visual")
                    proof.add(review["capture"])
            for name in sorted(proof):
                gap = proof_gap(name, result.get("sha256"))
                if gap:
                    gaps.append(key + ": " + gap)
    return digest, gaps


def has_verification_command(body):
    blocks = re.findall(r"^```(?:bash|sh)\n(.*?)^```$", section(body, "Verification"), re.M | re.S)
    return any(line.strip() and not line.lstrip().startswith("#")
               for block in blocks for line in block.splitlines())


def inspect(folder, contracts=None):
    plans = Path("docs/plans").resolve()
    specs = Path("docs/specs").resolve()
    if folder.is_symlink() or folder.parent != plans or plans != Path.cwd() / "docs/plans" or specs != Path.cwd() / "docs/specs":
        raise ValueError("Select one initiative directly under docs/plans")
    errors, orders = [], []
    files = sorted(folder.glob("task-*.md"))
    graph = TopologicalSorter()
    cache = {}
    requirements = requirement_index(specs)
    packages = {}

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
        digest, gaps = evidence(task, content, file, linked_specs)
        if contracts is not None and file.parent == folder:
            if not digest:
                errors.append(f"{name}: add specification_version 1 and scenarios")
            elif not has_verification_command(content):
                errors.append(f"{name}: add a shell command under Verification")
            else:
                contracts[name] = (file, content, linked_specs)
        order.update(reasons={},digest=digest, evidence_gaps=gaps, path=file.relative_to(plans).as_posix())
        if digest and gaps and status == "done":
            errors.append(f"{name}: {gaps}")
        if status == "paused":
            order["reason"] = str(task.get("pause_reason", ""))
        cache[file] = task, order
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
                prior, dependency = visit(target)
                graph.add(node, (target, "finish"))
                if node == start and target.parent == file.parent and prior["wave"] >= task["wave"]:
                    errors.append(f"{name}: wave must follow {ref}")
                if prior["status"] != "done" or (digest and dependency["evidence_gaps"]):
                    order[node[1] + "_blockers"].append(ref)
                    order["reasons"][ref] = dependency.get("reason", dependency["state"] if prior["status"] != "done" else "unknown evidence")
        if status == "pending":
            order["state"] = "blocked" if order["start_blockers"] else "ready"
        if status == "in_progress":
            resume = section(content, "Resume")
            order["state"] = "resumable" if resume else "active"
        if status == "in_progress" and order["start_blockers"]:
            order["state"] = "blocked"
        if status == "done" and (order["start_blockers"] or order["finish_blockers"]):
            errors.append(f"{name}: done with open dependencies")
        order["can_finish"] = not (
            (digest and gaps) or order["start_blockers"] or order["finish_blockers"]
            or status in ("paused", "cancelled")
        )
        return task, order

    for file in files:
        orders.append(visit(file)[1])
    graph.prepare()
    return orders, errors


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


def check_changes(base, declared, deleted):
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
    return start


def retained_proof(folder, result):
    """Recognize saved artifacts without granting an exemption to their directory."""
    proofs = set(result["evidence"])
    for review in result.get("review", {}).values():
        if review.get("capture"):
            proofs.add(review["capture"])
    for path in proofs:
        proof = Path(path).expanduser().absolute()
        if (proof.is_relative_to(folder / "evidence")
                and proof.suffix in {".png", ".jpg", ".txt", ".json", ".webm"}
                and not proof_gap(path, result.get("sha256"))):
            yield proof.relative_to(Path.cwd()).as_posix()


def handoff(folder, phase, base=None):
    contracts = {}
    orders, errors = inspect(folder, contracts)
    if errors:
        raise ValueError(" / ".join(errors))
    if phase == "plan":
        ready = [o["id"] for o in orders if o["state"] == "ready"]
        if not ready:
            raise ValueError("resolve dependencies or restore a ready pending order")
        return dict(action="ready", eligible=ready)
    if phase != "implement":
        raise ValueError("choose --phase plan or implement")
    incomplete = [o["id"] for o in orders if o["state"] != "done"]
    if incomplete:
        raise ValueError(f"finish orders and record passing evidence: {incomplete}")

    manifest = folder / "plan.md"
    declared = {manifest.relative_to(Path.cwd()).as_posix()}
    deleted, scenarios, proof_hashes = set(), {}, set()
    for name, (file, content, specs) in contracts.items():
        declared.update(p.relative_to(Path.cwd()).as_posix() for p in specs | {file})
        config = records(content, "Scenarios")
        declared.update(config["inputs"])
        deleted.update(config.get("deleted", []))
        scenarios[name] = {s["id"]: s for s in config["scenarios"]}
        latest = {}
        for result in records(content, "Results"):
            declared.update(retained_proof(folder, result))
            latest[result["id"]] = result
        for key, result in latest.items():
            proofs = set(result["evidence"])
            for surface in scenarios[name][key]["surfaces"]:
                proofs.add(result["review"][surface]["capture"])
            for path in proofs:
                proof_hashes.add(result["sha256"][path])
    start = check_changes(base, declared, deleted)
    identity = hashlib.sha256(json.dumps([start, manifest.relative_to(Path.cwd()).as_posix()]).encode())
    for order in orders:
        identity.update(order["digest"].encode())
    for path in [manifest, *(file for file, _, _ in contracts.values())]:
        identity.update(file_digest(path))
    return dict(action="complete", base=start, identity=identity.hexdigest(),
                scenarios=scenarios, implementation_hashes=sorted(proof_hashes))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["validate", "next", "handoff"])
    parser.add_argument("--phase", choices=["plan", "implement"])
    parser.add_argument("--base")
    parser.add_argument("folder", type=Path)
    parser.add_argument("--json", action="store_true")
    parser.add_argument("--only", action="append", help="Limit continuation to this authorized ID (repeatable)")
    args = parser.parse_args()
    try:
        if args.command == "handoff":
            if args.only:
                raise ValueError("handoff requires the entire package")
            result = handoff(args.folder.absolute(), args.phase, args.base)
            print(json.dumps(result) if args.json else result["action"])
            return 0
        if args.phase or args.base:
            raise ValueError("--phase and --base require handoff")
        orders, errors = inspect(args.folder.absolute())
    except (TypeError, AttributeError, RuntimeError, OSError, KeyError, ValueError, yaml.YAMLError) as exc:
        orders, errors = [], [str(exc)]
    if not errors and args.only:
        unknown = set(args.only) - {o["id"] for o in orders}
        if unknown:
            errors.append("Unknown work orders: " + ", ".join(sorted(unknown)))
        orders = [o for o in orders if o["id"] in args.only]
    if errors:
        orders = []
    if args.json:
        eligible = [o["id"] for o in orders if not o["start_blockers"] and
                    o["state"] in ("ready", "resumable", "active")]
        resume = [o["id"] for o in orders if o["state"] == "resumable"]
        action = "invalid" if errors else "blocked"
        if eligible:
            action = "continue"
        elif orders and all(o["state"] == "done" for o in orders):
            action = "complete"
        print(json.dumps(dict(version=1, eligible=eligible, action=action,
                              next=next(iter(resume or eligible), None), orders=orders, errors=errors)))
    elif errors:
        print(*errors, sep="\n", file=sys.stderr)
    elif args.command == "validate":
        print(f"Validated {len(orders)} work orders")
    else:
        for item in orders:
            print(item["id"], item["state"], item.get("reason", ""), *(
                f"{key}={','.join(item[key])}" for key in ("start_blockers", "finish_blockers") if item[key]))
    return int(bool(errors))


if __name__ == "__main__":
    sys.exit(main())
