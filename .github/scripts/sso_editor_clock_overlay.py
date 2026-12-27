#!/usr/bin/env python3
"""Build a test-only source overlay for deterministic editor default timestamps."""

from __future__ import annotations

import argparse
import json
from pathlib import Path
from typing import Sequence


FIXED_TIME = "time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)"


def _replace_in_function(source: str, signature: str, old: str, new: str) -> str:
    start = source.find(signature)
    if start < 0 or source.find(signature, start + len(signature)) >= 0:
        raise ValueError(f"expected one function matching {signature!r}")
    end = source.find("\nfunc ", start + len(signature))
    if end < 0:
        end = len(source)
    function = source[start:end]
    if function.count(old) != 1:
        raise ValueError(f"expected one {old!r} in {signature!r}")
    return source[:start] + function.replace(old, new, 1) + source[end:]


def patch_editor_source(source: str) -> str:
    """Freeze only the timestamps written while seeding built-in editors."""
    source = _replace_in_function(
        source,
        "func (r *sqliteRepository) ensureDefaults(",
        "now := time.Now().UTC()",
        f"now := {FIXED_TIME}",
    )
    return _replace_in_function(
        source,
        "func (r *sqliteRepository) UpsertEditors(",
        "editor.UpdatedAt = time.Now().UTC()",
        f"editor.UpdatedAt = {FIXED_TIME}",
    )


def create_overlay(source_path: Path, output_dir: Path) -> tuple[Path, Path]:
    source_path = source_path.resolve(strict=True)
    output_dir.mkdir(parents=True, exist_ok=True)
    overlay_source = output_dir / "editors-store-fixed-time.go"
    overlay_path = output_dir / "editor-overlay.json"
    overlay_source.write_text(
        patch_editor_source(source_path.read_text()), encoding="utf-8"
    )
    overlay_path.write_text(
        json.dumps(
            {"Replace": {str(source_path): str(overlay_source.resolve())}},
            indent=2,
        )
        + "\n",
        encoding="utf-8",
    )
    return overlay_source, overlay_path


def main(argv: Sequence[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, required=True)
    args = parser.parse_args(argv)
    try:
        overlay_source, overlay_path = create_overlay(args.source, args.output_dir)
    except (OSError, ValueError) as error:
        parser.error(str(error))
    print(overlay_source)
    print(overlay_path)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
