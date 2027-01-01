#!/usr/bin/env python3
"""Reconcile exact-head CI evidence into the trusted Full CI Gate status."""

from __future__ import annotations

import base64
import copy
import hashlib
import http.client
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any, Protocol

STATUS_CONTEXT = "Full CI Gate"
DEFAULT_BRANCH = "main"
GITHUB_ACTIONS_APP = "github-actions"
PAGE_SIZE = 100
JOB_PAGE_SIZE = 50
JOB_LIST_RETRY_STATUSES = frozenset({502, 503, 504})
JOB_LIST_MAX_RETRIES = 2
MAX_PAGES = 20
MAX_QUICK_REUSE_QUERIES = 256
CANONICAL_REPOSITORY = "kdlbs/kandev"
CANONICAL_REPOSITORY_ID = 1131388506
MERGED_CLEANUP_WORKFLOWS = ("backend-tests.yml", "e2e-tests.yml")
MERGED_CLEANUP_MAX_AGE = timedelta(minutes=60)
MERGED_CLEANUP_MAX_RUNS = 100
MERGED_CLEANUP_READBACK_MAX_POLLS = 16
MERGED_CLEANUP_READBACK_INTERVAL_SECONDS = 2
GITHUB_HOSTED_RUNNER_LABELS = frozenset({"ubuntu-latest", "windows-latest"})
CLEANUP_SAFE_DEFINITION_BLOBS = {
    ".github/workflows/backend-tests.yml": frozenset(
        {
            "a568e51ff38f3c503d95fc4a430c2b04faa04d40",
            "eae8eb5e17202317c5ec54927bddbccdb9d4b9f2",
            "160b06564fc5e7c03373f0e93d884086b23500a4",
        }
    ),
    ".github/workflows/e2e-tests.yml": frozenset(
        {
            "263039e3b357b58a58eb9be29b4a4f858494fa91",
            "19e1d345d2fac69c1235c97f1c5f261140334de4",
        }
    ),
    ".github/actions/plan-external-runners/action.yml": frozenset(
        {"3a5696884b9f2aa2e0fb005acb47f22b83b3bdc0"}
    ),
    ".github/scripts/runner-plan.py": frozenset(
        {"439653b1c4d14523d456824432ee2464245d7c88"}
    ),
    ".github/scripts/ci-shadow.py": frozenset(
        {"f0d68e116b07f920c2d2256b1045e46c3545d587"}
    ),
}
CLEANUP_SIGNATURE_QUERY = """
query CleanupCommitSignature($owner: String!, $name: String!, $oid: GitObjectID!) {
  repository(owner: $owner, name: $name) {
    object(oid: $oid) {
      ... on Commit {
        oid
        signature {
          isValid
          state
          signer { login }
        }
      }
    }
  }
}
"""


@dataclass(frozen=True)
class WorkflowCheck:
    workflow: str
    job: str


LEGACY_QUICK_CHECKS = (
    WorkflowCheck("backend-tests.yml", "Run Backend Tests"),
    WorkflowCheck("frontend-tests.yml", "Frontend Tests Passed"),
    WorkflowCheck("e2e-tests.yml", "E2E Tests Passed"),
)
DIRECT_QUICK_CHECKS = (
    WorkflowCheck("backend-tests.yml", "Backend quick checks"),
    WorkflowCheck("frontend-tests.yml", "Frontend quick checks"),
    WorkflowCheck("e2e-tests.yml", "E2E quick checks"),
)
COMMON_QUICK_CHECKS = (
    WorkflowCheck("architecture-lint.yml", "Architecture boundaries do not regress"),
    WorkflowCheck("lint-action-pinning.yml", "All action refs are SHA-pinned"),
    WorkflowCheck("lint-harness-files.yml", "Harness files pass lint"),
)
QUICK_CHECKS = (*LEGACY_QUICK_CHECKS, *COMMON_QUICK_CHECKS)
FULL_SUITE_JOBS = (
    "Run Backend Tests",
    "Frontend Tests Passed",
    "E2E Tests Passed",
)
FULL_CI_LABEL = "run-full-ci"
FULL_CI_ADMISSION_JOB = "Admit Full CI Request"
FULL_CI_ADMITTED_JOB = "Full CI Request Admitted"
FULL_CI_SSO_CALL_JOB = "SSO full suite"
FULL_CI_WORKFLOW = "full-ci.yml"
NEXT_FULL_SET = "It starts after the quick checks if run-full-ci is on. Else add it after review."
REVIEW_SIGNAL_WORKFLOW = "full-ci-review-signal.yml"
REVIEW_SIGNAL_CONCLUSIONS = frozenset({
    "success",
    "failure",
    "cancelled",
    "timed_out",
    "action_required",
    "neutral",
    "skipped",
    "startup_failure",
    "stale",
})
REVIEW_SIGNAL_FAILED_DESCRIPTION = (
    "Review signal failed; gate held pending. Reconcile manually with "
    "`gh workflow run full-ci-gate.yml --ref main -f pull_number=<PR>`."
)
REVIEW_SIGNAL_HOLD_UNVERIFIED_DESCRIPTION = (
    "Review signal state unavailable; gate held pending. Reconcile manually."
)
REVIEW_SIGNAL_HOLD_DESCRIPTIONS = frozenset({
    REVIEW_SIGNAL_FAILED_DESCRIPTION,
    REVIEW_SIGNAL_HOLD_UNVERIFIED_DESCRIPTION,
})
GITHUB_APPROVAL_PENDING_DESCRIPTION = (
    "A maintainer must approve this GitHub Actions run to resume the quick checks."
)
CANDIDATE_REVISION_STEP_PREFIX = "Verify tested revision "
WORKFLOW_DEFINITION_STEP_PREFIX = "Verify workflow definition revision "
FULL_CI_CHILD_WORKFLOWS = (
    "backend-tests.yml",
    "frontend-tests.yml",
    "e2e-tests.yml",
    "sso-account-lifecycle-validation.yml",
)
FULL_CI_CHILD_VERDICTS = (
    "Backend full suite / Backend suite verdict",
    "Frontend full suite / Frontend suite verdict",
    "E2E full suite / E2E suite verdict",
    "SSO full suite / SSO suite verdict",
)
QUICK_REUSE_INPUT_PREFIX = "Quick reuse inputs v1;"
QUICK_REUSE_DEFINITIONS = (
    ".github/workflows/full-ci.yml",
)
QUICK_REUSE_PRODUCERS = {
    "backend": ("backend-tests.yml", "Backend Static Checks", "Backend quick checks"),
    "frontend": ("frontend-tests.yml", "Run Frontend Lint and Build", "Frontend quick checks"),
}
QUICK_REUSE_LOCATOR_FIELDS = frozenset({
    "version", "kind", "workflow", "workflow_id", "run_id", "job_id", "attempt",
    "input_key", "destination_repository_id", "source_repository_id", "pull_number",
    "source_ref", "source_sha", "tested_sha", "base_branch", "diff_base_sha",
    "image_digest", "platform", "workflow_blob", "caller_blob",
})
FULL_CI_LEAF_WORKFLOWS = {
    "backend": {
        "workflow": "backend-tests.yml",
        "call_input": "reuse_locator: ${{ needs.admission.outputs.reuse_backend }}",
        "reuse_condition": "needs.changes.outputs.reuse_static_checks != 'true'",
    },
    "frontend": {
        "workflow": "frontend-tests.yml",
        "call_input": "reuse_locator: ${{ needs.admission.outputs.reuse_frontend }}",
        "reuse_condition": "needs.changes.outputs.reuse_frontend != 'true'",
    },
}
FULL_CI_LEAF_EVIDENCE_PREFIX = "Full CI leaf evidence v1;"
WORKFLOW_REVIEW_ASSOCIATIONS = frozenset({"COLLABORATOR", "MEMBER", "OWNER"})
SSO_SELECTION_STEP = "Verify backend and applicable SSO verdicts"
SSO_PATHS = (
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_test_results_test.py",
    ".github/scripts/sso_editor_clock_overlay.py",
    ".github/scripts/sso_editor_clock_overlay_test.py",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    "apps/backend/cmd/plugin-fixture/auth_v2*",
    "apps/backend/internal/auth/**",
    "apps/backend/internal/authz/**",
    "apps/backend/internal/backendapp/auth*",
    "apps/backend/internal/backendapp/boot_state*",
    "apps/backend/internal/backendapp/orgs.go",
    "apps/backend/internal/backendapp/sso_*",
    "apps/backend/internal/backendapp/testdata/team-sso/**",
    "apps/backend/internal/gateway/websocket/access*",
    "apps/backend/internal/gateway/websocket/sso_*",
    "apps/backend/internal/launcher/maintenance_auth*",
    "apps/backend/internal/launcher/maintenance_sso*",
    "apps/backend/internal/org/**",
    "apps/backend/internal/orgunit/**",
    "apps/backend/internal/plugins/auth_login*",
    "apps/backend/internal/plugins/sso*",
    "apps/web/app/auth/**",
    "apps/web/components/settings/account/sso-account-card.tsx",
    "apps/web/components/settings/sso/**",
    "apps/web/e2e/fixtures/team-sso.ts",
    "apps/web/e2e/tests/auth/mobile-team-sso.spec.ts",
    "apps/web/e2e/tests/auth/team-sso.spec.ts",
    "apps/web/hooks/domains/auth/**",
    "apps/web/lib/api/domains/auth-api*",
    "apps/web/lib/auth/**",
)
ALLOWED_WORKFLOWS = frozenset(
    {
        FULL_CI_WORKFLOW,
        "backend-tests.yml",
        "frontend-tests.yml",
        "e2e-tests.yml",
        "architecture-lint.yml",
        "lint-action-pinning.yml",
        "lint-harness-files.yml",
    }
)


@dataclass(frozen=True)
class Decision:
    state: str
    description: str
    target_url: str | None = None


@dataclass(frozen=True)
class MergedCleanupTarget:
    workflow: str
    workflow_id: int
    run: dict[str, Any]
    tested_sha: str
    pull_snapshot: tuple[Any, ...]
    queued_jobs: int
    occupied_runner_minutes: float

    @property
    def run_id(self) -> int:
        return self.run["id"]

    @property
    def attempt(self) -> int:
        return self.run["run_attempt"]


class GateError(RuntimeError):
    pass


class GitHubHttpError(GateError):
    def __init__(self, status_code: int, method: str, path: str, detail: str) -> None:
        self.status_code = status_code
        super().__init__(f"GitHub API {method} {path} returned {status_code}: {detail}")


class GateApi(Protocol):
    def get_pull(self, number: int) -> dict[str, Any]: ...

    def get_commit(self, sha: str) -> dict[str, Any]: ...

    def get_file_blob(self, path: str, ref: str) -> dict[str, Any]: ...

    def get_file_content(self, path: str, ref: str) -> str: ...

    def list_pull_requests_for_commit(self, sha: str) -> list[dict[str, Any]]: ...
    def list_open_pulls(self, owner: str, branch: str) -> list[dict[str, Any]]: ...

    def get_workflow_id(self, workflow: str) -> int: ...

    def list_pull_request_files(self, number: int) -> list[dict[str, Any]]: ...

    def list_pull_request_reviews(self, number: int) -> list[dict[str, Any]]: ...

    def list_workflow_runs(
        self, workflow: str, head_sha: str | None, event: str, branch: str | None = None
    ) -> list[dict[str, Any]]: ...

    def list_jobs(self, run: dict[str, Any]) -> list[dict[str, Any]]: ...

    def list_statuses(self, sha: str) -> list[dict[str, Any]]: ...

    def create_status(
        self, sha: str, state: str, description: str, target_url: str | None
    ) -> None: ...

    def cancel_workflow_run(self, run_id: int) -> None: ...


def workflow_path(value: Any, repository: str | None = None) -> str:
    if not isinstance(value, str):
        return ""
    path = value.split("@", 1)[0].removeprefix("./")
    prefix = f"{repository}/" if isinstance(repository, str) and repository else None
    return path.removeprefix(prefix) if prefix and path.startswith(prefix) else path


def repository_name(api: GateApi) -> str | None:
    value = getattr(api, "repository", None)
    return value if isinstance(value, str) and "/" in value else None


def exact_sha(value: Any) -> bool:
    return isinstance(value, str) and re.fullmatch(r"[0-9a-f]{40}", value) is not None


def pull_identity(pull: dict[str, Any]) -> tuple[Any, ...]:
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    head_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    return (
        pull.get("state"),
        base.get("ref"),
        base.get("sha"),
        head.get("sha"),
        head_repo.get("id"),
        pull.get("merge_commit_sha"),
    )


def pull_association_matches(association: Any, pull: dict[str, Any]) -> bool:
    if not isinstance(association, dict) or association.get("number") != pull.get("number"):
        return False
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    source_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
    associated_head = association.get("head") if isinstance(association.get("head"), dict) else {}
    associated_base = association.get("base") if isinstance(association.get("base"), dict) else {}
    associated_head_repo = associated_head.get("repo") if isinstance(associated_head.get("repo"), dict) else {}
    associated_base_repo = associated_base.get("repo") if isinstance(associated_base.get("repo"), dict) else {}
    return (
        associated_head_repo.get("id") == source_repo.get("id")
        and associated_head.get("ref") == head.get("ref")
        and associated_base_repo.get("id") == base_repo.get("id")
        and associated_base.get("ref") == base.get("ref")
        and associated_base.get("sha") == base.get("sha")
    )


def pulls_for_run_head(api: GateApi, sha: str, run: dict[str, Any]) -> list[dict[str, Any]]:
    pulls = api.list_pull_requests_for_commit(sha)
    if pulls:
        return pulls
    # GitHub links neither a fork's runs nor its open head commit to the PR.
    owner = ((run.get("head_repository") or {}).get("owner") or {}).get("login")
    branch = run.get("head_branch")
    if not owner or not branch:
        return []
    return [pull for pull in api.list_open_pulls(owner, branch) if (pull.get("head") or {}).get("sha") == sha]


def run_matches_pull(api: GateApi, run: dict[str, Any], pull: dict[str, Any]) -> bool:
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    source_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    run_repo = run.get("head_repository") if isinstance(run.get("head_repository"), dict) else {}
    if (
        run.get("head_sha") != head.get("sha")
        or run.get("head_branch") != head.get("ref")
        or run_repo.get("id") != source_repo.get("id")
    ):
        return False
    associations = run.get("pull_requests")
    if isinstance(associations, list) and associations:
        return len(associations) == 1 and pull_association_matches(associations[0], pull)
    head_sha = head.get("sha")
    if not exact_sha(head_sha):
        return False
    associated_pulls = pulls_for_run_head(api, head_sha, run)
    return len(associated_pulls) == 1 and pull_association_matches(associated_pulls[0], pull)


def matching_runs(
    api: GateApi,
    workflow: str,
    tested_sha: str,
    event: str,
    pull: dict[str, Any] | None = None,
) -> list[dict[str, Any]]:
    source_sha = pull.get("head", {}).get("sha") if pull is not None else tested_sha
    expected_workflow_id = api.get_workflow_id(workflow)
    if type(expected_workflow_id) is not int or expected_workflow_id <= 0:
        raise GateError(f"{workflow} has no trusted workflow identity")
    runs = api.list_workflow_runs(workflow, source_sha, event)
    expected_path = f".github/workflows/{workflow}"
    matches = []
    for run in runs:
        if not isinstance(run, dict):
            raise GateError(f"{workflow} returned an invalid workflow run")
        if workflow_path(run.get("path"), repository_name(api)) != expected_path:
            continue
        if run.get("workflow_id") != expected_workflow_id:
            continue
        if run.get("event") != event or run.get("head_sha") != source_sha:
            continue
        if pull is not None and not run_matches_pull(api, run, pull):
            continue
        matches.append(run)
    return sorted(matches, key=lambda item: (item.get("run_started_at") or item.get("created_at") or "", item.get("id", 0)), reverse=True)


def quick_reuse_run_order(runs: list[dict[str, Any]]) -> list[dict[str, Any]] | None:
    ids = [run.get("id") for run in runs]
    if not all(positive_id(value) for value in ids) or len(set(ids)) != len(ids):
        return None
    run_numbers = [run.get("run_number") for run in runs]
    if all(positive_id(value) for value in run_numbers):
        return sorted(runs, key=lambda run: (run["run_number"], run["id"]), reverse=True)
    created = [run.get("created_at") for run in runs]
    if not all(isinstance(value, str) and github_time(value) is not None for value in created):
        return None
    return sorted(runs, key=lambda run: (run["created_at"], run["id"]), reverse=True)


