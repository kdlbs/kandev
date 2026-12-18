#!/usr/bin/env python3
"""Tests for guarded PR walkthrough generation recovery."""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import tempfile
import threading
import unittest
from urllib.parse import parse_qs, urlsplit


REPO_ROOT = Path(__file__).resolve().parents[2]
RECOVERY = REPO_ROOT / ".github" / "scripts" / "pr-walkthrough-recovery.py"
SPEC = importlib.util.spec_from_file_location("pr_walkthrough_recovery", RECOVERY)
assert SPEC is not None and SPEC.loader is not None
recovery = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(recovery)

REPOSITORY = "kdlbs/kandev"
SOURCE_RUN_ID = 49658838758
SOURCE_JOB_ID = 152951595587
WORKFLOW_ID = 123456
PR_NUMBER = 42
HEAD_SHA = "a" * 40
HEAD_REPOSITORY = "kdlbs/kandev"
HEAD_REPOSITORY_ID = 100
FORK_REPOSITORY = "contributor/kandev"
FORK_REPOSITORY_ID = 200
TOKEN = "ghs_test_secret_token"


class FakeGitHub:
    def __init__(self) -> None:
        self.routes: dict[tuple[str, str], list[object]] = {}
        self.requests: list[tuple[str, str, str]] = []

    def route(self, method: str, path: str, *responses: object) -> None:
        self.routes[(method, path)] = list(responses)

    def next_response(self, method: str, path: str) -> object:
        responses = self.routes.get((method, path))
        if not responses:
            return {"status": 404, "json": {"message": "not found"}}
        if len(responses) > 1:
            return responses.pop(0)
        return responses[0]

    def post_count(self) -> int:
        return sum(1 for method, _, _ in self.requests if method == "POST")


class RecoveryServer:
    def __init__(self, fake: FakeGitHub) -> None:
        self.fake = fake
        owner = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, format: str, *args: object) -> None:
                return

            def do_GET(self) -> None:
                self.handle_request("GET")

            def do_POST(self) -> None:
                length = int(self.headers.get("Content-Length", "0") or "0")
                if length:
                    self.rfile.read(length)
                self.handle_request("POST")

            def handle_request(self, method: str) -> None:
                split = urlsplit(self.path)
                owner.fake.requests.append((method, split.path, split.query))
                response = owner.fake.next_response(method, split.path)
                if callable(response):
                    response = response(self)
                if isinstance(response, dict) and (
                    "json" in response
                    or "raw" in response
                    or "drop" in response
                    or (isinstance(response.get("status"), int) and "path" not in response)
                ):
                    wrapper = response
                else:
                    wrapper = {"status": 200, "json": response}
                response = wrapper
                if response.get("drop"):
                    self.close_connection = True
                    self.connection.close()
                    return
                status = int(response.get("status", 200))
                if "raw" in response:
                    body = str(response["raw"]).encode("utf-8")
                    content_type = "text/plain"
                else:
                    body = json.dumps(response.get("json")).encode("utf-8")
                    content_type = "application/json"
                self.send_response(status)
                self.send_header("Content-Type", content_type)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(
            target=self.server.serve_forever,
            kwargs={"poll_interval": 0.02},
            daemon=True,
        )
        self.thread.start()

    @property
    def url(self) -> str:
        host, port = self.server.server_address
        return f"http://{host}:{port}"

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=2)


def source_run(
    *,
    run_id: int = SOURCE_RUN_ID,
    workflow_id: int = WORKFLOW_ID,
    conclusion: str = "failure",
    status: str = "completed",
    run_attempt: int = 1,
    head_sha: str = HEAD_SHA,
    created_at: str = "2026-12-15T00:00:00Z",
    head_repository: str = HEAD_REPOSITORY,
    head_repository_id: int = HEAD_REPOSITORY_ID,
    pull_requests: list[dict[str, object]] | None = None,
    **overrides: object,
) -> dict[str, object]:
    if pull_requests is None:
        pull_requests = [
            {
                "number": PR_NUMBER,
                "head": {
                    "sha": head_sha,
                    "repo": {
                        "id": head_repository_id,
                        "full_name": head_repository,
                    },
                },
            }
        ]
    run: dict[str, object] = {
        "id": run_id,
        "workflow_id": workflow_id,
        "path": ".github/workflows/pr-walkthrough.yml",
        "event": "pull_request_target",
        "status": status,
        "conclusion": conclusion,
        "run_attempt": run_attempt,
        "created_at": created_at,
        "head_sha": head_sha,
        "head_branch": "feature/walkthrough",
        "head_repository": {
            "id": head_repository_id,
            "full_name": head_repository,
        },
        "repository": {"id": HEAD_REPOSITORY_ID, "full_name": REPOSITORY},
        "pull_requests": pull_requests,
    }
    run.update(overrides)
    return run


def live_pr(
    *,
    state: str = "open",
    draft: bool = False,
    head_sha: str = HEAD_SHA,
    head_repository: str = HEAD_REPOSITORY,
    head_repository_id: int = HEAD_REPOSITORY_ID,
    author: str = "alice",
    labels: list[str] | None = None,
) -> dict[str, object]:
    return {
        "number": PR_NUMBER,
        "state": state,
        "draft": draft,
        "user": {"login": author},
        "labels": [{"name": name} for name in (labels or [])],
        "head": {
            "sha": head_sha,
            "repo": {
                "id": head_repository_id,
                "full_name": head_repository,
            },
        },
        "base": {
            "repo": {
                "id": HEAD_REPOSITORY_ID,
                "full_name": REPOSITORY,
            }
        },
    }


