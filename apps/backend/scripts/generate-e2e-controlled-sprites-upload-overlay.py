#!/usr/bin/env python3
"""Generate the test-only Go overlay used by the Sprite upload E2E backend."""

from __future__ import annotations

import argparse
import json
from pathlib import Path


HOOK = (
    "\tif handled, result := p.prepareE2EControlledSpritesUpload(ctx, req, onProgress); "
    "handled && !result.Success {\n"
    "\t\treturn result, nil\n"
    "\t}\n"
)
ANCHOR = "\tstart := time.Now()\n\tvar steps []PrepareStep\n"


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output-dir", type=Path, required=True)
    args = parser.parse_args()

    backend_dir = Path(__file__).resolve().parents[1]
    package_dir = backend_dir / "internal/agent/runtime/lifecycle"
    source_path = package_dir / "env_preparer_local.go"
    helper_path = backend_dir / "e2e/controlled_sprites_upload_overlay.go.in"
    virtual_helper_path = package_dir / "e2e_controlled_sprites_upload_overlay.go"
    generated_source_path = args.output_dir.resolve() / "env_preparer_local.go"
    overlay_path = args.output_dir.resolve() / "overlay.json"

    if virtual_helper_path.exists():
        raise SystemExit(f"overlay helper target must remain absent from production: {virtual_helper_path}")
    source = source_path.read_text()
    if source.count(ANCHOR) != 1:
        raise SystemExit("expected the LocalPreparer timing anchor exactly once")
    generated_source = source.replace(ANCHOR, HOOK + ANCHOR, 1)

    args.output_dir.mkdir(parents=True, exist_ok=True)
    generated_source_path.write_text(generated_source)
    overlay = {
        "Replace": {
            str(source_path.resolve()): str(generated_source_path),
            str(virtual_helper_path.resolve()): str(helper_path.resolve()),
        }
    }
    overlay_path.write_text(json.dumps(overlay, indent=2) + "\n")

    print(f"generated_source={generated_source_path}")
    print(f"overlay={overlay_path}")
    print(f"overlay_helper={helper_path.resolve()}")
    print("production_behavior_changes=0")


if __name__ == "__main__":
    main()