def quick_reuse_marker(job: dict[str, Any], kind: str) -> dict[str, str] | None:
    steps = job.get("steps")
    if not isinstance(steps, list):
        return None
    markers = [
        step for step in steps
        if isinstance(step, dict)
        and isinstance(step.get("name"), str)
        and step["name"].startswith(QUICK_REUSE_INPUT_PREFIX)
    ]
    if len(markers) != 1:
        return None
    marker = markers[0]
    if marker.get("status") != "completed" or marker.get("conclusion") != "success":
        return None
    match = re.fullmatch(
        r"Quick reuse inputs v1;kind=(backend|frontend);run=([1-9][0-9]*);"
        r"attempt=([1-9][0-9]*);base=([0-9a-f]{40});"
        r"image=(sha256:[0-9a-f]{64});platform=([^;]+);ref=([^\r\n]+)",
        marker["name"],
    )
    if match is None or match.group(1) != kind:
        return None
    return {
        "run_id": match.group(2),
        "attempt": match.group(3),
        "base": match.group(4),
        "image": match.group(5),
        "platform": match.group(6),
        "ref": match.group(7),
    }


def quick_reuse_locator(
    api: GateApi, pull: dict[str, Any], tested_sha: str, kind: str
) -> dict[str, Any] | None:
    contract = QUICK_REUSE_PRODUCERS.get(kind)
    if contract is None:
        return None
    workflow, leaf_name, verdict_name = contract
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    head_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
    source_sha = head.get("sha")
    destination_repository = repository_name(api)
    if (
        not exact_sha(tested_sha)
        or pull.get("state") != "open"
        or pull.get("merge_commit_sha") != tested_sha
        or base.get("ref") != DEFAULT_BRANCH
        or not positive_id(pull.get("number"))
        or not positive_id(head_repo.get("id"))
        or not positive_id(base_repo.get("id"))
        or (destination_repository is not None and base_repo.get("full_name") != destination_repository)
        or not exact_sha(source_sha)
        or not isinstance(head.get("ref"), str)
        or not head.get("ref")
    ):
        return None

    merge = api.get_commit(tested_sha)
    parents = merge.get("parents")
    if (
        not isinstance(parents, list)
        or len(parents) != 2
        or not all(isinstance(parent, dict) and exact_sha(parent.get("sha")) for parent in parents)
        or parents[1]["sha"] != source_sha
    ):
        return None
    base_sha = parents[0]["sha"]

    workflow_paths = (*QUICK_REUSE_DEFINITIONS, f".github/workflows/{workflow}")
    blobs: dict[str, str] = {}
    for path in workflow_paths:
        candidate = api.get_file_blob(path, tested_sha)
        baseline = api.get_file_blob(path, base_sha)
        if candidate["sha"] != baseline["sha"]:
            return None
        blobs[path] = candidate["sha"]

    old_strict = getattr(api, "strict_history", None)
    if old_strict is not None:
        api.strict_history = True
    try:
        runs = matching_runs(api, workflow, tested_sha, "pull_request", pull)
        ordered = quick_reuse_run_order(runs)
        if not ordered:
            return None
        run = ordered[0]
        run_id = run.get("id")
        run_attempt = run.get("run_attempt")
        if (
            run.get("status") != "completed"
            or run.get("conclusion") != "success"
            or not positive_id(run_attempt)
            or run_attempt > 20
        ):
            return None
        jobs = api.list_jobs(run)
        latest_runs = quick_reuse_run_order(
            matching_runs(api, workflow, tested_sha, "pull_request", pull)
        )
        if not latest_runs:
            return None
        latest_run = latest_runs[0]
        if (
            latest_run.get("id") != run_id
            or latest_run.get("run_attempt") != run_attempt
            or latest_run.get("status") != "completed"
            or latest_run.get("conclusion") != "success"
        ):
            return None
    finally:
        if old_strict is not None:
            api.strict_history = old_strict

    verdict = job_by_name(jobs, verdict_name)
    leaf = job_by_name(jobs, leaf_name)
    if verdict is None or leaf is None:
        return None
    for candidate in (verdict, leaf):
        candidate_attempt = candidate.get("run_attempt")
        if (
            candidate.get("run_id") != run_id
            or not positive_id(candidate_attempt)
            or candidate_attempt > run_attempt
            or candidate.get("head_sha") != source_sha
            or candidate.get("status") != "completed"
            or candidate.get("conclusion") != "success"
            or candidate_revision_state(candidate, tested_sha) != "passed"
        ):
            return None

    job_id = leaf.get("id")
    job_attempt = leaf.get("run_attempt")
    labels = leaf.get("labels")
    if (
        not positive_id(job_id)
        or not positive_id(job_attempt)
        or job_attempt > run_attempt
        or not isinstance(labels, list)
        or labels != ["ubuntu-latest"]
        or workflow_definition_revision_state(leaf, tested_sha) != "passed"
    ):
        return None
    marker = quick_reuse_marker(leaf, kind)
    if marker is None or (
        marker["run_id"] != str(run_id)
        or marker["attempt"] != str(job_attempt)
        or marker["base"] != base_sha
        or marker["ref"] != head.get("ref")
        or marker["platform"] != "Linux-X64"
    ):
        return None

    input_identity = {
        "version": 1,
        "kind": kind,
        "destination_repository_id": base_repo["id"],
        "source_repository_id": head_repo["id"],
        "pull_number": pull["number"],
        "source_ref": head["ref"],
        "source_sha": source_sha,
        "tested_sha": tested_sha,
        "base_branch": base["ref"],
        "diff_base_sha": base_sha,
        "image_digest": marker["image"],
        "platform": marker["platform"],
        "workflow": workflow,
        "workflow_id": run["workflow_id"],
        "workflow_blob": blobs[f".github/workflows/{workflow}"],
        "caller_blob": blobs[".github/workflows/full-ci.yml"],
    }
    key = hashlib.sha256(
        json.dumps(input_identity, sort_keys=True, separators=(",", ":")).encode("utf-8")
    ).hexdigest()
    return {
        "version": 1,
        "kind": kind,
        "workflow": workflow,
        "workflow_id": run["workflow_id"],
        "run_id": run_id,
        "job_id": job_id,
        "attempt": job_attempt,
        "input_key": f"sha256:{key}",
        "destination_repository_id": base_repo["id"],
        "source_repository_id": head_repo["id"],
        "pull_number": pull["number"],
        "source_ref": head["ref"],
        "source_sha": source_sha,
        "tested_sha": tested_sha,
        "base_branch": base["ref"],
        "diff_base_sha": base_sha,
        "image_digest": marker["image"],
        "platform": marker["platform"],
        "workflow_blob": blobs[f".github/workflows/{workflow}"],
        "caller_blob": blobs[".github/workflows/full-ci.yml"],
    }


def bind_quick_reuse_locator(
    locator: dict[str, Any] | None, run_id: int, attempt: int
) -> dict[str, Any] | None:
    if locator is None or not positive_id(run_id) or not positive_id(attempt):
        return None
    return {**locator, "admission_run_id": run_id, "admission_attempt": attempt}


def quick_reuse_consumer_decision(
    *,
    kind: str,
    locator_json: str,
    full_suite: bool,
    event_name: str,
    workflow_ref: str,
    repository: str,
    event: dict[str, Any],
    run_required: str,
    full_required: str,
    plan_runner: str,
    runner_os: str,
    runner_arch: str,
    image_digest: str,
    baseline_sha: str,
    tested_sha: str,
    merge_parents: list[str],
    run_id: int,
    run_attempt: int,
) -> dict[str, str]:
    """Fail open to fresh execution unless every admitted input still matches."""
    output = {
        "mode": "fresh",
        "reused": "false",
        "decision_attempt": str(run_attempt) if positive_id(run_attempt) else "",
        "admission_run_id": "",
        "admission_attempt": "",
        "producer_run_id": "",
        "producer_job_id": "",
        "producer_attempt": "",
        "input_key": "",
    }
    if not full_suite or full_required != "true":
        return output
    if run_required == "false":
        output["mode"] = "path-exempt"
        return output
    if run_required != "true":
        return output

    try:
        locator = json.loads(locator_json)
    except (TypeError, json.JSONDecodeError):
        return output
    contract = QUICK_REUSE_PRODUCERS.get(kind)
    pull = event.get("pull_request") if isinstance(event, dict) else None
    if not isinstance(pull, dict) or contract is None:
        return output
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    source_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
    workflow = contract[0]
    pull_number = pull.get("number")
    expected_ref = (
        f"{repository}/.github/workflows/{FULL_CI_WORKFLOW}"
        f"@refs/pull/{pull_number}/merge"
    )
    if (
        not isinstance(locator, dict)
        or set(locator) != QUICK_REUSE_LOCATOR_FIELDS | {"admission_run_id", "admission_attempt"}
        or type(locator.get("version")) is not int
        or locator.get("version") != 1
        or locator.get("kind") != kind
        or locator.get("workflow") != workflow
        or not positive_id(locator.get("workflow_id"))
        or not positive_id(locator.get("run_id"))
        or not positive_id(locator.get("job_id"))
        or not positive_id(locator.get("attempt"))
        or not positive_id(locator.get("admission_run_id"))
        or not positive_id(locator.get("admission_attempt"))
        or not positive_id(run_id)
        or not positive_id(run_attempt)
        or locator.get("admission_run_id") != run_id
        or locator.get("admission_attempt") > run_attempt
        or not re.fullmatch(r"sha256:[0-9a-f]{64}", str(locator.get("input_key", "")))
        or not exact_sha(locator.get("workflow_blob"))
        or not exact_sha(locator.get("caller_blob"))
        or repository != base_repo.get("full_name")
        or event_name != "pull_request"
        or pull.get("state") != "open"
        or base.get("ref") != DEFAULT_BRANCH
        or type(pull_number) is not int
        or not positive_id(source_repo.get("id"))
        or not positive_id(base_repo.get("id"))
        or not exact_sha(head.get("sha"))
        or not isinstance(head.get("ref"), str)
        or not head.get("ref")
        or not exact_sha(tested_sha)
        or pull.get("merge_commit_sha") != tested_sha
        or merge_parents != [baseline_sha, head.get("sha")]
        or not exact_sha(baseline_sha)
        or workflow_ref != expected_ref
        or plan_runner != "ubuntu-latest"
        or runner_os != "Linux"
        or runner_arch != "X64"
        or not re.fullmatch(r"sha256:[0-9a-f]{64}", image_digest)
        or locator.get("destination_repository_id") != base_repo.get("id")
        or locator.get("source_repository_id") != source_repo.get("id")
        or locator.get("pull_number") != pull_number
        or locator.get("source_ref") != head.get("ref")
        or locator.get("source_sha") != head.get("sha")
        or locator.get("tested_sha") != tested_sha
        or locator.get("base_branch") != base.get("ref")
        or locator.get("diff_base_sha") != baseline_sha
        or locator.get("image_digest") != image_digest
        or locator.get("platform") != "Linux-X64"
    ):
        return output

    output.update(
        mode="reused",
        reused="true",
        admission_run_id=str(locator["admission_run_id"]),
        admission_attempt=str(locator["admission_attempt"]),
        producer_run_id=str(locator["run_id"]),
        producer_job_id=str(locator["job_id"]),
        producer_attempt=str(locator["attempt"]),
        input_key=locator["input_key"],
    )
    return output


def associated_pr_numbers(api: GateApi, run: dict[str, Any], pull: dict[str, Any]) -> set[int]:
    repository = run.get("head_repository") if isinstance(run.get("head_repository"), dict) else {}
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    source_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    associations = run.get("pull_requests")
    if isinstance(associations, list) and associations:
        if (
            len(associations) == 1
            and repository.get("id") == source_repo.get("id")
            and run.get("head_branch") == head.get("ref")
            and pull_association_matches(associations[0], pull)
        ):
            return {pull["number"]}
        return set()
    tested_sha = run.get("head_sha")
    if (
        not exact_sha(tested_sha)
        or repository.get("id") != source_repo.get("id")
        or run.get("head_branch") != head.get("ref")
    ):
        return set()
    associated = api.list_pull_requests_for_commit(tested_sha)
    if len(associated) == 1 and pull_association_matches(associated[0], pull):
        return {pull["number"]}
    return set()


def cancel_obsolete_full_ci_runs(api: GateApi, pull: dict[str, Any], current_head_sha: str) -> None:
    number = pull.get("number")
    if not isinstance(number, int) or not exact_sha(current_head_sha):
        return
    head_branch = pull.get("head", {}).get("ref")
    current_repo_id = pull.get("head", {}).get("repo", {}).get("id")
    runs = api.list_workflow_runs(
        FULL_CI_WORKFLOW,
        None,
        "pull_request",
        head_branch if isinstance(head_branch, str) and head_branch else None,
    )
    for run in runs:
        if not isinstance(run, dict):
            raise GateError("Full CI returned an invalid workflow run during stale-run cleanup")
        if workflow_path(run.get("path"), repository_name(api)) != f".github/workflows/{FULL_CI_WORKFLOW}":
            continue
        if run.get("event") != "pull_request" or run.get("status") == "completed":
            continue
        run_repo_id = run.get("head_repository", {}).get("id")
        if run_repo_id != current_repo_id:
            continue
        if run.get("head_sha") == current_head_sha:
            continue
        if associated_pr_numbers(api, run, pull) != {number}:
            continue
        current = api.get_pull(number)
        current_head = current.get("head", {}).get("sha")
        current_repo = current.get("head", {}).get("repo", {}).get("id")
        expected_repo = pull.get("head", {}).get("repo", {}).get("id")
        if (
            current_head != pull.get("head", {}).get("sha")
            or current.get("base", {}).get("ref") != pull.get("base", {}).get("ref")
            or current.get("base", {}).get("sha") != pull.get("base", {}).get("sha")
            or current_repo != expected_repo
        ):
            raise GateError("the pull request changed before obsolete Full CI work could be cancelled")
        run_id = run.get("id")
        if not isinstance(run_id, int):
            raise GateError("obsolete Full CI run has no integer ID")
        api.cancel_workflow_run(run_id)


def job_by_name(jobs: list[dict[str, Any]], name: str) -> dict[str, Any] | None:
    found = [job for job in jobs if isinstance(job, dict) and job.get("name") == name]
    if len(found) > 1:
        raise GateError(f"workflow contains duplicate required job name: {name}")
    return found[0] if found else None


def all_jobs_skipped(jobs: list[dict[str, Any]]) -> bool:
    return bool(jobs) and all(
        isinstance(job, dict)
        and job.get("status") == "completed"
        and job.get("conclusion") == "skipped"
        for job in jobs
    )


def candidate_revision_state(job: dict[str, Any], tested_sha: str) -> str:
    return revision_step_state(job, CANDIDATE_REVISION_STEP_PREFIX, tested_sha)


def workflow_definition_revision_state(job: dict[str, Any], tested_sha: str) -> str:
    return revision_step_state(job, WORKFLOW_DEFINITION_STEP_PREFIX, tested_sha)


def revision_step_state(job: dict[str, Any], prefix: str, tested_sha: str) -> str:
    steps = job.get("steps")
    if not isinstance(steps, list):
        return "missing"
    markers = [
        step for step in steps
        if isinstance(step, dict)
        and isinstance(step.get("name"), str)
        and step["name"].startswith(prefix)
    ]
    if len(markers) != 1:
        return "missing"
    marker = markers[0]
    recorded_sha = marker["name"][len(prefix):]
    if not exact_sha(recorded_sha) or recorded_sha != tested_sha:
        return "stale"
    if marker.get("conclusion") == "success" and marker.get("status") == "completed":
        return "passed"
    if marker.get("conclusion") in {"failure", "timed_out", "cancelled", "action_required"}:
        return "failed"
    return "pending"


def sso_applicable(api: GateApi, pull: dict[str, Any]) -> bool | None:
    return sso_applicable_to_paths(pull_request_file_paths(api, pull))


