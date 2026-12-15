import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
PACKAGE = Path("docs/plans/example")


class PlanTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.path = self.root / PACKAGE
        self.path.mkdir(parents=True)
        specs = self.root / "docs/specs/platform"
        for kind in ["requirements", "system-design"]:
            folder = specs / kind
            folder.mkdir(parents=True)
            (folder / "example.md").write_text(
                "---\nrequirements: [REQ-TEST-001]\n---\n"
                "### REQ-TEST-001: Example\n- **AC-TEST-001.1:** Works.\n"
            )
        common = ("requirements: [REQ-TEST-001]\n"
                  "system_design: [../../specs/platform/system-design/example.md]\n")
        names = ["01-visual-review", "02-work-orders"]
        self.first, self.second = [self.path / f"task-{name}.md" for name in names]
        (self.path / "plan.md").write_text("---\n" + common + "---\n" + "".join(
            f"- [ ] [{name}](task-{name}.md)\n" for name in names
        ))
        for wave, name in enumerate(names, 1):
            deps = json.dumps(names[:wave - 1])
            (self.path / f"task-{name}.md").write_text(
                "---\n" + common + "plan: plan.md\nstatus: pending\n"
                "acceptance_criteria: [AC-TEST-001.1]\n"
                f"id: {name}\nwave: {wave}\ndepends_on: {deps}\n---\n## Results\nObserved.\n"
            )

    def edit(self, file, old, new):
        self.assertIn(old, file.read_text())
        file.write_text(file.read_text().replace(old, new))

    def query(self, ok=True):
        result = subprocess.run([sys.executable, ROOT / "scripts/plan.py", "next", PACKAGE, "--json"],
                                cwd=self.root, capture_output=True, text=True)
        self.assertEqual(result.returncode, 0 if ok else 1, result.stdout + result.stderr)
        return json.loads(result.stdout)

    def test_resolution(self):
        self.assertEqual(self.query()["orders"][1]["state"], "blocked")
        self.edit(self.second, "depends_on:", "finishes_after:")
        order = self.query()["orders"][1]
        self.assertEqual(order["state"], "ready")
        self.assertEqual(order["finish_blockers"], ["01-visual-review"])
        self.edit(self.first, "status: pending", "status: cancelled")
        self.assertTrue(self.query()["orders"][1]["finish_blockers"])
        shutil.copytree(self.path, self.path.parent / "other")
        self.edit(self.second, '"01-visual-review"', '"../other/task-01-visual-review.md"')
        self.assertTrue(self.query()["orders"][1]["finish_blockers"])

    def test_split_design(self):
        requirement = self.root / "docs/specs/platform/requirements/example.md"
        renamed = requirement.rename(requirement.with_name("shared.md"))
        self.assertEqual(self.query()["orders"][0]["state"], "ready")
        self.edit(renamed, "### REQ-TEST-001", "### REQ-TEST-002")
        self.assertIn("unmapped", str(self.query(False)))

    def test_cycles(self):
        for ref in ['"02-work-orders"', '1', '"missing"', '"../../outside.md"']:
            with self.subTest(ref=ref):
                original = self.first.read_text()
                self.edit(self.first, "depends_on: []", f"depends_on: [{ref}]")
                self.assertTrue(self.query(False)["errors"])
                self.first.write_text(original)

    def test_completion(self):
        self.edit(self.first, "status: pending", "status: done")
        self.first.write_text(self.first.read_text().split("## Results")[0])
        self.edit(self.first, "001.1", "001.99")
        errors = " ".join(self.query(False)["errors"])
        for word in ["checklist", "Results", "001.99"]:
            self.assertIn(word, errors)

    def test_notes_are_not_results(self):
        self.edit(self.first, "Observed.", "\n## Notes\nNext milestone")
        for status in ("done", "cancelled"):
            self.edit(self.first, "status: pending", "status: " + status)
            self.assertIn("missing Results", str(self.query(False)))
            self.edit(self.first, "status: " + status, "status: pending")

    def test_interruption(self):
        self.edit(self.first, "status: pending", "status: in_progress")
        self.assertEqual(self.query()["orders"][0]["state"], "active")
        self.edit(self.first, "## Results", "## Resume\nNext: reload\n## Results")
        self.assertEqual(self.query()["orders"][0]["state"], "resumable")
        self.edit(self.first, "status: in_progress", "status: paused")
        self.assertIn("pause_reason", str(self.query(False)))
        self.edit(self.first, "status: paused", "status: paused\npause_reason: waiting on review")
        self.assertEqual(self.query()["orders"][0]["reason"], "waiting on review")

    def test_duplicate_dependency_field_cannot_bypass_blocker(self):
        self.edit(self.second, "depends_on:", "depends_on: []\ndepends_on:")
        self.assertIn("duplicate", str(self.query(False)))


if __name__ == "__main__":
    unittest.main()
