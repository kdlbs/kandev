#!/usr/bin/env python3
"""Execute required-gate shell programs against dependency outcome fixtures."""
import os
from pathlib import Path
import re
import subprocess
import tempfile
import textwrap
import unittest

ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = ROOT / ".github/workflows"


def gate(workflow, job):
    source = (WORKFLOWS / workflow).read_text().split(f"  {job}:\n", 1)[1]
    source = re.split(r"\n  [\w-]+:\n", source)[0]
    marker = "      - name: Verify required jobs and evidence\n"
    if marker in source:
        step = source.split(marker, 1)[1].split("\n      - name: ", 1)[0]
    else:
        step = source.rsplit("      - name: ", 1)[1]
    script = textwrap.dedent(step.split("        run: |\n", 1)[1])
    env = {key: "success" for key in re.findall(r"^          (\w+_RESULT):", step, re.M)}
    return source, script, env


class GateTests(unittest.TestCase):
    def test_review_first_full_ci_keeps_one_shot_admission_and_suite_routes(self):
        full_ci = (WORKFLOWS / "full-ci.yml").read_text()
        self.assertIn("pull_request:", full_ci)
        self.assertIn("types: [labeled]", full_ci)
        self.assertIn("github.event.action == 'labeled'", full_ci)
        self.assertIn("github.event.label.name == 'run-full-ci'", full_ci)
        self.assertIn("vars.KANDEV_REVIEW_FIRST_CI == 'true'", full_ci)
        self.assertNotIn("pull_request_target:", full_ci)
        self.assertNotIn(": write", full_ci)
        self.assertIn("github.event.pull_request.number", full_ci)
        self.assertIn("github.event.pull_request.head.sha", full_ci)
        self.assertIn("cancel-in-progress: false", full_ci)
        self.assertNotIn("workflow_dispatch:", full_ci)
        self.assertIn("ref: ${{ github.event.pull_request.base.sha }}", full_ci)
        for reusable_workflow in (
            "backend-tests.yml",
            "frontend-tests.yml",
            "e2e-tests.yml",
            "sso-account-lifecycle-validation.yml",
        ):
            use = f"    uses: ./.github/workflows/{reusable_workflow}\n"
            self.assertIn(use, full_ci)
            caller = re.split(r"\n  [\w-]+:\n", full_ci.split(use, 1)[1])[0]
            self.assertIn("    with:\n      full_suite: true\n", caller)
        self.assertIn("vars.KANDEV_REVIEW_FIRST_CI == 'true'", full_ci)
        self.assertIn("needs.admission.outputs.run_sso == 'true'", full_ci)
        self.assertIn("pull-requests: read", full_ci)
        self.assertNotIn("actions: write", full_ci)
        self.assertNotIn("contents: write", full_ci)
        self.assertIn("backend.outputs.verdict", full_ci)
        self.assertIn("sso.outputs.verdict", full_ci)
        for terminal_name in (
            "Run Backend Tests",
            "Frontend Tests Passed",
            "E2E Tests Passed",
        ):
            # Skipped label runs must not claim the existing automatic checks.
            self.assertIn(
                "name: ${{ needs.admission.outputs.admit == 'true' && '"
                + terminal_name + "' || 'Not requested - " + terminal_name + "' }}",
                full_ci,
            )
        self.assertIn("backend.outputs.verdict", full_ci)
        self.assertIn("frontend.outputs.verdict", full_ci)
        self.assertIn("e2e.outputs.verdict", full_ci)

        for workflow_name, terminal_job in (
            ("backend-tests.yml", "test"),
            ("frontend-tests.yml", "frontend-gate"),
            ("e2e-tests.yml", "e2e-report"),
            ("sso-account-lifecycle-validation.yml", "sso-gate"),
        ):
            source = (WORKFLOWS / workflow_name).read_text()
            with self.subTest(workflow=workflow_name):
                self.assertIn("workflow_call:", source)
                self.assertIn("full_suite:", source)
                self.assertIn("outputs:", source)
                self.assertIn("jobs." + terminal_job + ".outputs.verdict", source)

        backend = (WORKFLOWS / "backend-tests.yml").read_text()
        frontend = (WORKFLOWS / "frontend-tests.yml").read_text()
        e2e = (WORKFLOWS / "e2e-tests.yml").read_text()
        for workflow in (backend, frontend, e2e):
            self.assertIn("vars.KANDEV_REVIEW_FIRST_CI != 'true'", workflow)
            self.assertIn("inputs.full_suite", workflow)
            self.assertIn("merge_group:", workflow)
            self.assertIn("workflow_dispatch:", workflow)
        self.assertIn("inputs.full_suite ||", backend)
        self.assertIn("needs.changes.outputs.full == 'true'", backend)
        self.assertIn("FULL_REQUIRED: ${{ needs.changes.outputs.full }}", backend)
        static_checks = re.split(r"\n  [\w-]+:\n", backend.split("  static_checks:\n", 1)[1])[0]
        self.assertIn("if: needs.changes.outputs.run == 'true'", static_checks)
        self.assertNotIn("outputs.full", static_checks)
        self.assertIn("inputs.full_suite ||", frontend)
        self.assertIn("needs.changes.outputs.full == 'true'", frontend)
        self.assertIn("steps.test-only.outputs.run || steps.detect.outputs.run", e2e)
        self.assertIn("inputs.full_suite || vars.KANDEV_REVIEW_FIRST_CI != 'true'", e2e)
        self.assertIn("needs.changes.outputs.full == 'true'", e2e)

        gate_workflow = (WORKFLOWS / "full-ci-gate.yml").read_text()
        self.assertIn("pull_request_target:", gate_workflow)
        self.assertIn("workflow_run:", gate_workflow)
        self.assertIn("merge_group:", gate_workflow)
        self.assertIn("workflow_dispatch:", gate_workflow)
        self.assertIn("statuses: write", gate_workflow)
        # An existing PR's event base can predate the workflow and its helper.
        checkouts = re.findall(r"^          ref: (.+)$", gate_workflow, re.M)
        trusted_ref = (
            "${{ github.event_name == 'pull_request_target' && github.workflow_sha || "
            "github.event_name == 'merge_group' && github.event.merge_group.base_sha "
            "|| 'refs/heads/main' }}"
        )
        self.assertEqual(
            checkouts, [trusted_ref, trusted_ref, "${{ github.workflow_sha }}"]
        )
        self.assertIn("refs/heads/main", gate_workflow)
        self.assertIn("persist-credentials: false", gate_workflow)
        self.assertNotIn("pull_request_review:", gate_workflow)
        self.assertIn("Full CI Review Signal", gate_workflow)
        self.assertIn("actions: read", gate_workflow)
        review_signal = (WORKFLOWS / "full-ci-review-signal.yml").read_text()
        self.assertIn("pull_request_review:", review_signal)
        self.assertIn("permissions: {}", review_signal)
        self.assertIn("actions/upload-artifact@", review_signal)
        self.assertNotIn("actions/checkout@", review_signal)
        checkout = gate_workflow.split("uses: actions/checkout@", 1)[1].split("\n\n", 1)[0]
        self.assertNotIn("github.event.pull_request.head.sha", checkout)
        self.assertEqual(gate_workflow.count("uses: actions/download-artifact@"), 1)
        review_signal_download = gate_workflow.split(
            "uses: actions/download-artifact@", 1
        )[1].split("\n\n", 1)[0]
        self.assertIn("name: full-ci-review-signal", review_signal_download)
        self.assertIn("repository: ${{ github.repository }}", review_signal_download)
        self.assertIn("run-id: ${{ github.event.workflow_run.id }}", review_signal_download)
        self.assertNotIn("pull_request:", gate_workflow)
        gate_script = (ROOT / ".github/scripts/full-ci-gate.py").read_text()
        for required_job in (
            "Run Backend Tests",
            "Frontend Tests Passed",
            "E2E Tests Passed",
            "Architecture boundaries do not regress",
            "All action refs are SHA-pinned",
            "Harness files pass lint",
        ):
            self.assertIn(required_job, gate_script)
        self.assertIn('"Full CI Gate"', gate_script)
        self.assertIn("workflow_path(run.get(\"path\"), repository_name(api))", gate_script)

    def test_selected_workflows(self):
        import importlib
        shadow = importlib.import_module("ci-shadow")
        source = (WORKFLOWS / "e2e-tests.yml").read_text()
        self.assertIn("fromJSON(needs.build.outputs.allocation).e2e_matrix", source)
        for enabled, hosts in [('false', ['ubuntu-latest']*2), ('true', ['burst']*2)]:
            plan = shadow.allocation(2, 1, '123', enabled, '100', 'burst')
            self.assertEqual([r['runner'] for r in plan['e2e_matrix']['include']], hosts)
            self.assertEqual(plan['docker'], [1])
        for invalid in [(0,1),(29,1),(2,0),(2,7)]:
            with self.assertRaises(ValueError):
                shadow.allocation(*invalid, '123', 'false', '', '')

    def test_required_evidence(self):
        import importlib
        shadow = importlib.import_module("ci-shadow")
        identity = dict(sha='a',runId='4',runAttempt='1')
        cases = [dict(project='chromium',file='tests/a',testId='a',outcome='expected')]
        catalog = dict(source=identity,cases=cases)
        proposal = dict(impact=dict(merge='a',mode='selected'),files=['tests/a'],count=1,dockerCount=1)
        shards = [dict(cohort=c,shard=1,shardCount=1,exitCode=0) for c in ('normal','containers')]
        shadow.verify(proposal, catalog, identity, cases, shards)
        for bad in ([], shards[:1], shards*2, [shards[0],dict(shards[1],exitCode=1)]):
            with self.assertRaises(ValueError):
                shadow.verify(proposal,catalog,identity,cases,bad)
        for bad in (dict(identity,sha='b'),dict(identity,runAttempt='2')):
            with self.assertRaises(ValueError):
                shadow.verify(proposal,catalog,bad,cases,shards)

    # @covers AC-PLATFORM-CI-PERFORMANCE-005.4
    def test_all_required_gates_reject_unknown_skips_failures_and_cancellations(self):
        for workflow, job in [("frontend-tests.yml", "frontend-gate"),
                              ("backend-tests.yml", "test"), ("e2e-tests.yml", "e2e-report")]:
            with self.subTest(workflow=workflow), tempfile.TemporaryDirectory() as directory:
                source, script, env = gate(workflow, job)
                env.update(RUN_REQUIRED="true", SIDEBAR_REQUIRED="false",
                           FULL_REQUIRED="true",
                           RUNNER_PLAN="{}", SKIP_REASON="irrelevant-paths",
                           GITHUB_STEP_SUMMARY=str(Path(directory)/"summary"),
                           GITHUB_OUTPUT=str(Path(directory)/"output"))
                # The consolidated report must prove reports exist, not only green shard jobs.
                for filename in ("apps/web/e2e/retry-summary.json", "apps/web/e2e/timing-profile.json", "apps/web/e2e/merged-report.json"):
                    target = Path(directory) / filename
                    target.parent.mkdir(parents=True, exist_ok=True)
                    target.write_text("{}")
                if "SIDEBAR_RESOURCES_RESULT" in env:
                    env["SIDEBAR_RESOURCES_RESULT"] = "skipped"

                def run(overrides):
                    return subprocess.run(["bash", "-c", script], env={**os.environ, **env, **overrides},
                                          cwd=directory, capture_output=True, text=True).returncode

                self.assertEqual(run({}), 0)
                self.assertNotEqual(run({"RUNNER_PLAN": ""}), 0)
                for key in [k for k in env if k.endswith("_RESULT") and k != "SIDEBAR_RESOURCES_RESULT"]:
                    for outcome in ("failure", "cancelled", "skipped", ""):
                        self.assertNotEqual(run({key: outcome}), 0, (workflow, key, outcome))
                skipped = {k: "skipped" for k in env if k.endswith("_RESULT") and k not in ("CHANGES_RESULT", "REPORT_RESULT")}
                self.assertEqual(run({**skipped, "RUN_REQUIRED": "false"}), 0)
                self.assertNotEqual(run({**skipped, "RUN_REQUIRED": ""}), 0)
                quick = {"RUN_REQUIRED": "true", "FULL_REQUIRED": "false"}
                if job == "test":
                    quick["STATIC_CHECKS_RESULT"] = "success"
                elif job == "frontend-gate":
                    quick["FRONTEND_RESULT"] = "success"
                self.assertEqual(run({**skipped, **quick}), 0)
                if job == "test":
                    self.assertEqual(run({**skipped, "RUN_REQUIRED": "false", "SIDEBAR_REQUIRED": "true", "SIDEBAR_RESOURCES_RESULT": "success"}), 0)
                    self.assertNotEqual(run({"SIDEBAR_REQUIRED": "true", "SIDEBAR_RESOURCES_RESULT": "skipped"}), 0)
                    self.assertNotEqual(run({"SIDEBAR_REQUIRED": ""}), 0)

                if job == "e2e-report":
                    selected = dict(KANDEV_E2E_SELECTION='storage', E2E_KUBERNETES_COMPATIBILITY_RESULT='skipped')
                    self.assertEqual(run(selected), 0)
                    self.assertNotEqual(run(dict(selected, E2E_CONTAINERS_RESULT='skipped')), 0)
                    self.assertNotEqual(run(dict(selected, E2E_RESULT='cancelled')), 0)
                    self.assertIn("E2E Tests Passed", source)
                    self.assertIn("if: always()", source)
                    Path(directory, "apps/web/e2e/merged-report.json").unlink()
                    self.assertNotEqual(run({}), 0)

    def test_sso_browser_uses_the_tested_revision_and_contributes_to_verdict(self):
        workflow = "sso-account-lifecycle-validation.yml"
        text = (WORKFLOWS / workflow).read_text()
        browser = text.split("\n  access-ui-browser:\n", 1)[1].split("\n  prerequisite-focused:\n", 1)[0]
        self.assertIn("if: inputs.full_suite || vars.KANDEV_REVIEW_FIRST_CI != 'true'", browser)
        self.assertIn("ref: ${{ github.sha }}", browser)
        self.assertIn('test "$(git rev-parse HEAD)" = "$EXPECTED_TESTED_REVISION"', browser)
        source, script, results = gate(workflow, "sso-gate")
        self.assertIn("needs: [validate, prerequisite-focused, access-ui-browser]", source)
        with tempfile.TemporaryDirectory() as directory:
            for expected, conclusion in (("true", "success"), ("false", "skipped")):
                for browser_result in ("success", "skipped", "failure", "cancelled", ""):
                    env = {
                        **os.environ,
                        **dict.fromkeys(results, conclusion),
                        "EXPECT_RUN": expected,
                        "BROWSER_RESULT": browser_result,
                        "GITHUB_OUTPUT": str(Path(directory) / "output"),
                    }
                    result = subprocess.run(["bash", "-c", script], env=env, capture_output=True)
                    self.assertEqual(result.returncode == 0, browser_result == conclusion)

    def test_unknown_pr_base_runs_e2e_instead_of_creating_an_exemption(self):
        workflow = (WORKFLOWS / "e2e-tests.yml").read_text()
        step = workflow.split("      - name: Detect relevant changes\n", 1)[1].split("      - name:", 1)[0]
        script = textwrap.dedent(step.split("        run: |\n", 1)[1])
        with tempfile.TemporaryDirectory() as directory:
            subprocess.run(["git", "init", "-q", directory], check=True)
            output = Path(directory) / "outputs"
            result = subprocess.run(["bash", "-c", script], cwd=directory, capture_output=True, text=True,
                                    env={**os.environ, "EVENT_NAME": "pull_request", "BASE_REF": "missing",
                                         "GITHUB_OUTPUT": str(output)})
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn("run=true", output.read_text())

    def test_each_shard_requires_its_blob_upload(self):
        workflow = (WORKFLOWS / "e2e-tests.yml").read_text()
        for name in ("Upload blob report", "Upload containers blob report"):
            step = workflow.split(f"      - name: {name}\n", 1)[1].split("      - name:", 1)[0]
            self.assertIn("if-no-files-found: error", step)

    def test_go_test_exemption_only_overrides_a_verified_relevant_pr_diff(self):
        workflow = (WORKFLOWS / "e2e-tests.yml").read_text()
        self.assertIn("run: ${{ steps.test-only.outputs.run || steps.detect.outputs.run }}", workflow)
        self.assertIn("if: github.event_name == 'pull_request' && steps.detect.outputs.run == 'true' && steps.detect.outputs.base != ''", workflow)
        self.assertIn("BASE_SHA: ${{ steps.detect.outputs.base }}", workflow)
        self.assertIn('ci-test-only-changes.py --base "$BASE_SHA" --event pull_request', workflow)
        self.assertIn("SKIP_REASON: ${{ needs.changes.outputs.reason }}", workflow)

    def test_bootstrap_does_not_wait_for_a_separate_allocation_job(self):
        for workflow in ("backend-tests.yml", "frontend-tests.yml", "e2e-tests.yml"):
            source = (WORKFLOWS / workflow).read_text()
            self.assertNotIn("  runner_plan:\n", source)
            changes = re.split(r"\n  [\w-]+:\n", source.split("  changes:\n", 1)[1])[0]
            self.assertNotIn("    needs:", changes)
            self.assertIn("plan: ${{ steps.plan.outputs.plan }}", changes)
        self.assertNotIn("  e2e-gate:\n", (WORKFLOWS / "e2e-tests.yml").read_text())


if __name__ == "__main__":
    unittest.main()
