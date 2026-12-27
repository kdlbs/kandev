import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

from handoff_fixture import HandoffFixture


class ReviewTest(HandoffFixture):
    def setUp(self):
        super().setUp()
        self.private = self.root / "private"
        self.private.mkdir()
        (self.root / ".git/info/exclude").write_text("/private/\n")
        self.report = self.private / "review.json"

    def artifact(self, name):
        path = self.private / name
        path.write_text("review " + name)
        return dict(path=str(path), sha256=hashlib.sha256(path.read_bytes()).hexdigest())

    def prepare(self, surfaces):
        self.scenario["surfaces"] = surfaces
        self.package(done=True)
        implementation = self.handoff()
        self.layouts = {
            key: dict(capture=self.artifact(key.replace("/", "-")), environment="emulated",
                      simplicity=dict(verdict="pass", reason="one tap"),
                      visual=dict(verdict="pass", reason="label fits"),
                      clipped=False, obstructed=False, reachable=True,
                      control_bottom=471, visible_bottom=544)
            for key in surfaces
        }
        self.case = dict(action="click Cancel", expected="closed", observed="closed",
                         verdict="pass", proof=self.artifact("flow"), layouts=self.layouts)
        self.data = dict(version=1, identity=implementation["identity"],
                         judgments={k: dict(verdict="pass", reason="confirmed by browser run")
                                    for k in ("correctness", "coverage", "regression", "evidence")},
                         orders={"01-check": {"cancel": self.case}},
                         probe=dict(order="01-check", scenario="cancel", action="press Escape",
                                    expected="draft retained", observed="title retained",
                                    verdict="pass", proof=self.artifact("escape")))

    def verify(self, ok=True):
        self.report.write_text(json.dumps(self.data))
        result = self.cli("review-handoff.py", self.folder, "--base", self.base,
                          "--report", self.report, ok=ok)
        self.assertEqual(result["action"], "approved" if ok else "blocked")
        return result

    def refresh_implementation_identity(self):
        order_text = self.order.read_text()
        order_prefix, result_section = order_text.split("## Results\n```json\n", 1)
        attempts = json.loads(result_section.split("\n```", 1)[0])
        manifest_text = self.manifest.read_text()
        self.order.write_text(order_prefix.replace("status: done", "status: in_progress", 1) +
                              "## Results\n")
        self.manifest.write_text(manifest_text.replace("[x]", "[ ]", 1))
        digest = self.cli("plan.py", "next", self.folder)["orders"][0]["digest"]
        for attempt in attempts:
            attempt["digest"] = digest
        self.order.write_text(order_prefix + "## Results\n```json\n" + json.dumps(attempts) + "\n```\n")
        self.manifest.write_text(manifest_text)
        return self.handoff()

    def prepare_carried_delivery(self, delivery_only=False):
        approval_review = dict(approved_by="planner", rationale="Independent hosted QA is assigned to Review",
                               scope="review")
        approval_delivery = dict(approved_by="planner", rationale="Preview hosting is assigned to Delivery",
                                 scope="delivery")
        scenarios = [
            dict(id="filesystem-linux", ac=["AC-TEST-001.1"], owner="01-check", setup="Linux filesystem fixture",
                 action="check startup, UID and permissions", expected="local startup is ready",
                 check="inspect fixture report", surfaces=[]),
            dict(id="filesystem-windows", ac=["AC-TEST-001.1"], owner="01-check", setup="Windows filesystem fixture",
                 action="check startup, UID and permissions", expected="local startup is ready",
                 check="inspect fixture report", surfaces=[]),
            dict(id="review-hosted", ac=["AC-TEST-001.1"], owner="01-check", setup="synthetic hosted QA record",
                 action="verify deployed preview", expected="reviewer confirms hosted preview",
                 check="inspect independent review report", surfaces=[], phase="review",
                 prerequisites=["hosted QA environment"], blocking_gate="review",
                 verification_kind="hosted", approval=approval_review),
            dict(id="hosted-preview", ac=["AC-TEST-001.1"], owner="01-check", setup="synthetic preview deployment",
                 action="open deployed preview", expected="preview renders", check="open hosted URL",
                 surfaces=[], phase="delivery", prerequisites=["preview environment"],
                 blocking_gate="delivery", verification_kind="hosted", approval=approval_delivery),
        ]
        if delivery_only:
            scenarios = scenarios[-1:]
        self.config = dict(version=1, inputs=["source.py"], scenarios=scenarios)
        frontmatter = ("---\nrequirements: [REQ-TEST-001]\n"
                       "system_design: [../../specs/platform/system-design/pilot.md]\n"
                       "id: 01-check\nplan: plan.md\nwave: 1\nstatus: in_progress\n"
                       "specification_version: 1\nacceptance_criteria: [AC-TEST-001.1]\n"
                       "depends_on: []\nfinishes_after: []\n---\n")
        body = ("## Scenarios\n```json\n" + json.dumps(self.config) + "\n```\n"
                "## Verification\n```bash\npython3 source.py\n```\n"
                "## Resume\n```json\n" + json.dumps(dict(
                    progress="local filesystem checks are recorded", files="source.py",
                    evidence="private synthetic proofs", remaining="review and hosted preview",
                    next="independent review")) + "\n```\n## Results\n")
        self.order.write_text(frontmatter + body)
        self.proof.unlink(missing_ok=True)
        digest = self.cli("plan.py", "next", self.folder)["orders"][0]["digest"]
        implementation_attempts = []
        for scenario_id in ([] if delivery_only else ("filesystem-linux", "filesystem-windows")):
            proof = self.artifact("impl-" + scenario_id)
            implementation_attempts.append(dict(
                id=scenario_id, attempt=1, observed="local filesystem check passed",
                evidence=[proof["path"]], verdict="pass", revision=self.base, digest=digest,
                sha256={proof["path"]: proof["sha256"]},
            ))
        self.order.write_text(self.order.read_text() + "```json\n" +
                              json.dumps(implementation_attempts) + "\n```\n")
        implementation = self.handoff()
        self.layouts = {}
        cases = {}
        for scenario in scenarios:
            scenario_id = scenario["id"]
            if scenario.get("blocking_gate") == "delivery":
                continue
            case = dict(action="inspect synthetic result", expected=scenario["expected"],
                        observed=scenario["expected"], verdict="pass", proof=self.artifact("review-" + scenario_id),
                        layouts={})
            if scenario.get("verification_kind") in {"hosted", "staging", "device"}:
                case["proof_kind"] = scenario["verification_kind"]
            cases[scenario_id] = case
        self.data = dict(
            version=1, identity=implementation["identity"],
            judgments={key: dict(verdict="pass", reason="review evidence is current")
                       for key in ("correctness", "coverage", "regression", "evidence")},
            orders={"01-check": cases},
            probe=dict(order="01-check", scenario="filesystem-linux", action="vary file ownership",
                       expected="UID remains stable", observed="owner matches the fixture",
                       verdict="pass", proof=self.artifact("review-probe")),
            deferred_obligations=implementation["carried_obligations"],
        )
        return implementation

    def test_delivery_only_still_requires_independent_probe(self):
        self.prepare_carried_delivery(delivery_only=True)
        self.data["orders"] = {}
        self.verify(False)
        self.data["probe"].update(scenario="hosted-preview", action="omit deployment credential",
                                  expected="blocked", observed="preview not submitted")
        self.verify()
        self.data["probe"]["action"] = "open deployed preview"
        self.verify(False)

    def test_review_only_closure_and_cross_package_proof(self):
        self.prepare_carried_delivery()
        text = self.order.read_text()
        self.config["scenarios"] = [self.config["scenarios"][2]]
        for receipts in ("Available in the independent report.", "```json\n[]\n```"):
            before, after = text.split("## Scenarios")
            body = before + "## Scenarios\n```json\n" + json.dumps(self.config) + "\n```\n## Verification"
            body += after.split("## Verification")[1].split("## Results")[0] + "## Results\n" + receipts + "\n"
            self.order.write_text(body)
            self.manifest.write_text(self.manifest.read_text().replace("[x]", "[ ]"))
            self.data["identity"] = self.handoff()["identity"]
            self.data["deferred_obligations"] = []
            self.data["orders"]["01-check"] = {"review-hosted": self.data["orders"]["01-check"]["review-hosted"]}
            self.data["probe"]["scenario"] = "review-hosted"
            approved = self.verify()
            self.report.write_text(json.dumps(approved))
            args = ["--base", self.base, "--report", self.report]
            self.assertFalse(self.cli("plan.py", "next", self.folder)["orders"][0]["can_finish"])
            self.assertTrue(self.cli("plan.py", "next", self.folder, *args)["orders"][0]["can_finish"])
            self.order.write_text(body.replace("status: in_progress", "status: done"))
            self.manifest.write_text(self.manifest.read_text().replace("[ ]", "[x]"))
            self.handoff("delivery", report=self.report)
            self.report.write_text(json.dumps(dict(approved, identity="stale")))
            self.cli("plan.py", "next", self.folder, *args, ok=False)
            self.report.write_text(json.dumps(approved))
        self.check_dependent_package()

    def check_dependent_package(self):
        child = self.folder.parent / "consumer"
        child.mkdir()
        (child / "plan.md").write_text(self.manifest.read_text().replace("[x]", "[ ]"))
        body = self.order.read_text().replace("status: done", "status: pending")
        body = body.replace("depends_on: []", "depends_on: [../pilot/task-01-check.md]")
        (child / self.order.name).write_text(body.split("## Results")[0] + "## Results\n")
        args = ["plan.py", "next", child]
        self.assertTrue(self.cli(*args)["orders"][0]["start_blockers"])
        dep = ["--dependency-report", self.folder, self.base, self.report]
        self.assertFalse(self.cli(*args, *dep)["orders"][0]["finish_blockers"])
        self.assertEqual(self.cli(*args, *dep)["orders"][0]["start_blockers"], [])
        self.cli(*args, "--dependency-report", child, self.base, self.report, ok=False)
        self.source.write_text("changed after review")
        self.cli(*args, *dep, ok=False)

    def test_review_handoff(self):
        self.prepare([])
        self.verify()
        for field in list(self.data["judgments"]):
            value = self.data["judgments"].pop(field)
            self.verify(False)
            self.data["judgments"][field] = value
        probe = self.data.pop("probe")
        self.verify(False)
        self.data["probe"] = probe
        probe["proof"] = self.case["proof"]
        self.verify(False)
        probe["proof"] = self.artifact("escape")
        probe["action"] = self.scenario["action"]
        probe["expected"] = "no new task"
        probe["observed"] = "API count unchanged"
        self.verify()
        probe["observed"] = self.case["observed"]
        probe["expected"] = self.case["expected"]
        self.verify(False)
        probe["input"] = "a draft with two attachments"
        self.verify()
        probe["action"] = "press Escape"
        self.case["proof"] = dict(path=str(self.proof), sha256=hashlib.sha256(self.proof.read_bytes()).hexdigest())
        self.verify(False)
        self.case["proof"] = self.artifact("flow")
        self.source.write_text("another change")
        self.package(done=True)
        self.verify(False)
        self.data["identity"] = self.handoff()["identity"]
        self.verify()
        (self.private / "escape").write_text("different")
        self.verify(False)

    def test_delivery_rejects_work_order_text_changed_after_review(self):
        self.prepare([])
        approved = self.verify()
        self.report.write_text(json.dumps(approved))

        text = self.order.read_text()
        self.assertIn("python3 source.py", text)
        self.order.write_text(text.replace("python3 source.py", "echo skipped", 1))
        current = self.refresh_implementation_identity()
        self.assertNotEqual(current["reviewed_identity"], approved["identity"])

        result = self.handoff("delivery", ok=False, report=self.report)
        self.assertEqual(result["action"], "invalid")
        self.assertIn("reviewed inputs changed", " ".join(result["errors"]))

    def test_delivery_rejects_manifest_decision_changed_after_review(self):
        self.prepare([])
        approved = self.verify()
        self.report.write_text(json.dumps(approved))

        self.manifest.write_text(self.manifest.read_text() + "\n## Decisions\nApproval scope changed.\n")
        current = self.refresh_implementation_identity()
        self.assertNotEqual(current["reviewed_identity"], approved["identity"])

        result = self.handoff("delivery", ok=False, report=self.report)
        self.assertEqual(result["action"], "invalid")
        self.assertIn("reviewed inputs changed", " ".join(result["errors"]))

    def test_save_approval_is_private_compact_and_bound_to_delivery(self):
        self.prepare(["phone"])
        full = self.verify()
        with tempfile.TemporaryDirectory() as folder:
            target = Path(folder).resolve() / "approved.json"
            args = ["review-handoff.py", self.folder, "--base", self.base,
                    "--report", self.report, "--save-approval", target]
            summary = self.cli(*args)
            self.assertEqual(summary["action"], "approved")
            self.assertEqual(summary["identity"], full["identity"])
            self.assertEqual(summary["base"], self.base)
            self.assertEqual(summary["report"], str(target))
            self.assertNotIn("orders", summary)
            self.assertEqual(json.loads(target.read_text()), full)
            self.assertEqual(target.stat().st_mode & 0o077, 0)
            delivery = self.handoff("delivery", report=target)
            self.assertEqual(summary["review_report_digest"], delivery["review_report_digest"])
            self.assertEqual(self.cli(*args), summary)
            self.report.write_text(json.dumps(summary))
            self.handoff("delivery", report=self.report, ok=False)
            self.report.write_text(json.dumps(self.data))
            target.write_text("earlier report")
            self.assertEqual(self.cli(*args, ok=False)["action"], "blocked")
            self.assertEqual(target.read_text(), "earlier report")
            target.unlink()
            target.symlink_to(self.report)
            self.assertEqual(self.cli(*args, ok=False)["action"], "blocked")
            target.unlink()
            self.assertEqual(self.cli(*args[:-1], self.root / "unsafe.json", ok=False)["action"], "blocked")
            self.assertFalse((self.root / "unsafe.json").exists())
            self.source.write_text("stale")
            self.assertEqual(self.cli(*args, ok=False)["action"], "blocked")
            self.assertFalse(target.exists())

    def test_empty_deferred_obligations_round_trip_through_delivery(self):
        self.prepare([])
        self.data["deferred_obligations"] = []
        approved = self.verify()
        self.assertEqual(approved["deferred_obligations"], [])
        self.report.write_text(json.dumps(approved))

        delivered = self.handoff("delivery", report=self.report)
        self.assertEqual(delivered["action"], "complete")
        args = ["plan.py", "handoff", self.folder, "--phase", "delivery", "--base", self.base,
                "--report", self.report, "--summary"]
        compact = self.cli(*args)
        for key in ("delivery_identity", "reviewed_identity", "review_report_digest"):
            self.assertEqual(compact[key], delivered[key])
        self.assertNotIn("delivery_attempts", compact)
        self.report.write_text(json.dumps(dict(approved, identity="stale")))
        self.assertEqual(self.cli(*args, ok=False)["action"], "invalid")

    def _assert_review_dependency_blocks_and_recovers(self, dependency):
        approval = dict(approved_by="planner", rationale="Independent hosted QA is assigned to Review",
                        scope="review")
        self.scenario.update(phase="review", blocking_gate="review", approval=approval)
        self.prepare([])

        parent = self.root / "docs/plans/parent"
        parent.mkdir(parents=True)
        shared = ("requirements: [REQ-TEST-001]\n"
                  "system_design: [../../specs/platform/system-design/pilot.md]\n")
        parent_manifest = parent / "plan.md"
        parent_manifest.write_text("---\n" + shared + "---\n"
                                   "- [ ] [check](task-01-check.md)\n")
        parent_order = parent / "task-01-check.md"
        parent_scenario = dict(
            id="cancel", ac=["AC-TEST-001.1"], owner="01-check", setup="synthetic hosted review",
            action="inspect hosted preview", expected="preview is approved", check="inspect review report",
            surfaces=[], phase="review", prerequisites=["hosted QA environment"],
            blocking_gate="review", verification_kind="hosted", approval=approval,
        )
        parent_resume = dict(progress="local work is ready", files="source.py", evidence="synthetic",
                             remaining="hosted Review evidence", next="record the hosted review proof")
        parent_order.write_text(
            "---\n" + shared + "id: 01-check\nplan: plan.md\nwave: 1\nstatus: in_progress\n"
            "specification_version: 1\nacceptance_criteria: [AC-TEST-001.1]\n"
            "depends_on: []\nfinishes_after: []\n---\n"
            "## Scenarios\n```json\n" + json.dumps(dict(version=1, inputs=["source.py"], scenarios=[parent_scenario])) +
            "\n```\n## Verification\n```bash\npython3 source.py\n```\n"
            "## Resume\n```json\n" + json.dumps(parent_resume) + "\n```\n## Results\n"
        )
        self.git("add", "docs/plans/parent")
        self.git("commit", "-qm", "add review-gated parent")
        self.base = self.git("rev-parse", "HEAD").strip()

        text = self.order.read_text()
        prefix, result_block = text.split("## Results\n```json\n", 1)
        attempts = json.loads(result_block.split("\n```", 1)[0])
        prefix = prefix.replace("status: done", "status: in_progress", 1)
        prefix = prefix.replace("id: 01-check\n", f'{dependency}: ["../parent/task-01-check.md"]\nid: 01-check\n', 1)
        self.order.write_text(prefix + "## Results\n```json\n" + json.dumps(attempts) + "\n```\n")
        self.manifest.write_text(self.manifest.read_text().replace("[x]", "[ ]", 1))
        digest = self.cli("plan.py", "next", self.folder)["orders"][0]["digest"]
        attempts[0]["digest"] = digest
        self.order.write_text(prefix.replace("status: in_progress", "status: done", 1) +
                              "## Results\n```json\n" + json.dumps(attempts) + "\n```\n")
        self.manifest.write_text(self.manifest.read_text().replace("[ ]", "[x]", 1))

        implementation = self.handoff()
        self.data["identity"] = implementation["identity"]
        waiting = self.cli("plan.py", "next", self.folder)
        self.assertTrue(waiting["readiness"]["implementation"]["ready"])
        self.assertFalse(waiting["readiness"]["review"]["ready"])
        self.assertEqual(waiting["orders"][0]["start_blockers"], [])
        self.assertEqual(waiting["readiness"]["review"]["blockers"][0]["dependencies"],
                         ["../parent/task-01-check.md"])
        blocked = self.verify(False)
        self.assertIn("review gate blocked", " ".join(blocked["errors"]))
        self.assertIn("../parent/task-01-check.md", " ".join(blocked["errors"]))

        parent_digest = self.cli("plan.py", "next", parent)["orders"][0]["digest"]
        proof = parent / "evidence/hosted-review.txt"
        proof.parent.mkdir()
        proof.write_text("synthetic hosted Review approved")
        evidence = proof.relative_to(self.root).as_posix()
        result = dict(
            id="cancel", attempt=1, observed="preview is approved", evidence=[evidence], verdict="pass",
            revision=self.base, digest=parent_digest, proof_kind="hosted",
            sha256={evidence: hashlib.sha256(proof.read_bytes()).hexdigest()},
        )
        parent_order.write_text(parent_order.read_text() + "```json\n" + json.dumps([result]) + "\n```\n")
        parent_order.write_text(parent_order.read_text().replace("status: in_progress", "status: done", 1))
        parent_manifest.write_text(parent_manifest.read_text().replace("[ ]", "[x]", 1))
        self.git("add", "docs/plans/parent")
        self.git("commit", "-qm", "record hosted review proof")
        self.base = self.git("rev-parse", "HEAD").strip()

        implementation = self.handoff()
        self.data["identity"] = implementation["identity"]
        self.assertTrue(self.cli("plan.py", "next", self.folder)["readiness"]["review"]["ready"])
        self.verify()

    def test_depends_on_parent_review_gate_blocks_review_approval(self):
        self._assert_review_dependency_blocks_and_recovers("depends_on")

    def test_finishes_after_parent_review_gate_blocks_review_approval(self):
        self._assert_review_dependency_blocks_and_recovers("finishes_after")

    def test_depends_on_parent_delivery_gate_blocks_child_closure(self):
        self.prepare([])

        parent = self.root / "docs/plans/parent"
        parent.mkdir(parents=True)
        shared = ("requirements: [REQ-TEST-001]\n"
                  "system_design: [../../specs/platform/system-design/pilot.md]\n")
        parent_manifest = parent / "plan.md"
        parent_manifest.write_text("---\n" + shared + "---\n"
                                   "- [ ] [old](task-01-old.md)\n")
        scenario = dict(
            id="preview", ac=["AC-TEST-001.1"], owner="01-old", setup="synthetic preview",
            action="open hosted preview", expected="preview is available", check="inspect preview",
            surfaces=[], phase="delivery", prerequisites=["preview environment"],
            blocking_gate="delivery", verification_kind="hosted",
            approval=dict(approved_by="planner", rationale="Wait for preview access", scope="delivery"),
        )
        parent_order = parent / "task-01-old.md"
        parent_order.write_text(
            "---\n" + shared + "id: 01-old\nplan: plan.md\nwave: 1\nstatus: in_progress\n"
            "specification_version: 1\nacceptance_criteria: [AC-TEST-001.1]\n"
            "depends_on: []\nfinishes_after: []\n---\n"
            "## Scenarios\n```json\n" + json.dumps(dict(version=1, inputs=["source.py"], scenarios=[scenario])) +
            "\n```\n## Verification\n```bash\npython3 source.py\n```\n"
            "## Resume\n```json\n" + json.dumps(dict(
                progress="local work is ready", files="source.py", evidence="synthetic",
                remaining="hosted preview", next="record preview proof")) +
            "\n```\n## Results\n"
        )
        self.git("add", "docs/plans/parent")
        self.git("commit", "-qm", "add delivery-gated parent")
        self.base = self.git("rev-parse", "HEAD").strip()

        child_done = self.order.read_text()
        child_done = child_done.replace(
            "id: 01-check\n", 'depends_on: ["../parent/task-01-old.md"]\nid: 01-check\n', 1)
        child_pending = child_done.replace("status: done", "status: pending", 1).split("## Results", 1)[0]
        child_pending += "## Results\n"
        manifest_done = self.manifest.read_text()

        self.order.write_text(child_pending)
        self.manifest.write_text(manifest_done.replace("[x]", "[ ]", 1))
        start = self.cli("plan.py", "next", self.folder)
        self.assertEqual(start["eligible"], ["01-check"])
        self.assertEqual(start["orders"][0]["start_blockers"], [])
        self.assertFalse(self.cli("plan.py", "next", parent)["readiness"]["delivery"]["ready"])

        child_proof = self.proof.relative_to(self.root).as_posix()
        child_result = dict(
            id="cancel", attempt=1, observed="closed", evidence=[child_proof], verdict="pass",
            revision=self.base, digest=start["orders"][0]["digest"],
            sha256={child_proof: hashlib.sha256(self.proof.read_bytes()).hexdigest()},
        )
        self.order.write_text(child_pending.replace("status: pending", "status: done", 1) +
                              "```json\n" + json.dumps([child_result]) + "\n```\n")
        self.manifest.write_text(manifest_done)
        implementation = self.handoff()
        self.data["identity"] = implementation["identity"]
        approved = self.verify()
        self.report.write_text(json.dumps(approved))

        waiting = self.cli("plan.py", "next", self.folder)
        self.assertEqual(waiting["action"], "blocked")
        self.assertFalse(waiting["readiness"]["delivery"]["ready"])
        self.assertIn("../parent/task-01-old.md",
                      waiting["readiness"]["delivery"]["blockers"][0]["dependencies"])
        blocked = self.handoff("delivery", ok=False, report=self.report)
        self.assertNotEqual(blocked["action"], "complete")
        self.assertIn("delivery gate blocked", " ".join(blocked["errors"]))

        parent_digest = self.cli("plan.py", "next", parent)["orders"][0]["digest"]
        proof = parent / "evidence/preview.txt"
        proof.parent.mkdir()
        proof.write_text("synthetic hosted preview passed")
        relative = proof.relative_to(self.root).as_posix()
        result = dict(
            id="preview", attempt=1, observed="preview is available", evidence=[relative],
            verdict="pass", revision=self.base, digest=parent_digest, proof_kind="hosted",
            sha256={relative: hashlib.sha256(proof.read_bytes()).hexdigest()},
        )
        parent_order.write_text(parent_order.read_text() + "```json\n" + json.dumps([result]) + "\n```\n")
        parent_order.write_text(parent_order.read_text().replace("status: in_progress", "status: done", 1))
        parent_manifest.write_text(parent_manifest.read_text().replace("[ ]", "[x]", 1))
        self.git("add", "docs/plans/parent")
        self.git("commit", "-qm", "record parent delivery proof")
        self.base = self.git("rev-parse", "HEAD").strip()

        implementation = self.handoff()
        self.data["identity"] = implementation["identity"]
        approved = self.verify()
        self.report.write_text(json.dumps(approved))
        self.assertTrue(self.cli("plan.py", "next", parent)["readiness"]["delivery"]["ready"])
        # Checked boxes and passing Results cannot replace parent delivery validation.
        self.handoff("delivery", report=self.report, ok=False)

    def test_strict_scope_and_malformed_report(self):
        self.prepare([])
        self.data["orders"]["unexpected"] = {}
        self.verify(False)
        del self.data["orders"]["unexpected"]
        self.report.write_text('{"version":1,' + json.dumps(self.data)[1:])
        result = self.cli("review-handoff.py", self.folder, "--base", self.base,
                          "--report", self.report, ok=False)
        self.assertIn("duplicate JSON field", str(result))
        self.data["probe"]["scenario"] = "missing"
        self.report.write_text(json.dumps(self.data))
        result = self.cli("review-handoff.py", self.folder, "--base", self.base,
                          "--report", self.report, ok=False)
        self.assertIn("probe: unknown scenario 01-check/missing", str(result))

    @unittest.skipUnless(os.environ.get("KDEV_REVIEW_BROWSER") == "1", "requires Playwright Chromium")
    def test_live_identical_playwright_captures(self):
        self.env["HOME"] = str(self.root / "home")
        self.env.setdefault("PLAYWRIGHT_BROWSERS_PATH", str(Path.home() / ".cache/ms-playwright"))
        (self.root / ".git/info/exclude").write_text("/private/\n/home/\n")
        script = """
import { createRequire } from "node:module";
import { reviewCapture } from "./scripts/review-capture.mjs";
const { chromium } = createRequire(process.cwd() + "/apps/web/package.json")("@playwright/test");
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 393, height: 727 }, deviceScaleFactor: 2 });
  await page.setContent("<button>Cancel</button>");
  const identity = process.env.REVIEW_ID;
  if (identity) {
    const capture = await reviewCapture(page, {
      identity, order: "01-check", scenario: "cancel", surface: "phone",
    });
    console.log(JSON.stringify(capture));
  } else {
    await page.screenshot({ path: process.env.IMAGE, type: "png", scale: "css" });
  }
} finally {
  await browser.close();
}
"""

        def launch(identity):
            return subprocess.check_output(
                ["node", "--input-type=module", "-e", script],
                cwd=Path(__file__).resolve().parents[1], timeout=60,
                env=dict(self.env, REVIEW_ID=identity, IMAGE=str(self.proof)))

        launch("")
        self.prepare(["phone"])
        capture = json.loads(launch(self.data["identity"]))
        self.assertEqual(self.proof.read_bytes(), Path(capture["path"]).read_bytes())
        self.layouts["phone"]["capture"] = capture
        approved = self.verify()
        self.report.write_text(json.dumps(approved))
        self.assertEqual(self.handoff("delivery", report=self.report)["action"], "complete")

    def test_reviewer_capture_requires_separate_bound_browser_run(self):
        self.env["HOME"] = str(self.root / "home")
        root = Path(self.env["HOME"]) / ".cache/kdev-control/runs"
        (self.root / ".git/info/exclude").write_text("/private/\n/home/\n")
        png = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
        self.proof.write_bytes(png)
        self.prepare(["phone"])
        run = "bd312b73-daea-4cbc-a267-bb88c9b39294"
        directory = root / ("review-" + run)
        directory.mkdir(parents=True)
        image = directory / "capture.png"
        image.write_bytes(png)
        digest = hashlib.sha256(png).hexdigest()
        capture = self.layouts["phone"]["capture"] = dict(path=str(image), sha256=digest)
        self.verify(False)  # Identical bytes with no receipt.
        receipt = directory / "receipt.json"
        data = dict(version=1, run=run, identity=self.data["identity"], order="01-check",
                    scenario="cancel", surface="phone", browser="chromium", width=1, height=1,
                    sha256=digest)

        def record(**overrides):
            receipt.write_text(json.dumps(dict(data, **overrides)))
            capture["receipt"] = dict(path=str(receipt), sha256=hashlib.sha256(receipt.read_bytes()).hexdigest())

        record()
        approved = self.verify()
        self.report.write_text(json.dumps(approved))
        self.handoff("delivery", report=self.report)
        receipt.write_text("changed")
        self.handoff("delivery", ok=False, report=self.report)
        record()
        receipt.write_text("{}")
        capture["receipt"]["sha256"] = hashlib.sha256(receipt.read_bytes()).hexdigest()
        self.assertIn("01-check/cancel phone: missing capture run", str(self.verify(False)))
        for key in ("identity", "scenario", "surface", "order", "run", "sha256", "width"):
            record(**{key: 2 if key == "width" else "wrong"})
            self.verify(False)
        record()
        image.unlink()
        image.hardlink_to(self.proof)
        self.verify(False)
        image.unlink()
        image.write_bytes(png)
        self.data["probe"]["proof"] = dict(path=str(image), sha256=digest)
        self.verify(False)

    def test_collects_independent_layout_and_probe_failures(self):
        self.prepare(["desktop", "phone"])
        self.layouts["desktop"]["clipped"] = True
        self.layouts["phone"]["reachable"] = False
        self.data["probe"]["verdict"] = "blocked"
        errors = self.verify(False)["errors"]
        for label in ["01-check/cancel desktop", "01-check/cancel phone", "probe"]:
            self.assertIn(label, str(errors))
        self.assertEqual(len(errors), 3)

    def test_delivery_ci_requires_live_head_and_successful_step(self):
        self.scenario["ci"] = dict(workflow="backend-tests.yml", job="Backend", step="Tests",
                                   approval=dict(approved_by="planner", rationale="expensive", scope="delivery"))
        self.prepare([])
        self.data["deferred_obligations"] = self.handoff()["carried_obligations"]
        self.assertFalse(self.handoff()["readiness"]["delivery"]["ready"])
        self.assertEqual(self.data["deferred_obligations"][0]["verification_kind"], "ci")
        self.git("add", ".")
        self.git("commit", "-qm", "candidate")
        head = self.git("rev-parse", "HEAD").strip()
        approved = self.verify()
        self.report.write_text(json.dumps(approved))
        self.handoff("delivery", ok=False, report=self.report)
        fake = self.private / "gh"
        fake.write_text("""#!/usr/bin/env python3
import os,json,sys
url = sys.argv[-1]
assert sys.argv[1:4] == ['api','--hostname','github.com']
assert url.startswith('repos/kdlbs/kandev/')
head, state = os.environ['FAKE_HEAD'], os.environ['FAKE_STATE']
tested = 'b'*40
source_repo = dict(id=101, full_name='fork/kandev')
base_repo = dict(id=102, full_name='kdlbs/kandev')
source = dict(sha=head, ref='topic', repo=source_repo)
base = dict(ref='main', sha='a'*40, repo=base_repo)
association = dict(number=42, head=source, base=base)
if state == 'forbidden': sys.exit(1)
if url.endswith('/pulls/42'):
    data = dict(association, state='open', merge_commit_sha=tested)
elif '/pulls?' in url:
    data = [[association] * (2 if state=='ambiguous' else 1)]
elif '/workflows/full-ci.yml/runs?' in url:
    data = [dict(workflow_runs=[], total_count=0)]
elif '/workflows/backend-tests.yml/runs?' in url:
    run = dict(id=19,run_attempt=1,event='pull_request',status='completed',conclusion='success',
               path='.github/workflows/backend-tests.yml',head_sha=head,head_branch='topic',
               head_repository=source_repo,pull_requests=[association])
    if state in ('fork','ambiguous'): run.update(pull_requests=[])
    if state=='held': run.update(status='action_required',conclusion='action_required')
    if state=='wrong': run['pull_requests']=[dict(association, number=43)]
    data = [dict(workflow_runs=[run], total_count=1)]
elif '/runs/19/attempts/1/jobs?' in url:
    revision = dict(name=f'Verify tested revision {tested}', status='completed', conclusion='success')
    step = dict(name='Tests', conclusion='skipped' if state=='skipped' else 'success', status='completed')
    job = dict(id=20, name='Backend', head_sha=head, status='completed', conclusion='success', steps=[revision, step])
    data = [dict(jobs=[job], total_count=1)]
else: sys.exit(1)
print(json.dumps(data))
""")
        fake.chmod(0o700)
        self.env.update(PATH=str(self.private)+os.pathsep+self.env["PATH"], FAKE_HEAD=head, FAKE_STATE="pass")
        args = ["plan.py", "handoff", self.folder, "--phase", "delivery", "--base", self.base,
                "--report", self.report, "--pr", "42"]
        self.assertEqual(self.cli(*args)["action"], "complete")
        self.assertEqual(self.cli("plan.py", "ci-evidence", self.folder, "--pr", "42")["checks"][0]["run"], 19)
        self.env["FAKE_STATE"] = "fork"
        self.assertEqual(self.cli(*args)["action"], "complete")
        for state in ("held", "wrong", "skipped", "forbidden", "ambiguous"):
            self.env["FAKE_STATE"] = state
            self.assertEqual(self.cli(*args, ok=False)["action"], "invalid")
        self.env.update(FAKE_STATE="pass", FAKE_HEAD=self.base)
        self.assertIn("head", str(self.cli(*args, ok=False)))
        self.env["FAKE_HEAD"] = head
        self.source.write_text("changed")
        self.cli("plan.py", "ci-evidence", self.folder, "--pr", "42", ok=False)

    def test_review_validator_does_not_run_candidate_formatter(self):
        path = self.root / "apps/web/view.ts"
        path.parent.mkdir(parents=True)
        path.write_text("export {};")
        self.config["inputs"].append("apps/web/view.ts")
        self.prepare([])
        fake = self.private / "pnpm"
        fake.write_text("#!/bin/sh\ntouch ../private/ran\nexit 1\n")
        fake.chmod(0o700)
        self.env["PATH"] = str(self.private)+os.pathsep+self.env["PATH"]
        self.verify()
        self.assertFalse((self.private / "ran").exists())

    def test_layout_handoff(self):
        self.prepare(["desktop", "phone/overlay", "phone/resized"])
        overlay = self.layouts.pop("phone/overlay")
        self.verify(False)
        self.layouts["phone/overlay"] = overlay
        for field, value in [("control_bottom", 565), ("clipped", True), ("obstructed", True),
                             ("reachable", False), ("visual", {"verdict": "blocked", "reason": "not inspected"}),
                             ("simplicity", {"verdict": "fail", "reason": "buried"})]:
            previous = overlay[field]
            overlay[field] = value
            self.verify(False)
            overlay[field] = previous
        self.verify()
        self.case["findings"] = [dict(issue="covered Cancel", verdict="blocked", correction="moved footer",
                                      recheck="tapped Cancel above keyboard", proof=self.artifact("recheck"))]
        self.verify(False)
        self.case["findings"][0]["verdict"] = "pass"
        self.verify()

    def test_nonempty_delivery_prefix_is_locked(self):
        self.prepare_carried_delivery()
        digest = self.cli("plan.py", "next", self.folder)["orders"][0]["digest"]
        def attempt(n):
            proof = self.artifact(f"preview-{n}")
            return dict(id="hosted-preview", attempt=n, observed=f"sample {n}", resolution="rechecked",
                        evidence=[proof["path"]], verdict="pass", revision=self.base, digest=digest,
                        proof_kind="hosted", sha256={proof["path"]: proof["sha256"]})
        body, results = self.order.read_text().split("## Results\n```json\n")
        entries = json.loads(results.split("\n```")[0]) + [attempt(1)]
        def write():
            self.order.write_text(body + "## Results\n```json\n" + json.dumps(entries) + "\n```\n")
        write()
        self.data["identity"] = self.handoff()["identity"]
        approved = self.verify()
        self.report.write_text(json.dumps(approved))
        self.assertEqual(approved["reviewed_attempt_counts"]["01-check/hosted-preview"], 1)
        options = ["--base", self.base, "--report", self.report]
        self.assertFalse(self.cli("plan.py", "next", self.folder, *options)["orders"][0]["can_finish"])
        entries.append(attempt(2))
        write()
        self.assertTrue(self.cli("plan.py", "next", self.folder, *options)["orders"][0]["can_finish"])
        body = body.replace("status: in_progress", "status: done")
        self.manifest.write_text(self.manifest.read_text().replace("[ ]", "[x]"))
        write()
        self.handoff("delivery", report=self.report)
        entries[-2]["observed"] = "rewritten"
        write()
        self.handoff("delivery", report=self.report, ok=False)
        del entries[-2]
        entries[-1]["attempt"] = 1
        write()
        self.handoff("delivery", report=self.report, ok=False)

    def test_review_carryover_and_delivery_gate(self):
        implementation = self.prepare_carried_delivery()
        deferred = self.data.pop("deferred_obligations")
        self.verify(False)
        self.data["deferred_obligations"] = deferred
        approval = self.data["deferred_obligations"][0]["approval"]
        self.data["deferred_obligations"][0]["approval"] = dict(approval, rationale="silently changed")
        self.verify(False)
        self.data["deferred_obligations"][0]["approval"] = approval
        self.data["orders"]["01-check"]["review-hosted"]["proof_kind"] = "simulated"
        self.verify(False)
        self.data["orders"]["01-check"]["review-hosted"]["proof_kind"] = "hosted"
        approved = self.verify()
        self.assertEqual(approved["outstanding_delivery_obligations"], implementation["carried_obligations"])
        self.assertEqual(approved["reviewed_attempt_counts"], {"01-check/hosted-preview": 0})
        self.assertEqual(approved["identity"], implementation["reviewed_identity"])

        approved_report = dict(self.data, action="approved",
                               reviewed_attempt_counts=approved["reviewed_attempt_counts"],
                               outstanding_delivery_obligations=approved["outstanding_delivery_obligations"],
                               reviewed_scenarios=approved["reviewed_scenarios"])
        approved_path = self.private / "approved-review.json"
        approved_path.write_text(json.dumps(approved_report))
        command = ["plan.py", "handoff", self.folder, "--phase", "delivery", "--base", self.base,
                   "--report", approved_path]
        self.assertIn("delivery gate blocked", str(self.cli(*command, ok=False)))

        digest = self.cli("plan.py", "next", self.folder)["orders"][0]["digest"]
        proof = self.artifact("delivery-hosted")
        result = dict(id="hosted-preview", attempt=1, observed="preview renders",
                      evidence=[proof["path"]], verdict="pass", revision=self.base,
                      digest=digest, proof_kind="simulated", sha256={proof["path"]: proof["sha256"]})
        text = self.order.read_text()
        existing = json.loads(text.split("## Results\n```json\n", 1)[1].split("\n```", 1)[0])
        existing.append(result)
        text = text.split("## Results\n", 1)[0] + "## Results\n```json\n" + json.dumps(existing) + "\n```\n"
        self.order.write_text(text)
        self.assertIn("proof_kind", " ".join(self.cli("plan.py", "next", self.folder, ok=False)["errors"]))

        result["proof_kind"] = "hosted"
        existing[-1] = result
        text = self.order.read_text().split("## Results\n", 1)[0] + "## Results\n```json\n" + json.dumps(existing) + "\n```\n"
        text = text.replace("status: in_progress", "status: done", 1)
        self.order.write_text(text)
        self.manifest.write_text(self.manifest.read_text().replace("[ ]", "[x]", 1))
        delivered = self.cli(*command)
        self.assertEqual(delivered["reviewed_identity"], implementation["reviewed_identity"])
        self.assertNotEqual(delivered["delivery_identity"], implementation["reviewed_identity"])

        approved_report["reviewed_scenarios"] = []
        approved_path.write_text(json.dumps(approved_report))
        self.assertIn("review", str(self.cli(*command, ok=False)).lower())
        approved_report["reviewed_scenarios"] = approved["reviewed_scenarios"]

        approved_report["reviewed_attempt_counts"]["01-check/hosted-preview"] = 1
        approved_path.write_text(json.dumps(approved_report))
        self.assertIn("reviewed inputs changed", str(self.cli(*command, ok=False)))
        approved_report["reviewed_attempt_counts"]["01-check/hosted-preview"] = 0

        source = self.source.read_text()
        self.source.write_text(source + "# changed after Review\n")
        approved_path.write_text(json.dumps(approved_report))
        self.assertIn("stale", str(self.cli(*command, ok=False)))
        self.source.write_text(source)

    def test_reviewer_correction_loop_and_failed_gate(self):
        self.package(done=False)
        result = self.cli("plan.py", "handoff", self.folder, "--phase", "implement",
                          "--base", self.base, ok=False)
        self.assertIn("implementation gate blocked", str(result))

        self.prepare([])
        self.case["findings"] = [dict(issue="Cancel is covered", verdict="blocked",
                                       correction="Move the footer", recheck="Tap Cancel",
                                       proof=self.artifact("blocked-finding"))]
        self.verify(False)
        self.source.write_text("corrected implementation")
        self.package(done=True)
        implementation = self.handoff()
        self.data["identity"] = implementation["identity"]
        self.case["findings"][0]["verdict"] = "pass"
        self.case["findings"][0]["proof"] = self.artifact("reviewer-recheck")
        self.verify()


if __name__ == "__main__":
    unittest.main()