def pull_request_file_paths(api: GateApi, pull: dict[str, Any]) -> list[str] | None:
    number = pull.get("number")
    changed_count = pull.get("changed_files")
    if type(number) is not int or type(changed_count) is not int or changed_count < 0:
        return None
    try:
        files = api.list_pull_request_files(number)
    except GateError:
        return None
    if len(files) != changed_count:
        return None

    changed_paths = []
    for file in files:
        if not isinstance(file, dict):
            return None
        filename = file.get("filename")
        status = file.get("status")
        if not isinstance(filename, str) or not filename or not isinstance(status, str) or status not in {
            "added", "removed", "modified", "renamed", "copied", "changed",
        }:
            return None
        changed_paths.append(filename)
        if status == "renamed":
            previous = file.get("previous_filename")
            if not isinstance(previous, str) or not previous:
                return None
            changed_paths.append(previous)

    return changed_paths


def _matches_sso_path(path: str, pattern: str) -> bool:
    """Match like the workflow filter: `*` stays in its directory, `/**` does not."""
    if pattern.endswith("/**"):
        return path.startswith(pattern[:-2])
    if pattern.endswith("*"):
        prefix = pattern[:-1]
        return path.startswith(prefix) and "/" not in path[len(prefix) :]
    return path == pattern


def sso_applicable_to_paths(paths: list[str] | None) -> bool | None:
    if paths is None:
        return None
    return any(_matches_sso_path(path, pattern) for path in paths for pattern in SSO_PATHS)


def repository_branch_exemption(api: GateApi, pull: dict[str, Any]) -> bool:
    head, base = pull.get("head") or {}, pull.get("base") or {}
    repo_id = (head.get("repo") or {}).get("id")
    # Only accounts with write access can push a repository branch.
    if (pull.get("user") or {}).get("type") != "User" or not positive_id(repo_id):
        return False
    if repo_id != (base.get("repo") or {}).get("id"):
        return False
    # The status belongs to the commit, so another open PR at this head would inherit it.
    owners = [
        other.get("number") for other in api.list_pull_requests_for_commit(head["sha"])
        if other.get("state") == "open" and (other.get("head") or {}).get("sha") == head["sha"]
        and (other.get("base") or {}).get("ref") == DEFAULT_BRANCH
    ]
    return owners == [pull.get("number")]


def workflow_definition_review_decision(
    api: GateApi,
    pull: dict[str, Any],
    changed_paths: list[str] | None,
    target_url: str | None,
) -> Decision | None:
    if changed_paths is not None and not any(
        path.startswith(".github/workflows/") for path in changed_paths
    ):
        return None

    number = pull.get("number")
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    source_sha = head.get("sha")
    author = pull.get("user") if isinstance(pull.get("user"), dict) else {}
    author_id = author.get("id")
    if (
        type(number) is not int
        or not exact_sha(source_sha)
        or type(author_id) is not int
        or author_id <= 0
    ):
        return Decision("pending", "Full CI cannot establish the current workflow review identity.", target_url)
    try:
        reviews = api.list_pull_request_reviews(number)
    except GateError as error:
        return Decision("error", f"Full CI could not verify workflow review evidence: {error}", target_url)
    if not isinstance(reviews, list):
        return Decision("error", "Full CI received an invalid workflow review history.", target_url)

    decisive_reviews = []
    for review in reviews:
        if not isinstance(review, dict):
            return Decision("error", "Full CI received an invalid workflow review.", target_url)
        reviewer = review.get("user") if isinstance(review.get("user"), dict) else {}
        reviewer_id = reviewer.get("id")
        login = reviewer.get("login")
        association = review.get("author_association")
        state = review.get("state")
        if (
            not isinstance(login, str)
            or not login
            or reviewer.get("type") != "User"
            or not isinstance(association, str)
            or association.upper() not in WORKFLOW_REVIEW_ASSOCIATIONS
            or state not in {"APPROVED", "CHANGES_REQUESTED", "COMMENTED", "DISMISSED"}
        ):
            continue
        if state == "COMMENTED":
            continue
        if type(reviewer_id) is not int or reviewer_id <= 0:
            return Decision("error", "Full CI received incomplete current workflow reviewer identity.", target_url)
        if reviewer_id == author_id:
            continue
        submitted_at = review.get("submitted_at")
        review_id = review.get("id")
        if not isinstance(submitted_at, str) or type(review_id) is not int:
            return Decision("error", "Full CI received incomplete current workflow review metadata.", target_url)
        decisive_reviews.append((submitted_at, review_id, reviewer_id, state, review.get("commit_id")))

    latest_by_reviewer: dict[int, tuple[str, Any]] = {}
    for _, _, reviewer_id, state, commit_id in sorted(decisive_reviews, key=lambda item: item[:2]):
        latest_by_reviewer[reviewer_id] = (state, commit_id)
    # A change request outlives a push; an approval covers only the reviewed commit.
    if any(state == "CHANGES_REQUESTED" for state, _ in latest_by_reviewer.values()):
        return Decision(
            "pending",
            "A current workflow review requests changes; Full CI cannot trust the workflow definition yet.",
            target_url,
        )
    if ("APPROVED", source_sha) not in latest_by_reviewer.values() and not repository_branch_exemption(api, pull):
        return Decision(
            "pending",
            "Workflow definitions need an independent review of the current head by a repository member.",
            target_url,
        )
    return None


def successful_step(job: dict[str, Any], name: str) -> bool:
    steps = job.get("steps")
    if not isinstance(steps, list):
        return False
    matches = [step for step in steps if isinstance(step, dict) and step.get("name") == name]
    return (
        len(matches) == 1
        and matches[0].get("status") == "completed"
        and matches[0].get("conclusion") == "success"
    )


def candidate_job_decision(
    job: dict[str, Any] | None,
    name: str,
    source_sha: str,
    tested_sha: str,
    target_url: str | None,
) -> Decision | None:
    if job is None:
        return Decision("error", f"Full CI is missing required child verdict: {name}.", target_url)
    if job.get("head_sha") != source_sha:
        return Decision("pending", f"{name} does not match the immutable PR source head.", target_url)
    revision = candidate_revision_state(job, tested_sha)
    if revision in {"missing", "stale", "pending"}:
        return Decision("pending", f"{name} has not verified the current candidate revision.", target_url)
    if revision == "failed":
        return Decision("failure", f"{name} failed to verify the current candidate revision.", target_url)
    if job.get("status") != "completed":
        return Decision("pending", f"{name} is queued or running.", target_url)
    if job.get("conclusion") != "success":
        return Decision("failure", f"{name} concluded {job.get('conclusion') or 'unknown'}.", target_url)
    return None


def referenced_workflow_decision(
    run: dict[str, Any],
    workflow: str,
    tested_sha: str,
    target_url: str | None,
    repository: str | None,
) -> Decision | None:
    references = run.get("referenced_workflows")
    if not isinstance(references, list):
        return Decision("error", "Full CI has no trusted reusable-workflow inventory.", target_url)
    expected_path = f".github/workflows/{workflow}"
    matches = [
        item
        for item in references
        if isinstance(item, dict) and workflow_path(item.get("path"), repository) == expected_path
    ]
    if len(matches) != 1:
        return Decision(
            "error",
            f"Full CI must reference exactly one {workflow} reusable workflow.",
            target_url,
        )
    revision = matches[0].get("sha")
    if not exact_sha(revision):
        return Decision("error", f"Full CI has no trusted definition revision for {workflow}.", target_url)
    if revision != tested_sha:
        return Decision(
            "pending",
            f"Full CI referenced {workflow} at a different definition revision.",
            target_url,
        )
    return None


def referenced_workflow_inventory_decision(
    run: dict[str, Any],
    target_url: str | None,
    repository: str | None,
) -> Decision | None:
    references = run.get("referenced_workflows")
    if not isinstance(references, list):
        return Decision("error", "Full CI has no trusted reusable-workflow inventory.", target_url)
    expected_paths = {
        f".github/workflows/{workflow}" for workflow in FULL_CI_CHILD_WORKFLOWS
    }
    seen = set()
    for item in references:
        if not isinstance(item, dict):
            return Decision("error", "Full CI has an invalid reusable-workflow reference.", target_url)
        path = workflow_path(item.get("path"), repository)
        if path not in expected_paths:
            return Decision("error", f"Full CI referenced an unreviewed workflow: {path or 'unknown'}.", target_url)
        if path in seen:
            return Decision("error", f"Full CI referenced {path} more than once.", target_url)
        seen.add(path)
    missing = expected_paths - seen
    if missing:
        paths = ", ".join(sorted(missing))
        return Decision("error", f"Full CI is missing referenced workflows: {paths}.", target_url)
    return None


def full_ci_leaf_job_name(kind: str) -> str:
    if kind == "backend":
        return "Backend full suite / Backend Static Checks"
    if kind == "frontend":
        return "Frontend full suite / Run Frontend Lint and Build"
    raise GateError("unknown Full CI static leaf")


def full_ci_leaf_verdict_name(kind: str) -> str:
    if kind == "backend":
        return FULL_CI_CHILD_VERDICTS[0]
    if kind == "frontend":
        return FULL_CI_CHILD_VERDICTS[1]
    raise GateError("unknown Full CI static leaf")


def full_ci_leaf_changes_job_name(kind: str) -> str:
    prefix = "Backend full suite" if kind == "backend" else "Frontend full suite"
    return f"{prefix} / Detect relevant changes"


def full_ci_leaf_definition_supports_evidence(
    api: GateApi, tested_sha: str, kind: str
) -> bool:
    contract = FULL_CI_LEAF_WORKFLOWS.get(kind)
    if contract is None:
        return False
    child = api.get_file_content(f".github/workflows/{contract['workflow']}", tested_sha)
    return f"{FULL_CI_LEAF_EVIDENCE_PREFIX}kind={kind};" in child


def full_ci_leaf_definition_supports_reuse(
    api: GateApi, tested_sha: str, kind: str
) -> bool:
    contract = FULL_CI_LEAF_WORKFLOWS.get(kind)
    if contract is None:
        return False
    caller = api.get_file_content(f".github/workflows/{FULL_CI_WORKFLOW}", tested_sha)
    child = api.get_file_content(f".github/workflows/{contract['workflow']}", tested_sha)
    return (
        contract["call_input"] in caller
        and f"{FULL_CI_LEAF_EVIDENCE_PREFIX}kind={kind};" in child
        and contract["reuse_condition"] in child
    )


def parse_full_ci_leaf_evidence(step: dict[str, Any], kind: str) -> dict[str, str] | None:
    name = step.get("name")
    if not isinstance(name, str):
        return None
    pattern = (
        rf"{re.escape(FULL_CI_LEAF_EVIDENCE_PREFIX)}kind={kind};"
        r"mode=(fresh|path-exempt|reused);"
        r"consumer_run=([1-9][0-9]*);consumer_attempt=([1-9][0-9]*);"
        r"decision_attempt=([1-9][0-9]*);"
        r"admission_run=([1-9][0-9]*|);admission_attempt=([1-9][0-9]*|);"
        r"producer_run=([1-9][0-9]*|);producer_job=([1-9][0-9]*|);"
        r"producer_attempt=([1-9][0-9]*|);input=(sha256:[0-9a-f]{64}|)"
    )
    match = re.fullmatch(pattern, name)
    if match is None:
        return None
    keys = (
        "mode", "consumer_run", "consumer_attempt", "decision_attempt",
        "admission_run", "admission_attempt", "producer_run", "producer_job",
        "producer_attempt", "input_key",
    )
    return dict(zip(keys, match.groups()))


def verify_full_ci_leaf_evidence(
    api: GateApi,
    pull: dict[str, Any],
    tested_sha: str,
    run: dict[str, Any],
    jobs: list[dict[str, Any]],
    kind: str,
) -> Decision | None:
    target_url = run.get("html_url")
    verdict_name = full_ci_leaf_verdict_name(kind)
    leaf_name = full_ci_leaf_job_name(kind)
    changes_name = full_ci_leaf_changes_job_name(kind)
    verdict = job_by_name(jobs, verdict_name)
    leaf = job_by_name(jobs, leaf_name)
    changes = job_by_name(jobs, changes_name)
    if verdict is None:
        return None
    steps = verdict.get("steps")
    if not isinstance(steps, list):
        steps = []
    matching_markers = [
        step for step in steps
        if isinstance(step, dict)
        and isinstance(step.get("name"), str)
        and step["name"].startswith(f"{FULL_CI_LEAF_EVIDENCE_PREFIX}kind={kind};")
    ]
    if not matching_markers and leaf is not None and leaf.get("conclusion") == "success":
        return None
    if not matching_markers:
        try:
            supported = full_ci_leaf_definition_supports_evidence(api, tested_sha, kind)
        except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError) as error:
            return Decision("error", f"Full CI could not verify {kind} leaf evidence support: {error}.", target_url)
        if not supported:
            return None
        return Decision(
            "error",
            f"{verdict_name} is missing the versioned {kind} leaf evidence marker.",
            target_url,
        )
    if len(matching_markers) != 1:
        return Decision("error", f"{verdict_name} has duplicate {kind} leaf evidence markers.", target_url)
    marker_step = matching_markers[0]
    if marker_step.get("status") != "completed" or marker_step.get("conclusion") != "success":
        return Decision("failure", f"{verdict_name} did not complete its {kind} leaf evidence marker.", target_url)
    try:
        supported = full_ci_leaf_definition_supports_evidence(api, tested_sha, kind)
    except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError) as error:
        return Decision("error", f"Full CI could not verify {kind} leaf evidence support: {error}.", target_url)
    if not supported:
        return Decision("error", f"Full CI {kind} leaf evidence is not implemented by its trusted definition.", target_url)
    marker = parse_full_ci_leaf_evidence(marker_step, kind)
    if marker is None:
        return Decision("error", f"{verdict_name} has malformed {kind} leaf evidence.", target_url)
    run_id = run.get("id")
    if (
        leaf is None
        or changes is None
        or verdict.get("run_id") != run_id
        or changes.get("run_id") != run_id
        or changes.get("status") != "completed"
        or changes.get("conclusion") != "success"
        or marker["consumer_run"] != str(run_id)
        or marker["consumer_attempt"] != str(verdict.get("run_attempt"))
        or marker["decision_attempt"] != str(changes.get("run_attempt"))
    ):
        return Decision("error", f"{verdict_name} has inconsistent {kind} leaf attempt ownership.", target_url)
    mode = marker["mode"]
    if mode == "fresh":
        if any(marker[field] for field in (
            "admission_run", "admission_attempt", "producer_run", "producer_job",
            "producer_attempt", "input_key",
        )) or leaf.get("status") != "completed" or leaf.get("conclusion") != "success":
            return Decision("error", f"{verdict_name} claims fresh {kind} coverage without an executed leaf.", target_url)
        return None
    if mode == "path-exempt":
        if any(marker[field] for field in (
            "admission_run", "admission_attempt", "producer_run", "producer_job",
            "producer_attempt", "input_key",
        )) or leaf.get("status") != "completed" or leaf.get("conclusion") != "skipped":
            return Decision("error", f"{verdict_name} claims a {kind} path exemption without a skipped leaf.", target_url)
        return None
    try:
        reuse_supported = full_ci_leaf_definition_supports_reuse(api, tested_sha, kind)
    except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError) as error:
        return Decision("error", f"Full CI could not verify {kind} reuse support: {error}.", target_url)
    if not reuse_supported:
        return Decision("error", f"Full CI {kind} reuse is not implemented by its trusted definition.", target_url)
    if leaf.get("status") != "completed" or leaf.get("conclusion") != "skipped":
        return Decision("error", f"{verdict_name} claims reused {kind} coverage without a skipped leaf.", target_url)
    admission = job_by_name(jobs, FULL_CI_ADMISSION_JOB)
    if (
        admission is None
        or admission.get("run_id") != run_id
        or admission.get("status") != "completed"
        or admission.get("conclusion") != "success"
        or marker["admission_run"] != str(run_id)
        or marker["admission_attempt"] != str(admission.get("run_attempt"))
    ):
        return Decision("error", f"{verdict_name} does not identify its successful admission output attempt.", target_url)
    try:
        current = quick_reuse_locator(api, pull, tested_sha, kind)
    except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError) as error:
        return Decision("error", f"Full CI could not recheck {kind} quick evidence: {error}.", target_url)
    if current is None or (
        marker["producer_run"] != str(current["run_id"])
        or marker["producer_job"] != str(current["job_id"])
        or marker["producer_attempt"] != str(current["attempt"])
        or marker["input_key"] != current["input_key"]
    ):
        return Decision("pending", f"{verdict_name} reuse proof no longer matches current {kind} quick evidence.", target_url)
    return None


