"""Exercise plan policy against real index and commit snapshots."""

import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from git_fixture import git_fixture_env

ROOT = Path(__file__).resolve().parents[1]
PLANS = Path("docs/plans/demo/evidence")


class PlanArtifacts(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        self.env = git_fixture_env()
        self.git("init", "-q")
        self.git("config", "user.name", "Fixture")
        self.git("config", "user.email", "fixture@example.invalid")
        (self.repo / PLANS).mkdir(parents=True)
        shutil.copy(ROOT / ".gitignore", self.repo)

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.repo, env=self.env, text=True).strip()

    def lint(self, *args, fails=False):
        result = subprocess.run(
            [sys.executable, ROOT / "scripts/lint-plan-artifacts.py", *args],
            cwd=self.repo, env=self.env, text=True, capture_output=True,
        )
        self.assertEqual(result.returncode != 0, fails, result.stderr)
        return result.stderr

    # @covers AC-PLATFORM-PLAN-ARTIFACTS-001.1, AC-PLATFORM-PLAN-ARTIFACTS-001.2
    def test_staged_snapshot_and_boundaries(self):
        folder = self.repo / PLANS
        bad = {
            "screen shot.PnG": b"placeholder",
            "trace.zip": b"archive",
            "drawing.txt": b'<?xml version="1.0"?>\n<svg/>',
            "capture.dat": b"GIF89a...",
            "dump.json": b"x" * 1048577,
            "raw\nfile": b"\x00",
            "other": b"\xff",
        }
        for name, data in bad.items():
            (folder / name).write_bytes(data)
        (folder / "plan.md").write_bytes(b"```mermaid\n```\n".ljust(1048576))
        (folder / "proof").symlink_to("plan.md")
        self.git("add", "-f", "docs")
        (folder / "dump.json").write_text("{}")
        errors = self.lint("--staged", fails=True)
        for name in [*bad, "proof"]:
            self.assertIn(name.replace("\n", "\\n"), errors)
        self.assertNotIn("plan.md", errors)
        self.assertIn("1048576", errors)
        for name in [*bad, "proof"]:
            (folder / name).unlink()
        self.git("add", "-u")
        (folder / "plan.md").write_bytes(b"\0")
        self.lint("--staged")

    # @covers AC-PLATFORM-PLAN-ARTIFACTS-001.2
    def test_legacy_files_and_queue_range(self):
        for name in ["keep.png", "edit.svg", "delete.mp4"]:
            (self.repo / PLANS / name).write_text("legacy")
        (self.repo / "docs/public").mkdir()
        (self.repo / "docs/public/photo.png").write_text("outside")
        self.git("add", "-f", "docs")
        self.git("commit", "-qm", "base")
        base = self.git("rev-parse", "HEAD")
        (self.repo / PLANS / "delete.mp4").unlink()
        (self.repo / PLANS / "edit.svg").write_text("changed")
        self.git("mv", "docs/public/photo.png", str(PLANS / "photo.png"))
        self.git("commit", "-qam", "first change")
        (self.repo / "docs/public/other.png").write_bytes(b"\0")
        self.git("add", "-f", "docs/public")
        self.git("commit", "-qm", "second change")
        errors = self.lint("--base", base, fails=True)
        self.assertIn("photo.png", errors)
        self.assertIn("edit.svg", errors)
        self.assertNotIn("keep.png", errors)
        self.assertNotIn("delete.mp4", errors)
        self.git("rm", "-q", str(PLANS / "photo.png"), str(PLANS / "edit.svg"))
        self.git("commit", "-qm", "remove evidence")
        self.lint("--base", base)
        self.lint("--base", "0" * 40, fails=True)

    # @covers AC-PLATFORM-PLAN-ARTIFACTS-001.3
    def test_ordinary_staging(self):
        for name in ["clip.MOV", "video.webm", "archive.tar.gz", "image.SVG", "results.json"]:
            (self.repo / PLANS / name).touch()
        self.git("add", "docs")
        self.assertEqual(self.git("ls-files"), str(PLANS / "results.json"))

    # @covers AC-PLATFORM-PLAN-ARTIFACTS-001.2
    def test_precommit_checks_symlink_and_submodule_snapshots(self):
        if shutil.which("pre-commit") is None:
            config = (ROOT / ".pre-commit-config.yaml").read_text()
            block = config.split("- id: plan-artifacts", 1)[1].split("\n      - id:", 1)[0]
            self.assertIn("always_run: true", block)
            return

        folder = self.repo / PLANS
        shutil.copy(ROOT / ".pre-commit-config.yaml", self.repo)
        (self.repo / "scripts").mkdir()
        shutil.copy(ROOT / "scripts/lint-plan-artifacts.py", self.repo / "scripts")

        (folder / "target.md").write_text("target")
        (folder / "link.md").symlink_to("target.md")
        self.git("add", "-f", "docs")
        result = subprocess.run(
            ["pre-commit", "run", "plan-artifacts", "--config", ".pre-commit-config.yaml"],
            cwd=self.repo, env=self.env, text=True, capture_output=True,
        )
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("link.md", result.stdout + result.stderr)

        self.git("rm", "-q", "-r", "--cached", "docs")
        oid = subprocess.check_output(
            ["git", "hash-object", "-w", "--stdin"], cwd=self.repo, env=self.env,
            input=b"submodule fixture",
        ).decode().strip()
        self.git("update-index", "--add", "--cacheinfo", f"160000,{oid},{PLANS}/module")
        result = subprocess.run(
            ["pre-commit", "run", "plan-artifacts", "--config", ".pre-commit-config.yaml"],
            cwd=self.repo, env=self.env, text=True, capture_output=True,
        )
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("module", result.stdout + result.stderr)


if __name__ == "__main__":
    unittest.main()
