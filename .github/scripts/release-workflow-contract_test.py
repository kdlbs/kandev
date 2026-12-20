#!/usr/bin/env python3
"""Contract tests for the maintainer release workflow."""

import fnmatch
import json
import os
import re
import shutil
import stat
import subprocess
import tempfile
import unittest
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parents[2]
WORKFLOW_PATH = REPO_ROOT / ".github" / "workflows" / "release.yml"
DIAGNOSTICS_PATH = REPO_ROOT / ".github" / "scripts" / "collect-macos-desktop-diagnostics.sh"
PUBLISH_NPM_PATH = REPO_ROOT / "scripts" / "release" / "publish-npm.sh"
UPDATE_SCOOP_BUCKET_PATH = REPO_ROOT / "scripts" / "release" / "update-scoop-bucket.sh"
NPM_PACKAGES_PATH = REPO_ROOT / "scripts" / "release" / "npm-packages.sh"
HOMEBREW_FORMULA_PATH = REPO_ROOT / "scripts" / "release" / "kandev.rb"
RUNTIME_SIZE_REPORT_SCRIPT_PATH = REPO_ROOT / "scripts" / "release" / "write-runtime-size-report.sh"
PUBLIC_KEY_PATH = REPO_ROOT / ".github" / "release-signing-key.asc"
RELEASE_PROCESS_PATH = REPO_ROOT / "docs" / "public" / "release-process.md"
LINT_WORKFLOW_PATH = REPO_ROOT / ".github" / "workflows" / "lint-action-pinning.yml"
REMOTE_HELPER_ASSETS_PATH = REPO_ROOT / "scripts" / "release" / "remote-helper-assets.mjs"
WORKFLOW = WORKFLOW_PATH.read_text()
DIAGNOSTICS = DIAGNOSTICS_PATH.read_text()
PUBLISH_NPM = PUBLISH_NPM_PATH.read_text()
UPDATE_SCOOP_BUCKET = UPDATE_SCOOP_BUCKET_PATH.read_text()
NPM_PACKAGES = NPM_PACKAGES_PATH.read_text()
RELEASE_PROCESS = RELEASE_PROCESS_PATH.read_text()
LINT_WORKFLOW = LINT_WORKFLOW_PATH.read_text()
NORMAL_RELEASE_IF = (
    "if: ${{ !inputs.dry_run && !inputs.desktop_validation_only "
    "&& inputs.backfill_tag == '' }}"
)
CANONICAL_HELPERS = (
    "agentctl-linux-amd64",
    "agentctl-linux-arm64",
    "agentctl-darwin-amd64",
    "agentctl-darwin-arm64",
    "agentctl-windows-amd64.exe",
)
HELPER_VERSION = "v1.2.3"
HELPER_COMMIT = "a" * 40


def step_block(name: str) -> str:
    marker = f"      - name: {name}"
    start = WORKFLOW.find(marker)
    if start == -1:
        raise AssertionError(f"step not found: {name}")
    next_step = re.search(r"\n      - (?:name|uses): ", WORKFLOW[start + 1 :])
    end = len(WORKFLOW) if next_step is None else start + 1 + next_step.start()
    return WORKFLOW[start:end]


def job_block(name: str) -> str:
    marker = f"  {name}:"
    start = WORKFLOW.find(marker)
    if start == -1:
        raise AssertionError(f"job not found: {name}")
    next_job = re.search(r"\n  [a-zA-Z0-9_-]+:\n", WORKFLOW[start + 1 :])
    end = len(WORKFLOW) if next_job is None else start + 1 + next_job.start()
    return WORKFLOW[start:end]


def job_condition(name: str) -> str:
    match = re.search(r"(?m)^    if: [^\n]*(?:\n {6,}[^\n]*)*", job_block(name))
    if match is None:
        raise AssertionError(f"job condition not found: {name}")
    return " ".join(match.group().split())


def job_step_block(job_name: str, name: str) -> str:
    job = job_block(job_name)
    marker = f"      - name: {name}"
    start = job.find(marker)
    if start == -1:
        raise AssertionError(f"step not found in {job_name}: {name}")
    next_step = re.search(r"\n      - (?:name|uses): ", job[start + 1 :])
    end = len(job) if next_step is None else start + 1 + next_step.start()
    return job[start:end]


def step_run_script(block: str) -> str:
    lines = block.splitlines()
    for index, line in enumerate(lines):
        if line != "        run: |":
            continue
        script_lines = []
        for script_line in lines[index + 1 :]:
            if script_line and not script_line.startswith("          "):
                break
            script_lines.append(script_line[10:] if script_line else "")
        return "\n".join(script_lines).rstrip() + "\n"
    raise AssertionError("step has no multiline run script")


def run_release_merge_step(
    merge_responses: list[tuple[int, str, str]],
    view_responses: list[tuple[int, str, str]],
    main_sha: str = "b" * 40,
) -> tuple[subprocess.CompletedProcess, list[dict], list[str]]:
    """Run the real merge step against recorded gh responses and sleep calls.

    Each response is ``(returncode, stdout, stderr)`` and is served in order;
    the last response repeats after the list is exhausted.
    """
    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        tools = root / "tools"
        tools.mkdir()
        calls = root / "calls.jsonl"
        sleeps = root / "sleeps.txt"
        responses = root / "responses.json"
        responses.write_text(
            json.dumps(
                {
                    "pr merge": [list(response) for response in merge_responses],
                    "pr view": [list(response) for response in view_responses],
                }
            )
        )
        gh = tools / "gh"
        gh.write_text(
            "#!/usr/bin/env python3\n"
            "import json, os, sys\n"
            "from pathlib import Path\n"
            "args = sys.argv[1:]\n"
            "kind = ' '.join(args[:2])\n"
            "admin_vars = sorted(\n"
            "    key for key, value in os.environ.items() if value == 'merge-token'\n"
            ")\n"
            "with open(os.environ['CALLS'], 'a') as log:\n"
            "    log.write(json.dumps({\n"
            "        'args': args,\n"
            "        'gh_token': os.environ.get('GH_TOKEN'),\n"
            "        'merge_token': os.environ.get('MERGE_TOKEN'),\n"
            "        'admin_vars': admin_vars,\n"
            "    }) + '\\n')\n"
            "state = Path(os.environ['STATE_DIR']) / (kind.replace(' ', '-') + '.count')\n"
            "index = int(state.read_text()) if state.exists() else 0\n"
            "state.write_text(str(index + 1))\n"
            "responses = json.loads(Path(os.environ['RESPONSES']).read_text())[kind]\n"
            "code, out, err = responses[min(index, len(responses) - 1)]\n"
            "sys.stdout.write(out)\n"
            "sys.stderr.write(err)\n"
            "sys.exit(code)\n"
        )
        gh.chmod(0o755)
        sleep = tools / "sleep"
        sleep.write_text('#!/bin/sh\nprintf \'%s\\n\' "$1" >> "$SLEEPS"\n')
        sleep.chmod(0o755)

        git = tools / "git"
        git.write_text('#!/bin/sh\nprintf "%s\trefs/heads/main\n" "$FIXTURE_MAIN_SHA"\n')
        git.chmod(0o755)
        env = {
            **os.environ,
            "PATH": f"{tools}:{os.environ['PATH']}",
            "FIXTURE_MAIN_SHA": main_sha,
            "SOURCE_SHA": "b" * 40,
            "CALLS": str(calls),
            "STATE_DIR": str(root),
            "RESPONSES": str(responses),
            "SLEEPS": str(sleeps),
            "MERGE_TOKEN": "merge-token",
            "READ_TOKEN": "read-token",
            "PR_URL": "https://github.com/fixture/repo/pull/1",
            "EXPECTED_HEAD": "a" * 40,
            "MSG": "release: publish 1.2.3",
        }
        result = subprocess.run(
            [
                shutil.which("bash"),
                "-c",
                step_run_script(step_block("Merge release PR with administrator token")),
            ],
            env=env,
            cwd=root,
            capture_output=True,
            text=True,
        )
        recorded_calls = (
            [json.loads(line) for line in calls.read_text().splitlines()]
            if calls.exists()
            else []
        )
        recorded_sleeps = sleeps.read_text().split() if sleeps.exists() else []
        return result, recorded_calls, recorded_sleeps


