#!/usr/bin/env python3
"""Contract tests for external runner planner wiring and protected jobs."""

import json
from pathlib import Path
import re
import runpy
import unittest


REPO_ROOT = Path(__file__).resolve().parents[2]
WORKFLOW_ROOT = REPO_ROOT / ".github" / "workflows"
PLAN_SCRIPT = REPO_ROOT / ".github" / "scripts" / "runner-plan.py"


def job_block(workflow: str, job: str, next_job: str | None) -> str:
    marker = f"  {job}:\n"
    _, separator, remainder = workflow.partition(marker)
    if not separator:
        raise AssertionError(f"Workflow has no {job} job")
    if next_job is None:
        return remainder
    return remainder.partition(f"\n  {next_job}:\n")[0]


class ExternalRunnerWorkflowContractTest(unittest.TestCase):
    def assert_planner(
        self, workflow_name: str, workflow_key: str, families: tuple[str, ...]
    ) -> str:
        workflow = (WORKFLOW_ROOT / workflow_name).read_text(encoding="utf-8")
        planner = workflow.split("  changes:\n", 1)[1].split("      - name: Detect relevant changes", 1)[0]
        self.assertIn("plan: ${{ steps.plan.outputs.plan }}", planner)
        self.assertIn("uses: ./.github/actions/plan-external-runners", planner)
        self.assertIn(f"workflow: {workflow_key}", planner)
        self.assertIn("families: >-", planner)
        self.assertIn("run-id: ${{ github.run_id }}", planner)
        self.assertIn("burst: ${{ vars.KANDEV_CI_EXTERNAL_ENABLED }}", planner)
        self.assertIn("percent: ${{ vars.KANDEV_CI_EXTERNAL_PERCENT }}", planner)
        self.assertIn("light-label: ${{ vars.KANDEV_CI_RUNNER_LIGHT }}", planner)
        self.assertIn("standard-label: ${{ vars.KANDEV_CI_RUNNER_STANDARD }}", planner)
        for family in families:
            self.assertIn(f'"name":"{family}"', planner)
        return workflow

    # @covers AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.4
    def test_burst_permission_boundary(self) -> None:
        for key, eligible in {
            "backend": {"changes", "static_checks", "test_shards", "repository_tests", "test"},
            "frontend": {"changes", "frontend", "frontend_tests", "frontend-gate"},
            "e2e": {"changes", "build", "e2e"},
        }.items():
            workflow = (WORKFLOW_ROOT / f"{key}-tests.yml").read_text()
            self.assertNotIn("pull_request_target:", workflow)
            self.assertNotRegex(workflow, r"(?m): (write|write-all)\s*$")
            jobs = re.split(r"^  ([\w-]+):\n", workflow.split("\njobs:\n", 1)[1], flags=re.M)
            self.assertLessEqual(eligible, set(jobs[1::2]))
            for name, body in zip(jobs[1::2], jobs[2::2]):
                with self.subTest(workflow=key, job=name):
                    if name not in eligible:
                        label = "windows-latest" if name == "test-windows" else "ubuntu-latest"
                        self.assertIn(f"    runs-on: {label}\n", body)
                        continue
                    self.assertNotIn("secrets.", body)
                    for checkout in body.split("uses: actions/checkout@")[1:]:
                        self.assertIn("persist-credentials: false", checkout.split("\n      - ", 1)[0])

    # @covers AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.1
    # @covers AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.3
    def test_burst_prerequisites(self) -> None:
        for key, job, tier in (
            ("backend", "changes", "LIGHT"), ("frontend", "changes", "LIGHT"),
            ("e2e", "changes", "LIGHT"), ("e2e", "build", "STANDARD"),
        ):
            with self.subTest(workflow=key, job=job):
                workflow = (WORKFLOW_ROOT / f"{key}-tests.yml").read_text()
                body = job_block(workflow, job, None)
                selector = body.split("    runs-on: ", 1)[1].split("\n    timeout-minutes:", 1)[0]
                selector = " ".join(selector.removeprefix(">-").split())
                match = re.fullmatch(
                    r"\$\{\{ vars.KANDEV_CI_EXTERNAL_ENABLED == 'true' && "
                    r"contains\(fromJSON\('([^']+)'\), vars.KANDEV_CI_EXTERNAL_PERCENT\) && "
                    r"vars.KANDEV_CI_RUNNER_" + tier + r" \|\| 'ubuntu-latest' \}\}", selector,
                )
                self.assertIsNotNone(match, selector)
                self.assertEqual(json.loads(match[1]), [str(n) for n in range(1, 101)])

    # @covers AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.2
    def test_real_workflow_allocations(self) -> None:
        build_plan = runpy.run_path(str(PLAN_SCRIPT))["build_plan"]
        for key, counts in {
            "backend": {"test_shards": 4, "repository_tests": 3},
            "frontend": {"frontend_tests": 2},
            "e2e": {"e2e": 28},
        }.items():
            workflow = (WORKFLOW_ROOT / f"{key}-tests.yml").read_text()
            families = json.loads(workflow.split("families: >-", 1)[1].split("burst:", 1)[0])

            def plan(enabled, percent):
                return build_plan(workflow=key, run_id="102", families=families, burst=enabled,
                                  percent=percent, light_label="light", standard_label="standard").plan

            half = plan("true", "50")
            self.assertEqual(half, plan("true", "50"))
            hosted = plan("true", "0")
            self.assertEqual(hosted, plan("false", "100"))
            full = plan("true", "100")
            if key == "backend":
                self.assertEqual(full["static_checks_runner"], "standard")
                self.assertEqual(full["test_runner"], "light")
            for family, count in counts.items():
                for allocation, expected in ((hosted, 0), (half, count // 2), (full, count)):
                    rows = allocation[family + "_matrix"]["include"]
                    self.assertEqual([row["shard"] for row in rows], list(range(1, count + 1)))
                    self.assertCountEqual([row["runner"] for row in rows],
                                          ["standard"] * expected + ["ubuntu-latest"] * (count - expected))

    def test_e2e_uses_planner_for_eligible_jobs_and_keeps_protected_jobs_hosted(self) -> None:
        workflow = self.assert_planner(
            "e2e-tests.yml",
            "e2e",
            ("e2e",),
        )
        helpers = job_block(workflow, "helper_compile", "build")
        self.assertIn("runs-on: ubuntu-latest", helpers)
        self.assertNotIn("runner_plan", helpers)
        self.assertNotIn("KANDEV_CI_EXTERNAL", helpers)
        e2e = job_block(workflow, "e2e", "playwright_image")
        self.assertIn(
            "matrix: ${{ fromJSON(needs.build.outputs.allocation).e2e_matrix }}",
            e2e,
        )
        self.assertIn("runs-on: ${{ matrix.runner }}", e2e)
        report = job_block(workflow, "e2e-report", "e2e-gate")
        self.assertIn("runs-on: ubuntu-latest", report)
        self.assertNotIn("runner_plan", report)
        self.assertNotIn("  e2e-gate:\n", workflow)
        for job, next_job in (
            ("playwright_image", "e2e-containers"),
            ("e2e-containers", "e2e-kubernetes-compatibility"),
            ("e2e-kubernetes-compatibility", "desktop-e2e"),
            ("desktop-e2e", "e2e-report"),
        ):
            protected = job_block(workflow, job, next_job)
            self.assertIn("runs-on: ubuntu-latest", protected)
            self.assertNotIn("runner_plan", protected)
            self.assertNotIn("KANDEV_CI_EXTERNAL", protected)

    def test_backend_uses_planner_and_keeps_services_and_windows_hosted(self) -> None:
        workflow = self.assert_planner(
            "backend-tests.yml",
            "backend",
            ("test", "test_shards", "repository_tests", "static_checks"),
        )
        self.assertIn(
            "runs-on: ${{ fromJSON(needs.changes.outputs.plan).static_checks_runner }}",
            job_block(workflow, "static_checks", "test_shards"),
        )
        for family, next_job in (("test_shards", "repository_tests"), ("repository_tests", "test_ambient_env")):
            job = job_block(workflow, family, next_job)
            self.assertIn("matrix: ${{ fromJSON(needs.changes.outputs.plan)." + family + "_matrix }}", job)
            self.assertIn("runs-on: ${{ matrix.runner }}", job)
            self.assertIn("fail-fast: false", job)
        test_gate = job_block(workflow, "test", "postgres-boot")
        self.assertIn(
            'runs-on: ${{ fromJSON(needs.changes.outputs.plan || \'{"test_runner":"ubuntu-latest"}\').test_runner }}' ,
            test_gate,
        )
        for job, next_job in (("postgres-boot", "test-windows"), ("test-windows", None)):
            protected = job_block(workflow, job, next_job)
            self.assertIn("runs-on: ubuntu-latest" if job == "postgres-boot" else "runs-on: windows-latest", protected)
            self.assertNotIn("runner_plan", protected)

    def test_frontend_uses_planner_for_static_checks_shards_and_gate(self) -> None:
        workflow = self.assert_planner(
            "frontend-tests.yml",
            "frontend",
            ("frontend", "frontend_tests", "frontend_gate"),
        )
        self.assertIn(
            "runs-on: ${{ fromJSON(needs.changes.outputs.plan).frontend_runner }}",
            job_block(workflow, "frontend", "frontend_tests"),
        )
        frontend = job_block(workflow, "frontend", "frontend_tests")
        self.assertNotIn("matrix:", frontend)
        self.assertIn("runs-on: ${{ matrix.runner }}", job_block(workflow, "frontend_tests", "frontend-gate"))
        self.assertIn(
            'runs-on: ${{ fromJSON(needs.changes.outputs.plan || \'{"frontend_gate_runner":"ubuntu-latest"}\').frontend_gate_runner }}' ,
            job_block(workflow, "frontend-gate", None),
        )

    def test_protected_lint_workflows_do_not_run_the_planner(self) -> None:
        for workflow_name in (
            "architecture-lint.yml",
            "lint-action-pinning.yml",
            "lint-harness-files.yml",
        ):
            workflow = (WORKFLOW_ROOT / workflow_name).read_text(encoding="utf-8")
            lint = job_block(workflow, "lint", None)
            self.assertNotIn("runner_plan:", workflow)
            self.assertNotIn("name: Require runner plan", lint)
            self.assertIn("runs-on: ubuntu-latest", lint)

    def test_plan_script_is_checked_by_required_action_pinning_workflow(self) -> None:
        workflow = (WORKFLOW_ROOT / "lint-action-pinning.yml").read_text(encoding="utf-8")
        self.assertTrue(PLAN_SCRIPT.is_file())
        action = (WORKFLOW_ROOT / ".." / "actions" / "plan-external-runners" / "action.yml").resolve()
        self.assertTrue(action.is_file())
        action_text = action.read_text(encoding="utf-8")
        self.assertIn("using: composite", action_text)
        self.assertIn("families:", action_text)
        self.assertIn("plan:", action_text)
        self.assertIn("runner-plan.py", action_text)
        self.assertNotIn("changes_runner:", action_text)
        self.assertIn("python3 .github/scripts/runner-plan_test.py", workflow)
        self.assertIn("python3 .github/scripts/external-runner-workflow-contract_test.py", workflow)


if __name__ == "__main__":
    unittest.main()
