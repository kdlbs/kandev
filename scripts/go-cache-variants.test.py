#!/usr/bin/env python3
"""Exercise the opt-in Go cache variant comparison diagnostic."""

import importlib.util
import os
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "go-cache-variants.py"
BUILD_HASH = re.compile(r"sha256:[0-9a-f]{12}")


def load_variants_module():
    spec = importlib.util.spec_from_file_location("go_cache_variants", SCRIPT)
    if spec is None or spec.loader is None:
        raise RuntimeError("unable to load go-cache-variants.py")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def cache_size(root: Path) -> int:
    total = 0
    for path in root.rglob("*"):
        try:
            if path.is_file():
                total += path.stat().st_size
        except OSError:
            continue
    return total


class VariantTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="go variants ")
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.cache = self.root / "private-cache"
        self.cache.mkdir()
        self.left = self.root / "left-tree"
        self.right = self.root / "right-tree"
        self.write_tree(self.left, shared="same", package="same")
        self.write_tree(self.right, shared="same", package="same")
        self.env = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
        self.env.update(
            {
                "GOFLAGS": "-trimpath -tags=secretfixturetag",
                "GOENV": "off",
                "GOCACHE": str(self.cache),
            }
        )
        self.env.pop("GOWORK", None)

    def write_tree(self, root: Path, *, shared: str, package: str):
        files = {
            "go.mod": "module example.com/variants\n\ngo 1.24\n",
            "shared/shared.go": (
                "package shared\n\n"
                f'func Value() string {{ return "{shared}" }}\n'
            ),
            "p/p.go": (
                "package p\n\n"
                'import "example.com/variants/shared"\n\n'
                f'func Value() string {{ return "{package}" + shared.Value() }}\n'
            ),
            "q/q.go": (
                "package q\n\n"
                'import "example.com/variants/shared"\n\n'
                "func Value() string { return shared.Value() }\n"
            ),
        }
        for relative, content in files.items():
            target = root / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(content, encoding="utf-8")

    def run_cli(self, *args: str):
        return subprocess.run(
            ["python3", str(SCRIPT), *args],
            cwd=ROOT,
            env=self.env,
            text=True,
            capture_output=True,
        )

    def assert_private_output(self, text: str):
        for forbidden in (
            str(self.root),
            str(self.left),
            str(self.right),
            "-trimpath",
            "secretfixturetag",
            "alpha-tag",
            "beta-tag",
        ):
            self.assertNotIn(forbidden, text)

    def test_compare(self):
        identical = self.run_cli("--left", str(self.left), "--right", str(self.right), "./p")
        self.assertEqual(identical.returncode, 0, identical.stdout + identical.stderr)
        self.assertIn("warning:", identical.stderr)
        self.assertIn("compile", identical.stderr)
        self.assertIn("metadata: matched", identical.stdout)
        self.assertIn("package example.com/variants/p", identical.stdout)
        self.assertIn("cause=identical", identical.stdout)
        self.assertRegex(identical.stdout, BUILD_HASH)
        self.assert_private_output(identical.stdout)

        both = self.run_cli(
            "--left", str(self.left), "--right", str(self.right), "--serial", "./p", "./q"
        )
        self.assertEqual(both.returncode, 0, both.stdout + both.stderr)
        self.assertIn("package example.com/variants/p", both.stdout)
        self.assertIn("package example.com/variants/q", both.stdout)
        self.assertIn("unique exports=", both.stdout)
        self.assert_private_output(both.stdout)

        self.write_tree(self.right, shared="same", package="changed")
        changed = self.run_cli("--left", str(self.left), "--right", str(self.right), "./p")
        self.assertEqual(changed.returncode, 0, changed.stdout + changed.stderr)
        self.assertIn("source_changed=", changed.stdout)
        self.assertIn("cause=source_changed", changed.stdout)
        self.assertNotRegex(changed.stdout, r"cause=identical[^\n]*changed")
        self.assert_private_output(changed.stdout)

        self.write_tree(self.right, shared="dependency-change", package="same")
        dependency_changed = self.run_cli(
            "--left", str(self.left), "--right", str(self.right), "./p"
        )
        self.assertEqual(
            dependency_changed.returncode, 0,
            dependency_changed.stdout + dependency_changed.stderr,
        )
        self.assertIn("cause=unknown", dependency_changed.stdout)
        self.assertNotIn("path_difference=", dependency_changed.stdout)
        self.assertNotIn("cause=path_difference", dependency_changed.stdout)
        self.assert_private_output(dependency_changed.stdout)

        tags = self.run_cli(
            "--left",
            str(self.left),
            "--right",
            str(self.right),
            "--left-tags",
            "alpha-tag",
            "--right-tags",
            "beta-tag",
            "./p",
        )
        self.assertEqual(tags.returncode, 0, tags.stdout + tags.stderr)
        self.assertIn("metadata: differs (tags)", tags.stdout)
        self.assertIn("tags_differ=", tags.stdout)
        self.assertIn("cause=tags_differ", tags.stdout)
        self.assert_private_output(tags.stdout)

        help_result = subprocess.run(
            ["python3", str(SCRIPT), "--help"],
            cwd=ROOT,
            env=self.env,
            text=True,
            capture_output=True,
        )
        self.assertEqual(help_result.returncode, 0, help_result.stderr)
        self.assertIn("compile", help_result.stdout)
        self.assertLess(cache_size(self.cache), 1 << 30, "fixture cache exceeded 1 GiB budget")

    def test_failures_do_not_expose_paths_or_environment(self):
        missing = self.run_cli(
            "--left", str(self.root / "missing"), "--right", str(self.right), "./p"
        )
        self.assertEqual(missing.returncode, 2)
        self.assertRegex(missing.stderr.lower(), r"unable|failed")
        self.assert_private_output(missing.stdout + missing.stderr)

        env = dict(self.env)
        env["GOFLAGS"] = "-trimpath -toolexec=private.caller.wrapper secretfixturetag"
        malformed = subprocess.run(
            ["python3", str(SCRIPT), "--left", str(self.left), "--right", str(self.right), "./p"],
            cwd=ROOT,
            env=env,
            text=True,
            capture_output=True,
        )
        self.assertEqual(malformed.returncode, 2)
        self.assertIn("failed", malformed.stderr.lower())
        self.assert_private_output(malformed.stdout + malformed.stderr)
        self.assertNotIn("private.caller.wrapper", malformed.stderr)

    def test_synthetic_causes_and_deduplication(self):
        module = load_variants_module()

        def record(import_path, variant, *, source, build, identity, size=100, deps="deps"):
            return module.VariantRecord(
                import_path=import_path,
                owner=import_path,
                variant=variant,
                for_test="",
                build_id=build,
                export_identity=identity,
                export_bytes=size,
                source_digest=source,
                dependency_digest=deps,
            )

        meta = {
            "available": True,
            "toolchain": "go1.26.0",
            "arch": "linux/amd64",
            "flags": "-trimpath",
            "tags": "alpha-tag",
            "race": False,
        }
        left = [
            record("example.com/variants/p", "normal", source="src", build="id-a", identity="1:2"),
            record("example.com/variants/dep", "normal", source="dep", build="id-b", identity="1:2"),
        ]
        right = list(left)
        section = module.compare_sides(left, right, meta, meta, "example.com/variants/p")
        self.assertEqual(section["unique_exports"], 1)
        self.assertEqual(section["artifact_bytes"], 100)
        self.assertEqual(section["cause_counts"]["identical"], 1)
        self.assertEqual(section["cause_bytes"]["identical"], 100)

        tags_meta = dict(meta, tags="beta-tag")
        tag_section = module.compare_sides(
            [record("example.com/variants/p", "normal", source="s", build="a", identity="1:1")],
            [record("example.com/variants/p", "normal", source="s", build="a", identity="1:1")],
            meta,
            tags_meta,
            "example.com/variants/p",
        )
        self.assertEqual(tag_section["own_variants"][0]["cause"], "tags_differ")

        missing_source = module.compare_sides(
            [record("example.com/variants/p", "normal", source="s", build="a", identity="1:1")],
            [record("example.com/variants/p", "normal", source=None, build="a", identity="1:1")],
            meta,
            meta,
            "example.com/variants/p",
        )
        self.assertEqual(missing_source["own_variants"][0]["cause"], "unknown")
        missing_meta = dict(meta, available=False)
        unavailable = module.compare_sides(
            [record("example.com/variants/p", "normal", source="s", build="a", identity="1:1")],
            [record("example.com/variants/p", "normal", source="s", build="a", identity="1:1")],
            meta,
            missing_meta,
            "example.com/variants/p",
        )
        self.assertEqual(unavailable["own_variants"][0]["cause"], "unknown")

        path_difference = module.compare_sides(
            [record("example.com/variants/p", "normal", source="s", build="a", identity="1:1")],
            [record("example.com/variants/p", "normal", source="s", build="b", identity="2:2")],
            meta,
            meta,
            "example.com/variants/p",
        )
        self.assertEqual(path_difference["own_variants"][0]["cause"], "path_difference")

        dependency_difference = module.compare_sides(
            [
                record(
                    "example.com/variants/p", "normal", source="s", build="a",
                    identity="1:1", deps="deps-a",
                )
            ],
            [
                record(
                    "example.com/variants/p", "normal", source="s", build="b",
                    identity="2:2", deps="deps-b",
                )
            ],
            meta,
            meta,
            "example.com/variants/p",
        )
        self.assertEqual(dependency_difference["own_variants"][0]["cause"], "unknown")
        missing_dependencies = module.compare_sides(
            [record("example.com/variants/p", "normal", source="s", build="a", identity="1:1")],
            [
                record(
                    "example.com/variants/p", "normal", source="s", build="b",
                    identity="2:2", deps=None,
                )
            ],
            meta,
            meta,
            "example.com/variants/p",
        )
        self.assertEqual(missing_dependencies["own_variants"][0]["cause"], "unknown")

        duplicate = module.compare_sides(
            [record("example.com/variants/p", "normal", source="s", build="a", identity="1:1")],
            [record("example.com/variants/p", "normal", source="s", build="a", identity="2:2")],
            meta,
            meta,
            "example.com/variants/p",
        )
        self.assertEqual(duplicate["own_variants"][0]["cause"], "duplicate_export")

        compound = module.compare_sides(
            [record("example.com/variants/p", "normal", source="one", build="a", identity="1:1")],
            [record("example.com/variants/p", "normal", source="two", build="b", identity="2:2")],
            meta,
            tags_meta,
            "example.com/variants/p",
        )
        self.assertEqual(compound["own_variants"][0]["cause"], "unknown")
        report = module.format_report([compound], meta, tags_meta)
        self.assertNotIn("alpha-tag", report)
        self.assertNotIn("beta-tag", report)
        self.assertNotIn("-trimpath", report)


if __name__ == "__main__":
    unittest.main()
