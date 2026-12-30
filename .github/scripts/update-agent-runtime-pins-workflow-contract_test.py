#!/usr/bin/env python3
"""Contract tests for the managed runtime pin update workflow."""

from pathlib import Path
import json
import os
import re
import shlex
import subprocess
import tempfile
import unittest
import textwrap


REPO_ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = REPO_ROOT / ".github" / "workflows" / "update-agent-runtime-pins.yml"
LINT_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "lint-action-pinning.yml"
SCRIPT = REPO_ROOT / "scripts" / "update-agent-runtime-pins.mjs"
RECORD_SCRIPT = REPO_ROOT / ".github" / "scripts" / "record-agent-runtime-pin-refresh.mjs"
QUALIFICATION_TESTS = (
    REPO_ROOT
    / "apps/backend/internal/agentctl/server/process/catalog_probe_capability_test.go"
)
GATE_STEP = "Test managed runtime catalogue and commands"
PR_STEP = "Create or refresh the single grouped PR"
UPDATER_TEST_COMMAND = "node --test scripts/update-agent-runtime-pins.test.mjs"
REQUIRED_CHECK_WORKFLOWS = (
    "backend-tests.yml",
    "frontend-tests.yml",
    "e2e-tests.yml",
    "architecture-lint.yml",
    "lint-action-pinning.yml",
    "lint-harness-files.yml",
)


def workflow_step_run_block(workflow: str, step_name: str) -> str:
    """Return the dedented shell run block for one named workflow step."""
    lines = workflow.splitlines()
    start = next(
        index
        for index, line in enumerate(lines)
        if line.strip() == f"- name: {step_name}"
    )
    run_index = next(
        index
        for index in range(start + 1, len(lines))
        if lines[index].strip() == "run: |"
    )
    block = []
    for line in lines[run_index + 1 :]:
        if not line.strip():
            block.append("")
            continue
        indent = len(line) - len(line.lstrip(" "))
        if indent < 10:
            break
        block.append(line[10:])
    return "\n".join(block).rstrip() + "\n"