class ReleaseWorkflowContractTest(unittest.TestCase):
    # @covers AC-CI-ACTIONS-SECURITY-002.1
    def test_publication_metadata_stays_in_arguments_without_shell_execution(self):
        cases = (
            ("docker-universal-manifest", "Promote staging to final tags"),
            ("publish-release", "Generate and verify updater manifest"),
            ("publish-npm", "Publish npm packages"),
            ("publish-npm-nightly", "Publish npm nightly packages"),
            ("update-homebrew-tap", "Update Homebrew tap formula"),
            ("update-scoop-bucket", "Update Scoop bucket"),
        )
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tools = root / "tools"
            tools.mkdir()
            log = root / "calls.jsonl"
            stub = tools / "stub"
            stub.write_text(
                "#!/usr/bin/env python3\nimport json,os,sys\n"
                "with open(os.environ['CALLS'], 'a') as f: f.write(json.dumps(sys.argv[1:]) + '\\n')\n"
                "if sys.argv[1:2] == ['show']: print('2026-10-26T00:00:00Z')\n"
            )
            stub.chmod(0o755)
            for name in ("git", "node", "bash"):
                (tools / name).symlink_to(stub)
            assets = root / "dist/release-assets"
            assets.mkdir(parents=True)
            (assets / "latest.json").write_text("{}")
            payload = "v1.2.3$(touch marker)`touch marker`\"'\nwith space"
            env = {**os.environ, "PATH": f"{tools}:{os.environ['PATH']}", "CALLS": str(log),
                   "RELEASE_TAG": payload, "RELEASE_VERSION": payload, "NIGHTLY_VERSION": payload,
                   "GITHUB_REPOSITORY": "fixture/repository", "AMD64_REF": "sha256:amd64", "ARM64_REF": "sha256:arm64",
                   "NIGHTLY_BASELINE": "1.2.3", "NIGHTLY_AT_START": "", "NIGHTLY_TAGS_AT_START": ""}
            for job, step in cases:
                with self.subTest(job=job):
                    log.unlink(missing_ok=True)
                    script = step_run_script(job_step_block(job, step))
                    script = re.sub(r"\$\{\{ needs\.[\w-]+\.outputs\.(?:tag|version) \}\}", payload, script)
                    script = script.replace("${{ github.repository }}", "fixture/repository")
                    result = subprocess.run(
                        [shutil.which("bash"), "-c", script], env=env,
                        text=True, cwd=root, capture_output=True,
                    )
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertFalse((root / "marker").exists())
                    calls = [json.loads(line) for line in log.read_text().splitlines()]
                    self.assertTrue(any(payload in arg for call in calls for arg in call), calls)

    # @covers AC-CI-ACTIONS-SECURITY-002.2
    def test_every_release_checkout_disables_credential_persistence(self):
        checkouts = list(re.finditer(r"(?m)^      - uses: actions/checkout@", WORKFLOW))
        self.assertGreater(len(checkouts), 6)
        for checkout in checkouts:
            suffix = WORKFLOW[checkout.start():]
            end = re.search(r"(?m)^      - |^  [\w-]+:", suffix[1:])
            block = suffix if end is None else suffix[:end.start() + 1]
            self.assertIn("persist-credentials: false", block)

    def test_release_pushes_use_only_command_scoped_git_authentication(self):
        for name in ("Create release PR", "Create and push signed release tag"):
            block = step_block(name)
            self.assertIn("GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}", block)
            script = step_run_script(block)
            self.assertIn("credential.helper=", script)
            self.assertIn("credential.helper=!gh auth git-credential", script)
            self.assertNotIn("git config credential", script)
            self.assertNotIn("gh auth setup-git", script)

    def test_authenticated_pushes_preserve_branch_creation_and_tag_retry(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tools = root / "tools"
            tools.mkdir()
            log = root / "git-calls"
            git = tools / "git"
            git.write_text(
                "#!/usr/bin/env python3\nimport json,os,sys\nfrom pathlib import Path\n"
                "args=sys.argv[1:]\n"
                "with open(os.environ['CALLS'],'a') as f: f.write(json.dumps(args)+'\\n')\n"
                "if 'push' in args:\n"
                " assert args[:4] == ['-c','credential.helper=','-c','credential.helper=!gh auth git-credential']\n"
                " assert os.environ.get('GH_TOKEN') == 'fixture-token'\n"
                " if args[-1:] == ['v1.2.3']:\n"
                "  marker=Path('tag-attempted')\n"
                "  if not marker.exists(): marker.touch(); sys.exit(1)\n"
                "if args[:2] == ['rev-parse','HEAD']: print('a'*40)\n"
            )
            git.chmod(0o755)
            gh = tools / "gh"
            gh.write_text("#!/usr/bin/env python3\nprint('https://github.com/fixture/repo/pull/1')\n")
            gh.chmod(0o755)
            sleep = tools / "sleep"
            sleep.write_text("#!/usr/bin/env python3\n")
            sleep.chmod(0o755)
            for name in ("Create release PR", "Create and push signed release tag"):
                block = step_block(name)
                env = {**os.environ, "PATH": f"{tools}:{os.environ['PATH']}", "CALLS": str(log),
                       "NEXT": "1.2.3", "TAG": "v1.2.3", "GITHUB_OUTPUT": str(root / "outputs")}
                env.pop("GH_TOKEN", None)
                if "GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}" in block:
                    env["GH_TOKEN"] = "fixture-token"
                result = subprocess.run([shutil.which("bash"), "-c", step_run_script(block)], env=env,
                                        text=True, cwd=root, capture_output=True)
                self.assertEqual(result.returncode, 0, result.stderr)
            calls = [json.loads(line) for line in log.read_text().splitlines()]
            pushes = [call[call.index("push") + 1:] for call in calls if "push" in call]
            self.assertEqual(pushes, [["origin", "--delete", "release/v1.2.3"],
                                     ["-u", "origin", "release/v1.2.3"],
                                     ["origin", "v1.2.3"], ["origin", "v1.2.3"]])

    def test_browser_demo_is_optional_only_for_legacy_tags_and_absent_on_nightly(self):
        job = job_block("build-web")
        self.assertIn("browser_demo: ${{ steps.demo_support.outputs.available }}", job)
        detect = job_step_block("build-web", "Detect browser demo support")
        self.assertIn("inputs.channel == 'stable'", detect)
        script = step_run_script(detect)
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            output = root / "output"
            env = {**os.environ, "GITHUB_OUTPUT": str(output), "BACKFILL_TAG": "v1.2.3"}
            for available in (False, True):
                if available:
                    path = root / "scripts/browser-demo/build-web-demo.sh"
                    path.parent.mkdir(parents=True)
                    path.write_text("#!/bin/sh\n")
                result = subprocess.run(["bash", "-c", script], cwd=root, env=env, capture_output=True, text=True)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(output.read_text().splitlines()[-1], f"available={str(available).lower()}")
        for name in ("Build browser demo", "Package browser demo"):
            self.assertIn("steps.demo_support.outputs.available == 'true'", job_step_block("build-web", name))
        publish = job_block("publish-release")
        download = re.search(r"(?ms)^      - name: Download browser demo.*?(?=^      - )", publish).group()
        self.assertIn("needs.build-web.outputs.browser_demo == 'true'", download)
        self.assertIn("needs.build-web.outputs.browser_demo == 'true'", job_step_block("publish-release", "Verify browser demo asset"))
        self.assertIn("needs.build-web.outputs.browser_demo == 'true'", job_condition("notify-browser-demo"))

    def test_fresh_stable_release_requires_browser_demo_support(self):
        script = step_run_script(job_step_block("build-web", "Detect browser demo support"))
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp) / "output"
            env = {**os.environ, "GITHUB_OUTPUT": str(output), "BACKFILL_TAG": ""}
            result = subprocess.run(["bash", "-c", script], cwd=temp, env=env, capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("Browser demo build script is required", result.stderr)
            self.assertFalse(output.exists())
        for job in ("publish-npm", "update-homebrew-tap", "update-scoop-bucket"):
            self.assertNotIn("browser_demo", job_condition(job))

    def test_browser_demo_dispatch_follows_successful_stable_publication(self):
        condition = job_condition("notify-browser-demo")
        for guard in ("!cancelled()", "inputs.channel == 'stable'", "!inputs.dry_run",
                      "!inputs.desktop_validation_only", "needs.publish-release.result == 'success'"):
            self.assertIn(guard, condition)
        job = job_block("notify-browser-demo")
        self.assertIn("needs: [prepare, build-web, publish-release]", job)
        self.assertIn("environment: release", job)
        step = job_step_block("notify-browser-demo", "Dispatch landing browser demo")
        self.assertIn("secrets.LANDING_REPOSITORY_DISPATCH_TOKEN", step)
        self.assertIn("needs.prepare.outputs.tag", step)
        script = step_run_script(step)
        self.assertIn("repos/kdlbs/landing/dispatches", script)
        self.assertIn("kandev_release", script)
        self.assertIn("client_payload", script)
        self.assertIn('"$KANDEV_DEMO_TAG"', script)

    def test_browser_demo_dispatch_payload_and_missing_credentials(self):
        script = step_run_script(job_step_block("notify-browser-demo", "Dispatch landing browser demo"))
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            payload = root / "payload.json"
            gh = root / "gh"
            gh.write_text('#!/bin/sh\ncat > "$DISPATCH_PAYLOAD"\n')
            gh.chmod(0o755)
            env = {**os.environ, "PATH": f"{root}:{os.environ['PATH']}",
                   "GH_TOKEN": "test-token", "KANDEV_DEMO_TAG": "v1.2.3",
                   "DISPATCH_PAYLOAD": str(payload)}
            result = subprocess.run(["bash", "-c", script], env=env, capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(json.loads(payload.read_text()), {
                "event_type": "kandev_release", "client_payload": {"tag": "v1.2.3"},
            })
            payload.unlink()
            env["GH_TOKEN"] = ""
            result = subprocess.run(["bash", "-c", script], env=env, capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("LANDING_REPOSITORY_DISPATCH_TOKEN", result.stderr)
            self.assertFalse(payload.exists())
    def test_contributor_notifications_require_every_stable_publication_channel(self) -> None:
        self.assertRegex(
            WORKFLOW,
            r"(?ms)      notify_contributors:\n"
            r"        description: \"[^\"]+\"\n"
            r"        type: boolean\n"
            r"        default: false",
        )
        job = job_block("notify-contributors")
        condition = job_condition("notify-contributors")
        self.assertIn(
            "needs: [prepare, publish-release, publish-npm, update-homebrew-tap, update-scoop-bucket, publish-plugin-sdk, stable-complete]",
            job,
        )
        success_gates = (
            "needs.prepare.result == 'success'",
            "needs.publish-release.result == 'success'",
            "needs.publish-npm.result == 'success'",
            "needs.update-homebrew-tap.result == 'success'",
            "needs.update-scoop-bucket.result == 'success'",
        )
        for requirement in (
            "!cancelled()",
            "github.event_name == 'workflow_dispatch'",
            "inputs.channel == 'stable'",
            "inputs.notify_contributors",
            "!inputs.dry_run",
            "!inputs.desktop_validation_only",
            *success_gates,
        ):
            with self.subTest(requirement=requirement):
                self.assertIn(requirement, condition)

        normalized_condition = re.sub(r"\s+", "", condition)
        required_conjunction = "&&".join(gate.replace(" ", "") for gate in success_gates)
        self.assertIn(required_conjunction, normalized_condition)

        self.assertNotIn("inputs.backfill_tag", condition)
        self.assertIn("uses: ./.github/workflows/notify-release-contributors.yml", job)
        self.assertIn("release_tag: ${{ needs.prepare.outputs.tag }}", job)
        self.assertIn("dry_run: false", job)
        self.assertIn("contents: read", job)
        self.assertIn("pull-requests: write", job)

    def create_downloaded_helper_artifact(self, root: Path, stable: bool) -> tuple[Path, str]:
        source_dir = root / "source-bin"
        source_dir.mkdir(parents=True)
        version = HELPER_VERSION if stable else "v1.3.0-nightly.sha123456789abc"
        artifact_dir = root / "dist" / "remote-helper-artifact"
        for index, helper in enumerate(CANONICAL_HELPERS):
            source = source_dir / helper
            source.write_bytes(f"canonical helper {index}\n".encode())
            source.chmod(0o755)

        result = subprocess.run(
            [
                "node",
                str(REMOTE_HELPER_ASSETS_PATH),
                "build",
                "--bin-dir",
                str(source_dir),
                "--output-dir",
                str(artifact_dir),
                "--version",
                version,
                "--commit",
                HELPER_COMMIT,
                "--stable",
                str(stable).lower(),
            ],
            cwd=REPO_ROOT,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        for helper in CANONICAL_HELPERS:
            (artifact_dir / "bin" / helper).chmod(0o644)
        return artifact_dir, version

    def run_helper_verifier(
        self, artifact_dir: Path, version: str, stable: bool, commit: str = HELPER_COMMIT
    ) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            [
                "node",
                str(REMOTE_HELPER_ASSETS_PATH),
                "verify-artifact",
                "--artifact-dir",
                str(artifact_dir),
                "--version",
                version,
                "--commit",
                commit,
                "--stable",
                str(stable).lower(),
            ],
            cwd=REPO_ROOT,
            capture_output=True,
            text=True,
            check=False,
        )

    def run_helper_restoration(
        self, job_name: str, root: Path, windows_helper: bool = True
    ) -> subprocess.CompletedProcess[str]:
        restore = step_run_script(
            job_step_block(job_name, "Restore canonical helper executable modes")
        )
        return subprocess.run(
            ["bash", "-euo", "pipefail", "-c", restore],
            cwd=root,
            env={**os.environ, "WINDOWS_HELPER": str(windows_helper).lower()},
            capture_output=True,
            text=True,
            check=False,
        )

    def test_downloaded_canonical_helpers_restore_executable_modes(self) -> None:
        consumers = (("build-bundles", (True, False)), ("verify-release-assets", (True,)))
        for job_name, variants in consumers:
            for stable in variants:
                with self.subTest(job=job_name, stable=stable), tempfile.TemporaryDirectory() as temp:
                    root = Path(temp)
                    artifact_dir, version = self.create_downloaded_helper_artifact(root, stable)
                    helper_bytes = {
                        helper: (artifact_dir / "bin" / helper).read_bytes()
                        for helper in CANONICAL_HELPERS
                    }

                    result = self.run_helper_restoration(job_name, root)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    for helper in CANONICAL_HELPERS:
                        path = artifact_dir / "bin" / helper
                        self.assertEqual(path.stat().st_mode & 0o777, 0o755)
                        self.assertEqual(path.read_bytes(), helper_bytes[helper])

                    verification = self.run_helper_verifier(artifact_dir, version, stable)
                    self.assertEqual(verification.returncode, 0, verification.stderr)

    def test_missing_downloaded_canonical_helper_blocks_restoration(self) -> None:
        for job_name in ("build-bundles", "verify-release-assets"):
            with self.subTest(job=job_name), tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                artifact_dir, _ = self.create_downloaded_helper_artifact(root, stable=True)
                (artifact_dir / "bin" / CANONICAL_HELPERS[0]).unlink()

                result = self.run_helper_restoration(job_name, root)
                self.assertNotEqual(result.returncode, 0)

    def test_helper_restoration_preserves_artifact_identity_validation(self) -> None:
        for job_name in ("build-bundles", "verify-release-assets"):
            with self.subTest(job=job_name), tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                artifact_dir, version = self.create_downloaded_helper_artifact(root, stable=True)

                restoration = self.run_helper_restoration(job_name, root)
                self.assertEqual(restoration.returncode, 0, restoration.stderr)
                verification = self.run_helper_verifier(
                    artifact_dir, version, stable=True, commit="b" * 40
                )
                self.assertNotEqual(verification.returncode, 0)
                self.assertIn("identity does not match", verification.stderr)

    def test_helper_restoration_follows_download_and_precedes_helper_use(self) -> None:
        for job_name in ("build-bundles", "verify-release-assets"):
            with self.subTest(job=job_name):
                job = job_block(job_name)
                download = job_step_block(job_name, "Download canonical remote helpers")
                restore = job_step_block(job_name, "Restore canonical helper executable modes")
                self.assertLess(job.index(download), job.index(restore))
                restore_index = job.index(restore)
                verify_index = job.index("node scripts/release/remote-helper-assets.mjs verify-artifact")
                self.assertLess(restore_index, verify_index)
                if job_name == "build-bundles":
                    package = job_step_block(job_name, "Package bundle")
                    self.assertLess(restore_index, job.index(package))

    def test_agentctl_dependency_guard_covers_release_target_build_modes(self) -> None:
        guard = (REPO_ROOT / "scripts" / "check-agentctl-deps.sh").read_text()
        for target in (
            "linux/amd64/0",
            "linux/arm64/0",
            "darwin/amd64/0",
            "darwin/arm64/0",
            "windows/amd64/0",
            "linux/amd64/1",
            "linux/arm64/1",
            "darwin/amd64/1",
            "darwin/arm64/1",
            "windows/amd64/1",
        ):
            with self.subTest(target=target):
                self.assertIn(f'"{target}"', guard)
        self.assertIn("GOOS=\"$target_os\"", guard)
        self.assertIn("GOARCH=\"$target_arch\"", guard)
        self.assertIn("CGO_ENABLED=\"$target_cgo\"", guard)
        self.assertIn("go list -deps ./cmd/agentctl", guard)

    def test_nightly_runs_on_schedule_or_manual_channel_and_delegates_metadata_resolution(
        self,
    ) -> None:
        self.assertIn('schedule:\n    - cron: "0 12 * * *"', WORKFLOW)
        self.assertRegex(
            WORKFLOW,
            r"(?ms)      channel:\n"
            r"        description: \"Release channel\"\n"
            r"        required: true\n"
            r"        type: choice\n"
            r"        default: stable\n"
            r"        options:\n"
            r"          - stable\n"
            r"          - nightly",
        )

        nightly = job_block("nightly-prepare")
        self.assertIn("github.event_name == 'schedule'", nightly)
        self.assertIn(
            "github.event_name == 'workflow_dispatch' && inputs.channel == 'nightly'",
            nightly,
        )
        self.assertIn("ref: ${{ github.sha }}", nightly)
        validation = step_block("Validate manual Nightly request")
        self.assertIn("refs/heads/main", validation)
        self.assertIn("DESKTOP_VALIDATION_ONLY", validation)
        self.assertIn("BACKFILL_TAG", validation)
        metadata = step_block("Resolve nightly metadata")
        self.assertIn("id: metadata", metadata)
        self.assertIn("bash scripts/release/nightly-release.sh prepare", metadata)
        self.assertIn('--scheduled-sha "${{ github.sha }}"', metadata)
        self.assertIn('--output "$GITHUB_OUTPUT"', metadata)
        self.assertNotIn("npm-view-version.sh", metadata)
        self.assertIn(
            "nightly_tags_at_start: ${{ steps.metadata.outputs.nightly_tags_at_start }}",
            nightly,
        )

    def test_manual_nightly_dry_run_stops_after_preflight(self) -> None:
        summary = step_block("Nightly dry-run summary")
        self.assertIn("github.event_name == 'workflow_dispatch' && inputs.dry_run", summary)
        self.assertIn("steps.metadata.outputs.should_publish", summary)
        self.assertIn("steps.metadata.outputs.version", summary)

        for name in ("build-web", "build-bundles", "publish-npm-nightly"):
            condition = job_condition(name)
            self.assertIn("inputs.channel == 'nightly'", condition)
            self.assertIn("!inputs.dry_run", condition)

        for name in ("build-web", "build-bundles"):
            block = job_block(name)
            self.assertIn(
                "needs.nightly-prepare.result == 'success' && "
                "needs.nightly-prepare.outputs.ref || needs.prepare.outputs.ref",
                block,
            )
            self.assertIn(
                "needs.nightly-prepare.result == 'success' && "
                "needs.nightly-prepare.outputs.tag || needs.prepare.outputs.tag",
                block,
            )

    def test_nightly_package_inventory_remains_shared(self) -> None:
        for package in (
            "kandev",
            "@kdlbs/runtime-linux-x64",
            "@kdlbs/runtime-linux-arm64",
            "@kdlbs/runtime-darwin-x64",
            "@kdlbs/runtime-darwin-arm64",
            "@kdlbs/runtime-win32-x64",
        ):
            self.assertIn(package, NPM_PACKAGES)

        self.assertIn('NIGHTLY_PACKAGES=("kandev" "${RUNTIME_PACKAGES[@]}")', NPM_PACKAGES)

    def test_only_shared_runtime_builds_run_for_a_scheduled_nightly(self) -> None:
        for name in ("build-web", "build-bundles"):
            block = job_block(name)
            self.assertIn("needs: [prepare, nightly-prepare", block)
            self.assertIn("github.event_name == 'workflow_dispatch'", block)
            self.assertIn("github.event_name == 'schedule'", block)
            self.assertIn("inputs.channel == 'nightly'", block)
            self.assertIn("needs.nightly-prepare.outputs.should_publish == 'true'", block)

        for name in (
            "prepare",
            "build-desktop",
            "docker-amd64",
            "docker-arm64",
            "docker-manifest",
            "docker-universal-amd64",
            "docker-universal-arm64",
            "docker-universal-manifest",
            "publish-release",
            "publish-npm",
            "update-homebrew-tap",
            "update-scoop-bucket",
        ):
            block = job_block(name)
            self.assertIn("github.event_name == 'workflow_dispatch'", block)
            self.assertIn("inputs.channel == 'stable'", block)
            self.assertNotIn("github.event_name == 'schedule'", block)

    def test_platform_archives_are_validated_before_tap_consumers_receive_them(
        self,
    ) -> None:
        package = step_block("Package bundle")
        validation = "bash scripts/release/package-bundle.sh --bundle-dir dist/kandev"
        archive = 'tar -czf "$GITHUB_WORKSPACE/dist/kandev-${{ matrix.platform }}.tar.gz"'

        self.assertIn(validation, package)
        self.assertIn(archive, package)
        self.assertLess(package.index(validation), package.index(archive))

    def test_canonical_helper_build_is_shared_reproducible_and_required(self) -> None:
        job = job_block("build-remote-helpers")
        condition = job_condition("build-remote-helpers")
        self.assertIn("needs: [prepare, nightly-prepare]", job)
        self.assertIn("github.event_name == 'workflow_dispatch'", condition)
        self.assertIn("github.event_name == 'schedule'", condition)
        self.assertIn("needs.nightly-prepare.outputs.should_publish == 'true'", condition)

        build = step_block("Build and verify canonical remote helpers")
        for contract in (
            'COMMIT="$(git rev-parse HEAD)"',
            'BUILD_TIME="$(git show -s --format=%cI HEAD)"',
            "-trimpath",
            "-buildvcs=false",
            "cmp ",
            "file -b",
            "validate-darwin-arm64-helper.mjs",
            "remote-helper-assets.mjs build",
        ):
            self.assertIn(contract, build)
        self.assertNotIn("git rev-parse --short", build)
        self.assert_required_artifact_upload_retries("build-remote-helpers", "upload_canonical_helpers")

        bundles = job_block("build-bundles")
        self.assertIn("build-remote-helpers", bundles.split("\n", 4)[2])
        self.assertIn("needs.build-remote-helpers.result == 'success'", job_condition("build-bundles"))
        self.assertIn("name: canonical-remote-helpers", step_block("Download canonical remote helpers"))
        self.assertNotIn("- name: Build remote agentctl helpers", bundles)

    def test_staged_archive_candidates_are_complete_and_not_public_release_inputs(self) -> None:
        package = step_block("Package bundle")
        self.assertIn('"kandev-${{ matrix.platform }}.tar.gz"', package)
        self.assertIn('"kandev-${{ matrix.platform }}-slim.tar.gz"', package)
        self.assertIn('"kandev-${{ matrix.platform }}-full.tar.gz"', package)
        self.assertIn("--variant standard", package)
        self.assertIn("--variant full", package)
        self.assertIn("dist/runtime-candidates", package)
        self.assertIn("inputs.channel == 'stable'", package)

        candidate_check = step_block("Verify staged runtime candidates")
        self.assertIn("-full.tar.gz", candidate_check)
        self.assertIn("-slim.tar.gz", candidate_check)
        self.assertIn("shasum -a 256 -c", candidate_check)
        self.assertIn("windows-x64", candidate_check)

        self.assert_required_artifact_upload_retries("build-bundles", "upload_runtime_candidates")
        candidate_upload = step_block("Upload staged runtime candidates (attempt 1)")
        self.assertIn("name: runtime-candidates-${{ matrix.platform }}", candidate_upload)
        self.assertIn("dist/runtime-candidates", candidate_upload)

        publisher = job_block("publish-release")
        self.assertIn("name: verified-release-assets", publisher)
        self.assertNotIn("pattern: runtime-candidates-*", publisher)
        gate = job_block("verify-release-assets")
        self.assertIn('candidate="kandev-${platform}-${variant}.tar.gz"', gate)
        self.assertIn('published="kandev-${platform}.tar.gz"', gate)
        self.assertIn('published="kandev-${platform}-full.tar.gz"', gate)
        self.assertIn("agentctl-*.gz", step_block("Publish release").replace("dist/release-assets/", ""))
        self.assertIn("agentctl-*.gz.sha256", step_block("Publish release"))

    def test_stable_consumers_switch_to_slim_desktop_and_full_docker_inputs(self) -> None:
        desktop = job_block("build-desktop")
        self.assertIn("name: runtime-candidates-${{ matrix.platform }}", desktop)
        self.assertIn("RUNTIME_VARIANT=full", desktop)
        self.assertIn("RUNTIME_VARIANT=slim", desktop)
        self.assertIn('kandev-${{ matrix.platform }}-${RUNTIME_VARIANT}.tar.gz', desktop)
        self.assertIn("prepare-desktop-runtime.sh", desktop)
        macos_signing = step_block("Sign macOS desktop runtime binaries")
        self.assertIn('for binary in kandev agentctl; do', macos_signing)
        self.assertNotIn("agentctl-darwin", macos_signing)

        for job_name, platform in (
            ("docker-amd64", "linux-x64"),
            ("docker-arm64", "linux-arm64"),
        ):
            with self.subTest(job=job_name):
                docker = job_block(job_name)
                self.assertIn(f"name: runtime-candidates-{platform}", docker)
                self.assertIn(f"kandev-{platform}-full.tar.gz", docker)

        publisher = job_block("publish-release")
        self.assertIn("name: verified-release-assets", publisher)
        verify = step_block("Verify staged release assets")
        self.assertIn('"dist/release-assets/kandev-${platform}-full.tar.gz"', verify)
        self.assertIn("kandev-windows-x64-full.zip", verify)
        publish = step_block("Publish release")
        self.assertIn("kandev-linux-*.tar.gz", publish)
        self.assertIn("kandev-macos-*.tar.gz", publish)
        self.assertIn("kandev-windows-*.tar.gz", publish)

    def test_release_publishes_same_build_runtime_size_report(self) -> None:
        report = step_block("Record runtime asset sizes")
        self.assertIn("runtime-size-report.md", report)
        self.assertIn("write-runtime-size-report.sh", report)
        publish = step_block("Publish release")
        self.assertIn("runtime-size-report.md", publish)
        self.assertIn("kandev-windows-*-full.zip", publish)

    def test_release_process_documents_external_agent_assets(self) -> None:
        self.assertIn("kandev-external-skill.zip", RELEASE_PROCESS)
        self.assertIn("kandev-external-openapi.yaml", RELEASE_PROCESS)
        self.assertIn("references/openapi.yaml", RELEASE_PROCESS)

    def test_release_asset_integrity_gate_precedes_container_tag_promotion(self) -> None:
        gate = job_block("verify-release-assets")
        self.assertIn("pattern: runtime-candidates-*", gate)
        self.assertIn("name: canonical-remote-helpers", gate)
        self.assertIn("verify-existing-release", gate)
        self.assertIn("Verify staged release assets", gate)
        self.assertIn("Upload verified release assets", gate)
        for job_name in ("docker-manifest", "docker-universal-manifest", "publish-release"):
            with self.subTest(job=job_name):
                job = job_block(job_name)
                self.assertIn("verify-release-assets", job)
                self.assertIn("needs.verify-release-assets.result == 'success'", job)

    def test_runtime_size_report_rows_keep_literal_asset_names(self) -> None:
        report_step = step_block("Record runtime asset sizes")
        self.assertIn("write-runtime-size-report.sh", report_step)

        with tempfile.TemporaryDirectory() as temp_dir:
            assets_dir = Path(temp_dir) / "assets"
            assets_dir.mkdir()
            asset_names = []
            platforms = ("linux-x64", "linux-arm64", "macos-x64", "macos-arm64", "windows-x64")
            for platform in platforms:
                for variant in ("standard", "full"):
                    name = f"kandev-{platform}{'-full' if variant == 'full' else ''}.tar.gz"
                    (assets_dir / name).write_bytes(b"data")
                    asset_names.append(name)
            for variant in ("standard", "full"):
                name = f"kandev-windows-x64{'-full' if variant == 'full' else ''}.zip"
                (assets_dir / name).write_bytes(b"data")
                asset_names.append(name)
            for name in (
                "agentctl-linux-amd64.gz",
                "agentctl-linux-arm64.gz",
                "agentctl-darwin-amd64.gz",
                "agentctl-darwin-arm64.gz",
                "agentctl-windows-amd64.exe.gz",
            ):
                (assets_dir / name).write_bytes(b"data")
                asset_names.append(name)

            output = assets_dir / "runtime-size-report.md"
            result = subprocess.run(
                ["bash", str(RUNTIME_SIZE_REPORT_SCRIPT_PATH), str(assets_dir), str(output)],
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            contents = output.read_text()
            for name in asset_names:
                with self.subTest(asset=name):
                    self.assertIn(f"`{name}`", contents)

    def test_runtime_size_report_omits_windows_helper_for_pre_windows_tags(self) -> None:
        report_step = step_block("Record runtime asset sizes")
        self.assertIn("WINDOWS_HELPER: ${{ needs.prepare.outputs.windows_helper }}", report_step)

        with tempfile.TemporaryDirectory() as temp_dir:
            assets_dir = Path(temp_dir)
            for platform in ("linux-x64", "linux-arm64", "macos-x64", "macos-arm64", "windows-x64"):
                for suffix in ("", "-full"):
                    (assets_dir / f"kandev-{platform}{suffix}.tar.gz").write_bytes(b"data")
            for suffix in ("", "-full"):
                (assets_dir / f"kandev-windows-x64{suffix}.zip").write_bytes(b"data")
            for helper in CANONICAL_HELPERS[:-1]:
                (assets_dir / f"{helper}.gz").write_bytes(b"data")

            output = assets_dir / "runtime-size-report.md"
            command = ["bash", str(RUNTIME_SIZE_REPORT_SCRIPT_PATH), str(assets_dir), str(output)]
            legacy = subprocess.run(
                command,
                env={**os.environ, "WINDOWS_HELPER": "false"},
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertEqual(legacy.returncode, 0, legacy.stderr)
            contents = output.read_text()
            self.assertIn("`agentctl-darwin-arm64.gz`", contents)
            self.assertNotIn("agentctl-windows-amd64.exe.gz", contents)

            current = subprocess.run(
                command,
                env={**os.environ, "WINDOWS_HELPER": "true"},
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(current.returncode, 0)

    def test_homebrew_formula_requires_the_stable_remote_helper_manifest(self) -> None:
        formula = HOMEBREW_FORMULA_PATH.read_text()
        self.assertIn('require "json"', formula)
        self.assertIn('manifest_path = libexec/"remote-helpers.json"', formula)
        self.assertIn('manifest.fetch("variant")', formula)
        self.assertIn('manifest.fetch("version")', formula)
        updater = (REPO_ROOT / "scripts" / "release" / "update-homebrew-tap.sh").read_text()
        self.assertIn("homebrew-audit-allowlist.mjs", updater)
        self.assertIn("audit_exceptions/mismatched_binary_allowlist.json", updater)
        self.assertLess(
            updater.index("homebrew-audit-allowlist.mjs"),
            updater.index("git add Formula/kandev.rb"),
        )

    def test_existing_helper_asset_names_are_immutable_and_release_gate_checks_every_target(self) -> None:
        check = step_block("Verify staged release assets")
        self.assertIn("releases/tags/${TAG}", check)
        self.assertIn("remote-helper-assets.mjs verify-existing-release", check)
        verify = step_block("Verify staged release assets")
        for name in (
            "agentctl-linux-amd64.gz",
            "agentctl-linux-arm64.gz",
            "agentctl-darwin-amd64.gz",
            "agentctl-darwin-arm64.gz",
            "agentctl-windows-amd64.exe.gz",
        ):
            self.assertIn(name, verify)
        self.assertIn('sidecar="dist/release-assets/$asset.sha256"', verify)

    def test_publish_release_uses_integrity_gate_before_container_tag_promotion(self) -> None:
        gate = job_block("verify-release-assets")
        self.assertIn("remote-helper-assets.mjs verify-existing-release", gate)
        for promotion_job in ("docker-manifest", "docker-universal-manifest"):
            block = job_block(promotion_job)
            self.assertIn("needs.verify-release-assets.result == 'success'", block)
        publisher = job_block("publish-release")
        self.assertNotIn("remote-helper-assets.mjs verify-existing-release", publisher)
        self.assertNotIn("- name: Verify existing helper assets", publisher)
        self.assertIn("name: verified-release-assets", publisher)
        self.assertNotIn("pattern: runtime-candidates-*", publisher)
        self.assertNotIn("- name: Verify release assets", publisher)
        self.assert_required_artifact_upload_retries("verify-release-assets", "upload_verified_release_assets")

    def assert_required_artifact_upload_retries(
        self, job_name: str, step_prefix: str
    ) -> None:
        block = job_block(job_name)
        for attempt in (1, 2, 3):
            step_id = f"{step_prefix}_{attempt}"
            self.assertEqual(block.count(f"id: {step_id}"), 1)
            if attempt > 1:
                self.assertIn(
                    f"steps.{step_prefix}_{attempt - 1}.outcome == 'failure'",
                    block,
                )

        self.assertGreaterEqual(block.count("if-no-files-found: error"), 3)
        self.assertGreaterEqual(block.count("overwrite: true"), 2)
        self.assertIn("sleep 30", block)
        self.assertIn("sleep 60", block)
        self.assertIn("attempt 1/3 failed; retrying in 30 seconds.", block)
        self.assertIn("attempt 2/3 failed; retrying in 60 seconds.", block)
        normalized = " ".join(block.split())
        self.assertIn(
            f"if: >- steps.{step_prefix}_1.outcome == 'failure' && "
            f"steps.{step_prefix}_2.outcome == 'failure' && "
            f"steps.{step_prefix}_3.outcome == 'failure'",
            normalized,
        )

    def test_required_artifact_uploads_retry_and_desktop_matrix_isolated(self) -> None:
        self.assert_required_artifact_upload_retries("build-web", "upload_web_bundle")
        self.assert_required_artifact_upload_retries("build-web", "upload_browser_demo")
        self.assert_required_artifact_upload_retries(
            "build-bundles", "upload_runtime_bundle"
        )
        self.assert_required_artifact_upload_retries(
            "build-desktop", "upload_desktop_artifacts"
        )
        self.assert_required_artifact_upload_retries(
            "verify-release-assets", "upload_verified_release_assets"
        )

        desktop = job_block("build-desktop")
        self.assertIn("fail-fast: false", desktop)
        self.assertIn(
            "needs.build-desktop.result == 'success'", job_block("publish-release")
        )

    def test_stable_jobs_continue_past_skipped_nightly_branch_only_after_successful_needs(
        self,
    ) -> None:
        direct_dependencies = {
            "build-desktop": ("prepare", "build-bundles"),
            "docker-amd64": ("prepare", "build-bundles"),
            "docker-arm64": ("prepare", "build-bundles", "docker-amd64"),
            "docker-manifest": ("prepare", "docker-amd64", "docker-arm64"),
            "docker-universal-amd64": ("prepare", "docker-manifest"),
            "docker-universal-arm64": (
                "prepare",
                "docker-manifest",
                "docker-universal-amd64",
            ),
            "docker-universal-manifest": (
                "prepare",
                "docker-universal-amd64",
                "docker-universal-arm64",
            ),
            "publish-release": (
                "prepare",
                "build-remote-helpers",
                "build-bundles",
                "build-desktop",
                "docker-universal-manifest",
            ),
            "publish-npm": ("prepare", "publish-release"),
            "update-homebrew-tap": ("prepare", "publish-release"),
            "update-scoop-bucket": ("prepare", "publish-release"),
        }

        for name, dependencies in direct_dependencies.items():
            with self.subTest(job=name):
                condition = job_condition(name)
                self.assertIn("!cancelled()", condition)
                for dependency in dependencies:
                    self.assertIn(
                        f"needs.{dependency}.result == 'success'",
                        condition,
                    )

    def test_nightly_publish_uses_exact_sha_local_assets_and_release_serialization(self) -> None:
        stable = job_block("publish-npm")
        nightly = job_block("publish-npm-nightly")

        workflow_preamble = WORKFLOW.split("\njobs:", 1)[0]
        self.assertIn("group: release-npm-publication", workflow_preamble)
        self.assertIn("cancel-in-progress: false", workflow_preamble)
        self.assertIn("queue: max", workflow_preamble)

        for block in (stable, nightly):
            self.assertNotIn("\n    concurrency:", block)
            self.assertIn("id-token: write", block)

        self.assertIn("needs: [nightly-prepare, build-bundles]", nightly)
        self.assertIn("needs.build-bundles.result == 'success'", nightly)
        self.assertIn("needs.build-web.result == 'success'", job_block("build-bundles"))
        self.assertIn("ref: ${{ needs.nightly-prepare.outputs.ref }}", nightly)
        self.assertIn("fetch-depth: 0", nightly)
        self.assertIn("pattern: bundle-*", nightly)
        self.assertIn("merge-multiple: true", nightly)
        self.assertIn('NIGHTLY_VERSION: ${{ needs.nightly-prepare.outputs.version }}', nightly)
        self.assertIn('--version "${NIGHTLY_VERSION}"', nightly)
        self.assertIn('--assets-dir dist/nightly-assets', nightly)
        publish = step_block("Publish npm nightly packages")
        self.assertIn("bash scripts/release/nightly-release.sh publish", publish)
        self.assertIn('--stable-at-start "$NIGHTLY_BASELINE"', publish)
        self.assertIn('--nightly-at-start "$NIGHTLY_AT_START"', publish)
        self.assertIn('--tags-at-start "$NIGHTLY_TAGS_AT_START"', publish)
        self.assertIn(
            "NIGHTLY_TAGS_AT_START: ${{ needs.nightly-prepare.outputs.nightly_tags_at_start }}",
            nightly,
        )
        self.assertNotIn("npm-view-version.sh", publish)
        self.assertNotIn("publish-npm.sh", publish)

        self.assertIn('RELEASE_VERSION: ${{ needs.prepare.outputs.version }}', stable)
        self.assertIn('--version "${RELEASE_VERSION}"', stable)
        self.assertIn('--dist-tag latest', stable)
        self.assertIn('RELEASE_TAG: ${{ needs.prepare.outputs.tag }}', stable)
        self.assertIn('--release-tag "${RELEASE_TAG}"', stable)

        self.assertIn('elif [[ "$DIST_TAG" == "latest" && -z "$RELEASE_TAG" ]]', PUBLISH_NPM)
        self.assertIn(
            'elif [[ "$DIST_TAG" == "nightly" && -z "$SOURCE_ASSETS_DIR" ]]',
            PUBLISH_NPM,
        )
        self.assertIn('bash "$ROOT_DIR/scripts/release/npm-view-version.sh"', PUBLISH_NPM)
        self.assertIn('CLI_PACKAGE_BACKUP="$WORK_DIR/cli-package.json"', PUBLISH_NPM)
        self.assertIn('cp "$CLI_PACKAGE_BACKUP" "$CLI_PACKAGE_JSON"', PUBLISH_NPM)

    def test_scoop_publication_uses_current_control_revision_and_deploy_key(self) -> None:
        scoop = job_block("update-scoop-bucket")
        self.assertIn("needs: [prepare, publish-release]", scoop)
        self.assertIn("ref: ${{ github.workflow_sha }}", scoop)
        self.assertIn("GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}", scoop)
        self.assertIn(
            "SCOOP_BUCKET_DEPLOY_KEY: ${{ secrets.SCOOP_BUCKET_DEPLOY_KEY }}",
            scoop,
        )
        self.assertIn("bash scripts/release/update-scoop-bucket.sh", scoop)
        self.assertIn('RELEASE_VERSION: ${{ needs.prepare.outputs.version }}', scoop)
        self.assertIn('"${RELEASE_VERSION}"', scoop)
        self.assertIn('RELEASE_TAG: ${{ needs.prepare.outputs.tag }}', scoop)
        self.assertIn('"${RELEASE_TAG}"', scoop)
        self.assertIn("!inputs.dry_run", scoop)
        self.assertIn("!inputs.desktop_validation_only", scoop)
        self.assertNotIn("inputs.backfill_tag == ''", scoop)

        preflight = step_block("Require Scoop bucket deploy key")
        self.assertIn('if [ -z "$SCOOP_BUCKET_DEPLOY_KEY" ]', preflight)
        self.assertIn("SCOOP_BUCKET_DEPLOY_KEY is required", preflight)

        self.assertIn("SCOOP_BUCKET_DEPLOY_KEY", UPDATE_SCOOP_BUCKET)
        self.assertIn("git push origin HEAD:main", UPDATE_SCOOP_BUCKET)
        self.assertIn('CHECKSUM_NAME="${ARCHIVE_NAME}.sha256"', UPDATE_SCOOP_BUCKET)

    def test_publish_npm_rejects_version_dist_tag_mismatches(self) -> None:
        cases = (
            (
                "1.2.3-nightly.shaabcdef123456",
                "latest",
                "--version must be stable X.Y.Z for --dist-tag latest",
            ),
            (
                "1.2.3",
                "nightly",
                "--version must be X.Y.Z-nightly.sha<12-hex> for --dist-tag nightly",
            ),
        )
        for version, dist_tag, expected in cases:
            with self.subTest(dist_tag=dist_tag):
                result = subprocess.run(
                    [
                        "bash",
                        str(PUBLISH_NPM_PATH),
                        "--version",
                        version,
                        "--dist-tag",
                        dist_tag,
                    ],
                    cwd=REPO_ROOT,
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertNotEqual(result.returncode, 0)
                self.assertIn(expected, result.stderr)

    def test_normal_release_uses_release_environment_and_requires_main(self) -> None:
        prepare = job_block("prepare")
        self.assertIn(
            "environment: ${{ (!inputs.dry_run && !inputs.desktop_validation_only "
            "&& inputs.backfill_tag == '') && 'release' || 'release-validation' }}",
            prepare,
        )

        guard = step_block("Require main for normal release")
        self.assertIn(NORMAL_RELEASE_IF, guard)
        self.assertIn("CURRENT_REF: ${{ github.ref }}", guard)
        self.assertIn('if [ "$CURRENT_REF" != "refs/heads/main" ]', guard)

    def test_normal_release_uses_admin_token_only_for_exact_head_merge(self) -> None:
        create = step_block("Create release PR")
        merge = step_block("Merge release PR with administrator token")
        select = step_block("Select merged release commit")

        for step in (create, merge, select):
            self.assertIn(NORMAL_RELEASE_IF, step)

        self.assertIn("id: release_pr", create)
        self.assertIn("GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}", create)
        self.assertIn('MSG="release: publish $NEXT"', create)
        self.assertIn('HEAD_SHA="$(git rev-parse HEAD)"', create)
        self.assertIn('echo "url=$PR_URL" >> "$GITHUB_OUTPUT"', create)
        self.assertIn('echo "head=$HEAD_SHA" >> "$GITHUB_OUTPUT"', create)
        self.assertNotIn("RELEASE_PR_BYPASS_TOKEN", create)

        self.assertIn(
            "MERGE_TOKEN: ${{ secrets.RELEASE_PR_BYPASS_TOKEN }}",
            merge,
        )
        self.assertIn("READ_TOKEN: ${{ secrets.GITHUB_TOKEN }}", merge)
        self.assertIn("PR_URL: ${{ steps.release_pr.outputs.url }}", merge)
        self.assertIn("EXPECTED_HEAD: ${{ steps.release_pr.outputs.head }}", merge)
        self.assertIn('if [ -z "$MERGE_TOKEN" ]', merge)
        self.assertIn("RELEASE_PR_BYPASS_TOKEN is required", merge)
        merge_script = step_run_script(merge)
        self.assertIn('GH_TOKEN="$MERGE_TOKEN_VALUE" gh pr merge "$PR_URL"', merge_script)
        self.assertIn("--admin", merge_script)
        self.assertIn("--squash", merge_script)
        self.assertIn('--match-head-commit "$EXPECTED_HEAD"', merge_script)
        self.assertIn('GH_TOKEN="$READ_TOKEN_VALUE" gh pr view "$PR_URL"', merge_script)
        self.assertIn("unset MERGE_TOKEN READ_TOKEN", merge_script)
        self.assertNotIn("--delete-branch", merge_script)
        self.assertNotIn("--auto", merge_script)

        self.assertIn("GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}", select)
        self.assertNotIn("RELEASE_PR_BYPASS_TOKEN", select)
        self.assertIn("--json state,mergedAt,mergeCommit,headRefOid", select)
        self.assertIn('if [ "$PR_STATE" != "MERGED" ]', select)
        self.assertIn('if [ "$PR_HEAD" != "$EXPECTED_HEAD" ]', select)
        self.assertIn('[[ "$MERGE_COMMIT" =~ ^[0-9a-f]{40}$ ]]', select)
        self.assertIn('git merge-base --is-ancestor "$MERGE_COMMIT" origin/main', select)
        self.assertIn('git checkout --detach "$MERGE_COMMIT"', select)

    def test_normal_release_retries_after_transient_merge_error(self) -> None:
        result, calls, sleeps = run_release_merge_step(
            merge_responses=[
                (
                    1,
                    "",
                    "failed to merge pull request: HTTP 504: Gateway Timeout "
                    "(https://api.github.com/graphql)\n",
                ),
                (0, "", "Squashed and merged pull request fixture/repo#1\n"),
            ],
            view_responses=[
                (
                    0,
                    json.dumps(
                        {
                            "state": "OPEN",
                            "headRefOid": "a" * 40,
                            "baseRefName": "main",
                        }
                    ),
                    "",
                )
            ],
        )

        self.assertEqual(result.returncode, 0, result.stderr)
        merges = [call for call in calls if call["args"][:2] == ["pr", "merge"]]
        views = [call for call in calls if call["args"][:2] == ["pr", "view"]]
        self.assertEqual(2, len(merges))
        self.assertEqual(1, len(views))
        self.assertEqual(
            ["merge-token", "merge-token"], [call["gh_token"] for call in merges]
        )
        self.assertEqual(["read-token"], [call["gh_token"] for call in views])
        self.assertEqual([None, None], [call["merge_token"] for call in merges])
        self.assertEqual([None], [call["merge_token"] for call in views])
        self.assertEqual([["GH_TOKEN"], ["GH_TOKEN"]], [call["admin_vars"] for call in merges])
        self.assertEqual([[]], [call["admin_vars"] for call in views])
        self.assertEqual(["15"], sleeps)
        for merge in merges:
            args = merge["args"]
            self.assertIn("--admin", args)
            self.assertIn("--squash", args)
            self.assertEqual("a" * 40, args[args.index("--match-head-commit") + 1])
            self.assertEqual("release: publish 1.2.3", args[args.index("--subject") + 1])
        self.assertIn("HTTP 504", result.stderr)

    def test_normal_release_recognizes_non_200_gateway_timeout_diagnostic(self) -> None:
        observed = (
            "non-200 OK status code: 504 Gateway Timeout "
            'body: "upstream request timeout"',
            "failed to merge pull request: non-200 OK status code: 504 "
            'Gateway Timeout body: "upstream request timeout"',
        )
        for diagnostic in observed:
            with self.subTest(diagnostic=diagnostic):
                result, calls, sleeps = run_release_merge_step(
                    merge_responses=[
                        (1, "", diagnostic + "\n"),
                        (0, "", "Squashed and merged pull request fixture/repo#1\n"),
                    ],
                    view_responses=[
                        (
                            0,
                            json.dumps(
                                {
                                    "state": "OPEN",
                                    "headRefOid": "a" * 40,
                                    "baseRefName": "main",
                                }
                            ),
                            "",
                        )
                    ],
                )

                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(
                    [["pr", "merge"], ["pr", "view"], ["pr", "merge"]],
                    [call["args"][:2] for call in calls],
                )
                self.assertEqual(["15"], sleeps)
                self.assertIn("GitHub returned HTTP 504", result.stderr)

    def test_normal_release_ignores_gateway_text_from_non_transient_error_body(self) -> None:
        result, calls, sleeps = run_release_merge_step(
            merge_responses=[
                (
                    1,
                    "",
                    "failed to merge pull request: HTTP 403: Forbidden body: "
                    '"HTTP 504: Gateway Timeout; non-200 OK status code: 504"\n',
                )
            ],
            view_responses=[],
        )

        self.assertNotEqual(result.returncode, 0)
        self.assertIn("non-transient error", result.stderr)
        self.assertEqual([], sleeps)
        self.assertEqual(
            0, len([call for call in calls if call["args"][:2] == ["pr", "view"]])
        )

    def test_normal_release_accepts_merge_after_transient_error(self) -> None:
        result, calls, sleeps = run_release_merge_step(
            merge_responses=[(1, "", "HTTP 503: Service Unavailable\n")],
            view_responses=[
                (
                    0,
                    json.dumps(
                        {
                            "state": "MERGED",
                            "headRefOid": "a" * 40,
                            "baseRefName": "main",
                        }
                    ),
                    "",
                )
            ],
        )

        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(
            1, len([call for call in calls if call["args"][:2] == ["pr", "merge"]])
        )
        self.assertEqual(
            1, len([call for call in calls if call["args"][:2] == ["pr", "view"]])
        )
        self.assertEqual(["15"], sleeps)
        self.assertIn("GitHub reports that release pull request", result.stdout)

    def test_normal_release_stops_before_tag_on_unrecoverable_merge_state(self) -> None:
        expected_head = "a" * 40
        open_pr = json.dumps(
            {"state": "OPEN", "headRefOid": expected_head, "baseRefName": "main"}
        )
        transient = (1, "", "HTTP 504: Gateway Timeout\n")
        cases = (
            (
                "permanent error",
                [(1, "", "HTTP 403: Resource not accessible by personal access token\n")],
                [],
                "non-transient error",
                1,
                [],
            ),
            (
                "changed head",
                [transient],
                [
                    (
                        0,
                        json.dumps(
                            {
                                "state": "OPEN",
                                "headRefOid": "b" * 40,
                                "baseRefName": "main",
                            }
                        ),
                        "",
                    )
                ],
                "head changed",
                1,
                ["15"],
            ),
            (
                "changed target",
                [transient],
                [
                    (
                        0,
                        json.dumps(
                            {
                                "state": "OPEN",
                                "headRefOid": expected_head,
                                "baseRefName": "release/next",
                            }
                        ),
                        "",
                    )
                ],
                "instead of main",
                1,
                ["15"],
            ),
            (
                "closed pull request",
                [transient],
                [
                    (
                        0,
                        json.dumps(
                            {
                                "state": "CLOSED",
                                "headRefOid": expected_head,
                                "baseRefName": "main",
                            }
                        ),
                        "",
                    )
                ],
                "is in state CLOSED",
                1,
                ["15"],
            ),
            (
                "unreadable state",
                [transient],
                [(1, "", "HTTP 502: Bad Gateway\n")],
                "Could not read the state",
                1,
                ["15"],
            ),
            (
                "unreadable response body",
                [transient],
                [(0, "not-json", "")],
                "Could not read the state",
                1,
                ["15"],
            ),
            (
                "retry exhaustion",
                [transient, transient, transient],
                [(0, open_pr, "")],
                "remained open after 3 merge attempts",
                3,
                ["15", "30", "30"],
            ),
        )

        for name, merges, views, diagnostic, merge_count, expected_sleeps in cases:
            with self.subTest(case=name):
                result, calls, sleeps = run_release_merge_step(merges, views)
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertIn("https://github.com/fixture/repo/pull/1", result.stderr)
                self.assertIn(diagnostic, result.stderr)
                self.assertEqual(
                    merge_count,
                    len([call for call in calls if call["args"][:2] == ["pr", "merge"]]),
                )
                self.assertEqual(expected_sleeps, sleeps)

    def test_release_source_guard_stops_before_a_merge_attempt(self):
        result, calls, sleeps = run_release_merge_step(
            merge_responses=[(0, "", "")], view_responses=[], main_sha="c" * 40
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Release source changed", result.stderr)
        self.assertEqual(calls, [])
        self.assertEqual(sleeps, [])

    def test_composed_release_checks_source_before_tagging(self):
        prepare = job_block("prepare")
        select = step_block("Select merged release commit")
        self.assertIn('git rev-parse "$MERGE_COMMIT^1"', select)
        self.assertIn('"$SOURCE_SHA"', select)
        self.assertIn("recover_release_pr", select)
        self.assertLess(prepare.index("Select merged release commit"), prepare.index("Create and push signed release tag"))
        for step in ("Bump version + generate CHANGELOG (in working tree)", "Dry-run summary"):
            self.assertIn('pr-changelog.mjs compose "$TAG" "$PREVIOUS_TAG" "$SOURCE_SHA"', step_block(step))

    def test_normal_release_preflights_and_revalidates_signing_key_around_merge(
        self,
    ) -> None:
        prepare = job_block("prepare")
        bump = step_block("Bump version + generate CHANGELOG (in working tree)")
        create_pr = step_block("Create release PR")
        merge = step_block("Merge release PR with administrator token")
        select = step_block("Select merged release commit")
        preflight_public_key = step_block("Validate committed release signing public key")
        preflight = step_block("Preflight release tag signing fingerprint")
        merged_public_key = step_block("Validate merged release signing public key")
        signing = step_block("Import release tag signing key")
        self.assertIn(NORMAL_RELEASE_IF, preflight_public_key)
        self.assertIn(
            "gpg --batch --with-colons --show-keys .github/release-signing-key.asc",
            preflight_public_key,
        )
        self.assertIn("SECRET_KEY_RECORDS", preflight_public_key)
        self.assertIn("PUBLIC_KEY_RECORDS", preflight_public_key)
        self.assertIn("PRIMARY_FINGERPRINT_COUNT", preflight_public_key)
        self.assertIn('if [ "$SECRET_KEY_RECORDS" -ne 0 ]', preflight_public_key)
        self.assertIn('if [ "$PUBLIC_KEY_RECORDS" -eq 0 ]', preflight_public_key)
        self.assertIn('if [ "$PUBLIC_KEY_RECORDS" -ne 1 ]', preflight_public_key)
        self.assertIn('[[ "$PUBLIC_FINGERPRINT" =~ ^[A-F0-9]{40}$ ]]', preflight_public_key)
        self.assertIn("PUBLIC_FINGERPRINT", preflight_public_key)
        self.assertIn(
            'echo "fingerprint=$PUBLIC_FINGERPRINT" >> "$GITHUB_OUTPUT"',
            preflight_public_key,
        )

        self.assertIn(NORMAL_RELEASE_IF, preflight)
        self.assertIn("EXPECTED_FINGERPRINT: ${{ vars.RELEASE_GPG_FINGERPRINT }}", preflight)
        self.assertIn(
            "COMMITTED_PUBLIC_FINGERPRINT: ${{ steps.committed_release_gpg.outputs.fingerprint }}",
            preflight,
        )
        self.assertIn('if [ -z "$EXPECTED_FINGERPRINT" ]', preflight)
        self.assertIn('if [ -z "$COMMITTED_PUBLIC_FINGERPRINT" ]', preflight)
        self.assertIn(
            'if [ "$COMMITTED_PUBLIC_FINGERPRINT" != "$EXPECTED_FINGERPRINT" ]',
            preflight,
        )

        self.assertIn(NORMAL_RELEASE_IF, merged_public_key)
        self.assertIn("id: merged_release_gpg", merged_public_key)
        self.assertIn(
            "gpg --batch --with-colons --show-keys .github/release-signing-key.asc",
            merged_public_key,
        )
        self.assertIn('echo "fingerprint=$PUBLIC_FINGERPRINT" >> "$GITHUB_OUTPUT"', merged_public_key)

        self.assertIn(NORMAL_RELEASE_IF, signing)
        self.assertIn("id: import_release_gpg", signing)
        self.assertIn(
            "uses: crazy-max/ghaction-import-gpg@2dc316deee8e90f13e1a351ab510b4d5bc0c82cd # v7.0.0",
            signing,
        )
        self.assertIn("gpg_private_key: ${{ secrets.RELEASE_GPG_PRIVATE_KEY }}", signing)
        self.assertIn("passphrase: ${{ secrets.RELEASE_GPG_PASSPHRASE }}", signing)
        self.assertIn("git_user_signingkey: true", signing)
        self.assertIn("git_tag_gpgsign: true", signing)

        validate = step_block("Validate release tag signing identity")
        self.assertIn(NORMAL_RELEASE_IF, validate)
        self.assertIn("EXPECTED_FINGERPRINT: ${{ vars.RELEASE_GPG_FINGERPRINT }}", validate)
        self.assertIn(
            "MERGED_PUBLIC_FINGERPRINT: ${{ steps.merged_release_gpg.outputs.fingerprint }}",
            validate,
        )
        self.assertIn(
            "IMPORTED_FINGERPRINT: ${{ steps.import_release_gpg.outputs.fingerprint }}",
            validate,
        )
        self.assertIn('if [ -z "$EXPECTED_FINGERPRINT" ]', validate)
        self.assertIn('if [ "$MERGED_PUBLIC_FINGERPRINT" != "$EXPECTED_FINGERPRINT" ]', validate)
        self.assertIn('if [ "$IMPORTED_FINGERPRINT" != "$MERGED_PUBLIC_FINGERPRINT" ]', validate)
        self.assertIn('if [ "$IMPORTED_FINGERPRINT" != "$EXPECTED_FINGERPRINT" ]', validate)
        self.assertIn("TAGGER_NAME: ${{ steps.import_release_gpg.outputs.name }}", validate)
        self.assertIn("TAGGER_EMAIL: ${{ steps.import_release_gpg.outputs.email }}", validate)
        self.assertIn('git config user.name "$TAGGER_NAME"', validate)
        self.assertIn('git config user.email "$TAGGER_EMAIL"', validate)
        self.assertIn('git config user.signingkey "$IMPORTED_FINGERPRINT"', validate)

        tag = step_block("Create and push signed release tag")
        self.assertIn(NORMAL_RELEASE_IF, tag)
        self.assertIn('git tag -s "$TAG" -m "release: $NEXT"', tag)
        self.assertIn('git tag -v "$TAG"', tag)
        self.assertLess(tag.index('git tag -s "$TAG"'), tag.index('git tag -v "$TAG"'))
        self.assertLess(tag.index('git tag -v "$TAG"'), tag.index('push origin "$TAG"'))
        self.assertNotIn('git tag -a "$TAG"', tag)

        self.assertLess(prepare.index(preflight_public_key), prepare.index(preflight))
        self.assertLess(prepare.index(preflight), prepare.index(bump))
        self.assertLess(prepare.index(bump), prepare.index(create_pr))
        self.assertLess(prepare.index(create_pr), prepare.index(merge))
        self.assertLess(prepare.index(merge), prepare.index(select))
        self.assertLess(prepare.index(select), prepare.index(merged_public_key))
        self.assertLess(prepare.index(merged_public_key), prepare.index(signing))
        self.assertLess(prepare.index(merge), prepare.index(signing))
        self.assertLess(prepare.index(signing), prepare.index(validate))
        self.assertLess(prepare.index(validate), prepare.index(tag))

    def test_committed_release_key_is_one_public_primary_key_without_secret_material(self) -> None:
        result = subprocess.run(
            ["gpg", "--batch", "--with-colons", "--show-keys", str(PUBLIC_KEY_PATH)],
            check=True,
            capture_output=True,
            text=True,
        )
        records = [line.split(":") for line in result.stdout.splitlines() if line]
        primary_keys = [record for record in records if record[0] == "pub"]
        secret_keys = [record for record in records if record[0] in {"sec", "ssb"}]
        primary_fingerprints = [
            records[index + 1][9]
            for index, record in enumerate(records[:-1])
            if record[0] == "pub" and records[index + 1][0] == "fpr"
        ]

        self.assertEqual([], secret_keys)
        self.assertEqual(1, len(primary_keys))
        self.assertEqual(1, len(primary_fingerprints))
        self.assertRegex(primary_fingerprints[0], r"^[A-F0-9]{40}$")

    def test_release_documentation_declares_the_committed_public_key_fingerprint(self) -> None:
        result = subprocess.run(
            ["gpg", "--batch", "--with-colons", "--show-keys", str(PUBLIC_KEY_PATH)],
            check=True,
            capture_output=True,
            text=True,
        )
        records = [line.split(":") for line in result.stdout.splitlines() if line]
        primary_fingerprints = [
            records[index + 1][9]
            for index, record in enumerate(records[:-1])
            if record[0] == "pub" and records[index + 1][0] == "fpr"
        ]
        documented_fingerprint = re.search(
            r"The current key is committed at `\.github/release-signing-key\.asc`; "
            r"its full fingerprint is `([A-F0-9]{40})`\.",
            RELEASE_PROCESS,
        )

        self.assertIsNotNone(documented_fingerprint)
        self.assertEqual(primary_fingerprints[0], documented_fingerprint.group(1))

    def test_release_documentation_declares_the_pr_bypass_token_contract(self) -> None:
        for requirement in (
            "RELEASE_PR_BYPASS_TOKEN",
            "fine-grained personal access token",
            "Contents: Read and write",
            "organization administrator",
            "Only select repositories",
            "expiration date",
        ):
            self.assertIn(requirement, RELEASE_PROCESS)

    def test_release_contract_ci_runs_when_key_or_release_documentation_changes(self) -> None:
        """This contract must run on every change, not a listed subset.

        `lint-action-pinning.yml` used to name each subject of this file --
        the signing key, the release docs, every `scripts/release/` helper --
        in a hand-maintained `paths:` list, so that changing one brought the
        job up. That list is gone: the workflow now triggers on every push and
        every pull request, which covers every subject here and every one added
        later without anybody remembering to extend a list.

        The change was forced by the merge queue. A workflow skipped by a
        `paths:` filter reports no conclusion at all, and a required check that
        never reports blocks a pull request from entering the queue.
        """
        for trigger in ("push", "pull_request", "merge_group"):
            trigger_block = re.search(
                rf"  {trigger}:\n.*?(?=\n  [a-z_]+:|\nconcurrency:)",
                LINT_WORKFLOW,
                re.DOTALL,
            )
            self.assertIsNotNone(trigger_block)
            self.assertNotIn(
                "    paths:",
                trigger_block.group(0),
                f"lint-action-pinning.yml's {trigger} trigger must stay "
                "unfiltered. A `paths:` list there both un-guards every "
                "subject it omits and makes the check unreportable in a merge "
                "queue.",
            )

        setup_node = (
            "uses: actions/setup-node@48b55a011bda9f5d6aeb4c2d9c7362e8dae4041e # v6"
        )
        self.assertIn(setup_node, LINT_WORKFLOW)
        self.assertIn('node-version: "24"', LINT_WORKFLOW)
        self.assertIn(
            "run: bash scripts/release/runtime-bundle.test.sh",
            LINT_WORKFLOW,
        )
        self.assertLess(
            LINT_WORKFLOW.index(setup_node),
            LINT_WORKFLOW.index("- name: Test runtime bundle contract"),
        )
        self.assertLess(
            LINT_WORKFLOW.index(setup_node),
            LINT_WORKFLOW.index("- name: Test npm release helpers"),
        )
        self.assertIn(
            "node --test scripts/release/nightly-version.test.mjs "
            "scripts/release/nightly-release.test.mjs "
            "scripts/release/npm-view-version.test.mjs "
            "scripts/release/publish-npm.test.mjs "
            "scripts/release/update-scoop-bucket.test.mjs",
            LINT_WORKFLOW,
        )

    def test_tag_push_recovery_recreates_tag_at_logged_merge_commit(self) -> None:
        tag = step_block("Create and push signed release tag")
        self.assertIn('MERGE_COMMIT="$(git rev-parse HEAD)"', tag)
        self.assertIn('echo "Release merge commit: $MERGE_COMMIT"', tag)
        self.assertIn('git checkout --detach $MERGE_COMMIT', tag)
        self.assertIn("git tag -s $TAG -m 'release: $NEXT'", tag)
        self.assertIn('git tag -v $TAG', tag)
        self.assertIn("matches RELEASE_GPG_FINGERPRINT", tag)
        self.assertIn('git push origin $TAG', tag)
        self.assertNotIn('Recover manually: git push origin $TAG', tag)

    def test_npm_publish_preserves_oidc_provenance_for_all_packages(self) -> None:
        publish_job = job_block("publish-npm")
        self.assertIn("id-token: write", publish_job)
        self.assertEqual(PUBLISH_NPM.count("npm publish --access public --provenance"), 2)

        for package in (
            "@kdlbs/runtime-linux-x64",
            "@kdlbs/runtime-linux-arm64",
            "@kdlbs/runtime-darwin-x64",
            "@kdlbs/runtime-darwin-arm64",
            "@kdlbs/runtime-win32-x64",
        ):
            self.assertIn(f'"{package}"', NPM_PACKAGES)

    def test_backfill_tag_input_uses_existing_tag_without_recreating_it(self) -> None:
        self.assertIn("backfill_tag:", WORKFLOW)
        self.assertIn("BACKFILL_TAG: ${{ inputs.backfill_tag }}", WORKFLOW)
        self.assertIn("Backfill existing release tag:", step_block("Compute next version"))
        self.assertIn("backfill_tag is set; the 'bump' input", WORKFLOW)
        self.assertIn("backfill_tag cannot be used: no existing release tags found.", WORKFLOW)
        self.assertIn("must be the latest release tag", WORKFLOW)
        self.assertIn("(expected ${next})", WORKFLOW)
        self.assertIn('BACKFILL_REF="refs/tags/$BACKFILL_TAG"', WORKFLOW)
        self.assertIn('echo "ref=$BACKFILL_REF" >> "$GITHUB_OUTPUT"', WORKFLOW)
        self.assertIn('echo "ref=refs/tags/$TAG" >> "$GITHUB_OUTPUT"', WORKFLOW)
        self.assertNotIn("ref: ${{ needs.prepare.outputs.tag }}", WORKFLOW)

        for path in (
            "apps/cli/package.json",
            "apps/desktop/package.json",
            "apps/desktop/src-tauri/tauri.conf.json",
            "apps/desktop/src-tauri/Cargo.toml",
            "apps/desktop/src-tauri/Cargo.lock",
        ):
            self.assertIn(path, WORKFLOW)

        for name in (
            "Bump version + generate CHANGELOG (in working tree)",
            "Create release PR",
            "Merge release PR with administrator token",
            "Select merged release commit",
            "Import release tag signing key",
            "Validate release tag signing identity",
            "Create and push signed release tag",
        ):
            self.assertIn("inputs.backfill_tag == ''", step_block(name))

    def test_backfill_tag_still_runs_build_and_publish_jobs(self) -> None:
        for name in (
            "build-web",
            "build-bundles",
            "build-desktop",
            "docker-amd64",
            "docker-arm64",
            "docker-manifest",
            "docker-universal-amd64",
            "docker-universal-arm64",
            "docker-universal-manifest",
            "publish-release",
            "publish-npm",
            "update-homebrew-tap",
            "update-scoop-bucket",
        ):
            block = job_block(name)
            self.assertRegex(
                job_condition(name),
                r"github\.event_name == 'workflow_dispatch'.*!inputs\.dry_run",
            )
            self.assertNotIn("inputs.backfill_tag == ''", block)

    def test_signpath_readiness_guard_runs_in_ci_and_locally(self) -> None:
        # The Makefile target is the local entry point; CI runs the release
        # helper tests from lint-action-pinning.yml. A guard that only the
        # Makefile knows about is a guard nothing enforces on a pull request.
        self.assertIn(
            "run: bash scripts/release/signpath-signing-ready.test.sh",
            LINT_WORKFLOW,
        )
        makefile = (REPO_ROOT / "Makefile").read_text()
        self.assertIn("bash scripts/release/signpath-signing-ready.test.sh", makefile)

    def test_windows_bundle_signing_gates_on_complete_signpath_inputs(self) -> None:
        detect = step_block("Detect SignPath signing inputs")

        self.assertIn("if: matrix.goos == 'windows'", detect)
        self.assertIn("bash scripts/release/signpath-signing-ready.sh", detect)
        for binding in (
            "SIGNPATH_API_TOKEN: ${{ secrets.SIGNPATH_API_TOKEN }}",
            "SIGNPATH_ORGANIZATION_ID: ${{ vars.SIGNPATH_ORGANIZATION_ID }}",
            "SIGNPATH_PROJECT_SLUG: ${{ vars.SIGNPATH_PROJECT_SLUG }}",
            "SIGNPATH_SIGNING_POLICY_SLUG: ${{ vars.SIGNPATH_SIGNING_POLICY_SLUG }}",
        ):
            self.assertIn(binding, detect)

        self.assertIn('SIGNPATH_SIGNING_ENABLED=true" >> "$GITHUB_ENV"', detect)
        self.assertIn('SIGNPATH_SIGNING_ENABLED=false" >> "$GITHUB_ENV"', detect)
        # An unconfigured repository publishes an unsigned bundle rather than
        # failing the release, matching how the desktop job treats its own
        # certificate today.
        self.assertIn("::notice::", detect)
        self.assertNotIn("::error::", detect)

    def test_test_signing_policy_is_confined_to_validation_runs(self) -> None:
        detect = step_block("Detect SignPath signing inputs")

        # The guard decides by purpose: stable and nightly publish the bundle,
        # desktop_validation_only publishes nothing. A test-signing policy is
        # only acceptable in the second case, and its refusal has to stand out
        # from an incomplete configuration, hence a warning rather than a notice.
        self.assertIn(
            "${{ needs.nightly-prepare.result == 'success' && 'nightly' || inputs.desktop_validation_only && 'validate' || 'publish' }}",
            detect,
        )
        self.assertIn('bash scripts/release/signpath-signing-ready.sh "$purpose"', detect)
        self.assertIn("::warning::", detect)
        self.assertIn("::notice::", detect)
        self.assertNotIn("::error::", detect)
        self.assertIn('SIGNPATH_SIGNING_ENABLED=false" >> "$GITHUB_ENV"', detect)

    def test_signing_is_best_effort_and_never_fails_the_release(self) -> None:
        bundles = job_block("build-bundles")
        upload = step_block("Upload unsigned Windows binaries")
        sign = step_block("Sign Windows runtime binaries")
        report = step_block("Report incomplete signing")

        def lines(block: str) -> list[str]:
            return [line.strip() for line in block.splitlines()]

        # The Foundation approves every release signing request by hand, so a
        # request can outlive any timeout. Neither the upload nor the signing
        # step may fail the job: the tag is already pushed by then, and an
        # unsigned bundle is the documented fallback, not a broken release.
        self.assertIn("continue-on-error: true", lines(upload))
        self.assertIn("continue-on-error: true", lines(sign))
        self.assertIn("id: signpath", lines(sign))
        self.assertIn("wait-for-completion-timeout-in-seconds: 3600", lines(sign))
        self.assertIn("steps.unsigned-windows-binaries.outcome == 'success'", sign)

        self.assertIn("steps.signpath.outcome != 'success'", report)
        self.assertIn("env.SIGNPATH_SIGNING_ENABLED == 'true'", report)
        self.assertIn("::warning::", report)
        self.assertNotIn("::error::", report)

        signed = "- name: Sign Windows runtime binaries"
        reported = "- name: Report incomplete signing"
        package = "- name: Package bundle"
        self.assertLess(bundles.index(signed), bundles.index(reported))
        self.assertLess(bundles.index(reported), bundles.index(package))

    def test_windows_bundle_is_signed_before_it_is_packaged(self) -> None:
        bundles = job_block("build-bundles")
        build = "- name: Build backend binaries"
        upload = "- name: Upload unsigned Windows binaries"
        sign = "- name: Sign Windows runtime binaries"
        package = "- name: Package bundle"

        for step in (build, upload, sign, package):
            self.assertIn(step, bundles)

        # Signing has to land between the build and the archive. `Package
        # bundle` copies apps/backend/bin into dist/ and immediately tars and
        # zips it, so a signature applied after that step never reaches the
        # tarball Homebrew and Scoop serve or the zip winget would.
        self.assertLess(bundles.index(build), bundles.index(upload))
        self.assertLess(bundles.index(upload), bundles.index(sign))
        self.assertLess(bundles.index(sign), bundles.index(package))

    def test_windows_signing_submits_the_binaries_the_bundle_ships(self) -> None:
        upload = step_block("Upload unsigned Windows binaries")
        sign = step_block("Sign Windows runtime binaries")
        package = step_block("Package bundle")
        gate = "if: matrix.goos == 'windows' && env.SIGNPATH_SIGNING_ENABLED == 'true'"

        self.assertIn(gate, upload)
        self.assertIn(gate, sign)

        # The bundle's only two PE files. The remaining agentctl helpers are
        # built for linux and darwin and carry no Authenticode signature.
        self.assertIn("id: unsigned-windows-binaries", upload)
        self.assertIn("apps/backend/bin/kandev.exe", upload)
        self.assertIn("apps/backend/bin/agentctl.exe", upload)

        self.assertIn("uses: signpath/github-action-submit-signing-request@", sign)
        self.assertIn(
            "github-artifact-id: "
            "${{ steps.unsigned-windows-binaries.outputs.artifact-id }}",
            sign,
        )
        self.assertIn("wait-for-completion: true", sign)
        # Extraction is isolated until the entire signed pair is ready.
        self.assertIn(
            "output-artifact-directory: ${{ runner.temp }}/signpath-signed",
            [line.strip() for line in sign.splitlines()],
        )
        self.assertIn("cp apps/backend/bin/kandev${EXT} dist/kandev/bin/", package)
        self.assertIn("cp apps/backend/bin/agentctl${EXT} dist/kandev/bin/", package)

    def test_signed_output_is_isolated_from_the_unsigned_build(self) -> None:
        sign = step_block("Sign Windows runtime binaries")
        self.assertIn(
            "output-artifact-directory: ${{ runner.temp }}/signpath-signed",
            sign,
        )
        self.assertNotIn("output-artifact-directory: apps/backend/bin", sign)

    def test_signed_binary_adoption_preserves_fallback_until_both_files_are_ready(self) -> None:
        block = step_block("Restore execute bits on signed binaries")
        run = block.split("        run: ", 1)[1]
        script = (
            "\n".join(line[10:] for line in run.splitlines()[1:])
            if run.startswith("|") else run.strip()
        )
        for missing in ("kandev.exe", "agentctl.exe", "empty", None):
            with self.subTest(missing=missing), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                binaries = root / "apps/backend/bin"
                binaries.mkdir(parents=True)
                staged = root / "signpath-signed"
                staged.mkdir()
                for name in ("kandev.exe", "agentctl.exe"):
                    (binaries / name).write_bytes(b"unsigned-" + name.encode())
                    (binaries / name).chmod(0o755)
                    if missing != name:
                        (staged / name).write_bytes(
                            b"" if missing == "empty" else b"signed-" + name.encode()
                        )
                        (staged / name).chmod(0o644)
                result = subprocess.run(
                    ["bash", "-euo", "pipefail", "-c", script],
                    cwd=root,
                    env={**os.environ, "RUNNER_TEMP": str(root)},
                    capture_output=True, text=True, check=False,
                )
                self.assertEqual(0, result.returncode, result.stderr)
                for name in ("kandev.exe", "agentctl.exe"):
                    expected = b"signed-" if missing is None else b"unsigned-"
                    self.assertEqual(expected + name.encode(), (binaries / name).read_bytes())
                    self.assertEqual(0o755, stat.S_IMODE((binaries / name).stat().st_mode))
                if missing is not None:
                    self.assertIn("::warning::", result.stdout)

    def test_windows_archives_keep_the_layout_package_managers_resolve(self) -> None:
        package = step_block("Package bundle")

        # Scoop's manifest declares `extract_dir: "kandev"` and a winget
        # manifest would declare `RelativeFilePath: kandev\bin\kandev.exe`.
        # Both read a path out of the archive rather than searching it, so the
        # `kandev/` root and the `bin/` subdirectory are a published contract,
        # not an implementation detail of this step.
        # Whole lines, not substrings: archiving `kandev/bin` instead of
        # `kandev` still contains the shorter command and would slip past a
        # substring check while breaking every consumer.
        commands = [line.strip() for line in package.splitlines()]

        self.assertIn("mkdir -p dist/kandev/bin", commands)
        self.assertIn("cp apps/backend/bin/kandev${EXT} dist/kandev/bin/", commands)
        for archive in (
            'tar -czf "$GITHUB_WORKSPACE/dist/kandev-${{ matrix.platform }}.tar.gz" -C "$GITHUB_WORKSPACE/dist" kandev',
            '(cd dist && zip -qr "kandev-${{ matrix.platform }}.zip" kandev)',
        ):
            self.assertIn(archive, commands)

        # The zip is additional, not a replacement: Homebrew and the npm
        # runtime packages still read the tarball.
        self.assertIn("if [ \"${{ matrix.goos }}\" = \"windows\" ]; then", package)

    def test_signed_windows_binaries_regain_execute_bits_before_packaging(self) -> None:
        bundles = job_block("build-bundles")
        sign = "- name: Sign Windows runtime binaries"
        restore = "- name: Restore execute bits on signed binaries"
        package = "- name: Package bundle"

        # upload-artifact stores files without their mode bits, so the signed
        # binaries come back 0644. package-bundle.sh rejects a launcher that is
        # not executable, which would fail the first signed release inside the
        # packaging step. The restore has to sit between signing and packaging.
        for step in (sign, restore, package):
            self.assertIn(step, bundles)
        self.assertLess(bundles.index(sign), bundles.index(restore))
        self.assertLess(bundles.index(restore), bundles.index(package))

        step = step_block("Restore execute bits on signed binaries")
        self.assertIn(
            "if: matrix.goos == 'windows' && steps.signpath.outcome == 'success'",
            step,
        )
        self.assertIn(
            'install -m 0755 "$signed_dir/kandev.exe" apps/backend/bin/kandev.exe',
            [line.strip() for line in step.splitlines()],
        )

    def test_release_workflow_documents_the_signpath_configuration(self) -> None:
        # The documentation block a maintainer reads before configuring the
        # release: every other signing input is listed there.
        header = "".join(
            line for line in WORKFLOW.splitlines(keepends=True)
            if line.startswith("#")
        )

        for name in (
            "SIGNPATH_API_TOKEN",
            "SIGNPATH_ORGANIZATION_ID",
            "SIGNPATH_PROJECT_SLUG",
            "SIGNPATH_SIGNING_POLICY_SLUG",
        ):
            self.assertIn(name, header)

    def test_release_documentation_declares_the_windows_bundle_signing_contract(
        self,
    ) -> None:
        for requirement in (
            "SIGNPATH_API_TOKEN",
            "SIGNPATH_ORGANIZATION_ID",
            "SIGNPATH_PROJECT_SLUG",
            "SIGNPATH_SIGNING_POLICY_SLUG",
            # A maintainer has to be able to tell the desktop installer's
            # certificate apart from the runtime bundle's, and to know that a
            # partial configuration degrades rather than fails.
            "runtime bundle",
            "unsigned",
            # Nightlies never submit a request requiring manual approval.
            "nightlies",
            "test-signing policy",
            "desktop_validation_only",
            "one hour",
            "manual approval",
            "not trusted by Windows",
        ):
            self.assertIn(requirement, RELEASE_PROCESS)

    def test_legacy_backfill_uses_full_bundle_without_compact_release_tools(self) -> None:
        prepare = job_block("prepare")
        self.assertIn("compact_runtime_contract:", prepare)
        compute = step_block("Compute next version")
        self.assertIn('git cat-file -e "${BACKFILL_REF}:scripts/check-agentctl-deps.sh"', compute)
        self.assertIn('echo "compact_runtime_contract=$COMPACT_RUNTIME_CONTRACT"', compute)

        helper_build = step_block("Build and verify canonical remote helpers")
        self.assertIn('if [ "$COMPACT_RUNTIME_CONTRACT" = "true" ] && [ -f scripts/release/remote-helper-assets.mjs ]', helper_build)
        self.assertIn("dist/remote-helper-artifact/bin", helper_build)

        package = step_block("Package bundle")
        self.assertIn("COMPACT_RUNTIME_CONTRACT", package)
        self.assertIn('if [ "$COMPACT_RUNTIME_CONTRACT" = "true" ]', package)
        self.assertIn('kandev-${{ matrix.platform }}-full.tar.gz', package)

        desktop = step_block("Prepare desktop runtime resources")
        self.assertIn("COMPACT_RUNTIME_CONTRACT", desktop)
        self.assertIn('kandev-${{ matrix.platform }}-${RUNTIME_VARIANT}.tar.gz', desktop)
        self.assertIn("prepare-desktop-runtime.sh", desktop)
        self.assertIn("apps/desktop/src-tauri/resources/kandev", desktop)

        publisher = job_block("publish-release")
        self.assertNotIn("- name: Verify existing helper assets", publisher)
        self.assertIn("needs.verify-release-assets.result == 'success'", publisher)

    def test_pre_windows_backfill_publishes_the_tag_helper_set(self) -> None:
        self.assertIn("windows_helper:", job_block("prepare"))
        compute = step_block("Compute next version")
        self.assertIn(
            'git show "${BACKFILL_REF}:scripts/release/remote-helper-assets.mjs"', compute
        )
        self.assertIn('echo "windows_helper=$WINDOWS_HELPER"', compute)
        self.assertIn('echo "windows_helper=true"', compute)

        gate = 'if [ "$WINDOWS_HELPER" = "true" ]; then'
        for job_name, step_name, gated in (
            ("build-remote-helpers", "Build and verify canonical remote helpers", "agentctl-windows-amd64.exe"),
            ("build-bundles", "Restore canonical helper executable modes", "agentctl-windows-amd64.exe"),
            ("build-bundles", "Package bundle", "agentctl-windows-amd64.exe"),
            ("verify-release-assets", "Restore canonical helper executable modes", "agentctl-windows-amd64.exe"),
            ("verify-release-assets", "Verify staged release assets", "agentctl-windows-amd64.exe.gz"),
        ):
            with self.subTest(job=job_name, step=step_name):
                block = job_step_block(job_name, step_name)
                self.assertIn("WINDOWS_HELPER: ${{", block)
                self.assertIn("needs.prepare.outputs.windows_helper", block)
                for line in block.splitlines():
                    if gated in line:
                        self.assertLess(block.index(gate), block.index(line), line)
        verify = job_step_block("publish-release", "Verify immutable release assets")
        self.assertIn('--windows-helper "$WINDOWS_HELPER"', verify)

        for job_name in ("build-bundles", "verify-release-assets"):
            with self.subTest(job=job_name), tempfile.TemporaryDirectory() as temp:
                bin_dir = Path(temp) / "dist" / "remote-helper-artifact" / "bin"
                bin_dir.mkdir(parents=True)
                for helper in CANONICAL_HELPERS[:-1]:
                    (bin_dir / helper).write_bytes(b"helper")
                    (bin_dir / helper).chmod(0o644)
                legacy = self.run_helper_restoration(job_name, Path(temp), windows_helper=False)
                self.assertEqual(legacy.returncode, 0, legacy.stderr)
                for helper in CANONICAL_HELPERS[:-1]:
                    self.assertEqual((bin_dir / helper).stat().st_mode & 0o777, 0o755)
                current = self.run_helper_restoration(job_name, Path(temp))
                self.assertNotEqual(current.returncode, 0)

    def test_updater_signing_validation_uses_workflow_control_revision(self) -> None:
        build_desktop = job_block("build-desktop")
        self.assertIn("ref: ${{ needs.prepare.outputs.ref }}", build_desktop)

        detect = step_block("Detect Tauri updater signing input")
        self.assertIn("GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}", detect)
        self.assertIn("gh api", detect)
        self.assertIn("$RUNNER_TEMP/updater-signing-ready.sh", detect)
        self.assertIn(
            "scripts/release/updater-signing-ready.sh?ref=${GITHUB_WORKFLOW_SHA}",
            detect,
        )
        self.assertIn('if [ -z "$TAURI_SIGNING_PRIVATE_KEY" ]', detect)
        self.assertLess(
            detect.index('if [ -z "$TAURI_SIGNING_PRIVATE_KEY" ]'),
            detect.index("gh api"),
        )
        self.assertIn('bash "$helper"', detect)
        self.assertNotIn("bash scripts/release/updater-signing-ready.sh", detect)

    def test_desktop_asset_validation_uses_workflow_control_revision(self) -> None:
        for job in ("build-desktop", "verify-release-assets"):
            block = job_block(job)
            self.assertIn("ref: ${{ needs.prepare.outputs.ref }}", block)
            self.assertIn("GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}", block)
            self.assertIn(
                "scripts/release/verify-desktop-assets.sh?ref=${GITHUB_WORKFLOW_SHA}",
                block,
            )
            self.assertIn("DESKTOP_ASSET_VERIFIER=$helper", block)
            self.assertIn('"$DESKTOP_ASSET_VERIFIER"', block)
            self.assertNotIn('scripts/release/verify-desktop-assets.sh "', block)

    def test_external_agent_assets_stage_from_tagged_source(self) -> None:
        gate = job_block("verify-release-assets")
        self.assertIn(
            "scripts/release/external-agent-assets.sh?ref=${GITHUB_WORKFLOW_SHA}",
            gate,
        )
        self.assertIn("EXTERNAL_AGENT_ASSET_PACKAGER=$packager", gate)
        verify = job_step_block("verify-release-assets", "Verify staged release assets")
        self.assertIn('bash "$EXTERNAL_AGENT_ASSET_PACKAGER" stage', verify)
        self.assertIn('--source "$GITHUB_WORKSPACE"', verify)
        self.assertIn("--output dist/release-assets", verify)

        publisher = job_block("publish-release")
        self.assertLess(
            publisher.index("name: verified-release-assets"),
            publisher.index("name: Append external agent asset links to release notes"),
        )
        notes = job_step_block("publish-release", "Append external agent asset links to release notes")
        self.assertIn("kandev-external-skill.zip", notes)
        self.assertIn("kandev-external-openapi.yaml", notes)
        self.assertIn("releases/download/${TAG}", notes)
        self.assertIn(
            "if: steps.existing_release.outputs.reuse != 'true'", notes
        )
        publish = step_block("Publish release")
        for name in (
            "kandev-external-skill.zip",
            "kandev-external-skill.zip.sha256",
            "kandev-external-openapi.yaml",
            "kandev-external-openapi.yaml.sha256",
        ):
            self.assertIn(f"dist/release-assets/{name}", publish)

    def test_external_agent_assets_verify_immutable_reuse(self) -> None:
        verify = job_step_block("publish-release", "Verify published external agent assets")
        self.assertIn("if: steps.existing_release.outputs.reuse == 'true'", verify)
        self.assertIn("bash scripts/release/external-agent-assets.sh verify", verify)
        self.assertIn('--source "$GITHUB_WORKSPACE"', verify)
        self.assertIn("--assets-dir dist/existing-release-assets", verify)
        self.assertNotIn("continue-on-error", verify)

    def test_linux_appimage_build_installs_xdg_open(self) -> None:
        install = step_block("Install Linux desktop dependencies")
        self.assertIn("startsWith(matrix.platform, 'linux-')", install)
        self.assertIn("xdg-utils", install)
        self.assertIn("command -v xdg-open", install)

    def test_immutable_host_release_is_verified_without_publication_writes(self) -> None:
        inspect = job_step_block("publish-release", "Inspect published release")
        self.assertIn("id: existing_release", inspect)
        self.assertIn("existing-release.mjs inspect", inspect)
        verify = job_step_block("publish-release", "Verify immutable release assets")
        self.assertIn("if: steps.existing_release.outputs.reuse == 'true'", verify)
        self.assertIn("existing-release.mjs verify", verify)
        self.assertNotIn("continue-on-error", verify)
        for name in (
            "Read notes from the selected Stable tag",
            "Generate legacy backfill release notes",
            "Add unsigned desktop warning to release notes",
            "Generate and verify updater manifest",
            "Publish release",
        ):
            block = job_step_block("publish-release", name)
            self.assertIn("if: steps.existing_release.outputs.reuse != 'true'", block)
        load = job_step_block("publish-release", "Load publication helpers")
        self.assertIn('git checkout "$GITHUB_WORKFLOW_SHA" -- scripts/release', load)
        self.assertIn("needs.publish-release.result == 'success'", job_block("prepare-plugin-sdk"))

    def test_updater_verifier_uses_installed_supported_toolchain(self) -> None:
        install = step_block("Install updater signature verifier toolchain")
        generate = step_block("Generate and verify updater manifest")
        installed = re.search(r"rustup toolchain install (\d+\.\d+\.\d+)", install)
        selected = re.search(r"RUSTUP_TOOLCHAIN: (\d+\.\d+\.\d+)", generate)
        self.assertIsNotNone(installed)
        self.assertIsNotNone(selected)
        self.assertEqual(selected[1], installed[1])

        manifest = (REPO_ROOT / "apps/desktop/src-tauri/Cargo.toml").read_text()
        minimum = re.search(r'^rust-version = "([\d.]+)"', manifest, re.MULTILINE)
        self.assertIsNotNone(minimum)
        self.assertGreaterEqual(
            tuple(map(int, selected[1].split("."))),
            tuple(map(int, minimum[1].split("."))),
        )

    def test_updater_manifest_date_dereferences_annotated_tag(self) -> None:
        generate = step_block("Generate and verify updater manifest")
        self.assertIn("git show -s --format=%cI", generate)
        self.assertRegex(
            generate,
            r'"\$\{RELEASE_TAG\}\^\{commit\}"',
        )

    def test_macos_signed_build_selects_app_bundle_for_updater(self) -> None:
        build = step_block("Build Tauri desktop app")
        collect = step_block("Collect desktop artifacts")
        initialize = 'tauri_bundles="${{ matrix.tauri_bundles }}"'
        append = 'tauri_bundles="${tauri_bundles},app"'
        invoke = '--bundles "$tauri_bundles"'

        self.assertIn('[[ "${{ matrix.platform }}" == macos-*', build)
        self.assertIn('"${UPDATER_SIGNING_ENABLED:-false}" = "true"', build)
        self.assertIn(initialize, build)
        self.assertIn(append, build)
        self.assertNotIn('tauri_bundles="${tauri_bundles},updater"', build)
        self.assertIn(invoke, build)
        self.assertLess(build.index(initialize), build.index(append))
        self.assertLess(build.index(append), build.index(invoke))
        self.assertIn('"${UPDATER_SIGNING_ENABLED:-false}" = "true"', collect)
        self.assertIn('"$DESKTOP_ASSET_VERIFIER" --require-updaters', collect)

    def test_unsigned_macos_warning_includes_launch_recovery_command(self) -> None:
        warning = step_block("Add unsigned desktop warning to release notes")

        self.assertIn("macos_unsigned=false", warning)
        self.assertIn("macos_unsigned=true", warning)
        branch_if = 'if [ "$macos_unsigned" = "true" ]; then'
        command = "xattr -d com.apple.quarantine /Applications/Kandev.app"

        self.assertIn(branch_if, warning)
        self.assertIn("verify the checksum", warning)
        self.assertIn(command, warning)
        self.assertLess(
            warning.index("verify the checksum"),
            warning.index(command),
        )
        branch_start = warning.index(branch_if)
        branch_end = warning.index("\n            fi", branch_start)
        branch_body = warning[branch_start:branch_end]
        self.assertIn(command, branch_body)

    def test_release_asset_globs_are_disjoint_and_upload_sequentially(self) -> None:
        publish = step_block("Publish release")
        files = re.search(r"\n          files: \|\n((?:            \S+\n)+)", publish)
        self.assertIsNotNone(files)
        patterns = [line.strip() for line in files.group(1).splitlines()]
        assets = (
            "kandev-linux-x64.tar.gz",
            "kandev-linux-x64.tar.gz.sha256",
            "kandev-macos-arm64.tar.gz",
            "kandev-macos-arm64.tar.gz.sha256",
            "kandev-windows-x64.tar.gz",
            "kandev-windows-x64.tar.gz.sha256",
            "kandev-desktop-macos-arm64-Kandev.app.tar.gz",
            "kandev-desktop-macos-arm64-Kandev.app.tar.gz.sha256",
            "kandev-desktop-macos-arm64-Kandev.app.tar.gz.sig",
            "kandev-desktop-macos-arm64-Kandev.app.tar.gz.sig.sha256",
            "latest.json",
        )

        for asset in assets:
            path = f"dist/release-assets/{asset}"
            matches = [pattern for pattern in patterns if fnmatch.fnmatchcase(path, pattern)]
            self.assertEqual(len(matches), 1, f"release glob count for {asset}: {matches}")

        self.assertIn("preserve_order: true", publish)

    def test_macos_dmg_build_has_retry_timeout_and_diagnostics(self) -> None:
        build = step_block("Build Tauri desktop app")
        self.assertIn("timeout-minutes: 70", build)
        self.assertIn("TAURI_BUNDLE_ATTEMPTS:", build)
        self.assertIn("run_with_timeout", build)
        self.assertIn("collect_macos_desktop_diagnostics", build)
        self.assertIn("DESKTOP_DIAGNOSTICS_SCRIPT", build)
        self.assertIn("terminate_process_tree_with_signal", build)
        self.assertIn("else\n              status=$?", build)
        self.assertIn("for attempt in", build)

        helper = step_block("Prepare macOS desktop diagnostics helper")
        self.assertIn("continue-on-error: true", helper)
        self.assertIn("${GITHUB_WORKFLOW_SHA}", helper)
        self.assertIn("DESKTOP_DIAGNOSTICS_SCRIPT=$helper", helper)

        collect = step_block("Collect macOS desktop diagnostics")
        self.assertIn("if: failure() && startsWith(matrix.platform, 'macos-')", collect)
        self.assertIn("DESKTOP_DIAGNOSTICS_SCRIPT", collect)

        upload = step_block("Upload macOS desktop diagnostics")
        self.assertIn("if: failure() && startsWith(matrix.platform, 'macos-')", upload)
        self.assertIn("dist/desktop-diagnostics/**", upload)
        self.assertIn("/release/bundle/dmg/**", upload)

        self.assertIn("hdiutil info", DIAGNOSTICS)
        self.assertIn("df -h", DIAGNOSTICS)
        self.assertIn("bundle_dmg.sh", DIAGNOSTICS)
        self.assertIn('cp "$bundle_root/dmg/bundle_dmg.sh"', DIAGNOSTICS)
        self.assertIn("|| true", DIAGNOSTICS)

    def test_ghcr_builds_retry_transient_failures_and_publish_digests(self) -> None:
        for job, name in (
            ("docker-amd64", "Build and push (amd64 staging tag)"),
            ("docker-arm64", "Build and push (arm64 staging tag)"),
            (
                "docker-universal-amd64",
                "Build and push (universal amd64 staging tag)",
            ),
            (
                "docker-universal-arm64",
                "Build and push (universal arm64 staging tag)",
            ),
        ):
            build = step_block(name)
            job_text = job_block(job)
            with self.subTest(step=name):
                runtime_setup = "crazy-max/ghaction-github-runtime@"
                self.assertIn(runtime_setup, job_text)
                self.assertLess(
                    job_text.index(runtime_setup),
                    job_text.index(f"- name: {name}"),
                )
                self.assertIn("bash scripts/release/retry-ghcr-command.sh", build)
                self.assertIn("docker buildx build", build)
                self.assertIn("--metadata-file", build)
                self.assertIn("containerimage.digest", build)
                self.assertIn('echo "digest=$digest" >> "$GITHUB_OUTPUT"', build)
                self.assertNotIn("docker/build-push-action@", build)

    def test_ghcr_manifest_mutations_retry_and_can_load_shared_helper(self) -> None:
        for job, step in (
            ("docker-manifest", "Combine arch images into multi-arch tags"),
            ("docker-universal-manifest", "Promote staging to final tags"),
        ):
            block = job_block(job)
            mutation = step_block(step)
            with self.subTest(job=job):
                self.assertIn("actions/checkout@", block)
                self.assertIn("ref: ${{ needs.prepare.outputs.ref }}", block)
                self.assertIn("bash scripts/release/retry-ghcr-command.sh", mutation)
                self.assertIn("docker buildx imagetools create", mutation)

    def test_ghcr_architecture_jobs_are_serialized(self) -> None:
        self.assertIn(
            "needs: [prepare, build-bundles, docker-amd64]",
            job_block("docker-arm64"),
        )
        self.assertIn(
            "needs: [prepare, docker-manifest, docker-universal-amd64]",
            job_block("docker-universal-arm64"),
        )

    def test_release_validation_runs_ghcr_retry_regression(self) -> None:
        self.assertIn("scripts/release/retry-ghcr-command.test.sh", LINT_WORKFLOW)
        makefile = (REPO_ROOT / "Makefile").read_text()
        self.assertIn("bash scripts/release/retry-ghcr-command.test.sh", makefile)


class PluginSDKReleaseTests(unittest.TestCase):
    def test_sdk_signing_and_oidc_are_separate_required_jobs(self):
        prepare = job_block("prepare-plugin-sdk")
        publish = job_block("publish-plugin-sdk")
        self.assertIn("needs: [prepare, publish-release]", prepare)
        self.assertIn("environment: release", prepare)
        self.assertIn("contents: write", prepare)
        self.assertIn("RELEASE_GPG_PRIVATE_KEY", prepare)
        self.assertNotIn("id-token: write", prepare)
        self.assertNotIn("gh auth setup-git", prepare)
        self.assertIn("id-token: write", publish)
        self.assertIn(
            "name: Publish and verify public plugin SDK for ${{ needs.prepare.outputs.tag }}",
            publish,
        )
        self.assertIn("contents: read", publish)
        self.assertNotIn("RELEASE_GPG_PRIVATE_KEY", publish)
        self.assertIn("timeout-minutes: 30", publish)
        for name in ("prepare-plugin-sdk", "publish-plugin-sdk"):
            block = job_block(name)
            self.assertIn("runs-on: ubuntu-latest", block)
            self.assertIn("!inputs.dry_run", block)
            self.assertIn("!inputs.desktop_validation_only", block)
            self.assertIn("inputs.channel == 'stable'", block)
            self.assertNotIn("inputs.backfill_tag == ''", block)
            self.assertIn("SDK_WORKFLOW_SHA: ${{ github.workflow_sha }}", block)
            self.assertIn('git checkout "$SDK_WORKFLOW_SHA" --', block)
            self.assertIn("--mode tools", block)
            self.assertIn("steps.sdk_tools.outputs.node", block)
            self.assertIn("steps.sdk_tools.outputs.npm", block)
            self.assertNotIn("NODE_AUTH_TOKEN", block)
            self.assertNotIn("NPM_TOKEN", block)

    def test_sdk_upload_is_gated_by_retained_intent_and_stable_completion(self):
        publish = job_block("publish-plugin-sdk")
        self.assertIn("environment: release", publish)
        self.assertIn("actions: read", publish)
        self.assertIn("id-token: write", publish)
        self.assertIn('SDK_UPLOAD_ATTEMPT_PROTOCOL: "1"', publish)
        self.assertNotIn("SDK_UPLOAD_STATE_DIR: ${{ runner.temp }}", publish)
        self.assertIn("SDK_BACKFILL_TAG: ${{ inputs.backfill_tag }}", publish)
        self.assertNotIn("contents: write", publish)
        self.assertNotIn("NODE_AUTH_TOKEN", publish)
        self.assertNotIn("NPM_TOKEN", publish)

        steps = (
            "Set SDK upload state directory",
            "Authorize SDK upload or resume registry observation",
            "Retain SDK upload intent",
            "Publish exact SDK archive",
            "Retain SDK upload result",
            "Complete SDK publication or resume observation",
        )
        positions = [publish.index(f"- name: {name}") for name in steps]
        self.assertEqual(positions, sorted(positions))

        state_directory = job_step_block(
            "publish-plugin-sdk", "Set SDK upload state directory"
        )
        self.assertIn(
            "SDK_UPLOAD_STATE_DIR=$RUNNER_TEMP/sdk-upload-attempts",
            state_directory,
        )
        self.assertIn('"$GITHUB_ENV"', state_directory)

        intent = job_step_block("publish-plugin-sdk", "Retain SDK upload intent")
        self.assertIn("actions/upload-artifact@", intent)
        self.assertIn("steps.sdk_authorize.outputs.upload == 'true'", intent)
        self.assertIn(
            "sdk-npm-upload-intent-v${{ steps.sdk_tools.outputs.sdk_version }}",
            intent,
        )
        self.assertIn("retention-days: 90", intent)

        upload = job_step_block("publish-plugin-sdk", "Publish exact SDK archive")
        self.assertIn("steps.sdk_authorize.outputs.upload == 'true'", upload)
        self.assertIn("SDK_UPLOAD_INTENT_ARTIFACT_ID", upload)
        self.assertIn("SDK_UPLOAD_INTENT_ARTIFACT_DIGEST", upload)
        self.assertIn("--mode upload", upload)

        result = job_step_block("publish-plugin-sdk", "Retain SDK upload result")
        self.assertIn("always()", result)
        self.assertIn("steps.sdk_authorize.outputs.upload == 'true'", result)
        self.assertIn(
            "sdk-npm-upload-result-v${{ steps.sdk_tools.outputs.sdk_version }}",
            result,
        )
        self.assertIn("retention-days: 90", result)

        completion = job_block("stable-complete")
        self.assertIn(
            "publish-plugin-sdk",
            completion.split("needs:", 1)[1].split("\n", 1)[0],
        )
        self.assertIn("needs.publish-plugin-sdk.result == 'success'", completion)
        self.assertIn("group: release-npm-publication", WORKFLOW)
        self.assertIn("cancel-in-progress: false", WORKFLOW)

    def test_sdk_failure_blocks_completion_and_notices_but_not_sibling_channels(self):
        for name in ("stable-complete", "notify-contributors", "announce-discord", "discord-recovery-notice"):
            self.assertIn("needs.publish-plugin-sdk.result == 'success'", job_block(name))
        for name in ("publish-npm", "update-homebrew-tap", "update-scoop-bucket"):
            self.assertNotIn("publish-plugin-sdk", job_block(name))
    def test_sdk_metadata_is_preflighted_stamped_and_staged(self):
        block = step_block("Validate plugin SDK release intent")
        self.assertIn("--preflight", block)
        self.assertIn("BACKFILL_TAG", block)
        self.assertIn("--ref", block)
        self.assertIn("--stamp", step_block("Bump version + generate CHANGELOG (in working tree)"))
        for path in ("pluginsdk/sdk-release.json", "apps/packages/plugin-sdk/sdk-release.json"):
            self.assertIn(path, step_block("Create release PR"))


class NpmAuthPreflightWorkflowTests(unittest.TestCase):
    def test_prepare_requires_evidence_probe_for_normal_stable_release(self):
        prepare = job_block("prepare")
        self.assertIn("needs: [npm-auth-preflight, sdk-evidence-preflight]", prepare)
        self.assertIn(
            "needs.sdk-evidence-preflight.result == 'success'",
            job_condition("prepare"),
        )

    def evaluate_condition(
        self,
        job_name: str,
        *,
        cancelled: bool = False,
        event: str = "workflow_dispatch",
        channel: str = "stable",
        dry_run: bool = False,
        desktop_validation_only: bool = False,
        backfill_tag: str = "",
        preflight: str = "success",
        evidence_preflight: str = "success",
    ) -> bool:
        condition = job_condition(job_name)
        expression = condition.split("${{", 1)[1].rsplit("}}", 1)[0]
        replacements = {
            "needs.npm-auth-preflight.result": repr(preflight),
            "needs.sdk-evidence-preflight.result": repr(evidence_preflight),
            "github.event_name": repr(event),
            "inputs.channel": repr(channel),
            "inputs.dry_run": repr(dry_run),
            "inputs.desktop_validation_only": repr(desktop_validation_only),
            "inputs.backfill_tag": repr(backfill_tag),
            "cancelled()": repr(cancelled),
        }
        for token, value in sorted(
            replacements.items(), key=lambda item: len(item[0]), reverse=True
        ):
            expression = expression.replace(token, value)
        expression = expression.replace("!=", " __NE__ ")
        expression = (
            expression.replace("&&", " and ")
            .replace("||", " or ")
            .replace("!", " not ")
        )
        expression = expression.replace("__NE__", "!=")
        return bool(eval(expression, {"__builtins__": {}}, {}))

    def test_preflight_job_is_protected_read_only_and_trusted(self):
        job = job_block("npm-auth-preflight")
        step = job_step_block(
            "npm-auth-preflight", "Verify package-scoped npm authentication"
        )
        self.assertIn("runs-on: ubuntu-latest", job)
        self.assertIn("environment: release", job)
        self.assertIn("      contents: read\n      id-token: write", job)
        self.assertRegex(
            job, r"uses: actions/checkout@[0-9a-f]{40} # v\d+"
        )
        self.assertRegex(
            job, r"uses: actions/setup-node@[0-9a-f]{40} # v\d+"
        )
        self.assertIn("ref: ${{ github.workflow_sha }}", job)
        self.assertIn("persist-credentials: false", job)
        self.assertIn("GITHUB_WORKFLOW_SHA: ${{ github.workflow_sha }}", job)
        self.assertIn('node-version: "24"', job)
        self.assertIn("package-manager-cache: false", job)
        self.assertIn("source scripts/release/npm-packages.sh", step)
        self.assertIn('"${NIGHTLY_PACKAGES[@]}"', step)
        self.assertIn("node scripts/release/npm-auth-preflight.mjs", step)
        self.assertIn('--sdk-package "@kdlbs/plugin-sdk"', step)
        self.assertIn('--checkout-sha "$(git rev-parse HEAD)"', step)
        self.assertIn(
            "SDK_SCOPE_OWNERSHIP_CONFIRMED: ${{ vars.SDK_SCOPE_OWNERSHIP_CONFIRMED }}",
            step,
        )
        for forbidden in (
            "secrets.",
            "contents: write",
            "pull-requests: write",
            "RELEASE_GPG",
            "npm publish",
            "npm dist-tag",
            "persist-credentials: true",
        ):
            self.assertNotIn(forbidden, job)

    def test_evidence_preflight_is_read_only_and_uses_the_trusted_revision(self):
        job = job_block("sdk-evidence-preflight")
        identity = job_step_block(
            "sdk-evidence-preflight", "Write fixed SDK evidence probe identity"
        )
        upload = job_step_block(
            "sdk-evidence-preflight", "Upload fixed SDK evidence probe"
        )
        probe = job_step_block(
            "sdk-evidence-preflight", "Verify SDK evidence probe download"
        )
        self.assertIn("runs-on: ubuntu-latest", job)
        self.assertIn("      contents: read\n      actions: read", job)
        self.assertNotIn("\n    environment:", job)
        self.assertRegex(job, r"uses: actions/checkout@[0-9a-f]{40} # v\d+")
        self.assertRegex(job, r"uses: actions/setup-node@[0-9a-f]{40} # v\d+")
        self.assertIn("ref: ${{ github.workflow_sha }}", job)
        self.assertIn("persist-credentials: false", job)
        self.assertIn('node-version: "24"', job)
        self.assertIn("GITHUB_WORKFLOW_SHA: ${{ github.workflow_sha }}", job)
        self.assertIn(
            "{\"run_id\":\"%s\",\"run_attempt\":\"%s\",\"workflow_sha\":\"%s\"}",
            identity,
        )
        self.assertIn(
            "uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a # v7.0.1",
            upload,
        )
        self.assertIn(
            "name: sdk-evidence-probe-${{ github.run_id }}-${{ github.run_attempt }}",
            upload,
        )
        self.assertIn("retention-days: 1", upload)
        self.assertIn("if-no-files-found: error", upload)
        self.assertIn("outputs.artifact-id", probe)
        self.assertIn("outputs.artifact-digest", probe)
        self.assertIn("GH_TOKEN: ${{ github.token }}", probe)
        probe_command = " ".join(probe.replace("\\\n", " ").split())
        self.assertIn(
            "node scripts/release/sdk-evidence-probe.mjs "
            '--artifact-id "$SDK_EVIDENCE_ARTIFACT_ID" '
            '--artifact-digest "$SDK_EVIDENCE_ARTIFACT_DIGEST" '
            '--name "$SDK_EVIDENCE_ARTIFACT_NAME"',
            probe_command,
        )
        for forbidden in (
            "secrets.",
            "contents: write",
            "actions: write",
            "id-token: write",
            "pull-requests: write",
            "persist-credentials: true",
        ):
            self.assertNotIn(forbidden, job)
        self.assertEqual(
            job_condition("sdk-evidence-preflight"),
            job_condition("npm-auth-preflight"),
        )

    def test_evidence_preflight_runs_only_for_normal_stable_releases(self):
        cases = (
            ("normal", dict(), True),
            ("dry run", dict(dry_run=True), False),
            ("desktop validation", dict(desktop_validation_only=True), False),
            ("backfill", dict(backfill_tag="v1.2.3"), False),
            ("nightly", dict(channel="nightly"), False),
            ("scheduled", dict(event="schedule"), False),
        )
        for label, overrides, expected in cases:
            with self.subTest(mode=label):
                self.assertEqual(
                    self.evaluate_condition("sdk-evidence-preflight", **overrides),
                    expected,
                )

    def test_preflight_runs_only_for_normal_stable_releases(self):
        cases = (
            ("normal", dict(), True),
            ("dry run", dict(dry_run=True), False),
            ("desktop validation", dict(desktop_validation_only=True), False),
            ("backfill", dict(backfill_tag="v1.2.3"), False),
            ("nightly", dict(channel="nightly"), False),
            ("scheduled", dict(event="schedule"), False),
        )
        for label, overrides, expected in cases:
            with self.subTest(mode=label):
                self.assertEqual(
                    self.evaluate_condition("npm-auth-preflight", **overrides),
                    expected,
                )

    def test_prepare_gate_requires_success_and_permits_only_mode_skips(self):
        cases = (
            ("normal success", dict(preflight="success"), True),
            ("normal rejected", dict(preflight="failure"), False),
            ("normal unexpected skip", dict(preflight="skipped"), False),
            ("evidence rejected", dict(evidence_preflight="failure"), False),
            (
                "evidence skipped on normal release",
                dict(evidence_preflight="skipped"),
                False,
            ),
            (
                "one gate failed",
                dict(preflight="success", evidence_preflight="failure"),
                False,
            ),
            ("dry run", dict(dry_run=True, preflight="skipped"), True),
            (
                "desktop validation",
                dict(
                    desktop_validation_only=True,
                    preflight="skipped",
                    evidence_preflight="skipped",
                ),
                True,
            ),
            (
                "backfill",
                dict(
                    backfill_tag="v1.2.3",
                    preflight="skipped",
                    evidence_preflight="skipped",
                ),
                True,
            ),
            (
                "nightly",
                dict(
                    channel="nightly",
                    preflight="skipped",
                    evidence_preflight="skipped",
                ),
                False,
            ),
            (
                "scheduled",
                dict(
                    event="schedule",
                    preflight="skipped",
                    evidence_preflight="skipped",
                ),
                False,
            ),
            (
                "cancelled",
                dict(
                    cancelled=True,
                    preflight="skipped",
                    evidence_preflight="skipped",
                ),
                False,
            ),
        )
        for label, overrides, expected in cases:
            with self.subTest(mode=label):
                self.assertEqual(
                    self.evaluate_condition("prepare", **overrides), expected
                )
        prepare = job_block("prepare")
        self.assertIn(
            "needs: [npm-auth-preflight, sdk-evidence-preflight]", prepare
        )
        self.assertIn("!cancelled()", job_condition("prepare"))

    def test_prepare_dependency_reaches_every_build_and_publication_job(self):
        for name in (
            "build-web",
            "build-remote-helpers",
            "build-bundles",
            "build-desktop",
            "docker-amd64",
            "docker-arm64",
            "docker-manifest",
            "docker-universal-amd64",
            "docker-universal-arm64",
            "docker-universal-manifest",
            "verify-release-assets",
            "publish-release",
            "publish-npm",
            "update-homebrew-tap",
            "update-scoop-bucket",
            "prepare-plugin-sdk",
            "publish-plugin-sdk",
            "stable-complete",
            "notify-contributors",
            "announce-discord",
            "discord-recovery-notice",
        ):
            with self.subTest(job=name):
                needs = re.search(
                    r"(?ms)^    needs:.*?(?=\n    [a-z])", job_block(name)
                )
                self.assertIsNotNone(needs, f"{name} has no needs block")
                self.assertIn("prepare", needs.group())
                if name == "stable-complete":
                    self.assertIn(
                        "needs.prepare.result == 'success'", job_block(name)
                    )
                else:
                    self.assertIn(
                        "needs.prepare.result == 'success'", job_condition(name)
                    )


if __name__ == "__main__":
    unittest.main()
