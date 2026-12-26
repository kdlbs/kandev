#!/usr/bin/env python3
"""Contract tests for the pull request documentation coverage workflow."""

from __future__ import annotations

from pathlib import Path
import re
import unittest


REPO_ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = REPO_ROOT / ".github" / "workflows" / "pr-docs.yml"
LINT_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "lint-action-pinning.yml"


class PullRequestDocumentationWorkflowContractTest(unittest.TestCase):
    def setUp(self) -> None:
        self.assertTrue(WORKFLOW.is_file(), "Documentation coverage workflow is missing")
        self.workflow = WORKFLOW.read_text(encoding="utf-8")

    # @covers AC-CI-PR-DOCS-001.1, AC-CI-PR-DOCS-002.2, AC-CI-PR-DOCS-004.4
    def test_runs_for_relevant_pr_and_manual_retry_events(self) -> None:
        trigger = self.workflow.partition("on:\n")[2].partition("\njobs:")[0]
        self.assertIn("pull_request_target:", trigger)
        for event in (
            "opened",
            "reopened",
            "synchronize",
            "edited",
            "labeled",
            "unlabeled",
            "ready_for_review",
        ):
            if event == "ready_for_review":
                self.assertNotIn(event, trigger)
            else:
                self.assertIn(event, trigger)
        self.assertIn("merge_group:", trigger)
        self.assertIn("checks_requested", trigger)
        self.assertIn("workflow_dispatch:", trigger)
        self.assertIn("pr_number:", trigger)
        self.assertNotIn("paths:", trigger)

    # @covers AC-CI-PR-DOCS-002.2, AC-CI-PR-DOCS-004.4
    def test_unrelated_label_events_are_rejected_before_any_group_job(self) -> None:
        coverage_job = self.workflow.partition("  coverage:\n")[2].partition(
            "\n  exception-pr-pending:\n"
        )[0]
        group_job = self.workflow.partition("  group-reevaluation:\n")[2].partition(
            "\n  exception-pr-coverage:\n"
        )[0]
        self.assertIn("github.event.action != 'labeled'", coverage_job)
        self.assertIn("github.event.action != 'unlabeled'", coverage_job)
        self.assertNotIn("github.event.label.name == 'no-docs-allow'", coverage_job)
        self.assertIn("github.event.label.name == 'no-docs-allow'", group_job)
        self.assertLess(group_job.index("github.event.label.name"), group_job.index("runs-on:"))

    # @covers AC-CI-PR-DOCS-004.4
    def test_description_edits_are_rejected_but_base_retargets_run(self) -> None:
        coverage_job = self.workflow.partition("  coverage:\n")[2].partition(
            "\n  exception-pr-pending:\n"
        )[0]
        self.assertIn("github.event.action != 'edited'", coverage_job)
        self.assertIn("github.event.changes.base != null", coverage_job)
        self.assertLess(coverage_job.index("github.event.changes.base"), coverage_job.index("runs-on:"))

    # @covers AC-CI-PR-DOCS-003.1, AC-CI-PR-DOCS-003.4
    def test_serializes_only_group_writers_by_base_and_final_pr_writers_by_pr(self) -> None:
        self.assertNotRegex(self.workflow, r"(?m)^concurrency:")
        self.assertIn("exception-pr-pending:", self.workflow)
        self.assertIn("group-reevaluation:", self.workflow)
        self.assertIn("exception-pr-coverage:", self.workflow)
        self.assertIn("needs: exception-pr-pending", self.workflow)
        self.assertIn("needs: [exception-pr-pending, group-reevaluation]", self.workflow)
        self.assertIn("verdict: ${{ steps.reevaluate.outputs.verdict }}", self.workflow)
        self.assertIn(
            "PR_DOCS_GROUP_RESULT: ${{ needs.group-reevaluation.outputs.verdict || 'error' }}",
            self.workflow,
        )
        self.assertIn(
            "format('pr-docs-base-{0}', github.event.merge_group.base_ref)",
            self.workflow,
        )
        self.assertIn(
            "format('pr-docs-base-refs/heads/{0}', github.event.pull_request.base.ref)",
            self.workflow,
        )
        self.assertIn("pr-docs-pr-${{", self.workflow)
        self.assertIn("queue: max", self.workflow)
        self.assertIn("cancel-in-progress: false", self.workflow)
        self.assertIn("PR_DOCS_PHASE: pr-pending", self.workflow)
        self.assertIn("PR_DOCS_PHASE: group-reevaluation", self.workflow)
        self.assertIn("PR_DOCS_PHASE: pull-request", self.workflow)
        self.assertEqual(
            self.workflow.count("group: pr-docs-pr-${{ github.event.pull_request.number }}"),
            2,
        )
        self.assertLess(
            self.workflow.index("PR_DOCS_PHASE: pr-pending"),
            self.workflow.index("PR_DOCS_PHASE: group-reevaluation"),
        )
        validator = (REPO_ROOT / ".github" / "scripts" / "pr-docs.cjs").read_text(encoding="utf-8")
        self.assertIn("PR documentation coverage exception fence", validator)
        self.assertIn("getLatestCommitStatus", validator)
        self.assertIn("exceptionGenerationMatches", validator)
        self.assertIn("publishExceptionResult", validator)
        self.assertIn("PR_DOCS_GROUP_RESULT", validator)

    # @covers AC-CI-PR-DOCS-003.3
    def test_uses_trusted_least_privilege_checkout(self) -> None:
        coverage_job = self.workflow.partition("  coverage:\n")[2].partition(
            "\n  exception-pr-pending:\n"
        )[0]
        self.assertIn("\npermissions: {}\n", self.workflow)
        permissions = coverage_job.partition("    permissions:\n")[2].partition("    if:")[0]
        self.assertEqual(
            "\n  ".join(line.strip() for line in permissions.splitlines()),
            "contents: read\n  pull-requests: read\n  statuses: write",
        )
        self.assertRegex(
            self.workflow,
            r"uses: actions/checkout@[0-9a-f]{40} # v[0-9]+",
        )
        self.assertIn("persist-credentials: false", self.workflow)
        self.assertIn("TRUSTED_CHECKOUT_SHA: ${{ env.CHECKOUT_REF }}", self.workflow)
        self.assertIn("github.event.merge_group.base_sha", self.workflow)
        self.assertNotIn("github.event.pull_request.head.sha", coverage_job)
        self.assertIn("ref: ${{ env.CHECKOUT_REF }}", self.workflow)
        self.assertNotIn("pull_request:\n", self.workflow)
        self.assertNotIn("pnpm install", self.workflow)
        self.assertNotIn("npm install", self.workflow)
        self.assertIn("node .github/scripts/pr-docs.cjs", self.workflow)
        self.assertIn("name: Publish PR documentation coverage status", self.workflow)
        self.assertNotIn("name: PR documentation coverage\n", self.workflow)
        git_reader = (REPO_ROOT / ".github" / "scripts" / "pr-docs-git.cjs").read_text(
            encoding="utf-8"
        )
        validator = (REPO_ROOT / ".github" / "scripts" / "pr-docs.cjs").read_text(
            encoding="utf-8"
        )
        self.assertIn("refs/pull/${this.pullNumber}/head", git_reader)
        self.assertIn("--filter=blob:none", git_reader)
        self.assertIn("--no-textconv", git_reader)
        self.assertNotIn("/search/code", validator)
        self.assertNotIn("searchCode(", validator)

    def test_changelog_validation_runs_in_the_allowlisted_trusted_workflow(self) -> None:
        validation = self.workflow.partition("\n  validate-changelog:\n")[2].partition(
            "\n  report-changelog:\n"
        )[0]
        self.assertIn("github.event_name == 'pull_request_target'", validation)
        self.assertIn("permissions:\n      contents: read", validation)
        self.assertIn("ref: ${{ github.workflow_sha }}", validation)
        self.assertIn("persist-credentials: false", validation)
        self.assertIn('origin "$BASE_SHA" "$HEAD_SHA"', validation)
        self.assertIn('"$BASE_SHA:.github/pr-changelog"', validation)
        self.assertIn('validate "$PR_NUMBER" "$BASE_SHA" "$HEAD_SHA"', validation)
        report = self.workflow.partition("\n  report-changelog:\n")[2]
        self.assertIn("needs: validate-changelog", report)
        self.assertIn("needs.validate-changelog.result != 'skipped'", report)
        self.assertIn("permissions:\n      statuses: write", report)
        self.assertIn('statuses/$HEAD_SHA', report)
        self.assertFalse(WORKFLOW.with_name("pr-changelog.yml").exists())

    # @covers AC-CI-PR-DOCS-001.1, AC-CI-PR-DOCS-002.1, AC-CI-PR-DOCS-003.2
    def test_dispatch_is_restricted_to_the_default_branch_and_script_owns_statuses(self) -> None:
        self.assertRegex(
            self.workflow,
            re.compile(
                r"github\.event_name != 'workflow_dispatch'.*github\.ref.*default_branch",
                re.DOTALL,
            ),
        )
        self.assertIn("PR documentation coverage", (REPO_ROOT / ".github" / "scripts" / "pr-docs.cjs").read_text(encoding="utf-8"))
        self.assertIn("statuses: write", self.workflow)

    def test_contract_is_registered_in_the_required_lint_workflow(self) -> None:
        lint_workflow = LINT_WORKFLOW.read_text(encoding="utf-8")
        self.assertRegex(
            lint_workflow,
            r"(?m)^      - name: Test pull request documentation workflow contract$\n"
            r"^        run: python3 .github/scripts/pr-docs-workflow-contract_test.py$",
        )
        self.assertRegex(
            lint_workflow,
            r"(?m)^      - name: Test pull request documentation validator$\n"
            r"^        run: node --test .github/scripts/pr-docs-git.test.cjs .github/scripts/pr-docs.test.cjs$",
        )
        makefile = (REPO_ROOT / "Makefile").read_text(encoding="utf-8")
        self.assertIn(
            "@node --test .github/scripts/pr-docs-git.test.cjs .github/scripts/pr-docs.test.cjs",
            makefile,
        )


if __name__ == "__main__":
    unittest.main()
