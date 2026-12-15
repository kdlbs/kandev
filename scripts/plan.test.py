import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
from handoff_fixture import HandoffFixture

ROOT = Path(__file__).resolve().parents[1]
PACKAGE = Path("docs/plans/example")


class HandoffTest(HandoffFixture):
    def test_planning_handoff(self):
        self.config["inputs"].append("future.py")
        self.package()
        self.assertEqual(self.handoff("plan")["action"], "ready")
        original = self.order.read_text()
        for token in ("specification_version: 1", "python3 source.py", "AC-TEST-001.1",
                      "system-design/pilot.md", "status: pending", "---"):
            with self.subTest(token=token):
                self.order.write_text(original.replace(token, "", 1))
                self.handoff("plan", ok=False)
        self.package()
        self.order.write_text(self.order.read_text().replace("status: pending", "status: cancelled"))
        self.handoff("plan", ok=False)
        self.package()
        self.manifest.unlink()
        self.handoff("plan", ok=False)

    def test_implementation_handoff(self):
        self.handoff(ok=False)
        self.package(done=True)
        self.assertEqual(self.handoff()["action"], "complete")
        helper = self.root / "helper file.py"
        helper.write_text("check")
        for step in ((), ("add", "."), ("commit", "-qm", "candidate")):
            if step:
                self.git(*step)
            self.assertIn(helper.name, str(self.handoff(ok=False)))
        self.config["inputs"].append(helper.name)
        self.package(done=True)
        self.handoff()
        helper.write_text("staged only")
        self.git("add", helper.name)
        helper.write_text("check")
        self.assertIn("partial staging", str(self.handoff(ok=False)))
        self.git("add", helper.name)
        helper.write_text("changed")
        self.assertIn("stale", str(self.handoff(ok=False)))
        self.package(done=True)
        self.order.write_text(self.order.read_text().replace("status: done", "status: completed"))
        self.handoff(ok=False)
        self.base = "missing-ref"
        self.package(done=True)
        self.handoff(ok=False)

    def test_rename_requires_declared_deletion(self):
        self.source.rename(self.root / "new.py")
        self.config["inputs"] = ["new.py"]
        self.package(done=True)
        self.assertIn("source.py", str(self.handoff(ok=False)))
        self.config["deleted"] = ["source.py"]
        self.package(done=True)
        self.handoff()
        self.source.write_text("restored")
        self.handoff(ok=False)

    def test_retained_failure(self):
        self.package(done=True)
        first = self.proof.with_name("first.txt")
        first.write_text("failed first run")
        path = first.relative_to(self.root).as_posix()
        text = self.order.read_text()
        original = text.split("```json\n")[-1].split("\n")[0]
        retry = json.loads(original)[0]
        failed = dict(retry, verdict="fail", evidence=[path], observed="still open",
                      sha256={path: hashlib.sha256(first.read_bytes()).hexdigest()})
        retry.update(attempt=2, resolution="fixed dismissal")
        self.order.write_text(text.replace(original, json.dumps([failed, retry])))
        self.assertIn(failed["sha256"][path], self.handoff()["implementation_hashes"])
        first.with_name("unrelated.txt").write_text("unrelated")
        self.assertIn("unrelated.txt", str(self.handoff(ok=False)))

    @unittest.skipIf(sys.platform == "win32", "requires POSIX mode bits")
    def test_executable_bit_invalidates_evidence(self):
        self.source.chmod(0o755)
        self.package(done=True)
        before = self.handoff()
        self.source.chmod(0o644)
        self.assertIn("stale", str(self.handoff(ok=False)))
        self.package(done=True)
        self.assertNotEqual(before["identity"], self.handoff()["identity"])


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

    def query(self, ok=True, *extra):
        result = subprocess.run([sys.executable, ROOT / "scripts/plan.py", "next", PACKAGE, "--json", *extra],
                                cwd=self.root, capture_output=True, text=True)
        self.assertEqual(result.returncode, 0 if ok else 1, result.stdout + result.stderr)
        return json.loads(result.stdout)

    def proof(self, name):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(b"fixture")
        return hashlib.sha256(path.read_bytes()).hexdigest()

    def test_legacy_prose_scenarios(self):
        self.edit(self.first, "## Results", "## Scenarios\nManual check.\n## Results")
        self.assertIsNone(self.query()["orders"][0]["digest"])

    def test_scenario_evidence(self):
        self.edit(self.first, "status: pending", "status: pending\nspecification_version: 1")
        scenario = dict(id="reload", ac=["AC-TEST-001.1"], owner="qa", setup="seed",
                        action="reload", expected="one card", check="browser", surfaces=["phone"])
        self.edit(self.first, "## Results", "## Scenarios\n```json\n" +
                  json.dumps(dict(version=1, inputs=["ui", str(PACKAGE / "plan.md"), str(self.first.relative_to(self.root))], scenarios=[scenario])) + "\n```\n## Results")
        source = self.root / "ui"
        source.write_text("before")
        order = self.query()["orders"][0]
        self.assertFalse(order["can_finish"])
        self.edit(self.first, "status: pending", "status: done")
        self.edit(self.path / "plan.md", "[ ] [01", "[x] [01")
        self.query(False)
        result = dict(id="reload", attempt=1, observed="one card", evidence=["run/1"],
                      verdict="pass", revision="1234567", digest=order["digest"])
        self.edit(self.first, "Observed.", "```json\n" + json.dumps([result]) + "\n```")
        self.query(False)
        result["sha256"] = {name: self.proof(name) for name in ["run/1", "phone.png"]}
        result["review"] = {"phone": dict(capture="phone.png", simplicity="single step",
                                          visual="clear spacing", simplicity_verdict="pass", visual_verdict="pass")}
        self.edit(self.first, self.first.read_text().split("```json\n")[-1].split("\n")[0], json.dumps([result]))
        self.assertEqual(self.query()["eligible"], ["02-work-orders"])
        for kind in ("requirements", "system-design"):
            with self.subTest(kind=kind):
                linked = self.root / "docs/specs/platform" / kind / "example.md"
                original = linked.read_text()
                try:
                    linked.write_text(original.replace("---\n", "---\nstatus: approved\n", 1))
                    self.assertEqual(self.query()["eligible"], ["02-work-orders"])
                    linked.write_text(original.replace("Works.", "Changed behavior."))
                    self.assertIn("reload: stale", str(self.query(False)))
                finally:
                    linked.write_text(original)
        (self.root / "phone.png").unlink()
        self.assertIn("missing proof", str(self.query(False)))
        self.proof("phone.png")
        (self.root / "run/1").write_text("changed")
        self.assertIn("changed proof", str(self.query(False)))
        self.proof("run/1")
        source.write_text("after")
        self.assertIn("stale", str(self.query(False)))

    def test_transitive_gates(self):
        other = self.path.parent / "other"
        shutil.copytree(self.path, other)
        self.edit(self.second, '"01-visual-review"', '"../other/task-01-visual-review.md"')
        self.edit(other / self.first.name, "status: pending", "status: done")
        self.assertIn("checklist", str(self.query(False)))

    def test_continuation(self):
        self.edit(self.second, "status: pending", "status: in_progress")
        self.edit(self.second, "## Results", "## Resume\nNext: reload\n## Results")
        self.assertEqual(self.query()["eligible"], ["01-visual-review"])
        self.edit(self.first, "status: pending", "status: paused\npause_reason: review")
        self.assertEqual(self.query()["eligible"], [])
        self.assertEqual(self.query()["action"], "blocked")
        self.edit(self.first, "status: paused", "status: done")
        self.edit(self.path / "plan.md", "[ ] [01", "[x] [01")
        self.assertEqual(self.query()["next"], "02-work-orders")
        limited = self.query(True, "--only", "01-visual-review")
        self.assertEqual(limited["action"], "complete")
        self.assertIsNone(limited["next"])
        self.assertEqual(self.query(False, "--only", "unknown")["action"], "invalid")
        self.edit(self.second, "status: in_progress", "status: done")
        self.edit(self.path / "plan.md", "[ ] [02", "[x] [02")
        self.assertEqual(self.query()["action"], "complete")

    def test_versioned_checkpoint_and_retries(self):
        self.edit(self.first, "status: pending", "status: paused\nspecification_version: 1\npause_reason: review")
        self.assertIn("Scenarios", str(self.query(False)))
        scenario = dict(id="read", owner="01-visual-review", setup="seed", action="load",
                        expected="one", check="probe", ac=["AC-TEST-001.1"], surfaces=[])
        contract = dict(version=1, inputs=["new-file"], scenarios=[scenario])
        self.edit(self.first, "## Results", "## Scenarios\n```json\n" + json.dumps(contract) + "\n```\n## Results")
        self.assertIn("Resume", str(self.query(False)))
        checkpoint = dict(progress="seed", files="new-file", evidence="failed probe", remaining="load", next="repair")
        self.edit(self.first, "## Results", "## Resume\n```json\n" + json.dumps(checkpoint) + "\n```\n## Results")
        self.assertIn("missing input", str(self.query()))
        (self.root / "new-file").write_text("fixed")
        self.edit(self.first, "status: paused", "status: in_progress")
        order = self.query()["orders"][0]
        self.assertEqual(order["state"], "resumable")
        failure = dict(id="read", attempt=1, observed="missing", evidence=["run/1"],
                       verdict="fail", revision="1234567", digest=order["digest"])
        result = dict(failure, attempt=2, observed="one", verdict="pass", evidence=["run/2"],
                      sha256={"run/2": self.proof("run/2")})
        self.edit(self.first, "Observed.", "```json\n" + json.dumps([failure, result]) + "\n```")
        self.assertIn("resolution", str(self.query(False)))
        self.edit(self.first, '"attempt": 2', '"attempt": 2, "resolution": "fixed seed"')
        self.assertTrue(self.query()["orders"][0]["can_finish"])
        self.edit(self.first, '"attempt": 2', '"attempt": 1')
        self.assertIn("duplicate", str(self.query(False)))

    def test_symlink_and_query_purity(self):
        outside = self.root / "outside.md"
        self.first.rename(outside)
        self.first.symlink_to(outside)
        original = {p: p.read_bytes() for p in self.root.rglob("*") if p.is_file()}
        self.assertTrue(self.query(False)["errors"])
        self.assertEqual(original, {p: p.read_bytes() for p in self.root.rglob("*") if p.is_file()})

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