def commit_linked_pr(
    *,
    number: int = PR_NUMBER,
    state: str = "open",
    head_sha: str = HEAD_SHA,
    head_ref: str = "feature/walkthrough",
    head_repository: str = HEAD_REPOSITORY,
    head_repository_id: int = HEAD_REPOSITORY_ID,
    base_repository: str = REPOSITORY,
) -> dict[str, object]:
    return {
        "number": number,
        "state": state,
        "head": {
            "sha": head_sha,
            "ref": head_ref,
            "repo": {
                "id": head_repository_id,
                "full_name": head_repository,
            },
        },
        "base": {
            "repo": {
                "id": HEAD_REPOSITORY_ID,
                "full_name": base_repository,
            }
        },
    }


def generation_job(
    *,
    job_id: int = SOURCE_JOB_ID,
    run_id: int = SOURCE_RUN_ID,
    conclusion: str = "failure",
    status: str = "completed",
    step_conclusions: dict[str, str] | None = None,
) -> dict[str, object]:
    conclusions = {
        "Checkout trusted workflow": "success",
        "Verify live eligibility on rerun": "skipped",
        "Fetch trusted and PR history": "success",
        "Prepare trusted walkthrough context": "success",
        "Install OpenCode": "success",
        "Run OpenCode walkthrough": "cancelled",
        "Stage walkthrough artifact": "skipped",
        "Upload walkthrough artifact": "skipped",
        "Report walkthrough generation outcome": "skipped",
    }
    conclusions.update(step_conclusions or {})
    return {
        "id": job_id,
        "run_id": run_id,
        "run_attempt": 1,
        "name": "pr-walkthrough-generate",
        "status": status,
        "conclusion": conclusion,
        "steps": [
            {
                "name": name,
                "status": "completed",
                "conclusion": step_conclusion,
            }
            for name, step_conclusion in conclusions.items()
        ],
    }


def jobs_response(run_id: int = SOURCE_RUN_ID, jobs: list[dict[str, object]] | None = None) -> dict[str, object]:
    selected = jobs if jobs is not None else [generation_job(run_id=run_id)]
    return {"total_count": len(selected), "jobs": selected}


def workflow_runs(runs: list[dict[str, object]] | None = None) -> dict[str, object]:
    selected = runs or []
    return {"total_count": len(selected), "workflow_runs": selected}


def newer_run(
    *,
    run_id: int,
    head_sha: str = HEAD_SHA,
    head_repository: str = HEAD_REPOSITORY,
    head_repository_id: int = HEAD_REPOSITORY_ID,
    pull_requests: list[dict[str, object]] | None = None,
    status: str = "in_progress",
    conclusion: object = None,
    run_attempt: int = 1,
) -> dict[str, object]:
    return {
        "id": run_id,
        "workflow_id": WORKFLOW_ID,
        "path": ".github/workflows/pr-walkthrough.yml",
        "event": "pull_request_target",
        "status": status,
        "conclusion": conclusion,
        "run_attempt": run_attempt,
        "head_sha": head_sha,
        "head_branch": "feature/walkthrough",
        "head_repository": {
            "id": head_repository_id,
            "full_name": head_repository,
        },
        "repository": {"id": HEAD_REPOSITORY_ID, "full_name": REPOSITORY},
        "pull_requests": (
            pull_requests
            if pull_requests is not None
            else [{"number": PR_NUMBER}]
        ),
    }


class PRWalkthroughRecoveryTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp_dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp_dir.cleanup)
        self.tmp = Path(self.tmp_dir.name)
        self.fake = FakeGitHub()
        self.server = RecoveryServer(self.fake)
        self.addCleanup(self.server.close)
        self.summary = self.tmp / "step-summary.md"
        self.fake.route(
            "POST",
            f"/repos/{REPOSITORY}/actions/jobs/{SOURCE_JOB_ID}/rerun",
            {"status": 201, "json": None},
        )

    def client(self) -> object:
        return recovery.GitHubClient(token=TOKEN, api_url=self.server.url, timeout=3)

    def register(
        self,
        *,
        run: object | None = None,
        pr: object | None = None,
        jobs: object | None = None,
        runs: object | None = None,
    ) -> None:
        run_value = run if run is not None else source_run()
        pr_value = pr if pr is not None else live_pr()
        jobs_value = jobs if jobs is not None else jobs_response()
        runs_value = runs if runs is not None else workflow_runs()
        run_id = SOURCE_RUN_ID
        if isinstance(run_value, dict) and isinstance(run_value.get("id"), int):
            run_id = int(run_value["id"])
        for method, path, value in (
            ("GET", f"/repos/{REPOSITORY}/actions/runs/{run_id}", run_value),
            (
                "GET",
                f"/repos/{REPOSITORY}/actions/runs/{run_id}/attempts/1/jobs",
                jobs_value,
            ),
            ("GET", f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}", pr_value),
            (
                "GET",
                f"/repos/{REPOSITORY}/actions/workflows/{WORKFLOW_ID}/runs",
                runs_value,
            ),
        ):
            if isinstance(value, list):
                self.fake.route(method, path, *value)
            else:
                self.fake.route(method, path, value)
        self.fake.route(
            "GET",
            f"/repos/{REPOSITORY}/commits/{HEAD_SHA}/pulls",
            [],
        )

    def invoke_recover(
        self,
        *,
        enabled: str = "true",
        allowlist: str = "",
        summary: Path | None = None,
    ) -> tuple[int, str]:
        target = self.summary if summary is None else summary
        target.unlink(missing_ok=True)
        code = recovery.recover(
            self.client(),
            repository=REPOSITORY,
            source_run_id=SOURCE_RUN_ID,
            enabled=enabled,
            allowlist=allowlist,
            summary_path=target,
        )
        text = target.read_text(encoding="utf-8") if target.exists() else ""
        return code, text

    def invoke_verify(self, **overrides: object) -> tuple[int, str]:
        values: dict[str, object] = {
            "repository": REPOSITORY,
            "pr_number": PR_NUMBER,
            "head_sha": HEAD_SHA,
            "head_repository": HEAD_REPOSITORY,
            "enabled": "true",
            "allowlist": "",
            "summary_path": self.summary,
        }
        values.update(overrides)
        self.summary.unlink(missing_ok=True)
        code = recovery.verify_live(self.client(), **values)
        text = self.summary.read_text(encoding="utf-8") if self.summary.exists() else ""
        return code, text

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.1
    def test_recovers_incident_interruption_with_one_job_rerun(self) -> None:
        self.register()

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn(f"Source run: {SOURCE_RUN_ID}", summary)
        self.assertIn("Attempt: 1", summary)
        self.assertIn("Result: dispatched", summary)
        self.assertIn(f"Job: {SOURCE_JOB_ID}", summary)
        self.assertEqual(self.fake.post_count(), 1)
        posts = [
            (method, path)
            for method, path, _ in self.fake.requests
            if method == "POST"
        ]
        self.assertEqual(
            posts,
            [("POST", f"/repos/{REPOSITORY}/actions/jobs/{SOURCE_JOB_ID}/rerun")],
        )
        self.assertEqual(
            sum(
                1
                for method, path, _ in self.fake.requests
                if method == "GET"
                and path == f"/repos/{REPOSITORY}/actions/runs/{SOURCE_RUN_ID}"
            ),
            2,
        )
        self.assertEqual(
            sum(
                1
                for method, path, _ in self.fake.requests
                if method == "GET"
                and path == f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}"
            ),
            2,
        )
        self.assertNotIn(TOKEN, summary)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_rejects_old_generation_signature_without_live_eligibility_step(self) -> None:
        job = generation_job()
        job["steps"] = [
            step
            for step in job["steps"]
            if step["name"] != "Verify live eligibility on rerun"
        ]
        self.register(jobs=jobs_response(jobs=[job]))

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn(
            "missing generation job step: Verify live eligibility on rerun",
            summary,
        )
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_rejects_live_eligibility_step_that_ran_on_first_attempt(self) -> None:
        self.register(
            jobs=jobs_response(
                jobs=[
                    generation_job(
                        step_conclusions={
                            "Verify live eligibility on rerun": "success"
                        }
                    )
                ]
            )
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn(
            "step signature mismatch: Verify live eligibility on rerun concluded success",
            summary,
        )
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_skips_disabled_automation_without_api_requests(self) -> None:
        self.register()

        code, summary = self.invoke_recover(enabled="false")

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("disabled", summary.lower())
        self.assertEqual(self.fake.requests, [])

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_skips_denied_source_states_and_signatures(self) -> None:
        cases: list[tuple[str, dict[str, object]]] = [
            (
                "cancelled run",
                {
                    "run": source_run(conclusion="cancelled"),
                    "pr": live_pr(),
                    "jobs": jobs_response(),
                },
            ),
            (
                "handled model error",
                {
                    "run": source_run(conclusion="success"),
                    "pr": live_pr(),
                    "jobs": jobs_response(
                        jobs=[generation_job(conclusion="success")]
                    ),
                },
            ),
            (
                "failed install",
                {
                    "run": source_run(),
                    "pr": live_pr(),
                    "jobs": jobs_response(
                        jobs=[
                            generation_job(
                                step_conclusions={"Install OpenCode": "failure"}
                            )
                        ]
                    ),
                },
            ),
            (
                "failed publication",
                {
                    "run": source_run(),
                    "pr": live_pr(),
                    "jobs": jobs_response(
                        jobs=[
                            generation_job(conclusion="success"),
                            {
                                "id": 777,
                                "run_id": SOURCE_RUN_ID,
                                "run_attempt": 1,
                                "name": "pr-walkthrough-publish",
                                "status": "completed",
                                "conclusion": "failure",
                                "steps": [],
                            },
                        ]
                    ),
                },
            ),
            (
                "ambiguous linked pull request",
                {
                    "run": source_run(
                        pull_requests=[
                            {
                                "number": PR_NUMBER,
                                "head": {
                                    "sha": HEAD_SHA,
                                    "repo": {
                                        "id": HEAD_REPOSITORY_ID,
                                        "full_name": HEAD_REPOSITORY,
                                    },
                                },
                            },
                            {
                                "number": 43,
                                "head": {
                                    "sha": HEAD_SHA,
                                    "repo": {
                                        "id": HEAD_REPOSITORY_ID,
                                        "full_name": HEAD_REPOSITORY,
                                    },
                                },
                            },
                        ]
                    ),
                    "pr": live_pr(),
                    "jobs": jobs_response(),
                },
            ),
            (
                "missing linked pull request",
                {
                    "run": source_run(pull_requests=[]),
                    "pr": live_pr(),
                    "jobs": jobs_response(),
                },
            ),
            (
                "missing fork association",
                {
                    "run": source_run(head_repository=None),
                    "pr": live_pr(),
                    "jobs": jobs_response(),
                },
            ),
            (
                "stale head",
                {
                    "run": source_run(),
                    "pr": live_pr(head_sha="b" * 40),
                    "jobs": jobs_response(),
                },
            ),
            (
                "closed pull request",
                {
                    "run": source_run(),
                    "pr": live_pr(state="closed"),
                    "jobs": jobs_response(),
                },
            ),
            (
                "draft pull request",
                {
                    "run": source_run(),
                    "pr": live_pr(draft=True),
                    "jobs": jobs_response(),
                },
            ),
            (
                "malformed labels",
                {
                    "run": source_run(),
                    "pr": {**live_pr(), "labels": "safe-to-review"},
                    "jobs": jobs_response(),
                },
            ),
        ]
        for name, values in cases:
            with self.subTest(name=name):
                self.fake.routes.clear()
                self.fake.requests.clear()
                self.register(**values)
                self.fake.route(
                    "POST",
                    f"/repos/{REPOSITORY}/actions/jobs/{SOURCE_JOB_ID}/rerun",
                    {"status": 201, "json": None},
                )

                code, summary = self.invoke_recover()

                self.assertEqual(code, 0)
                self.assertIn("Result: skipped", summary)
                self.assertIn("reason:", summary.lower())
                self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.1
    def test_resolves_missing_run_association_from_exact_head_commit(self) -> None:
        self.register(run=source_run(pull_requests=[]))
        commits_path = f"/repos/{REPOSITORY}/commits/{HEAD_SHA}/pulls"
        self.fake.route(
            "GET",
            commits_path,
            [commit_linked_pr(state="open")],
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)
        commit_requests = [
            path
            for method, path, _ in self.fake.requests
            if method == "GET" and path == commits_path
        ]
        self.assertEqual(len(commit_requests), 2)
        requests = [(method, path) for method, path, _ in self.fake.requests]
        pull_request_path = f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}"
        first_commit = requests.index(("GET", commits_path))
        first_pull_request = requests.index(("GET", pull_request_path))
        self.assertLess(first_commit, first_pull_request)
        self.assertLess(
            first_pull_request,
            len(requests) - 1 - requests[::-1].index(("GET", commits_path)),
        )

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.1
    def test_recovers_fork_when_commit_association_is_empty(self) -> None:
        self.register(
            run=source_run(
                head_repository=FORK_REPOSITORY,
                head_repository_id=FORK_REPOSITORY_ID,
                pull_requests=[],
            ),
            pr=live_pr(
                head_repository=FORK_REPOSITORY,
                head_repository_id=FORK_REPOSITORY_ID,
                labels=["safe-to-review"],
            ),
        )
        pulls_path = f"/repos/{REPOSITORY}/pulls"
        self.fake.route(
            "GET",
            pulls_path,
            [
                commit_linked_pr(
                    head_repository=FORK_REPOSITORY,
                    head_repository_id=FORK_REPOSITORY_ID,
                )
            ],
        )

        code, summary = self.invoke_recover()
        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)
        queries = [
            parse_qs(query)
            for method, path, query in self.fake.requests
            if method == "GET" and path == pulls_path
        ]
        expected = {
            "state": ["all"],
            "head": ["contributor:feature/walkthrough"],
            "per_page": ["2"],
        }
        self.assertEqual(queries, [expected, expected])

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_rejects_unverified_fork_lookup_results(self) -> None:
        self.register(
            run=source_run(
                head_repository=FORK_REPOSITORY,
                head_repository_id=FORK_REPOSITORY_ID,
                pull_requests=[],
            )
        )
        for overrides, reason in (
            ({"base_repository": "other/kandev"}, "linked pull request base repository mismatch"),
            ({"head_ref": "feature/other"}, "linked pull request head ref mismatch"),
            ({"head_sha": "b" * 40}, "linked pull request head mismatch"),
        ):
            with self.subTest(reason=reason):
                self.fake.route(
                    "GET",
                    f"/repos/{REPOSITORY}/pulls",
                    [
                        commit_linked_pr(
                            head_repository=FORK_REPOSITORY,
                            head_repository_id=FORK_REPOSITORY_ID,
                            **overrides,
                        )
                    ],
                )
                code, summary = self.invoke_recover()
                self.assertEqual(code, 0)
                self.assertIn(reason, summary)
                self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_skips_ambiguous_or_mismatched_commit_associations(self) -> None:
        commits_path = f"/repos/{REPOSITORY}/commits/{HEAD_SHA}/pulls"
        cases = (
            (
                "ambiguous",
                [commit_linked_pr(), commit_linked_pr(number=43)],
                "ambiguous linked pull request",
            ),
            (
                "head mismatch",
                [commit_linked_pr(head_sha="b" * 40)],
                "linked pull request head mismatch",
            ),
            (
                "repository mismatch",
                [commit_linked_pr(head_repository_id=FORK_REPOSITORY_ID)],
                "linked pull request head repository mismatch",
            ),
            (
                "base repository mismatch",
                [commit_linked_pr(base_repository="other/kandev")],
                "linked pull request base repository mismatch",
            ),
            (
                "malformed response",
                {"message": "not a list"},
                "malformed commit pull request association",
            ),
            (
                "malformed entry",
                [{"number": PR_NUMBER}],
                "malformed linked pull request",
            ),
        )
        for name, response, expected_reason in cases:
            with self.subTest(name=name):
                self.fake.routes.clear()
                self.fake.requests.clear()
                self.register(run=source_run(pull_requests=[]))
                self.fake.route("GET", commits_path, response)
                self.fake.route(
                    "POST",
                    f"/repos/{REPOSITORY}/actions/jobs/{SOURCE_JOB_ID}/rerun",
                    {"status": 201, "json": None},
                )

                code, summary = self.invoke_recover()

                self.assertEqual(code, 0)
                self.assertIn("Result: skipped", summary)
                self.assertIn(expected_reason, summary)
                self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_live_approval_matches_labels_and_allowlist_case_insensitively(self) -> None:
        fork_run = source_run(
            head_repository=FORK_REPOSITORY,
            head_repository_id=FORK_REPOSITORY_ID,
        )
        fork_pr = live_pr(
            head_repository=FORK_REPOSITORY,
            head_repository_id=FORK_REPOSITORY_ID,
            labels=["Safe-To-Review"],
        )
        self.register(run=fork_run, pr=fork_pr)

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)

        self.fake.routes.clear()
        self.fake.requests.clear()
        self.register(
            run=fork_run,
            pr=live_pr(
                head_repository=FORK_REPOSITORY,
                head_repository_id=FORK_REPOSITORY_ID,
                labels=[],
            ),
        )
        self.fake.route(
            "POST",
            f"/repos/{REPOSITORY}/actions/jobs/{SOURCE_JOB_ID}/rerun",
            {"status": 201, "json": None},
        )

        code, summary = self.invoke_recover(allowlist=json.dumps(["ALICE"]))

        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)

        self.fake.route("GET", f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}", fork_pr)
        code, summary = self.invoke_verify(head_repository=FORK_REPOSITORY)
        self.assertEqual(code, 0)
        self.assertIn("Result: eligible", summary)

        self.fake.route(
            "GET",
            f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}",
            live_pr(
                head_repository=FORK_REPOSITORY,
                head_repository_id=FORK_REPOSITORY_ID,
                author="alice",
                labels=[],
            ),
        )
        code, summary = self.invoke_verify(
            head_repository=FORK_REPOSITORY,
            allowlist=json.dumps(["Alice"]),
        )
        self.assertEqual(code, 0)
        self.assertIn("Result: eligible", summary)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_skips_unauthorized_fork_and_accepts_label_or_allowlist(self) -> None:
        run = source_run(
            head_repository=FORK_REPOSITORY,
            head_repository_id=FORK_REPOSITORY_ID,
        )
        pr = live_pr(
            head_repository=FORK_REPOSITORY,
            head_repository_id=FORK_REPOSITORY_ID,
        )
        self.register(run=run, pr=pr)

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("approval", summary.lower())
        self.assertEqual(self.fake.post_count(), 0)

        for labels, allowlist in (
            (["safe-to-review"], ""),
            ([], json.dumps(["alice"])),
        ):
            with self.subTest(labels=labels, allowlist=allowlist):
                self.fake.routes.clear()
                self.fake.requests.clear()
                self.register(
                    run=run,
                    pr=live_pr(
                        head_repository=FORK_REPOSITORY,
                        head_repository_id=FORK_REPOSITORY_ID,
                        labels=labels,
                    ),
                )
                self.fake.route(
                    "POST",
                    f"/repos/{REPOSITORY}/actions/jobs/{SOURCE_JOB_ID}/rerun",
                    {"status": 201, "json": None},
                )

                code, summary = self.invoke_recover(allowlist=allowlist)

                self.assertEqual(code, 0)
                self.assertIn("Result: dispatched", summary)
                self.assertEqual(self.fake.post_count(), 1)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_refreshes_authorization_immediately_before_dispatch(self) -> None:
        fork_run = source_run(
            head_repository=FORK_REPOSITORY,
            head_repository_id=FORK_REPOSITORY_ID,
        )
        approved_pr = live_pr(
            head_repository=FORK_REPOSITORY,
            head_repository_id=FORK_REPOSITORY_ID,
            labels=["safe-to-review"],
        )
        revoked_pr = live_pr(
            head_repository=FORK_REPOSITORY,
            head_repository_id=FORK_REPOSITORY_ID,
            labels=[],
        )
        self.register(run=fork_run, pr=[approved_pr, revoked_pr])

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("approval", summary.lower())
        self.assertEqual(self.fake.post_count(), 0)
        pr_gets = [
            1
            for method, path, _ in self.fake.requests
            if method == "GET"
            and path == f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}"
        ]
        self.assertEqual(len(pr_gets), 2)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_refreshes_attempt_state_immediately_before_dispatch(self) -> None:
        self.register(run=[source_run(), source_run(run_attempt=2)])

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("attempt", summary.lower())
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_skips_superseded_work_for_a_newer_eligible_run(self) -> None:
        self.register(
            runs=workflow_runs([newer_run(run_id=SOURCE_RUN_ID + 10)])
        )
        self.fake.route(
            "GET",
            f"/repos/{REPOSITORY}/actions/runs/{SOURCE_RUN_ID + 10}/attempts/1/jobs",
            jobs_response(
                run_id=SOURCE_RUN_ID + 10,
                jobs=[
                    {
                        "id": 9001,
                        "run_id": SOURCE_RUN_ID + 10,
                        "run_attempt": 1,
                        "name": "pr-walkthrough-generate",
                        "status": "in_progress",
                        "conclusion": None,
                    }
                ],
            ),
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("newer", summary.lower())
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_resolves_empty_newer_association_and_checks_generation_job(self) -> None:
        self.register(
            run=source_run(pull_requests=[]),
            runs=workflow_runs(
                [newer_run(run_id=SOURCE_RUN_ID + 10, pull_requests=[])]
            ),
        )
        commits_path = f"/repos/{REPOSITORY}/commits/{HEAD_SHA}/pulls"
        self.fake.route("GET", commits_path, [commit_linked_pr()])
        newer_jobs_path = (
            f"/repos/{REPOSITORY}/actions/runs/{SOURCE_RUN_ID + 10}/attempts/1/jobs"
        )
        self.fake.route(
            "GET",
            newer_jobs_path,
            jobs_response(
                run_id=SOURCE_RUN_ID + 10,
                jobs=[
                    {
                        "id": 9001,
                        "run_id": SOURCE_RUN_ID + 10,
                        "run_attempt": 1,
                        "name": "pr-walkthrough-generate",
                        "status": "in_progress",
                        "conclusion": None,
                    }
                ],
            ),
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("superseded by newer run", summary)
        self.assertEqual(self.fake.post_count(), 0)
        requests = [
            path for method, path, _ in self.fake.requests if method == "GET"
        ]
        self.assertIn(newer_jobs_path, requests)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_empty_newer_association_with_skipped_job_still_dispatches(self) -> None:
        self.register(
            run=source_run(pull_requests=[]),
            runs=workflow_runs(
                [newer_run(run_id=SOURCE_RUN_ID + 10, pull_requests=[])]
            ),
        )
        commits_path = f"/repos/{REPOSITORY}/commits/{HEAD_SHA}/pulls"
        self.fake.route("GET", commits_path, [commit_linked_pr()])
        newer_jobs_path = (
            f"/repos/{REPOSITORY}/actions/runs/{SOURCE_RUN_ID + 10}/attempts/1/jobs"
        )
        self.fake.route(
            "GET",
            newer_jobs_path,
            jobs_response(
                run_id=SOURCE_RUN_ID + 10,
                jobs=[
                    generation_job(
                        job_id=9001,
                        run_id=SOURCE_RUN_ID + 10,
                        status="completed",
                        conclusion="skipped",
                    )
                ],
            ),
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)
        requests = [
            path for method, path, _ in self.fake.requests if method == "GET"
        ]
        self.assertIn(newer_jobs_path, requests)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_refreshed_ambiguous_source_association_skips_dispatch(self) -> None:
        initial = source_run()
        refreshed = source_run(
            pull_requests=[
                commit_linked_pr(),
                commit_linked_pr(number=43),
            ]
        )
        self.register(run=[initial, refreshed])

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("ambiguous linked pull request", summary)
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_refreshed_changed_source_association_skips_dispatch(self) -> None:
        self.register(
            run=[
                source_run(),
                source_run(pull_requests=[commit_linked_pr(number=43)]),
            ]
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("pull request", summary.lower())
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_refreshed_changed_source_head_skips_dispatch(self) -> None:
        self.register(
            run=[
                source_run(),
                source_run(head_sha="b" * 40),
            ]
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("head", summary.lower())
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_ignores_newer_in_progress_run_with_skipped_generation_job(self) -> None:
        self.register(
            runs=workflow_runs([newer_run(run_id=SOURCE_RUN_ID + 10)])
        )
        self.fake.route(
            "GET",
            f"/repos/{REPOSITORY}/actions/runs/{SOURCE_RUN_ID + 10}/attempts/1/jobs",
            jobs_response(
                run_id=SOURCE_RUN_ID + 10,
                jobs=[
                    generation_job(
                        job_id=9001,
                        run_id=SOURCE_RUN_ID + 10,
                        status="completed",
                        conclusion="skipped",
                    )
                ],
            ),
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.1
    def test_bounds_large_run_history_after_reaching_source_run(self) -> None:
        runs_path = f"/repos/{REPOSITORY}/actions/workflows/{WORKFLOW_ID}/runs"
        first_page = [{"id": SOURCE_RUN_ID}] + [
            {"id": SOURCE_RUN_ID - offset} for offset in range(1, 100)
        ]
        self.register(runs={"total_count": 2500, "workflow_runs": first_page})
        self.fake.route(
            "GET",
            runs_path,
            {"total_count": 2500, "workflow_runs": first_page},
            {"total_count": 2500, "workflow_runs": []},
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)
        requests = [
            (path, query)
            for method, path, query in self.fake.requests
            if method == "GET" and path == runs_path
        ]
        self.assertEqual(len(requests), 1)
        _, query = requests[0]
        params = parse_qs(query)
        self.assertEqual(params["page"], ["1"])
        self.assertEqual(params["event"], ["pull_request_target"])
        self.assertEqual(params["created"], [">=2026-12-15T00:00:00Z"])

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_large_run_history_detects_newer_eligible_run(self) -> None:
        runs_path = f"/repos/{REPOSITORY}/actions/workflows/{WORKFLOW_ID}/runs"
        first_page = [
            newer_run(run_id=SOURCE_RUN_ID + 10),
            {"id": SOURCE_RUN_ID},
            *[
                {"id": SOURCE_RUN_ID - offset}
                for offset in range(1, 99)
            ],
        ]
        self.register(runs={"total_count": 2500, "workflow_runs": first_page})
        self.fake.route(
            "GET",
            f"/repos/{REPOSITORY}/actions/runs/{SOURCE_RUN_ID + 10}/attempts/1/jobs",
            jobs_response(
                run_id=SOURCE_RUN_ID + 10,
                jobs=[
                    {
                        "id": 9001,
                        "run_id": SOURCE_RUN_ID + 10,
                        "run_attempt": 1,
                        "name": "pr-walkthrough-generate",
                        "status": "in_progress",
                        "conclusion": None,
                    }
                ],
            ),
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("superseded by newer run", summary)
        self.assertEqual(self.fake.post_count(), 0)
        requests = [
            (path, query)
            for method, path, query in self.fake.requests
            if method == "GET" and path == runs_path
        ]
        self.assertEqual(len(requests), 1)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.1
    def test_large_run_history_reaches_source_on_later_page(self) -> None:
        runs_path = f"/repos/{REPOSITORY}/actions/workflows/{WORKFLOW_ID}/runs"
        first_page = [
            newer_run(
                run_id=SOURCE_RUN_ID + 1000 - index,
                pull_requests=[{"number": 43}],
            )
            for index in range(100)
        ]
        second_page = [{"id": SOURCE_RUN_ID}] + [
            {"id": SOURCE_RUN_ID - offset} for offset in range(1, 100)
        ]
        self.register(runs={"total_count": 2500, "workflow_runs": first_page})
        self.fake.route(
            "GET",
            runs_path,
            {"total_count": 2500, "workflow_runs": first_page},
            {"total_count": 2500, "workflow_runs": second_page},
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)
        requests = [
            (path, query)
            for method, path, query in self.fake.requests
            if method == "GET" and path == runs_path
        ]
        self.assertEqual(len(requests), 2)
        self.assertEqual(
            [parse_qs(query)["page"][0] for _, query in requests],
            ["1", "2"],
        )

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_ignores_newer_ineligible_or_unrelated_runs(self) -> None:
        self.register(
            runs=workflow_runs(
                [
                    newer_run(
                        run_id=SOURCE_RUN_ID + 5,
                        head_sha="b" * 40,
                        pull_requests=[],
                    ),
                    newer_run(
                        run_id=SOURCE_RUN_ID + 10,
                        status="completed",
                        conclusion="success",
                        run_attempt=1,
                    ),
                ]
            )
        )
        self.fake.route(
            "GET",
            f"/repos/{REPOSITORY}/actions/runs/{SOURCE_RUN_ID + 10}/attempts/1/jobs",
            jobs_response(
                run_id=SOURCE_RUN_ID + 10,
                jobs=[generation_job(run_id=SOURCE_RUN_ID + 10, conclusion="skipped")],
            ),
        )

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: dispatched", summary)
        self.assertEqual(self.fake.post_count(), 1)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_duplicate_delivery_after_successful_rerun_does_not_post_again(self) -> None:
        state = {"round": 0}

        def run_response(_request: object) -> dict[str, object]:
            if state["round"] == 0:
                return {"status": 200, "json": source_run()}
            return {"status": 200, "json": source_run(run_attempt=2)}

        def rerun_response(_request: object) -> dict[str, object]:
            state["round"] += 1
            return {"status": 201, "json": None}

        self.register(run=run_response)
        self.fake.route(
            "POST",
            f"/repos/{REPOSITORY}/actions/jobs/{SOURCE_JOB_ID}/rerun",
            rerun_response,
        )

        first_code, first_summary = self.invoke_recover()
        self.assertEqual(first_code, 0)
        self.assertIn("Result: dispatched", first_summary)
        self.assertEqual(self.fake.post_count(), 1)

        state["round"] = 1
        second_code, second_summary = self.invoke_recover()
        self.assertEqual(second_code, 0)
        self.assertIn("Result: skipped", second_summary)
        self.assertEqual(self.fake.post_count(), 1)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_manual_rerun_second_attempt_is_not_dispatched_again(self) -> None:
        self.register(run=source_run(run_attempt=2))

        code, summary = self.invoke_recover()

        self.assertEqual(code, 0)
        self.assertIn("Result: skipped", summary)
        self.assertIn("attempt", summary.lower())
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_lost_rerun_response_fails_visibly_without_a_second_post(self) -> None:
        self.fake.route(
            "POST",
            f"/repos/{REPOSITORY}/actions/jobs/{SOURCE_JOB_ID}/rerun",
            {"drop": True},
        )
        self.register()

        code, summary = self.invoke_recover()

        self.assertNotEqual(code, 0)
        self.assertIn("Result: failed", summary)
        self.assertIn("GitHub API", summary)
        self.assertNotIn(TOKEN, summary)
        self.assertEqual(self.fake.post_count(), 1)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_api_failure_is_summarized_without_payload_or_token(self) -> None:
        self.register(
            run={
                "status": 500,
                "json": {"message": f"leaked payload and {TOKEN}"},
            }
        )

        code, summary = self.invoke_recover()

        self.assertNotEqual(code, 0)
        self.assertIn("Result: failed", summary)
        self.assertIn("HTTP 500", summary)
        self.assertNotIn(TOKEN, summary)
        self.assertNotIn("leaked payload", summary)
        self.assertEqual(self.fake.post_count(), 0)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.1
    def test_cli_reads_trusted_environment_and_writes_step_summary(self) -> None:
        self.register()
        env = {
            "GH_TOKEN": TOKEN,
            "GITHUB_API_URL": self.server.url,
            "GITHUB_REPOSITORY": REPOSITORY,
            "SOURCE_RUN_ID": str(SOURCE_RUN_ID),
            "PR_WALKTHROUGH_ENABLED": "true",
            "CLAUDE_REVIEW_ALLOWLIST": "",
            "GITHUB_STEP_SUMMARY": str(self.summary),
        }
        stdout = io.StringIO()
        stderr = io.StringIO()
        with (
            mock_patch_env(env),
            contextlib.redirect_stdout(stdout),
            contextlib.redirect_stderr(stderr),
        ):
            code = recovery.main([])

        self.assertEqual(code, 0)
        summary = self.summary.read_text(encoding="utf-8")
        self.assertIn("Result: dispatched", summary)
        combined = summary + stdout.getvalue() + stderr.getvalue()
        self.assertNotIn(TOKEN, combined)
        self.assertEqual(self.fake.post_count(), 1)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_verify_live_accepts_eligible_pr_and_denies_revoked_access(self) -> None:
        self.fake.route("GET", f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}", live_pr())

        code, summary = self.invoke_verify()

        self.assertEqual(code, 0)
        self.assertIn("Result: eligible", summary)
        self.assertEqual(self.fake.post_count(), 0)

        fork_pr = live_pr(
            head_repository=FORK_REPOSITORY,
            head_repository_id=FORK_REPOSITORY_ID,
            labels=[],
        )
        self.fake.route("GET", f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}", fork_pr)
        code, summary = self.invoke_verify(
            head_repository=FORK_REPOSITORY,
        )
        self.assertNotEqual(code, 0)
        self.assertIn("Result: denied", summary)
        self.assertIn("approval", summary.lower())

        self.fake.route(
            "GET",
            f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}",
            live_pr(head_repository=FORK_REPOSITORY, labels=["safe-to-review"]),
        )
        code, summary = self.invoke_verify(
            head_repository=FORK_REPOSITORY,
        )
        self.assertEqual(code, 0)
        self.assertIn("Result: eligible", summary)

        self.fake.route(
            "GET",
            f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}",
            live_pr(head_repository=FORK_REPOSITORY),
        )
        code, summary = self.invoke_verify(
            head_repository=FORK_REPOSITORY,
            allowlist=json.dumps(["alice"]),
        )
        self.assertEqual(code, 0)
        self.assertIn("Result: eligible", summary)

    # @covers AC-CI-WALKTHROUGH-RECOVERY-001.2
    def test_verify_live_denies_stale_head_draft_closed_and_bad_allowlist(self) -> None:
        cases: list[tuple[str, dict[str, object]]] = [
            ("stale head", {"pr": live_pr(head_sha="b" * 40)}),
            ("draft", {"pr": live_pr(draft=True)}),
            ("closed", {"pr": live_pr(state="closed")}),
            (
                "fork stale head",
                {
                    "pr": live_pr(
                        head_repository=FORK_REPOSITORY,
                        head_repository_id=FORK_REPOSITORY_ID,
                        labels=["safe-to-review"],
                        head_sha="b" * 40,
                    ),
                    "kwargs": {"head_repository": FORK_REPOSITORY},
                },
            ),
            (
                "fork malformed allowlist",
                {
                    "pr": live_pr(
                        head_repository=FORK_REPOSITORY,
                        head_repository_id=FORK_REPOSITORY_ID,
                    ),
                    "kwargs": {
                        "head_repository": FORK_REPOSITORY,
                        "allowlist": "not-json",
                    },
                },
            ),
        ]
        for name, case in cases:
            with self.subTest(name=name):
                self.fake.routes.clear()
                self.fake.requests.clear()
                self.fake.route(
                    "GET",
                    f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}",
                    case["pr"],
                )

                code, summary = self.invoke_verify(**case.get("kwargs", {}))

                self.assertNotEqual(code, 0)
                self.assertIn("Result: denied", summary)
                self.assertEqual(self.fake.post_count(), 0)


class EnvPatch:
    def __init__(self, values: dict[str, str]) -> None:
        self.values = values
        self.saved: dict[str, str | None] = {}

    def __enter__(self) -> None:
        for key, value in self.values.items():
            self.saved[key] = os.environ.get(key)
            os.environ[key] = value

    def __exit__(self, *_exc: object) -> None:
        for key, value in self.saved.items():
            if value is None:
                os.environ.pop(key, None)
            else:
                os.environ[key] = value


def mock_patch_env(values: dict[str, str]) -> EnvPatch:
    return EnvPatch(values)


if __name__ == "__main__":
    unittest.main()