def evaluate_full_ci_jobs(
    api: GateApi,
    pull: dict[str, Any],
    tested_sha: str,
    run: dict[str, Any],
    jobs: list[dict[str, Any]],
) -> Decision:
    target_url = run.get("html_url")
    source_sha = pull.get("head", {}).get("sha")
    repository = repository_name(api)
    inventory_result = referenced_workflow_inventory_decision(run, target_url, repository)
    if inventory_result:
        return inventory_result
    for workflow in FULL_CI_CHILD_WORKFLOWS:
        workflow_result = referenced_workflow_decision(
            run, workflow, tested_sha, target_url, repository
        )
        if workflow_result:
            return workflow_result
    changed_paths = pull_request_file_paths(api, pull)
    sso_required = sso_applicable_to_paths(changed_paths)

    for workflow, child_name, gate_name in zip(
        FULL_CI_CHILD_WORKFLOWS[:3], FULL_CI_CHILD_VERDICTS[:3], FULL_SUITE_JOBS
    ):
        child_result = candidate_job_decision(
            job_by_name(jobs, child_name), child_name, source_sha, tested_sha, target_url
        )
        if child_result:
            return child_result
        gate_result = candidate_job_decision(
            job_by_name(jobs, gate_name), gate_name, source_sha, tested_sha, target_url
        )
        if gate_result:
            return gate_result

    previous_budget = getattr(api, "request_budget", None)
    if hasattr(api, "request_budget"):
        api.request_budget = (
            MAX_QUICK_REUSE_QUERIES
            if previous_budget is None
            else min(previous_budget, MAX_QUICK_REUSE_QUERIES)
        )
    try:
        for kind in ("backend", "frontend"):
            reuse_result = verify_full_ci_leaf_evidence(
                api, pull, tested_sha, run, jobs, kind
            )
            if reuse_result:
                return reuse_result
    finally:
        if hasattr(api, "request_budget"):
            api.request_budget = previous_budget

    if sso_required is not False:
        workflow_result = referenced_workflow_decision(
            run,
            FULL_CI_CHILD_WORKFLOWS[3],
            tested_sha,
            target_url,
            repository,
        )
        if workflow_result:
            return workflow_result
        sso_result = candidate_job_decision(
            job_by_name(jobs, FULL_CI_CHILD_VERDICTS[3]),
            FULL_CI_CHILD_VERDICTS[3],
            source_sha,
            tested_sha,
            target_url,
        )
        if sso_result:
            return sso_result
    else:
        backend_gate = job_by_name(jobs, FULL_SUITE_JOBS[0])
        if backend_gate is None or not successful_step(backend_gate, SSO_SELECTION_STEP):
            return Decision("error", "Full CI has no successful SSO exclusion verdict.", target_url)
        sso_call = job_by_name(jobs, FULL_CI_SSO_CALL_JOB)
        sso_child = job_by_name(jobs, FULL_CI_CHILD_VERDICTS[3])
        if sso_call is not None:
            if sso_call.get("status") != "completed":
                return Decision("pending", "The SSO full-suite call is queued or running.", target_url)
            if sso_call.get("conclusion") == "skipped":
                if sso_child is not None:
                    return Decision("error", "The skipped SSO call has an executed child verdict.", target_url)
            elif sso_call.get("conclusion") != "success":
                return Decision(
                    "failure",
                    f"The SSO full-suite call concluded {sso_call.get('conclusion') or 'unknown'}.",
                    target_url,
                )
            else:
                sso_result = candidate_job_decision(
                    sso_child,
                    FULL_CI_CHILD_VERDICTS[3],
                    source_sha,
                    tested_sha,
                    target_url,
                )
                if sso_result:
                    return sso_result
        elif sso_child is not None:
            sso_result = candidate_job_decision(
                sso_child,
                FULL_CI_CHILD_VERDICTS[3],
                source_sha,
                tested_sha,
                target_url,
            )
            if sso_result:
                return sso_result
        else:
            return Decision("error", "Full CI has no explicit SSO skip or child verdict.", target_url)

    if run.get("conclusion") != "success":
        return Decision(
            "failure",
            f"Full CI did not pass all applicable suites: {run.get('conclusion') or 'unknown'}.",
            target_url,
        )
    review_result = workflow_definition_review_decision(api, pull, changed_paths, target_url)
    if review_result:
        return review_result
    return Decision("success", "Full CI passed all applicable suites for the current candidate.", target_url)


def checks_for_pull() -> tuple[WorkflowCheck, ...]:
    return (*DIRECT_QUICK_CHECKS, *COMMON_QUICK_CHECKS)


def evaluate_job(
    api: GateApi,
    check: WorkflowCheck,
    tested_sha: str,
    event: str,
    pull: dict[str, Any] | None = None,
) -> Decision:
    runs = matching_runs(api, check.workflow, tested_sha, event, pull)
    if not runs:
        return Decision("pending", f"Waiting for {check.job} on the current candidate.")

    run = runs[0]
    target_url = run.get("html_url")
    if run.get("conclusion") == "action_required":
        return Decision("pending", GITHUB_APPROVAL_PENDING_DESCRIPTION, target_url)
    jobs = api.list_jobs(run)
    job = job_by_name(jobs, check.job)
    if job is None:
        if run.get("status") != "completed":
            return Decision("pending", f"{check.job} is queued, running, or awaiting approval.", target_url)
        conclusion = run.get("conclusion") or "missing required job"
        return Decision("failure", f"The newest {check.job} run concluded {conclusion} without its verdict.", target_url)
    expected_job_head = pull.get("head", {}).get("sha") if pull is not None else tested_sha
    if job.get("head_sha") != expected_job_head:
        return Decision("pending", f"{check.job} does not match the immutable source head.", target_url)
    revision_state = candidate_revision_state(job, tested_sha)
    if revision_state in {"stale", "missing", "pending"}:
        return Decision("pending", f"{check.job} has not verified the tested candidate revision.", target_url)
    if revision_state == "failed":
        return Decision("failure", f"{check.job} failed to verify the tested candidate revision.", target_url)
    if run.get("status") != "completed" or job.get("status", "completed") != "completed":
        return Decision("pending", f"{check.job} is queued, running, or awaiting approval.", target_url)
    if job.get("conclusion") == "success" and run.get("conclusion") == "success":
        return Decision("success", f"{check.job} passed for the current candidate.", target_url)
    if job.get("conclusion") == "skipped":
        return Decision("failure", f"Required check {check.job} was skipped.", target_url)
    conclusion = job.get("conclusion") or run.get("conclusion") or "unknown"
    return Decision("failure", f"{check.job} concluded {conclusion}.", target_url)

def evaluate_full_ci(
    api: GateApi, pull: dict[str, Any], tested_sha: str
) -> Decision:
    runs = matching_runs(api, FULL_CI_WORKFLOW, tested_sha, "pull_request", pull)
    if not runs:
        return Decision(
            "pending",
            f"Full CI has not been requested for this head. {NEXT_FULL_SET}",
            pull.get("html_url"),
        )

    for run in runs:
        target_url = run.get("html_url")
        status = run.get("status")
        jobs = api.list_jobs(run)
        admitted = job_by_name(jobs, FULL_CI_ADMITTED_JOB)
        if admitted is None:
            if status != "completed":
                return Decision("pending", "Full CI admission is still being decided.", target_url)
            if run.get("conclusion") in {"cancelled", "failure", "timed_out"}:
                conclusion = run.get("conclusion")
                return Decision("failure", f"The newest Full CI run concluded {conclusion} without admission evidence.", target_url)
            return Decision("error", "Full CI run has no explicit admission marker.", target_url)
        if admitted.get("conclusion") == "skipped":
            admission = job_by_name(jobs, FULL_CI_ADMISSION_JOB)
            if admission is None:
                return Decision("error", "Full CI run has no explicit admission decision.", target_url)
            if admission.get("status") != "completed":
                return Decision("pending", "Full CI admission is still being decided.", target_url)
            if status != "completed" or admitted.get("status") != "completed":
                return Decision("pending", "Full CI admission is still being decided.", target_url)
            if admission.get("conclusion") == "skipped":
                if run.get("conclusion") in {"success", "skipped"} and all_jobs_skipped(jobs):
                    continue
                if run.get("conclusion") != "success":
                    conclusion = run.get("conclusion") or "unknown"
                    return Decision("failure", f"The newest non-admitted Full CI run concluded {conclusion}.", target_url)
                return Decision("failure", "Full CI skipped admission without a completed all-skipped no-op.", target_url)
            if admission.get("conclusion") != "success":
                conclusion = admission.get("conclusion") or "unknown"
                return Decision("failure", f"The newest Full CI admission concluded {conclusion}.", target_url)
            if run.get("conclusion") != "success":
                conclusion = run.get("conclusion") or "unknown"
                return Decision("failure", f"The newest non-admitted Full CI run concluded {conclusion}.", target_url)
            continue
        if admitted.get("head_sha") != pull.get("head", {}).get("sha"):
            return Decision("pending", "Full CI admission does not match the immutable PR source head.", target_url)
        revision_state = candidate_revision_state(admitted, tested_sha)
        if revision_state in {"stale", "missing"}:
            return Decision("pending", "Full CI admission has not verified the current candidate revision.", target_url)
        if revision_state == "pending":
            return Decision("pending", "Full CI admission has not verified the tested candidate revision.", target_url)
        if revision_state == "failed":
            return Decision("failure", "Full CI admission failed to verify the tested candidate revision.", target_url)
        workflow_state = workflow_definition_revision_state(admitted, tested_sha)
        if workflow_state in {"missing", "stale", "pending"}:
            return Decision("pending", "Full CI admission has not verified the current workflow definition revision.", target_url)
        if workflow_state == "failed":
            return Decision("failure", "Full CI admission failed to verify the current workflow definition revision.", target_url)
        if status != "completed":
            return Decision(
                "pending",
                "Full CI is queued, running, or awaiting GitHub approval.",
                target_url,
            )
        if admitted.get("conclusion") != "success":
            return Decision("failure", "Full CI admission marker did not succeed.", target_url)
        return evaluate_full_ci_jobs(api, pull, tested_sha, run, jobs)

    return Decision(
        "pending",
        f"Full CI has not been admitted for this head. {NEXT_FULL_SET}",
        pull.get("html_url"),
    )

def combine_checks(decisions: list[Decision]) -> Decision:
    for state in ("failure", "error"):
        found = next((item for item in decisions if item.state == state), None)
        if found:
            return found
    pending = next((item for item in decisions if item.state == "pending"), None)
    if pending:
        return pending
    return Decision("success", "All required checks passed for the current candidate.")


def evaluate_pull(api: GateApi, pull: dict[str, Any]) -> Decision:
    if pull.get("state") != "open":
        return Decision("pending", "The pull request is closed; no current candidate is eligible.")
    if pull.get("base", {}).get("ref") != DEFAULT_BRANCH:
        return Decision("failure", "Full CI Gate applies only to pull requests targeting main.", pull.get("html_url"))

    head_sha = pull.get("head", {}).get("sha")
    tested_sha = pull.get("merge_commit_sha")
    if not exact_sha(head_sha) or not exact_sha(tested_sha):
        return Decision("pending", "Waiting for GitHub to prepare the current pull request merge revision.", pull.get("html_url"))

    event = "pull_request"
    quick_checks = checks_for_pull()
    decisions = [evaluate_job(api, check, tested_sha, event, pull) for check in quick_checks]
    pending_quick = (
        next((item for item in decisions if item.state == "pending"), None)
        if not any(item.state in {"failure", "error"} for item in decisions)
        else None
    )
    if pending_quick is not None:
        branch_advice = (
            "" if pending_quick.description == GITHUB_APPROVAL_PENDING_DESCRIPTION
            else " If its run is done, update the branch."
        )
        return Decision(
            "pending",
            f"{pending_quick.description}{branch_advice}",
            pending_quick.target_url,
        )
    decisions.append(evaluate_full_ci(api, pull, tested_sha))
    return combine_checks(decisions)


def evaluate_merge_group(api: GateApi, sha: str) -> Decision:
    if not exact_sha(sha):
        return Decision("error", "The merge group did not provide a valid synthetic commit SHA.")
    decisions = [
        evaluate_job(api, check, sha, "merge_group")
        for check in QUICK_CHECKS
    ]
    result = combine_checks(decisions)
    if result.state == "success":
        return Decision("success", "All six required checks passed on this synthetic merge group.")
    return result


def reconcile_pull(
    api: GateApi,
    number: int,
    expected_head_sha: str | None = None,
    *,
    cancel_obsolete_runs: bool = True,
    forced_decision: Decision | None = None,
    allow_manual_review_recovery: bool = False,
) -> Decision | None:
    for _ in range(3):
        pull = api.get_pull(number)
        identity_before = pull_identity(pull)
        head_before = pull.get("head", {}).get("sha")
        merge_before = pull.get("merge_commit_sha")
        if expected_head_sha is not None and head_before != expected_head_sha:
            return None
        try:
            if (
                cancel_obsolete_runs
                and pull.get("state") == "open"
                and pull.get("base", {}).get("ref") == DEFAULT_BRANCH
            ):
                cancel_obsolete_full_ci_runs(api, pull, head_before)
            if forced_decision is not None:
                decision = forced_decision
            elif allow_manual_review_recovery:
                decision = evaluate_pull(api, pull)
            else:
                held_decision = review_signal_hold(api, head_before)
                decision = held_decision or evaluate_pull(api, pull)
        except GateError as error:
            decision = Decision(
                "error",
                f"Full CI evidence could not be reconciled: {error}",
                pull.get("html_url"),
            )
        current = api.get_pull(number)
        if pull_identity(current) == identity_before:
            if expected_head_sha is not None and current.get("head", {}).get("sha") != expected_head_sha:
                return None
            if current.get("state") == "open" and exact_sha(head_before):
                api.create_status(head_before, decision.state, decision.description[:140], decision.target_url)
            return decision
    raise GateError("the pull request changed during reconciliation; retry from a fresh event")


def review_signal_hold(api: GateApi, head_sha: str) -> Decision | None:
    try:
        statuses = api.list_statuses(head_sha)
    except GateError:
        return Decision("pending", REVIEW_SIGNAL_HOLD_UNVERIFIED_DESCRIPTION)
    if not isinstance(statuses, list):
        return Decision("pending", REVIEW_SIGNAL_HOLD_UNVERIFIED_DESCRIPTION)
    gate_statuses = []
    for status in statuses:
        if not isinstance(status, dict):
            return Decision("pending", REVIEW_SIGNAL_HOLD_UNVERIFIED_DESCRIPTION)
        if status.get("context") != STATUS_CONTEXT:
            continue
        if type(status.get("id")) is not int or status["id"] <= 0:
            return Decision("pending", REVIEW_SIGNAL_HOLD_UNVERIFIED_DESCRIPTION)
        gate_statuses.append(status)
    if not gate_statuses:
        return None
    latest = max(gate_statuses, key=lambda status: status["id"])
    if (
        latest.get("state") == "pending"
        and latest.get("description") in REVIEW_SIGNAL_HOLD_DESCRIPTIONS
    ):
        return Decision("pending", latest["description"])
    return None


def reconcile_group(api: GateApi, sha: str) -> Decision:
    try:
        decision = evaluate_merge_group(api, sha)
    except GateError as error:
        decision = Decision("error", f"Merge-group evidence could not be reconciled: {error}")
    if exact_sha(sha):
        api.create_status(sha, decision.state, decision.description[:140], decision.target_url)
    return decision


