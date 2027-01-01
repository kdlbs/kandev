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
    def test_scoped_formatter_rejects_mixed_edits_and_path_escape(self):
        path = self.root / "apps/web/view.ts"
        path.parent.mkdir(parents=True)
        path.write_text("staged")
        self.git("add", "apps/web/view.ts")
        path.write_text("working")
        index = self.git("ls-files", "-s")
        script = ROOT / "scripts/verification_format.py"
        link = self.root / "apps/web/alias.ts"
        link.symlink_to(path)
        for name, error in [("apps/web/view.ts", "partial staging"), ("apps/web", "regular"),
                            ("apps/web/alias.ts", "regular")]:
            result = subprocess.run([sys.executable, script, "--write", name], env=self.env,
                                    cwd=self.root, capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(error, result.stderr)
        self.assertEqual(self.git("ls-files", "-s"), index)
        self.assertEqual(path.read_text(), "working")

    def test_batch_defers_only_unattempted_checks_without_unlocking_dependents(self):
        first = dict(id="first", status="in_progress", resume=True, checkpoint=dict(code_complete=True))
        orders = [first, dict(id="second"), dict(id="dependent", depends_on=["first"])]
        self.write_multi_order_package(orders)
        for command in ("next", "context"):
            state = self.cli("plan.py", command, self.folder)
            self.assertEqual(state["next"], "second")
            self.assertEqual(state["verification_pending"], ["first"])
            self.assertNotIn("dependent", state["eligible"])
        self.handoff(ok=False)
        orders.pop(1)
        self.write_multi_order_package(orders)
        self.assertEqual(self.cli("plan.py", "next", self.folder)["next"], "first")
        orders.insert(1, dict(id="second"))
        first["scenarios"] = [dict(id="first", cadence="early", risk="high")]
        self.write_multi_order_package(orders)
        self.assertEqual(self.cli("plan.py", "next", self.folder)["next"], "first")
        first.pop("scenarios")
        for verdict in ("fail", "pass"):
            with self.subTest(verdict=verdict):
                first["results"] = [dict(self.local_attempt("first", "a" * 64, "prior.txt"), verdict=verdict)]
                self.write_multi_order_package(orders)
                state = self.cli("plan.py", "next", self.folder)
                self.assertEqual(state["verification_pending"], [])
                self.assertEqual(state["next"], "first")

    def test_scoped_local_evidence_keeps_shared_dependencies(self):
        for name in ("left.py", "right.py"):
            (self.root / name).write_text(name)
            self.config["inputs"].append(name)
        self.scenario["private_inputs"] = ["left.py"]
        other = dict(self.scenario, id="save", private_inputs=["right.py"])
        self.config["scenarios"].append(other)
        self.package()

        def focus():
            return self.cli("plan.py", "context", self.folder)["focus"]

        original = focus()
        proof = [self.local_attempt(s["id"], s["digest"], s["id"]) for s in original["scenarios"]]
        self.order.write_text(self.order.read_text() + "```json\n" + json.dumps(proof) + "\n```\n")
        def states():
            return [s["evidence"] for s in focus()["scenarios"]]

        self.assertEqual(states(), ["current", "current"])
        (self.root / "right.py").write_text("correction")
        self.assertNotEqual(original["digest"], focus()["digest"])
        self.assertEqual(states(), ["current", "refresh"])
        (self.root / "source.py").write_text("shared change")
        self.assertEqual(states(), ["refresh", "refresh"])
        for bad in (["left.py"], ["unknown"], ["./right.py"]):
            other["private_inputs"] = bad
            self.package()
            self.assertIn("private_inputs", str(self.cli("plan.py", "next", self.folder, ok=False)))
        other.update(private_inputs=["right.py"], risk="high", cadence="early")
        self.package()
        self.assertIn("private_inputs", str(self.cli("plan.py", "next", self.folder, ok=False)))

    def test_context_distinguishes_fresh_evidence_from_missing_and_invalid_attempts(self):
        order = dict(id="flow", status="in_progress", resume=True,
                     scenarios=[dict(id=name) for name in ("submit", "recover", "cancel")])
        digest = self.multi_order_digests([order])["flow"]
        submit = self.local_attempt("submit", digest, "submit.txt")
        recover = self.local_attempt("recover", digest, "recover.txt")
        order["results"] = [submit, recover]
        self.write_multi_order_package([order])

        def states():
            result = self.cli("plan.py", "context", self.folder)
            self.assertTrue(result["advisory"])
            self.assertNotIn("submit.txt", json.dumps(result))
            return [item["evidence"] for item in result["focus"]["scenarios"]]

        self.assertEqual(states(), ["current", "current", "missing"])
        (self.folder / "evidence/recover.txt").write_text("tampered")
        self.assertEqual(states(), ["current", "refresh", "missing"])
        (self.root / "flow.py").write_text("changed")
        self.assertEqual(states(), ["refresh", "refresh", "missing"])
        self.handoff(ok=False)

    def test_compact_handoff_preserves_identity_and_errors(self):
        self.package(done=True)
        full = self.handoff()
        args = ["plan.py", "handoff", self.folder, "--phase", "implement", "--base", self.base, "--summary"]
        result = self.cli(*args)
        for key in ("action", "base", "identity", "reviewed_identity", "carried_obligations"):
            self.assertEqual(result[key], full[key])
        self.assertNotIn("scenarios", result)
        self.assertNotIn("implementation_hashes", result)
        self.source.write_text("stale")
        self.assertIn("stale", str(self.cli(*args, ok=False)["errors"]))

    def format_handoff(self, ok=True):
        return self.cli("plan.py", "handoff", self.folder, "--phase", "implement",
                        "--base", self.base, "--check-format", ok=ok)

    def test_explicit_ci_coverage_and_go_report(self):
        import io
        import zipfile
        import ci_evidence as ci

        spec = dict(workflow="backend-tests.yml", job="Backend", step="Tests",
                    approval=dict(approved_by="reviewer", rationale="expensive", scope="delivery"),
                    go=dict(artifact="results", report="go.json", package="example/app", tests=["TestA", "TestA/pg"]))
        ci.validate(spec)
        for override in (dict(workflow="../unknown"), dict(step=""), dict(approval={}), dict(go={"tests": []})):
            with self.assertRaises(ValueError):
                ci.validate(dict(spec, **override))

        def report(*events):
            data = io.BytesIO()
            with zipfile.ZipFile(data, "w") as archive:
                archive.writestr("go.json", "".join(json.dumps(dict(Package=p, Test=t, Action=a)) + "\n"
                                                    for p, t, a in events))
            ci.go_tests(data.getvalue(), spec["go"])

        parent = ("example/app", "TestA", "pass")
        child = ("example/app", "TestA/pg", "pass")
        report(parent, child)
        for other in ((), (("other", "TestA/pg", "pass"),),
                      (child, ("example/app", "TestA/pg", "skip")),
                      (("example/app", "TestA/pg", "fail"),)):
            with self.assertRaises(ValueError):
                report(parent, *other)
        with self.assertRaises(ValueError):
            ci.go_tests(b"not an archive", spec["go"])

    def test_formatting_before_approval(self):
        # A new E2E file must be checked even before it enters the index.
        path = "apps/web/e2e/tests/git/embedded repository.spec.ts"
        source = self.root / path
        source.parent.mkdir(parents=True)
        source.write_text("const x=1")
        self.config["inputs"].append(path)
        self.package(done=True)
        tools = self.root / ".git" / "bin"
        tools.mkdir()
        runner = tools / "pnpm"
        runner.write_text("""#!/bin/sh
test "$1 $2 $3 $4" = "exec prettier --list-different --ignore-unknown" || exit 2
test "$5" = "web/e2e/tests/git/embedded repository.spec.ts" || exit 2
grep -qx 'const x = 1;' "$5" && exit 0
echo "$5"
exit 1
""")
        runner.chmod(0o755)
        self.env["PATH"] = str(tools) + ":" + self.env["PATH"]
        rejected = self.format_handoff(ok=False)
        self.assertIn("prettier-format", str(rejected["errors"]))
        self.assertIn("embedded repository.spec.ts", str(rejected["errors"]))
        self.assertEqual(source.read_text(), "const x=1")
        self.assertEqual(self.git("diff", "--cached", "--name-only"), "")
        source.write_text("const x = 1;\n")
        self.format_handoff(ok=False)  # Existing receipts must still be refreshed.
        self.package(done=True)
        self.git("add", path)
        self.assertEqual(self.format_handoff()["action"], "complete")
        runner.write_text("#!/bin/sh\necho 'formatter configuration failed' >&2\nexit 2\n")
        self.assertIn("configuration failed", str(self.format_handoff(ok=False)["errors"]))

    def test_gofmt_before_approval(self):
        path = "apps/backend/sample.go"
        source = self.root / path
        source.parent.mkdir(parents=True)
        source.write_text("package sample\nvar x=1\n")
        self.config["inputs"].append(path)
        self.package(done=True)
        self.git("add", path)
        self.git("commit", "-qm", "unformatted")
        tools = self.root / ".git" / "bin"
        tools.mkdir()
        runner = tools / "gofmt"
        runner.write_text('#!/bin/sh\ntest "$1" = "-l" || exit 2\necho "$2"\n')
        runner.chmod(0o755)
        self.env["PATH"] = str(tools) + ":" + self.env["PATH"]
        self.assertIn(path, str(self.format_handoff(ok=False)["errors"]))
        self.assertEqual(source.read_text(), "package sample\nvar x=1\n")

    def test_historical_validation_does_not_authorize_execution(self):
        # The pre-workflow-document version 1 digest for this fixture.
        old = "14fb205b2af232855e504d1da57fa60bcbe22f371c5254dd9a0bf96cd52b9b73"
        self.order.write_text(self.order.read_text().replace("## Results", "## Resume\nFollow up.\n## Results"))
        self.cli("plan.py", "validate", self.folder)
        self.package(done=True)
        text, results = self.order.read_text().split("## Results\n```json\n")
        receipt = json.loads(results.split("\n```")[0])
        receipt[0]["digest"] = old
        self.order.write_text(text + "## Results\n```json\n" + json.dumps(receipt) + "\n```\n")
        result = self.cli("plan.py", "validate", self.folder)
        self.assertEqual(result["action"], "blocked")
        self.assertEqual(result["diagnostics"][-1]["code"], "historical_receipts")
        self.assertFalse(result["readiness"]["delivery"]["ready"])
        self.cli("plan.py", "next", self.folder, ok=False)
        self.handoff(ok=False)
        self.source.write_text("changed")
        self.cli("plan.py", "validate", self.folder, ok=False)

    def test_package_journey_once_and_scoped_freshness(self):
        orders = [dict(id="api", scenarios=[dict(id="contract", risk="high", cadence="early")]),
                  dict(id="ui"), dict(id="other"),
                  dict(id="flow", depends_on=["api", "ui"], inputs=["api.py", "ui.py"],
                       scenarios=[dict(id="create", cadence="integrated", risk="standard")])]
        digests = self.multi_order_digests(orders)
        def context(*args):
            return self.cli("plan.py", "context", self.folder, *args)
        self.assertEqual(context()["next"], "api")
        self.assertEqual(context("--only", "flow")["eligible"], [])
        for order in orders[:3]:
            key = order["id"]
            order.update(status="done", results=[self.local_attempt("contract" if key == "api" else key,
                                                                    digests[key], key)])
        self.write_multi_order_package(orders)
        result = context()
        self.assertEqual(result["eligible"], ["flow"])
        self.assertEqual(self.cli("plan.py", "next", self.folder)["diagnostics"], [])
        self.assertEqual([s["id"] for s in result["focus"]["scenarios"]], ["create"])
        self.assertNotIn("synthetic local proof", json.dumps(result))
        orders[-1].update(status="done", results=[self.local_attempt("create", digests["flow"], "flow")])
        self.write_multi_order_package(orders)
        self.assertEqual(context("--phase", "review")["ready"]["implementation"], True)
        self.assertFalse(context()["eligible"])
        for name, stale in [("other", {"other"}), ("api", {"api", "flow"})]:
            path = self.root / (name + ".py")
            path.write_text("changed")
            errors = self.cli("plan.py", "context", self.folder, ok=False)["errors"]
            self.assertEqual({e.split(":")[0] for e in errors if "stale" in e}, stale)
            path.write_text("source")

    def test_shared_id_has_one_owner_per_package(self):
        self.write_multi_order_package([dict(id="api")] + [
            dict(id=name, depends_on=["api"], inputs=["api.py"],
                 scenarios=[dict(id="create", cadence="integrated")]) for name in ("one", "two")])
        result = self.cli("plan.py", "validate", self.folder, ok=False)
        self.assertIn("duplicate integrated journey", str(result["errors"]))

    def test_scheduling_cannot_skip_early_proof_or_omit_inputs(self):
        for scenario, reason in [
            (dict(id="risk", risk="high"), "early"),
            (dict(id="risk", cadence="early", phase="review", blocking_gate="review"), "implement"),
            (dict(id="flow", cadence="integrated"), "inputs"),
            (dict(id="flow", cadence="sometimes"), "cadence"),
        ]:
            with self.subTest(scenario=scenario):
                self.write_multi_order_package([dict(id="api"),
                    dict(id="ui", depends_on=["api"], scenarios=[scenario])])
                result = self.cli("plan.py", "validate", self.folder, ok=False)
                self.assertIn(reason, str(result["errors"]))

    def write_multi_order_package(self, orders):
        for path in self.folder.glob("task-*.md"):
            path.unlink()
        links = []
        for index, order in enumerate(orders, 1):
            name = order["id"]
            filename = f"task-{name}.md"
            links.append(f"- [{'x' if order.get('status') == 'done' else ' '}] [{name}]({filename})\n")
            inputs = order.get("inputs", [name + ".py"])
            for source in inputs:
                path = self.root / source
                path.parent.mkdir(parents=True, exist_ok=True)
                if not path.exists():
                    path.write_text("source")
            scenarios = order.get("scenarios", [dict(id=name)])
            for scenario in scenarios:
                scenario.setdefault("ac", ["AC-TEST-001.1"])
                scenario.setdefault("owner", name)
                scenario.setdefault("setup", "prepare synthetic fixture")
                scenario.setdefault("action", "run local check")
                scenario.setdefault("expected", "check passes")
                scenario.setdefault("check", "inspect fixture output")
                scenario.setdefault("surfaces", [])
            config = dict(version=1, inputs=inputs, scenarios=scenarios)
            fields = dict(
                id=name, plan="plan.md", wave=index, status=order.get("status", "pending"),
                specification_version=1, requirements=["REQ-TEST-001"],
                acceptance_criteria=["AC-TEST-001.1"],
                system_design=["../../specs/platform/system-design/pilot.md"],
                depends_on=order.get("depends_on", []),
                finishes_after=order.get("finishes_after", []),
            )
            if order.get("pause_reason"):
                fields["pause_reason"] = order["pause_reason"]
            frontmatter = "---\n" + "".join(
                f"{key}: {json.dumps(value)}\n" for key, value in fields.items()
            ) + "---\n"
            body = ("## Scenarios\n```json\n" + json.dumps(config) + "\n```\n"
                    "## Verification\n```bash\npython3 source.py\n```\n")
            if order.get("resume"):
                body += ("## Resume\n```json\n" + json.dumps(dict(
                    **order.get("checkpoint", {}), progress="local checks recorded", files=", ".join(inputs),
                    evidence="synthetic output", remaining="delivery check", next="resume after hosted proof"))
                    + "\n```\n")
            body += "## Results\n"
            if order.get("results"):
                body += "```json\n" + json.dumps(order["results"]) + "\n```\n"
            (self.folder / filename).write_text(frontmatter + body)
        self.manifest.write_text("---\nrequirements: [REQ-TEST-001]\n"
                                 "system_design: [../../specs/platform/system-design/pilot.md]\n---\n"
                                 + "".join(links))

    def multi_order_digests(self, orders):
        self.write_multi_order_package(orders)
        result = self.cli("plan.py", "next", self.folder)
        return {order["id"]: next(item["digest"] for item in result["orders"]
                                   if item["id"] == order["id"]) for order in orders}

    def local_attempt(self, scenario, digest, path):
        evidence = self.folder / "evidence" / path
        evidence.parent.mkdir(parents=True, exist_ok=True)
        evidence.write_text("synthetic local proof")
        relative = evidence.relative_to(self.root).as_posix()
        return dict(id=scenario, attempt=1, observed="local check passed", evidence=[relative],
                    verdict="pass", revision=self.base, digest=digest,
                    sha256={relative: hashlib.sha256(evidence.read_bytes()).hexdigest()})

    def preview_orders(self, approval=True):
        hosted = dict(id="hosted-preview", phase="delivery", prerequisites=["preview environment"],
                      blocking_gate="delivery", verification_kind="hosted")
        if approval:
            hosted["approval"] = dict(approved_by="planner", rationale="Hosted preview access is a later check",
                                      scope="delivery")
        preview = dict(id="01-preview", status="in_progress", resume=True,
                       inputs=["preview.py", "source.py"], scenarios=[
            dict(id="filesystem-linux"), dict(id="filesystem-windows"), hosted])
        consumer = dict(id="02-consumer", status="in_progress", resume=True,
                        inputs=["consumer.py"], finishes_after=["01-preview"],
                        scenarios=[dict(id="local-consumer")])
        return [preview, consumer]

    def test_simulation_cannot_be_a_delivery_requirement(self):
        orders = self.preview_orders()
        orders[0]["scenarios"][-1]["verification_kind"] = "simulated"
        self.write_multi_order_package(orders)
        result = self.cli("plan.py", "validate", self.folder, ok=False)
        self.assertIn("simulated", str(result["errors"]))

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
        receipt = self.proof.with_name("attempt-01.md")
        receipt.write_text("saved attempt evidence")
        receipt_path = receipt.relative_to(self.root).as_posix()
        text = self.order.read_text()
        original = text.split("```json\n")[-1].split("\n")[0]
        retry = json.loads(original)[0]
        failed = dict(
            retry,
            verdict="fail",
            evidence=[path, receipt_path],
            observed="still open",
            sha256={
                path: hashlib.sha256(first.read_bytes()).hexdigest(),
                receipt_path: hashlib.sha256(receipt.read_bytes()).hexdigest(),
            },
        )
        retry.update(attempt=2, resolution="fixed dismissal")
        self.order.write_text(text.replace(original, json.dumps([failed, retry])))
        self.assertIn(failed["sha256"][path], self.handoff()["implementation_hashes"])
        first.with_name("unrelated.txt").write_text("unrelated")
        self.assertIn("unrelated.txt", str(self.handoff(ok=False)))
        first.with_name("unrelated.md").write_text("unrelated")
        self.assertIn("unrelated.md", str(self.handoff(ok=False)))

    @unittest.skipIf(sys.platform == "win32", "requires POSIX mode bits")
    def test_executable_bit_invalidates_evidence(self):
        self.source.chmod(0o755)
        self.package(done=True)
        before = self.handoff()
        self.source.chmod(0o644)
        self.assertIn("stale", str(self.handoff(ok=False)))
        self.package(done=True)
        self.assertNotEqual(before["identity"], self.handoff()["identity"])

    def test_pilot_preview_deployment_gates(self):
        self.proof.unlink(missing_ok=True)
        orders = self.preview_orders(approval=False)
        self.write_multi_order_package(orders)
        self.assertIn("approval", " ".join(self.cli("plan.py", "next", self.folder,
                                                        ok=False)["errors"]))

        orders = self.preview_orders()
        digests = self.multi_order_digests(orders)
        orders[0]["results"] = [
            self.local_attempt("filesystem-linux", digests["01-preview"], "linux.txt"),
            self.local_attempt("filesystem-windows", digests["01-preview"], "windows.txt"),
        ]
        orders[1]["results"] = [self.local_attempt("local-consumer", digests["02-consumer"], "consumer.txt")]
        self.write_multi_order_package(orders)
        result = self.handoff()
        self.assertEqual(result["action"], "complete")
        self.assertEqual(len(result["carried_obligations"]), 1)
        self.assertEqual(result["carried_obligations"][0]["scenario"], "hosted-preview")
        state = self.cli("plan.py", "context", self.folder)
        self.assertEqual(state["eligible"], [])
        self.assertTrue(all(o["state"] == "waiting" for o in state["orders"]))
        self.assertTrue(result["readiness"]["implementation"]["ready"])
        self.assertTrue(result["readiness"]["review"]["ready"])
        self.assertFalse(result["readiness"]["delivery"]["ready"])

        source = self.root / "preview.py"
        source.write_text("changed source")
        self.assertIn("stale", str(self.cli("plan.py", "next", self.folder)))
        source.write_text("source")

        missing = self.folder / "evidence" / "linux.txt"
        missing.unlink()
        self.assertIn("missing proof", str(self.cli("plan.py", "next", self.folder)))
        self.local_attempt("filesystem-linux", digests["01-preview"], "linux.txt")

        proof = self.folder / "evidence/linux.txt"
        proof.write_text("stale local proof")
        stale = self.cli("plan.py", "next", self.folder)
        self.assertIn("changed proof", str(stale))
        self.assertIn("implementation gate blocked", str(self.handoff(ok=False)))

        orders = self.preview_orders()
        digests = self.multi_order_digests(orders)
        orders[0]["results"] = [
            self.local_attempt("filesystem-linux", digests["01-preview"], "linux.txt"),
            self.local_attempt("filesystem-windows", digests["01-preview"], "windows.txt"),
            dict(id="hosted-preview", attempt=1, observed="preview passed", evidence=["evidence/linux.txt"],
                 verdict="pass", revision=self.base, digest=digests["01-preview"], proof_kind="simulated",
                 sha256={"evidence/linux.txt": hashlib.sha256((self.folder / "evidence/linux.txt").read_bytes()).hexdigest()}),
        ]
        orders[1]["results"] = [self.local_attempt("local-consumer", digests["02-consumer"], "consumer.txt")]
        self.write_multi_order_package(orders)
        self.assertIn("proof_kind", " ".join(self.cli("plan.py", "next", self.folder,
                                                        ok=False)["errors"]))

    def test_pilot_credential_blocked_transport(self):
        transport = dict(
            id="01-transport", status="paused", pause_reason="waiting for live provider credentials",
            resume=True, inputs=["transport.py", "source.py"], scenarios=[
                dict(id="transport-fixture"),
                dict(id="provider-check", phase="implement", prerequisites=["live-provider-credentials"],
                     blocking_gate="implement", verification_kind="hosted"),
            ],
        )
        names = ["02-fixtures", "03-pressure", "04-controller-build-reconcile", "05-ui"]
        orders = [transport] + [dict(id=name, inputs=[name + ".py"], depends_on=["01-transport"])
                                 for name in names]
        digests = self.multi_order_digests(orders)
        blocked_proof = self.folder / "evidence/provider-blocked.txt"
        blocked_proof.write_text("provider prerequisite unavailable")
        blocked_rel = blocked_proof.relative_to(self.root).as_posix()
        transport["results"] = [
            self.local_attempt("transport-fixture", digests["01-transport"], "transport.txt"),
            dict(id="provider-check", attempt=1, observed="provider credentials unavailable",
                 evidence=[blocked_rel], verdict="blocked", revision=self.base,
                 digest=digests["01-transport"], proof_kind="local",
                 sha256={blocked_rel: hashlib.sha256(blocked_proof.read_bytes()).hexdigest()}),
        ]
        self.write_multi_order_package(orders)
        before = {path: path.read_bytes() for path in self.folder.rglob("*") if path.is_file()}
        initial = self.cli("plan.py", "next", self.folder)
        planning = self.handoff("plan")
        self.assertEqual(planning["action"], "blocked")
        self.assertTrue(any(d["code"] == "external_verification_bottleneck"
                            for d in planning["diagnostics"]))
        self.assertEqual(initial["eligible"], [])
        self.assertEqual(sum(d["code"] == "unnecessary_start_dependency"
                             for d in initial["diagnostics"]), 4)
        self.assertTrue(any(d["code"] == "external_verification_bottleneck"
                            for d in initial["diagnostics"]))
        self.assertEqual(before, {path: path.read_bytes() for path in self.folder.rglob("*") if path.is_file()})

        for order in orders[1:]:
            order["depends_on"] = []
            order["finishes_after"] = ["01-transport"]
            order["status"] = "in_progress"
            order["resume"] = True
        self.write_multi_order_package(orders)
        ready = self.cli("plan.py", "next", self.folder)
        self.assertEqual(ready["eligible"], names)
        self.assertNotIn("01-transport", ready["eligible"])
        digests = {item["id"]: item["digest"] for item in ready["orders"]}
        for order in orders[1:]:
            order["results"] = [self.local_attempt(order["id"], digests[order["id"]], order["id"] + ".txt")]
        self.write_multi_order_package(orders)
        locally_complete = self.cli("plan.py", "next", self.folder)
        self.assertEqual(locally_complete["eligible"], [])
        for item in locally_complete["orders"][1:]:
            self.assertEqual(item["state"], "waiting")
            self.assertEqual(item["finish_blockers"], ["01-transport"])
            self.assertFalse(any(g.startswith("implement:") for g in item["evidence_gaps"]))
        self.assertIn("implementation gate blocked", str(self.handoff(ok=False)))

    def test_split_identity_delivery_proof_and_tampering(self):
        self.proof.unlink(missing_ok=True)
        orders = self.preview_orders()
        digests = self.multi_order_digests(orders)
        orders[0]["results"] = [
            self.local_attempt("filesystem-linux", digests["01-preview"], "linux.txt"),
            self.local_attempt("filesystem-windows", digests["01-preview"], "windows.txt"),
        ]
        orders[1]["results"] = [self.local_attempt("local-consumer", digests["02-consumer"], "consumer.txt")]
        self.write_multi_order_package(orders)
        first = self.handoff()
        self.assertEqual(first["identity"], first["reviewed_identity"])
        self.assertEqual(first["reviewed_attempt_counts"], {"01-preview/hosted-preview": 0})

        order_file = self.folder / "task-01-preview.md"
        original = order_file.read_text()
        order_file.write_text(original.replace("local check passed", "different observed output", 1))
        changed_attempt = self.handoff()
        self.assertNotEqual(first["reviewed_identity"], changed_attempt["reviewed_identity"])

        modified = order_file.read_text().replace(
            "Hosted preview access is a later check", "Changed approval rationale", 1)
        order_file.write_text(modified)
        stale = self.cli("plan.py", "next", self.folder)
        self.assertIn("stale", str(stale))
        blocked = self.handoff(ok=False)
        self.assertIn("implementation gate blocked", str(blocked))

    def test_delivery_append_only_proof_preserves_reviewed_identity(self):
        self.scenario.update(
            phase="delivery", prerequisites=["hosted preview"], blocking_gate="delivery",
            verification_kind="hosted",
            approval=dict(approved_by="planner", rationale="Run hosted preview after review",
                          scope="delivery"),
        )
        self.config["scenarios"].append(dict(
            id="preview", ac=["AC-TEST-001.1"], owner="01-check", setup="synthetic preview",
            action="open hosted preview", expected="preview is available", check="inspect page",
            surfaces=[], phase="delivery", prerequisites=["hosted preview"], blocking_gate="delivery",
            verification_kind="hosted",
            approval=dict(approved_by="planner", rationale="Run hosted preview after review", scope="delivery"),
        ))
        self.scenario["phase"] = "implement"
        self.scenario["blocking_gate"] = "implement"
        self.scenario["verification_kind"] = "local"
        self.scenario.pop("approval", None)
        self.package()
        self.order.write_text(self.order.read_text().replace("status: pending", "status: in_progress")
                              .replace("## Results", "## Resume\n```json\n" + json.dumps(dict(
                                  progress="local work ready", files="source.py", evidence="reviewed",
                                  remaining="hosted preview", next="record delivery proof"))
                                  + "\n```\n## Results", 1))
        digest = self.cli("plan.py", "next", self.folder)["orders"][0]["digest"]
        local_path = self.proof.relative_to(self.root).as_posix()
        local_result = dict(id="cancel", attempt=1, observed="local smoke passed",
                            evidence=[local_path], verdict="pass", revision=self.base, digest=digest,
                            sha256={local_path: hashlib.sha256(self.proof.read_bytes()).hexdigest()})
        self.order.write_text(self.order.read_text() + "```json\n" + json.dumps([local_result]) + "\n```\n")
        implementation = self.handoff()
        self.assertEqual(implementation["reviewed_attempt_counts"], {"01-check/preview": 0})

        report_path = self.root.parent / (self.root.name + "-review.json")
        self.addCleanup(report_path.unlink, missing_ok=True)
        private = self.root / "private"
        private.mkdir()
        (self.root / ".git/info/exclude").write_text("/private/\n")
        def artifact(name):
            path = private / name
            path.write_text("review " + name)
            return dict(path=str(path), sha256=hashlib.sha256(path.read_bytes()).hexdigest())
        report = dict(
            action="approved", version=1, identity=implementation["identity"],
            judgments={key: dict(verdict="pass", reason="review completed")
                       for key in ("correctness", "coverage", "regression", "evidence")},
            orders={"01-check": {"cancel": dict(action="inspect local smoke", expected="local smoke passed",
                observed="local smoke passed", verdict="pass", proof=artifact("review-proof"), layouts={})}},
            probe=dict(order="01-check", scenario="cancel", action="press Escape",
                       expected="draft retained", observed="draft remains", verdict="pass",
                       proof=artifact("probe-proof")),
            deferred_obligations=implementation["carried_obligations"],
            reviewed_attempt_counts=implementation["reviewed_attempt_counts"],
            outstanding_delivery_obligations=implementation["carried_obligations"],
            reviewed_scenarios=[],
        )
        report_path.write_text(json.dumps(report))
        self.assertIn("delivery gate blocked", str(self.handoff("delivery", ok=False, report=report_path)))

        proof = self.folder / "evidence/hosted.txt"
        proof.write_text("hosted preview passed")
        relative = proof.relative_to(self.root).as_posix()
        result = dict(id="preview", attempt=1, observed="preview is available", evidence=[relative],
                      verdict="pass", revision=self.base, digest=digest, proof_kind="hosted",
                      sha256={relative: hashlib.sha256(proof.read_bytes()).hexdigest()})
        body = self.order.read_text()
        body = body.replace("status: in_progress", "status: done", 1)
        attempts = json.loads(body.split("## Results\n```json\n", 1)[1].split("\n```", 1)[0])
        attempts.append(result)
        body = body.split("## Results\n", 1)[0] + "## Results\n```json\n" + json.dumps(attempts) + "\n```\n"
        self.order.write_text(body)
        self.manifest.write_text(self.manifest.read_text().replace("[ ]", "[x]", 1))
        manifest = self.manifest.read_text().replace("---\n", "---\nstatus: done\n", 1)
        self.manifest.write_text(manifest + "\n## Verification results\nAll local checks passed.\n")
        delivered = self.handoff("delivery", report=report_path)
        self.assertEqual(delivered["reviewed_identity"], implementation["reviewed_identity"])
        self.assertNotEqual(delivered["delivery_identity"], implementation["reviewed_identity"])

        report = json.loads(report_path.read_text())
        report["reviewed_attempt_counts"]["01-check/preview"] = 1
        report_path.write_text(json.dumps(report))
        self.assertIn("reviewed", str(self.handoff("delivery", ok=False, report=report_path)))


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

    def write_orders(self, orders):
        for path in self.path.glob("task-*.md"):
            path.unlink()
        lines = []
        for order in orders:
            name = order["id"]
            filename = f"task-{name}.md"
            lines.append(f"- [ ] [{name}]({filename})\n")
            inputs = order.get("inputs", [name + ".py"])
            for source in inputs:
                (self.root / source).write_text("fixture")
            scenarios = order.get("scenarios", [dict(id=name, ac=["AC-TEST-001.1"],
                owner=name, setup="prepare fixture", action="run check", expected="pass",
                check="inspect output", surfaces=[])])
            for scenario in scenarios:
                scenario.setdefault("ac", ["AC-TEST-001.1"])
                scenario.setdefault("owner", name)
                scenario.setdefault("setup", "prepare fixture")
                scenario.setdefault("action", "run check")
                scenario.setdefault("expected", "pass")
                scenario.setdefault("check", "inspect output")
                scenario.setdefault("surfaces", [])
            config = dict(version=1, inputs=inputs, scenarios=scenarios)
            metadata = {
                "id": name,
                "plan": "plan.md",
                "wave": order.get("wave", len(lines)),
                "status": order.get("status", "pending"),
                "specification_version": 1,
                "requirements": ["REQ-TEST-001"],
                "system_design": ["../../specs/platform/system-design/example.md"],
                "acceptance_criteria": ["AC-TEST-001.1"],
                "depends_on": order.get("depends_on", []),
                "finishes_after": order.get("finishes_after", []),
            }
            if order.get("pause_reason"):
                metadata["pause_reason"] = order["pause_reason"]
            frontmatter = "---\n" + "".join(
                f"{key}: {json.dumps(value)}\n" for key, value in metadata.items()
            ) + "---\n"
            body = ("## Scenarios\n```json\n" + json.dumps(config) + "\n```\n"
                    "## Verification\n```bash\npython3 source.py\n```\n")
            if order.get("resume"):
                body += ("## Resume\n```json\n" + json.dumps(dict(
                    progress="local work recorded", files=", ".join(inputs),
                    evidence="current proof", remaining="external gate", next="resume after gate"))
                    + "\n```\n")
            body += "## Results\n"
            if order.get("results"):
                body += "```json\n" + json.dumps(order["results"]) + "\n```\n"
            (self.path / filename).write_text(frontmatter + body)
        (self.path / "plan.md").write_text(
            "---\nrequirements: [REQ-TEST-001]\n"
            "system_design: [../../specs/platform/system-design/example.md]\n---\n"
            + "".join(lines)
        )

    def result_for(self, order, digest, attempt=1, verdict="pass", **extra):
        evidence = extra.pop("evidence", [f"run/{order}.txt"])
        hashes = {path: self.proof(path) for path in evidence}
        return dict(id=order, attempt=attempt, observed="expected output", evidence=evidence,
                    verdict=verdict, revision="fixture", digest=digest, sha256=hashes, **extra)

    def test_legacy_dependencies_keep_status_checklist_behavior(self):
        self.edit(self.first, "status: pending", "status: done")
        self.edit(self.second, "status: pending", "status: done")
        self.edit(self.path / "plan.md", "- [ ]", "- [x]")

        result = self.query()

        self.assertEqual(result["action"], "complete")
        self.assertEqual(result["errors"], [])

    def test_versioned_consumer_requires_evidence_from_legacy_dependency(self):
        other = self.path.parent / "other"
        other.mkdir()
        (other / "plan.md").write_text(
            "---\nrequirements: [REQ-TEST-001]\n"
            "system_design: [../../specs/platform/system-design/example.md]\n---\n"
            "- [x] [legacy](task-01-legacy.md)\n"
        )
        (other / "task-01-legacy.md").write_text(
            "---\nrequirements: [REQ-TEST-001]\n"
            "system_design: [../../specs/platform/system-design/example.md]\n"
            "id: 01-legacy\nplan: plan.md\nwave: 1\nstatus: done\n"
            "acceptance_criteria: [AC-TEST-001.1]\n"
            "depends_on: []\nfinishes_after: []\n---\n"
            "## Results\nLegacy completion has no structured evidence.\n"
        )

        dependency = "../other/task-01-legacy.md"
        for edge in ("depends_on", "finishes_after"):
            self.write_orders([dict(id="02-versioned", wave=2, **{edge: [dependency]})])
            result = self.query()
            child = result["orders"][0]

            self.assertFalse(result["readiness"]["implementation"]["ready"])
            self.assertEqual(child["can_finish"], False)
            if edge == "depends_on":
                self.assertEqual(child["start_blockers"], [dependency])
                self.assertEqual(result["eligible"], [])
            else:
                self.assertEqual(child["start_blockers"], [])
                self.assertEqual(child["finish_blockers"], [dependency])
                self.assertEqual(result["eligible"], ["02-versioned"])

        self.write_orders([dict(id="02-versioned", wave=2, depends_on=[dependency]),
                           dict(id="03-legacy", wave=2, depends_on=[dependency])])
        legacy = self.path / "task-03-legacy.md"
        legacy.write_text("\n".join(line for line in legacy.read_text().splitlines()
                                    if not line.startswith("specification_version:")))
        for gate in self.query()["readiness"].values():
            blockers = {b["id"]: b["dependencies"] for b in gate["blockers"]}
            self.assertEqual(blockers, {"02-versioned": [dependency], "03-legacy": []})

    def test_document_inputs_are_validated_even_when_hashed_automatically(self):
        self.write_orders([dict(id="01-check", inputs=[str(self.path / "plan.md")])])
        result = self.query(ok=False)
        self.assertIn("unsafe input", str(result["errors"]))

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

    def test_context_accepts_bare_folder_name_and_reports_expected_path(self):
        def context(folder, ok=True):
            result = subprocess.run(
                [sys.executable, ROOT / "scripts/plan.py", "context", str(folder), "--json"],
                cwd=self.root, capture_output=True, text=True,
            )
            self.assertEqual(result.returncode, 0 if ok else 1, result.stdout + result.stderr)
            return json.loads(result.stdout)

        full_path = context(Path("docs/plans/example"))
        bare_name = context("example")
        self.assertEqual(bare_name, full_path)

        unknown = context("missing", ok=False)
        self.assertIn("docs/plans/<initiative>", " ".join(unknown["errors"]))

        nested = context(Path("docs/plans/example/nested"), ok=False)
        self.assertIn("docs/plans/<initiative>", " ".join(nested["errors"]))

        alias = self.root / "docs/plans/alias"
        alias.symlink_to(self.path, target_is_directory=True)
        symlink = context(Path("docs/plans/alias"), ok=False)
        self.assertIn("docs/plans/<initiative>", " ".join(symlink["errors"]))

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

    def test_phased_scenario_schema_and_approval(self):
        scenario = dict(id="hosted-preview", ac=["AC-TEST-001.1"],
                        phase="delivery", prerequisites=["preview environment"],
                        blocking_gate="delivery", verification_kind="hosted",
                        approval=dict(approved_by="planner", rationale="Hosted access unavailable",
                                      scope="delivery"))
        self.write_orders([dict(id="01-preview", scenarios=[scenario])])
        valid = self.query()
        self.assertIn("delivery: hosted-preview", valid["orders"][0]["evidence_gaps"])
        self.write_orders([dict(id="01-preview", scenarios=[{k: v for k, v in scenario.items()
                                                               if k != "approval"}])])
        self.assertIn("approval", " ".join(self.query(False)["errors"]))
        scenario["approval"]["scope"] = "review"
        self.write_orders([dict(id="01-preview", scenarios=[scenario])])
        self.assertIn("scope", " ".join(self.query(False)["errors"]))
        invalid_external = dict(id="external", ac=["AC-TEST-001.1"],
                                verification_kind="hosted")
        self.write_orders([dict(id="01-preview", scenarios=[invalid_external])])
        self.assertIn("prerequisites", " ".join(self.query(False)["errors"]))
        invalid_gate = dict(id="review-check", ac=["AC-TEST-001.1"], phase="review")
        self.write_orders([dict(id="01-preview", scenarios=[invalid_gate])])
        self.assertIn("blocking_gate", " ".join(self.query(False)["errors"]))

    def test_dependency_diagnostics_read_only(self):
        self.write_orders([dict(id="01-independent"),
                           dict(id="02-consumer", depends_on=["01-independent"])])
        original = {p: p.read_bytes() for p in self.path.rglob("*") if p.is_file()}
        result = self.query()
        diagnostics = result["diagnostics"]
        self.assertTrue(any(d["code"] == "unnecessary_start_dependency"
                            for d in diagnostics))
        for args in (("validate", PACKAGE, "--json"),
                     ("handoff", PACKAGE, "--phase", "plan", "--json")):
            run = subprocess.run([sys.executable, ROOT / "scripts/plan.py", *args],
                                 cwd=self.root, capture_output=True, text=True)
            self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
            payload = json.loads(run.stdout)
            self.assertTrue(any(d["code"] == "unnecessary_start_dependency"
                                for d in payload["diagnostics"]))
        self.assertEqual(original, {p: p.read_bytes() for p in self.path.rglob("*") if p.is_file()})

    def test_blocker_exhausts_independent_work_without_reselect(self):
        transport = dict(id="01-transport", status="paused", pause_reason="waiting for provider",
                         resume=True, inputs=["transport.py"], scenarios=[
            dict(id="provider-check", ac=["AC-TEST-001.1"], prerequisites=["live-provider-credentials"],
                 phase="implement", blocking_gate="implement", verification_kind="hosted")])
        orders = [transport]
        for index, name in enumerate(("02-fixtures", "03-pressure", "04-controller-build-reconcile", "05-ui"), 2):
            orders.append(dict(id=name, wave=index, depends_on=["01-transport"], inputs=[name + ".py"]))
        self.write_orders(orders)
        blocked = self.query()
        self.assertEqual(blocked["eligible"], [])
        self.assertEqual(sum(d["code"] == "unnecessary_start_dependency" for d in blocked["diagnostics"]), 4)

        for order in orders[1:]:
            order["depends_on"] = []
            order["finishes_after"] = ["01-transport"]
            order["status"] = "in_progress"
            order["resume"] = True
        self.write_orders(orders)
        digests = {item["id"]: item["digest"] for item in self.query()["orders"]}
        for order in orders[1:]:
            order["results"] = [self.result_for(order["id"], digests[order["id"]])]
        self.write_orders(orders)
        result = self.query()
        self.assertEqual(result["eligible"], [])
        for item in result["orders"][1:]:
            self.assertEqual(item["state"], "waiting")
            self.assertEqual(item["finish_blockers"], ["01-transport"])
            self.assertFalse(item["evidence_gaps"])

    def test_phase_specific_finishes_after_no_deadlock(self):
        preview = dict(id="01-preview", status="in_progress", resume=True, inputs=["preview.py"],
                      scenarios=[
            dict(id="local-startup", ac=["AC-TEST-001.1"]),
            dict(id="hosted-preview", ac=["AC-TEST-001.1"], phase="delivery",
                 prerequisites=["hosted preview"], blocking_gate="delivery",
                 verification_kind="hosted", approval=dict(approved_by="planner",
                 rationale="External environment is unavailable", scope="delivery"))])
        downstream = dict(id="02-consumer", status="in_progress", resume=True,
                          finishes_after=["01-preview"], inputs=["consumer.py"])
        self.write_orders([preview, downstream])
        digests = {item["id"]: item["digest"] for item in self.query()["orders"]}
        preview["results"] = [self.result_for("local-startup", digests["01-preview"])]
        downstream["results"] = [self.result_for("02-consumer", digests["02-consumer"])]
        self.write_orders([preview, downstream])
        result = self.query()
        self.assertTrue(result["readiness"]["implementation"]["ready"])
        self.assertTrue(result["readiness"]["review"]["ready"])
        self.assertFalse(result["readiness"]["delivery"]["ready"])
        self.assertEqual(result["orders"][1]["finish_blockers"], [])
        downstream = next(item for item in result["readiness"]["delivery"]["blockers"]
                          if item["id"] == "02-consumer")
        self.assertEqual(downstream["dependencies"], ["01-preview"])

    def test_phased_gates_negative_legacy_and_resumed(self):
        # Omitted fields keep the existing version-1 defaults and continuation behavior.
        self.assertEqual(self.query()["orders"][0]["state"], "ready")
        order = dict(id="01-deferred", status="in_progress", resume=True,
                     scenarios=[dict(id="hosted", ac=["AC-TEST-001.1"], phase="delivery",
                         prerequisites=["preview"], blocking_gate="delivery", verification_kind="hosted",
                         approval=dict(approved_by="planner", rationale="Wait for preview", scope="delivery"))])
        self.write_orders([order])
        digest = self.query()["orders"][0]["digest"]
        attempt = self.result_for("hosted", digest, verdict="pass", proof_kind="simulated")
        order["results"] = [attempt]
        self.write_orders([order])
        self.assertIn("proof_kind", " ".join(self.query(False)["errors"]))
        order["results"] = [self.result_for("hosted", digest, verdict="fail", proof_kind="local")]
        self.write_orders([order])
        failed = self.query()
        self.assertFalse(failed["readiness"]["implementation"]["ready"])
        self.assertFalse(failed["orders"][0]["can_finish"])


if __name__ == "__main__":
    unittest.main()