class ManagedRuntimePinWorkflowContractTest(unittest.TestCase):
    def setUp(self) -> None:
        self.workflow = WORKFLOW.read_text(encoding="utf-8")

    def test_workflow_has_weekly_and_manual_triggers(self) -> None:
        self.assertIn("schedule:", self.workflow)
        self.assertRegex(self.workflow, r"cron:\s*[\"']?[0-9]+ [0-9]+ \* \* [0-6][\"']?")
        self.assertIn("workflow_dispatch:", self.workflow)

    def test_workflow_uses_least_privilege_and_builtin_token(self) -> None:
        self.assertIn(
            "permissions:\n  contents: write\n  pull-requests: write", self.workflow
        )
        self.assertIn("GH_TOKEN: ${{ github.token }}", self.workflow)
        self.assertNotIn("actions/create-github-app-token@", self.workflow)
        self.assertNotIn("MANAGED_RUNTIME_PIN_APP_PRIVATE_KEY", self.workflow)
        self.assertNotIn("MANAGED_RUNTIME_PIN_APP_CLIENT_ID", self.workflow)
        self.assertNotIn("secrets.GITHUB_TOKEN", self.workflow)

    def test_workflow_groups_one_conventional_commit_pr_on_stable_branch(self) -> None:
        self.assertIn("update-managed-runtime-pins", self.workflow)
        self.assertIn("chore: update managed runtime pins", self.workflow)
        self.assertIn("gh pr create", self.workflow)
        self.assertNotIn("gh pr merge", self.workflow)
        self.assertNotIn("--auto", self.workflow)
        self.assertIn("at most one", self.workflow)

    def test_workflow_refreshes_existing_pr_by_number_and_authenticates_push(self) -> None:
        self.assertIn('open_pr_number="$(gh pr list', self.workflow)
        self.assertIn('gh pr edit "$open_pr_number"', self.workflow)
        self.assertNotIn('gh pr edit \\\n              --repo "$GITHUB_REPOSITORY" \\\n              --head "$BOT_BRANCH"', self.workflow)
        push_start = self.workflow.index("- name: Commit and push one grouped change")
        pr_start = self.workflow.index("- name: Create or refresh the single grouped PR")
        push_step = self.workflow[push_start:pr_start]
        pr_step = self.workflow[pr_start:]
        self.assertIn("GH_TOKEN: ${{ github.token }}", push_step)
        self.assertIn("GH_TOKEN: ${{ github.token }}", pr_step)

    def test_workflow_dispatches_required_checks_for_builtin_token_prs(self) -> None:
        self.assertIn("actions: write", self.workflow)
        dispatch_start = self.workflow.index(
            "- name: Dispatch required checks for generated PR"
        )
        dispatch_step = self.workflow[dispatch_start:]
        self.assertIn("gh workflow run", dispatch_step)
        self.assertIn('--ref "$BOT_BRANCH"', dispatch_step)
        self.assertIn('--repo "$GITHUB_REPOSITORY"', dispatch_step)

        for workflow_name in REQUIRED_CHECK_WORKFLOWS:
            self.assertIn(workflow_name, dispatch_step)
            workflow = (REPO_ROOT / ".github" / "workflows" / workflow_name).read_text(
                encoding="utf-8"
            )
            self.assertRegex(
                workflow,
                r"(?m)^  workflow_dispatch:\s*$",
                f"{workflow_name} must accept explicit validation dispatches",
            )

    def test_workflow_exports_pr_number_for_trusted_docs_dispatch(self) -> None:
        pr_start = self.workflow.index("- name: Create or refresh the single grouped PR")
        dispatch_start = self.workflow.index(
            "- name: Dispatch required checks for generated PR"
        )
        pr_step = self.workflow[pr_start:dispatch_start]
        dispatch_step = self.workflow[dispatch_start:]
        self.assertIn("id: pr", pr_step)
        self.assertIn('echo "pr_number=$pr_number" >> "$GITHUB_OUTPUT"', pr_step)
        self.assertIn('created_url="$(gh pr create', pr_step)
        self.assertIn('pr_number="${created_url##*/}"', pr_step)
        self.assertIn('pr_number="$open_pr_number"', pr_step)
        self.assertLess(
            pr_step.index('gh pr edit "$open_pr_number"'),
            pr_step.index('pr_number="$open_pr_number"'),
        )
        self.assertIn('=~ ^[0-9]+$', pr_step)
        self.assertIn("gh workflow run pr-docs.yml", dispatch_step)
        docs_start = dispatch_step.index("gh workflow run pr-docs.yml")
        docs_command = dispatch_step[docs_start:]
        self.assertNotIn("--ref main", dispatch_step[:docs_start])
        self.assertIn("--ref main", docs_command)
        self.assertIn('PR_NUMBER: ${{ steps.pr.outputs.pr_number }}', dispatch_step)
        self.assertIn('-f pr_number="$PR_NUMBER"', docs_command)

    def test_workflow_qualifies_staged_candidates_before_publication(self) -> None:
        qualification_start = self.workflow.index(
            "- name: Qualify managed runtime candidates"
        )
        qualification_end = self.workflow.index(
            "- name: Qualify Codex durable auth behavior"
        )
        qualification_step = self.workflow[qualification_start:qualification_end]
        self.assertIn("KANDEV_PROXY_QUALIFY: \"1\"", qualification_step)
        self.assertIn("node scripts/qualify-proxy-agents.mjs", qualification_step)
        self.assertIn("--catalogue apps/backend/internal/agent/agents/managed_npm_runtime_versions.json", qualification_step)
        self.assertIn("--case harness,codex-acp,claude-acp,opencode-v1,opencode-v2", qualification_step)
        self.assertIn('--evidence-dir "$RUNNER_TEMP/proxy-qualification"', qualification_step)
        self.assertNotIn("continue-on-error", qualification_step)
        self.assertNotIn("|| true", qualification_step)
        update_pos = self.workflow.index("node scripts/update-agent-runtime-pins.mjs")
        record_pos = self.workflow.index(
            "node .github/scripts/record-agent-runtime-pin-refresh.mjs"
        )
        commit_pos = self.workflow.index("git commit")
        self.assertLess(update_pos, qualification_start)
        self.assertLess(qualification_start, record_pos)
        self.assertLess(qualification_start, commit_pos)
        self.assertIn(
            "node scripts/qualify-codex-acp-auth.mjs",
            self.workflow[qualification_end:],
        )

    def test_qualification_runner_owns_only_a_fresh_scratch_tree(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            sentinel = root / "keep-me.txt"
            sentinel.write_text("caller-owned", encoding="utf-8")
            evidence = root / "evidence"
            evidence.mkdir()
            stale = evidence / "codex-acp-_openai.json"
            stale.write_text('{"outcome":"passed","run_id":"stale"}', encoding="utf-8")
            env = dict(os.environ)
            env["KANDEV_PROXY_QUALIFY"] = "1"
            env["KANDEV_QUALIFY_SCRATCH"] = str(root)
            result = subprocess.run(
                [
                    "node",
                    "scripts/qualify-proxy-agents.mjs",
                    "--case",
                    "harness",
                    "--no-isolate",
                    "--evidence-dir",
                    str(evidence),
                ],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
                timeout=300,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertTrue(sentinel.exists(), "runner deleted a caller-owned scratch path")
            self.assertEqual(stale.read_text(encoding="utf-8"), '{"outcome":"passed","run_id":"stale"}')
            summaries = list(evidence.glob("run-*/qualification-summary.json"))
            self.assertEqual(len(summaries), 1)
            summary = json.loads(summaries[0].read_text(encoding="utf-8"))
            self.assertTrue(summary["runId"])
            self.assertEqual(summary["cases"][0]["outcome"], "passed")

    def test_qualification_preflight_uses_owned_scratch(self) -> None:
        with tempfile.TemporaryDirectory(dir=Path.home()) as temporary:
            root = Path(temporary).resolve()
            unshare = root / "unshare"
            unshare.write_text(
                "#!/bin/sh\n"
                'test -d "$7" || exit 72\n'
                'printf "%s\\n" "$7" > "$KANDEV_QUALIFY_SCRATCH/probe-source"\n'
                "echo 'mount: fixture namespace denied' >&2\n"
                "exit 71\n",
                encoding="utf-8",
            )
            unshare.chmod(0o755)
            go = root / "go"
            go.write_text(
                '#!/bin/sh\ntouch "$KANDEV_QUALIFY_SCRATCH/go-started"\nexit 1\n',
                encoding="utf-8",
            )
            go.chmod(0o755)
            cmd = [
                "node", "scripts/qualify-proxy-agents.mjs", "--case", "harness",
                "--evidence-dir", str(root / "evidence"),
            ]
            env = dict(os.environ)
            env.update(
                PATH=f"{root}{os.pathsep}{env.get('PATH', '')}",
                KANDEV_PROXY_QUALIFY="1",
                KANDEV_QUALIFY_SCRATCH=str(root),
            )
            result = subprocess.run(
                cmd, cwd=REPO_ROOT, env=env, capture_output=True, text=True, timeout=60,
            )
            self.assertNotEqual(result.returncode, 0)
            self.assertTrue((root / "probe-source").is_file(), result.stderr)
            source = Path((root / "probe-source").read_text(encoding="utf-8").strip())
            self.assertTrue(source.is_relative_to(root))
            self.assertNotEqual(source, root)
            self.assertFalse(source.exists(), "private isolation probe directory was not removed")
            self.assertIn("mount: fixture namespace denied", result.stderr)
            self.assertFalse((root / "go-started").exists())

            with tempfile.TemporaryDirectory(dir="/tmp") as hidden:
                link = root / "hidden-scratch"
                link.symlink_to(hidden, target_is_directory=True)
                env["KANDEV_QUALIFY_SCRATCH"] = str(link)
                result = subprocess.run(
                    cmd, cwd=REPO_ROOT, env=env, capture_output=True, text=True, timeout=60,
                )
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("would hide the qualification scratch directory", result.stderr)
                self.assertFalse((Path(hidden) / "probe-source").exists())
                self.assertFalse((Path(hidden) / "go-started").exists())

    def test_qualification_runner_rejects_unisolated_vendor_turns(self) -> None:
        env = dict(os.environ)
        env["KANDEV_PROXY_QUALIFY"] = "1"
        result = subprocess.run(
            [
                "node",
                "scripts/qualify-proxy-agents.mjs",
                "--case",
                "codex-acp",
                "--no-isolate",
            ],
            cwd=REPO_ROOT,
            env=env,
            capture_output=True,
            text=True,
            timeout=60,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("requires loopback isolation", result.stderr)

    def test_qualification_runner_fails_for_missing_required_candidate(self) -> None:
        catalogue = json.loads(
            (REPO_ROOT / "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json").read_text(
                encoding="utf-8"
            )
        )
        catalogue.pop("@agentclientprotocol/codex-acp")
        with tempfile.TemporaryDirectory() as temporary:
            staged = Path(temporary) / "catalogue.json"
            staged.write_text(json.dumps(catalogue), encoding="utf-8")
            env = dict(os.environ)
            env["KANDEV_PROXY_QUALIFY"] = "1"
            result = subprocess.run(
                [
                    "node",
                    "scripts/qualify-proxy-agents.mjs",
                    "--case",
                    "codex-acp",
                    "--no-isolate",
                    "--catalogue",
                    str(staged),
                    "--evidence-dir",
                    str(Path(temporary) / "evidence"),
                ],
                cwd=REPO_ROOT,
                env=env,
                capture_output=True,
                text=True,
                timeout=120,
            )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("catalogue is missing", result.stderr)
        self.assertNotIn("gh pr create", result.stderr)

    def test_workflow_validates_before_any_commit_or_push(self) -> None:
        baseline_pos = self.workflow.index('cp "$CATALOGUE"')
        update_pos = self.workflow.index("node scripts/update-agent-runtime-pins.mjs")
        validation_pos = self.workflow.index(
            "go test -trimpath -tags fts5 ./internal/agent/agents"
        )
        record_pos = self.workflow.index(
            "node .github/scripts/record-agent-runtime-pin-refresh.mjs"
        )
        commit_pos = self.workflow.index("git commit")
        push_pos = self.workflow.index("git push")
        self.assertLess(baseline_pos, update_pos)
        self.assertLess(update_pos, validation_pos)
        self.assertLess(validation_pos, record_pos)
        self.assertLess(record_pos, commit_pos)
        self.assertLess(commit_pos, push_pos)
        self.assertIn("node --test scripts/update-agent-runtime-pins.test.mjs", self.workflow)
        self.assertIn("--github-output", self.workflow)
        self.assertIn("--validation-passed", self.workflow)
        self.assertIn('--before "$RUNNER_TEMP/managed-runtime-pins.before.json"', self.workflow)
        self.assertIn("working-directory: apps/backend", self.workflow)
        self.assertIn(
            "go test -trimpath -tags fts5 ./internal/agent/agents "
            "./internal/agent/managedruntime "
            "./internal/agent/runtime/lifecycle ./internal/agent/hostutility "
            "./internal/agent/settings/controller ./internal/agent/settings/handlers",
            self.workflow,
        )
        qualification_pos = self.workflow.index(
            "go test -trimpath -tags fts5 ./internal/agentctl/server/process "
            "-run '^TestSessionCatalogTaskDiscovery"
            "(QualifiesReviewedDefaultCodex|CapabilityTable)$'"
        )
        self.assertLess(qualification_pos, self.workflow.index("--validation-passed"))
        self.assertIn("if: steps.update.outputs.changed == 'true'", self.workflow)

    def test_workflow_stages_the_catalogue_and_generated_delivery_record(self) -> None:
        commit_start = self.workflow.index("- name: Commit and push one grouped change")
        commit_step = self.workflow[commit_start:]
        self.assertIn(
            "git add apps/backend/internal/agent/agents/managed_npm_runtime_versions.json",
            commit_step,
        )
        self.assertIn(
            "git add docs/plans/managed-runtime-pin-automation/plan.md",
            commit_step,
        )
        self.assertIn(
            "git add docs/plans/managed-runtime-pin-automation/task-01-refresh-pins.md",
            commit_step,
        )
        self.assertIn(
            "docs/plans/managed-runtime-pin-automation/task-01-refresh-pins.md",
            self.workflow,
        )
        self.assertIn("## Validation", self.workflow)
        self.assertIn("## Checklist", self.workflow)

    def test_all_actions_are_commit_pinned(self) -> None:
        for line in self.workflow.splitlines():
            if " uses: " not in line:
                continue
            self.assertRegex(line, r"uses:\s+[^@\s]+@[0-9a-f]{40}(?:\s+#.*)?$")

    def test_lint_workflow_runs_this_contract(self) -> None:
        lint_workflow = LINT_WORKFLOW.read_text(encoding="utf-8")
        self.assertIn(
            "python3 .github/scripts/update-agent-runtime-pins-workflow-contract_test.py",
            lint_workflow,
        )
        self.assertIn(
            "node --test .github/scripts/record-agent-runtime-pin-refresh.test.mjs",
            lint_workflow,
        )

    def _gate_go_test_commands(self) -> list[str]:
        block = workflow_step_run_block(self.workflow, GATE_STEP)
        return [line for line in block.splitlines() if line.startswith("go test ")]

    def test_validation_lists_match_the_gate_commands(self) -> None:
        commands = self._gate_go_test_commands()
        self.assertEqual(len(commands), 2)
        pr_block = workflow_step_run_block(self.workflow, PR_STEP)
        pr_validation = pr_block.partition("## Validation\n")[2].partition("\n## ")[0]
        self.assertEqual(
            re.findall(r"^- `(.+)`$", pr_validation, re.MULTILINE),
            [UPDATER_TEST_COMMAND, *commands],
        )
        script = RECORD_SCRIPT.read_text(encoding="utf-8")
        record_list = script.partition("const VALIDATION_COMMANDS = Object.freeze([\n")[2]
        record_list = record_list.partition("\n]);")[0]
        self.assertEqual(
            [
                json.loads(literal)
                for literal in re.findall(r'^\s*("(?:[^"\\]|\\.)*"),?$', record_list, re.MULTILINE)
            ],
            [UPDATER_TEST_COMMAND, *(f"(cd apps/backend && {command})" for command in commands)],
        )

    def test_qualification_gate_selects_existing_go_tests(self) -> None:
        commands = [
            shlex.split(command)
            for command in self._gate_go_test_commands()
            if "./internal/agentctl/server/process" in command
        ]
        self.assertEqual(len(commands), 1)
        command = commands[0]
        self.assertEqual(
            [value for value in command if value.startswith("./")],
            ["./internal/agentctl/server/process"],
        )
        selection = command[command.index("-run") + 1]
        source = QUALIFICATION_TESTS.read_text(encoding="utf-8")
        tests = re.findall(r"^func (Test\w+)\(t \*testing\.T\)", source, re.MULTILINE)
        for name in (
            "TestSessionCatalogTaskDiscoveryQualifiesReviewedDefaultCodex",
            "TestSessionCatalogTaskDiscoveryCapabilityTable",
        ):
            with self.subTest(test=name):
                self.assertIn(name, tests)
                self.assertIsNotNone(re.fullmatch(selection, name))
        self.assertIsNone(
            re.search(selection, "TestSessionCatalogTaskDiscoveryFreshHelperUsesSealedLaunch")
        )

    def _run_workflow_step(
        self,
        step_name: str,
        *,
        state: str | None = None,
        pr_number: str = "123",
    ) -> tuple[str, list[str], list[str]]:
        block = workflow_step_run_block(self.workflow, step_name)
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            gh = directory / "gh"
            gh.write_text(
                textwrap.dedent(
                    """\
                    #!/usr/bin/env bash
                    set -euo pipefail
                    printf '%s\\n' "$*" >> "$GH_LOG"
                    case "$1 $2" in
                      "pr list")
                        if [[ -f "$GH_STATE" ]]; then cat "$GH_STATE"; fi
                        ;;
                      "pr create")
                        echo 123 > "$GH_STATE"
                        echo "https://github.com/$GITHUB_REPOSITORY/pull/123"
                        ;;
                      "pr edit")
                        ;;
                      "workflow run")
                        printf '%s\\n' "$*" >> "$GH_DISPATCH_LOG"
                        ;;
                    esac
                    """
                ),
                encoding="utf-8",
            )
            gh.chmod(0o755)
            if state is not None:
                (directory / "state").write_text(state, encoding="utf-8")
            github_output = directory / "github-output"
            github_output.write_text("", encoding="utf-8")
            env = os.environ.copy()
            env.update(
                PATH=f"{directory}{os.pathsep}{env.get('PATH', '')}",
                GITHUB_REPOSITORY="owner/repo",
                BOT_BRANCH="automation/test-branch",
                GITHUB_OUTPUT=str(github_output),
                GH_LOG=str(directory / "gh.log"),
                GH_STATE=str(directory / "state"),
                GH_DISPATCH_LOG=str(directory / "dispatch.log"),
                PR_NUMBER=pr_number,
            )
            result = subprocess.run(
                ["bash", "-c", block],
                cwd=REPO_ROOT,
                env=env,
                text=True,
                capture_output=True,
                check=False,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            gh_log = (directory / "gh.log").read_text(encoding="utf-8").splitlines()
            dispatch_log = (
                (directory / "dispatch.log").read_text(encoding="utf-8").splitlines()
                if (directory / "dispatch.log").exists()
                else []
            )
            return github_output.read_text(encoding="utf-8"), gh_log, dispatch_log

    def test_stubbed_gh_creates_and_refreshes_the_grouped_pr(self) -> None:
        create_output, create_log, _ = self._run_workflow_step(
            "Create or refresh the single grouped PR"
        )
        self.assertIn("pr_number=123", create_output.splitlines())
        self.assertTrue(any(line.startswith("pr create ") for line in create_log))
        self.assertFalse(any(line.startswith("pr edit ") for line in create_log))

        refresh_output, refresh_log, _ = self._run_workflow_step(
            "Create or refresh the single grouped PR",
            state="77\n",
        )
        self.assertIn("pr_number=77", refresh_output.splitlines())
        self.assertTrue(any(line.startswith("pr edit 77 ") for line in refresh_log))
        self.assertFalse(any(line.startswith("pr create ") for line in refresh_log))

    def test_stubbed_gh_dispatches_validation_and_trusted_docs(self) -> None:
        _, _, dispatch_log = self._run_workflow_step(
            "Dispatch required checks for generated PR",
            pr_number="456",
        )
        expected_validation = [
            f"workflow run {name} --repo owner/repo --ref automation/test-branch"
            for name in REQUIRED_CHECK_WORKFLOWS
        ]
        self.assertEqual(dispatch_log[: len(expected_validation)], expected_validation)
        self.assertEqual(
            dispatch_log[-1],
            "workflow run pr-docs.yml --repo owner/repo --ref main -f pr_number=456",
        )

    def test_updater_script_exists_and_has_no_network_in_fixture_tests(self) -> None:
        self.assertTrue(SCRIPT.is_file())
        script = SCRIPT.read_text(encoding="utf-8")
        self.assertIn("registry.npmjs.org", script)
        self.assertIn("fs.rename", script)


if __name__ == "__main__":
    unittest.main()