class GitHubApi:
    def __init__(self, owner: str, repo: str, token: str, api_url: str) -> None:
        self.owner_name = owner
        self.repo_name = repo
        self.owner = urllib.parse.quote(owner, safe="")
        self.repo = urllib.parse.quote(repo, safe="")
        self.repository = f"{owner}/{repo}"
        self.token = token
        self.api_url = api_url.rstrip("/")
        self.workflow_ids: dict[str, int] = {}
        self.strict_history = False
        self.request_budget: int | None = None

    def request(
        self,
        method: str,
        path: str,
        params: dict[str, Any] | None = None,
        body: dict[str, Any] | None = None,
    ) -> Any:
        if self.request_budget is not None:
            if self.request_budget <= 0:
                raise GateError("Quick reuse evidence exceeded its bounded API query budget")
            self.request_budget -= 1
        query = urllib.parse.urlencode(params or {})
        url = f"{self.api_url}{path}" + (f"?{query}" if query else "")
        payload = json.dumps(body).encode() if body is not None else None
        request = urllib.request.Request(
            url,
            data=payload,
            method=method,
            headers={
                "Accept": "application/vnd.github+json",
                "Authorization": f"Bearer {self.token}",
                "X-GitHub-Api-Version": "2022-11-28",
                "Content-Type": "application/json",
                "User-Agent": "kandev-full-ci-gate",
            },
        )
        try:
            with urllib.request.urlopen(request, timeout=30) as response:
                raw = response.read()
        except urllib.error.HTTPError as error:
            try:
                detail = error.read().decode("utf-8", errors="replace")[:500]
            except (OSError, http.client.HTTPException) as body_error:
                detail = f"error response body unavailable: {body_error}"
            raise GitHubHttpError(error.code, method, path, detail) from error
        except urllib.error.URLError as error:
            raise GateError(f"GitHub API request failed for {path}: {error.reason}") from error
        except (OSError, http.client.HTTPException) as error:
            raise GateError(f"GitHub API request failed for {path}: {error}") from error
        if not raw:
            return None
        try:
            return json.loads(raw)
        except json.JSONDecodeError as error:
            raise GateError(f"GitHub API returned invalid JSON for {path}") from error

    def repository_path(self, suffix: str) -> str:
        return f"/repos/{self.owner}/{self.repo}{suffix}"

    def get_pull(self, number: int) -> dict[str, Any]:
        result = self.request("GET", self.repository_path(f"/pulls/{number}"))
        if not isinstance(result, dict):
            raise GateError("GitHub returned an invalid pull request")
        return result

    def get_commit(self, sha: str) -> dict[str, Any]:
        if not exact_sha(sha):
            raise GateError("cannot read a commit with an invalid SHA")
        result = self.request("GET", self.repository_path(f"/git/commits/{sha}"))
        if not isinstance(result, dict):
            raise GateError("GitHub returned an invalid commit")
        return result

    def get_file_blob(self, path: str, ref: str) -> dict[str, Any]:
        if not path.startswith(".github/workflows/") or not exact_sha(ref):
            raise GateError("cannot read workflow metadata for an invalid path or revision")
        encoded_path = "/".join(urllib.parse.quote(part, safe="") for part in path.split("/"))
        result = self.request(
            "GET", self.repository_path(f"/contents/{encoded_path}"), {"ref": ref}
        )
        if (
            not isinstance(result, dict)
            or result.get("type") != "file"
            or result.get("path") != path
            or not exact_sha(result.get("sha"))
            or type(result.get("size")) is not int
            or not 1 <= result["size"] <= 100_000
        ):
            raise GateError(f"GitHub returned invalid workflow metadata for {path}")
        return result

    def get_file_content(self, path: str, ref: str) -> str:
        if not path.startswith(".github/workflows/") or not exact_sha(ref):
            raise GateError("cannot read workflow content for an invalid path or revision")
        encoded_path = "/".join(urllib.parse.quote(part, safe="") for part in path.split("/"))
        result = self.request(
            "GET", self.repository_path(f"/contents/{encoded_path}"), {"ref": ref}
        )
        if (
            not isinstance(result, dict)
            or result.get("type") != "file"
            or result.get("path") != path
            or not exact_sha(result.get("sha"))
            or type(result.get("size")) is not int
            or not 1 <= result["size"] <= 100_000
            or result.get("encoding") != "base64"
            or not isinstance(result.get("content"), str)
        ):
            raise GateError(f"GitHub returned invalid workflow content for {path}")
        try:
            encoded = re.sub(r"[ \t\r\n]", "", result["content"])
            content = base64.b64decode(encoded, validate=True)
        except ValueError as error:
            raise GateError(f"GitHub returned invalid workflow content for {path}") from error
        blob_header = f"blob {len(content)}\0".encode("ascii")
        digest = hashlib.sha1(blob_header + content, usedforsecurity=False).hexdigest()
        if len(content) != result["size"] or digest != result["sha"]:
            raise GateError(f"GitHub returned mismatched workflow content for {path}")
        try:
            return content.decode("utf-8")
        except UnicodeDecodeError as error:
            raise GateError(f"GitHub returned non-text workflow content for {path}") from error

    def list_pull_requests_for_commit(self, sha: str) -> list[dict[str, Any]]:
        path_sha = urllib.parse.quote(sha, safe="")
        return self.list_pages(self.repository_path(f"/commits/{path_sha}/pulls"), {})

    def list_open_pulls(self, owner: str, branch: str) -> list[dict[str, Any]]:
        return self.list_pages(
            self.repository_path("/pulls"),
            {"state": "open", "base": DEFAULT_BRANCH, "head": f"{owner}:{branch}"},
        )

    def get_workflow_id(self, workflow: str) -> int:
        if workflow in self.workflow_ids:
            return self.workflow_ids[workflow]
        encoded = urllib.parse.quote(workflow, safe="")
        result = self.request("GET", self.repository_path(f"/actions/workflows/{encoded}"))
        expected_path = f".github/workflows/{workflow}"
        if (
            not isinstance(result, dict)
            or workflow_path(result.get("path"), self.repository) != expected_path
            or result.get("state") != "active"
            or type(result.get("id")) is not int
            or result["id"] <= 0
        ):
            raise GateError(f"GitHub returned an invalid trusted workflow identity for {workflow}")
        self.workflow_ids[workflow] = result["id"]
        return result["id"]

    def list_merged_cleanup_runs(self, workflow: str, branch: str, status: str) -> list[dict[str, Any]]:
        path = self.repository_path(
            f"/actions/workflows/{urllib.parse.quote(workflow, safe='')}/runs"
        )
        return self.list_pages(
            path,
            {"event": "pull_request", "branch": branch, "status": status},
            array_key="workflow_runs",
            strict=True,
        )

    def get_workflow_run(self, run_id: int) -> dict[str, Any]:
        if not positive_id(run_id):
            raise GateError("cannot read an invalid workflow run ID")
        result = self.request("GET", self.repository_path(f"/actions/runs/{run_id}"))
        if not isinstance(result, dict):
            raise GateError("GitHub returned an invalid workflow run")
        return result

    def list_jobs_for_attempt(self, run_id: int, attempt: int) -> list[dict[str, Any]]:
        if not positive_id(run_id) or not positive_id(attempt) or attempt > 20:
            raise GateError("cannot read an invalid workflow attempt")
        path = self.repository_path(f"/actions/runs/{run_id}/attempts/{attempt}/jobs")
        jobs = self.list_pages(path, {}, array_key="jobs", strict=True)
        ids = [job.get("id") for job in jobs]
        if not all(positive_id(job_id) for job_id in ids) or len(set(ids)) != len(ids):
            raise GateError("GitHub returned invalid or repeated attempt jobs")
        return jobs

    def list_open_pull_requests_for_head(self, owner: str, branch: str) -> list[dict[str, Any]]:
        if not owner or not branch:
            raise GateError("cannot check an invalid source branch")
        return self.list_pages(
            self.repository_path("/pulls"),
            {"state": "open", "head": f"{owner}:{branch}"},
        )

    def get_source_repository(self, repository_id: int) -> dict[str, Any]:
        if not positive_id(repository_id):
            raise GateError("cannot read an invalid source repository ID")
        result = self.request("GET", f"/repositories/{repository_id}")
        if not isinstance(result, dict):
            raise GateError("GitHub returned an invalid source repository")
        return result

    def get_source_branch_sha(self, owner: str, repo: str, branch: str) -> str:
        owner_path = urllib.parse.quote(owner, safe="")
        repo_path = urllib.parse.quote(repo, safe="")
        branch_path = urllib.parse.quote(branch, safe="")
        result = self.request(
            "GET", f"/repos/{owner_path}/{repo_path}/branches/{branch_path}"
        )
        sha = ((result.get("commit") or {}).get("sha") if isinstance(result, dict) else None)
        if not exact_sha(sha):
            raise GateError("GitHub returned an invalid source branch head")
        return sha

    def get_commit(self, sha: str) -> dict[str, Any]:
        if not exact_sha(sha):
            raise GateError("cannot read an invalid commit SHA")
        result = self.request("GET", self.repository_path(f"/commits/{sha}"))
        if not isinstance(result, dict) or result.get("sha") != sha:
            raise GateError("GitHub returned an invalid commit")
        return result

    def is_commit_on_main(self, sha: str) -> bool:
        if not exact_sha(sha):
            return False
        result = self.request(
            "GET", self.repository_path(f"/compare/{sha}...{DEFAULT_BRANCH}")
        )
        return (
            isinstance(result, dict)
            and result.get("status") in ("ahead", "identical")
            and (result.get("base_commit") or {}).get("sha") == sha
        )

    def get_blob_id(self, path: str, sha: str) -> str:
        if path not in CLEANUP_SAFE_DEFINITION_BLOBS or not exact_sha(sha):
            raise GateError("cannot read an unaudited workflow definition")
        encoded_path = urllib.parse.quote(path, safe="/")
        result = self.request(
            "GET", self.repository_path(f"/contents/{encoded_path}"), {"ref": sha}
        )
        blob = result.get("sha") if isinstance(result, dict) and result.get("type") == "file" else None
        if not exact_sha(blob):
            raise GateError("GitHub returned an invalid workflow definition blob")
        return blob

    def get_commit_signature(self, sha: str) -> dict[str, Any]:
        if not exact_sha(sha):
            raise GateError("cannot attribute an invalid commit signature")
        result = self.request(
            "POST",
            "/graphql",
            body={
                "query": CLEANUP_SIGNATURE_QUERY,
                "variables": {"owner": self.owner_name, "name": self.repo_name, "oid": sha},
            },
        )
        if not isinstance(result, dict) or result.get("errors"):
            raise GateError("GitHub could not attribute the tested merge signature")
        repository = (result.get("data") or {}).get("repository")
        commit = (repository or {}).get("object") if isinstance(repository, dict) else None
        if not isinstance(commit, dict) or commit.get("oid") != sha:
            raise GateError("GitHub returned an invalid tested merge signature")
        signature = commit.get("signature")
        return signature if isinstance(signature, dict) else {}

    def list_pull_request_files(self, number: int) -> list[dict[str, Any]]:
        return self.list_pages(self.repository_path(f"/pulls/{number}/files"), {})

    def list_pull_request_reviews(self, number: int) -> list[dict[str, Any]]:
        return self.list_pages(self.repository_path(f"/pulls/{number}/reviews"), {})

    def list_workflow_runs(
        self, workflow: str, head_sha: str | None, event: str, branch: str | None = None
    ) -> list[dict[str, Any]]:
        path = self.repository_path(f"/actions/workflows/{urllib.parse.quote(workflow, safe='')}/runs")
        params: dict[str, Any] = {"event": event}
        if head_sha:
            params["head_sha"] = head_sha
        if branch:
            params["branch"] = branch
        return self.list_pages(
            path,
            params,
            array_key="workflow_runs", strict=self.strict_history,
        )

    def list_jobs(self, run: dict[str, Any]) -> list[dict[str, Any]]:
        run_id = run.get("id")
        count = run.get("run_attempt")
        if type(run_id) is not int or run_id < 1:
            raise GateError("GitHub returned a workflow run without an integer ID")
        if type(count) is not int or not 1 <= count <= 20:
            raise GateError("GitHub returned invalid or excessive workflow attempt history")
        latest_by_name: dict[str, list[dict[str, Any]]] = {}
        for attempt in range(1, count + 1):
            jobs = self.list_pages(
                self.repository_path(f"/actions/runs/{run_id}/attempts/{attempt}/jobs"),
                {},
                array_key="jobs", strict=self.strict_history,
                page_size=JOB_PAGE_SIZE,
                retry_statuses=JOB_LIST_RETRY_STATUSES,
                max_retries=JOB_LIST_MAX_RETRIES,
            )
            attempt_by_name: dict[str, list[dict[str, Any]]] = {}
            for job in jobs:
                name = job.get("name")
                if not isinstance(name, str) or not name:
                    raise GateError("GitHub returned a workflow job without a name")
                attempt_by_name.setdefault(name, []).append(job)
            latest_by_name.update(attempt_by_name)
        return [job for jobs in latest_by_name.values() for job in jobs]

    def list_statuses(self, sha: str) -> list[dict[str, Any]]:
        if not exact_sha(sha):
            raise GateError("cannot read commit statuses for an invalid SHA")
        encoded_sha = urllib.parse.quote(sha, safe="")
        return self.list_pages(
            self.repository_path(f"/commits/{encoded_sha}/statuses"),
            {},
        )

    def list_pages(
        self,
        path: str,
        params: dict[str, Any],
        array_key: str | None = None,
        *,
        strict: bool = False,
        page_size: int | None = None,
        retry_statuses: frozenset[int] = frozenset(),
        max_retries: int = 0,
    ) -> list[dict[str, Any]]:
        if page_size is None:
            page_size = PAGE_SIZE
        values: list[dict[str, Any]] = []
        expected_count: int | None = None
        for page in range(1, MAX_PAGES + 1):
            request_params = {**params, "per_page": page_size, "page": page}
            for retry in range(max_retries + 1):
                try:
                    response = self.request("GET", path, request_params)
                    break
                except GitHubHttpError as error:
                    if error.status_code not in retry_statuses or retry >= max_retries:
                        raise
                    time.sleep(2**retry)
            if array_key is None:
                items = response
                count = None
            else:
                if not isinstance(response, dict):
                    raise GateError(f"GitHub returned an invalid list for {path}")
                items = response.get(array_key)
                count = response.get("total_count")
            if not isinstance(items, list):
                raise GateError(f"GitHub returned an invalid list for {path}")
            if strict and (
                type(count) is not int or count >= 1000
                or (expected_count is not None and count != expected_count)
                or len(items) != min(page_size, count - len(values))
                or not all(isinstance(item, dict) for item in items)
            ):
                raise GateError("Incomplete or changing workflow pages")
            if count is not None:
                if not isinstance(count, int) or count < 0:
                    raise GateError(f"GitHub returned an invalid item count for {path}")
                if expected_count is None:
                    expected_count = count
            if strict and self.strict_history:
                ids = [row.get("id") for row in values + items]
                if not all(positive_id(i) for i in ids) or len(set(ids)) != len(ids):
                    raise GateError("Invalid or repeated workflow history entry")
            values.extend(items)
            if expected_count is None and len(items) < page_size:
                return values
            if expected_count is not None and len(values) >= expected_count:
                return values
            if not items:
                break
        if expected_count is None or len(values) < expected_count:
            raise GateError(f"GitHub returned incomplete pages for {path}")
        return values

    def create_status(
        self, sha: str, state: str, description: str, target_url: str | None
    ) -> None:
        body = {"state": state, "context": STATUS_CONTEXT, "description": description}
        if target_url:
            body["target_url"] = target_url
        path_sha = urllib.parse.quote(sha, safe="")
        self.request("POST", self.repository_path(f"/statuses/{path_sha}"), body=body)

    def cancel_workflow_run(self, run_id: int) -> None:
        self.request(
            "POST",
            self.repository_path(f"/actions/runs/{run_id}/cancel"),
        )


OBSERVED_WORKFLOWS = (FULL_CI_WORKFLOW, *FULL_CI_CHILD_WORKFLOWS)


def positive_id(value: Any) -> bool:
    return type(value) is int and value > 0


def cleanup_snapshot(pull: dict[str, Any]) -> tuple[Any, ...]:
    repo = (pull.get("base") or {}).get("repo") or {}
    return (pull.get("number"), *pull_identity(pull), (pull.get("head") or {}).get("ref"),
            repo.get("id"), repo.get("full_name"),
            pull.get("closed_at"), pull.get("merged"))


def cleanup_inventory(api: GitHubApi, branch: str):
    seen = set()
    for workflow in OBSERVED_WORKFLOWS:
        workflow_id = api.get_workflow_id(workflow)
        path = api.repository_path(f"/actions/workflows/{workflow}/runs")
        for status in ("queued", "pending", "in_progress"):
            params = {"event": "pull_request", "branch": branch, "status": status}
            runs = api.list_pages(path, params, array_key="workflow_runs", strict=True)
            for run in runs:
                run_id = run.get("id")
                if not positive_id(run_id) or run_id in seen or run.get("status") != status:
                    raise GateError("Invalid or changing cleanup inventory")
                seen.add(run_id)
                yield workflow, workflow_id, run


