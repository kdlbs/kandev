#!/usr/bin/env python3
"""Contract tests for exact-head Full CI Gate evidence reconciliation."""

import copy
import contextlib
import hashlib
import http.client
import importlib.util
import io
import json
import os
import sys
import tempfile
import unittest
import urllib.error
from datetime import datetime, timezone
from unittest.mock import patch
import yaml

from pathlib import Path


SPEC = importlib.util.spec_from_file_location(
    "full_ci_gate", Path(__file__).with_name("full-ci-gate.py")
)
if SPEC is None or SPEC.loader is None:
    raise RuntimeError("could not load full-ci-gate.py")
MODULE = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = MODULE
SPEC.loader.exec_module(MODULE)

HEAD_A = "a" * 40
HEAD_B = "b" * 40
MERGE_A = "c" * 40
MERGE_B = "d" * 40
GROUP = "e" * 40
BASE_A = "f" * 40
BASE_B = "9" * 40
BASE_REPO_ID = 202
TRUSTED_WORKFLOW_ID = 900
FULL_CI_CALL_JOBS = (
    "Backend full suite",
    "Frontend full suite",
    "E2E full suite",
    "SSO full suite",
)
FULL_CI_CHILD_VERDICTS = (
    "Backend full suite / Backend suite verdict",
    "Frontend full suite / Frontend suite verdict",
    "E2E full suite / E2E suite verdict",
    "SSO full suite / SSO suite verdict",
)

LEGACY_CHECK_FIXTURE = (
    ("backend-tests.yml", "Run Backend Tests"),
    ("frontend-tests.yml", "Frontend Tests Passed"),
    ("e2e-tests.yml", "E2E Tests Passed"),
    ("architecture-lint.yml", "Architecture boundaries do not regress"),
    ("lint-action-pinning.yml", "All action refs are SHA-pinned"),
    ("lint-harness-files.yml", "Harness files pass lint"),
)
DIRECT_CHECK_FIXTURE = (
    ("backend-tests.yml", "Backend quick checks"),
    ("frontend-tests.yml", "Frontend quick checks"),
    ("e2e-tests.yml", "E2E quick checks"),
    *LEGACY_CHECK_FIXTURE[3:],
)


def pull(head=HEAD_A, merge=MERGE_A, repo_id=101, base=BASE_A, number=42):
    return {
        "number": number,
        "user": {"id": 1, "login": "contributor"},
        "state": "open",
        "base": {"ref": "main", "sha": base, "repo": {"id": BASE_REPO_ID, "full_name": "kdlbs/kandev"}},
        "head": {
            "sha": head,
            "ref": "topic",
            "repo": {"id": repo_id, "name": "kandev", "url": "https://api.github.com/repos/contributor/kandev"},
        },
        "merge_commit_sha": merge,
        "changed_files": 0,
        "html_url": "https://github.com/kdlbs/kandev/pull/42",
    }


def run(workflow, tested_sha, event="pull_request", status="completed", conclusion="success", number=42, head=HEAD_A, repo_id=101, run_id=1, path=None, association_head=None, base=BASE_A, workflow_id=TRUSTED_WORKFLOW_ID):
    run_head_sha = head if event == "pull_request" else tested_sha
    return {
        "id": run_id,
        "path": path or f".github/workflows/{workflow}",
        "workflow_id": workflow_id,
        "head_sha": run_head_sha,
        "head_repository": {"id": repo_id, "name": "kandev", "url": "https://api.github.com/repos/contributor/kandev"},
        "head_branch": "topic",
        "event": event,
        "status": status,
        "conclusion": conclusion,
        "created_at": f"2026-12-24T00:00:{run_id % 60:02}Z",
        "html_url": f"https://github.com/kdlbs/kandev/actions/runs/{run_id}",
        "pull_requests": [{
            "number": number,
            "head": {"sha": association_head or head, "ref": "topic", "repo": {"id": repo_id, "name": "kandev", "url": "https://api.github.com/repos/contributor/kandev"}},
            "base": {"ref": "main", "sha": base, "repo": {"id": BASE_REPO_ID}},
        }] if event == "pull_request" else [],
    }


def job(name, conclusion="success", status="completed", head_sha=HEAD_A, tested_sha=MERGE_A, revision_conclusion="success"):
    steps = [{
        "name": f"{MODULE.CANDIDATE_REVISION_STEP_PREFIX}{tested_sha}",
        "status": "completed",
        "conclusion": revision_conclusion,
    }]
    if name == MODULE.FULL_CI_ADMITTED_JOB:
        steps.append({
            "name": f"Verify workflow definition revision {tested_sha}",
            "status": "completed",
            "conclusion": "success",
        })
    if name == "Run Backend Tests":
        steps.append({
            "name": "Verify backend and applicable SSO verdicts",
            "status": "completed",
            "conclusion": "success",
        })
    return {
        "name": name,
        "status": status,
        "conclusion": conclusion,
        "head_sha": head_sha,
        "steps": steps,
    }


def skipped_job(name, head_sha=HEAD_A):
    return {
        "name": name,
        "status": "completed",
        "conclusion": "skipped",
        "head_sha": head_sha,
        "steps": [],
    }


def pull_review(review_id, reviewer_id, login, state, submitted_at):
    return {
        "id": review_id,
        "user": {"id": reviewer_id, "login": login, "type": "User"},
        "author_association": "MEMBER",
        "state": state,
        "commit_id": HEAD_A,
        "submitted_at": submitted_at,
    }


def review_signal_run():
    return {
        "id": 77,
        "path": ".github/workflows/full-ci-review-signal.yml",
        "workflow_id": TRUSTED_WORKFLOW_ID,
        "head_sha": BASE_A,
        "head_branch": "main",
        "event": "pull_request_review",
        "status": "completed",
        "conclusion": "success",
        "repository": {"full_name": "kdlbs/kandev"},
        "pull_requests": [],
    }


def review_signal_association(number=42):
    return run("backend-tests.yml", MERGE_A, number=number)["pull_requests"][0]


class FakeApi:
    def __init__(self, pull_requests=None, runs=None, jobs=None, pull_files=None):
        self.pull_requests = list(pull_requests or [pull()])
        self.runs = runs or {}
        self.jobs = jobs or {}
        self.pull_files = list(pull_files or [])
        self.pull_reviews = []
        self.repository = "kdlbs/kandev"
        self.statuses = []
        self.cancelled_runs = []
        self.pull_reads = 0
        self.commits = {}
        self.file_blobs = {}
        self.file_contents = {}

    def get_pull(self, number):
        self.pull_reads += 1
        index = min(self.pull_reads - 1, len(self.pull_requests) - 1)
        value = copy.deepcopy(self.pull_requests[index])
        if value["number"] != number:
            raise AssertionError("unexpected pull request number")
        return value

    def list_open_pulls(self, owner, branch):
        return [
            copy.deepcopy(value)
            for value in self.pull_requests
            if value.get("state") == "open" and value["head"].get("ref") == branch
            and (value["head"]["repo"].get("owner") or {}).get("login") == owner
        ]

    def list_pull_requests_for_commit(self, sha):
        return [
            copy.deepcopy(value)
            for value in self.pull_requests
            if value.get("head", {}).get("sha") == sha or value.get("merge_commit_sha") == sha
        ]

    def get_workflow_id(self, workflow):
        return TRUSTED_WORKFLOW_ID

    def get_commit(self, sha):
        return copy.deepcopy(self.commits[sha])

    def get_file_blob(self, path, ref):
        return copy.deepcopy(self.file_blobs[(path, ref)])

    def get_file_content(self, path, ref):
        return self.file_contents.get((path, ref), "")

    def list_pull_request_files(self, number):
        return copy.deepcopy(self.pull_files)

    def list_pull_request_reviews(self, number):
        return copy.deepcopy(self.pull_reviews)

    def list_workflow_runs(self, workflow, head_sha, event, branch=None):
        return [
            copy.deepcopy(value)
            for value in self.runs.get(workflow, [])
            if (head_sha is None or value.get("head_sha") == head_sha)
            and value.get("event") == event
            and (branch is None or value.get("head_branch") == branch)
        ]

    def list_jobs(self, run):
        return copy.deepcopy(self.jobs.get(run["id"], []))

    def list_statuses(self, sha):
        return [
            {
                "id": index + 1,
                "state": state,
                "context": MODULE.STATUS_CONTEXT,
                "description": description,
                "target_url": target_url,
            }
            for index, (status_sha, state, description, target_url) in enumerate(self.statuses)
            if status_sha == sha
        ]

    def create_status(self, sha, state, description, target_url):
        self.statuses.append((sha, state, description, target_url))

    def cancel_workflow_run(self, run_id):
        self.cancelled_runs.append(run_id)


MERGED_BASE = "27b524f6603d52a85a460ad5ed0b9e2627ca63c1"
MERGED_HEAD = "ad40e0528ce269b8b8d688a1e50d04971e1156c2"
MERGED_TEST_SHA = "fe0239f12f435b62c836cb120aca1816b766805e"
MERGED_COMMIT = "2fef380a708da78353166bbc3506bef989af61a0"
MERGED_TIME = "2026-12-27T11:24:39Z"
MERGED_RUNS = {
    "backend-tests.yml": 52096526200,
    "e2e-tests.yml": 52096525990,
}
MERGED_SOURCE_REPO = 1511982189
CANONICAL_REPO_ID = 1131388506


def merged_pull():
    value = pull(MERGED_HEAD, MERGED_COMMIT, repo_id=MERGED_SOURCE_REPO,
                 base=MERGED_BASE, number=6245)
    value.update(state="closed", closed_at=MERGED_TIME, merged=True, merged_at=MERGED_TIME)
    value["base"]["repo"]["id"] = CANONICAL_REPO_ID
    value["head"]["ref"] = "fix/session-target-delete-race"
    value["head"]["repo"].update(
        full_name="sakur35a/kandev", owner={"login": "sakur35a"}, name="kandev"
    )
    return value


def merged_run(workflow, run_id, status="in_progress", attempt=2):
    value = run(workflow, MERGED_TEST_SHA, status=status, conclusion=None,
                number=6245, head=MERGED_HEAD, repo_id=MERGED_SOURCE_REPO, run_id=run_id)
    value.update(
        repository={"id": CANONICAL_REPO_ID, "full_name": "kdlbs/kandev"},
        head_repository={"id": MERGED_SOURCE_REPO},
        head_branch="fix/session-target-delete-race",
        pull_requests=[],
        run_attempt=attempt,
        created_at="2026-12-27T10:40:00Z",
        run_started_at="2026-12-27T10:45:00Z",
    )
    return value


def merged_job(run_id, status="in_progress", labels=("ubuntu-latest",)):
    return {
        "id": run_id + 100,
        "name": "Detect relevant changes",
        "status": status,
        "conclusion": None,
        "runner_name": "GitHub Actions 1001128876",
        "runner_group_name": "GitHub Actions",
        "runner_group_id": 0,
        "labels": list(labels),
        "started_at": "2026-12-27T10:48:56Z",
        "steps": [{
            "name": f"{MODULE.CANDIDATE_REVISION_STEP_PREFIX}{MERGED_TEST_SHA}",
            "status": "completed",
            "conclusion": "success",
        }],
    }


class MergedCleanupApi(FakeApi):
    def __init__(self):
        self.current = merged_pull()
        super().__init__(pull_requests=[self.current])
        self.repository_id = CANONICAL_REPO_ID
        self.workflow_runs = {
            workflow: [merged_run(workflow, run_id)]
            for workflow, run_id in MERGED_RUNS.items()
        }
        self.workflow_ids = {
            workflow: index + 10 for index, workflow in enumerate(MERGED_RUNS)
        }
        for workflow, records in self.workflow_runs.items():
            records[0]["workflow_id"] = self.workflow_ids[workflow]
        self.attempt_jobs = {
            run_id: {2: [merged_job(run_id)]}
            for run_id in MERGED_RUNS.values()
        }
        self.latest_runs = {}
        self.open_source_pulls = []
        self.extra_commit_owners = []
        self.source_branch_sha = MERGED_HEAD
        self.source_repository = {
            "id": MERGED_SOURCE_REPO,
            "name": "kandev",
            "full_name": "sakur35a/kandev",
            "owner": {"login": "sakur35a"},
            "private": False,
            "archived": False,
        }
        self.commits = {
            MERGED_TEST_SHA: {
                "sha": MERGED_TEST_SHA,
                "parents": [{"sha": MERGED_BASE}, {"sha": MERGED_HEAD}],
                "commit": {"verification": {"verified": True, "reason": "valid"}},
            },
            MERGED_COMMIT: {"sha": MERGED_COMMIT, "parents": [{"sha": MERGED_BASE}]},
        }
        self.cancel_calls = []
        self.cancel_behaviors = {}
        self.job_read_calls = []
        self.blob_overrides = {}
        self.pending_readbacks = {}
        self.source_repository_error = None
        self.source_branch_error = None

    def get_workflow_id(self, workflow):
        return self.workflow_ids[workflow]

    def list_merged_cleanup_runs(self, workflow, branch, status):
        return [
            copy.deepcopy(item) for item in self.workflow_runs.get(workflow, [])
            if item.get("head_branch") == branch and item.get("status") == status
        ]

    def get_workflow_run(self, run_id):
        if run_id in self.pending_readbacks:
            remaining = self.pending_readbacks[run_id]
            if remaining:
                self.pending_readbacks[run_id] = remaining - 1
            else:
                del self.pending_readbacks[run_id]
                self.finish_cancellation(run_id)
        if run_id in self.latest_runs:
            return copy.deepcopy(self.latest_runs[run_id])
        return next(
            copy.deepcopy(item)
            for items in self.workflow_runs.values()
            for item in items if item["id"] == run_id
        )

    def list_jobs_for_attempt(self, run_id, attempt):
        self.job_read_calls.append((run_id, attempt))
        return copy.deepcopy(self.attempt_jobs.get(run_id, {}).get(attempt, []))

    def get_source_repository(self, repo_id):
        if self.source_repository_error is not None:
            raise self.source_repository_error
        if repo_id != MERGED_SOURCE_REPO:
            raise MODULE.GateError("unexpected source repository")
        return copy.deepcopy(self.source_repository)

    def get_source_branch_sha(self, owner, name, branch):
        if self.source_branch_error is not None:
            raise self.source_branch_error
        self.assert_source_locator(owner, name, branch)
        return self.source_branch_sha

    @staticmethod
    def assert_source_locator(owner, name, branch):
        if (owner, name, branch) != (
            "sakur35a", "kandev", "fix/session-target-delete-race"
        ):
            raise AssertionError("unexpected source branch locator")

    def list_open_pull_requests_for_head(self, owner, branch):
        return copy.deepcopy(self.open_source_pulls)

    def list_pull_requests_for_commit(self, sha):
        return super().list_pull_requests_for_commit(sha) + copy.deepcopy(
            self.extra_commit_owners
        )

    def get_commit(self, sha):
        return copy.deepcopy(self.commits[sha])

    def is_commit_on_main(self, sha):
        return sha == MERGED_COMMIT

    def get_commit_signature(self, sha):
        return {"isValid": True, "state": "VALID", "signer": {"login": "web-flow"}}

    def get_blob_id(self, path, sha):
        if sha != MERGED_TEST_SHA:
            raise MODULE.GateError("unexpected tested revision")
        if path in self.blob_overrides:
            return self.blob_overrides[path]
        return next(iter(MODULE.CLEANUP_SAFE_DEFINITION_BLOBS[path]))

    def expected_blob_mismatch(self, path):
        self.blob_overrides[path] = "unknown-definition"

    def finish_cancellation(self, run_id):
        value = self.get_workflow_run(run_id)
        value.update(status="completed", conclusion="cancelled")
        self.latest_runs[run_id] = value
        for records in self.workflow_runs.values():
            for record in records:
                if record["id"] == run_id:
                    record.update(status="completed", conclusion="cancelled")
        for attempts in self.attempt_jobs.get(run_id, {}).values():
            for job_record in attempts:
                job_record.update(status="completed", conclusion="cancelled")

    def cancel_workflow_run(self, run_id):
        self.cancel_calls.append(run_id)
        self.cancelled_runs.append(run_id)
        behavior = self.cancel_behaviors.get(run_id, "accepted")
        if behavior == "accepted" or behavior == "lost-response":
            self.finish_cancellation(run_id)
            if behavior == "lost-response":
                raise MODULE.GateError("response lost after acceptance")
        elif behavior == "pending-then-terminal":
            self.pending_readbacks[run_id] = 1
        elif behavior == "conflict":
            value = self.get_workflow_run(run_id)
            value.update(status="completed", conclusion="success")
            self.latest_runs[run_id] = value
            raise MODULE.GitHubHttpError(409, "POST", f"/actions/runs/{run_id}/cancel", "completed")
        elif behavior == "later-attempt":
            value = self.get_workflow_run(run_id)
            value.update(run_attempt=3, status="completed", conclusion="cancelled")
            self.latest_runs[run_id] = value
        elif behavior == "delayed":
            return
        else:
            raise AssertionError(f"unknown fake cancel behavior {behavior}")


