#!/usr/bin/env python3

import json
import tempfile
import unittest
from pathlib import Path

from sso_editor_clock_overlay import FIXED_TIME, create_overlay, patch_editor_source


SOURCE = """package store

import "time"

func (r *sqliteRepository) ensureDefaults() {
	now := time.Now().UTC()
}

func (r *sqliteRepository) UpsertEditors() {
	editor.UpdatedAt = time.Now().UTC()
}

func (r *sqliteRepository) UpdateEditor() {
	editor.UpdatedAt = time.Now().UTC()
}
"""


class EditorClockOverlayTest(unittest.TestCase):
    def test_patches_only_default_seed_timestamps(self) -> None:
        patched = patch_editor_source(SOURCE)

        self.assertIn(f"now := {FIXED_TIME}", patched)
        self.assertIn(f"editor.UpdatedAt = {FIXED_TIME}", patched)
        self.assertIn(
            "func (r *sqliteRepository) UpdateEditor() {\n"
            "\teditor.UpdatedAt = time.Now().UTC()",
            patched,
        )

    def test_rejects_unexpected_seed_source_shape(self) -> None:
        with self.assertRaisesRegex(ValueError, "expected one"):
            patch_editor_source(SOURCE.replace("now := time.Now().UTC()", "now := time.Time{}"))

    def test_writes_an_exact_go_overlay_mapping(self) -> None:
        with tempfile.TemporaryDirectory() as temporary_dir:
            root = Path(temporary_dir)
            source = root / "sqlite.go"
            output = root / "overlay"
            source.write_text(SOURCE, encoding="utf-8")

            overlay_source, overlay_path = create_overlay(source, output)

            overlay = json.loads(overlay_path.read_text(encoding="utf-8"))
            self.assertEqual(
                overlay,
                {"Replace": {str(source.resolve()): str(overlay_source.resolve())}},
            )
            self.assertEqual(overlay_source.read_text(encoding="utf-8"), patch_editor_source(SOURCE))


if __name__ == "__main__":
    unittest.main()