def cleanup_candidate(api: GitHubApi, pull: dict[str, Any], workflow: str,
                      workflow_id: int, run: dict[str, Any]) -> bool:
    head = pull["head"]
    sha = run.get("head_sha")
    associations = run.get("pull_requests")
    repo = run.get("repository") or {}
    source = run.get("head_repository") or {}
    if (
        run.get("event") != "pull_request"
        or workflow_path(run.get("path"), api.repository) != f".github/workflows/{workflow}"
        or run.get("workflow_id") != workflow_id
        or repo.get("id") != pull["base"]["repo"]["id"]
        or repo.get("full_name") != api.repository
        or source.get("id") != head["repo"]["id"]
        or run.get("head_branch") != head["ref"]
        or not positive_id(run.get("run_attempt"))
        or not exact_sha(sha)
        or (pull["state"] == "open" and sha == head["sha"])
        or not isinstance(associations, list)
    ):
        return False
    associated_sha = None
    if associations:
        if len(associations) != 1 or not pull_association_matches(associations[0], pull):
            return False
        associated_sha = associations[0]["head"].get("sha")
        if associated_sha not in (sha, head["sha"]):
            return False
    owners = api.list_pull_requests_for_commit(sha)
    # The commit lookup omits closed, unmerged PRs. Observation can use
    # a verified run association when the lookup reports no other owner.
    if not owners and pull["state"] == "closed" and pull["merged"] is False:
        return associated_sha == sha
    return len(owners) == 1 and pull_association_matches(owners[0], pull)


def observe_obsolete(api: GitHubApi, event: dict[str, Any]) -> list[tuple[int, int]]:
    action = event.get("action")
    pull = event.get("pull_request") or {}
    head, base = pull.get("head") or {}, pull.get("base") or {}
    number = pull.get("number")
    closed = action == "closed"
    if (
        action not in ("closed", "synchronize") or not positive_id(number)
        or pull.get("state") != ("closed" if closed else "open")
        or base.get("ref") != DEFAULT_BRANCH
        or (base.get("repo") or {}).get("full_name") != api.repository
        or not positive_id(base["repo"].get("id"))
        or not positive_id((head.get("repo") or {}).get("id"))
        or not isinstance(head.get("ref"), str) or not head["ref"]
        or not exact_sha(head.get("sha")) or not exact_sha(base.get("sha"))
        or (closed and (not pull.get("closed_at") or type(pull.get("merged")) is not bool))
    ):
        raise GateError("Unverified cleanup event")
    snapshot = cleanup_snapshot(pull)
    if cleanup_snapshot(api.get_pull(number)) != snapshot:
        print(f"PR {number} changed before observation")
        return []
    inventory = list(cleanup_inventory(api, head["ref"]))
    selected = []
    for workflow, workflow_id, run in inventory:
        run_id = run["id"]
        if not cleanup_candidate(api, pull, workflow, workflow_id, run):
            print(f"Skip PR {number} {workflow} run {run_id}: ineligible or ambiguous")
            continue
        latest = api.request("GET", api.repository_path(f"/actions/runs/{run_id}"))
        fields = ("id", "run_attempt", "status", "event", "workflow_id", "path", "head_sha",
                  "head_branch", "head_repository", "repository", "pull_requests")
        if (not isinstance(latest, dict) or any(run.get(k) != latest.get(k) for k in fields)
                or not cleanup_candidate(api, pull, workflow, workflow_id, latest)):
            print(f"Skip PR {number} {workflow} run {run_id}: attempt or ownership changed")
            continue
        if cleanup_snapshot(api.get_pull(number)) != snapshot:
            print(f"PR {number} changed during observation. Discard inventory.")
            return []
        selected.append((workflow, run))
    for workflow, run in selected:
        print(f"Observe only PR {number} {workflow} head {run['head_sha']} "
              f"run {run['id']} attempt {run['run_attempt']}")
    return [(run["id"], run["run_attempt"]) for _, run in selected]


def merged_cleanup_snapshot(pull: dict[str, Any]) -> tuple[Any, ...]:
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
    head_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    owner = head_repo.get("owner") if isinstance(head_repo.get("owner"), dict) else {}
    return (
        pull.get("number"), pull.get("state"), base.get("ref"), base.get("sha"),
        base_repo.get("id"), base_repo.get("full_name"), head.get("ref"), head.get("sha"),
        head_repo.get("id"), head_repo.get("full_name"), owner.get("login"),
        pull.get("closed_at"), pull.get("merged"), pull.get("merged_at"),
        pull.get("merge_commit_sha"),
    )


def cleanup_time(value: Any) -> datetime | None:
    if not isinstance(value, str):
        return None
    try:
        parsed = datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError:
        return None
    if parsed.tzinfo is None:
        return None
    return parsed.astimezone(timezone.utc)


def merged_cleanup_context(
    api: GitHubApi, event: dict[str, Any], now: datetime
) -> tuple[dict[str, Any], datetime, str, str] | None:
    event_pull = event.get("pull_request")
    if event.get("action") != "closed" or not isinstance(event_pull, dict):
        return None
    number = event_pull.get("number")
    if not positive_id(number) or api.repository != CANONICAL_REPOSITORY:
        return None
    pull = api.get_pull(number)
    if merged_cleanup_snapshot(event_pull) != merged_cleanup_snapshot(pull):
        return None

    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
    head_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    owner = head_repo.get("owner") if isinstance(head_repo.get("owner"), dict) else {}
    owner_name = owner.get("login")
    source_name = head_repo.get("name")
    merged_at = cleanup_time(pull.get("merged_at"))
    closed_at = cleanup_time(pull.get("closed_at"))
    if (
        pull.get("state") != "closed"
        or pull.get("merged") is not True
        or base.get("ref") != DEFAULT_BRANCH
        or base_repo.get("id") != CANONICAL_REPOSITORY_ID
        or base_repo.get("full_name") != CANONICAL_REPOSITORY
        or not exact_sha(base.get("sha"))
        or not exact_sha(head.get("sha"))
        or not positive_id(head_repo.get("id"))
        or not isinstance(head.get("ref"), str) or not head["ref"]
        or not isinstance(owner_name, str) or not owner_name
        or not isinstance(source_name, str) or not source_name
        or head_repo.get("full_name") != f"{owner_name}/{source_name}"
        or not exact_sha(pull.get("merge_commit_sha"))
        or merged_at is None or closed_at is None
        or closed_at < merged_at
        or now.tzinfo is None
        or now.astimezone(timezone.utc) < merged_at
        or now.astimezone(timezone.utc) - merged_at > MERGED_CLEANUP_MAX_AGE
    ):
        return None

    merge_commit = api.get_commit(pull["merge_commit_sha"])
    parents = merge_commit.get("parents") if isinstance(merge_commit.get("parents"), list) else []
    if not parents or not isinstance(parents[0], dict) or parents[0].get("sha") != base["sha"]:
        return None
    if not api.is_commit_on_main(pull["merge_commit_sha"]):
        return None

    try:
        source_repo = api.get_source_repository(head_repo["id"])
    except GitHubHttpError as error:
        if error.status_code != 404:
            raise
        cleanup_context_receipt(number, "source-repository-unavailable")
        return None
    source_owner = source_repo.get("owner") if isinstance(source_repo.get("owner"), dict) else {}
    if (
        source_repo.get("id") != head_repo["id"]
        or source_repo.get("name") != source_name
        or source_repo.get("full_name") != f"{owner_name}/{source_name}"
        or source_owner.get("login") != owner_name
        or source_repo.get("archived") is not False
    ):
        return None
    try:
        source_sha = api.get_source_branch_sha(owner_name, source_name, head.get("ref"))
    except GitHubHttpError as error:
        if error.status_code != 404:
            raise
        cleanup_context_receipt(number, "source-branch-unavailable")
        return None
    if source_sha != head.get("sha") or api.list_open_pull_requests_for_head(owner_name, head.get("ref")):
        return None
    return pull, merged_at, owner_name, source_name


def cleanup_run_identity(run: dict[str, Any]) -> str:
    fields = (
        "id", "run_attempt", "event", "workflow_id", "path", "head_sha", "head_branch",
        "head_repository", "repository", "pull_requests", "created_at", "run_started_at",
    )
    return json.dumps({key: run.get(key) for key in fields}, sort_keys=True, separators=(",", ":"))


def cleanup_jobs_are_hosted(jobs: list[dict[str, Any]]) -> bool:
    if not jobs:
        return False
    seen = set()
    for job in jobs:
        if not isinstance(job, dict) or not positive_id(job.get("id")) or job["id"] in seen:
            return False
        seen.add(job["id"])
        status = job.get("status")
        if status == "completed":
            continue
        if status not in ("queued", "pending", "in_progress"):
            return False
        labels = job.get("labels")
        if (
            not isinstance(labels, list)
            or len(labels) != 1
            or not all(isinstance(label, str) for label in labels)
            or not set(labels).issubset(GITHUB_HOSTED_RUNNER_LABELS)
        ):
            return False
        runner_name = job.get("runner_name")
        assigned = isinstance(runner_name, str) and bool(runner_name)
        if runner_name is not None and not isinstance(runner_name, str):
            return False
        if assigned:
            if job.get("runner_group_name") != "GitHub Actions" or job.get("runner_group_id") != 0:
                return False
        elif job.get("runner_group_name") not in (None, "") or job.get("runner_group_id") not in (None, 0):
            return False
    return True


def tested_revision_from_jobs(jobs: list[dict[str, Any]]) -> str | None:
    revisions = []
    for job in jobs:
        steps = job.get("steps") if isinstance(job, dict) else None
        if steps is None:
            continue
        if not isinstance(steps, list):
            return None
        for step in steps:
            if not isinstance(step, dict):
                return None
            name = step.get("name")
            if isinstance(name, str) and name.startswith(CANDIDATE_REVISION_STEP_PREFIX):
                revision = name.removeprefix(CANDIDATE_REVISION_STEP_PREFIX)
                if (
                    not exact_sha(revision)
                    or step.get("status") != "completed"
                    or step.get("conclusion") != "success"
                ):
                    return None
                revisions.append(revision)
    unique = set(revisions)
    return next(iter(unique)) if len(unique) == 1 else None


def verified_cleanup_test_merge(
    api: GitHubApi, sha: str, base_sha: str, head_sha: str
) -> bool:
    if not exact_sha(sha):
        return False
    commit = api.get_commit(sha)
    parents = commit.get("parents") if isinstance(commit.get("parents"), list) else []
    parent_shas = [parent.get("sha") for parent in parents if isinstance(parent, dict)]
    verification = (commit.get("commit") or {}).get("verification")
    if (
        commit.get("sha") != sha
        or parent_shas != [base_sha, head_sha]
        or not isinstance(verification, dict)
        or verification.get("verified") is not True
        or verification.get("reason") != "valid"
    ):
        return False
    signature = api.get_commit_signature(sha)
    signer = signature.get("signer") if isinstance(signature.get("signer"), dict) else {}
    if (
        signature.get("isValid") is not True
        or signature.get("state") != "VALID"
        or signer.get("login") != "web-flow"
    ):
        return False
    return all(
        api.get_blob_id(path, sha) in expected
        for path, expected in CLEANUP_SAFE_DEFINITION_BLOBS.items()
    )


def cleanup_job_accounting(
    jobs: list[dict[str, Any]], merged_at: datetime, through: datetime
) -> tuple[int, float | None]:
    queued = 0
    occupied_seconds = 0.0
    unknown_occupancy = False
    through = through.astimezone(timezone.utc)
    for job in jobs:
        status = job.get("status")
        runner = job.get("runner_name")
        assigned = isinstance(runner, str) and bool(runner)
        if status in ("queued", "pending"):
            queued += 1
            continue
        if status not in ("in_progress", "completed") or not assigned:
            continue
        started = cleanup_time(job.get("started_at"))
        completed = cleanup_time(job.get("completed_at")) if status == "completed" else through
        if started is None or completed is None:
            unknown_occupancy = True
            continue
        start = max(started, merged_at)
        end = min(completed, through)
        if end > start:
            occupied_seconds += (end - start).total_seconds()
    occupied_minutes = None if unknown_occupancy else round(occupied_seconds / 60, 1)
    return queued, occupied_minutes


def cleanup_receipt(
    decision: str, number: int, workflow: str, run_id: int, attempt: int, reason: str,
    *, queued_jobs: int | None = None, occupied_runner_minutes: float | None = None,
) -> None:
    value: dict[str, Any] = {
        "attempt": attempt,
        "decision": decision,
        "pr": number,
        "reason": reason,
        "run": run_id,
        "workflow": workflow,
    }
    if queued_jobs is not None:
        value["queued_jobs"] = queued_jobs
        value["occupied_runner_minutes_after_merge"] = occupied_runner_minutes
    print(json.dumps(value, separators=(",", ":"), sort_keys=True))


def cleanup_context_receipt(number: int, reason: str) -> None:
    value = {
        "decision": "excluded",
        "pr": number,
        "reason": reason,
        "workflow": "merged-direct",
    }
    print(json.dumps(value, separators=(",", ":"), sort_keys=True))


def merged_direct_target_reason(
    api: GitHubApi,
    pull: dict[str, Any],
    merged_at: datetime,
    workflow: str,
    workflow_id: int,
    run: dict[str, Any],
    now: datetime,
) -> tuple[str | None, str | None, list[dict[str, Any]]]:
    if run.get("status") not in ("queued", "pending", "in_progress"):
        return "terminal", None, []
    if run.get("head_sha") != pull["head"]["sha"]:
        return "superseded-head", None, []
    started = cleanup_time(run.get("run_started_at"))
    created = cleanup_time(run.get("created_at"))
    if created is None or started is None or created >= merged_at or started >= merged_at:
        return "post-merge-attempt", None, []
    if not cleanup_candidate(api, pull, workflow, workflow_id, run):
        return "run-identity", None, []
    jobs = api.list_jobs_for_attempt(run["id"], run["run_attempt"])
    if not cleanup_jobs_are_hosted(jobs):
        return "runner-provenance", None, jobs
    tested_sha = tested_revision_from_jobs(jobs)
    if tested_sha is None:
        return "tested-revision", None, jobs
    if not verified_cleanup_test_merge(api, tested_sha, pull["base"]["sha"], pull["head"]["sha"]):
        return "definition-provenance", None, jobs
    return None, tested_sha, jobs


def select_merged_direct_targets(
    api: GitHubApi, event: dict[str, Any], now: datetime
) -> list[MergedCleanupTarget]:
    context = merged_cleanup_context(api, event, now)
    if context is None:
        return []
    pull, merged_at, _source_owner, _source_name = context
    number = pull["number"]
    seen: set[int] = set()
    inventory: list[tuple[str, int, dict[str, Any]]] = []
    for workflow in MERGED_CLEANUP_WORKFLOWS:
        workflow_id = api.get_workflow_id(workflow)
        for status in ("queued", "pending", "in_progress"):
            for run in api.list_merged_cleanup_runs(workflow, pull["head"]["ref"], status):
                run_id = run.get("id")
                if not positive_id(run_id) or run_id in seen or run.get("status") != status:
                    raise GateError("Invalid or changing merged cleanup inventory")
                seen.add(run_id)
                if len(seen) > MERGED_CLEANUP_MAX_RUNS:
                    raise GateError("Merged cleanup inventory exceeded the bounded candidate limit")
                inventory.append((workflow, workflow_id, run))

    selected = []
    for workflow, workflow_id, run in inventory:
        reason, tested_sha, jobs = merged_direct_target_reason(
            api, pull, merged_at, workflow, workflow_id, run, now
        )
        if reason is not None or tested_sha is None:
            cleanup_receipt("excluded", number, workflow, run["id"], run.get("run_attempt", 0), reason or "unknown")
            continue
        queued_jobs, occupied = cleanup_job_accounting(jobs, merged_at, now)
        target = MergedCleanupTarget(
            workflow=workflow,
            workflow_id=workflow_id,
            run=copy.deepcopy(run),
            tested_sha=tested_sha,
            pull_snapshot=merged_cleanup_snapshot(pull),
            queued_jobs=queued_jobs,
            occupied_runner_minutes=occupied,
        )
        selected.append(target)
        cleanup_receipt(
            "proposed", number, workflow, target.run_id, target.attempt, "verified",
            queued_jobs=queued_jobs, occupied_runner_minutes=occupied,
        )
    return selected