# @covers AC-CI-PR-CLEANUP-001.1
class MergedCleanupTestCases:
    def selected_ids(self, api, event, now):
        selected = MODULE.select_merged_direct_targets(
            api, event, now
        )
        return [(item.run_id, item.attempt) for item in selected]

    def test_cleanup_6245_selection(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        self.assertCountEqual(
            self.selected_ids(api, event, now),
            [(52096526200, 2), (52096525990, 2)],
        )
        self.assertEqual(api.cancel_calls, [])
        for records in api.workflow_runs.values():
            records[0]["status"] = "completed"
        self.assertEqual(self.selected_ids(api, event, now), [])

    def test_cleanup_rejects_stale_workflow_blob_pin(self):
        cases = (
            (".github/workflows/backend-tests.yml", "5816d05edae858be40aa462863fd7b4736a9823c"),
            (".github/workflows/e2e-tests.yml", "ca7866a9afe60dfe7fe8ea83b83959f3e99601fc"),
        )
        for path, stale_blob in cases:
            with self.subTest(path=path):
                api = MergedCleanupApi()
                api.blob_overrides[path] = stale_blob
                event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
                now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)

                self.assertEqual(self.selected_ids(api, event, now), [])
                MODULE.cancel_merged_direct_targets(api, event, now)
                self.assertEqual(api.cancel_calls, [])

    def test_cleanup_accounting_separates_runner_time_from_queue(self):
        merged_at = datetime(2026, 12, 27, 11, 24, 39, tzinfo=timezone.utc)
        through = datetime(2026, 12, 27, 11, 28, 29, tzinfo=timezone.utc)
        jobs = [
            {
                "status": "in_progress",
                "runner_name": "GitHub Actions 1",
                "started_at": "2026-12-27T11:24:09Z",
            },
            {
                "status": "completed",
                "runner_name": "GitHub Actions 2",
                "started_at": "2026-12-27T11:20:00Z",
                "completed_at": "2026-12-27T11:26:09Z",
            },
            {
                "status": "queued",
                "runner_name": "",
                "started_at": "2026-12-27T11:15:34Z",
                "completed_at": "2026-12-27T11:29:55Z",
            },
            {
                "status": "completed",
                "runner_name": "GitHub Actions 3",
                "started_at": "2026-12-27T11:20:00Z",
                "completed_at": "2026-12-27T11:24:38Z",
            },
        ]
        self.assertEqual(MODULE.cleanup_job_accounting(jobs, merged_at, through), (1, 5.3))

    def test_cleanup_merged_protection(self):
        cases = []

        def case(name, mutate, excluded):
            cases.append((name, mutate, set(excluded)))

        case("unmerged close", lambda api, event: api.current.update(merged=False), MERGED_RUNS.values())
        case("reopened PR", lambda api, event: api.current.update(
            state="open", merged=False, merged_at=None
        ), MERGED_RUNS.values())
        case("source branch moved", lambda api, event: setattr(api, "source_branch_sha", HEAD_B), MERGED_RUNS.values())
        case("second commit owner", lambda api, event: api.extra_commit_owners.append(
            pull(MERGED_HEAD, MERGED_COMMIT, repo_id=MERGED_SOURCE_REPO, number=6246)
        ), MERGED_RUNS.values())
        case("open claim in another base", lambda api, event: api.open_source_pulls.append(
            pull(HEAD_B, MERGED_COMMIT, repo_id=MERGED_SOURCE_REPO, number=6246)
        ), MERGED_RUNS.values())
        case("expired delivery", lambda api, event: None, MERGED_RUNS.values(),)
        case("post-merge attempt", lambda api, event: api.workflow_runs["backend-tests.yml"][0].update(
            run_attempt=3, run_started_at="2026-12-27T11:24:40Z"
        ), [MERGED_RUNS["backend-tests.yml"]])
        case("wrong workflow identity", lambda api, event: api.workflow_runs["backend-tests.yml"][0].update(
            workflow_id=99
        ), [MERGED_RUNS["backend-tests.yml"]])
        case("unknown tested workflow", lambda api, event: api.expected_blob_mismatch(
            ".github/workflows/e2e-tests.yml"
        ), [MERGED_RUNS["backend-tests.yml"], MERGED_RUNS["e2e-tests.yml"]])
        case("changed E2E runner allocator", lambda api, event: api.expected_blob_mismatch(
            ".github/scripts/ci-shadow.py"
        ), [MERGED_RUNS["backend-tests.yml"], MERGED_RUNS["e2e-tests.yml"]])
        case("external runner", lambda api, event: api.attempt_jobs[MERGED_RUNS["e2e-tests.yml"]][2][0].update(
            labels=["self-hosted", "linux"]
        ), [MERGED_RUNS["e2e-tests.yml"]])
        case("ambiguous hosted runner labels", lambda api, event: api.attempt_jobs[
            MERGED_RUNS["e2e-tests.yml"]
        ][2][0].update(labels=["ubuntu-latest", "windows-latest"]), [MERGED_RUNS["e2e-tests.yml"]])
        case("missing tested-revision proof", lambda api, event: api.attempt_jobs[
            MERGED_RUNS["backend-tests.yml"]
        ][2][0].update(steps=[]), [MERGED_RUNS["backend-tests.yml"]])

        for name, mutate, excluded in cases:
            with self.subTest(case=name):
                api = MergedCleanupApi()
                event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
                mutate(api, event)
                if name == "unmerged close":
                    event["pull_request"]["merged"] = False
                if name == "reopened PR":
                    event["pull_request"].update(state="open", merged=False, merged_at=None)
                if name == "expired delivery":
                    now = datetime(2026, 12, 27, 12, 26, tzinfo=timezone.utc)
                else:
                    now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
                selected = set(run_id for run_id, _ in self.selected_ids(api, event, now))
                self.assertTrue(excluded.isdisjoint(selected))
                MODULE.cancel_merged_direct_targets(api, event, now)
                self.assertTrue(excluded.isdisjoint(api.cancel_calls))

        api = MergedCleanupApi()
        api.get_commit_signature = lambda sha: {"isValid": False, "state": "INVALID", "signer": None}
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        self.assertEqual(self.selected_ids(api, event, now), [])
        MODULE.cancel_merged_direct_targets(api, event, now)
        self.assertEqual(api.cancel_calls, [])

    def test_cleanup_owner_read_error_fails_before_any_write(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)

        def unavailable(sha):
            raise MODULE.GateError("rate limited")

        api.list_pull_requests_for_commit = unavailable
        with self.assertRaisesRegex(MODULE.GateError, "rate limited"):
            MODULE.cancel_merged_direct_targets(api, event, now)
        self.assertEqual(api.cancel_calls, [])

    def test_cleanup_writer_cancels_both_exact_attempts(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        MODULE.cancel_merged_direct_targets(api, event, now)
        self.assertEqual(api.cancel_calls, [52096526200, 52096525990])
        for run_id in api.cancel_calls:
            self.assertEqual(api.latest_runs[run_id]["run_attempt"], 2)
            self.assertEqual(api.latest_runs[run_id]["conclusion"], "cancelled")

    def test_cleanup_writer_attempt_drift_during_provenance_get_sends_no_post(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        original_get_blob_id = api.get_blob_id
        calls = 0

        def advance_attempt_during_blob_get(path, sha):
            nonlocal calls
            calls += 1
            if calls == len(MODULE.CLEANUP_SAFE_DEFINITION_BLOBS) * 2 + 1:
                latest = api.get_workflow_run(MERGED_RUNS["backend-tests.yml"])
                latest["run_attempt"] = 3
                api.latest_runs[latest["id"]] = latest
            return original_get_blob_id(path, sha)

        api.get_blob_id = advance_attempt_during_blob_get
        MODULE.cancel_merged_direct_targets(api, event, now)
        self.assertEqual(api.cancel_calls, [])
        self.assertEqual(api.latest_runs[MERGED_RUNS["backend-tests.yml"]]["run_attempt"], 3)

    def test_cleanup_writer_pending_then_terminal_confirms_both_targets(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        api.cancel_behaviors = {
            run_id: "pending-then-terminal" for run_id in MERGED_RUNS.values()
        }

        with patch.object(MODULE.time, "sleep") as sleep:
            MODULE.cancel_merged_direct_targets(api, event, now)

        self.assertEqual(api.cancel_calls, [52096526200, 52096525990])
        self.assertEqual(sleep.call_count, 2)
        for run_id in api.cancel_calls:
            self.assertEqual(api.latest_runs[run_id]["run_attempt"], 2)
            self.assertEqual(api.latest_runs[run_id]["conclusion"], "cancelled")

    def test_cleanup_writer_pending_expiry_stops_later_write(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        api.cancel_behaviors[MERGED_RUNS["backend-tests.yml"]] = "delayed"

        with patch.object(MODULE, "MERGED_CLEANUP_READBACK_MAX_POLLS", 2), \
                patch.object(MODULE, "MERGED_CLEANUP_READBACK_INTERVAL_SECONDS", 0), \
                patch.object(MODULE.time, "sleep"):
            MODULE.cancel_merged_direct_targets(api, event, now)

        self.assertEqual(api.cancel_calls, [MERGED_RUNS["backend-tests.yml"]])

    def test_cleanup_missing_source_repository_or_branch_404_is_excluded(self):
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        for source_object in ("repository", "branch"):
            with self.subTest(source_object=source_object):
                api = MergedCleanupApi()
                event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
                error = MODULE.GitHubHttpError(404, "GET", "/source", "Not Found")
                if source_object == "repository":
                    api.source_repository_error = error
                    expected_reason = "source-repository-unavailable"
                else:
                    api.source_branch_error = error
                    expected_reason = "source-branch-unavailable"

                output = io.StringIO()
                with contextlib.redirect_stdout(output):
                    MODULE.cancel_merged_direct_targets(api, event, now)

                self.assertEqual(api.cancel_calls, [])
                receipt = json.loads(output.getvalue())
                self.assertEqual(receipt["decision"], "excluded")
                self.assertEqual(receipt["pr"], 6245)
                self.assertEqual(receipt["reason"], expected_reason)

    def test_cleanup_api_converts_transport_failures_to_gate_errors(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "fixture", "https://api.github.com")
        response_failure = http.client.RemoteDisconnected("server closed connection")

        class FailingResponse:
            def __enter__(self):
                return self

            def __exit__(self, _exc_type, _exc, _traceback):
                return False

            def read(self):
                raise response_failure

        with patch.object(MODULE.urllib.request, "urlopen", side_effect=TimeoutError("timed out")):
            with self.assertRaisesRegex(MODULE.GateError, "GitHub API request failed"):
                api.request("GET", "/repos/kdlbs/kandev")

        with patch.object(MODULE.urllib.request, "urlopen", return_value=FailingResponse()):
            with self.assertRaisesRegex(MODULE.GateError, "GitHub API request failed"):
                api.request("GET", "/repos/kdlbs/kandev")

    def test_cleanup_http_error_body_timeout_still_reads_back_exact_attempt(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        run_id = MERGED_RUNS["backend-tests.yml"]
        http_api = MODULE.GitHubApi("kdlbs", "kandev", "fixture", "https://api.github.com")
        requests = []

        class FailingErrorBody:
            def read(self):
                raise TimeoutError("gateway response body timed out")

            def close(self):
                pass

        error = urllib.error.HTTPError(
            f"https://api.github.com/repos/kdlbs/kandev/actions/runs/{run_id}/cancel",
            502,
            "Bad Gateway",
            {},
            FailingErrorBody(),
        )

        def fail_post(request, timeout):
            requests.append((request.method, request.full_url, timeout))
            raise error

        def cancel_with_uncertain_gateway_result(target_run_id):
            api.cancel_calls.append(target_run_id)
            api.cancelled_runs.append(target_run_id)
            latest = api.get_workflow_run(target_run_id)
            latest.update(status="completed", conclusion="success")
            api.latest_runs[target_run_id] = latest
            http_api.cancel_workflow_run(target_run_id)

        api.cancel_workflow_run = cancel_with_uncertain_gateway_result
        output = io.StringIO()
        with contextlib.redirect_stdout(output), patch.object(
            MODULE.urllib.request, "urlopen", side_effect=fail_post
        ):
            MODULE.cancel_merged_direct_targets(api, event, now)

        self.assertEqual(api.cancel_calls, [run_id])
        self.assertEqual(requests, [(
            "POST",
            f"https://api.github.com/repos/kdlbs/kandev/actions/runs/{run_id}/cancel",
            30,
        )])
        self.assertEqual(api.latest_runs[run_id]["run_attempt"], 2)
        self.assertEqual(api.job_read_calls[-1], (run_id, 2))
        receipts = [json.loads(line) for line in output.getvalue().splitlines()]
        outcome = next(item for item in receipts if item.get("run") == run_id and item["decision"] == "unknown")
        self.assertEqual(outcome["attempt"], 2)
        self.assertEqual(outcome["reason"], "conflict")

    def test_cleanup_writer_ordered_attempt_trace(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        trace = []
        canceling = False
        for name in ("get_workflow_run", "list_jobs_for_attempt", "cancel_workflow_run"):
            original = getattr(api, name)

            if name == "cancel_workflow_run":
                def record_cancel(*args, _name=name, _original=original):
                    nonlocal canceling
                    trace.append((_name, *args))
                    canceling = True
                    try:
                        return _original(*args)
                    finally:
                        canceling = False

                setattr(api, name, record_cancel)
                continue

            def record(*args, _name=name, _original=original):
                if not canceling:
                    trace.append((_name, *args))
                return _original(*args)

            setattr(api, name, record)

        MODULE.cancel_merged_direct_targets(api, event, now)

        expected = [
            ("list_jobs_for_attempt", 52096526200, 2),
            ("list_jobs_for_attempt", 52096525990, 2),
        ]
        for run_id in (52096526200, 52096525990):
            expected.extend([
                ("list_jobs_for_attempt", run_id, 2),
                ("get_workflow_run", run_id),
                ("cancel_workflow_run", run_id),
                ("get_workflow_run", run_id),
                ("list_jobs_for_attempt", run_id, 2),
            ])
        self.assertEqual(trace, expected)

    def test_cleanup_writer_stops_after_conflict_unknown_or_attempt_drift(self):
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        for behavior in ("conflict", "delayed", "later-attempt"):
            with self.subTest(behavior=behavior):
                api = MergedCleanupApi()
                event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
                api.cancel_behaviors[MERGED_RUNS["backend-tests.yml"]] = behavior
                with patch.object(MODULE, "MERGED_CLEANUP_READBACK_MAX_POLLS", 1), \
                        patch.object(MODULE, "MERGED_CLEANUP_READBACK_INTERVAL_SECONDS", 0), \
                        patch.object(MODULE.time, "sleep"):
                    MODULE.cancel_merged_direct_targets(api, event, now)
                self.assertEqual(api.cancel_calls, [MERGED_RUNS["backend-tests.yml"]])

        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        api.latest_runs[MERGED_RUNS["backend-tests.yml"]] = dict(
            api.workflow_runs["backend-tests.yml"][0], run_attempt=3
        )
        MODULE.cancel_merged_direct_targets(api, event, now)
        self.assertEqual(api.cancel_calls, [])

    def test_cleanup_writer_skips_pull_drift_before_cancel(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        changed_pull = copy.deepcopy(api.current)
        changed_pull["head"]["sha"] = HEAD_B
        api.pull_requests = [copy.deepcopy(api.current), changed_pull]
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        MODULE.cancel_merged_direct_targets(api, event, now)
        self.assertEqual(api.cancel_calls, [])

    def test_cleanup_writer_reads_back_lost_response_and_duplicate_delivery(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        now = datetime(2026, 12, 27, 11, 25, tzinfo=timezone.utc)
        api.cancel_behaviors[MERGED_RUNS["backend-tests.yml"]] = "lost-response"
        MODULE.cancel_merged_direct_targets(api, event, now)
        self.assertEqual(api.cancel_calls, [52096526200, 52096525990])
        MODULE.cancel_merged_direct_targets(api, event, now)
        self.assertEqual(api.cancel_calls, [52096526200, 52096525990])

    def test_cleanup_api_uses_exact_attempt_and_normal_cancel_endpoints(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "fixture", "https://api.github.com")
        pages = []

        def list_pages(path, params, array_key=None, *, strict=False):
            pages.append((path, params, array_key, strict))
            return []

        api.list_pages = list_pages
        self.assertEqual(api.list_jobs_for_attempt(52096526200, 2), [])
        self.assertEqual(pages, [(
            "/repos/kdlbs/kandev/actions/runs/52096526200/attempts/2/jobs",
            {},
            "jobs",
            True,
        )])

        requests = []
        api.request = lambda method, path, params=None, body=None: requests.append(
            (method, path, params, body)
        )
        api.cancel_workflow_run(52096526200)
        self.assertEqual(requests, [(
            "POST", "/repos/kdlbs/kandev/actions/runs/52096526200/cancel", None, None
        )])

    def test_cleanup_writer_cli_requires_exact_mode_and_close_event(self):
        api = MergedCleanupApi()
        event = {"action": "closed", "pull_request": copy.deepcopy(api.current)}
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "event.json"
            path.write_text(json.dumps(event), encoding="utf-8")
            base_env = {
                "GITHUB_EVENT_PATH": str(path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "fixture",
            }
            with patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(MODULE, "cancel_merged_direct_targets") as cancel:
                for event_name, action, mode, merged in (
                    ("pull_request_target", "closed", "", True),
                    ("pull_request_target", "closed", "observe", True),
                    ("pull_request_target", "synchronize", "merged-direct", True),
                    ("pull_request", "closed", "merged-direct", True),
                    ("pull_request_target", "closed", "merged-direct", False),
                ):
                    path.write_text(json.dumps({
                        "action": action,
                        "pull_request": {**copy.deepcopy(api.current), "merged": merged},
                    }), encoding="utf-8")
                    with patch.dict(os.environ, {
                        **base_env,
                        "GITHUB_EVENT_NAME": event_name,
                        "KANDEV_PR_CLEANUP": mode,
                    }), patch.object(sys, "argv", ["gate", "--cancel-merged-direct"]):
                        with self.assertRaises(MODULE.GateError):
                            MODULE.main()
                self.assertFalse(cancel.called)

                path.write_text(json.dumps(event), encoding="utf-8")
                with patch.dict(os.environ, {
                    **base_env,
                    "GITHUB_EVENT_NAME": "pull_request_target",
                    "KANDEV_PR_CLEANUP": "merged-direct",
                }), patch.object(sys, "argv", ["gate", "--cancel-merged-direct"]):
                    self.assertEqual(MODULE.main(), 0)
                cancel.assert_called_once()


def add_quick_checks(
    api,
    sha=MERGE_A,
    event="pull_request",
    head=HEAD_A,
    base=BASE_A,
):
    checks = DIRECT_CHECK_FIXTURE if event == "pull_request" else LEGACY_CHECK_FIXTURE
    for index, (workflow, name) in enumerate(checks, start=10):
        value = run(workflow, sha, event=event, head=head, run_id=index, base=base)
        api.runs.setdefault(workflow, []).append(value)
        api.jobs[index] = [job(name, head_sha=head if event == "pull_request" else sha, tested_sha=sha)]


def add_full_ci(api, sha=MERGE_A, head=HEAD_A, status="completed", conclusion="success", gate_conclusions=None, run_id=30, base=BASE_A, sso_required=False):
    value = run(MODULE.FULL_CI_WORKFLOW, sha, head=head, run_id=run_id, status=status, conclusion=conclusion, base=base)
    value["referenced_workflows"] = [
        {"path": f".github/workflows/{workflow}", "sha": sha}
        for workflow in MODULE.FULL_CI_CHILD_WORKFLOWS
    ]
    api.runs.setdefault(MODULE.FULL_CI_WORKFLOW, []).append(value)
    if status == "completed":
        gate_conclusions = gate_conclusions or {}
        api.jobs[run_id] = [
            job(MODULE.FULL_CI_ADMITTED_JOB, head_sha=head, tested_sha=sha),
            *[job(name, "success", head_sha=head, tested_sha=sha) for name in FULL_CI_CHILD_VERDICTS[:3]],
            *([job(FULL_CI_CHILD_VERDICTS[3], head_sha=head, tested_sha=sha)] if sso_required else []),
            *([{
                "name": FULL_CI_CALL_JOBS[3],
                "status": "completed",
                "conclusion": "skipped",
                "head_sha": head,
                "steps": [],
            }] if not sso_required else []),
            *[job(name, gate_conclusions.get(name, "success"), head_sha=head, tested_sha=sha) for name in MODULE.FULL_SUITE_JOBS],
        ]


# @covers AC-CI-VERIFY-006.2
class CleanupTests(MergedCleanupTestCases, unittest.TestCase):
    def setUp(self):
        self.api = MODULE.GitHubApi("kdlbs", "kandev", "fixture", "https://api.github.com")
        self.api.request = self.request
        self.current = dict(pull(), state="closed", merged=True, closed_at="2026-12-26T14:00:00Z")
        self.event = {"action": "closed", "pull_request": copy.deepcopy(self.current)}
        self.rows = []
        self.reads = []
        self.owners = [self.current]
        self.latest = {}
        self.final = None

    def test_cleanup_definition_pins_match_exact_workflow_blobs(self):
        root = Path(__file__).parents[2]
        for path, expected in MODULE.CLEANUP_SAFE_DEFINITION_BLOBS.items():
            content = (root / path).read_bytes()
            blob = hashlib.sha1(
                f"blob {len(content)}\0".encode("ascii") + content,
                usedforsecurity=False,
            ).hexdigest()
            with self.subTest(path=path):
                self.assertIn(blob, expected)

    def candidate(self, workflow="full-ci.yml", head=HEAD_B, association_head=None, **changes):
        item = run(workflow, MERGE_B, head=head, association_head=association_head,
                   run_id=len(self.rows)+1, status="queued", conclusion=None)
        item.update(repository={"id": BASE_REPO_ID, "full_name": self.api.repository}, run_attempt=2)
        item.update(changes)
        self.rows.append(item)
        return item

    def request(self, method, path, params=None):
        self.assertEqual(method, "GET")
        self.reads.append(path)
        if path.endswith("/pulls/42"):
            return self.final if self.final and len(self.reads) > 1 else self.current
        if path.endswith("/pulls"):
            return self.owners
        if "/actions/runs/" in path:
            number = int(path.split("/")[-1])
            return self.latest.get(number, self.rows[number-1])
        workflow = path.split("/workflows/")[1].split("/")[0]
        if params is None:
            return dict(id=TRUSTED_WORKFLOW_ID, state="active", path=f".github/workflows/{workflow}")
        rows = [r for r in self.rows if r["path"].endswith("/"+workflow) and r["status"] == params["status"]]
        start = (params["page"]-1)*params["per_page"]
        return {"total_count": len(rows), "workflow_runs": rows[start:start+params["per_page"]]}

    def observe(self):
        self.reads.clear()
        return MODULE.observe_obsolete(self.api, self.event)

    def test_cleanup_inventory(self):
        for workflow in ("full-ci.yml", "backend-tests.yml", "frontend-tests.yml", "e2e-tests.yml",
                         "sso-account-lifecycle-validation.yml"):
            self.candidate(workflow, head=HEAD_A, status="in_progress")
        self.candidate(pull_requests=[], status="pending")
        self.candidate(head_repository={"id": 102})
        self.candidate(workflow_id=42)
        self.candidate(pull_requests=[review_signal_association(43)])
        self.candidate(pull_requests=None)
        self.candidate(event="merge_group")
        self.candidate(status="completed")
        with patch.object(MODULE, "PAGE_SIZE", 2):
            self.assertCountEqual(self.observe(), [(i, 2) for i in range(1, 7)])
        self.owners.append(pull(number=43))
        self.assertEqual(self.observe(), [])
        self.owners.clear()
        self.assertEqual(self.observe(), [])
        self.candidate(id=1)
        with self.assertRaises(MODULE.GateError):
            self.observe()
        self.rows.pop()
        with patch.object(MODULE, "MAX_PAGES", 1), patch.object(MODULE, "PAGE_SIZE", 2):
            with self.assertRaises(MODULE.GateError):
                self.observe()

    def test_incomplete_cleanup_pages(self):
        for total, rows in [(None, []), (1, []), (1000, []), (0, [{}])]:
            with self.subTest(total=total), patch.object(self.api, "request", return_value={
                "total_count": total, "workflow_runs": rows,
            }), self.assertRaises(MODULE.GateError):
                self.api.list_pages("/runs", {}, "workflow_runs", strict=True)
        with patch.object(MODULE, "PAGE_SIZE", 1), patch.object(self.api, "request", side_effect=[
            {"total_count": 2, "workflow_runs": [{}]}, {"total_count": 3, "workflow_runs": [{}]},
        ]), self.assertRaises(MODULE.GateError):
            self.api.list_pages("/runs", {}, "workflow_runs", strict=True)

    def test_closed_unmerged_cleanup_requires_explicit_run_association(self):
        self.current["merged"] = self.event["pull_request"]["merged"] = False
        self.owners = []
        self.candidate(status="in_progress")
        self.candidate(head=HEAD_A)
        self.candidate(pull_requests=[])
        self.candidate(pull_requests=[review_signal_association(43)])
        self.assertCountEqual(self.observe(), [(1, 2), (2, 2)])
        self.owners = [pull(number=43)]
        self.assertEqual(self.observe(), [])

    def test_refreshed_cleanup_association_requires_unique_commit_owner(self):
        item = self.candidate("backend-tests.yml", head=HEAD_B, association_head=HEAD_A)
        self.candidate("backend-tests.yml", head=HEAD_B, association_head=MERGE_A)
        self.candidate("backend-tests.yml", head=HEAD_A)
        for action, state, merged in (("synchronize", "open", False), ("closed", "closed", True),
                                      ("closed", "closed", False)):
            with self.subTest(action=action, merged=merged):
                self.current.update(state=state, merged=merged)
                self.event = {"action": action, "pull_request": copy.deepcopy(self.current)}
                self.owners = [self.current]
                expected = [(1, 2)] if state == "open" else [(1, 2), (3, 2)]
                self.assertCountEqual(self.observe(), expected)
                self.assertIn(f"/repos/kdlbs/kandev/commits/{HEAD_B}/pulls", self.reads)
                self.owners = [self.current, pull(number=43)]
                self.assertEqual(self.observe(), [])
                self.owners = []
                self.assertEqual(self.observe(), [(3, 2)] if state == "closed" and not merged else [])
                self.owners = [self.current]
                changed = copy.deepcopy(item)
                changed["pull_requests"][0]["head"]["sha"] = HEAD_B
                self.latest[1] = changed
                self.assertEqual(self.observe(), [] if state == "open" else [(3, 2)])
                self.latest.clear()

    def test_cleanup_races(self):
        item = self.candidate()
        for change in (dict(status="completed"), dict(run_attempt=3), dict(head_branch="other"),
                       dict(head_sha=HEAD_A), dict(pull_requests=[]), dict(workflow_id=1)):
            self.latest[1] = dict(item, **change)
            self.assertEqual(self.observe(), [])
        self.latest.clear()
        for change in (dict(state="open"), dict(closed_at="later"), dict(merged=False)):
            self.final = dict(self.current, **change)
            self.assertEqual(self.observe(), [])
            self.assertEqual(self.reads[-3:], ["/repos/kdlbs/kandev/actions/runs/1",
                                              f"/repos/kdlbs/kandev/commits/{HEAD_B}/pulls",
                                              "/repos/kdlbs/kandev/pulls/42"])

    def test_cleanup_burst(self):
        self.candidate()
        self.candidate(head=HEAD_A)
        for workflow in ("full-ci-gate.yml", "release.yml", "preview-env.yml", "full-ci-review-signal.yml"):
            self.candidate(workflow)
        for merged in (True, False):
            self.current["merged"] = self.event["pull_request"]["merged"] = merged
            self.assertEqual(self.observe(), [(1, 2), (2, 2)])
        self.current = dict(pull(), merged=False, closed_at=None)
        self.event = {"action": "synchronize", "pull_request": self.current}
        self.owners = [self.current]
        self.assertEqual(self.observe(), [(1, 2)])
        self.final = pull(HEAD_B)
        self.assertEqual(self.observe(), [])
        self.final = None
        publisher = FakeApi()
        add_quick_checks(publisher)
        add_full_ci(publisher)
        hold = MODULE.Decision("pending", MODULE.REVIEW_SIGNAL_FAILED_DESCRIPTION)
        MODULE.reconcile_pull(publisher, 42, forced_decision=hold)
        self.rows[0].update(status="completed", conclusion="cancelled")
        self.assertEqual(self.observe(), [])
        publisher.runs["full-ci.yml"].append(self.rows[0])
        MODULE.reconcile_pull(publisher, 42, HEAD_A, cancel_obsolete_runs=False)
        self.assertEqual(publisher.statuses[-1][1:3], ("pending", hold.description))
        MODULE.reconcile_pull(publisher, 42, HEAD_A, allow_manual_review_recovery=True)
        self.assertEqual(publisher.statuses[-1][:2], (HEAD_A, "success"))
        self.assertEqual(publisher.cancelled_runs, [])

    def test_observer_cli_is_opt_in(self):
        with tempfile.TemporaryDirectory() as directory:
            event = Path(directory) / "event.json"
            event.write_text(json.dumps(self.event))
            env = dict(GITHUB_REPOSITORY=self.api.repository, GITHUB_EVENT_NAME="pull_request_target",
                       GITHUB_EVENT_PATH=str(event), GITHUB_TOKEN="fixture")
            with patch.object(MODULE, "GitHubApi", return_value=self.api), patch.dict(os.environ, env), \
                    patch.object(sys, "argv", ["gate", "--observe-obsolete"]):
                for mode in ("", "unknown", "closed-full", "closed-all", "closed-and-superseded"):
                    os.environ["KANDEV_PR_CLEANUP"] = mode
                    with self.assertRaises(MODULE.GateError):
                        MODULE.main()
                self.assertFalse(self.reads)
                os.environ["KANDEV_PR_CLEANUP"] = "observe"
                self.assertEqual(MODULE.main(), 0)
                self.assertTrue(self.reads)


class AdmissionTests(unittest.TestCase):
    def setUp(self):
        self.pull = dict(pull(), draft=True, labels=[{"name": "run-full-ci"}])
        self.api = FakeApi([self.pull])
        add_quick_checks(self.api)
        self.api.repository_path = lambda path: path
        self.api.request = self.get
        self.parents = [BASE_A, HEAD_A]

    def get(self, method, path):
        self.assertEqual(method, "GET")
        return {
            f"/git/commits/{MERGE_A}": {"parents": [{"sha": sha} for sha in self.parents]},
        }[path]

    def decide(self):
        return MODULE.quick_admission(self.api, self.pull, MERGE_A).state

    def test_advanced_main_alone_does_not_deny(self):
        # The PR keeps an older base snapshot than the first parent of its test merge.
        self.parents = [BASE_B, HEAD_A]
        self.assertEqual(self.decide(), "success")

    def test_quick_admission_identity(self):
        for index in range(10, 16):
            jobs = self.api.jobs[index]
            for outcome in ("cancelled", "failure", "skipped", "neutral", "action_required"):
                with self.subTest(index=index, outcome=outcome), patch.dict(jobs[0], conclusion=outcome):
                    self.assertNotEqual(self.decide(), "success")
            with patch.dict(self.api.jobs, {index: jobs * 2}), self.assertRaises(MODULE.GateError):
                self.decide()
            for invalid in ([], [dict(jobs[0], head_sha=HEAD_B)], [dict(jobs[0], steps=[])]):
                with patch.dict(self.api.jobs, {index: invalid}):
                    self.assertNotEqual(self.decide(), "success")
        with patch.dict(self.api.jobs[10][0], status="in_progress"):
            self.assertNotEqual(self.decide(), "success")
        with patch.dict(self.api.jobs[10][0]["steps"][0], name=MODULE.CANDIDATE_REVISION_STEP_PREFIX + MERGE_B):
            self.assertNotEqual(self.decide(), "success")
        for self.parents in ([BASE_A, HEAD_B], [BASE_A], [HEAD_A, BASE_A]):
            self.assertNotEqual(self.decide(), "success")
        self.parents = [BASE_A, HEAD_A]
        for change in (dict(labels=[]), dict(merge_commit_sha=MERGE_B), dict(head=pull(HEAD_B)["head"])):
            self.api.pull_reads = 0
            self.api.pull_requests = [self.pull, dict(self.pull, **change)]
            self.assertNotEqual(self.decide(), "success")

    def test_incomplete_or_repeated_history_is_not_evidence(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        api.strict_history = True
        for items in ([{"id": 1}], [{"id": 1}, {"id": 1}]):
            with patch.object(api, "request", return_value={"workflow_runs": items, "total_count": 2}):
                with self.assertRaises(MODULE.GateError):
                    api.list_workflow_runs("backend-tests.yml", HEAD_A, "pull_request")

    def test_unavailable_evidence_denies_instead_of_starting_suites(self):
        with tempfile.TemporaryDirectory() as root:
            output, summary = Path(root) / "output", Path(root) / "summary"
            with patch.dict(os.environ, GITHUB_OUTPUT=str(output), GITHUB_STEP_SUMMARY=str(summary),
                            GITHUB_SHA=MERGE_A):
                self.api.jobs[10] *= 2
                MODULE.report_admission(self.api, {"pull_request": self.pull})
                self.assertEqual(output.read_text(), "admit=false\nreuse_backend=\nreuse_frontend=\n")
                self.assertIn("starts by itself", summary.read_text())

    def test_held_cross_repository_fork_does_not_admit_or_emit_reuse(self):
        fork_repo = {
            "id": 202,
            "name": "kandev",
            "full_name": "sakur35a/kandev",
            "url": "https://api.github.com/repos/sakur35a/kandev",
            "owner": {"login": "sakur35a"},
        }
        fork = copy.deepcopy(self.pull)
        fork["head"]["repo"] = fork_repo
        self.api.pull_requests = [fork]
        for runs in self.api.runs.values():
            for value in runs:
                value["head_repository"] = fork_repo
                for association in value.get("pull_requests", []):
                    association["head"]["repo"] = fork_repo
        self.api.jobs[10][0]["conclusion"] = "action_required"

        with tempfile.TemporaryDirectory() as root:
            output, summary = Path(root) / "output", Path(root) / "summary"
            with patch.dict(
                os.environ,
                GITHUB_OUTPUT=str(output),
                GITHUB_STEP_SUMMARY=str(summary),
                GITHUB_SHA=MERGE_A,
                GITHUB_RUN_ID="90",
                GITHUB_RUN_ATTEMPT="1",
            ), patch.object(MODULE, "quick_reuse_locator") as locator:
                MODULE.report_admission(self.api, {"pull_request": fork})

            self.assertEqual(output.read_text(), "admit=false\nreuse_backend=\nreuse_frontend=\n")
            locator.assert_not_called()

    def test_successful_admission_emits_optional_leaf_locators(self):
        backend = {"version": 1, "workflow": "backend-tests.yml", "run_id": 44}
        frontend = {"version": 1, "workflow": "frontend-tests.yml", "run_id": 45}
        with tempfile.TemporaryDirectory() as root:
            output, summary = Path(root) / "output", Path(root) / "summary"
            with patch.dict(os.environ, GITHUB_OUTPUT=str(output), GITHUB_STEP_SUMMARY=str(summary),
                            GITHUB_SHA=MERGE_A, GITHUB_RUN_ID="90", GITHUB_RUN_ATTEMPT="2"), patch.object(
                                MODULE, "quick_reuse_locator",
                                side_effect=lambda _api, _pull, _sha, kind: {
                                    "backend": backend, "frontend": frontend
                                }[kind],
                            ):
                MODULE.report_admission(self.api, {"pull_request": self.pull})
            values = dict(line.split("=", 1) for line in output.read_text().splitlines())
        self.assertEqual(values["admit"], "true")
        self.assertEqual(json.loads(values["reuse_backend"]), {**backend, "admission_run_id": 90, "admission_attempt": 2})
        self.assertEqual(json.loads(values["reuse_frontend"]), {**frontend, "admission_run_id": 90, "admission_attempt": 2})

    def test_optional_leaf_lookup_failure_keeps_admission_and_clears_only_that_locator(self):
        backend = {"version": 1, "workflow": "backend-tests.yml", "run_id": 44}
        with tempfile.TemporaryDirectory() as root:
            output, summary = Path(root) / "output", Path(root) / "summary"

            def locator(_api, _pull, _sha, kind):
                if kind == "frontend":
                    raise MODULE.GateError("optional frontend history is unavailable")
                return backend

            with patch.dict(os.environ, GITHUB_OUTPUT=str(output), GITHUB_STEP_SUMMARY=str(summary),
                            GITHUB_SHA=MERGE_A, GITHUB_RUN_ID="90", GITHUB_RUN_ATTEMPT="2"), patch.object(MODULE, "quick_reuse_locator", side_effect=locator):
                MODULE.report_admission(self.api, {"pull_request": self.pull})
            values = dict(line.split("=", 1) for line in output.read_text().splitlines())

        self.assertEqual(values["admit"], "true")
        self.assertEqual(json.loads(values["reuse_backend"]), {**backend, "admission_run_id": 90, "admission_attempt": 2})
        self.assertEqual(values["reuse_frontend"], "")

    def test_optional_reuse_budget_cannot_block_the_final_admission_recheck(self):
        class BudgetApi(FakeApi):
            request_budget = None

            def get_pull(self, number):
                if self.request_budget is not None:
                    if self.request_budget <= 0:
                        raise MODULE.GateError("Quick reuse evidence exceeded its bounded API query budget")
                    self.request_budget -= 1
                return super().get_pull(number)

        current_pull = dict(self.pull, labels=[{"name": MODULE.FULL_CI_LABEL}])
        api = BudgetApi([current_pull])
        api.request_budget = None

        def exhaust_optional_budget(checked_api, _pull, _sha, _kind):
            checked_api.request_budget = 0
            return None

        with tempfile.TemporaryDirectory() as root:
            output, summary = Path(root) / "output", Path(root) / "summary"
            with patch.dict(
                os.environ,
                GITHUB_OUTPUT=str(output),
                GITHUB_STEP_SUMMARY=str(summary),
                GITHUB_SHA=MERGE_A,
                GITHUB_RUN_ID="90",
                GITHUB_RUN_ATTEMPT="2",
            ), patch.object(MODULE, "quick_admission", return_value=MODULE.Decision("success", "quick checks passed")), patch.object(
                MODULE, "quick_reuse_locator", side_effect=exhaust_optional_budget
            ):
                MODULE.report_admission(api, {"pull_request": current_pull})
            values = dict(line.split("=", 1) for line in output.read_text().splitlines())
        self.assertEqual(values["admit"], "true")
        self.assertEqual(values["reuse_backend"], "")
        self.assertEqual(values["reuse_frontend"], "")
        self.assertIsNone(api.request_budget)

    def test_fork_runs_link_through_the_open_head_branch(self):
        # GitHub returns no PR for a fork's runs or for its open head commit.
        fork = dict(pull(), head=dict(pull()["head"], repo={"id": 202, "owner": {"login": "someone"}}))
        fork_run = dict(run("backend-tests.yml", MERGE_A), pull_requests=[], head_repository=fork["head"]["repo"])
        moved = dict(fork, head=dict(fork["head"], sha=HEAD_B))
        for found, expected in (([fork], True), ([], False), ([fork, fork], False),
                                ([dict(fork, number=43)], False), ([moved], False)):
            api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")

            def request(method, path, *args, found=found, **kwargs):
                return [] if "/commits/" in path else found

            with self.subTest(found=len(found), expected=expected), \
                    patch.object(api, "request", side_effect=request) as calls:
                self.assertEqual(MODULE.run_matches_pull(api, fork_run, fork), expected)
                self.assertIn("someone", str(calls.call_args_list))

    def test_fork_pull_request_reaches_a_green_gate(self):
        repo = {"id": 303, "owner": {"login": "someone"}}
        current = pull()
        current["head"]["repo"] = repo
        api = FakeApi(pull_requests=[current])
        api.list_pull_requests_for_commit = lambda sha: []
        add_quick_checks(api)
        add_full_ci(api)
        for runs in api.runs.values():
            for value in runs:
                value["pull_requests"] = []
                value["head_repository"] = repo
        finished = api.runs["backend-tests.yml"][0]

        self.assertEqual(MODULE.find_pull_numbers(api, finished), [42])
        self.assertEqual(MODULE.reconcile_pull(api, 42).state, "success")

    def test_admission_mode_accepts_requests_and_pushes(self):
        cases = (("labeled", "run-full-ci", True), ("synchronize", None, True), ("reopened", None, True),
                 ("labeled", "small", False), ("unlabeled", "run-full-ci", False), ("opened", None, False))
        for action, label, accepted in cases:
            with self.subTest(action=action, label=label), tempfile.TemporaryDirectory() as root:
                event = Path(root) / "event.json"
                event.write_text(json.dumps({"action": action, "label": {"name": label},
                                             "pull_request": {"head": {"sha": HEAD_A}}}))
                env = {"GITHUB_EVENT_PATH": str(event), "GITHUB_REPOSITORY": "kdlbs/kandev",
                       "GITHUB_TOKEN": "token", "GITHUB_EVENT_NAME": "pull_request"}
                with patch.dict(os.environ, env), patch.object(MODULE.sys, "argv", ["gate", "--quick-admission"]), \
                        patch.object(MODULE, "report_admission") as report:
                    if accepted:
                        MODULE.main()
                        report.assert_called_once()
                    else:
                        with self.assertRaises(MODULE.GateError):
                            MODULE.main()

    def test_newer_failure_blocks_older_success(self):
        self.api.runs["backend-tests.yml"].append(run("backend-tests.yml", MERGE_A, run_id=24, conclusion="failure"))
        self.api.jobs[24] = self.api.jobs[10]
        self.assertNotEqual(self.decide(), "success")


class StarterTests(unittest.TestCase):
    """A labeled PR's waiting run starts once, when its last quick check passes."""

    def setUp(self):
        repo = {"id": 101, "full_name": "contributor/kandev", "owner": {"login": "contributor"}}
        self.pull = dict(pull(), draft=True, labels=[{"name": "run-full-ci"}])
        self.pull["head"]["repo"] = repo
        self.api = FakeApi([self.pull])
        self.api.list_open_pulls = lambda owner, branch: [self.pull] if (owner, branch) == ("contributor", "topic") else []
        add_quick_checks(self.api)
        self.quick_passed("00:10:00")
        self.waiting = self.full_run(30, "00:01:00")
        self.event = dict(self.api.runs["backend-tests.yml"][0], head_repository=repo)

    def quick_passed(self, clock):
        for workflow, _ in DIRECT_CHECK_FIXTURE:
            self.api.runs[workflow][0]["updated_at"] = f"2026-12-24T{clock}Z"

    def full_run(self, run_id, started, marker="skipped", admission="success", tested_sha=MERGE_A, **changes):
        value = dict(run(MODULE.FULL_CI_WORKFLOW, MERGE_A, run_id=run_id),
                     run_started_at=f"2026-12-24T{started}Z", run_attempt=1, **changes)
        self.api.runs.setdefault(MODULE.FULL_CI_WORKFLOW, []).append(value)
        marker_job = (skipped_job(MODULE.FULL_CI_ADMITTED_JOB) if marker == "skipped"
                      else job(MODULE.FULL_CI_ADMITTED_JOB, marker, tested_sha=tested_sha))
        self.api.jobs[run_id] = [job("Admit Full CI Request", admission), marker_job]
        return value

    def find(self):
        self.api.pull_reads = 0
        return MODULE.find_waiting_run(self.api, self.event)

    def test_ready_run_starts_for_same_repository_and_fork_heads(self):
        self.assertEqual(self.find(), (30, 1))
        for runs in self.api.runs.values():
            for value in runs:
                value["pull_requests"] = []
        self.event["pull_requests"] = []
        self.assertEqual(self.find(), (30, 1))

    def test_time_rule_neither_loses_a_late_check_nor_loops(self):
        for finished, expected in (("00:00:59", None), ("00:01:00", (30, 1)), ("00:01:01", (30, 1))):
            with self.subTest(finished=finished):
                self.quick_passed("00:00:30")
                self.api.runs["backend-tests.yml"][0]["updated_at"] = f"2026-12-24T{finished}Z"
                self.assertEqual(self.find(), expected)
        self.quick_passed("00:10:00")
        # The re-run itself was refused: its own completion starts nothing more.
        self.waiting.update(run_attempt=2, run_started_at="2026-12-24T00:10:05Z")
        self.assertIsNone(self.find())

    def test_unready_candidates_never_start(self):
        for change in (dict(labels=[]), dict(state="closed"), dict(merge_commit_sha=MERGE_B),
                       dict(merge_commit_sha=None), dict(head=dict(self.pull["head"], sha=HEAD_B))):
            with self.subTest(change=change), patch.object(self.api, "pull_requests", [dict(self.pull, **change)]):
                self.assertIsNone(self.find())
        with patch.object(self.api, "pull_requests", [self.pull, dict(self.pull, labels=[])]):
            self.assertIsNone(self.find())
        for pulls in ([], [self.pull, self.pull], [dict(self.pull, head=dict(self.pull["head"], sha=HEAD_B))]):
            with self.subTest(pulls=len(pulls)), patch.object(self.api, "list_open_pulls", lambda *_: pulls):
                self.assertIsNone(self.find())
        for index in range(10, 16):
            for outcome in ("failure", "cancelled", "skipped", "action_required"):
                with self.subTest(index=index, outcome=outcome), \
                        patch.dict(self.api.jobs[index][0], conclusion=outcome):
                    self.assertIsNone(self.find())
        with patch.dict(self.api.runs["e2e-tests.yml"][0], status="in_progress"):
            self.assertIsNone(self.find())
        for change in (dict(event="push"), dict(event="merge_group"), dict(path=".github/workflows/other.yml")):
            with self.subTest(change=change), patch.dict(self.event, change):
                self.assertIsNone(self.find())

    def test_active_finished_or_interrupted_sets_never_restart(self):
        for options in (dict(marker="success"), dict(marker="failure"), dict(marker="cancelled"),
                        dict(admission="failure"), dict(admission="cancelled"),
                        dict(status="in_progress")):
            for started in ("00:00:30", "00:02:00"):
                if started == "00:00:30" and "admission" in options:
                    continue
                with self.subTest(options=options, started=started):
                    changes = {key: value for key, value in options.items() if key == "status"}
                    kinds = {key: value for key, value in options.items() if key != "status"}
                    self.full_run(31, started, **kinds)
                    self.api.runs[MODULE.FULL_CI_WORKFLOW][-1].update(changes)
                    self.assertIsNone(self.find())
                    self.api.runs[MODULE.FULL_CI_WORKFLOW].pop()

    def test_unrelated_and_older_merge_runs_do_not_hide_the_waiting_run(self):
        self.full_run(31, "00:03:00", admission="skipped")
        self.full_run(32, "00:00:10", marker="success", tested_sha=MERGE_B)
        self.assertEqual(self.find(), (30, 1))
        self.api.runs[MODULE.FULL_CI_WORKFLOW].pop(0)
        self.assertIsNone(self.find())

    def test_unreadable_times_are_visible_errors(self):
        self.waiting["run_started_at"] = "later"
        with self.assertRaises(MODULE.GateError):
            self.find()

    def test_find_mode_reports_the_exact_attempt(self):
        with tempfile.TemporaryDirectory() as root:
            event, output = Path(root) / "event.json", Path(root) / "output"
            event.write_text(json.dumps({"workflow_run": self.event}))
            env = {"GITHUB_EVENT_PATH": str(event), "GITHUB_REPOSITORY": "kdlbs/kandev", "GITHUB_OUTPUT": str(output),
                   "GITHUB_TOKEN": "token", "GITHUB_EVENT_NAME": "workflow_run"}
            for found, expected in (((30, 2), "start_run_id=30\nstart_attempt=2\n"), (None, "")):
                output.write_text("")
                with patch.dict(os.environ, env), \
                        patch.object(MODULE.sys, "argv", ["gate", "--find-waiting-run"]), \
                        patch.object(MODULE, "find_waiting_run", return_value=found):
                    self.assertEqual(MODULE.main(), 0)
                self.assertEqual(output.read_text(), expected)


class FullCiGateTests(unittest.TestCase):
    def test_full_candidate_pass_requires_current_quick_and_suite_evidence(self):
        api = FakeApi()
        add_quick_checks(api)
        add_full_ci(api)

        result = MODULE.reconcile_pull(api, 42)

        self.assertEqual(result.state, "success")
        self.assertEqual(api.statuses[0][0:2], (HEAD_A, "success"))
        self.assertIn("current candidate", result.description)

    def test_newest_failed_quick_run_cannot_reuse_older_success(self):
        api = FakeApi()
        add_quick_checks(api)
        check = MODULE.DIRECT_QUICK_CHECKS[0]
        latest = run(
            check.workflow,
            MERGE_A,
            status="completed",
            conclusion="failure",
            run_id=80,
        )
        latest["created_at"] = "2026-12-25T00:00:00Z"
        api.runs[check.workflow].append(latest)

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(result.state, "failure")
        self.assertIn("failure", result.description)

    def test_fork_quick_workflow_approval_hold_publishes_pending_with_run_link(self):
        check = MODULE.DIRECT_QUICK_CHECKS[0]
        fork_pull = pull(repo_id=101)
        held = run(
            check.workflow,
            MERGE_A,
            status="completed",
            conclusion="action_required",
            repo_id=101,
            run_id=52277315155,
        )
        api = FakeApi(pull_requests=[fork_pull], runs={check.workflow: [held]})

        result = MODULE.reconcile_pull(api, fork_pull["number"], cancel_obsolete_runs=False)

        self.assertEqual(result.state, "pending")
        self.assertEqual(result.description, MODULE.GITHUB_APPROVAL_PENDING_DESCRIPTION)
        self.assertEqual(result.target_url, held["html_url"])
        self.assertEqual(api.statuses[0][0:2], (HEAD_A, "pending"))
        self.assertEqual(api.statuses[0][2], MODULE.GITHUB_APPROVAL_PENDING_DESCRIPTION)
        self.assertEqual(api.statuses[0][3], held["html_url"])
        self.assertNotIn("update the branch", result.description)

    def test_stale_fork_action_required_quick_run_does_not_hold_current_head(self):
        check = MODULE.DIRECT_QUICK_CHECKS[0]
        current_pull = pull(repo_id=101)
        held_old = run(
            check.workflow,
            MERGE_A,
            status="completed",
            conclusion="action_required",
            head=HEAD_B,
            repo_id=101,
            run_id=52277315155,
        )
        api = FakeApi(pull_requests=[current_pull], runs={check.workflow: [held_old]})

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", current_pull)

        self.assertEqual(result.state, "pending")
        self.assertEqual(result.description, f"Waiting for {check.job} on the current candidate.")
        self.assertIsNone(result.target_url)

    def test_completed_fork_quick_run_failure_without_job_stays_failure(self):
        check = MODULE.DIRECT_QUICK_CHECKS[0]
        failed = run(
            check.workflow,
            MERGE_A,
            status="completed",
            conclusion="failure",
            repo_id=101,
            run_id=52277315156,
        )
        api = FakeApi(runs={check.workflow: [failed]})

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull(repo_id=101))

        self.assertEqual(result.state, "failure")
        self.assertIn("failure", result.description)
        self.assertEqual(result.target_url, failed["html_url"])

    def test_newest_cancelled_full_ci_run_cannot_reuse_older_success(self):
        api = FakeApi()
        add_full_ci(api, run_id=30)
        latest = run(
            MODULE.FULL_CI_WORKFLOW,
            MERGE_A,
            status="completed",
            conclusion="cancelled",
            run_id=80,
        )
        latest["created_at"] = "2026-12-25T00:00:00Z"
        api.runs[MODULE.FULL_CI_WORKFLOW].append(latest)
        api.jobs[80] = []

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "failure")
        self.assertIn("cancelled", result.description)

    def test_full_ci_admission_requires_current_workflow_definition_revision(self):
        api = FakeApi()
        add_full_ci(api)
        admitted = next(
            item for item in api.jobs[30] if item["name"] == MODULE.FULL_CI_ADMITTED_JOB
        )
        admitted["steps"] = [
            step for step in admitted["steps"]
            if not step["name"].startswith("Verify workflow definition revision ")
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertNotEqual(result.state, "success")
        self.assertIn("workflow definition", result.description)

    def test_stale_full_ci_workflow_definition_revision_cannot_pass(self):
        api = FakeApi()
        add_full_ci(api)
        admitted = next(
            item for item in api.jobs[30] if item["name"] == MODULE.FULL_CI_ADMITTED_JOB
        )
        definition_step = next(
            step for step in admitted["steps"]
            if step["name"].startswith("Verify workflow definition revision ")
        )
        definition_step["name"] = "Verify workflow definition revision " + MERGE_B

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertNotEqual(result.state, "success")
        self.assertIn("workflow definition", result.description)

    def test_wrong_workflow_id_cannot_satisfy_a_path_and_job_match(self):
        api = FakeApi()
        add_full_ci(api)
        api.runs[MODULE.FULL_CI_WORKFLOW][0]["workflow_id"] = TRUSTED_WORKFLOW_ID + 1

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "pending")

    def test_workflow_id_is_resolved_from_the_active_expected_workflow(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        requests = []

        def request(method, path):
            requests.append((method, path))
            return {
                "id": TRUSTED_WORKFLOW_ID,
                "path": "kdlbs/kandev/.github/workflows/full-ci.yml@refs/heads/main",
                "state": "active",
            }

        api.request = request

        self.assertEqual(api.get_workflow_id(MODULE.FULL_CI_WORKFLOW), TRUSTED_WORKFLOW_ID)
        self.assertEqual(
            requests,
            [("GET", "/repos/kdlbs/kandev/actions/workflows/full-ci.yml")],
        )

    def test_attempt_history_retains_untouched_jobs_but_replaces_retried_verdicts(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        marker = job(MODULE.FULL_CI_ADMITTED_JOB, "success")
        old = job("Retried job", "success")
        latest = job("Retried job", "failure")
        attempts = {1: [marker, old], 2: [latest]}

        def request(method, path, params):
            self.assertEqual(method, "GET")
            self.assertEqual(params, {"per_page": 50, "page": 1})
            paths = {f"/repos/kdlbs/kandev/actions/runs/30/attempts/{n}/jobs": n for n in attempts}
            rows = attempts[paths[path]]
            return {"total_count": len(rows), "jobs": rows}

        api.request = request
        self.assertEqual(api.list_jobs({"id": 30, "run_attempt": 2}), [marker, latest])

    def test_job_history_uses_50_item_pages_until_the_reported_count_is_complete(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        rows = [job(f"Job {index}") for index in range(65)]
        requests = []

        def request(method, path, params):
            requests.append((method, path, params))
            start = (params["page"] - 1) * params["per_page"]
            return {"total_count": len(rows), "jobs": rows[start : start + params["per_page"]]}

        api.request = request

        result = api.list_jobs({"id": 30, "run_attempt": 1})

        self.assertEqual(len(result), 65)
        self.assertEqual(
            [request[2] for request in requests],
            [{"per_page": 50, "page": 1}, {"per_page": 50, "page": 2}],
        )

    def test_job_history_retries_only_transient_server_errors_with_bounded_waits(self):
        for status_code in (502, 503, 504):
            with self.subTest(status_code=status_code):
                api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
                response = {"total_count": 1, "jobs": [job("Backend")]}
                requests = []

                def request(method, path, params):
                    requests.append(params)
                    if len(requests) == 1:
                        raise MODULE.GitHubHttpError(status_code, method, path, "temporary")
                    return response

                api.request = request
                with patch.object(MODULE.time, "sleep") as sleep:
                    self.assertEqual(api.list_jobs({"id": 30, "run_attempt": 1}), response["jobs"])

                self.assertEqual(requests, [{"per_page": 50, "page": 1}] * 2)
                sleep.assert_called_once_with(1)

    def test_job_history_does_not_retry_other_http_errors(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        requests = []

        def request(method, path, params):
            requests.append(params)
            raise MODULE.GitHubHttpError(500, method, path, "server error")

        api.request = request
        with patch.object(MODULE.time, "sleep") as sleep:
            with self.assertRaises(MODULE.GitHubHttpError):
                api.list_jobs({"id": 30, "run_attempt": 1})

        self.assertEqual(requests, [{"per_page": 50, "page": 1}])
        sleep.assert_not_called()

    def test_job_history_stops_after_the_bounded_transient_error_retries(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        requests = []

        def request(method, path, params):
            requests.append(params)
            raise MODULE.GitHubHttpError(503, method, path, "temporary")

        api.request = request
        with patch.object(MODULE.time, "sleep") as sleep:
            with self.assertRaises(MODULE.GitHubHttpError):
                api.list_jobs({"id": 30, "run_attempt": 1})

        self.assertEqual(requests, [{"per_page": 50, "page": 1}] * 3)
        self.assertEqual([call.args[0] for call in sleep.call_args_list], [1, 2])

    def test_job_history_rejects_an_incomplete_page_sequence(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        rows = [job(f"Job {index}") for index in range(50)]

        def request(_method, _path, params):
            if params["page"] == 1:
                return {"total_count": 51, "jobs": rows}
            return {"total_count": 51, "jobs": []}

        api.request = request
        with self.assertRaisesRegex(MODULE.GateError, "incomplete pages"):
            api.list_jobs({"id": 30, "run_attempt": 1})

    def test_pull_request_review_history_uses_the_expected_repository_endpoint(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        requests = []

        def request(method, path, params=None):
            requests.append((method, path, params))
            return []

        api.request = request

        self.assertEqual(api.list_pull_request_reviews(42), [])
        self.assertEqual(
            requests,
            [("GET", "/repos/kdlbs/kandev/pulls/42/reviews", {"per_page": 100, "page": 1})],
        )

    def test_commit_status_history_uses_the_expected_repository_endpoint(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        requests = []

        def request(method, path, params=None):
            requests.append((method, path, params))
            return []

        api.request = request

        self.assertEqual(api.list_statuses(HEAD_A), [])
        self.assertEqual(
            requests,
            [(
                "GET",
                f"/repos/kdlbs/kandev/commits/{HEAD_A}/statuses",
                {"per_page": 100, "page": 1},
            )],
        )

    def test_full_ci_child_inventory_and_sso_scope_match_trusted_workflows(self):
        root = Path(__file__).parents[2]
        full_ci = yaml.safe_load((root / ".github/workflows/full-ci.yml").read_text(encoding="utf-8"))
        for job_name in FULL_CI_CALL_JOBS:
            with self.subTest(call_job=job_name):
                self.assertIn(job_name, {
                    item.get("name") for item in full_ci["jobs"].values()
                })
        for job_name, workflow in zip(FULL_CI_CALL_JOBS, MODULE.FULL_CI_CHILD_WORKFLOWS):
            with self.subTest(call_job=job_name, workflow=workflow):
                matches = [
                    item
                    for item in full_ci["jobs"].values()
                    if item.get("name") == job_name
                ]
                self.assertEqual(len(matches), 1)
                self.assertEqual(matches[0].get("uses"), f"./.github/workflows/{workflow}")

        child_workflows = (
            ("backend-tests.yml", "Backend full suite / Backend suite verdict"),
            ("frontend-tests.yml", "Frontend full suite / Frontend suite verdict"),
            ("e2e-tests.yml", "E2E full suite / E2E suite verdict"),
            ("sso-account-lifecycle-validation.yml", "SSO full suite / SSO suite verdict"),
        )
        for filename, qualified_name in child_workflows:
            with self.subTest(child=qualified_name):
                workflow = yaml.safe_load(
                    (root / ".github/workflows" / filename).read_text(encoding="utf-8")
                )
                self.assertIn(qualified_name.rsplit(" / ", 1)[1], str(workflow["jobs"]))

        sso_workflow = (root / ".github/workflows/sso-account-lifecycle-validation.yml").read_text(encoding="utf-8")
        path_block = sso_workflow.split("    paths:\n")[1].split("  workflow_dispatch:")[0]
        workflow_paths = [
            line.strip()[2:]
            for line in path_block.splitlines()
            if line.strip().startswith("- ")
        ]
        self.assertEqual(MODULE.SSO_PATHS, tuple(workflow_paths))

    def test_sso_single_directory_patterns_do_not_cross_directories(self):
        base = "apps/backend/internal/backendapp/"
        self.assertTrue(MODULE.sso_applicable_to_paths([base + "sso_fixtures.json"]))
        self.assertFalse(MODULE.sso_applicable_to_paths([base + "sso_fixtures/case.json"]))
        self.assertTrue(MODULE.sso_applicable_to_paths(["apps/backend/internal/auth/store/sqlite.go"]))

    def test_repository_qualified_workflow_paths_are_accepted_only_for_the_base_repository(self):
        expected = ".github/workflows/backend-tests.yml"
        qualified = f"kdlbs/kandev/{expected}@refs/heads/main"

        self.assertEqual(MODULE.workflow_path(qualified, "kdlbs/kandev"), expected)
        self.assertNotEqual(
            MODULE.workflow_path(f"other/repo/{expected}@refs/heads/main", "kdlbs/kandev"),
            expected,
        )

    def test_current_full_ci_run_accepts_github_repository_qualified_workflow_paths(self):
        api = FakeApi()
        add_full_ci(api)
        full_ci_run = api.runs[MODULE.FULL_CI_WORKFLOW][0]
        full_ci_run["path"] = "kdlbs/kandev/.github/workflows/full-ci.yml@refs/pull/42/merge"
        for reference in full_ci_run["referenced_workflows"]:
            reference["path"] = f"kdlbs/kandev/{reference['path']}@refs/heads/main"

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)
        target = MODULE.resolve_status_target(api, "workflow_run", {
            "workflow_run": full_ci_run,
        })

        self.assertEqual(result.state, "success")
        self.assertEqual(target, HEAD_A)

    def test_irrelevant_sso_may_be_skipped_when_its_declared_workflow_is_referenced(self):
        api = FakeApi()
        add_full_ci(api)

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "success")
        self.assertEqual(
            MODULE.job_by_name(api.jobs[30], FULL_CI_CALL_JOBS[3])["conclusion"],
            "skipped",
        )

    def test_irrelevant_sso_rejects_stale_declared_workflow_revision(self):
        api = FakeApi()
        add_full_ci(api)
        sso_reference = next(
            item for item in api.runs[MODULE.FULL_CI_WORKFLOW][0]["referenced_workflows"]
            if item["path"].endswith("sso-account-lifecycle-validation.yml")
        )
        sso_reference["sha"] = MERGE_B

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "pending")
        self.assertIn("sso-account-lifecycle-validation.yml", result.description)

    def test_irrelevant_sso_requires_its_declared_workflow_reference(self):
        api = FakeApi()
        add_full_ci(api)
        api.runs[MODULE.FULL_CI_WORKFLOW][0]["referenced_workflows"] = [
            item for item in api.runs[MODULE.FULL_CI_WORKFLOW][0]["referenced_workflows"]
            if not item["path"].endswith("sso-account-lifecycle-validation.yml")
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn("sso-account-lifecycle-validation.yml", result.description)

    def test_irrelevant_sso_executes_child_verdict_instead_of_ignoring_failure(self):
        api = FakeApi()
        add_full_ci(api)
        api.jobs[30] = [
            item for item in api.jobs[30]
            if item["name"] != FULL_CI_CALL_JOBS[3]
        ]
        api.jobs[30].append(job(FULL_CI_CHILD_VERDICTS[3], "failure"))

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "failure")
        self.assertIn(FULL_CI_CHILD_VERDICTS[3], result.description)

    def test_skipped_sso_call_cannot_emit_an_executed_child_verdict(self):
        api = FakeApi()
        add_full_ci(api)
        api.jobs[30].append(job(FULL_CI_CHILD_VERDICTS[3]))

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn("skipped SSO call", result.description)

    def test_irrelevant_sso_requires_an_explicit_skipped_call(self):
        api = FakeApi()
        add_full_ci(api)
        api.jobs[30] = [
            item for item in api.jobs[30]
            if item["name"] != FULL_CI_CALL_JOBS[3]
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn("explicit SSO skip", result.description)

    def test_changed_workflow_definition_requires_current_independent_review(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": ".github/workflows/full-ci.yml",
            "status": "modified",
        }])
        add_full_ci(api, sso_required=True)

        result = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result.state, "pending")
        self.assertIn("review", result.description)

    def test_current_repository_member_review_allows_changed_workflow_definition(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": ".github/workflows/full-ci.yml",
            "status": "modified",
        }])
        api.pull_reviews = [{
            "id": 101,
            "user": {"id": 2, "login": "maintainer", "type": "User"},
            "author_association": "MEMBER",
            "state": "APPROVED",
            "commit_id": HEAD_A,
            "submitted_at": "2026-12-25T00:00:00Z",
        }]
        add_full_ci(api, sso_required=True)

        result = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result.state, "success")

    def test_only_a_persons_repository_branch_needs_no_workflow_approval(self):
        requested = [pull_review(101, 2, "maintainer", "CHANGES_REQUESTED", "2026-12-25T00:00:00Z")]
        for repo_id, author_type, reviews, state in (
            (BASE_REPO_ID, "User", [], "success"),
            (BASE_REPO_ID, "User", requested, "pending"),
            (BASE_REPO_ID, "Bot", [], "pending"),
            (BASE_REPO_ID, None, [], "pending"),
            (101, "User", [], "pending"),
            (None, "User", [], "pending"),
        ):
            current = pull(repo_id=repo_id)
            current["changed_files"] = 1
            current["user"]["type"] = author_type
            api = FakeApi(pull_requests=[current], pull_files=[{
                "filename": ".github/workflows/full-ci.yml",
                "status": "modified",
            }])
            api.pull_reviews = reviews
            add_full_ci(api, sso_required=True)
            for value in api.runs[MODULE.FULL_CI_WORKFLOW]:
                value["head_repository"]["id"] = repo_id
                value["pull_requests"][0]["head"]["repo"]["id"] = repo_id

            with self.subTest(repo_id=repo_id, author_type=author_type, reviews=len(reviews)):
                result = MODULE.workflow_definition_review_decision(
                    api, current, [".github/workflows/full-ci.yml"], None)
                self.assertEqual("success" if result is None else result.state, state)

    def test_change_request_outlives_a_new_push(self):
        def old(review_id, state, minute):
            return dict(pull_review(review_id, 2, "maintainer", state, f"2026-12-25T00:{minute}:00Z"),
                        commit_id=HEAD_B)

        approval = pull_review(110, 3, "other", "APPROVED", "2026-12-25T02:00:00Z")
        for repo_id in (BASE_REPO_ID, 101):
            current = pull(repo_id=repo_id)
            current["user"]["type"] = "User"
            for reviews, blocked in (
                ([old(101, "CHANGES_REQUESTED", "00"), approval], True),
                ([old(101, "CHANGES_REQUESTED", "00"), old(102, "APPROVED", "01"), approval], False),
                ([old(101, "DISMISSED", "00"), approval], False),
            ):
                api = FakeApi(pull_requests=[current])
                api.pull_reviews = reviews
                with self.subTest(repo_id=repo_id, states=[review["state"] for review in reviews]):
                    result = MODULE.workflow_definition_review_decision(
                        api, current, [".github/workflows/full-ci.yml"], None)
                    self.assertEqual(result is not None, blocked)

    def test_shared_head_is_not_exempt_from_workflow_approval(self):
        current = pull(repo_id=BASE_REPO_ID)
        current["user"]["type"] = "User"
        for others, blocked in (
            ([current], False),
            ([current, pull(repo_id=BASE_REPO_ID, number=43)], True),
            ([current, pull(HEAD_B, repo_id=BASE_REPO_ID, number=43)], False),
            ([], True),
        ):
            api = FakeApi(pull_requests=[current])
            api.list_pull_requests_for_commit = lambda sha, others=others: others
            with self.subTest(others=[(item["number"], item["head"]["sha"][:1]) for item in others]):
                result = MODULE.workflow_definition_review_decision(
                    api, current, [".github/workflows/full-ci.yml"], None)
                self.assertEqual(result is not None, blocked)

    def test_unavailable_workflow_review_history_cannot_pass(self):
        current = pull()
        current["changed_files"] = 1

        class ReviewsUnavailableApi(FakeApi):
            def list_pull_request_reviews(self, number):
                raise MODULE.GateError("review history page missing")

        api = ReviewsUnavailableApi(pull_requests=[current], pull_files=[{
            "filename": ".github/workflows/full-ci.yml",
            "status": "modified",
        }])
        add_full_ci(api, sso_required=True)

        result = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn("review history page missing", result.description)

    def test_workflow_approval_must_be_current_and_from_an_independent_repository_member(self):
        current = pull()
        current["changed_files"] = 1
        invalid_review_sets = (
            [{
                "id": 101,
                "user": {"id": 2, "login": "maintainer", "type": "User"},
                "author_association": "MEMBER",
                "state": "APPROVED",
                "commit_id": HEAD_B,
                "submitted_at": "2026-12-25T00:00:00Z",
            }],
            [{
                "id": 102,
                "user": {"id": 1, "login": "renamed-contributor", "type": "User"},
                "author_association": "MEMBER",
                "state": "APPROVED",
                "commit_id": HEAD_A,
                "submitted_at": "2026-12-25T00:00:00Z",
            }],
            [{
                "id": 106,
                "user": {"id": 1, "login": "CONTRIBUTOR", "type": "User"},
                "author_association": "MEMBER",
                "state": "APPROVED",
                "commit_id": HEAD_A,
                "submitted_at": "2026-12-25T00:00:00Z",
            }],
            [{
                "id": 103,
                "user": {"id": 3, "login": "outsider", "type": "User"},
                "author_association": "CONTRIBUTOR",
                "state": "APPROVED",
                "commit_id": HEAD_A,
                "submitted_at": "2026-12-25T00:00:00Z",
            }],
            [
                {
                    "id": 104,
                    "user": {"id": 2, "login": "maintainer", "type": "User"},
                    "author_association": "MEMBER",
                    "state": "APPROVED",
                    "commit_id": HEAD_A,
                    "submitted_at": "2026-12-25T00:00:00Z",
                },
                {
                    "id": 105,
                    "user": {"id": 2, "login": "maintainer", "type": "User"},
                    "author_association": "MEMBER",
                    "state": "CHANGES_REQUESTED",
                    "commit_id": HEAD_A,
                    "submitted_at": "2026-12-25T01:00:00Z",
                },
            ],
            [{
                "id": 107,
                "user": {"id": 4, "login": "automated-reviewer[bot]", "type": "Bot"},
                "author_association": "MEMBER",
                "state": "APPROVED",
                "commit_id": HEAD_A,
                "submitted_at": "2026-12-25T00:00:00Z",
            }],
        )
        for reviews in invalid_review_sets:
            with self.subTest(reviews=reviews):
                api = FakeApi(pull_requests=[current], pull_files=[{
                    "filename": ".github/workflows/full-ci.yml",
                    "status": "modified",
                }])
                api.pull_reviews = reviews
                add_full_ci(api, sso_required=True)

                result = MODULE.evaluate_full_ci(api, current, MERGE_A)

                self.assertEqual(result.state, "pending")
                self.assertIn("review", result.description)

    def test_neutral_comments_do_not_replace_decisive_review_state(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": ".github/workflows/full-ci.yml",
            "status": "modified",
        }])
        add_full_ci(api, sso_required=True)
        api.pull_reviews = [
            pull_review(101, 2, "maintainer-a", "APPROVED", "2026-12-25T00:00:00Z"),
            pull_review(102, 3, "maintainer-b", "CHANGES_REQUESTED", "2026-12-25T01:00:00Z"),
            pull_review(103, 3, "maintainer-b", "COMMENTED", "2026-12-25T02:00:00Z"),
        ]

        result_with_active_change_request = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result_with_active_change_request.state, "pending")
        self.assertIn("requests changes", result_with_active_change_request.description)

        api.pull_reviews = [
            pull_review(104, 2, "maintainer-a", "APPROVED", "2026-12-25T00:00:00Z"),
            pull_review(105, 2, "maintainer-a", "COMMENTED", "2026-12-25T01:00:00Z"),
        ]

        result_with_approval_and_neutral_comment = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result_with_approval_and_neutral_comment.state, "success")

    def test_workflow_review_history_uses_stable_reviewer_identity(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": ".github/workflows/full-ci.yml",
            "status": "modified",
        }])
        api.pull_reviews = [
            pull_review(101, 2, "maintainer-before-rename", "APPROVED", "2026-12-25T00:00:00Z"),
            pull_review(102, 2, "maintainer-after-rename", "DISMISSED", "2026-12-25T01:00:00Z"),
        ]
        add_full_ci(api, sso_required=True)

        result = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result.state, "pending")
        self.assertIn("independent review", result.description)

    def test_fork_review_signal_resolves_current_head_without_run_pr_association(self):
        api = FakeApi(pull_requests=[pull(repo_id=101)])
        event = {"workflow_run": review_signal_run()}

        target = MODULE.resolve_status_target(
            api,
            "workflow_run",
            event,
            review_pull_number=42,
            review_head_sha=HEAD_A,
        )

        self.assertEqual(target, HEAD_A)
        self.assertEqual(api.pull_reads, 1)

    def test_review_signal_requires_trusted_workflow_identity_and_live_main_pr(self):
        api = FakeApi(pull_requests=[pull(repo_id=101)])
        cases = [
            ({**review_signal_run(), "workflow_id": TRUSTED_WORKFLOW_ID + 1}, "wrong workflow"),
            ({**review_signal_run(), "repository": {"full_name": "attacker/repo"}}, "wrong repository"),
        ]
        for signal_run, label in cases:
            with self.subTest(signal=label):
                self.assertEqual(
                    MODULE.resolve_status_target(
                        api,
                        "workflow_run",
                        {"workflow_run": signal_run},
                        review_pull_number=42,
                        review_head_sha=HEAD_A,
                    ),
                    "",
                )
        with self.assertRaisesRegex(MODULE.GateError, "manually reconcile"):
            MODULE.resolve_status_target(
                api,
                "workflow_run",
                {"workflow_run": review_signal_run()},
                review_pull_number=0,
            )

        closed_pr = pull(repo_id=101)
        closed_pr["state"] = "closed"
        api.pull_requests = [closed_pr]
        self.assertEqual(
            MODULE.resolve_status_target(
                api,
                "workflow_run",
                {"workflow_run": review_signal_run()},
                review_pull_number=42,
                review_head_sha=HEAD_A,
            ),
            "",
        )

        wrong_base = pull(repo_id=101)
        wrong_base["base"]["ref"] = "release"
        api.pull_requests = [wrong_base]
        self.assertEqual(
            MODULE.resolve_status_target(
                api,
                "workflow_run",
                {"workflow_run": review_signal_run()},
                review_pull_number=42,
                review_head_sha=HEAD_A,
            ),
            "",
        )

        wrong_repository = pull(repo_id=101)
        wrong_repository["base"]["repo"]["full_name"] = "other/repository"
        api.pull_requests = [wrong_repository]
        self.assertEqual(
            MODULE.resolve_status_target(
                api,
                "workflow_run",
                {"workflow_run": review_signal_run()},
                review_pull_number=42,
                review_head_sha=HEAD_A,
            ),
            "",
        )

    def test_review_signal_rejects_conflicting_or_ambiguous_pr_associations(self):
        mismatched = review_signal_run()
        mismatched["pull_requests"] = [review_signal_association(73)]
        multiple = review_signal_run()
        multiple["pull_requests"] = [
            review_signal_association(42),
            review_signal_association(73),
        ]
        for signal_run in (mismatched, multiple):
            with self.subTest(associations=signal_run["pull_requests"]):
                api = FakeApi(pull_requests=[pull(repo_id=101)])
                with self.assertRaisesRegex(MODULE.GateError, "ambiguous or conflicting"):
                    MODULE.resolve_status_target(
                        api,
                        "workflow_run",
                        {"workflow_run": signal_run},
                        review_pull_number=42,
                        review_head_sha=HEAD_A,
                    )
                self.assertEqual(api.pull_reads, 0)

    def test_review_signal_missing_artifact_does_not_trust_a_refreshed_association_head(self):
        signal_run = review_signal_run()
        association = review_signal_association()
        association["head"]["sha"] = HEAD_B
        signal_run["pull_requests"] = [association]
        api = FakeApi(pull_requests=[pull(head=HEAD_B, repo_id=101)])

        with self.assertRaisesRegex(MODULE.GateError, "event-time source-head SHA"):
            MODULE.resolve_status_target(
                api,
                "workflow_run",
                {"workflow_run": signal_run},
                review_pull_number=None,
            )
        self.assertEqual(api.pull_reads, 0)

    def test_review_signal_without_safe_locator_requires_manual_reconciliation(self):
        api = FakeApi(pull_requests=[pull(repo_id=101)])

        with self.assertRaisesRegex(MODULE.GateError, "manually reconcile"):
            MODULE.resolve_status_target(
                api,
                "workflow_run",
                {"workflow_run": review_signal_run()},
                review_pull_number=None,
            )
        self.assertEqual(api.pull_reads, 0)

    def test_review_signal_does_not_publish_after_the_live_head_moves(self):
        api = FakeApi(pull_requests=[pull(head=HEAD_B, repo_id=101)])
        environment = {
            "GITHUB_EVENT_NAME": "workflow_run",
            "GITHUB_EVENT_PATH": "",
            "GITHUB_REPOSITORY": "kdlbs/kandev",
            "GITHUB_TOKEN": "publisher-token",
            "GITHUB_STATUS_TARGET_SHA": HEAD_B,
            "GITHUB_REVIEW_SIGNAL_PULL_NUMBER": "42",
            "GITHUB_REVIEW_SIGNAL_HEAD_SHA": HEAD_A,
        }

        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            event_path.write_text(json.dumps({
                "action": "completed",
                "workflow_run": review_signal_run(),
            }), encoding="utf-8")
            environment["GITHUB_EVENT_PATH"] = str(event_path)
            with patch.dict(os.environ, environment), \
                    patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(sys, "argv", ["full-ci-gate.py"]):
                self.assertEqual(MODULE.main(), 0)

        self.assertEqual(api.statuses, [])

    def test_delayed_failed_review_signal_cannot_hold_a_newer_head(self):
        api = FakeApi(pull_requests=[pull(head=HEAD_B, repo_id=BASE_REPO_ID)])
        association = run("backend-tests.yml", MERGE_A, repo_id=BASE_REPO_ID)["pull_requests"][0]
        failed_signal = dict(review_signal_run(), pull_requests=[association])
        event = {"workflow_run": failed_signal}
        failed_signal["conclusion"] = "failure"
        self.assertEqual(MODULE.resolve_status_target(api, "workflow_run", event, 42, HEAD_A), "")
        # Base movement conflicts with the association even when the signal head is stale.
        moved = FakeApi(pull_requests=[pull(head=HEAD_B, repo_id=BASE_REPO_ID, base=BASE_B)])
        with self.assertRaisesRegex(MODULE.GateError, "ambiguous or conflicting"):
            MODULE.resolve_status_target(moved, "workflow_run", event, 42, HEAD_A)
        with self.assertRaisesRegex(MODULE.GateError, "event-time"):
            MODULE.resolve_status_target(api, "workflow_run", event, 42, None)
        environment = {
            "GITHUB_EVENT_NAME": "workflow_run",
            "GITHUB_EVENT_PATH": "",
            "GITHUB_REPOSITORY": "kdlbs/kandev",
            "GITHUB_TOKEN": "publisher-token",
            "GITHUB_STATUS_TARGET_SHA": HEAD_B,
            "GITHUB_REVIEW_SIGNAL_PULL_NUMBER": "42",
            "GITHUB_REVIEW_SIGNAL_HEAD_SHA": HEAD_A,
        }

        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            environment["GITHUB_EVENT_PATH"] = str(event_path)
            for associations in ([association], []):
                event_path.write_text(json.dumps({
                    "action": "completed",
                    "workflow_run": dict(failed_signal, pull_requests=associations),
                }), encoding="utf-8")
                with patch.dict(os.environ, environment), \
                        patch.object(MODULE, "GitHubApi", return_value=api), \
                        patch.object(sys, "argv", ["full-ci-gate.py"]):
                    self.assertEqual(MODULE.main(), 0)

        self.assertEqual(api.statuses, [])

    def test_review_signal_head_must_match_its_pr_association(self):
        api = FakeApi(pull_requests=[pull(repo_id=101)])
        failed_signal = review_signal_run()
        failed_signal["conclusion"] = "failure"
        association = review_signal_association()
        association["head"]["sha"] = HEAD_B
        failed_signal["pull_requests"] = [association]
        environment = {
            "GITHUB_EVENT_NAME": "workflow_run",
            "GITHUB_EVENT_PATH": "",
            "GITHUB_REPOSITORY": "kdlbs/kandev",
            "GITHUB_TOKEN": "publisher-token",
            "GITHUB_STATUS_TARGET_SHA": HEAD_A,
            "GITHUB_REVIEW_SIGNAL_PULL_NUMBER": "42",
            "GITHUB_REVIEW_SIGNAL_HEAD_SHA": HEAD_A,
        }

        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            event_path.write_text(json.dumps({
                "action": "completed",
                "workflow_run": failed_signal,
            }), encoding="utf-8")
            environment["GITHUB_EVENT_PATH"] = str(event_path)
            with patch.dict(os.environ, environment), \
                    patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(sys, "argv", ["full-ci-gate.py"]):
                with self.assertRaisesRegex(MODULE.GateError, "conflicts"):
                    MODULE.main()

        self.assertEqual(api.statuses, [])

    def test_direct_review_event_cannot_write_with_read_only_fork_credentials(self):
        api = FakeApi()
        environment = {
            "GITHUB_EVENT_NAME": "pull_request_review",
            "GITHUB_EVENT_PATH": "",
            "GITHUB_REPOSITORY": "kdlbs/kandev",
            "GITHUB_TOKEN": "read-only-fork-token",
            "GITHUB_STATUS_TARGET_SHA": HEAD_A,
        }

        def reject_status_write(*_args, **_kwargs):
            raise AssertionError("pull_request_review credentials must not publish statuses")

        api.create_status = reject_status_write
        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            event_path.write_text(json.dumps({
                "action": "submitted",
                "pull_request": {"number": 42},
                "review": {"state": "approved", "commit_id": HEAD_A},
            }), encoding="utf-8")
            environment["GITHUB_EVENT_PATH"] = str(event_path)
            with patch.dict(os.environ, environment), \
                    patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(sys, "argv", ["full-ci-gate.py"]):
                with self.assertRaisesRegex(MODULE.GateError, "unsupported event"):
                    MODULE.main()

        self.assertEqual(api.statuses, [])

    def test_review_signal_reconciles_same_head_without_push_or_request_label(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": ".github/workflows/full-ci.yml",
            "status": "modified",
        }])
        add_quick_checks(api)
        add_full_ci(api, sso_required=True)

        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            environment = {
                "GITHUB_EVENT_NAME": "workflow_run",
                "GITHUB_EVENT_PATH": str(event_path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "test-token",
                "GITHUB_STATUS_TARGET_SHA": HEAD_A,
                "GITHUB_REVIEW_SIGNAL_PULL_NUMBER": "42",
                "GITHUB_REVIEW_SIGNAL_HEAD_SHA": HEAD_A,
                "GITHUB_RUN_ID": "77",
                "GITHUB_SERVER_URL": "https://github.com",
                "GITHUB_STEP_SUMMARY": "",
            }

            def reconcile_review_event(action, state):
                event_path.write_text(json.dumps({
                    "action": "completed",
                    "workflow_run": review_signal_run(),
                }), encoding="utf-8")
                with patch.dict(os.environ, environment), \
                        patch.object(MODULE, "GitHubApi", return_value=api), \
                        patch.object(sys, "argv", ["full-ci-gate.py"]):
                    self.assertEqual(MODULE.main(), 0)
                return api.statuses[-1]

            self.assertEqual(reconcile_review_event("submitted", "commented")[1], "pending")
            api.pull_reviews = [
                pull_review(101, 2, "maintainer-a", "APPROVED", "2026-12-25T00:00:00Z"),
            ]
            self.assertEqual(reconcile_review_event("submitted", "approved")[1], "success")
            api.pull_reviews.append(
                pull_review(102, 2, "maintainer-a", "DISMISSED", "2026-12-25T01:00:00Z")
            )
            self.assertEqual(reconcile_review_event("dismissed", "dismissed")[1], "pending")
            api.pull_reviews.append(
                pull_review(103, 3, "maintainer-b", "APPROVED", "2026-12-25T02:00:00Z")
            )
            self.assertEqual(reconcile_review_event("submitted", "approved")[1], "success")
            api.pull_reviews.append(
                pull_review(104, 4, "maintainer-c", "CHANGES_REQUESTED", "2026-12-25T03:00:00Z")
            )
            self.assertEqual(reconcile_review_event("submitted", "changes_requested")[1], "pending")
            self.assertEqual(reconcile_review_event("edited", "changes_requested")[1], "pending")
            self.assertEqual([sha for sha, _, _, _ in api.statuses], [HEAD_A] * 6)

    def test_failed_review_signal_with_artifact_invalidates_green_and_does_not_cancel_runs(self):
        api = FakeApi(pull_requests=[pull()])
        api.pull_reviews = [
            pull_review(101, 2, "maintainer-a", "APPROVED", "2026-12-25T00:00:00Z"),
        ]
        api.statuses = [(HEAD_A, "success", "previous approval", None)]
        old_run = run(
            MODULE.FULL_CI_WORKFLOW,
            MERGE_B,
            status="in_progress",
            conclusion=None,
            head=HEAD_B,
            run_id=99,
        )
        old_run["head_branch"] = "topic"
        api.runs[MODULE.FULL_CI_WORKFLOW] = [old_run]
        failed_signal = review_signal_run()
        failed_signal["conclusion"] = "failure"

        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            event_path.write_text(json.dumps({
                "action": "completed",
                "workflow_run": failed_signal,
            }), encoding="utf-8")
            environment = {
                "GITHUB_EVENT_NAME": "workflow_run",
                "GITHUB_EVENT_PATH": str(event_path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "publisher-token",
                "GITHUB_STATUS_TARGET_SHA": HEAD_A,
                "GITHUB_REVIEW_SIGNAL_PULL_NUMBER": "42",
                "GITHUB_REVIEW_SIGNAL_HEAD_SHA": HEAD_A,
                "GITHUB_RUN_ID": "77",
                "GITHUB_SERVER_URL": "https://github.com",
                "GITHUB_STEP_SUMMARY": "",
            }
            with patch.dict(os.environ, environment), \
                    patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(sys, "argv", ["full-ci-gate.py"]):
                self.assertEqual(MODULE.main(), 0)

        self.assertEqual(api.statuses[-1][0:2], (HEAD_A, "pending"))
        self.assertIn("Review signal failed", api.statuses[-1][2])
        self.assertEqual(api.cancelled_runs, [])

    # @covers AC-CI-VERIFY-006.3
    def test_refresh_burst(self):
        def replay(replace_pending):
            api = FakeApi()
            add_quick_checks(api)
            add_full_ci(api)
            writes = api.create_status
            pending = []

            def race(*args):
                # New evidence arrives after the active writer's final read.
                api.runs["frontend-tests.yml"][0]["conclusion"] = "cancelled"
                for waiter in (101, 102, 103):
                    if replace_pending:
                        pending.clear()
                    pending.append(waiter)
                pending.remove(103)
                writes(*args)

            def publish(**options):
                MODULE.reconcile_pull(api, 42, HEAD_A, cancel_obsolete_runs=False, **options)

            with patch.object(api, "create_status", side_effect=race):
                publish()
            for _ in pending:
                publish()
            return pending, api

        lost, stale = replay(True)
        self.assertEqual(lost, [])
        self.assertEqual(stale.statuses[-1][1], "success")
        survivors, api = replay(False)
        self.assertEqual(survivors, [101, 102])
        self.assertEqual([state for _, state, *_ in api.statuses], ["success", "failure", "failure"])
        hold = MODULE.Decision("pending", MODULE.REVIEW_SIGNAL_FAILED_DESCRIPTION)
        MODULE.reconcile_pull(api, 42, HEAD_A, forced_decision=hold)
        api.runs["frontend-tests.yml"][0]["conclusion"] = "success"
        MODULE.reconcile_pull(api, 42, HEAD_A)
        MODULE.reconcile_pull(api, 42, HEAD_A, allow_manual_review_recovery=True)
        self.assertEqual([state for _, state, *_ in api.statuses[-3:]], ["pending", "pending", "success"])

    # @covers AC-CI-VERIFY-005.1
    def test_failed_signal_interleavings(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": ".github/workflows/full-ci.yml",
            "status": "modified",
        }])
        api.pull_reviews = [
            pull_review(101, 2, "maintainer-a", "APPROVED", "2026-12-25T00:00:00Z"),
        ]
        add_quick_checks(api)
        add_full_ci(api, sso_required=True)

        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            environment = {
                "GITHUB_EVENT_NAME": "workflow_run",
                "GITHUB_EVENT_PATH": str(event_path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "publisher-token",
                "GITHUB_STATUS_TARGET_SHA": HEAD_A,
                "GITHUB_REVIEW_SIGNAL_PULL_NUMBER": "42",
                "GITHUB_REVIEW_SIGNAL_HEAD_SHA": HEAD_A,
                "GITHUB_RUN_ID": "77",
                "GITHUB_SERVER_URL": "https://github.com",
                "GITHUB_STEP_SUMMARY": "",
            }

            def reconcile(event_name, payload):
                environment["GITHUB_EVENT_NAME"] = event_name
                event_path.write_text(json.dumps(payload), encoding="utf-8")
                with patch.dict(os.environ, environment), \
                        patch.object(MODULE, "GitHubApi", return_value=api), \
                        patch.object(sys, "argv", ["full-ci-gate.py"]):
                    self.assertEqual(MODULE.main(), 0)
                return api.statuses[-1]

            ordinary = api.runs["backend-tests.yml"][0]
            failed = dict(review_signal_run(), conclusion="failure")
            def complete(value):
                return reconcile("workflow_run", {"action": "completed", "workflow_run": value})

            self.assertEqual(complete(ordinary)[1], "success")
            self.assertEqual(complete(failed)[1], "pending")
            for value in (ordinary, dict(ordinary, conclusion="cancelled"), ordinary):
                self.assertIn("Review signal failed", complete(value)[2])
            conflict = review_signal_association()
            conflict["head"]["sha"] = HEAD_B
            with self.assertRaisesRegex(MODULE.GateError, "conflicts"):
                complete(dict(failed, pull_requests=[conflict]))
            reconcile("workflow_dispatch", {"inputs": {"pull_number": "42"}})
            api.pull_requests = [pull(HEAD_B, MERGE_B)]
            complete(failed)
            self.assertEqual([(sha, state) for sha, state, *_ in api.statuses],
                             [(HEAD_A, "success")] + [(HEAD_A, "pending")] * 4 + [(HEAD_A, "success")])

    def test_missing_fork_signal_after_dismissal_requires_manual_dispatch_recovery(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": ".github/workflows/full-ci.yml",
            "status": "modified",
        }])
        api.pull_reviews = [
            pull_review(101, 2, "maintainer-a", "APPROVED", "2026-12-25T00:00:00Z"),
        ]
        add_quick_checks(api)
        add_full_ci(api, sso_required=True)

        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            environment = {
                "GITHUB_EVENT_NAME": "workflow_run",
                "GITHUB_EVENT_PATH": str(event_path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "publisher-token",
                "GITHUB_STATUS_TARGET_SHA": HEAD_A,
                "GITHUB_REVIEW_SIGNAL_PULL_NUMBER": "42",
                "GITHUB_REVIEW_SIGNAL_HEAD_SHA": HEAD_A,
                "GITHUB_RUN_ID": "77",
                "GITHUB_SERVER_URL": "https://github.com",
                "GITHUB_STEP_SUMMARY": "",
            }
            event_path.write_text(json.dumps({
                "action": "completed",
                "workflow_run": review_signal_run(),
            }), encoding="utf-8")
            with patch.dict(os.environ, environment), \
                    patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(sys, "argv", ["full-ci-gate.py"]):
                self.assertEqual(MODULE.main(), 0)
            self.assertEqual(api.statuses[-1][0:2], (HEAD_A, "success"))

            api.pull_reviews.append(
                pull_review(102, 2, "maintainer-a", "DISMISSED", "2026-12-25T01:00:00Z")
            )
            failed_signal = review_signal_run()
            failed_signal["conclusion"] = "failure"
            with self.assertRaisesRegex(MODULE.GateError, "manually reconcile"):
                MODULE.resolve_status_target(
                    api,
                    "workflow_run",
                    {"workflow_run": failed_signal},
                    review_pull_number=None,
                )
            self.assertEqual(api.statuses[-1][0:2], (HEAD_A, "success"))

            event_path.write_text(json.dumps({
                "inputs": {"pull_number": "42"},
            }), encoding="utf-8")
            environment["GITHUB_EVENT_NAME"] = "workflow_dispatch"
            environment["GITHUB_REVIEW_SIGNAL_PULL_NUMBER"] = ""
            with patch.dict(os.environ, environment), \
                    patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(sys, "argv", ["full-ci-gate.py"]):
                self.assertEqual(MODULE.main(), 0)

        self.assertEqual(api.statuses[-1][0:2], (HEAD_A, "pending"))
        self.assertEqual(api.cancelled_runs, [])

    def test_cancel_obsolete_mode_runs_only_for_synchronize(self):
        current = pull(HEAD_B, MERGE_B)
        current["head"]["ref"] = "topic"
        api = FakeApi(pull_requests=[current])
        old_run = run(
            MODULE.FULL_CI_WORKFLOW,
            MERGE_A,
            status="in_progress",
            conclusion=None,
            head=HEAD_A,
            run_id=41,
        )
        old_run["head_branch"] = "topic"
        api.runs[MODULE.FULL_CI_WORKFLOW] = [old_run]

        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            event_path.write_text(json.dumps({
                "action": "synchronize",
                "pull_request": {"number": 42},
            }), encoding="utf-8")
            environment = {
                "GITHUB_EVENT_NAME": "pull_request_target",
                "GITHUB_EVENT_PATH": str(event_path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "canceller-token",
            }
            with patch.dict(os.environ, environment), \
                    patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(sys, "argv", ["full-ci-gate.py", "--cancel-obsolete"]):
                self.assertEqual(MODULE.main(), 0)

        self.assertEqual(api.cancelled_runs, [41])
        self.assertEqual(api.statuses, [])

    def test_cancel_obsolete_mode_rejects_non_synchronize_events(self):
        api = FakeApi()
        with tempfile.TemporaryDirectory() as directory:
            event_path = Path(directory) / "event.json"
            event_path.write_text(json.dumps({
                "action": "completed",
                "workflow_run": review_signal_run(),
            }), encoding="utf-8")
            environment = {
                "GITHUB_EVENT_NAME": "workflow_run",
                "GITHUB_EVENT_PATH": str(event_path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "read-only-token",
            }
            with patch.dict(os.environ, environment), \
                    patch.object(MODULE, "GitHubApi", return_value=api), \
                    patch.object(sys, "argv", ["full-ci-gate.py", "--cancel-obsolete"]):
                with self.assertRaisesRegex(MODULE.GateError, "synchronize"):
                    MODULE.main()

        self.assertEqual(api.cancelled_runs, [])
        self.assertEqual(api.pull_reads, 0)

    def test_review_events_use_read_only_signal_and_trusted_workflow_run_publisher(self):
        root = Path(__file__).parents[2]
        gate = yaml.load(
            (root / ".github/workflows/full-ci-gate.yml").read_text(encoding="utf-8"),
            Loader=yaml.BaseLoader,
        )
        signal_path = root / ".github/workflows/full-ci-review-signal.yml"
        self.assertTrue(signal_path.is_file())
        signal = yaml.load(signal_path.read_text(encoding="utf-8"), Loader=yaml.BaseLoader)

        self.assertNotIn("pull_request_review", gate["on"])
        self.assertIn("workflow_run", gate["on"])
        self.assertIn("Full CI Review Signal", gate["on"]["workflow_run"]["workflows"])
        self.assertEqual(signal["permissions"], {})
        self.assertEqual(signal["jobs"]["relay"]["permissions"], {})
        self.assertEqual(
            signal["on"]["pull_request_review"]["types"],
            ["submitted", "edited", "dismissed"],
        )
        self.assertNotIn("actions/checkout", str(signal["jobs"]))
        self.assertIn("actions/upload-artifact@", str(signal["jobs"]))
        signal_writer = signal["jobs"]["relay"]["steps"][0]
        self.assertEqual(
            signal_writer["env"]["PR_HEAD_SHA"],
            "${{ github.event.pull_request.head.sha }}",
        )
        self.assertIn('if [[ ! "$PR_HEAD_SHA" =~ ^[0-9a-f]{40}$ ]]', signal_writer["run"])
        self.assertIn('"head_sha"', signal_writer["run"])
        self.assertEqual(
            gate["jobs"]["resolve"]["outputs"]["review_head_sha"],
            "${{ steps.review_signal.outputs.head_sha }}",
        )
        self.assertEqual(gate["jobs"]["resolve"]["permissions"]["actions"], "read")
        self.assertEqual(gate["jobs"]["reconcile"]["permissions"]["actions"], "read")
        self.assertEqual(gate["jobs"]["reconcile"]["permissions"]["statuses"], "write")
        self.assertEqual(gate["jobs"]["reconcile"]["concurrency"]["queue"], "max")
        self.assertNotIn("actions: write", gate["jobs"]["reconcile"]["permissions"].values())
        self.assertEqual(
            gate["jobs"]["cancel_obsolete"]["permissions"]["actions"],
            "write",
        )
        self.assertNotIn("statuses", gate["jobs"]["cancel_obsolete"]["permissions"])
        self.assertIn(
            "github.event.action == 'synchronize'",
            gate["jobs"]["cancel_obsolete"]["if"],
        )
        self.assertEqual(gate["on"]["workflow_run"]["types"], ["completed"])
        resolve_steps = {
            step.get("name"): step
            for step in gate["jobs"]["resolve"]["steps"]
            if isinstance(step, dict)
        }
        self.assertTrue(resolve_steps["Download the completed review signal"]["continue-on-error"])
        self.assertTrue(resolve_steps["Read the review signal PR locator"]["continue-on-error"])
        self.assertIn("head_sha", resolve_steps["Read the review signal PR locator"]["run"])
        self.assertIn(
            "PR associations cannot prove the event-time source head",
            resolve_steps["Read the review signal PR locator"]["run"],
        )
        self.assertIn(
            "GITHUB_REVIEW_SIGNAL_HEAD_SHA",
            resolve_steps["Resolve status target SHA"]["env"],
        )
        self.assertEqual(
            gate["jobs"]["reconcile"]["steps"][-1]["env"]["GITHUB_REVIEW_SIGNAL_HEAD_SHA"],
            "${{ needs.resolve.outputs.review_head_sha }}",
        )
        self.assertIn("Manually reconcile", resolve_steps["Resolve status target SHA"]["run"])
        self.assertIn(
            "gh workflow run full-ci-gate.yml --ref main -f pull_number=<PR>",
            resolve_steps["Resolve status target SHA"]["run"],
        )
        self.assertNotIn("Full CI Gate", gate["on"]["workflow_run"]["workflows"])

    def test_expanded_reusable_workflows_do_not_require_synthetic_call_jobs(self):
        api = FakeApi()
        add_full_ci(api)
        self.assertFalse(any(
            item["name"] in FULL_CI_CALL_JOBS[:3] for item in api.jobs[30]
        ))

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "success")

    def test_referenced_child_workflow_must_match_tested_definition_revision(self):
        api = FakeApi()
        add_full_ci(api)
        api.runs[MODULE.FULL_CI_WORKFLOW][0]["referenced_workflows"][0]["sha"] = MERGE_B

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertNotEqual(result.state, "success")
        self.assertIn("backend-tests.yml", result.description)

    def test_unexpected_reusable_workflow_cannot_pass(self):
        api = FakeApi()
        add_full_ci(api)
        api.runs[MODULE.FULL_CI_WORKFLOW][0]["referenced_workflows"].append({
            "path": ".github/workflows/unreviewed-suite.yml",
            "sha": MERGE_A,
        })

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertNotEqual(result.state, "success")
        self.assertIn("unreviewed-suite.yml", result.description)

    def test_missing_full_ci_child_verdict_cannot_pass(self):
        api = FakeApi()
        add_full_ci(api)
        api.jobs[30] = [
            item for item in api.jobs[30] if item["name"] != FULL_CI_CHILD_VERDICTS[0]
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn(FULL_CI_CHILD_VERDICTS[0], result.description)

    def test_missing_full_ci_child_workflow_cannot_pass(self):
        api = FakeApi()
        add_full_ci(api)
        api.runs[MODULE.FULL_CI_WORKFLOW][0]["referenced_workflows"] = [
            item
            for item in api.runs[MODULE.FULL_CI_WORKFLOW][0]["referenced_workflows"]
            if item["path"] != ".github/workflows/backend-tests.yml"
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn("backend-tests.yml", result.description)

    def test_failed_full_ci_child_verdict_cannot_pass(self):
        api = FakeApi()
        add_full_ci(api)
        child = next(item for item in api.jobs[30] if item["name"] == FULL_CI_CHILD_VERDICTS[0])
        child["conclusion"] = "failure"

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "failure")
        self.assertIn(FULL_CI_CHILD_VERDICTS[0], result.description)

    def test_full_ci_child_verdict_must_prove_the_current_candidate(self):
        api = FakeApi()
        add_full_ci(api)
        child = next(item for item in api.jobs[30] if item["name"] == FULL_CI_CHILD_VERDICTS[0])
        child["steps"][0]["name"] = f"{MODULE.CANDIDATE_REVISION_STEP_PREFIX}{MERGE_B}"

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "pending")

    def test_applicable_sso_requires_its_child_verdict(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": "apps/backend/internal/auth/session.go",
            "status": "modified",
        }])
        add_full_ci(api, sso_required=True)
        api.jobs[30] = [
            item for item in api.jobs[30] if item["name"] != FULL_CI_CHILD_VERDICTS[3]
        ]

        result = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn(FULL_CI_CHILD_VERDICTS[3], result.description)

    def test_applicable_sso_passes_with_current_child_and_wrapper_evidence(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current], pull_files=[{
            "filename": "apps/backend/internal/auth/session.go",
            "status": "modified",
        }])
        add_full_ci(api, sso_required=True)

        result = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result.state, "success")

    def test_incomplete_file_list_cannot_establish_sso_exclusion(self):
        current = pull()
        current["changed_files"] = 1
        api = FakeApi(pull_requests=[current])
        add_full_ci(api)

        result = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn(FULL_CI_CHILD_VERDICTS[3], result.description)

    def test_incomplete_file_list_still_passes_when_sso_verification_succeeds(self):
        current = pull()
        current["changed_files"] = 2
        api = FakeApi(
            pull_requests=[current],
            pull_files=[{
                "filename": "apps/backend/internal/auth/session.go",
                "status": "modified",
            }],
        )
        add_full_ci(api, sso_required=True)

        result_without_review = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result_without_review.state, "pending")
        self.assertIn("review", result_without_review.description)
        api.pull_reviews = [{
            "id": 101,
            "user": {"id": 2, "login": "maintainer", "type": "User"},
            "author_association": "MEMBER",
            "state": "APPROVED",
            "commit_id": HEAD_A,
            "submitted_at": "2026-12-25T00:00:00Z",
        }]

        result = MODULE.evaluate_full_ci(api, current, MERGE_A)

        self.assertEqual(result.state, "success")

    def test_sso_applicability_checks_both_rename_paths_and_complete_metadata(self):
        current = pull()
        current["changed_files"] = 1
        renamed_out = FakeApi(
            pull_requests=[current],
            pull_files=[{
                "filename": "docs/ci-merge-queue.md",
                "previous_filename": "apps/backend/internal/auth/session.go",
                "status": "renamed",
            }],
        )

        self.assertTrue(MODULE.sso_applicable(renamed_out, current))

        current["changed_files"] = 2
        self.assertIsNone(MODULE.sso_applicable(renamed_out, current))

    def test_sso_exclusion_requires_successful_backend_selection_step(self):
        api = FakeApi()
        add_full_ci(api)
        backend_gate = next(item for item in api.jobs[30] if item["name"] == "Run Backend Tests")
        backend_gate["steps"] = [
            step for step in backend_gate["steps"]
            if step["name"] != "Verify backend and applicable SSO verdicts"
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "error")
        self.assertIn("SSO", result.description)

    def test_quick_gate_includes_backend_frontend_and_e2e_verdicts(self):
        checks = (
            ("backend-tests.yml", "Backend quick checks"),
            ("frontend-tests.yml", "Frontend quick checks"),
            ("e2e-tests.yml", "E2E quick checks"),
        )
        for workflow, name in checks:
            with self.subTest(workflow=workflow):
                api = FakeApi()
                add_quick_checks(api)
                run_id = api.runs[workflow][0]["id"]
                api.jobs[run_id] = [job(name, "failure")]

                result = MODULE.evaluate_pull(api, pull())

                self.assertEqual(result.state, "failure")
                self.assertIn(name, result.description)

    # @covers AC-CI-VERIFY-002.1
    def test_direct_quick_success_cannot_satisfy_full_suite_verdict(self):
        api = FakeApi()
        add_quick_checks(api)

        result = MODULE.evaluate_pull(api, pull())

        self.assertEqual(result.state, "pending")
        self.assertIn("Full CI has not been requested for this head.", result.description)

        api.runs[MODULE.FULL_CI_WORKFLOW] = [run(MODULE.FULL_CI_WORKFLOW, MERGE_A, run_id=31)]
        api.jobs[31] = [
            skipped_job(MODULE.FULL_CI_ADMISSION_JOB),
            skipped_job(MODULE.FULL_CI_ADMITTED_JOB),
        ]

        result = MODULE.evaluate_pull(api, pull())

        self.assertEqual(result.state, "pending")
        self.assertIn("Full CI has not been admitted for this head.", result.description)

    def test_label_only_and_merge_group_use_their_independent_job_inventories(self):
        api = FakeApi()
        add_quick_checks(api)
        add_full_ci(api)
        self.assertEqual(MODULE.evaluate_pull(api, pull()).state, "success")

        group_api = FakeApi()
        add_quick_checks(group_api, sha=GROUP, event="merge_group")
        self.assertEqual(MODULE.evaluate_merge_group(group_api, GROUP).state, "success")

    def test_workflows_record_the_github_tested_revision_in_job_steps(self):
        root = Path(__file__).parents[2]
        workflows = (
            "full-ci.yml",
            "backend-tests.yml",
            "frontend-tests.yml",
            "e2e-tests.yml",
            "architecture-lint.yml",
            "lint-action-pinning.yml",
            "lint-harness-files.yml",
            "sso-account-lifecycle-validation.yml",
        )
        for filename in workflows:
            with self.subTest(workflow=filename):
                content = (root / ".github" / "workflows" / filename).read_text(encoding="utf-8")
                self.assertIn("name: Verify tested revision ${{ github.sha }}", content)
                self.assertIn("EXPECTED_TESTED_REVISION: ${{ github.sha }}", content)
        full_ci = (root / ".github/workflows/full-ci.yml").read_text(encoding="utf-8")
        self.assertIn(
            "name: Verify workflow definition revision ${{ github.workflow_sha }}",
            full_ci,
        )
        self.assertIn("EXPECTED_WORKFLOW_REVISION: ${{ github.sha }}", full_ci)
        self.assertIn(
            'test "$GITHUB_WORKFLOW_SHA" = "$EXPECTED_WORKFLOW_REVISION"',
            full_ci,
        )
        for filename, name in DIRECT_CHECK_FIXTURE[:3]:
            content = (root / ".github" / "workflows" / filename).read_text(encoding="utf-8")
            with self.subTest(quick_check=name):
                self.assertIn(name, content)
        for filename, name in LEGACY_CHECK_FIXTURE[:3]:
            content = (root / ".github" / "workflows" / filename).read_text(encoding="utf-8")
            with self.subTest(legacy_check=name):
                self.assertIn(name, content)

    def test_gate_workflow_serializes_status_writes_by_resolved_candidate_sha(self):
        root = Path(__file__).parents[2]
        workflow = (root / ".github/workflows/full-ci-gate.yml").read_text(encoding="utf-8")
        self.assertIn("needs: resolve", workflow)
        self.assertIn("needs.resolve.outputs.target_sha != ''", workflow)
        self.assertIn("group: full-ci-gate-${{ needs.resolve.outputs.target_sha }}", workflow)
        self.assertIn("cancel-in-progress: false", workflow)
        self.assertIn("GITHUB_STATUS_TARGET_SHA: ${{ needs.resolve.outputs.target_sha }}", workflow)
        self.assertNotIn("github.run_id) }}", workflow)

    def test_label_only_gate_requires_all_six_direct_quick_checks_and_full_suite(self):
        self.assertEqual(
            tuple(check.job for check in MODULE.checks_for_pull()),
            (
                "Backend quick checks",
                "Frontend quick checks",
                "E2E quick checks",
                "Architecture boundaries do not regress",
                "All action refs are SHA-pinned",
                "Harness files pass lint",
            ),
        )
        self.assertEqual(
            MODULE.FULL_SUITE_JOBS,
            ("Run Backend Tests", "Frontend Tests Passed", "E2E Tests Passed"),
        )
        api = FakeApi()
        add_quick_checks(api)
        add_full_ci(api)

        result = MODULE.reconcile_pull(api, 42)

        self.assertEqual(result.state, "success")
        self.assertEqual(api.statuses[0][0:2], (HEAD_A, "success"))

    def test_late_green_run_for_old_head_cannot_pass_the_new_head(self):
        api = FakeApi(pull_requests=[pull(HEAD_B, MERGE_B)])
        add_quick_checks(api, sha=MERGE_B, head=HEAD_B)
        add_full_ci(api, sha=MERGE_A, head=HEAD_A)

        result = MODULE.reconcile_pull(api, 42)

        self.assertEqual(result.state, "pending")
        self.assertEqual(api.statuses[0][0:2], (HEAD_B, "pending"))
        self.assertIn("not been requested", result.description)

    def test_head_movement_during_reconciliation_restarts_against_current_candidate(self):
        api = FakeApi(pull_requests=[pull(HEAD_A, MERGE_A), pull(HEAD_B, MERGE_B)])
        add_quick_checks(api, sha=MERGE_B, head=HEAD_B)
        add_full_ci(api, sha=MERGE_A, head=HEAD_A)

        result = MODULE.reconcile_pull(api, 42)

        self.assertEqual(result.state, "pending")
        self.assertEqual(api.statuses[0][0:2], (HEAD_B, "pending"))

    def test_replacement_head_cancels_only_its_obsolete_active_full_ci_run(self):
        current = pull(HEAD_B, MERGE_B)
        current["head"]["ref"] = "topic"
        api = FakeApi(pull_requests=[current])
        old_same_pr = run(
            MODULE.FULL_CI_WORKFLOW,
            MERGE_A,
            status="in_progress",
            conclusion=None,
            head=HEAD_A,
            run_id=41,
        )
        other_pr = run(
            MODULE.FULL_CI_WORKFLOW,
            "1" * 40,
            status="in_progress",
            conclusion=None,
            number=43,
            head="2" * 40,
            run_id=42,
        )
        current_run = run(
            MODULE.FULL_CI_WORKFLOW,
            MERGE_B,
            status="in_progress",
            conclusion=None,
            head=HEAD_B,
            run_id=43,
        )
        wrong_fork = run(
            MODULE.FULL_CI_WORKFLOW,
            MERGE_A,
            status="in_progress",
            conclusion=None,
            repo_id=999,
            head=HEAD_A,
            run_id=44,
        )
        for value in (old_same_pr, other_pr, current_run, wrong_fork):
            value["head_branch"] = "topic"
        api.runs[MODULE.FULL_CI_WORKFLOW] = [old_same_pr, other_pr, current_run, wrong_fork]

        result = MODULE.reconcile_pull(api, 42)

        self.assertEqual(result.state, "pending")
        self.assertEqual(api.cancelled_runs, [41])

    def test_missing_full_set_does_not_ask_to_relabel_a_new_commit(self):
        for labels in ([], [{"name": "run-full-ci"}]):
            for runs in (False, True):
                api = FakeApi()
                if runs:
                    add_full_ci(api, conclusion="skipped")
                    api.jobs[30] = [skipped_job(MODULE.FULL_CI_ADMISSION_JOB), skipped_job(MODULE.FULL_CI_ADMITTED_JOB)]
                result = MODULE.evaluate_full_ci(api, dict(pull(), labels=labels), MERGE_A)
                with self.subTest(labels=labels, runs=runs):
                    self.assertEqual(result.state, "pending")
                    self.assertIn("starts after the quick checks", result.description)
                    self.assertLessEqual(len(result.description), 140)

    def test_same_head_run_for_old_base_merge_is_not_current_full_ci_evidence(self):
        api = FakeApi()
        add_full_ci(api, sha=MERGE_A, head=HEAD_A)

        result = MODULE.evaluate_full_ci(api, pull(HEAD_A, MERGE_B), MERGE_B)

        self.assertEqual(result.state, "pending")
        self.assertIn("candidate revision", result.description)

    def test_live_base_tip_movement_keeps_exact_sha_evidence_current(self):
        """@covers AC-CI-VERIFY-002.1"""
        api = FakeApi()
        api.live_base_sha = BASE_B
        add_quick_checks(api)
        add_full_ci(api)

        result = MODULE.evaluate_pull(api, pull())

        self.assertEqual(result.state, "success")

    def test_regenerated_merge_sha_names_the_pending_check_without_branch_advice(self):
        """@covers AC-CI-VERIFY-002.1"""
        api = FakeApi(pull_requests=[pull(HEAD_A, MERGE_B, base=BASE_B)])
        add_quick_checks(api, sha=MERGE_A, head=HEAD_A, base=BASE_B)
        add_full_ci(api, sha=MERGE_B, head=HEAD_A, base=BASE_B)

        result = MODULE.evaluate_pull(api, pull(HEAD_A, MERGE_B, base=BASE_B))

        self.assertEqual(result.state, "pending")
        check = MODULE.DIRECT_QUICK_CHECKS[0]
        self.assertIn(f"{check.job} has not verified the tested candidate revision.", result.description)
        self.assertIn("If its run is done, update the branch.", result.description)
        for advice in ("main", "run-full-ci"):
            self.assertNotIn(advice, result.description)
        for name in (item.job for item in MODULE.checks_for_pull()):
            longest = result.description.replace(check.job, name)
            self.assertLessEqual(len(longest), 140, longest)

    def test_ambiguous_direct_workflow_associations_cannot_satisfy_a_check(self):
        api = FakeApi()
        check = MODULE.DIRECT_QUICK_CHECKS[0]
        value = run(check.workflow, MERGE_A, run_id=71)
        value["pull_requests"].append(run(check.workflow, MERGE_A, number=43, run_id=72)["pull_requests"][0])
        api.runs[check.workflow] = [value]
        api.jobs[71] = [job(check.job)]

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(result.state, "pending")

    def test_empty_association_fallback_rejects_multiple_commit_pull_requests(self):
        current = pull()
        second = pull(number=43)
        api = FakeApi(pull_requests=[current, second])
        check = MODULE.DIRECT_QUICK_CHECKS[0]
        value = run(check.workflow, MERGE_A, run_id=73)
        value["pull_requests"] = []
        api.runs[check.workflow] = [value]
        api.jobs[73] = [job(check.job)]

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", current)

        self.assertEqual(result.state, "pending")

    def test_manual_reconciliation_does_not_accept_ambiguous_run_association(self):
        api = FakeApi()
        add_quick_checks(api)
        add_full_ci(api)
        check = MODULE.DIRECT_QUICK_CHECKS[0]
        run_id = api.runs[check.workflow][0]["id"]
        api.runs[check.workflow][0]["pull_requests"].append(
            run(check.workflow, MERGE_A, number=43, run_id=74)["pull_requests"][0]
        )
        api.jobs[run_id] = [job(check.job)]

        result = MODULE.reconcile_pull(api, 42)

        self.assertEqual(result.state, "pending")
        self.assertEqual(api.statuses[0][0:2], (HEAD_A, "pending"))

    def test_delayed_old_writer_does_not_publish_under_a_new_head_sha_group(self):
        current_api = FakeApi(pull_requests=[pull(HEAD_A, MERGE_A), pull(HEAD_A, MERGE_A)])

        current = MODULE.reconcile_pull(
            current_api, 42, expected_head_sha=HEAD_A
        )

        self.assertEqual(current.state, "pending")
        self.assertEqual(current_api.statuses[0][0:2], (HEAD_A, "pending"))

        api = FakeApi(pull_requests=[pull(HEAD_A, MERGE_A), pull(HEAD_B, MERGE_B)])

        result = MODULE.reconcile_pull(api, 42, expected_head_sha=HEAD_A)

        self.assertIsNone(result)
        self.assertEqual(api.statuses, [])

    def test_workflow_run_ambiguity_has_no_unique_implicit_pr_target(self):
        api = FakeApi()
        value = run(MODULE.QUICK_CHECKS[0].workflow, MERGE_A, run_id=75)
        value["pull_requests"].append(run(MODULE.QUICK_CHECKS[0].workflow, MERGE_A, number=43, run_id=76)["pull_requests"][0])

        self.assertEqual(MODULE.find_pull_numbers(api, value), [])

    def test_empty_workflow_run_association_rejects_multiple_commit_pull_requests(self):
        api = FakeApi(pull_requests=[pull(), pull(number=43)])
        value = run(MODULE.QUICK_CHECKS[0].workflow, MERGE_A, run_id=77)
        value["pull_requests"] = []

        self.assertEqual(MODULE.find_pull_numbers(api, value), [])

    def test_unassociated_workflow_run_and_pr_events_share_head_sha_writer_target(self):
        value = run(MODULE.QUICK_CHECKS[0].workflow, MERGE_A, run_id=78)
        value["pull_requests"] = []
        workflow_run_target = MODULE.resolve_status_target(
            FakeApi(), "workflow_run", {"workflow_run": value}
        )
        pull_target = MODULE.resolve_status_target(
            FakeApi(),
            "pull_request_target",
            {"pull_request": {"number": 42, "head": {"sha": HEAD_A}}},
        )

        self.assertEqual(workflow_run_target, HEAD_A)
        self.assertEqual(workflow_run_target, pull_target)

    def test_pull_request_target_resolves_current_head_instead_of_stale_event_sha(self):
        current = pull(HEAD_B, MERGE_B)

        target = MODULE.resolve_status_target(
            FakeApi(pull_requests=[current]),
            "pull_request_target",
            {"pull_request": {"number": 42, "head": {"sha": HEAD_A}}},
        )

        self.assertEqual(target, HEAD_B)

    def test_queued_or_held_full_run_stays_pending(self):
        api = FakeApi()
        add_quick_checks(api)
        add_full_ci(api, status="queued", conclusion=None)

        result = MODULE.reconcile_pull(api, 42)

        self.assertEqual(result.state, "pending")
        self.assertIn("admission is still being decided", result.description)

    # @covers AC-CI-VERIFY-006.1
    def test_cancelled_required_workflow_replaces_green_status(self):
        for workflow in ("backend-tests.yml", "frontend-tests.yml", "e2e-tests.yml", "full-ci.yml"):
            api = FakeApi()
            add_quick_checks(api)
            add_full_ci(api)
            self.assertEqual(MODULE.reconcile_pull(api, 42).state, "success")
            api.runs[workflow][0]["conclusion"] = "cancelled"
            MODULE.reconcile_pull(api, 42)
            self.assertEqual(api.statuses[-1][:2], (HEAD_A, "failure"))

    def test_skipped_required_gate_is_a_failure(self):
        api = FakeApi()
        add_quick_checks(api)
        add_full_ci(api, gate_conclusions={"Frontend Tests Passed": "skipped"})

        result = MODULE.evaluate_pull(api, pull())

        self.assertEqual(result.state, "failure")
        self.assertIn("skipped", result.description)

    def test_cancelled_suite_never_passes(self):
        api = FakeApi()
        add_quick_checks(api)
        add_full_ci(
            api,
            status="completed",
            conclusion="cancelled",
            gate_conclusions={name: "cancelled" for name in MODULE.FULL_SUITE_JOBS},
        )

        result = MODULE.evaluate_pull(api, pull())

        self.assertEqual(result.state, "failure")
        self.assertIn("cancelled", result.description)

    def test_wrong_workflow_path_cannot_satisfy_same_named_job(self):
        api = FakeApi()
        value = run("architecture-lint.yml", MERGE_A, path=".github/workflows/untrusted.yml")
        api.runs["architecture-lint.yml"] = [value]
        api.jobs[value["id"]] = [job("Run Backend Tests")]

        check = MODULE.WorkflowCheck("architecture-lint.yml", "Architecture boundaries do not regress")
        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(result.state, "pending")

    def test_missing_run_pull_association_uses_verified_commit_pr_metadata(self):
        api = FakeApi()
        check = MODULE.WorkflowCheck("architecture-lint.yml", "Architecture boundaries do not regress")
        value = run("architecture-lint.yml", MERGE_A, run_id=55)
        value["pull_requests"] = []
        api.runs["architecture-lint.yml"] = [value]
        api.jobs[55] = [job(check.job, head_sha=HEAD_A)]

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(result.state, "success")

    def test_rest_run_and_job_heads_are_pr_head_while_step_records_tested_merge_revision(self):
        api = FakeApi()
        check = MODULE.QUICK_CHECKS[0]
        value = run(check.workflow, MERGE_A, run_id=56)
        api.runs[check.workflow] = [value]
        api.jobs[56] = [job(check.job, head_sha=HEAD_A, tested_sha=MERGE_A)]

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(value["head_sha"], HEAD_A)
        self.assertEqual(api.jobs[56][0]["head_sha"], HEAD_A)
        self.assertEqual(result.state, "success")

    def test_refreshed_pr_association_does_not_override_immutable_run_identity(self):
        api = FakeApi()
        check = MODULE.QUICK_CHECKS[0]
        value = run(check.workflow, MERGE_A, run_id=57, association_head=HEAD_B)
        api.runs[check.workflow] = [value]
        api.jobs[57] = [job(check.job, head_sha=HEAD_A, tested_sha=MERGE_A)]

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(result.state, "success")

    def test_same_run_head_from_wrong_fork_repository_is_rejected(self):
        api = FakeApi()
        check = MODULE.QUICK_CHECKS[0]
        value = run(check.workflow, MERGE_A, run_id=58, repo_id=999)
        api.runs[check.workflow] = [value]
        api.jobs[58] = [job(check.job, head_sha=HEAD_A, tested_sha=MERGE_A)]

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(result.state, "pending")

    def test_completed_job_without_candidate_revision_step_cannot_pass(self):
        api = FakeApi()
        check = MODULE.QUICK_CHECKS[0]
        value = run(check.workflow, MERGE_A, run_id=60)
        api.runs[check.workflow] = [value]
        api.jobs[60] = [{"name": check.job, "head_sha": HEAD_A, "status": "completed", "conclusion": "success", "steps": []}]

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(result.state, "pending")

    def test_same_head_run_from_old_base_merge_is_not_quick_candidate_evidence(self):
        api = FakeApi()
        check = MODULE.QUICK_CHECKS[0]
        value = run(check.workflow, MERGE_A, run_id=61)
        api.runs[check.workflow] = [value]
        api.jobs[61] = [job(check.job, head_sha=HEAD_A, tested_sha=MERGE_A)]

        result = MODULE.evaluate_job(api, check, MERGE_B, "pull_request", pull(HEAD_A, MERGE_B))

        self.assertEqual(result.state, "pending")

    def test_job_head_source_identity_does_not_replace_tested_revision_proof(self):
        api = FakeApi()
        check = MODULE.QUICK_CHECKS[0]
        value = run(check.workflow, MERGE_A, run_id=59)
        api.runs[check.workflow] = [value]
        api.jobs[59] = [job(check.job, head_sha=HEAD_A, tested_sha=MERGE_B)]

        result = MODULE.evaluate_job(api, check, MERGE_A, "pull_request", pull())

        self.assertEqual(result.state, "pending")

    def test_synthetic_merge_group_needs_its_own_six_checks(self):
        api = FakeApi()
        add_quick_checks(api, sha=GROUP, event="merge_group")
        result = MODULE.reconcile_group(api, GROUP)

        self.assertEqual(result.state, "success")
        self.assertEqual(api.statuses[0][0:2], (GROUP, "success"))
        missing_group = MODULE.evaluate_merge_group(FakeApi(), GROUP)
        self.assertEqual(missing_group.state, "pending")

    def test_skipped_noop_run_after_success_does_not_replace_admitted_evidence(self):
        api = FakeApi()
        add_full_ci(api, run_id=30)
        add_full_ci(api, status="completed", conclusion="success", run_id=31)
        api.jobs[31] = [
            job("Admit Full CI Request", "success"),
            job(MODULE.FULL_CI_ADMITTED_JOB, "skipped"),
            *[job(name, "skipped") for name in MODULE.FULL_SUITE_JOBS],
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "success")

    def test_native_unrelated_label_skips_before_and_after_request_preserve_valid_evidence(self):
        def add_unrelated_label_noop(api, run_id, conclusion):
            add_full_ci(api, run_id=run_id, conclusion=conclusion)
            api.jobs[run_id] = [
                skipped_job("Admit Full CI Request"),
                skipped_job(MODULE.FULL_CI_ADMITTED_JOB),
                *[skipped_job(name) for name in FULL_CI_CALL_JOBS],
                *[skipped_job(name) for name in FULL_CI_CHILD_VERDICTS],
                *[skipped_job(name) for name in MODULE.FULL_SUITE_JOBS],
            ]

        for aggregate_conclusion in ("success", "skipped"):
            for noop_after_request in (False, True):
                with self.subTest(
                    aggregate_conclusion=aggregate_conclusion,
                    noop_after_request=noop_after_request,
                ):
                    api = FakeApi()
                    add_quick_checks(api)
                    if noop_after_request:
                        add_full_ci(api, run_id=30)
                        add_unrelated_label_noop(api, run_id=31, conclusion=aggregate_conclusion)
                    else:
                        add_unrelated_label_noop(api, run_id=30, conclusion=aggregate_conclusion)
                        add_full_ci(api, run_id=31)

                    result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

                    self.assertEqual(result.state, "success")

    def test_cancelled_all_skipped_unrelated_label_run_does_not_replace_valid_evidence(self):
        api = FakeApi()
        add_quick_checks(api)
        add_full_ci(api, run_id=30)
        add_full_ci(api, conclusion="cancelled", run_id=31)
        api.jobs[31] = [
            skipped_job("Admit Full CI Request"),
            skipped_job(MODULE.FULL_CI_ADMITTED_JOB),
            *[skipped_job(name) for name in FULL_CI_CALL_JOBS],
            *[skipped_job(name) for name in FULL_CI_CHILD_VERDICTS],
            *[skipped_job(name) for name in MODULE.FULL_SUITE_JOBS],
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "failure")
        self.assertIn("cancelled", result.description)

    def test_failed_newest_admission_cannot_fall_back_to_older_success(self):
        for conclusion in ("failure", "cancelled"):
            with self.subTest(conclusion=conclusion):
                api = FakeApi()
                add_full_ci(api, run_id=30)
                add_full_ci(api, status="completed", conclusion=conclusion, run_id=31)
                api.jobs[31] = [
                    job("Admit Full CI Request", conclusion),
                    job(MODULE.FULL_CI_ADMITTED_JOB, "skipped"),
                ]

                result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

                self.assertEqual(result.state, "failure")
                self.assertIn("admission", result.description.lower())

    def test_skipped_noop_run_after_failure_preserves_failed_admitted_verdict(self):
        api = FakeApi()
        add_full_ci(api, conclusion="failure", gate_conclusions={"Frontend Tests Passed": "failure"}, run_id=30)
        add_full_ci(api, status="completed", conclusion="success", run_id=31)
        api.jobs[31] = [
            job("Admit Full CI Request", "success"),
            job(MODULE.FULL_CI_ADMITTED_JOB, "skipped"),
            *[job(name, "skipped") for name in MODULE.FULL_SUITE_JOBS],
        ]

        result = MODULE.evaluate_full_ci(api, pull(), MERGE_A)

        self.assertEqual(result.state, "failure")
        self.assertIn("Frontend Tests Passed", result.description)

    def test_incomplete_api_history_is_not_treated_as_success(self):
        class IncompleteApi(FakeApi):
            def list_workflow_runs(self, workflow, head_sha, event):
                raise MODULE.GateError("workflow history page missing")

        with self.assertRaisesRegex(MODULE.GateError, "page missing"):
            MODULE.evaluate_job(IncompleteApi(), MODULE.QUICK_CHECKS[0], MERGE_A, "pull_request", pull())

    def test_manual_reconciliation_requires_one_explicit_target(self):
        self.assertEqual(MODULE.parse_dispatch_inputs({"inputs": {"pull_number": "42"}}), (42, None))
        self.assertEqual(
            MODULE.parse_dispatch_inputs({"inputs": {"merge_group_sha": GROUP}}),
            (None, GROUP),
        )
        with self.assertRaisesRegex(MODULE.GateError, "not both"):
            MODULE.parse_dispatch_inputs(
                {"inputs": {"pull_number": "42", "merge_group_sha": GROUP}}
            )
        with self.assertRaisesRegex(MODULE.GateError, "either pull_number or merge_group_sha"):
            MODULE.parse_dispatch_inputs({"inputs": {}})


