#!/usr/bin/env python3
"""Contract tests for PR walkthrough generation, publication, and linking."""

from pathlib import Path
import re
import unittest


REPO_ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = REPO_ROOT / ".github" / "workflows" / "pr-walkthrough.yml"
RECOVERY_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "pr-walkthrough-recovery.yml"
RECONCILE_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "pr-walkthrough-reconcile.yml"
PREVIEW_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "preview-env.yml"
REVIEW_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "opencode-code-review.yml"
LINT_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "lint-action-pinning.yml"
SETUP_OPENCODE_ACTION = REPO_ROOT / ".github" / "actions" / "setup-opencode" / "action.yml"
SKILL_DIR = REPO_ROOT / ".agents" / "skills" / "pr-walkthrough"
SKILL_CONTEXT_HELPER = SKILL_DIR / "scripts" / "pr-walkthrough-context"
SKILL_RENDER_HELPER = SKILL_DIR / "scripts" / "pr-walkthrough-render"
PR_BODY_HELPER = REPO_ROOT / "scripts" / "pr-walkthrough-pr-body"
ROOT_CONTEXT_HELPER = REPO_ROOT / "scripts" / "pr-walkthrough-context"
ROOT_RENDER_HELPER = REPO_ROOT / "scripts" / "pr-walkthrough-render"
ROOT_READ_HELPER = REPO_ROOT / "scripts" / "pr-walkthrough-read-file"


def workflow_job(workflow: str, name: str) -> str:
    marker = f"  {name}:\n"
    _, separator, remainder = workflow.partition(marker)
    if not separator:
        raise AssertionError(f"workflow job is missing: {name}")
    next_job = re.search(r"^  [A-Za-z0-9_-]+:\n", remainder, re.MULTILINE)
    return remainder[: next_job.start()] if next_job else remainder


class PRWalkthroughWorkflowContractTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        if not WORKFLOW.is_file():
            raise AssertionError("PR walkthrough must have a dedicated workflow file")
        cls.workflow = WORKFLOW.read_text(encoding="utf-8")
        cls.recovery_workflow = (
            RECOVERY_WORKFLOW.read_text(encoding="utf-8")
            if RECOVERY_WORKFLOW.is_file()
            else ""
        )
        cls.reconcile_workflow = (
            RECONCILE_WORKFLOW.read_text(encoding="utf-8")
            if RECONCILE_WORKFLOW.is_file()
            else ""
        )
        cls.preview_workflow = PREVIEW_WORKFLOW.read_text(encoding="utf-8")
        cls.review_workflow = REVIEW_WORKFLOW.read_text(encoding="utf-8")
        cls.skill = (SKILL_DIR / "SKILL.md").read_text(encoding="utf-8")
        cls.generation = workflow_job(cls.workflow, "pr-walkthrough-generate")
        cls.publication = workflow_job(cls.workflow, "pr-walkthrough-publish")
        cls.link = workflow_job(cls.workflow, "pr-walkthrough-link")
        cls.recovery = (
            workflow_job(cls.recovery_workflow, "pr-walkthrough-recovery")
            if cls.recovery_workflow
            else ""
        )
        cls.reconcile = (
            workflow_job(cls.reconcile_workflow, "pr-walkthrough-reconcile")
            if cls.reconcile_workflow
            else ""
        )
        cls.preview_deploy = workflow_job(cls.preview_workflow, "deploy-same-repo")
        cls.preview_fork = workflow_job(cls.preview_workflow, "deploy-fork")
        cls.preview_cleanup = workflow_job(cls.preview_workflow, "cleanup-preview")
        cls.preview_description_same = workflow_job(
            cls.preview_workflow, "update-description-same-repo"
        )
        cls.preview_description_fork = workflow_job(
            cls.preview_workflow, "update-description-fork"
        )
        cls.preview_description_cleanup = workflow_job(
            cls.preview_workflow, "cleanup-preview-description"
        )
        cls.same_repo_review = workflow_job(cls.review_workflow, "opencode-review-same-repo")
        cls.fork_review = workflow_job(cls.review_workflow, "opencode-review-fork")

    def test_walkthrough_is_separate_and_independently_enabled(self) -> None:
        self.assertNotIn("pr-walkthrough-generate:", self.review_workflow)
        self.assertNotIn("pr-walkthrough-publish:", self.review_workflow)
        self.assertNotIn("PR_WALKTHROUGH_ENABLED", self.review_workflow)
        self.assertIn("vars.PR_WALKTHROUGH_ENABLED == 'true'", self.generation)
        self.assertIn("vars.PR_WALKTHROUGH_ENABLED == 'true'", self.publication)
        self.assertNotIn("OPENCODE_REVIEW_ENABLED", self.workflow)
        self.assertIn("environment: opencode-review-trusted", self.same_repo_review)
        self.assertNotIn("opencode-review-trusted", self.fork_review)
        self.assertNotIn("opencode-review-trusted", self.workflow)

    def test_generation_is_limited_to_authorized_repository_events(self) -> None:
        self.assertIn("pull_request_target:", self.workflow)
        self.assertIn(
            "types: [opened, ready_for_review, reopened, synchronize, labeled]",
            self.workflow,
        )
        for condition in (
            "github.event_name == 'pull_request_target'",
            "github.event.pull_request.draft == false",
            "github.event.pull_request.head.repo.full_name == github.repository",
            "github.event.pull_request.head.repo.full_name != github.repository",
            "github.event.action == 'opened'",
            "github.event.action == 'reopened'",
            "github.event.action == 'ready_for_review'",
            "github.event.action == 'synchronize'",
            "github.event.action == 'labeled' && github.event.label.name == 'generate-pr-walkthrough'",
            "github.event.label.name == 'safe-to-review'",
            "github.event.action != 'labeled'",
            "contains(github.event.pull_request.labels.*.name, 'safe-to-review')",
            "vars.CLAUDE_REVIEW_ALLOWLIST != ''",
            "contains(fromJSON(vars.CLAUDE_REVIEW_ALLOWLIST), github.event.pull_request.user.login)",
        ):
            self.assertIn(condition, self.generation)
        self.assertNotIn("safe-to-test", self.generation)

    def test_reconciliation_is_limited_to_authorized_edited_events(self) -> None:
        self.assertIn("pull_request_target:", self.reconcile_workflow)
        self.assertIn("types: [edited]", self.reconcile_workflow)
        for condition in (
            "vars.PR_WALKTHROUGH_ENABLED == 'true'",
            "github.event_name == 'pull_request_target'",
            "github.event.action == 'edited'",
            "github.event.pull_request.draft == false",
            "github.event.pull_request.head.repo.full_name == github.repository",
            "github.event.pull_request.head.repo.full_name != github.repository",
            "contains(github.event.pull_request.labels.*.name, 'safe-to-review')",
            "vars.CLAUDE_REVIEW_ALLOWLIST != ''",
            "contains(fromJSON(vars.CLAUDE_REVIEW_ALLOWLIST), github.event.pull_request.user.login)",
        ):
            self.assertIn(condition, self.reconcile)
        self.assertNotIn("safe-to-test", self.reconcile)

    def test_reconciliation_uses_trusted_read_only_publication_check(self) -> None:
        for value in (
            "ref: ${{ github.workflow_sha }}",
            "fetch-depth: 1",
            "persist-credentials: false",
            'test "$(git rev-parse HEAD)" = "$TRUSTED_SHA"',
            "WALKTHROUGH_BASE_URL: https://walkthrough.kandev.ai",
            'SHORT_HEAD_SHA="${HEAD_SHA:0:12}"',
            'PUBLIC_URL="${WALKTHROUGH_BASE_URL%/}/pr/${PR_NUMBER}/${SHORT_HEAD_SHA}.html"',
            "RESPONSE_META_PATH=pr-walkthrough-public.response",
            "curl --fail",
            "--write-out '%{http_code}\\t%{content_type}\\t%{url_effective}\\n'",
            "response_status",
            'response_effective_url" != "$PUBLIC_URL"',
            "response_content_type",
            'test -s "$PUBLIC_HTML_PATH"',
        ):
            self.assertIn(value, self.reconcile)
        self.assertNotIn("--dump-header", self.reconcile)

        for forbidden in (
            "OPENCODE_API_KEY",
            "CLOUDFLARE_R2",
            "SPRITES_API_TOKEN",
            "opencode run",
            "go run",
            "pull_request.head.repo.full_name }}",
        ):
            self.assertNotIn(forbidden, self.reconcile)

        self.assertIn("contents: read", self.reconcile)
        self.assertIn("pull-requests: write", self.reconcile)
        self.assertIn("github.workflow_sha", self.reconcile)

    def test_reconciliation_reuses_marker_required_race_safe_body_update(self) -> None:
        for value in (
            "concurrency:",
            "group: pr-description-${{ github.event.pull_request.number }}",
            "cancel-in-progress: false",
            "for attempt in 1 2 3; do",
            "--require-existing",
            "pr-latest-response.json",
            "jq -j '.body // \"\"'",
            "cmp -- pr-body-before pr-body-latest",
            "pr-body-expected",
            "pr-body-verified",
            "cmp -- pr-body-expected pr-body-verified",
            "gh api --method PATCH",
            "current_head_sha=",
            "verified_head_sha=",
            "pr-verified-response.json",
            "verify_status",
        ):
            self.assertIn(value, self.reconcile)

        patch_position = self.reconcile.index("gh api --method PATCH")
        public_check_position = self.reconcile.index("curl --fail")
        self.assertLess(public_check_position, patch_position)

    def test_skill_explains_trusted_context_without_provider_names(self) -> None:
        self.assertNotIn("Kandev", self.skill)
        self.assertIn("managed runner", self.skill)
        self.assertIn("arbitrary Git or shell commands", self.skill)

    def test_generation_discovers_models_and_keeps_a_fallback_model(self) -> None:
        self.assertNotIn("PR_WALKTHROUGH_MODEL", self.workflow)
        self.assertNotIn("PR_WALKTHROUGH_VARIANT", self.workflow)
        self.assertIn('--model \'{model}\'', self.generation)
        self.assertIn('--variant \'{variant}\'', self.generation)
        self.assertNotIn('model: "opencode/deepseek-v4.1-flash-free"', self.generation)
        self.assertIn("OPENCODE_API_KEY: ${{ secrets.OPENCODE_API_KEY }}", self.generation)
        runner = (REPO_ROOT / ".github" / "scripts" / "pr-walkthrough-runner.py").read_text(
            encoding="utf-8"
        )
        for value in (
            'PREFERRED_FREE_MODEL = "opencode/deepseek-v4.1-flash-free"',
            'FREE_MODEL_PROVIDER = "opencode"',
            'GO_FALLBACK_MODEL = "opencode-go/muse-spark-1.3-contributor"',
            '"models", "--verbose", "--refresh"',
            "build_candidates",
            "classify_provider_error",
            "RATE_LIMIT_ERROR_PATTERNS",
            "FreeUsageLimitError",
            "free_tier_exhausted",
            "provider_error_scope",
        ):
            self.assertIn(value, runner)
        self.assertIn("retain or train on", self.generation)

    def test_generation_keeps_untrusted_head_out_of_secret_bearing_workspace(self) -> None:
        self.assertIn("ref: ${{ github.workflow_sha }}", self.generation)
        self.assertNotIn("ref: ${{ github.event.pull_request.base.sha }}", self.generation)
        self.assertNotIn("ref: ${{ github.event.pull_request.head.sha }}", self.generation)
        self.assertIn("fetch-depth: 1", self.generation)
        self.assertIn("persist-credentials: false", self.generation)
        self.assertIn("bash .github/scripts/pr-walkthrough-history.sh", self.generation)
        self.assertNotIn('git fetch --no-tags --filter=blob:none', self.generation)
        history = (REPO_ROOT / ".github" / "scripts" / "pr-walkthrough-history.sh").read_text(
            encoding="utf-8"
        )
        self.assertIn('test "$(git rev-parse HEAD)" = "$TRUSTED_SHA"', history)

    def test_generation_and_link_use_one_trusted_workflow_sha(self) -> None:
        for job in (self.generation, self.link):
            self.assertIn("ref: ${{ github.workflow_sha }}", job)
            self.assertIn("TRUSTED_SHA: ${{ github.workflow_sha }}", job)
            self.assertNotIn("github.event.pull_request.base.sha", job)
        self.assertIn("bash .github/scripts/pr-walkthrough-history.sh", self.generation)
        self.assertIn('test "$(git rev-parse HEAD)" = "$TRUSTED_SHA"', self.link)

        for value in (
            'git archive "$TRUSTED_SHA" .agents/skills/pr-walkthrough | tar -x',
            '--base-sha "$TRUSTED_SHA"',
            'RANGE="$TRUSTED_SHA...$HEAD_SHA"',
            'git show "$TRUSTED_SHA:AGENTS.md"',
            'git show "$TRUSTED_SHA:.agents/skills/pr-walkthrough/SKILL.md"',
        ):
            self.assertIn(value, self.generation)

        for value in (
            'test -f scripts/pr-walkthrough-pr-body',
            'python3 scripts/pr-walkthrough-pr-body',
        ):
            self.assertIn(value, self.link)

        self.assertIn("trusted workflow checkout", self.generation)
        self.assertIn("trusted workflow commit", self.generation)
        self.assertNotIn("trusted base checkout", self.generation)
        self.assertNotIn("trusted base commit", self.generation)

    def test_generation_retries_only_incomplete_zero_exit_once(self) -> None:
        for value in (
            "python3 .github/scripts/pr-walkthrough-runner.py -- \\",
            '"$HOME/.opencode/bin/opencode" run',
            "--agent github-pr-walkthrough",
            "--model '{model}'",
            "--variant '{variant}'",
            "--file .pr-walkthrough/guidelines.md",
        ):
            self.assertIn(value, self.generation)
        self.assertNotIn("for attempt in 1 2; do", self.generation)
        self.assertNotIn("opencode_status", self.generation)

    # @covers AC-UI-PR-WALKTHROUGH-001.15
    def test_generation_is_best_effort_and_warns_instead_of_failing(self) -> None:
        run_step = self.generation.split("- name: Run OpenCode walkthrough", 1)[1].split(
            "- name:", 1
        )[0]
        self.assertIn("continue-on-error: true", run_step)
        self.assertIn("--print-logs", run_step)

        self.assertIn("generated: ${{ steps.report.outputs.generated }}", self.generation)
        report_step = self.generation.split(
            "- name: Report walkthrough generation outcome", 1
        )[1]
        self.assertIn('echo "generated=true" >> "$GITHUB_OUTPUT"', report_step)
        self.assertIn('echo "generated=false" >> "$GITHUB_OUTPUT"', report_step)
        self.assertIn("GENERATE_OUTCOME: ${{ steps.generate.outcome }}", report_step)
        self.assertIn("PR_NUMBER: ${{ github.event.pull_request.number }}", report_step)
        self.assertIn("HEAD_SHA: ${{ github.event.pull_request.head.sha }}", report_step)
        self.assertIn("pr-walkthrough-${PR_NUMBER}-${HEAD_SHA}", report_step)
        self.assertIn("::warning title=PR walkthrough skipped::", report_step)
        self.assertIn("## PR walkthrough skipped", report_step)
        self.assertIn("best effort", report_step)

        self.assertIn(
            "needs.pr-walkthrough-generate.outputs.generated == 'true'",
            self.publication,
        )
        self.assertIn("if-no-files-found: warn", self.generation)
        for step_name in ("Stage walkthrough artifact", "Upload walkthrough artifact"):
            step = self.generation.split(f"- name: {step_name}", 1)[1].split(
                "- name:", 1
            )[0]
            self.assertIn(
                "continue-on-error: ${{ steps.generate.outcome != 'success' }}", step
            )

    def test_generation_budgets_preparation_and_generation_time(self) -> None:
        self.assertIn("timeout-minutes: 37", self.generation)
        budgets = (
            ("Checkout trusted workflow", "2"),
            ("Verify live eligibility on rerun", "1"),
            ("Fetch trusted and PR history", "4"),
            ("Prepare trusted walkthrough context", "3"),
            ("Install OpenCode", "1"),
            ("Run OpenCode walkthrough", "23"),
        )
        for name, timeout in budgets:
            step = self.generation.split(f"- name: {name}", 1)[1].split("- name:", 1)[0]
            self.assertIn(f"timeout-minutes: {timeout}", step)
        self.assertLessEqual(sum(int(timeout) for _, timeout in budgets), 36)
        self.assertNotIn("name: Verify agent-built walkthrough", self.generation)
        runner = (REPO_ROOT / ".github" / "scripts" / "pr-walkthrough-runner.py").read_text(
            encoding="utf-8"
        )
        self.assertIn("TOTAL_DEADLINE_SECONDS = 1320", runner)
        self.assertIn("MODEL_DEADLINE_SECONDS = 600", runner)
        self.assertIn("VERIFIER_TIMEOUT_SECONDS = 30", runner)

    def test_generation_uses_trusted_base_skill_renderer_and_helper(self) -> None:
        self.assertIn(
            'git archive "$TRUSTED_SHA" .agents/skills/pr-walkthrough | tar -x',
            self.generation,
        )
        for path in (
            'test -f "$SKILL_DIR/SKILL.md"',
            'test -f "$SKILL_DIR/references/build.py"',
            'test -f "$SKILL_DIR/references/shell.html"',
            'test -f "$SKILL_DIR/scripts/pr-walkthrough-context"',
            'test -f "$SKILL_DIR/scripts/pr-walkthrough-render"',
            'test -f "$SKILL_DIR/scripts/pr-walkthrough-verify"',
        ):
            self.assertIn(path, self.generation)
        self.assertNotIn('git show "$BASE_SHA:scripts/pr-walkthrough-render"', self.generation)
        self.assertNotIn('git show "$BASE_SHA:scripts/pr-walkthrough-read-file"', self.generation)
        self.assertIn("git diff --find-renames --find-copies", self.generation)
        self.assertIn("git diff --name-only", self.generation)

    def test_opencode_walkthrough_agent_is_read_only(self) -> None:
        self.assertIn('permission:\n            "*": deny', self.generation)
        for allowed in ("read: allow", "glob: allow", "grep: allow"):
            self.assertIn(allowed, self.generation)
        self.assertIn("external_directory: deny", self.generation)
        for denied in ("patch: deny", "task: deny", "todo: deny", "fetch: deny", "web: deny"):
            self.assertIn(denied, self.generation)
        self.assertIn('".pr-walkthrough/draft.json": allow', self.generation)
        self.assertIn(
            '"python3 .agents/skills/pr-walkthrough/scripts/pr-walkthrough-render": allow',
            self.generation,
        )
        self.assertIn("--agent github-pr-walkthrough", self.generation)
        self.assertIn("--file .pr-walkthrough/guidelines.md", self.generation)
        self.assertIn(
            "Never put shell template sentinels such as PR_TITLE or PR_URL in a code, patch, or rendered-Markdown block.",
            self.generation,
        )
        self.assertIn("--file .pr-walkthrough/walkthrough.patch", self.generation)
        self.assertIn(".pr-walkthrough/head-context/manifest.json", self.generation)
        self.assertNotIn("render_pr_walkthrough", self.generation)
        self.assertNotIn("read_pr_file", self.generation)
        self.assertNotIn('mkdir -p .opencode/agents .opencode/tools', self.generation)
        self.assertNotIn("CLOUDFLARE_R2", self.generation)
        self.assertNotIn("pull-requests: write", self.generation)

    def test_skill_bundle_is_the_only_walkthrough_generation_package(self) -> None:
        self.assertTrue(SKILL_CONTEXT_HELPER.is_file())
        self.assertTrue(SKILL_RENDER_HELPER.is_file())
        self.assertFalse(ROOT_CONTEXT_HELPER.exists())
        self.assertFalse(ROOT_RENDER_HELPER.exists())
        self.assertFalse(ROOT_READ_HELPER.exists())
        self.assertFalse((REPO_ROOT / "scripts" / "pr-walkthrough-read-file.test.py").exists())

    def test_opencode_typescript_tools_are_removed(self) -> None:
        for path in (
            REPO_ROOT / ".github" / "scripts" / "opencode-pr-walkthrough-tool.ts",
            REPO_ROOT / ".github" / "scripts" / "opencode-pr-file-tool.ts",
        ):
            self.assertFalse(path.exists())
        self.assertNotIn("opencode-pr-walkthrough-tool.ts", self.generation)
        self.assertNotIn("opencode-pr-file-tool.ts", self.generation)
        for value in (
            "PR_NUMBER: ${{ github.event.pull_request.number }}",
            "PR_TITLE: ${{ github.event.pull_request.title }}",
            "PR_URL: ${{ github.event.pull_request.html_url }}",
            "PR_REPO: ${{ github.repository }}",
            "PR_BASE: ${{ github.event.pull_request.base.ref }}",
            "PR_HEAD: ${{ github.event.pull_request.head.ref }}",
        ):
            self.assertIn(value, self.generation)

    def test_generation_uploads_agent_built_outputs_and_diagnostics(self) -> None:
        self.assertIn("python3 .github/scripts/pr-walkthrough-runner.py --", self.generation)
        runner = (REPO_ROOT / ".github" / "scripts" / "pr-walkthrough-runner.py").read_text(
            encoding="utf-8"
        )
        self.assertIn("pr-walkthrough/scripts/pr-walkthrough-verify", runner)
        self.assertIn(
            "uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
            self.generation,
        )
        self.assertIn("- name: Stage walkthrough artifact\n        if: always()", self.generation)
        self.assertIn("path: pr-walkthrough-artifact/", self.generation)
        self.assertIn("if-no-files-found: warn", self.generation)

    def test_walkthrough_runs_are_serialized_for_the_entire_pr_pipeline(self) -> None:
        workflow_header = self.workflow.split("jobs:", 1)[0]
        normalized_header = " ".join(workflow_header.split())
        self.assertIn("concurrency:", workflow_header)
        self.assertIn(
            "group: >- pr-walkthrough-${{ github.event.pull_request.number }}${{",
            normalized_header,
        )
        self.assertIn("cancel-in-progress: true", workflow_header)
        self.assertNotIn("concurrency:", self.generation)
        self.assertIn("concurrency:", self.same_repo_review)
        self.assertIn("concurrency:", self.fork_review)

    # @covers AC-CI-PR-WALK-003.5, AC-CI-PR-FAIL-005.1
    def test_walkthrough_concurrency_isolates_ineligible_label_events(self) -> None:
        workflow_header = " ".join(self.workflow.split("jobs:", 1)[0].split())
        for value in (
            "group: >- pr-walkthrough-${{ github.event.pull_request.number }}${{",
            "github.event.action == 'labeled'",
            "github.event.pull_request.head.repo.full_name == github.repository",
            "github.event.pull_request.head.repo.full_name != github.repository",
            "github.event.label.name == 'generate-pr-walkthrough'",
            "github.event.label.name == 'safe-to-review'",
            "&& '-ineligible' || ''",
        ):
            self.assertIn(value, workflow_header)
        self.assertIn("cancel-in-progress: true", workflow_header)

    # @covers AC-CI-PR-WALK-003.5, AC-CI-PR-FAIL-005.1
    def test_walkthrough_concurrency_matches_the_full_generation_gate(self) -> None:
        workflow_header = " ".join(self.workflow.split("jobs:", 1)[0].split())
        for value in (
            "vars.PR_WALKTHROUGH_ENABLED != 'true'",
            "github.event_name != 'pull_request_target'",
            "github.event.pull_request.draft != false",
            "github.event.action == 'opened'",
            "github.event.action == 'reopened'",
            "github.event.action == 'ready_for_review'",
            "github.event.action == 'synchronize'",
            "github.event.action == 'labeled' && github.event.label.name == 'generate-pr-walkthrough'",
            "github.event.action == 'labeled' && github.event.label.name == 'safe-to-review'",
            "github.event.action != 'labeled'",
            "contains(github.event.pull_request.labels.*.name, 'safe-to-review')",
            "vars.CLAUDE_REVIEW_ALLOWLIST != ''",
            "contains(fromJSON(vars.CLAUDE_REVIEW_ALLOWLIST), github.event.pull_request.user.login)",
        ):
            self.assertIn(value, workflow_header)
        self.assertIn(
            "github.event.pull_request.head.repo.full_name == github.repository && "
            "(github.event.action == 'opened' || "
            "github.event.action == 'reopened' || "
            "github.event.action == 'ready_for_review' || "
            "github.event.action == 'synchronize' || "
            "(github.event.action == 'labeled' && "
            "github.event.label.name == 'generate-pr-walkthrough'))",
            workflow_header,
        )
        self.assertIn(
            "github.event.pull_request.head.repo.full_name != github.repository && "
            "( (github.event.action == 'labeled' && "
            "github.event.label.name == 'safe-to-review') || "
            "(github.event.action != 'labeled' && (",
            workflow_header,
        )
        self.assertIn("!(", workflow_header)

    def test_walkthrough_label_does_not_run_the_normal_code_review(self) -> None:
        self.assertIn("github.event.action != 'labeled'", self.same_repo_review)
        self.assertIn(
            "github.event.label.name != 'generate-pr-walkthrough'",
            self.same_repo_review,
        )

    def test_all_opencode_jobs_use_the_trusted_reusable_setup_action(self) -> None:
        workflows = self.workflow + self.review_workflow
        self.assertEqual(self.workflow.count("uses: ./.trusted-actions/setup-opencode"), 1)
        self.assertEqual(self.review_workflow.count("uses: ./.github/actions/setup-opencode"), 2)
        self.assertEqual(
            workflows.count(
                'git show "$TRUSTED_SHA:.github/actions/setup-opencode/action.yml"'
            ),
            1,
        )
        self.assertNotIn("curl -fsSL", workflows)
        self.assertTrue(SETUP_OPENCODE_ACTION.is_file())
        action = SETUP_OPENCODE_ACTION.read_text(encoding="utf-8")
        self.assertIn("OPENCODE_VERSION: v1.19.3", action)
        self.assertIn(
            "13a8fb2978302071b86f9d7e00da9c8895f9cd846978379c3bdc6a5333536c9b",
            action,
        )

    def test_fork_job_prepares_verified_objects_before_trusted_setup(self) -> None:
        self.assertIn("ref: ${{ github.workflow_sha }}", self.fork_review)
        prepare = self.fork_review.index('bash .github/scripts/prepare-pr-review.sh')
        install = self.fork_review.index('uses: ./.github/actions/setup-opencode')
        self.assertLess(prepare, install)
        self.assertNotIn("ref: ${{ github.event.pull_request.head.sha }}", self.fork_review)

    def test_publication_is_artifact_only_and_exports_validated_url(self) -> None:
        self.assertIn("needs: pr-walkthrough-generate", self.publication)
        self.assertIn(
            "uses: actions/download-artifact@3e5f45b2cfb9172054b4087a40e8e0b5a5461e7c",
            self.publication,
        )
        self.assertNotIn("actions/checkout", self.publication)
        self.assertNotIn("opencode run", self.publication.lower())
        self.assertNotIn("CLOUDFLARE_API_TOKEN", self.publication)
        self.assertIn("permissions: {}", self.publication)
        self.assertIn("url: ${{ steps.publish.outputs.url }}", self.publication)
        self.assertIn("printf 'url=%s\\n' \"$PUBLIC_URL\"", self.publication)

    def test_publication_uploads_only_html_with_expected_metadata(self) -> None:
        for value in (
            'SHORT_HEAD_SHA="${HEAD_SHA:0:12}"',
            'OBJECT_KEY="pr/${PR_NUMBER}/${SHORT_HEAD_SHA}.html"',
            "aws s3 cp",
            '--content-type "text/html; charset=utf-8"',
            '--cache-control "public, max-age=300, no-transform"',
            "aws s3api head-object",
            'test "$content_type" = "text/html; charset=utf-8"',
            'test "$content_length" -gt 0',
            "CLOUDFLARE_R2_ACCESS_KEY_ID",
            "CLOUDFLARE_R2_SECRET_ACCESS_KEY",
        ):
            self.assertIn(value, self.publication)

    def test_r2_secrets_are_scoped_to_the_upload_step(self) -> None:
        job_header, _, steps = self.publication.partition("    steps:\n")
        self.assertNotIn("CLOUDFLARE_R2_ACCESS_KEY_ID", job_header)
        self.assertNotIn("CLOUDFLARE_R2_SECRET_ACCESS_KEY", job_header)
        upload_step = steps.split("      - name:", 2)[2]
        self.assertIn("CLOUDFLARE_R2_ACCESS_KEY_ID", upload_step)
        self.assertIn("CLOUDFLARE_R2_SECRET_ACCESS_KEY", upload_step)

    def test_publication_validates_public_url_before_linking(self) -> None:
        self.assertIn("curl --fail", self.publication)
        self.assertIn("--retry 5", self.publication)
        self.assertIn("--retry-all-errors", self.publication)
        self.assertIn("--retry-delay 5", self.publication)
        self.assertIn("--retry-max-time 120", self.publication)
        self.assertIn('cmp -- "$HTML_PATH" "$FETCHED_PATH"', self.publication)
        self.assertIn("GITHUB_STEP_SUMMARY", self.publication)
        self.assertIn("https://walkthrough.kandev.ai", self.publication)
        self.assertNotIn("pull-requests: write", self.publication)
        self.assertNotIn("gh api", self.publication)

    def test_link_job_uses_trusted_base_helper_and_minimal_write_permission(self) -> None:
        self.assertIn("needs: pr-walkthrough-publish", self.link)
        self.assertIn("contents: read", self.link)
        self.assertIn("pull-requests: write", self.link)
        self.assertIn("ref: ${{ github.workflow_sha }}", self.link)
        self.assertNotIn("github.event.pull_request.base.sha", self.link)
        self.assertIn("persist-credentials: false", self.link)
        self.assertIn('test "$(git rev-parse HEAD)" = "$TRUSTED_SHA"', self.link)
        self.assertIn("scripts/pr-walkthrough-pr-body", self.link)
        self.assertIn("--github-response", self.link)
        self.assertIn("--input", self.link)
        patch_call = self.link.split("gh api --method PATCH", 1)[1].split("echo", 1)[0]
        self.assertIn("--silent", patch_call)
        self.assertIn(
            "PUBLIC_URL: ${{ needs.pr-walkthrough-publish.outputs.url }}",
            self.link,
        )
        self.assertIn('test -n "$PUBLIC_URL"', self.link)
        self.assertNotIn(
            'PUBLIC_URL="https://walkthrough.kandev.ai/pr/${PR_NUMBER}/${HEAD_SHA}.html"',
            self.link,
        )
        self.assertNotIn("CLOUDFLARE_R2", self.link)
        self.assertNotIn("OPENCODE_API_KEY", self.link)
        self.assertTrue(PR_BODY_HELPER.is_file())

    def test_link_job_retries_transient_github_api_responses(self) -> None:
        for value in (
            "for attempt in 1 2 3; do",
            'if ! gh api "repos/${GITHUB_REPOSITORY}/pulls/${PR_NUMBER}" > pr-response.json ||',
            "python3 -c 'import json; json.load(open(\"pr-response.json\", encoding=\"utf-8\"))'",
            "pr-latest-response.json",
            "pr-verified-response.json",
            "sleep 2",
        ):
            self.assertIn(value, self.link)

    def test_description_writers_compare_fresh_bodies_and_verify_after_patch(self) -> None:
        for job in (
            self.link,
            self.preview_description_same,
            self.preview_description_fork,
            self.preview_description_cleanup,
        ):
            self.assertIn("concurrency:", job)
            self.assertIn(
                "group: pr-description-${{ github.event.pull_request.number }}",
                job,
            )
            self.assertIn("cancel-in-progress: false", job)

        for value in (
            "for attempt in 1 2 3; do",
            "pr-latest-response.json",
            "jq -j '.body // \"\"'",
            "cmp -- pr-body-before pr-body-latest",
            "pr-body-expected",
            "pr-body-verified",
            "cmp -- pr-body-expected pr-body-verified",
            "pr-verified-response.json",
            "verify_status",
        ):
            self.assertIn(value, self.link)

    def test_recovery_workflow_recovers_only_completed_failed_first_attempts(self) -> None:
        self.assertTrue(self.recovery_workflow, "PR walkthrough recovery workflow is missing")
        self.assertIn("workflow_run:", self.recovery_workflow)
        self.assertIn('workflows: ["PR Walkthrough"]', self.recovery_workflow)
        self.assertIn("types: [completed]", self.recovery_workflow)
        self.assertIn("permissions: {}", self.recovery_workflow)
        header = self.recovery_workflow.split("jobs:", 1)[0]
        self.assertIn(
            "group: pr-walkthrough-recovery-${{ github.event.workflow_run.id }}",
            header,
        )
        self.assertIn("cancel-in-progress: false", header)
        for condition in (
            "vars.PR_WALKTHROUGH_ENABLED == 'true'",
            "github.event_name == 'workflow_run'",
            "github.event.workflow_run.status == 'completed'",
            "github.event.workflow_run.conclusion == 'failure'",
            "github.event.workflow_run.run_attempt == 1",
            "github.event.workflow_run.event == 'pull_request_target'",
            "github.event.workflow_run.path == '.github/workflows/pr-walkthrough.yml'",
            "github.event.workflow_run.repository.full_name == github.repository",
        ):
            self.assertIn(condition, self.recovery)
        for permission in (
            "actions: write",
            "contents: read",
            "pull-requests: read",
        ):
            self.assertIn(permission, self.recovery)
        self.assertNotIn("pull-requests: write", self.recovery)
        self.assertNotIn("contents: write", self.recovery)
        self.assertNotIn("OPENCODE_API_KEY", self.recovery)
        self.assertNotIn("CLOUDFLARE_R2", self.recovery)
        self.assertIn("timeout-minutes:", self.recovery)

    def test_recovery_job_uses_pinned_trusted_checkout_and_hardened_helper(self) -> None:
        self.assertIn(
            "uses: actions/checkout@df4cb1c069e1874edd31b4311f1884172cec0e10 # v6",
            self.recovery,
        )
        for value in (
            "ref: ${{ github.workflow_sha }}",
            "fetch-depth: 1",
            "persist-credentials: false",
            'test "$(git rev-parse HEAD)" = "$TRUSTED_SHA"',
            "TRUSTED_SHA: ${{ github.workflow_sha }}",
            "GH_TOKEN: ${{ github.token }}",
            "SOURCE_RUN_ID: ${{ github.event.workflow_run.id }}",
            "PR_WALKTHROUGH_ENABLED: ${{ vars.PR_WALKTHROUGH_ENABLED }}",
            "CLAUDE_REVIEW_ALLOWLIST: ${{ vars.CLAUDE_REVIEW_ALLOWLIST }}",
            "python3 .github/scripts/pr-walkthrough-recovery.py",
        ):
            self.assertIn(value, self.recovery)
        recovery_helper = (
            REPO_ROOT / ".github" / "scripts" / "pr-walkthrough-recovery.py"
        ).read_text(encoding="utf-8")
        self.assertIn(
            'LIVE_ELIGIBILITY_STEP = "Verify live eligibility on rerun"',
            recovery_helper,
        )
        run_step = self.recovery.split(
            "- name: Recover interrupted walkthrough generation", 1
        )[1].split("\n      - name:", 1)[0]
        shell_block = run_step.split("run: |", 1)[1]
        self.assertNotIn("${{", shell_block)
        for forbidden in (
            "download-artifact",
            "gh run",
            "github.event.workflow_run.head_sha",
            "github.event.workflow_run.head_branch",
            "github.event.workflow_run.pull_requests",
            "actions/cache",
        ):
            self.assertNotIn(forbidden, shell_block)

    def test_retried_generation_rechecks_live_eligibility_before_context(self) -> None:
        marker = "- name: Verify live eligibility on rerun"
        self.assertIn(marker, self.generation)
        step = self.generation.split(marker, 1)[1].split("- name:", 1)[0]
        for value in (
            "if: github.run_attempt > 1",
            "GH_TOKEN: ${{ github.token }}",
            "PR_NUMBER: ${{ github.event.pull_request.number }}",
            "HEAD_SHA: ${{ github.event.pull_request.head.sha }}",
            "HEAD_REPO: ${{ github.event.pull_request.head.repo.full_name }}",
            "PR_WALKTHROUGH_ENABLED: ${{ vars.PR_WALKTHROUGH_ENABLED }}",
            "CLAUDE_REVIEW_ALLOWLIST: ${{ vars.CLAUDE_REVIEW_ALLOWLIST }}",
            "python3 .github/scripts/pr-walkthrough-recovery.py --verify-live",
        ):
            self.assertIn(value, step)
        self.assertLess(
            self.generation.index(marker),
            self.generation.index("- name: Prepare trusted walkthrough context"),
        )
        self.assertNotIn("actions: write", self.generation)
        self.assertNotIn("pull-requests: write", self.generation)

    def test_recovery_preserves_publication_and_link_gates(self) -> None:
        self.assertIn(
            "needs.pr-walkthrough-generate.outputs.generated == 'true'",
            self.publication,
        )
        self.assertIn("needs: pr-walkthrough-generate", self.publication)
        self.assertIn("needs.pr-walkthrough-publish.result == 'success'", self.link)
        self.assertIn("needs: pr-walkthrough-publish", self.link)
        self.assertIn("HEAD_SHA: ${{ github.event.pull_request.head.sha }}", self.publication)
        self.assertIn("HEAD_SHA: ${{ github.event.pull_request.head.sha }}", self.link)
        self.assertIn('SHORT_HEAD_SHA="${HEAD_SHA:0:12}"', self.publication)
        self.assertIn("--head-sha \"$HEAD_SHA\"", self.link)

    def test_lint_workflow_runs_contract_and_body_helper_tests(self) -> None:
        lint_workflow = LINT_WORKFLOW.read_text(encoding="utf-8")
        for command in (
            "python3 .github/scripts/pr-walkthrough-workflow-contract_test.py",
            "python3 .github/scripts/pr-walkthrough-recovery_test.py",
            "python3 .github/scripts/pr-walkthrough-runner_test.py",
            "bash .github/scripts/pr-walkthrough-history_test.sh",
            "python3 scripts/pr-walkthrough-pr-body.test.py",
            "python3 .agents/skills/pr-walkthrough/scripts/pr-walkthrough-context.test.py",
            "python3 .agents/skills/pr-walkthrough/scripts/pr-walkthrough-render.test.py",
            "python3 .agents/skills/pr-walkthrough/scripts/pr-walkthrough-verify.test.py",
        ):
            self.assertIn(command, lint_workflow)


if __name__ == "__main__":
    unittest.main()