def recheck_merged_direct_target(
    api: GitHubApi, event: dict[str, Any], target: MergedCleanupTarget, now: datetime
) -> tuple[bool, str]:
    context = merged_cleanup_context(api, event, now)
    if context is None:
        return False, "pull-or-provenance-drift"
    pull, merged_at, _source_owner, _source_name = context
    if merged_cleanup_snapshot(pull) != target.pull_snapshot:
        return False, "pull-drift"
    reason, tested_sha, _jobs = merged_direct_target_reason(
        api, pull, merged_at, target.workflow, target.workflow_id, target.run, now
    )
    if reason is not None or tested_sha != target.tested_sha:
        return False, reason or "tested-revision-drift"

    final_context = merged_cleanup_context(api, event, now)
    if final_context is None:
        return False, "pull-or-provenance-drift"
    final_pull, _final_merged_at, _source_owner, _source_name = final_context
    if merged_cleanup_snapshot(final_pull) != target.pull_snapshot:
        return False, "pull-drift"

    latest = api.get_workflow_run(target.run_id)
    if cleanup_run_identity(latest) != cleanup_run_identity(target.run):
        return False, "attempt-drift"
    if latest.get("status") not in ("queued", "pending", "in_progress"):
        return False, "attempt-terminal"
    return True, "verified"


def merged_cleanup_readback(
    api: GitHubApi, event: dict[str, Any], target: MergedCleanupTarget
) -> str:
    event_pull = event.get("pull_request")
    if not isinstance(event_pull, dict) or not positive_id(event_pull.get("number")):
        return "pull-unavailable"
    pull = api.get_pull(event_pull["number"])
    latest = api.get_workflow_run(target.run_id)
    if merged_cleanup_snapshot(pull) != target.pull_snapshot:
        return "pull-drift"
    if cleanup_run_identity(latest) != cleanup_run_identity(target.run):
        return "attempt-drift"
    if latest.get("status") != "completed":
        return "unconfirmed"
    jobs = api.list_jobs_for_attempt(target.run_id, target.attempt)
    if (
        latest.get("status") == "completed"
        and latest.get("conclusion") == "cancelled"
        and jobs
        and all(isinstance(job, dict) and job.get("status") == "completed" for job in jobs)
    ):
        return "confirmed"
    if latest.get("status") == "completed":
        return "conflict"
    return "unconfirmed"


def cancel_merged_direct_targets(
    api: GitHubApi, event: dict[str, Any], now: datetime | None = None
) -> None:
    def current_time() -> datetime:
        return now if now is not None else datetime.now(timezone.utc)

    targets = select_merged_direct_targets(api, event, current_time())
    for target in targets:
        ready, reason = recheck_merged_direct_target(api, event, target, current_time())
        if not ready:
            cleanup_receipt(
                "skipped", target.pull_snapshot[0], target.workflow, target.run_id,
                target.attempt, reason,
            )
            break

        request_error: GateError | None = None
        try:
            api.cancel_workflow_run(target.run_id)
        except GateError as error:
            request_error = error

        max_polls = MERGED_CLEANUP_READBACK_MAX_POLLS
        if isinstance(request_error, GitHubHttpError) and request_error.status_code == 409:
            max_polls = 1
        readback = "readback-unavailable"
        for poll in range(max_polls):
            try:
                readback = merged_cleanup_readback(api, event, target)
            except GateError:
                readback = "readback-unavailable"
            if readback != "unconfirmed":
                break
            if poll + 1 < max_polls:
                time.sleep(MERGED_CLEANUP_READBACK_INTERVAL_SECONDS)
        if readback == "confirmed":
            cleanup_receipt(
                "confirmed", target.pull_snapshot[0], target.workflow, target.run_id,
                target.attempt, "terminal-cancelled",
            )
            continue

        if isinstance(request_error, GitHubHttpError) and request_error.status_code == 409:
            outcome = "conflict"
        elif request_error is not None or readback in (
            "attempt-drift", "pull-drift", "readback-unavailable", "pull-unavailable"
        ):
            outcome = "unknown"
        elif readback == "conflict":
            outcome = "conflict"
        else:
            outcome = "requested"
        cleanup_receipt(
            outcome, target.pull_snapshot[0], target.workflow, target.run_id,
            target.attempt, readback,
        )
        break


def find_pull_numbers(api: GateApi, run: dict[str, Any]) -> list[int]:
    associations = run.get("pull_requests")
    candidates = associations if isinstance(associations, list) else []
    if not candidates:
        head_sha = run.get("head_sha")
        if not exact_sha(head_sha):
            return []
        candidates = pulls_for_run_head(api, head_sha, run)
    if len(candidates) != 1 or not isinstance(candidates[0], dict):
        return []
    association = candidates[0]
    number = association.get("number")
    if not isinstance(number, int):
        return []
    pull = api.get_pull(number)
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    source_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    run_repo = run.get("head_repository") if isinstance(run.get("head_repository"), dict) else {}
    if (
        pull.get("state") != "open"
        or pull.get("base", {}).get("ref") != DEFAULT_BRANCH
        or run.get("event") != "pull_request"
        or run.get("head_sha") != head.get("sha")
        or run.get("head_branch") != head.get("ref")
        or run_repo.get("id") != source_repo.get("id")
        or not pull_association_matches(association, pull)
    ):
        return []
    return [number]


def event_workflow_run(event: dict[str, Any]) -> dict[str, Any] | None:
    value = event.get("workflow_run")
    return value if isinstance(value, dict) else None


def review_signal_pull_number(value: Any) -> int | None:
    if type(value) is int and value > 0:
        return value
    if isinstance(value, str) and re.fullmatch(r"[1-9][0-9]*", value):
        return int(value)
    return None


def review_signal_pull_locator(
    run: dict[str, Any], pull_number: int | None, source_head_sha: Any = None
) -> tuple[int, dict[str, Any] | None, str]:
    locator = review_signal_pull_number(pull_number)
    if source_head_sha in ("", None):
        source_head_sha = None
    elif not exact_sha(source_head_sha):
        raise GateError("review signal source head is invalid; manually reconcile the PR")
    associations = run.get("pull_requests", [])
    if not isinstance(associations, list):
        raise GateError("review signal PR associations are malformed; manually reconcile the PR")
    association = None
    if associations:
        if len(associations) != 1 or not isinstance(associations[0], dict):
            raise GateError("review signal has ambiguous or conflicting PR associations; manually reconcile the PR")
        association = associations[0]
        associated_number = association.get("number")
        if type(associated_number) is not int or associated_number <= 0:
            raise GateError("review signal has ambiguous or conflicting PR associations; manually reconcile the PR")
        if locator is not None and associated_number != locator:
            raise GateError("review signal has ambiguous or conflicting PR associations; manually reconcile the PR")
        locator = associated_number
        associated_head = association.get("head")
        associated_head = associated_head if isinstance(associated_head, dict) else {}
        associated_sha = associated_head.get("sha")
        if associated_sha not in (None, ""):
            if not exact_sha(associated_sha):
                raise GateError("review signal association has no valid source head; manually reconcile the PR")
            if source_head_sha is not None and associated_sha != source_head_sha:
                raise GateError("review signal source head conflicts with its PR association; manually reconcile the PR")
    if locator is None:
        raise GateError(
            "review signal has no safe PR locator; manually reconcile with "
            "`gh workflow run full-ci-gate.yml --ref main -f pull_number=<PR>`"
        )
    if source_head_sha is None:
        raise GateError(
            "review signal has no event-time source-head SHA; manually reconcile the PR"
        )
    return locator, association, source_head_sha


def trusted_review_signal_run(api: GateApi, run: dict[str, Any]) -> bool:
    repository = repository_name(api)
    if (
        repository is None
        or workflow_path(run.get("path"), repository)
        != f".github/workflows/{REVIEW_SIGNAL_WORKFLOW}"
        or run.get("event") != "pull_request_review"
        or run.get("status") != "completed"
        or run.get("conclusion") not in REVIEW_SIGNAL_CONCLUSIONS
    ):
        return False
    run_repository = run.get("repository")
    expected_workflow_id = api.get_workflow_id(REVIEW_SIGNAL_WORKFLOW)
    return (
        isinstance(run_repository, dict)
        and run_repository.get("full_name") == repository
        and type(expected_workflow_id) is int
        and expected_workflow_id > 0
        and run.get("workflow_id") == expected_workflow_id
    )


def resolve_review_signal_target(
    api: GateApi, run: dict[str, Any], pull_number: int | None, source_head_sha: Any = None
) -> str:
    if not trusted_review_signal_run(api, run):
        return ""
    pull_number, association, signal_head_sha = review_signal_pull_locator(
        run, pull_number, source_head_sha
    )
    pull = api.get_pull(pull_number)
    if association is not None and not pull_association_matches(association, pull):
        raise GateError("review signal has ambiguous or conflicting PR associations; manually reconcile the PR")
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
    head = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    head_repo = head.get("repo") if isinstance(head.get("repo"), dict) else {}
    sha = head.get("sha")
    if (
        pull.get("state") != "open"
        or base.get("ref") != DEFAULT_BRANCH
        or base_repo.get("full_name") != repository_name(api)
        or type(head_repo.get("id")) is not int
        or head_repo["id"] <= 0
        or not exact_sha(sha)
    ):
        return ""
    if sha != signal_head_sha:
        return ""
    return sha


def resolve_status_target(
    api: GateApi,
    event_name: str,
    event: dict[str, Any],
    review_pull_number: int | None = None,
    review_head_sha: str | None = None,
) -> str:
    if event_name == "pull_request_target":
        number = event.get("pull_request", {}).get("number")
        if not isinstance(number, int):
            return ""
        pull = api.get_pull(number)
        sha = pull.get("head", {}).get("sha")
        return sha if exact_sha(sha) else ""
    if event_name == "merge_group":
        sha = event.get("merge_group", {}).get("head_sha")
        return sha if exact_sha(sha) else ""
    if event_name == "workflow_run":
        run = event_workflow_run(event)
        if run is None:
            return ""
        path = workflow_path(run.get("path"), repository_name(api))
        if path == f".github/workflows/{REVIEW_SIGNAL_WORKFLOW}":
            return resolve_review_signal_target(api, run, review_pull_number, review_head_sha)
        sha = run.get("head_sha")
        if (
            Path(path).name in ALLOWED_WORKFLOWS
            and path == f".github/workflows/{Path(path).name}"
            and run.get("event") in {"pull_request", "merge_group"}
            and exact_sha(sha)
        ):
            return sha
        return ""
    if event_name == "workflow_dispatch":
        number, group_sha = parse_dispatch_inputs(event)
        if group_sha is not None:
            return group_sha if exact_sha(group_sha) else ""
        pull = api.get_pull(number)
        sha = pull.get("head", {}).get("sha")
        return sha if exact_sha(sha) else ""
    return ""


def parse_dispatch_inputs(event: dict[str, Any]) -> tuple[int | None, str | None]:
    inputs = event.get("inputs")
    if not isinstance(inputs, dict):
        return None, None
    raw_number = inputs.get("pull_number")
    raw_group = inputs.get("merge_group_sha")
    number: int | None = None
    if raw_number not in {None, ""}:
        try:
            number = int(raw_number)
        except (TypeError, ValueError) as error:
            raise GateError("pull_number must be a positive integer") from error
        if number <= 0:
            raise GateError("pull_number must be a positive integer")
    group = str(raw_group) if raw_group else None
    if number is not None and group is not None:
        raise GateError("provide either pull_number or merge_group_sha, not both")
    if number is None and group is None:
        raise GateError("provide either pull_number or merge_group_sha for manual reconciliation")
    return number, group


def write_summary(decision: Decision, heading: str = "Full CI Gate") -> None:
    summary_path = os.environ.get("GITHUB_STEP_SUMMARY")
    if not summary_path:
        return
    with Path(summary_path).open("a", encoding="utf-8") as summary:
        summary.write(f"## {heading}\n\n")
        summary.write(f"State: **{decision.state}**\n\n{decision.description}\n")
        if decision.target_url:
            summary.write(f"\n[Open the relevant PR or workflow run]({decision.target_url})\n")