# @covers AC-CI-QUICK-REUSE-001.1
# @covers AC-CI-QUICK-REUSE-001.2
# @covers AC-CI-QUICK-REUSE-002.1
# @covers AC-CI-QUICK-REUSE-002.2
class QuickReuseEvidenceTests(unittest.TestCase):
    def setUp(self):
        self.api = FakeApi()
        self.pull = pull()
        self.image = "sha256:" + "a" * 64
        self.api.commits[MERGE_A] = {"parents": [{"sha": BASE_A}, {"sha": HEAD_A}]}
        for path, blob in (
            (".github/workflows/full-ci.yml", "1" * 40),
            (".github/workflows/backend-tests.yml", "2" * 40),
            (".github/workflows/frontend-tests.yml", "3" * 40),
        ):
            metadata = {"type": "file", "path": path, "sha": blob, "size": 128}
            self.api.file_blobs[(path, MERGE_A)] = metadata
            self.api.file_blobs[(path, BASE_A)] = metadata
        self.api.file_contents[(".github/workflows/full-ci.yml", MERGE_A)] = "\n".join((
            MODULE.FULL_CI_LEAF_WORKFLOWS["backend"]["call_input"],
            MODULE.FULL_CI_LEAF_WORKFLOWS["frontend"]["call_input"],
        ))
        for kind in ("backend", "frontend"):
            path = f".github/workflows/{MODULE.FULL_CI_LEAF_WORKFLOWS[kind]['workflow']}"
            self.api.file_contents[(path, MERGE_A)] = "\n".join((
                f"{MODULE.FULL_CI_LEAF_EVIDENCE_PREFIX}kind={kind};",
                MODULE.FULL_CI_LEAF_WORKFLOWS[kind]["reuse_condition"],
            ))

    def add_backend_producer(self, run_id=60, run_number=12, leaf_conclusion="success", repo_id=101):
        producer = run("backend-tests.yml", MERGE_A, run_id=run_id, repo_id=repo_id)
        producer.update(run_number=run_number, run_attempt=1)
        self.api.runs["backend-tests.yml"] = [
            value for value in self.api.runs.get("backend-tests.yml", []) if value["id"] != run_id
        ] + [producer]
        marker = (
            "Quick reuse inputs v1;kind=backend;"
            f"run={run_id};attempt=1;base={BASE_A};image={self.image};"
            "platform=Linux-X64;ref=topic"
        )
        leaf = {
            "id": run_id + 1000,
            "run_id": run_id,
            "run_attempt": 1,
            "name": "Backend Static Checks",
            "status": "completed",
            "conclusion": leaf_conclusion,
            "head_sha": HEAD_A,
            "labels": ["ubuntu-latest"],
            "steps": [
                {"name": f"{MODULE.CANDIDATE_REVISION_STEP_PREFIX}{MERGE_A}", "status": "completed", "conclusion": "success"},
                {"name": f"{MODULE.WORKFLOW_DEFINITION_STEP_PREFIX}{MERGE_A}", "status": "completed", "conclusion": "success"},
                {"name": marker, "status": "completed", "conclusion": "success"},
            ],
        }
        verdict = job("Backend quick checks", head_sha=HEAD_A, tested_sha=MERGE_A)
        verdict.update(id=run_id + 1001, run_id=run_id, run_attempt=1)
        self.api.jobs[run_id] = [verdict, leaf]
        return producer, leaf

    def backend_read_transition(self, read_number, transition):
        original = self.api.list_jobs
        backend_reads = 0

        def list_jobs(workflow_run):
            nonlocal backend_reads
            jobs = original(workflow_run)
            if workflow_run.get("id") == 60:
                backend_reads += 1
                if backend_reads == read_number:
                    transition()
            return jobs

        return patch.object(self.api, "list_jobs", side_effect=list_jobs)

    def fail_newer_backend_run(self):
        newer, _ = self.add_backend_producer(run_id=61, run_number=13, leaf_conclusion="failure")
        newer.update(conclusion="failure", created_at="2026-12-27T00:02:00Z")

    def fail_backend_retry(self):
        selected = next(value for value in self.api.runs["backend-tests.yml"] if value["id"] == 60)
        selected.update(run_attempt=2, status="completed", conclusion="failure")

    def full_ci_reuse_jobs(self, kind="backend", marker_mode="reused", leaf_conclusion="skipped"):
        workflow = "backend-tests.yml" if kind == "backend" else "frontend-tests.yml"
        self.api.runs[workflow] = []
        self.api.jobs = {key: value for key, value in self.api.jobs.items() if key != (60 if kind == "backend" else 70)}
        producer, producer_leaf = (
            self.add_backend_producer()
            if kind == "backend"
            else self.add_frontend_producer()
        )
        locator = MODULE.bind_quick_reuse_locator(
            MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, kind), 90, 2
        )
        prefix = "Backend full suite" if kind == "backend" else "Frontend full suite"
        leaf_name = "Backend Static Checks" if kind == "backend" else "Run Frontend Lint and Build"
        verdict_name = MODULE.FULL_CI_CHILD_VERDICTS[0 if kind == "backend" else 1]
        changes = {
            "id": 901,
            "run_id": 90,
            "run_attempt": 2,
            "name": f"{prefix} / Detect relevant changes",
            "status": "completed",
            "conclusion": "success",
            "head_sha": HEAD_A,
            "steps": [],
        }
        full_leaf = {
            "id": 902,
            "run_id": 90,
            "run_attempt": 2,
            "name": f"{prefix} / {leaf_name}",
            "status": "completed",
            "conclusion": leaf_conclusion,
            "head_sha": HEAD_A,
            "steps": [],
        }
        marker = (
            f"{MODULE.FULL_CI_LEAF_EVIDENCE_PREFIX}kind={kind};mode={marker_mode};"
            "consumer_run=90;consumer_attempt=2;decision_attempt=2;"
            "admission_run=90;admission_attempt=2;"
            f"producer_run={locator['run_id']};producer_job={locator['job_id']};"
            f"producer_attempt={locator['attempt']};input={locator['input_key']}"
        )
        verdict = job(verdict_name)
        verdict.update(id=903, run_id=90, run_attempt=2)
        verdict["steps"].append({"name": marker, "status": "completed", "conclusion": "success"})
        admission = job("Admit Full CI Request")
        admission.update(id=900, run_id=90, run_attempt=2)
        admitted = job(MODULE.FULL_CI_ADMITTED_JOB)
        admitted.update(id=904, run_id=90, run_attempt=2)
        return locator, producer, producer_leaf, [admission, admitted, changes, full_leaf, verdict]

    def add_reused_full_ci_candidate(self, fresh_kinds=(), sso_required=False):
        add_quick_checks(self.api)
        producers = {
            "backend": self.add_backend_producer(),
            "frontend": self.add_frontend_producer(),
        }
        for producer, _leaf in producers.values():
            producer["created_at"] = "2026-12-27T00:01:00Z"
        add_full_ci(self.api, run_id=90, sso_required=sso_required)
        parent = self.api.runs[MODULE.FULL_CI_WORKFLOW][0]
        parent["run_attempt"] = 2
        jobs = self.api.jobs[90]
        for item in jobs:
            item.update(run_id=90, run_attempt=2)
        jobs.append(job(MODULE.FULL_CI_ADMISSION_JOB))
        jobs[-1].update(id=905, run_id=90, run_attempt=2)

        for kind, (producer, _producer_leaf) in producers.items():
            reused = kind not in fresh_kinds
            locator = MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, kind) if reused else None
            if reused and locator is None:
                raise AssertionError(f"missing current {kind} quick producer fixture")
            changes = {
                "id": 910 if kind == "backend" else 920,
                "run_id": 90,
                "run_attempt": 2,
                "name": MODULE.full_ci_leaf_changes_job_name(kind),
                "status": "completed",
                "conclusion": "success",
                "head_sha": HEAD_A,
                "steps": [],
            }
            full_leaf = {
                "id": 911 if kind == "backend" else 921,
                "run_id": 90,
                "run_attempt": 2,
                "name": MODULE.full_ci_leaf_job_name(kind),
                "status": "completed",
                "conclusion": "skipped" if reused else "success",
                "head_sha": HEAD_A,
                "steps": [],
            }
            jobs.extend((changes, full_leaf))
            verdict = MODULE.job_by_name(jobs, MODULE.full_ci_leaf_verdict_name(kind))
            admission_run = "90" if reused else ""
            admission_attempt = "2" if reused else ""
            producer_run = str(producer["id"]) if reused else ""
            producer_job = str(locator["job_id"]) if reused else ""
            producer_attempt = str(locator["attempt"]) if reused else ""
            input_key = locator["input_key"] if reused else ""
            marker = (
                f"{MODULE.FULL_CI_LEAF_EVIDENCE_PREFIX}kind={kind};mode={'reused' if reused else 'fresh'};"
                "consumer_run=90;consumer_attempt=2;decision_attempt=2;"
                f"admission_run={admission_run};admission_attempt={admission_attempt};"
                f"producer_run={producer_run};producer_job={producer_job};"
                f"producer_attempt={producer_attempt};input={input_key}"
            )
            verdict["steps"].append({
                "name": marker,
                "status": "completed",
                "conclusion": "success",
            })
        return producers

    def add_frontend_producer(self, run_id=70, run_number=13, leaf_conclusion="success"):
        producer = run("frontend-tests.yml", MERGE_A, run_id=run_id)
        producer.update(run_number=run_number, run_attempt=1)
        self.api.runs["frontend-tests.yml"] = [producer]
        marker = (
            "Quick reuse inputs v1;kind=frontend;"
            f"run={run_id};attempt=1;base={BASE_A};image={self.image};"
            "platform=Linux-X64;ref=topic"
        )
        leaf = {
            "id": run_id + 1000,
            "run_id": run_id,
            "run_attempt": 1,
            "name": "Run Frontend Lint and Build",
            "status": "completed",
            "conclusion": leaf_conclusion,
            "head_sha": HEAD_A,
            "labels": ["ubuntu-latest"],
            "steps": [
                {"name": f"{MODULE.CANDIDATE_REVISION_STEP_PREFIX}{MERGE_A}", "status": "completed", "conclusion": "success"},
                {"name": f"{MODULE.WORKFLOW_DEFINITION_STEP_PREFIX}{MERGE_A}", "status": "completed", "conclusion": "success"},
                {"name": marker, "status": "completed", "conclusion": "success"},
            ],
        }
        verdict = job("Frontend quick checks", head_sha=HEAD_A, tested_sha=MERGE_A)
        verdict.update(id=run_id + 1001, run_id=run_id, run_attempt=1)
        self.api.jobs[run_id] = [verdict, leaf]
        return producer, leaf

    def test_exact_successful_quick_leaf_returns_a_bounded_locator(self):
        producer, leaf = self.add_backend_producer()

        locator = MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend")

        self.assertIsNotNone(locator)
        self.assertEqual(locator["version"], 1)
        self.assertEqual(locator["workflow"], "backend-tests.yml")
        self.assertEqual(locator["run_id"], producer["id"])
        self.assertEqual(locator["job_id"], leaf["id"])
        self.assertEqual(locator["attempt"], 1)
        self.assertRegex(locator["input_key"], r"^sha256:[0-9a-f]{64}$")

    def test_consumer_requires_the_exact_full_ci_call_and_all_current_inputs(self):
        producer, leaf = self.add_backend_producer()
        locator = MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend")
        locator = MODULE.bind_quick_reuse_locator(locator, run_id=90, attempt=2)
        event = {"pull_request": self.pull}
        arguments = {
            "kind": "backend",
            "locator_json": json.dumps(locator),
            "full_suite": True,
            "event_name": "pull_request",
            "workflow_ref": "kdlbs/kandev/.github/workflows/full-ci.yml@refs/pull/42/merge",
            "repository": "kdlbs/kandev",
            "event": event,
            "run_required": "true",
            "full_required": "true",
            "plan_runner": "ubuntu-latest",
            "runner_os": "Linux",
            "runner_arch": "X64",
            "image_digest": self.image,
            "baseline_sha": BASE_A,
            "tested_sha": MERGE_A,
            "merge_parents": [BASE_A, HEAD_A],
            "run_id": 90,
            "run_attempt": 2,
        }

        decision = MODULE.quick_reuse_consumer_decision(**arguments)

        self.assertEqual(decision["mode"], "reused")
        self.assertEqual(decision["producer_run_id"], str(producer["id"]))
        self.assertEqual(decision["producer_job_id"], str(leaf["id"]))
        self.assertEqual(decision["admission_attempt"], "2")
        for field, value in (
            ("workflow_ref", "kdlbs/kandev/.github/workflows/backend-tests.yml@refs/pull/42/merge"),
            ("image_digest", "sha256:" + "b" * 64),
            ("baseline_sha", BASE_B),
            ("plan_runner", "self-hosted"),
        ):
            with self.subTest(field=field):
                changed = dict(arguments, **{field: value})
                self.assertEqual(MODULE.quick_reuse_consumer_decision(**changed)["mode"], "fresh")
        malformed = dict(arguments, locator_json="{\"version\":1}")
        self.assertEqual(MODULE.quick_reuse_consumer_decision(**malformed)["mode"], "fresh")
        boolean_version = dict(locator, version=True)
        malformed = dict(arguments, locator_json=json.dumps(boolean_version))
        self.assertEqual(MODULE.quick_reuse_consumer_decision(**malformed)["mode"], "fresh")

    def test_consumer_records_path_exemption_without_a_reuse_locator(self):
        decision = MODULE.quick_reuse_consumer_decision(
            kind="backend",
            locator_json="",
            full_suite=True,
            event_name="pull_request",
            workflow_ref="kdlbs/kandev/.github/workflows/full-ci.yml@refs/pull/42/merge",
            repository="kdlbs/kandev",
            event={"pull_request": self.pull},
            run_required="false",
            full_required="true",
            plan_runner="ubuntu-latest",
            runner_os="Linux",
            runner_arch="X64",
            image_digest="",
            baseline_sha="",
            tested_sha=MERGE_A,
            merge_parents=[BASE_A, HEAD_A],
            run_id=90,
            run_attempt=2,
        )

        self.assertEqual(decision["mode"], "path-exempt")
        self.assertEqual(decision["reused"], "false")

    def test_consumer_runs_fresh_when_parent_handoff_is_omitted(self):
        decision = MODULE.quick_reuse_consumer_decision(
            kind="backend",
            locator_json="",
            full_suite=True,
            event_name="pull_request",
            workflow_ref="kdlbs/kandev/.github/workflows/full-ci.yml@refs/pull/42/merge",
            repository="kdlbs/kandev",
            event={"pull_request": self.pull},
            run_required="true",
            full_required="true",
            plan_runner="ubuntu-latest",
            runner_os="Linux",
            runner_arch="X64",
            image_digest=self.image,
            baseline_sha=BASE_A,
            tested_sha=MERGE_A,
            merge_parents=[BASE_A, HEAD_A],
            run_id=90,
            run_attempt=2,
        )

        self.assertEqual(decision["mode"], "fresh")
        self.assertEqual(decision["reused"], "false")
        self.assertEqual(decision["producer_run_id"], "")

    def test_cancelled_or_held_quick_producer_cannot_supply_reuse(self):
        cases = (
            ("completed", "cancelled", "success"),
            ("completed", "action_required", "success"),
            ("in_progress", None, "success"),
            ("completed", "success", "cancelled"),
        )
        for index, (status, conclusion, leaf_conclusion) in enumerate(cases):
            with self.subTest(status=status, conclusion=conclusion, leaf=leaf_conclusion):
                self.api.runs["backend-tests.yml"] = []
                producer, _ = self.add_backend_producer(
                    run_id=60 + index,
                    run_number=12 + index,
                    leaf_conclusion=leaf_conclusion,
                )
                producer["status"] = status
                producer["conclusion"] = conclusion
                self.assertIsNone(MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"))

    def test_consumer_cli_emits_reuse_without_a_repository_mode_variable(self):
        self.add_backend_producer()
        locator = MODULE.bind_quick_reuse_locator(
            MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"), 90, 2
        )
        self.pull = dict(self.pull, labels=[{"name": MODULE.FULL_CI_LABEL}])
        self.api.pull_requests = [self.pull]
        with tempfile.TemporaryDirectory() as root:
            event_path = Path(root) / "event.json"
            output_path = Path(root) / "output"
            event_path.write_text(json.dumps({"pull_request": self.pull}), encoding="utf-8")
            environment = {
                "GITHUB_EVENT_PATH": str(event_path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "test-token",
                "GITHUB_API_URL": "https://api.github.com",
                "GITHUB_EVENT_NAME": "pull_request",
                "GITHUB_WORKFLOW_REF": "kdlbs/kandev/.github/workflows/full-ci.yml@refs/pull/42/merge",
                "GITHUB_SHA": MERGE_A,
                "GITHUB_RUN_ID": "90",
                "GITHUB_RUN_ATTEMPT": "2",
                "GITHUB_OUTPUT": str(output_path),
                "INPUT_FULL_SUITE": "true",
                "QUICK_REUSE_LOCATOR": json.dumps(locator),
                "QUICK_REUSE_PLAN": json.dumps({"static_checks_runner": "ubuntu-latest"}),
                "RUN_REQUIRED": "true",
                "FULL_REQUIRED": "true",
                "QUICK_REUSE_IMAGE_DIGEST": self.image,
                "QUICK_REUSE_BASELINE_SHA": BASE_A,
                "RUNNER_OS": "Linux",
                "RUNNER_ARCH": "X64",
            }
            with (
                patch.dict(os.environ, environment, clear=True),
                patch.object(MODULE, "GitHubApi", return_value=self.api),
                patch.object(MODULE.subprocess, "check_output", return_value=f"{BASE_A} {HEAD_A}\n"),
                patch.object(sys, "argv", ["full-ci-gate.py", "--quick-reuse-consumer", "backend"]),
            ):
                self.assertEqual(MODULE.main(), 0)
            outputs = dict(line.split("=", 1) for line in output_path.read_text(encoding="utf-8").splitlines())

        self.assertEqual(outputs["mode"], "reused")
        self.assertEqual(outputs["reused"], "true")
        self.assertEqual(outputs["producer_job_id"], str(locator["job_id"]))

    def test_consumer_cli_accepts_direct_and_full_workflow_context_for_each_leaf(self):
        for kind in ("backend", "frontend"):
            for full_suite in ("false", "true"):
                with self.subTest(kind=kind, full_suite=full_suite), tempfile.TemporaryDirectory() as root:
                    event_path = Path(root) / "event.json"
                    output_path = Path(root) / "output"
                    event_path.write_text(
                        json.dumps({"action": "synchronize", "pull_request": self.pull}),
                        encoding="utf-8",
                    )
                    runner_key = "static_checks_runner" if kind == "backend" else "frontend_runner"
                    workflow_file = f"{kind}-tests.yml" if full_suite == "false" else "full-ci.yml"
                    environment = {
                        "GITHUB_EVENT_PATH": str(event_path),
                        "GITHUB_REPOSITORY": "kdlbs/kandev",
                        "GITHUB_TOKEN": "workflow-token",
                        "GITHUB_API_URL": "https://api.github.com",
                        "GITHUB_EVENT_NAME": "pull_request",
                        "GITHUB_WORKFLOW_REF": (
                            f"kdlbs/kandev/.github/workflows/{workflow_file}@refs/pull/42/merge"
                        ),
                        "GITHUB_SHA": MERGE_A,
                        "GITHUB_RUN_ID": "90",
                        "GITHUB_RUN_ATTEMPT": "2",
                        "GITHUB_OUTPUT": str(output_path),
                        "INPUT_FULL_SUITE": full_suite,
                        "QUICK_REUSE_LOCATOR": "",
                        "QUICK_REUSE_PLAN": json.dumps({runner_key: "ubuntu-latest"}),
                        "RUN_REQUIRED": "true",
                        "FULL_REQUIRED": "true" if full_suite == "true" else "false",
                        "QUICK_REUSE_IMAGE_DIGEST": "",
                        "QUICK_REUSE_BASELINE_SHA": "",
                        "RUNNER_OS": "Linux",
                        "RUNNER_ARCH": "X64",
                    }
                    with (
                        patch.dict(os.environ, environment, clear=True),
                        patch.object(MODULE, "GitHubApi", return_value=self.api) as api_factory,
                        patch.object(
                            sys,
                            "argv",
                            ["full-ci-gate.py", "--quick-reuse-consumer", kind],
                        ),
                    ):
                        self.assertEqual(MODULE.main(), 0)
                    api_factory.assert_called_once_with(
                        "kdlbs", "kandev", "workflow-token", "https://api.github.com"
                    )
                    outputs = dict(
                        line.split("=", 1) for line in output_path.read_text(encoding="utf-8").splitlines()
                    )
                    self.assertEqual(outputs["mode"], "fresh")
                    self.assertEqual(outputs["reused"], "false")

    def test_consumer_cli_falls_back_when_the_admitted_producer_was_superseded(self):
        self.add_backend_producer()
        locator = MODULE.bind_quick_reuse_locator(
            MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"), 90, 2
        )
        self.add_backend_producer(run_id=61, run_number=13, leaf_conclusion="failure")
        current_pull = dict(self.pull, labels=[{"name": MODULE.FULL_CI_LABEL}])
        self.api.pull_requests = [current_pull]

        with tempfile.TemporaryDirectory() as root:
            event_path = Path(root) / "event.json"
            output_path = Path(root) / "output"
            event_path.write_text(json.dumps({"pull_request": current_pull}), encoding="utf-8")
            environment = {
                "GITHUB_EVENT_PATH": str(event_path),
                "GITHUB_REPOSITORY": "kdlbs/kandev",
                "GITHUB_TOKEN": "test-token",
                "GITHUB_API_URL": "https://api.github.com",
                "GITHUB_EVENT_NAME": "pull_request",
                "GITHUB_WORKFLOW_REF": "kdlbs/kandev/.github/workflows/full-ci.yml@refs/pull/42/merge",
                "GITHUB_SHA": MERGE_A,
                "GITHUB_RUN_ID": "90",
                "GITHUB_RUN_ATTEMPT": "2",
                "GITHUB_OUTPUT": str(output_path),
                "INPUT_FULL_SUITE": "true",
                "QUICK_REUSE_LOCATOR": json.dumps(locator),
                "QUICK_REUSE_PLAN": json.dumps({"static_checks_runner": "ubuntu-latest"}),
                "RUN_REQUIRED": "true",
                "FULL_REQUIRED": "true",
                "QUICK_REUSE_IMAGE_DIGEST": self.image,
                "QUICK_REUSE_BASELINE_SHA": BASE_A,
                "RUNNER_OS": "Linux",
                "RUNNER_ARCH": "X64",
            }
            with (
                patch.dict(os.environ, environment, clear=True),
                patch.object(MODULE, "GitHubApi", return_value=self.api),
                patch.object(MODULE.subprocess, "check_output", return_value=f"{BASE_A} {HEAD_A}\n"),
                patch.object(sys, "argv", ["full-ci-gate.py", "--quick-reuse-consumer", "backend"]),
            ):
                self.assertEqual(MODULE.main(), 0)
            outputs = dict(line.split("=", 1) for line in output_path.read_text(encoding="utf-8").splitlines())

        self.assertEqual(outputs["mode"], "fresh")
        self.assertEqual(outputs["reused"], "false")
        self.assertEqual(outputs["producer_run_id"], "")

    def test_consumer_falls_back_when_a_newer_run_fails_during_job_read(self):
        self.add_backend_producer()
        locator = MODULE.bind_quick_reuse_locator(
            MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"), 90, 2
        )
        current_pull = dict(self.pull, labels=[{"name": MODULE.FULL_CI_LABEL}])
        self.api.pull_requests = [current_pull]
        decision = {
            "mode": "reused",
            "reused": "true",
            "decision_attempt": "2",
            "admission_run_id": "90",
            "admission_attempt": "2",
            "producer_run_id": str(locator["run_id"]),
            "producer_job_id": str(locator["job_id"]),
            "producer_attempt": str(locator["attempt"]),
            "input_key": locator["input_key"],
        }

        with self.backend_read_transition(1, self.fail_newer_backend_run):
            resolved = MODULE.revalidate_quick_reuse_decision(
                self.api, "backend", {"pull_request": current_pull}, MERGE_A, decision
            )

        self.assertEqual(resolved["mode"], "fresh")
        self.assertEqual(resolved["reused"], "false")
        self.assertEqual(resolved["producer_run_id"], "")

    def test_consumer_falls_back_when_a_retry_fails_during_job_read(self):
        self.add_backend_producer()
        locator = MODULE.bind_quick_reuse_locator(
            MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"), 90, 2
        )
        current_pull = dict(self.pull, labels=[{"name": MODULE.FULL_CI_LABEL}])
        self.api.pull_requests = [current_pull]
        decision = {
            "mode": "reused",
            "reused": "true",
            "decision_attempt": "2",
            "admission_run_id": "90",
            "admission_attempt": "2",
            "producer_run_id": str(locator["run_id"]),
            "producer_job_id": str(locator["job_id"]),
            "producer_attempt": str(locator["attempt"]),
            "input_key": locator["input_key"],
        }

        with self.backend_read_transition(1, self.fail_backend_retry):
            resolved = MODULE.revalidate_quick_reuse_decision(
                self.api, "backend", {"pull_request": current_pull}, MERGE_A, decision
            )

        self.assertEqual(self.api.runs["backend-tests.yml"][0]["run_attempt"], 2)
        self.assertEqual(resolved["mode"], "fresh")
        self.assertEqual(resolved["reused"], "false")
        self.assertEqual(resolved["producer_run_id"], "")

    def test_publisher_requires_a_versioned_reuse_marker_and_current_quick_producer(self):
        locator, producer, producer_leaf, jobs = self.full_ci_reuse_jobs()

        decision = MODULE.verify_full_ci_leaf_evidence(
            self.api, self.pull, MERGE_A, run(MODULE.FULL_CI_WORKFLOW, MERGE_A, run_id=90), jobs, "backend"
        )

        self.assertIsNone(decision)
        self.assertEqual(locator["run_id"], producer["id"])
        self.assertEqual(locator["job_id"], producer_leaf["id"])

        jobs[-1]["steps"][-1]["name"] = jobs[-1]["steps"][-1]["name"].replace(
            f"producer_job={producer_leaf['id']}", f"producer_job={producer_leaf['id'] + 1}"
        )
        decision = MODULE.verify_full_ci_leaf_evidence(
            self.api, self.pull, MERGE_A, run(MODULE.FULL_CI_WORKFLOW, MERGE_A, run_id=90), jobs, "backend"
        )
        self.assertIsNotNone(decision)

    def test_fresh_and_path_exempt_evidence_survive_removing_the_reuse_input_mapping(self):
        caller_path = ".github/workflows/full-ci.yml"
        self.api.file_contents[(caller_path, MERGE_A)] = "jobs:\n  backend:\n    with:\n      full_suite: true\n"

        for mode, leaf_conclusion in (("fresh", "success"), ("path-exempt", "skipped")):
            with self.subTest(mode=mode):
                _locator, _producer, _producer_leaf, jobs = self.full_ci_reuse_jobs(
                    marker_mode=mode,
                    leaf_conclusion=leaf_conclusion,
                )
                marker = jobs[-1]["steps"][-1]
                marker["name"] = (
                    f"{MODULE.FULL_CI_LEAF_EVIDENCE_PREFIX}kind=backend;mode={mode};"
                    "consumer_run=90;consumer_attempt=2;decision_attempt=2;"
                    "admission_run=;admission_attempt=;producer_run=;producer_job=;"
                    "producer_attempt=;input="
                )

                decision = MODULE.verify_full_ci_leaf_evidence(
                    self.api,
                    self.pull,
                    MERGE_A,
                    run(MODULE.FULL_CI_WORKFLOW, MERGE_A, run_id=90),
                    jobs,
                    "backend",
                )

                self.assertIsNone(decision)

    def test_reused_evidence_still_requires_the_reuse_input_mapping(self):
        self.api.file_contents[(".github/workflows/full-ci.yml", MERGE_A)] = "jobs:\n  backend:\n    with:\n      full_suite: true\n"
        _locator, _producer, _producer_leaf, jobs = self.full_ci_reuse_jobs()

        decision = MODULE.verify_full_ci_leaf_evidence(
            self.api,
            self.pull,
            MERGE_A,
            run(MODULE.FULL_CI_WORKFLOW, MERGE_A, run_id=90),
            jobs,
            "backend",
        )

        self.assertIsNotNone(decision)

    def test_publisher_accepts_frontend_reuse_with_fresh_shard_owner(self):
        _, _, producer_leaf, jobs = self.full_ci_reuse_jobs(kind="frontend")

        decision = MODULE.verify_full_ci_leaf_evidence(
            self.api, self.pull, MERGE_A, run(MODULE.FULL_CI_WORKFLOW, MERGE_A, run_id=90), jobs, "frontend"
        )

        self.assertIsNone(decision)
        self.assertEqual(producer_leaf["name"], "Run Frontend Lint and Build")
        self.assertEqual(jobs[-2]["conclusion"], "skipped")

    def test_publisher_rejects_reuse_without_marker_stale_producer_and_contradictory_leaf(self):
        cases = ("missing_marker", "failed_producer", "successful_leaf")
        for case in cases:
            with self.subTest(case=case):
                _, _, producer_leaf, jobs = self.full_ci_reuse_jobs()
                verdict = jobs[-1]
                full_leaf = jobs[-2]
                if case == "missing_marker":
                    verdict["steps"] = [
                        step for step in verdict["steps"]
                        if not step.get("name", "").startswith(MODULE.FULL_CI_LEAF_EVIDENCE_PREFIX)
                    ]
                elif case == "failed_producer":
                    producer_leaf["conclusion"] = "failure"
                    producer = next(iter(self.api.runs["backend-tests.yml"]))
                    producer["run_number"] += 1
                    producer["id"] += 1
                else:
                    full_leaf["conclusion"] = "success"
                decision = MODULE.verify_full_ci_leaf_evidence(
                    self.api, self.pull, MERGE_A, run(MODULE.FULL_CI_WORKFLOW, MERGE_A, run_id=90), jobs, "backend"
                )
                self.assertIsNotNone(decision)

    def test_skipped_or_newer_failed_leaf_cannot_reuse_an_older_pass(self):
        producer, leaf = self.add_backend_producer()
        leaf["conclusion"] = "skipped"
        self.assertIsNone(MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"))

        self.api.jobs[producer["id"]][1]["conclusion"] = "success"
        producer["run_started_at"] = "9999-12-31T23:59:59Z"
        newer, _ = self.add_backend_producer(run_id=61, run_number=13, leaf_conclusion="failure")
        self.assertGreater(newer["run_number"], producer["run_number"])
        self.assertIsNone(MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"))

    def test_partial_retry_keeps_the_actual_successful_leaf_attempt(self):
        producer, leaf = self.add_backend_producer()
        producer["run_attempt"] = 2
        self.api.jobs[producer["id"]][0]["run_attempt"] = 2

        locator = MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend")

        self.assertIsNotNone(locator)
        self.assertEqual(locator["attempt"], 1)
        self.assertEqual(locator["job_id"], leaf["id"])

    def test_incompatible_inputs_and_workflow_changes_are_misses(self):
        producer, leaf = self.add_backend_producer()
        marker_step = leaf["steps"][-1]
        original_marker = marker_step["name"]
        for replacement in (
            original_marker.replace(f"base={BASE_A}", f"base={BASE_B}"),
            original_marker.replace("platform=Linux-X64", "platform=Linux-ARM64"),
        ):
            with self.subTest(marker=replacement):
                marker_step["name"] = replacement
                self.assertIsNone(MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"))
                marker_step["name"] = original_marker
        marker_step["name"] = original_marker.replace(self.image, "sha256:abc")
        self.assertIsNone(MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"))
        marker_step["name"] = original_marker
        leaf["labels"] = ["self-hosted", "linux", "x64"]
        self.assertIsNone(MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"))

        leaf["labels"] = ["ubuntu-latest"]
        changed = dict(self.api.file_blobs[(".github/workflows/full-ci.yml", MERGE_A)], sha="3" * 40)
        self.api.file_blobs[(".github/workflows/full-ci.yml", MERGE_A)] = changed
        self.assertIsNone(MODULE.quick_reuse_locator(self.api, self.pull, MERGE_A, "backend"))

    def test_fork_producer_without_association_requires_one_open_head_match(self):
        producer, _ = self.add_backend_producer()
        fork = pull(repo_id=202)
        fork["head"]["repo"]["owner"] = {"login": "someone"}
        producer["pull_requests"] = []
        producer["head_repository"]["id"] = 202
        producer["head_repository"]["owner"] = {"login": "someone"}
        self.api.pull_requests = [fork]
        self.api.list_pull_requests_for_commit = lambda _sha: []

        self.assertIsNotNone(MODULE.quick_reuse_locator(self.api, fork, MERGE_A, "backend"))
        other = pull(repo_id=202, number=43)
        other["head"]["repo"]["owner"] = {"login": "someone"}
        self.api.pull_requests.append(other)
        self.assertIsNone(MODULE.quick_reuse_locator(self.api, fork, MERGE_A, "backend"))

    def test_cross_repository_fork_producer_without_association_can_reuse_current_head(self):
        fork = pull(repo_id=202)
        fork["head"]["repo"]["url"] = "https://api.github.com/repos/sakur35a/kandev"
        fork["head"]["repo"]["owner"] = {"login": "sakur35a"}
        fork["head"]["repo"]["full_name"] = "sakur35a/kandev"
        fork["labels"] = [{"name": "run-full-ci"}]
        producer, _ = self.add_backend_producer(repo_id=202)
        producer["pull_requests"] = []
        producer["head_repository"]["url"] = "https://api.github.com/repos/sakur35a/kandev"
        producer["head_repository"]["owner"] = {"login": "sakur35a"}
        producer["head_repository"]["full_name"] = "sakur35a/kandev"
        self.api.pull_requests = [fork]
        self.api.list_pull_requests_for_commit = lambda _sha: []

        locator = MODULE.quick_reuse_locator(self.api, fork, MERGE_A, "backend")

        self.assertIsNotNone(locator)
        self.assertEqual(locator["source_repository_id"], 202)
        self.assertEqual(locator["pull_number"], 42)

    def test_file_blob_metadata_uses_an_exact_revision_and_regular_file(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        requests = []

        def request(method, path, params=None):
            requests.append((method, path, params))
            return {"type": "file", "path": ".github/workflows/backend-tests.yml", "sha": "1" * 40, "size": 80}

        api.request = request
        metadata = api.get_file_blob(".github/workflows/backend-tests.yml", MERGE_A)
        self.assertEqual(metadata["sha"], "1" * 40)
        self.assertEqual(requests, [(
            "GET", "/repos/kdlbs/kandev/contents/.github/workflows/backend-tests.yml", {"ref": MERGE_A}
        )])
        api.request = lambda *_args, **_kwargs: {
            "type": "dir", "path": ".github/workflows/backend-tests.yml", "sha": "1" * 40, "size": 0
        }
        with self.assertRaisesRegex(MODULE.GateError, "invalid workflow metadata"):
            api.get_file_blob(".github/workflows/backend-tests.yml", MERGE_A)

    def test_workflow_content_is_regular_exact_revision_text(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        content = b"workflow: true\n"
        blob_sha = hashlib.sha1(f"blob {len(content)}\0".encode() + content, usedforsecurity=False).hexdigest()

        def request(method, path, params=None):
            self.assertEqual((method, path, params), (
                "GET",
                "/repos/kdlbs/kandev/contents/.github/workflows/backend-tests.yml",
                {"ref": MERGE_A},
            ))
            return {
                "type": "file",
                "path": ".github/workflows/backend-tests.yml",
                "sha": blob_sha,
                "size": len(content),
                "encoding": "base64",
                "content": MODULE.base64.b64encode(content).decode(),
            }

        api.request = request
        encoded = MODULE.base64.b64encode(content).decode()
        self.assertEqual(api.get_file_content(".github/workflows/backend-tests.yml", MERGE_A), "workflow: true\n")
        api.request = lambda *_args, **_kwargs: {
            "type": "file",
            "path": ".github/workflows/backend-tests.yml",
            "sha": blob_sha,
            "size": len(content),
            "encoding": "base64",
            "content": encoded[:5] + "\r\n" + encoded[5:],
        }
        self.assertEqual(api.get_file_content(".github/workflows/backend-tests.yml", MERGE_A), "workflow: true\n")

    def test_quick_reuse_api_queries_have_a_hard_budget(self):
        api = MODULE.GitHubApi("kdlbs", "kandev", "token", "https://api.github.com")
        api.request_budget = 1
        class FakeResponse:
            def __enter__(self):
                return self

            def __exit__(self, *_args):
                return False

            def read(self):
                return b'{"ok":true}'

        with patch.object(MODULE.urllib.request, "urlopen", return_value=FakeResponse()):
            self.assertEqual(api.request("GET", "/first"), {"ok": True})
            with self.assertRaisesRegex(MODULE.GateError, "bounded API query budget"):
                api.request("GET", "/second")

    def test_reconciled_full_ci_can_publish_both_reused_leaves(self):
        self.add_reused_full_ci_candidate()

        result = MODULE.reconcile_pull(self.api, 42)

        self.assertEqual(result.state, "success")
        self.assertEqual(self.api.statuses[-1][0:2], (HEAD_A, "success"))

    def test_publisher_withholds_success_when_a_newer_run_fails_during_job_read(self):
        self.add_reused_full_ci_candidate()

        with self.backend_read_transition(2, self.fail_newer_backend_run):
            result = MODULE.reconcile_pull(
                self.api, 42, cancel_obsolete_runs=False
            )

        self.assertIsNotNone(result)
        self.assertEqual(result.state, "pending")
        self.assertEqual(self.api.statuses[-1][0:2], (HEAD_A, "pending"))

    def test_publisher_withholds_success_when_a_retry_fails_during_job_read(self):
        self.add_reused_full_ci_candidate()

        with self.backend_read_transition(2, self.fail_backend_retry):
            result = MODULE.reconcile_pull(
                self.api, 42, cancel_obsolete_runs=False
            )

        self.assertIsNotNone(result)
        selected = next(value for value in self.api.runs["backend-tests.yml"] if value["id"] == 60)
        self.assertEqual(selected["run_attempt"], 2)
        self.assertEqual(result.state, "pending")
        self.assertEqual(self.api.statuses[-1][0:2], (HEAD_A, "pending"))

    def test_reconciled_full_ci_holds_when_a_reused_producer_is_invalidated(self):
        producers = self.add_reused_full_ci_candidate()
        producers["backend"][1]["conclusion"] = "failure"

        result = MODULE.reconcile_pull(self.api, 42)

        self.assertEqual(result.state, "pending")
        self.assertIn("reuse proof no longer matches current backend quick evidence", result.description)
        self.assertEqual(self.api.statuses[-1][0:2], (HEAD_A, "pending"))

    def test_reconciled_full_ci_keeps_an_unavailable_leaf_fresh(self):
        self.add_reused_full_ci_candidate(fresh_kinds={"backend"})

        result = MODULE.reconcile_pull(self.api, 42)

        self.assertEqual(result.state, "success")
        self.assertEqual(self.api.statuses[-1][0:2], (HEAD_A, "success"))

    def test_reconciled_reuse_keeps_required_sso_verdict(self):
        self.pull["changed_files"] = 1
        self.api.pull_requests = [copy.deepcopy(self.pull)]
        self.api.pull_files = [{
            "filename": "apps/backend/internal/auth/session.go",
            "status": "modified",
        }]
        self.add_reused_full_ci_candidate(sso_required=True)

        result = MODULE.reconcile_pull(self.api, 42)

        self.assertEqual(result.state, "success")
        self.assertEqual(self.api.statuses[-1][0:2], (HEAD_A, "success"))


if __name__ == "__main__":
    unittest.main()
