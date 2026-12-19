#!/usr/bin/env python3
"""Compare Go package export variants between two controlled worktrees.

The diagnostic is opt-in and read-only. It may compile packages through
`go list -export`, so it warns before running and never clears or edits the
shared Go build cache. Reporting contains import names, counts, artifact byte
sizes and hashed build IDs only: no workspace paths, directories, flags or raw
environment values.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path

WARNING = (
    "warning: go list -export may compile packages and consume shared Go build cache space"
)

SOURCE_FIELDS = (
    "GoFiles",
    "CgoFiles",
    "CFiles",
    "CXXFiles",
    "MFiles",
    "HFiles",
    "FFiles",
    "SFiles",
    "SwigFiles",
    "SwigCXXFiles",
    "SysoFiles",
    "EmbedFiles",
    "CompiledGoFiles",
)
METADATA_FIELDS = ("toolchain", "tags", "arch", "race", "flags")
CAUSE_BY_FIELD = {
    "tags": "tags_differ",
    "toolchain": "toolchain_differ",
    "arch": "arch_differ",
    "race": "race_differ",
    "flags": "flags_differ",
}
CAUSES = (
    "identical",
    "duplicate_export",
    "path_difference",
    "source_changed",
    "tags_differ",
    "toolchain_differ",
    "arch_differ",
    "race_differ",
    "flags_differ",
    "unknown",
)


class VariantError(RuntimeError):
    """Raised when a worktree cannot be inspected."""


@dataclass
class VariantRecord:
    import_path: str
    owner: str
    variant: str
    for_test: str
    build_id: str | None
    export_identity: str | None
    export_bytes: int | None
    source_digest: str | None
    dependency_digest: str | None = None

    @property
    def key(self) -> tuple[str, str, str]:
        return (self.import_path, self.variant, self.for_test)


def digest_text(value: str | None) -> str | None:
    if value is None:
        return None
    return hashlib.sha256(value.encode("utf-8", "surrogateescape")).hexdigest()


def short_build_id(value: str | None) -> str:
    if not value:
        return "unknown"
    return "sha256:" + hashlib.sha256(value.encode("utf-8", "surrogateescape")).hexdigest()[:12]


def normalize_import(import_path: str) -> str:
    return import_path.split(" [", 1)[0]


def variant_kind(record: dict) -> tuple[str, str, str]:
    import_path = normalize_import(str(record.get("ImportPath", "")))
    for_test = str(record.get("ForTest") or "")
    name = str(record.get("Name") or "")
    if import_path.endswith(".test") and name == "main":
        return import_path[:-5], import_path, "test_binary"
    if for_test:
        if import_path.endswith("_test") and import_path != for_test:
            return import_path, import_path, "external_test"
        return import_path, import_path, "internal_test"
    return import_path, import_path, "normal"


def source_digest(record: dict) -> str | None:
    directory = str(record.get("Dir") or "")
    if not directory:
        return None
    files: list[tuple[str, Path]] = []
    seen: set[str] = set()
    for field in SOURCE_FIELDS:
        for name in record.get(field) or []:
            if not isinstance(name, str) or not name:
                continue
            path = Path(name) if os.path.isabs(name) else Path(directory) / name
            resolved = os.path.abspath(path)
            if resolved in seen:
                continue
            seen.add(resolved)
            try:
                logical = Path(resolved).relative_to(Path(directory).resolve()).as_posix()
            except ValueError:
                logical = "<generated>"
            files.append((logical, Path(path)))
    if not files:
        return None
    digest = hashlib.sha256()
    for logical, path in sorted(files, key=lambda item: item[0]):
        try:
            content = path.read_bytes()
        except OSError:
            return None
        digest.update(logical.encode("utf-8", "surrogateescape"))
        digest.update(b"\0")
        digest.update(hashlib.sha256(content).digest())
        digest.update(b"\0")
    return digest.hexdigest()


def export_metadata(record: dict) -> tuple[str | None, str | None, int | None]:
    export_path = str(record.get("Export") or "")
    build_id = str(record.get("BuildID") or "") or None
    if not export_path:
        return build_id, None, None
    try:
        status = os.stat(export_path)
    except OSError:
        return build_id, "missing:" + hashlib.sha256(export_path.encode()).hexdigest(), None
    return build_id, f"{status.st_dev}:{status.st_ino}", status.st_size


def parse_json_stream(text: str) -> list[dict]:
    decoder = json.JSONDecoder()
    records: list[dict] = []
    index = 0
    while index < len(text):
        while index < len(text) and text[index].isspace():
            index += 1
        if index >= len(text):
            break
        record, index = decoder.raw_decode(text, index)
        if not isinstance(record, dict):
            raise VariantError("go list returned a non-object JSON record")
        records.append(record)
    return records


def run_go(args: list[str], root: str, env: dict[str, str]) -> str:
    try:
        completed = subprocess.run(
            ["go", *args], cwd=root, env=env, text=True, capture_output=True, check=False
        )
    except OSError:
        raise VariantError("unable to execute the Go toolchain") from None
    if completed.returncode != 0:
        raise VariantError(f"Go toolchain command failed with exit code {completed.returncode}")
    return completed.stdout


def collect_metadata(root: str, tags: str, race: bool, env: dict[str, str]) -> dict:
    metadata: dict = {
        "available": False,
        "toolchain": None,
        "arch": None,
        "flags": None,
        "tags": tags.strip(),
        "race": bool(race),
    }
    try:
        output = run_go(["env", "-json", "GOVERSION", "GOOS", "GOARCH", "GOFLAGS"], root, env)
        data = json.loads(output)
    except (VariantError, json.JSONDecodeError):
        return metadata
    goos, goarch = data.get("GOOS"), data.get("GOARCH")
    metadata.update(
        available=bool(data.get("GOVERSION") and goos and goarch and "GOFLAGS" in data),
        toolchain=data.get("GOVERSION") or None,
        arch=f"{goos}/{goarch}" if goos and goarch else None,
        flags=data.get("GOFLAGS") if "GOFLAGS" in data else None,
    )
    return metadata


def dependency_digest(
    record: dict,
    source_digests: dict[str, str | None],
    standard_paths: set[str],
) -> str | None:
    deps = record.get("Deps")
    if not isinstance(deps, list):
        return None
    parts: list[str] = []
    for raw in deps:
        if not isinstance(raw, str) or not raw:
            return None
        name = normalize_import(raw)
        if name in standard_paths:
            parts.append("std:" + name)
            continue
        digest = source_digests.get(name)
        if not digest:
            return None
        parts.append(name + "=" + digest)
    parts.sort()
    return hashlib.sha256("\0".join(parts).encode("utf-8", "surrogateescape")).hexdigest()


def collect_records(
    root: str,
    package: str,
    maybe_tags: str,
    race: bool,
    serial: bool,
    env: dict[str, str],
) -> tuple[list[VariantRecord], str]:
    args = ["list", "-deps", "-test", "-export", "-json"]
    if maybe_tags.strip():
        args.extend(["-tags", maybe_tags.strip()])
    if race:
        args.append("-race")
    if serial:
        args.append("-p=1")
    args.append(package)
    records = parse_json_stream(run_go(args, root, env))
    standard_paths: set[str] = set()
    source_digests: dict[str, str | None] = {}
    record_sources: dict[int, str | None] = {}
    for record in records:
        import_path = normalize_import(str(record.get("ImportPath", "")))
        if record.get("Standard") is True:
            standard_paths.add(import_path)
            continue
        digest = source_digest(record)
        record_sources[id(record)] = digest
        if import_path in source_digests and source_digests[import_path] != digest:
            source_digests[import_path] = None
        else:
            source_digests[import_path] = digest
    requested = package
    parsed: list[VariantRecord] = []
    for record in records:
        matches = record.get("Match") or []
        base = normalize_import(str(record.get("ImportPath", "")))
        if package in matches and not record.get("ForTest") and not base.endswith(".test"):
            requested = base
        if record.get("Standard") is True:
            continue
        owner, import_path, variant = variant_kind(record)
        build_id, identity, size = export_metadata(record)
        parsed.append(
            VariantRecord(
                import_path=import_path,
                owner=owner,
                variant=variant,
                for_test=str(record.get("ForTest") or ""),
                build_id=build_id,
                export_identity=identity,
                export_bytes=size,
                source_digest=record_sources.get(id(record)),
                dependency_digest=dependency_digest(record, source_digests, standard_paths),
            )
        )
    return parsed, requested


def metadata_matches(left: dict, right: dict) -> bool:
    if not left.get("available") or not right.get("available"):
        return False
    return all(left.get(field) == right.get(field) for field in METADATA_FIELDS)


def classify_pair(
    left: VariantRecord | None,
    right: VariantRecord | None,
    left_meta: dict,
    right_meta: dict,
) -> str:
    if left is None or right is None:
        return "unknown"
    if not left_meta.get("available") or not right_meta.get("available"):
        return "unknown"
    if left.source_digest is None or right.source_digest is None:
        return "unknown"
    if (
        not left.build_id
        or not right.build_id
        or left.export_identity is None
        or right.export_identity is None
        or left.export_bytes is None
        or right.export_bytes is None
    ):
        return "unknown"
    field_differences = [
        field for field in METADATA_FIELDS if left_meta.get(field) != right_meta.get(field)
    ]
    source_changed = left.source_digest != right.source_digest
    if len(field_differences) > 1 or (field_differences and source_changed):
        return "unknown"
    if field_differences:
        return CAUSE_BY_FIELD[field_differences[0]]
    if source_changed:
        return "source_changed"
    if left.build_id == right.build_id:
        if left.export_identity == right.export_identity and left.export_bytes == right.export_bytes:
            return "identical"
        return "duplicate_export"
    if (
        left.dependency_digest is None
        or right.dependency_digest is None
        or left.dependency_digest != right.dependency_digest
    ):
        return "unknown"
    return "path_difference"


def compare_sides(
    left_records: list[VariantRecord],
    right_records: list[VariantRecord],
    left_meta: dict,
    right_meta: dict,
    requested: str,
) -> dict:
    left_map: dict[tuple[str, str, str], VariantRecord] = {}
    right_map: dict[tuple[str, str, str], VariantRecord] = {}
    for record in left_records:
        left_map.setdefault(record.key, record)
    for record in right_records:
        right_map.setdefault(record.key, record)
    keys = sorted(set(left_map) | set(right_map))
    pairs = {key: (left_map.get(key), right_map.get(key)) for key in keys}
    causes = {key: classify_pair(*pairs[key], left_meta, right_meta) for key in keys}

    export_sizes: dict[str, int] = {}
    export_causes: dict[str, set[str]] = {}
    for key, (left, right) in pairs.items():
        cause = causes[key]
        for record in (left, right):
            if record is None or record.export_identity is None or record.export_bytes is None:
                continue
            export_sizes.setdefault(record.export_identity, record.export_bytes)
            export_causes.setdefault(record.export_identity, set()).add(cause)
    cause_bytes = {cause: 0 for cause in CAUSES}
    cause_counts = {cause: 0 for cause in CAUSES}
    for identity, size in export_sizes.items():
        known = export_causes.get(identity) or {"unknown"}
        cause = next(iter(known)) if len(known) == 1 else "unknown"
        cause_bytes[cause] += size
        cause_counts[cause] += 1

    own_variants = []
    for key, (left, right) in pairs.items():
        representative = left or right
        if representative is None:
            continue
        owner = representative.owner
        import_path = representative.import_path
        if owner != requested and import_path != requested and not import_path.startswith(requested + "_test"):
            continue
        identities = {
            record.export_identity
            for record in (left, right)
            if record is not None and record.export_identity is not None
        }
        size = sum(export_sizes.get(identity, 0) for identity in identities if identity in export_sizes)
        build_ids = sorted(
            {
                short_build_id(record.build_id)
                for record in (left, right)
                if record is not None and record.build_id
            }
        )
        own_variants.append(
            {
                "import_path": import_path,
                "variant": representative.variant,
                "bytes": size,
                "build_ids": build_ids or ["unknown"],
                "cause": causes[key],
            }
        )
    largest = []
    for key, (left, right) in pairs.items():
        representative = left or right
        if representative is None:
            continue
        identities = {
            record.export_identity
            for record in (left, right)
            if record is not None and record.export_identity is not None
        }
        size = sum(export_sizes.get(identity, 0) for identity in identities if identity in export_sizes)
        build_ids = sorted(
            {
                short_build_id(record.build_id)
                for record in (left, right)
                if record is not None and record.build_id
            }
        )
        largest.append(
            {
                "import_path": representative.import_path,
                "variant": representative.variant,
                "bytes": size,
                "build_ids": build_ids or ["unknown"],
                "cause": causes[key],
            }
        )
    largest.sort(key=lambda item: (-item["bytes"], item["import_path"], item["variant"]))
    return {
        "requested": requested,
        "graph_variants": len(keys),
        "unique_exports": len(export_sizes),
        "artifact_bytes": sum(export_sizes.values()),
        "cause_counts": cause_counts,
        "cause_bytes": cause_bytes,
        "own_variants": sorted(own_variants, key=lambda item: (item["import_path"], item["variant"])),
        "largest": largest[:5],
        "export_sizes": export_sizes,
        "metadata_matched": metadata_matches(left_meta, right_meta),
    }


def format_report(
    sections: list[dict],
    left_meta: dict,
    right_meta: dict,
) -> str:
    lines: list[str] = []
    if metadata_matches(left_meta, right_meta):
        lines.append("metadata: matched")
    elif left_meta.get("available") and right_meta.get("available"):
        fields = [
            field for field in METADATA_FIELDS if left_meta.get(field) != right_meta.get(field)
        ]
        lines.append("metadata: differs (" + ", ".join(fields) + ")")
    else:
        lines.append("metadata: unknown")
    global_sizes: dict[str, int] = {}
    for section in sections:
        lines.append(f"package {section['requested']}")
        lines.append(
            f"  graph variants={section['graph_variants']} "
            f"unique_exports={section['unique_exports']} artifact_bytes={section['artifact_bytes']}"
        )
        cause_parts = [
            f"{cause}={section['cause_bytes'][cause]}"
            for cause in CAUSES
            if section["cause_counts"][cause]
        ]
        lines.append("  causes " + (" ".join(cause_parts) if cause_parts else "none"))
        lines.append(f"  variants={len(section['own_variants'])}")
        for variant in section["own_variants"]:
            lines.append(
                "  variant "
                f"{variant['import_path']} {variant['variant']} bytes={variant['bytes']} "
                f"build_ids={','.join(variant['build_ids'])} cause={variant['cause']}"
            )
        for entry in section["largest"]:
            lines.append(
                "  largest "
                f"{entry['import_path']} {entry['variant']} bytes={entry['bytes']} "
                f"build_ids={','.join(entry['build_ids'])} cause={entry['cause']}"
            )
        global_sizes.update(section["export_sizes"])
    lines.append(
        f"unique exports={len(global_sizes)} artifact_bytes={sum(global_sizes.values())}"
    )
    return "\n".join(lines) + "\n"


def compare_worktrees(
    left: str,
    right: str,
    packages: list[str],
    tags: str,
    race: bool,
    serial: bool,
    left_tags: str | None = None,
    right_tags: str | None = None,
) -> str:
    left_root = os.path.abspath(left)
    right_root = os.path.abspath(right)
    env = dict(os.environ)
    effective_left_tags = left_tags if left_tags is not None else tags
    effective_right_tags = right_tags if right_tags is not None else tags
    left_meta = collect_metadata(left_root, effective_left_tags, race, env)
    right_meta = collect_metadata(right_root, effective_right_tags, race, env)
    sections = []
    for package in packages:
        left_records, left_requested = collect_records(
            left_root, package, effective_left_tags, race, serial, env
        )
        right_records, right_requested = collect_records(
            right_root, package, effective_right_tags, race, serial, env
        )
        requested = left_requested or right_requested
        sections.append(
            compare_sides(left_records, right_records, left_meta, right_meta, requested)
        )
    return format_report(sections, left_meta, right_meta)


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="go-cache-variants.py",
        description=(
            f"{WARNING}. Compare matched Go package export variants between two "
            "authorized worktrees without printing paths, flags or environment values."
        ),
        epilog=(
            "Pass one package at a time (or use --serial) to bound export work. "
            "The shared Go build cache is read through go list -export and never cleared."
        ),
    )
    parser.add_argument("--left", required=True, help="first controlled worktree backend module root")
    parser.add_argument("--right", required=True, help="second controlled worktree backend module root")
    parser.add_argument("--tags", default="", help="common build tags applied to both sides")
    parser.add_argument("--race", action="store_true", help="compare race-enabled variants")
    parser.add_argument("--serial", action="store_true", help="pass -p=1 to bound local export work")
    parser.add_argument("--left-tags", default=None, help=argparse.SUPPRESS)
    parser.add_argument("--right-tags", default=None, help=argparse.SUPPRESS)
    parser.add_argument("packages", nargs="+", help="Go package patterns to sample")
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    print(WARNING, file=sys.stderr)
    try:
        report = compare_worktrees(
            args.left,
            args.right,
            args.packages,
            args.tags,
            args.race,
            args.serial,
            args.left_tags,
            args.right_tags,
        )
    except VariantError as error:
        print(f"go-cache-variants: {error}", file=sys.stderr)
        return 2
    sys.stdout.write(report)
    return 0


if __name__ == "__main__":
    sys.exit(main())