def github_time(value: Any) -> datetime | None:
    if not isinstance(value, str) or not re.fullmatch(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ", value):
        return None
    try:
        return datetime.fromisoformat(value[:-1] + "+00:00")
    except ValueError:
        return None


def current_request(api: GitHubApi, event_pull: dict[str, Any], tested_sha: str) -> bool:
    pull = api.get_pull(event_pull["number"])
    return (
        pull.get("state") == "open"
        and positive_id(pull["head"]["repo"]["id"])
        and positive_id(pull["base"]["repo"]["id"])
        and exact_sha(pull["head"]["sha"])
        and exact_sha(pull["base"]["sha"])
        and pull_association_matches(event_pull, pull)
        and pull["base"]["ref"] == DEFAULT_BRANCH
        and pull["base"]["repo"].get("full_name") == api.repository
        and pull["head"]["sha"] == event_pull["head"]["sha"]
        and pull.get("merge_commit_sha") == tested_sha
        and any(label.get("name") == FULL_CI_LABEL for label in pull["labels"])
    )


def current_request_without_optional_budget(
    api: GateApi, event_pull: dict[str, Any], tested_sha: str
) -> bool:
    if not hasattr(api, "request_budget"):
        return current_request(api, event_pull, tested_sha)
    previous_budget = api.request_budget
    api.request_budget = None
    try:
        return current_request(api, event_pull, tested_sha)
    finally:
        api.request_budget = previous_budget


def quick_admission(api: GitHubApi, pull: dict[str, Any], tested_sha: str) -> Decision:
    stale = Decision("pending", "Candidate or label changed. Confirm the current revision and its quick checks.")
    if not exact_sha(tested_sha) or not current_request(api, pull, tested_sha):
        return stale
    merge = api.request("GET", api.repository_path(f"/git/commits/{tested_sha}"))
    # The first parent may be newer than the PR's base snapshot.
    parents = [parent["sha"] for parent in merge["parents"]]
    if len(parents) != 2 or parents[1] != pull["head"]["sha"]:
        return stale

    for check in checks_for_pull():
        decision = evaluate_job(api, check, tested_sha, "pull_request", pull)
        if decision.state != "success":
            return decision
    if not current_request(api, pull, tested_sha):
        return stale
    return Decision("success", "All six quick checks passed for this merge.")


def report_admission(api: GitHubApi, event: dict[str, Any]) -> None:
    pull = event.get("pull_request") if isinstance(event.get("pull_request"), dict) else {}
    tested_sha = os.environ.get("GITHUB_SHA", "")
    try:
        decision = quick_admission(api, pull, tested_sha)
    except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError):
        decision = Decision("pending", "Quick-check evidence is unavailable or ambiguous. Inspect the run history.")
    admitted = decision.state == "success"
    locators: dict[str, dict[str, Any] | None] = {"backend": None, "frontend": None}
    has_query_budget = hasattr(api, "request_budget")
    previous_query_budget = getattr(api, "request_budget", None)
    admission_run_id = parse_positive_id(os.environ.get("GITHUB_RUN_ID"))
    admission_attempt = parse_positive_id(os.environ.get("GITHUB_RUN_ATTEMPT"))
    if admitted and has_query_budget:
        api.request_budget = MAX_QUICK_REUSE_QUERIES
    try:
        if admitted:
            for kind in locators:
                try:
                    locators[kind] = bind_quick_reuse_locator(
                        quick_reuse_locator(api, pull, tested_sha, kind),
                        admission_run_id,
                        admission_attempt,
                    )
                except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError):
                    locators[kind] = None
            try:
                if not current_request_without_optional_budget(api, pull, tested_sha):
                    decision = Decision("pending", "Candidate or label changed while optional reuse evidence was being read.")
                    admitted = False
                    locators = {"backend": None, "frontend": None}
                else:
                    for kind, original in tuple(locators.items()):
                        if original is None:
                            continue
                        try:
                            current = bind_quick_reuse_locator(
                                quick_reuse_locator(api, pull, tested_sha, kind),
                                admission_run_id,
                                admission_attempt,
                            )
                        except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError):
                            current = None
                        if current != original:
                            locators[kind] = None
                    if admitted and not current_request_without_optional_budget(api, pull, tested_sha):
                        decision = Decision("pending", "Candidate or label changed while optional reuse evidence was being read.")
                        admitted = False
                        locators = {"backend": None, "frontend": None}
            except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError):
                decision = Decision("pending", "Candidate changed or could not be rechecked before admission completed.")
                admitted = False
                locators = {"backend": None, "frontend": None}
    finally:
        if has_query_budget:
            api.request_budget = previous_query_budget
    with Path(os.environ["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as output:
        print(f"admit={'true' if admitted else 'false'}", file=output)
        for kind, locator in locators.items():
            encoded = json.dumps(locator, separators=(",", ":")) if locator is not None else ""
            print(f"reuse_{kind}={encoded}", file=output)
    message = decision.description
    if not admitted:
        message += (" Full CI starts by itself once all six quick checks pass, while run-full-ci stays on the PR."
                    " If passed checks cover an older test merge, update the PR branch.")
    print(message)
    write_summary(Decision(decision.state, message, decision.target_url), "Full CI quick prerequisites")


def parse_positive_id(value: Any) -> int | None:
    if isinstance(value, str) and value.isdecimal():
        value = int(value)
    return value if positive_id(value) else None


def fresh_quick_reuse_decision(decision: dict[str, str]) -> dict[str, str]:
    return {
        **decision,
        "mode": "fresh",
        "reused": "false",
        "admission_run_id": "",
        "admission_attempt": "",
        "producer_run_id": "",
        "producer_job_id": "",
        "producer_attempt": "",
        "input_key": "",
    }


def revalidate_quick_reuse_decision(
    api: GateApi,
    kind: str,
    event: dict[str, Any],
    tested_sha: str,
    decision: dict[str, str],
) -> dict[str, str]:
    if decision.get("mode") != "reused":
        return decision
    event_pull = event.get("pull_request") if isinstance(event.get("pull_request"), dict) else {}
    has_query_budget = hasattr(api, "request_budget")
    previous_budget = getattr(api, "request_budget", None)
    try:
        if not current_request_without_optional_budget(api, event_pull, tested_sha):
            return fresh_quick_reuse_decision(decision)
        if has_query_budget:
            api.request_budget = MAX_QUICK_REUSE_QUERIES
        current = quick_reuse_locator(api, event_pull, tested_sha, kind)
        if current is None or (
            decision["producer_run_id"] != str(current.get("run_id"))
            or decision["producer_job_id"] != str(current.get("job_id"))
            or decision["producer_attempt"] != str(current.get("attempt"))
            or decision["input_key"] != current.get("input_key")
        ):
            return fresh_quick_reuse_decision(decision)
        if not current_request_without_optional_budget(api, event_pull, tested_sha):
            return fresh_quick_reuse_decision(decision)
        return decision
    except (GateError, KeyError, TypeError, ValueError, AttributeError, OSError):
        return fresh_quick_reuse_decision(decision)
    finally:
        if has_query_budget:
            api.request_budget = previous_budget


def report_quick_reuse_consumer(api: GateApi, kind: str, event: dict[str, Any]) -> None:
    tested_sha = os.environ.get("GITHUB_SHA", "")
    try:
        merge_parents = subprocess.check_output(
            ["git", "show", "-s", "--format=%P", "HEAD"],
            text=True,
            stderr=subprocess.DEVNULL,
        ).strip().split()
    except (OSError, subprocess.SubprocessError):
        merge_parents = []
    try:
        plan = json.loads(os.environ.get("QUICK_REUSE_PLAN", ""))
    except json.JSONDecodeError:
        plan = {}
    runner_key = "static_checks_runner" if kind == "backend" else "frontend_runner"
    decision = quick_reuse_consumer_decision(
        kind=kind,
        locator_json=os.environ.get("QUICK_REUSE_LOCATOR", ""),
        full_suite=os.environ.get("INPUT_FULL_SUITE") == "true",
        event_name=os.environ.get("GITHUB_EVENT_NAME", ""),
        workflow_ref=os.environ.get("GITHUB_WORKFLOW_REF", ""),
        repository=os.environ.get("GITHUB_REPOSITORY", ""),
        event=event,
        run_required=os.environ.get("RUN_REQUIRED", ""),
        full_required=os.environ.get("FULL_REQUIRED", ""),
        plan_runner=plan.get(runner_key) if isinstance(plan, dict) else "",
        runner_os=os.environ.get("RUNNER_OS", ""),
        runner_arch=os.environ.get("RUNNER_ARCH", ""),
        image_digest=os.environ.get("QUICK_REUSE_IMAGE_DIGEST", ""),
        baseline_sha=os.environ.get("QUICK_REUSE_BASELINE_SHA", ""),
        tested_sha=tested_sha,
        merge_parents=merge_parents,
        run_id=parse_positive_id(os.environ.get("GITHUB_RUN_ID")) or 0,
        run_attempt=parse_positive_id(os.environ.get("GITHUB_RUN_ATTEMPT")) or 0,
    )
    decision = revalidate_quick_reuse_decision(api, kind, event, tested_sha, decision)
    if not os.environ.get("GITHUB_OUTPUT"):
        raise GateError("GitHub output path is unavailable")
    with Path(os.environ["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as output:
        for key, value in decision.items():
            print(f"{key}={value}", file=output)
    if decision["mode"] == "fresh" and os.environ.get("INPUT_FULL_SUITE") == "true":
        print("Quick reuse miss: this full suite will execute the static leaf.")


def waiting_full_ci_run(api: GateApi, pull: dict[str, Any], tested_sha: str) -> dict[str, Any] | None:
    """Return the newest run admission refused, unless a set was active, admitted or interrupted."""
    waiting = None
    for run in matching_runs(api, FULL_CI_WORKFLOW, tested_sha, "pull_request", pull):
        if run.get("status") != "completed":
            return None
        jobs = api.list_jobs(run)
        admitted = job_by_name(jobs, FULL_CI_ADMITTED_JOB)
        if admitted and admitted.get("conclusion") != "skipped":
            if candidate_revision_state(admitted, tested_sha) != "stale":
                return None
            continue
        if waiting is not None:
            continue
        admission = job_by_name(jobs, FULL_CI_ADMISSION_JOB)
        conclusion = admission.get("conclusion") if admission else None
        if conclusion == "success":
            waiting = run
        elif conclusion != "skipped":
            return None
    return waiting


def find_waiting_run(api: GitHubApi, event_run: dict[str, Any]) -> tuple[int, int] | None:
    """Select the exact run attempt to start after a verification workflow completes."""
    checks = checks_for_pull()
    path = workflow_path(event_run.get("path"), repository_name(api))
    names = {FULL_CI_WORKFLOW, *(check.workflow for check in checks)}
    if event_run.get("event") != "pull_request" or path not in {f".github/workflows/{name}" for name in names}:
        return None
    source = event_run.get("head_repository") or {}
    owner, branch = source.get("owner", {}).get("login"), event_run.get("head_branch")
    if not owner or not branch:
        return None
    pulls = api.list_open_pulls(owner, branch)
    if len(pulls) != 1 or not any(label.get("name") == FULL_CI_LABEL for label in pulls[0]["labels"]):
        return None
    pull = pulls[0]
    if pull["head"]["sha"] != event_run.get("head_sha") or pull["head"]["repo"]["id"] != source.get("id"):
        return None
    tested_sha = api.get_pull(pull["number"]).get("merge_commit_sha")
    if not exact_sha(tested_sha) or not current_request(api, pull, tested_sha):
        return None
    waiting = waiting_full_ci_run(api, pull, tested_sha)
    if waiting is None:
        return None

    finished = []
    for check in checks:
        if evaluate_job(api, check, tested_sha, "pull_request", pull).state != "success":
            return None
        finished.append(github_time(matching_runs(api, check.workflow, tested_sha, "pull_request", pull)[0].get("updated_at")))
    started = github_time(waiting.get("run_started_at"))
    if started is None or None in finished:
        raise GateError("GitHub returned invalid workflow run times")
    # Admission already saw checks that finished before it started, so another start cannot help.
    if max(finished) < started or not current_request(api, pull, tested_sha):
        return None
    return waiting["id"], waiting["run_attempt"]


def main() -> int:
    event_path = os.environ.get("GITHUB_EVENT_PATH")
    if len(sys.argv) == 3 and sys.argv[1] == "--quick-reuse-consumer":
        if not event_path or sys.argv[2] not in QUICK_REUSE_PRODUCERS:
            raise GateError("missing GitHub event or quick reuse kind")
        repository = os.environ.get("GITHUB_REPOSITORY", "")
        token = os.environ.get("GITHUB_TOKEN")
        if "/" not in repository or not token:
            raise GateError("missing GitHub repository or token context")
        try:
            event = json.loads(Path(event_path).read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError) as error:
            raise GateError("GitHub event payload is unavailable or invalid") from error
        owner, repo = repository.split("/", 1)
        api = GitHubApi(owner, repo, token, os.environ.get("GITHUB_API_URL", "https://api.github.com"))
        report_quick_reuse_consumer(api, sys.argv[2], event)
        return 0

    repository = os.environ.get("GITHUB_REPOSITORY", "")
    token = os.environ.get("GITHUB_TOKEN")
    if not event_path or "/" not in repository or not token:
        raise GateError("missing GitHub event, repository, or token context")
    try:
        event = json.loads(Path(event_path).read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise GateError("GitHub event payload is unavailable or invalid") from error
    owner, repo = repository.split("/", 1)
    api = GitHubApi(owner, repo, token, os.environ.get("GITHUB_API_URL", "https://api.github.com"))
    event_name = os.environ.get("GITHUB_EVENT_NAME", "")
    server_url = os.environ.get("GITHUB_SERVER_URL", "https://github.com").rstrip("/")
    review_pull_number = review_signal_pull_number(
        os.environ.get("GITHUB_REVIEW_SIGNAL_PULL_NUMBER")
    )
    review_head_sha = os.environ.get("GITHUB_REVIEW_SIGNAL_HEAD_SHA")

    if sys.argv[1:] == ["--quick-admission"]:
        action = event.get("action")
        requested = action == "labeled" and event.get("label", {}).get("name") == FULL_CI_LABEL
        if event_name != "pull_request" or not (requested or action in {"synchronize", "reopened"}):
            raise GateError("Expected a run-full-ci label, push or reopen event")
        api.strict_history = True
        report_admission(api, event)
        return 0

    if sys.argv[1:] == ["--find-waiting-run"]:
        event_run = event_workflow_run(event)
        if event_name != "workflow_run" or event_run is None:
            return 0
        api.strict_history = True
        found = find_waiting_run(api, event_run)
        if found:
            with Path(os.environ["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as output:
                print(f"start_run_id={found[0]}\nstart_attempt={found[1]}", file=output)
        return 0

    if sys.argv[1:] == ["--observe-obsolete"]:
        if event_name != "pull_request_target" or os.environ.get("KANDEV_PR_CLEANUP") != "observe":
            raise GateError("PR cleanup observation is disabled")
        observe_obsolete(api, event)
        return 0

    if sys.argv[1:] == ["--cancel-merged-direct"]:
        pull_event = event.get("pull_request")
        event_base = pull_event.get("base") if isinstance(pull_event, dict) else None
        if (
            event_name != "pull_request_target"
            or event.get("action") != "closed"
            or os.environ.get("KANDEV_PR_CLEANUP") != "merged-direct"
            or not isinstance(pull_event, dict)
            or not isinstance(event_base, dict)
            or pull_event.get("merged") is not True
            or event_base.get("ref") != DEFAULT_BRANCH
        ):
            raise GateError("merged direct cleanup is disabled or the close event is ineligible")
        api.strict_history = True
        cancel_merged_direct_targets(api, event)
        return 0

    if sys.argv[1:] == ["--cancel-obsolete"]:
        pull_event = event.get("pull_request")
        number = pull_event.get("number") if isinstance(pull_event, dict) else None
        if event_name != "pull_request_target" or event.get("action") != "synchronize":
            raise GateError("obsolete-run cancellation is allowed only for pull_request_target synchronize")
        if type(number) is not int or number <= 0:
            raise GateError("synchronize event has no valid pull request number")
        pull = api.get_pull(number)
        base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
        base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
        if (
            pull.get("state") != "open"
            or base.get("ref") != DEFAULT_BRANCH
            or base_repo.get("full_name") != repository
        ):
            print("No open main pull request is eligible for obsolete-run cleanup.")
            return 0
        current_head = pull.get("head", {}).get("sha")
        if not exact_sha(current_head):
            raise GateError("synchronize event has no valid current pull request head")
        cancel_obsolete_full_ci_runs(api, pull, current_head)
        return 0

    if sys.argv[1:] == ["--resolve-target"]:
        print(resolve_status_target(api, event_name, event, review_pull_number, review_head_sha))
        return 0
    if sys.argv[1:]:
        raise GateError("unsupported command line arguments")
    expected_status_target = os.environ.get("GITHUB_STATUS_TARGET_SHA", "")
    if not exact_sha(expected_status_target):
        raise GateError("status target was not resolved before publication")

    if event_name == "pull_request_target":
        number = event.get("pull_request", {}).get("number")
        if not isinstance(number, int):
            raise GateError("pull request event has no valid pull request number")
        decision = reconcile_pull(
            api,
            number,
            expected_status_target,
            cancel_obsolete_runs=False,
        )
    elif event_name == "merge_group":
        group = event.get("merge_group", {})
        sha = group.get("head_sha") or os.environ.get("GITHUB_SHA", "")
        if sha != expected_status_target:
            print("The merge-group target changed before reconciliation; no status was changed.")
            return 0
        base_ref = group.get("base_ref")
        if base_ref != f"refs/heads/{DEFAULT_BRANCH}":
            decision = Decision("error", "Full CI Gate only reconciles merge groups targeting main.")
            if exact_sha(sha):
                api.create_status(sha, decision.state, decision.description, None)
        else:
            decision = reconcile_group(api, sha)
    elif event_name == "workflow_run":
        run = event_workflow_run(event)
        if run is None:
            raise GateError("workflow_run event has no workflow run")
        path = workflow_path(run.get("path"), repository_name(api))
        if path == f".github/workflows/{REVIEW_SIGNAL_WORKFLOW}":
            if not trusted_review_signal_run(api, run):
                print("Ignoring an untrusted or incomplete review signal run.")
                return 0
            number, _, signal_head_sha = review_signal_pull_locator(
                run, review_pull_number, review_head_sha
            )
            resolved_head = resolve_review_signal_target(api, run, number, signal_head_sha)
            if not resolved_head or resolved_head != expected_status_target:
                print("The review signal target changed before reconciliation; no status was changed.")
                return 0
            failed_signal = run.get("conclusion") != "success"
            decision = reconcile_pull(
                api,
                number,
                expected_status_target,
                cancel_obsolete_runs=False,
                forced_decision=(
                    Decision("pending", REVIEW_SIGNAL_FAILED_DESCRIPTION)
                    if failed_signal
                    else None
                ),
            )
        elif Path(path).name not in ALLOWED_WORKFLOWS or path != f".github/workflows/{Path(path).name}":
            print(f"Ignoring workflow outside the trusted verification set: {path}")
            return 0
        else:
            run_repository = run.get("repository")
            if (
                isinstance(run_repository, dict)
                and run_repository.get("full_name")
                and run_repository.get("full_name") != repository
            ):
                print("Ignoring workflow run from a different repository.")
                return 0
            if run.get("event") not in {"pull_request", "merge_group"}:
                print(f"Ignoring verification workflow event {run.get('event')!r}.")
                return 0
            if run.get("event") == "merge_group":
                if run.get("head_sha") != expected_status_target:
                    print("The merge-group target changed before reconciliation; no status was changed.")
                    return 0
                decision = reconcile_group(api, run.get("head_sha", ""))
            else:
                numbers = find_pull_numbers(api, run)
                if not numbers:
                    print("No unique open main PR is associated with this workflow run; no status was changed.")
                    return 0
                number = numbers[0]
                decision = reconcile_pull(
                    api,
                    number,
                    expected_status_target,
                    cancel_obsolete_runs=False,
                )
    elif event_name == "workflow_dispatch":
        number, group_sha = parse_dispatch_inputs(event)
        if number is not None:
            decision = reconcile_pull(
                api,
                number,
                expected_status_target,
                cancel_obsolete_runs=False,
                allow_manual_review_recovery=True,
            )
        else:
            if group_sha != expected_status_target:
                print("The merge-group target changed before reconciliation; no status was changed.")
                return 0
            decision = reconcile_group(api, group_sha or "")
    else:
        raise GateError(f"unsupported event: {event_name}")

    if decision is None:
        print("The status target changed before publication; no status was changed.")
        return 0
    if decision.target_url is None:
        decision = Decision(
            decision.state,
            decision.description,
            f"{server_url}/{repository}/actions/runs/{os.environ.get('GITHUB_RUN_ID', '')}",
        )
    write_summary(decision)
    print(f"{STATUS_CONTEXT}: {decision.state}: {decision.description}")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except GateError as error:
        print(f"Full CI Gate reconciliation failed: {error}", file=sys.stderr)
        sys.exit(1)
