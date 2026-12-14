"""Inspect a selected docs/plans package without executing its Markdown."""
import argparse
from graphlib import TopologicalSorter
import json
from pathlib import Path
import re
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
    if not path.resolve().is_relative_to(root) or not path.is_file():
        raise ValueError(f"Missing or out-of-scope file {path}")
    before, header, body = re.split(r"^---[ \t]*$", path.read_text(), maxsplit=2, flags=re.M)
    data = yaml.load(header, Loader=PlanLoader)
    if before.strip() or not isinstance(data, dict):
        raise ValueError(f"Invalid frontmatter in {path}")
    return data, body


def strings(data, key, required=False):
    items = data.get(key, [])
    if not isinstance(items, list) or not all(isinstance(s, str) and s for s in items):
        raise ValueError(f"{key} needs a list of string IDs or paths")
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


def inspect(folder):
    plans = Path("docs/plans").resolve()
    specs = Path("docs/specs").resolve()
    if folder.parent != plans:
        raise ValueError("Select one initiative directly under docs/plans")
    manifest, body = read(folder / "plan.md", plans)
    checks = re.findall(r"^- \[([ xX])\] \[.*?\]\((task-[^)]*\.md)\)", body, re.M)
    checked = {name: flag != " " for flag, name in checks}
    errors, orders = [], []
    files = sorted(folder.glob("task-*.md"))
    if not files or len(checks) != len(checked) or set(checked) != {f.name for f in files}:
        errors.append("Plan checklist must link every work order exactly once")
    graph = TopologicalSorter()
    cache = {}

    def visit(file):
        if file in cache:
            return cache[file]
        task, content = read(file, plans)
        name = task["id"]
        if file.name != f"task-{name}.md" or task["plan"] != "plan.md":
            raise ValueError(f"{file}: expected unique ID matching filename and plan.md")
        status = task["status"]
        if status not in ("pending", "in_progress", "done", "paused", "cancelled"):
            raise ValueError(f"{file}: invalid status")
        if type(task["wave"]) is not int or task["wave"] < 1:
            raise ValueError(f"{file}: invalid wave")
        if status == "paused" and not task.get("pause_reason"):
            errors.append(f"{name}: missing pause_reason")
        result = content.partition("\n## Results\n")[2].split("\n## ")[0].strip()
        if status in ("done", "cancelled") and result.lower().rstrip(".") in ("", "pending"):
            errors.append(f"{name}: missing Results")
        start, finish = (file, "start"), (file, "finish")
        graph.add(finish, start)
        order = dict(id=name, state=status, start_blockers=[], finish_blockers=[])
        if status == "paused":
            order["reason"] = str(task.get("pause_reason", ""))
        cache[file] = task, order
        for key, node in (("depends_on", start), ("finishes_after", finish)):
            for ref in strings(task, key):
                target = file.parent / (ref if "/" in ref else f"task-{ref}.md")
                if target.is_symlink():
                    raise ValueError(f"Invalid dependency {ref}")
                target = target.resolve()
                if target.parent.parent != plans or not target.match("task-*.md"):
                    raise ValueError(f"Invalid dependency {ref}")
                prior, _ = visit(target)
                graph.add(node, (target, "finish"))
                if node == start and target.parent == file.parent and prior["wave"] >= task["wave"]:
                    errors.append(f"{name}: wave must follow {ref}")
                if prior["status"] != "done":
                    order[node[1] + "_blockers"].append(ref)
        if status == "pending":
            order["state"] = "blocked" if order["start_blockers"] else "ready"
        if status == "in_progress":
            resume = content.partition("\n## Resume\n")[2].split("\n## ")[0].strip()
            order["state"] = "resumable" if resume else "active"
        if status == "done" and (order["start_blockers"] or order["finish_blockers"]):
            errors.append(f"{name}: done with open dependencies")
        return task, order

    requirements = requirement_index(specs)
    for file in files:
        task, order = visit(file)
        orders.append(order)
        if checked.get(file.name) != (task["status"] == "done"):
            errors.append(f"{file.name}: checklist disagrees with status")
        check_links(task, manifest, folder, specs, requirements, errors)
    graph.prepare()
    return orders, errors


def check_links(task, manifest, folder, specs, requirements, errors):
    mapped = {}
    reqs = strings(task, "requirements", True)
    for ref in strings(task, "system_design", True):
        design = (folder / ref).resolve()
        if ref not in strings(manifest, "system_design") or design.parent.name != "system-design":
            raise ValueError(f"Undeclared system design {ref}")
        header, _ = read(design, specs)
        for req in strings(header, "requirements"):
            matches = requirements.get(req, [])
            if req in reqs and len(matches) == 1:
                _, mapped[req] = read(matches[0], specs)
    for req in reqs:
        if req not in mapped or req not in strings(manifest, "requirements"):
            errors.append(f"{task['id']}: unmapped {req}")
    for ac in strings(task, "acceptance_criteria", True):
        owner = "REQ-" + ac[3:].split(".")[0]
        declared = re.search(r"^[-*] \*\*" + re.escape(ac) + r"[:*]", mapped.get(owner, ""), re.M)
        if not ac.startswith("AC-") or owner not in reqs or not declared:
            errors.append(f"{task['id']}: invalid {ac}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["validate", "next"])
    parser.add_argument("folder", type=Path)
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args()
    try:
        orders, errors = inspect(args.folder.resolve())
    except (OSError, KeyError, ValueError, yaml.YAMLError) as exc:
        orders, errors = [], [str(exc)]
    if errors:
        orders = []
    if args.json:
        print(json.dumps(dict(orders=orders, errors=errors)))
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
