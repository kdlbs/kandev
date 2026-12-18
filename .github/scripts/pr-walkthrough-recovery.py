#!/usr/bin/env python3
"""Recover one interrupted PR walkthrough generation and verify live eligibility."""

import http.client
import json
import os
from pathlib import Path
import re
import sys
import urllib.error
import urllib.parse
import urllib.request


RUN_PATH = ".github/workflows/pr-walkthrough.yml"
GENERATE_JOB_NAME = "pr-walkthrough-generate"
SETUP_STEPS = (
    "Checkout trusted workflow",
    "Fetch trusted and PR history",
    "Prepare trusted walkthrough context",
    "Install OpenCode",
)
LIVE_ELIGIBILITY_STEP = "Verify live eligibility on rerun"
RUN_STEP = "Run OpenCode walkthrough"
POST_STEPS = (
    "Stage walkthrough artifact",
    "Upload walkthrough artifact",
    "Report walkthrough generation outcome",
)
REPOSITORY_RE = re.compile(r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$")
SHA_RE = re.compile(r"^[0-9a-f]{40}$")
SAFE_TOKEN_RE = re.compile(r"^[a-z_]+$")
DEFAULT_TIMEOUT_SECONDS = 30.0


class SkipRecovery(Exception):
    """An intentional skip that must not dispatch a rerun."""


class ConfigError(Exception):
    """Invalid trusted workflow input."""


class GitHubApiError(Exception):
    """A sanitized GitHub API failure without response payloads or credentials."""

    def __init__(self, method: str, path: str, detail: str) -> None:
        safe_path = path.split("?", 1)[0]
        self.method = method
        self.path = safe_path
        self.detail = detail
        super().__init__(f"GitHub API {method} {safe_path} failed: {detail}")


class GitHubClient:
    def __init__(
        self,
        *,
        token: str,
        api_url: str = "https://api.github.com",
        timeout: float = DEFAULT_TIMEOUT_SECONDS,
    ) -> None:
        self.token = token
        self.api_url = api_url.rstrip("/")
        self.timeout = timeout

    def request(self, method: str, path: str) -> object:
        if not path.startswith("/"):
            raise ValueError("GitHub API path must start with '/'")
        headers = {
            "Accept": "application/vnd.github+json",
            "User-Agent": "kandev-pr-walkthrough-recovery",
            "X-GitHub-Api-Version": "2022-11-28",
        }
        if self.token:
            headers["Authorization"] = f"Bearer {self.token}"
        request = urllib.request.Request(
            self.api_url + path,
            headers=headers,
            method=method,
            data=b"" if method == "POST" else None,
        )
        try:
            with urllib.request.urlopen(request, timeout=self.timeout) as response:
                status = getattr(response, "status", 200)
                body = response.read()
        except urllib.error.HTTPError as error:
            raise GitHubApiError(method, path, f"HTTP {error.code}") from error
        except (
            urllib.error.URLError,
            TimeoutError,
            OSError,
            http.client.HTTPException,
        ) as error:
            raise GitHubApiError(method, path, "transport error") from error
        if not 200 <= status < 300:
            raise GitHubApiError(method, path, f"HTTP {status}")
        if not body:
            return None
        try:
            return json.loads(body.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError) as error:
            raise GitHubApiError(method, path, "invalid JSON response") from error


def write_summary(
    summary_path: str | Path | None,
    *,
    heading: str,
    lines: list[str],
) -> None:
    text = "\n".join([f"## {heading}", "", *lines]) + "\n"
    sys.stdout.write(text)
    if not summary_path:
        return
    try:
        with Path(summary_path).open("a", encoding="utf-8") as summary:
            summary.write(text)
    except OSError as error:
        print(f"could not write step summary: {error}", file=sys.stderr)


def safe_value(value: object) -> str:
    if isinstance(value, str) and SAFE_TOKEN_RE.fullmatch(value):
        return value
    return "unknown"


def safe_number(value: object) -> str:
    if type(value) is int and value >= 0:
        return str(value)
    return "unknown"


def positive_int(value: object) -> int | None:
    if type(value) is int and value > 0:
        return value
    return None


def require_repository(value: object, label: str = "repository") -> str:
    if not isinstance(value, str) or not REPOSITORY_RE.fullmatch(value):
        raise SkipRecovery(f"malformed {label}")
    return value


def validate_source_run(
    run: object,
    *,
    repository: str,
    source_run_id: int,
) -> dict[str, object]:
    if not isinstance(run, dict):
        raise SkipRecovery("malformed source run")
    if run.get("id") != source_run_id:
        raise SkipRecovery("source run identity mismatch")
    repository_value = run.get("repository")
    if (
        not isinstance(repository_value, dict)
        or not isinstance(repository_value.get("full_name"), str)
        or repository_value["full_name"].casefold() != repository.casefold()
    ):
        raise SkipRecovery("repository mismatch")
    if run.get("path") != RUN_PATH:
        raise SkipRecovery("workflow path mismatch")
    if run.get("event") != "pull_request_target":
        raise SkipRecovery("event mismatch")
    if run.get("status") != "completed":
        raise SkipRecovery("run not completed")
    conclusion = run.get("conclusion")
    if conclusion == "cancelled":
        raise SkipRecovery("cancelled run")
    if conclusion != "failure":
        raise SkipRecovery(f"run conclusion not failure: {safe_value(conclusion)}")
    if run.get("run_attempt") != 1:
        raise SkipRecovery(
            f"source run attempt is {safe_number(run.get('run_attempt'))}, not first"
        )
    if positive_int(run.get("workflow_id")) is None:
        raise SkipRecovery("malformed workflow identifier")
    head_sha = run.get("head_sha")
    if not isinstance(head_sha, str) or not SHA_RE.fullmatch(head_sha):
        raise SkipRecovery("malformed source head SHA")
    head_repository = run.get("head_repository")
    if not isinstance(head_repository, dict):
        raise SkipRecovery("missing source head repository association")
    require_repository(head_repository.get("full_name"), "source head repository")
    if positive_int(head_repository.get("id")) is None:
        raise SkipRecovery("missing source head repository identifier")
    pull_requests = run.get("pull_requests")
    if pull_requests is not None and not isinstance(pull_requests, list):
        raise SkipRecovery("malformed pull request association")
    return run


def linked_pull_request_number(
    entry: object,
    *,
    run: dict[str, object],
    repository: str,
    require_repository_details: bool,
    expected_head_ref: str | None = None,
) -> int:
    if not isinstance(entry, dict):
        raise SkipRecovery("malformed linked pull request")
    pr_number = positive_int(entry.get("number"))
    if pr_number is None:
        raise SkipRecovery("malformed linked pull request")
    linked_head = entry.get("head")
    if not isinstance(linked_head, dict):
        raise SkipRecovery("malformed linked pull request")
    if linked_head.get("sha") != run["head_sha"]:
        raise SkipRecovery("linked pull request head mismatch")
    if expected_head_ref is not None and linked_head.get("ref") != expected_head_ref:
        raise SkipRecovery("linked pull request head ref mismatch")
    linked_repo = linked_head.get("repo")
    if not isinstance(linked_repo, dict):
        raise SkipRecovery("missing linked pull request head repository")
    linked_repo_id = positive_int(linked_repo.get("id"))
    if linked_repo_id is None:
        raise SkipRecovery("missing linked pull request head repository identifier")
    head_repository = run["head_repository"]
    assert isinstance(head_repository, dict)
    if linked_repo_id != head_repository.get("id"):
        raise SkipRecovery("linked pull request head repository mismatch")
    linked_repo_name = linked_repo.get("full_name")
    if linked_repo_name is None:
        if require_repository_details:
            raise SkipRecovery("missing linked pull request head repository")
    elif (
        not isinstance(linked_repo_name, str)
        or not isinstance(head_repository.get("full_name"), str)
        or linked_repo_name.casefold() != head_repository["full_name"].casefold()
    ):
        raise SkipRecovery("linked pull request head repository mismatch")
    if require_repository_details:
        base = entry.get("base")
        if not isinstance(base, dict) or not isinstance(base.get("repo"), dict):
            raise SkipRecovery("malformed linked pull request base repository")
        base_name = base["repo"].get("full_name")
        if not isinstance(base_name, str):
            raise SkipRecovery("malformed linked pull request base repository")
        if base_name.casefold() != repository.casefold():
            raise SkipRecovery("linked pull request base repository mismatch")
    return pr_number


def resolve_source_pull_request_number(
    client: GitHubClient,
    *,
    repository: str,
    run: dict[str, object],
) -> int:
    pull_requests = run.get("pull_requests")
    if pull_requests is not None:
        assert isinstance(pull_requests, list)
        if len(pull_requests) > 1:
            raise SkipRecovery("ambiguous linked pull request")
        if pull_requests:
            return linked_pull_request_number(
                pull_requests[0],
                run=run,
                repository=repository,
                require_repository_details=False,
            )
    head_sha = run["head_sha"]
    assert isinstance(head_sha, str)
    response = client.request(
        "GET", f"/repos/{repository}/commits/{head_sha}/pulls"
    )
    expected_head_ref = None
    if response == []:
        head_repository = run["head_repository"]
        assert isinstance(head_repository, dict)
        fork = require_repository(head_repository.get("full_name"), "source head repository")
        if fork.casefold() != repository.casefold():
            ref = run.get("head_branch")
            if not isinstance(ref, str) or not ref or ref.strip() != ref:
                raise SkipRecovery("missing or malformed source head ref")
            expected_head_ref = ref
            owner = fork.split("/", 1)[0]
            # Use the ref only to bound discovery. The association still requires
            # the exact head SHA and repository from the source run.
            query = urllib.parse.urlencode(
                {"state": "all", "head": f"{owner}:{ref}", "per_page": 2}
            )
            response = client.request(
                "GET", f"/repos/{repository}/pulls?{query}"
            )
    if not isinstance(response, list):
        raise SkipRecovery("malformed commit pull request association")
    if not response:
        raise SkipRecovery("missing linked pull request")
    if len(response) != 1:
        raise SkipRecovery("ambiguous linked pull request")
    return linked_pull_request_number(
        response[0],
        run=run,
        repository=repository,
        require_repository_details=True,
        expected_head_ref=expected_head_ref,
    )


def validate_live_pull_request(
    pull_request: object,
    *,
    repository: str,
    pr_number: int,
    expected_head_sha: str,
    expected_head_repository: str,
    expected_head_repository_id: int | None,
    allowlist: str,
) -> dict[str, object]:
    if not isinstance(pull_request, dict):
        raise SkipRecovery("malformed pull request response")
    if pull_request.get("number") != pr_number:
        raise SkipRecovery("pull request identity mismatch")
    state = pull_request.get("state")
    if state == "closed":
        raise SkipRecovery("pull request closed")
    if state != "open":
        raise SkipRecovery("pull request not open")
    draft = pull_request.get("draft")
    if not isinstance(draft, bool):
        raise SkipRecovery("malformed pull request draft state")
    if draft:
        raise SkipRecovery("pull request is draft")
    if pull_request.get("merged") is True:
        raise SkipRecovery("pull request merged")
    head = pull_request.get("head")
    if not isinstance(head, dict):
        raise SkipRecovery("malformed pull request head")
    if head.get("sha") != expected_head_sha:
        raise SkipRecovery("pull request head changed")
    head_repo = head.get("repo")
    if not isinstance(head_repo, dict):
        raise SkipRecovery("missing pull request head repository")
    head_repo_name = require_repository(
        head_repo.get("full_name"), "pull request head repository"
    )
    head_repo_id = positive_int(head_repo.get("id"))
    if head_repo_id is None:
        raise SkipRecovery("missing pull request head repository identifier")
    if head_repo_name.casefold() != expected_head_repository.casefold():
        raise SkipRecovery("pull request head repository changed")
    if (
        expected_head_repository_id is not None
        and head_repo_id != expected_head_repository_id
    ):
        raise SkipRecovery("pull request head repository mismatch")
    base = pull_request.get("base")
    if not isinstance(base, dict) or not isinstance(base.get("repo"), dict):
        raise SkipRecovery("missing pull request base repository")
    base_repository = base["repo"].get("full_name")
    if not isinstance(base_repository, str):
        raise SkipRecovery("malformed pull request base repository")
    if base_repository.casefold() != repository.casefold():
        raise SkipRecovery("pull request base repository mismatch")
    user = pull_request.get("user")
    if not isinstance(user, dict) or not isinstance(user.get("login"), str):
        raise SkipRecovery("malformed pull request author")
    login = user["login"]
    if not login.strip():
        raise SkipRecovery("malformed pull request author")
    labels = pull_request.get("labels")
    if not isinstance(labels, list):
        raise SkipRecovery("malformed pull request labels")
    label_names: set[str] = set()
    for label in labels:
        if not isinstance(label, dict) or not isinstance(label.get("name"), str):
            raise SkipRecovery("malformed pull request labels")
        label_names.add(label["name"].casefold())

    if head_repo_name.casefold() != repository.casefold():
        allowed_logins: set[str] = set()
        if allowlist.strip():
            try:
                parsed = json.loads(allowlist)
            except json.JSONDecodeError as error:
                raise SkipRecovery("malformed contributor allowlist") from error
            if not isinstance(parsed, list) or not all(
                isinstance(entry, str) for entry in parsed
            ):
                raise SkipRecovery("malformed contributor allowlist")
            allowed_logins = {entry.casefold() for entry in parsed}
        if (
            "safe-to-review" not in label_names
            and login.casefold() not in allowed_logins
        ):
            raise SkipRecovery("fork approval missing or revoked")
    return pull_request


def fetch_attempt_jobs(
    client: GitHubClient,
    *,
    repository: str,
    run_id: int,
    attempt: int,
) -> list[dict[str, object]]:
    jobs: list[dict[str, object]] = []
    page = 1
    while True:
        query = urllib.parse.urlencode({"per_page": 100, "page": page})
        path = (
            f"/repos/{repository}/actions/runs/{run_id}/attempts/{attempt}/jobs"
            f"?{query}"
        )
        response = client.request("GET", path)
        if not isinstance(response, dict) or not isinstance(response.get("jobs"), list):
            raise SkipRecovery("malformed attempt jobs response")
        page_jobs = response["jobs"]
        total = response.get("total_count")
        if type(total) is not int or total < 0:
            raise SkipRecovery("malformed attempt jobs count")
        for job in page_jobs:
            if not isinstance(job, dict):
                raise SkipRecovery("malformed attempt jobs response")
            jobs.append(job)
        if len(jobs) >= total:
            break
        if not page_jobs:
            raise SkipRecovery("incomplete attempt jobs response")
        page += 1
        if page > 10:
            raise SkipRecovery("attempt jobs response too large")
    return jobs


def validate_generation_job(
    jobs: list[dict[str, object]],
    *,
    run_id: int,
) -> int:
    matches = [job for job in jobs if job.get("name") == GENERATE_JOB_NAME]
    if not matches:
        raise SkipRecovery("missing generation job")
    if len(matches) != 1:
        raise SkipRecovery("ambiguous generation job")
    job = matches[0]
    job_id = positive_int(job.get("id"))
    if job_id is None:
        raise SkipRecovery("malformed generation job identifier")
    if job.get("run_id") != run_id:
        raise SkipRecovery("generation job run mismatch")
    if job.get("run_attempt") != 1:
        raise SkipRecovery("generation job attempt mismatch")
    status = job.get("status")
    if status != "completed":
        raise SkipRecovery(f"generation job not completed: {safe_value(status)}")
    conclusion = job.get("conclusion")
    if conclusion == "cancelled":
        raise SkipRecovery("generation job cancelled")
    if conclusion != "failure":
        raise SkipRecovery(
            f"generation job not failed: {safe_value(conclusion)}"
        )
    steps = job.get("steps")
    if not isinstance(steps, list):
        raise SkipRecovery("generation job steps are missing")
    named: dict[str, tuple[int, dict[str, object]]] = {}
    for index, step in enumerate(steps):
        if not isinstance(step, dict) or not isinstance(step.get("name"), str):
            raise SkipRecovery("malformed generation job step")
        name = step["name"]
        if name in {*SETUP_STEPS, LIVE_ELIGIBILITY_STEP, RUN_STEP, *POST_STEPS}:
            if name in named:
                raise SkipRecovery(f"duplicate generation job step: {name}")
            named[name] = (index, step)
    expected_order = [
        SETUP_STEPS[0],
        LIVE_ELIGIBILITY_STEP,
        *SETUP_STEPS[1:],
        RUN_STEP,
        *POST_STEPS,
    ]
    missing = [name for name in expected_order if name not in named]
    if missing:
        raise SkipRecovery(f"missing generation job step: {missing[0]}")
    indices = [named[name][0] for name in expected_order]
    if indices != sorted(indices):
        raise SkipRecovery("generation job step order mismatch")
    for name in SETUP_STEPS:
        step = named[name][1]
        if step.get("status") != "completed" or step.get("conclusion") != "success":
            raise SkipRecovery(
                f"step signature mismatch: {name} concluded "
                f"{safe_value(step.get('conclusion'))}"
            )
    live_step = named[LIVE_ELIGIBILITY_STEP][1]
    if live_step.get("status") != "completed" or live_step.get("conclusion") != "skipped":
        raise SkipRecovery(
            f"step signature mismatch: {LIVE_ELIGIBILITY_STEP} concluded "
            f"{safe_value(live_step.get('conclusion'))}"
        )
    run_step = named[RUN_STEP][1]
    if run_step.get("status") != "completed" or run_step.get("conclusion") != "cancelled":
        raise SkipRecovery(
            f"step signature mismatch: {RUN_STEP} concluded "
            f"{safe_value(run_step.get('conclusion'))}"
        )
    for name in POST_STEPS:
        step = named[name][1]
        if step.get("status") != "completed" or step.get("conclusion") != "skipped":
            raise SkipRecovery(
                f"step signature mismatch: {name} concluded "
                f"{safe_value(step.get('conclusion'))}"
            )
    return job_id


def fetch_source_pull_request(
    client: GitHubClient,
    *,
    repository: str,
    run: dict[str, object],
    pr_number: int,
    allowlist: str,
) -> dict[str, object]:
    head = run["head_repository"]
    assert isinstance(head, dict)
    head_repository = head["full_name"]
    assert isinstance(head_repository, str)
    head_repository_id = positive_int(head.get("id"))
    assert head_repository_id is not None
    head_sha = run["head_sha"]
    assert isinstance(head_sha, str)
    response = client.request("GET", f"/repos/{repository}/pulls/{pr_number}")
    return validate_live_pull_request(
        response,
        repository=repository,
        pr_number=pr_number,
        expected_head_sha=head_sha,
        expected_head_repository=head_repository,
        expected_head_repository_id=head_repository_id,
        allowlist=allowlist,
    )


def candidate_jobs_show_eligible(
    client: GitHubClient,
    *,
    repository: str,
    candidate: dict[str, object],
    run_id: int,
) -> bool:
    attempt = candidate.get("run_attempt", 1)
    if type(attempt) is not int or attempt < 1:
        raise SkipRecovery("malformed newer run attempt")
    jobs = fetch_attempt_jobs(
        client,
        repository=repository,
        run_id=run_id,
        attempt=attempt,
    )
    matches = [job for job in jobs if job.get("name") == GENERATE_JOB_NAME]
    if not matches:
        return False
    job = matches[0]
    if job.get("status") == "skipped" or job.get("conclusion") == "skipped":
        return False
    return True


def skip_if_superseded(
    client: GitHubClient,
    *,
    repository: str,
    run: dict[str, object],
    pr_number: int,
    workflow_id: int,
) -> None:
    source_run_id = run["id"]
    assert isinstance(source_run_id, int)
    source_head_sha = run["head_sha"]
    assert isinstance(source_head_sha, str)
    source_created_at = run.get("created_at")
    page = 1
    while True:
        query_params: dict[str, object] = {
            "event": "pull_request_target",
            "per_page": 100,
            "page": page,
        }
        if isinstance(source_created_at, str) and source_created_at.strip():
            query_params["created"] = f">={source_created_at}"
        query = urllib.parse.urlencode(query_params)
        path = (
            f"/repos/{repository}/actions/workflows/{workflow_id}/runs?{query}"
        )
        response = client.request("GET", path)
        if not isinstance(response, dict) or not isinstance(
            response.get("workflow_runs"), list
        ):
            raise SkipRecovery("malformed workflow runs response")
        runs = response["workflow_runs"]
        total = response.get("total_count")
        if type(total) is not int or total < 0:
            raise SkipRecovery("malformed workflow runs count")
        reached_source_or_older = False
        source_head_repository = run["head_repository"]
        assert isinstance(source_head_repository, dict)
        for candidate in runs:
            if not isinstance(candidate, dict):
                raise SkipRecovery("malformed workflow run entry")
            candidate_id = positive_int(candidate.get("id"))
            if candidate_id is None:
                raise SkipRecovery("malformed workflow run identifier")
            if candidate_id <= source_run_id:
                reached_source_or_older = True
                break
            if candidate.get("head_sha") != source_head_sha:
                continue
            candidate_head_repository = candidate.get("head_repository")
            if not isinstance(candidate_head_repository, dict):
                raise SkipRecovery("malformed newer run head repository")
            candidate_repo_id = positive_int(candidate_head_repository.get("id"))
            candidate_repo_name = candidate_head_repository.get("full_name")
            source_repo_id = positive_int(source_head_repository.get("id"))
            source_repo_name = source_head_repository.get("full_name")
            if (
                candidate_repo_id is None
                or not isinstance(candidate_repo_name, str)
                or source_repo_id is None
                or not isinstance(source_repo_name, str)
                or candidate_repo_id != source_repo_id
                or candidate_repo_name.casefold() != source_repo_name.casefold()
            ):
                continue
            linked = candidate.get("pull_requests")
            if linked is not None and not isinstance(linked, list):
                raise SkipRecovery("malformed newer run pull request association")
            if linked:
                numbers: set[int] = set()
                for entry in linked:
                    if (
                        not isinstance(entry, dict)
                        or positive_int(entry.get("number")) is None
                    ):
                        raise SkipRecovery("malformed newer run pull request association")
                    numbers.add(int(entry["number"]))
                if pr_number not in numbers:
                    continue
            else:
                candidate_pr_number = resolve_source_pull_request_number(
                    client,
                    repository=repository,
                    run=candidate,
                )
                if candidate_pr_number != pr_number:
                    continue
            if candidate_jobs_show_eligible(
                client,
                repository=repository,
                candidate=candidate,
                run_id=candidate_id,
            ):
                raise SkipRecovery(f"superseded by newer run {candidate_id}")
        collected = page * 100
        if reached_source_or_older or len(runs) < 100 or collected >= total:
            break
        page += 1
        if page > 10:
            raise SkipRecovery("workflow runs response too large")


def validate_repository_input(repository: object) -> str:
    if not isinstance(repository, str) or not REPOSITORY_RE.fullmatch(repository):
        raise ConfigError("invalid repository identifier")
    return repository


def recover(
    client: GitHubClient,
    *,
    repository: str,
    source_run_id: int,
    enabled: str,
    allowlist: str,
    summary_path: str | Path | None = None,
) -> int:
    attempt_text = "unknown"
    safe_run_id: object = source_run_id if positive_int(source_run_id) is not None else "unknown"
    try:
        validate_repository_input(repository)
        if positive_int(source_run_id) is None:
            raise ConfigError("invalid source run identifier")
        if enabled != "true":
            raise SkipRecovery("automation disabled")
        run_response = client.request(
            "GET", f"/repos/{repository}/actions/runs/{source_run_id}"
        )
        if isinstance(run_response, dict):
            run_attempt = run_response.get("run_attempt")
            if type(run_attempt) is int and run_attempt >= 0:
                attempt_text = str(run_attempt)
        run = validate_source_run(
            run_response,
            repository=repository,
            source_run_id=source_run_id,
        )
        workflow_id = positive_int(run["workflow_id"])
        assert workflow_id is not None
        jobs = fetch_attempt_jobs(
            client, repository=repository, run_id=source_run_id, attempt=1
        )
        job_id = validate_generation_job(jobs, run_id=source_run_id)
        pr_number = resolve_source_pull_request_number(
            client,
            repository=repository,
            run=run,
        )
        fetch_source_pull_request(
            client,
            repository=repository,
            run=run,
            pr_number=pr_number,
            allowlist=allowlist,
        )
        skip_if_superseded(
            client,
            repository=repository,
            run=run,
            pr_number=pr_number,
            workflow_id=workflow_id,
        )

        refreshed_run_response = client.request(
            "GET", f"/repos/{repository}/actions/runs/{source_run_id}"
        )
        refreshed_run = validate_source_run(
            refreshed_run_response,
            repository=repository,
            source_run_id=source_run_id,
        )
        if refreshed_run["head_sha"] != run["head_sha"]:
            raise SkipRecovery("source run head changed during refresh")
        refreshed_head = refreshed_run["head_repository"]
        original_head = run["head_repository"]
        assert isinstance(refreshed_head, dict) and isinstance(original_head, dict)
        if (
            refreshed_head.get("id") != original_head.get("id")
            or str(refreshed_head.get("full_name")).casefold()
            != str(original_head.get("full_name")).casefold()
        ):
            raise SkipRecovery("source run head repository changed during refresh")
        refreshed_jobs = fetch_attempt_jobs(
            client, repository=repository, run_id=source_run_id, attempt=1
        )
        job_id = validate_generation_job(refreshed_jobs, run_id=source_run_id)
        refreshed_pr_number = resolve_source_pull_request_number(
            client,
            repository=repository,
            run=refreshed_run,
        )
        if refreshed_pr_number != pr_number:
            raise SkipRecovery("refreshed linked pull request mismatch")
        fetch_source_pull_request(
            client,
            repository=repository,
            run=refreshed_run,
            pr_number=refreshed_pr_number,
            allowlist=allowlist,
        )
        client.request(
            "POST", f"/repos/{repository}/actions/jobs/{job_id}/rerun"
        )
    except SkipRecovery as error:
        write_summary(
            summary_path,
            heading="PR walkthrough recovery",
            lines=[
                f"Source run: {safe_run_id}",
                f"Attempt: {attempt_text}",
                "Result: skipped",
                f"Reason: {error}",
            ],
        )
        return 0
    except ConfigError as error:
        write_summary(
            summary_path,
            heading="PR walkthrough recovery",
            lines=[
                f"Source run: {safe_run_id}",
                f"Attempt: {attempt_text}",
                "Result: failed",
                f"Reason: {error}",
            ],
        )
        return 1
    except GitHubApiError as error:
        write_summary(
            summary_path,
            heading="PR walkthrough recovery",
            lines=[
                f"Source run: {safe_run_id}",
                f"Attempt: {attempt_text}",
                "Result: failed",
                f"Reason: {error}",
            ],
        )
        return 1
    write_summary(
        summary_path,
        heading="PR walkthrough recovery",
        lines=[
            f"Source run: {safe_run_id}",
            f"Attempt: {attempt_text}",
            "Result: dispatched",
            "Reason: job rerun requested",
            f"Job: {job_id}",
        ],
    )
    return 0


def verify_live(
    client: GitHubClient,
    *,
    repository: str,
    pr_number: int,
    head_sha: str,
    head_repository: str,
    enabled: str,
    allowlist: str,
    summary_path: str | Path | None = None,
) -> int:
    try:
        validate_repository_input(repository)
        if enabled != "true":
            raise ConfigError("automation disabled")
        if positive_int(pr_number) is None:
            raise ConfigError("invalid pull request number")
        if not isinstance(head_sha, str) or not SHA_RE.fullmatch(head_sha):
            raise ConfigError("invalid head SHA")
        if not isinstance(head_repository, str) or not REPOSITORY_RE.fullmatch(
            head_repository
        ):
            raise ConfigError("invalid head repository")
        response = client.request("GET", f"/repos/{repository}/pulls/{pr_number}")
        validate_live_pull_request(
            response,
            repository=repository,
            pr_number=pr_number,
            expected_head_sha=head_sha,
            expected_head_repository=head_repository,
            expected_head_repository_id=None,
            allowlist=allowlist,
        )
    except SkipRecovery as error:
        write_summary(
            summary_path,
            heading="PR walkthrough live eligibility",
            lines=[
                f"PR: #{pr_number}",
                "Result: denied",
                f"Reason: {error}",
            ],
        )
        return 1
    except ConfigError as error:
        write_summary(
            summary_path,
            heading="PR walkthrough live eligibility",
            lines=[
                f"PR: #{pr_number}",
                "Result: failed",
                f"Reason: {error}",
            ],
        )
        return 1
    except GitHubApiError as error:
        write_summary(
            summary_path,
            heading="PR walkthrough live eligibility",
            lines=[
                f"PR: #{pr_number}",
                "Result: failed",
                f"Reason: {error}",
            ],
        )
        return 1
    write_summary(
        summary_path,
        heading="PR walkthrough live eligibility",
        lines=[
            f"PR: #{pr_number}",
            "Result: eligible",
            "Reason: live pull request is open, non-draft, authorized, and head matches",
        ],
    )
    return 0


def parse_positive_int_env(env: dict[str, str], name: str) -> int:
    value = env.get(name, "")
    if not value.isdigit() or int(value) < 1:
        raise ConfigError(f"invalid {name}")
    return int(value)


def main(argv: list[str] | None = None) -> int:
    args = sys.argv[1:] if argv is None else list(argv)
    if args not in ([], ["--verify-live"]):
        print(
            "usage: pr-walkthrough-recovery.py [--verify-live]",
            file=sys.stderr,
        )
        return 2
    env = dict(os.environ)
    summary_path = env.get("GITHUB_STEP_SUMMARY") or None
    api_url = env.get("GITHUB_API_URL") or "https://api.github.com"
    client = GitHubClient(token=env.get("GH_TOKEN", ""), api_url=api_url)
    repository = env.get("GITHUB_REPOSITORY", "")
    allowlist = env.get("CLAUDE_REVIEW_ALLOWLIST", "")
    enabled = env.get("PR_WALKTHROUGH_ENABLED", "")
    if args == ["--verify-live"]:
        try:
            pr_number = parse_positive_int_env(env, "PR_NUMBER")
        except ConfigError as error:
            write_summary(
                summary_path,
                heading="PR walkthrough live eligibility",
                lines=["PR: #unknown", "Result: failed", f"Reason: {error}"],
            )
            return 1
        return verify_live(
            client,
            repository=repository,
            pr_number=pr_number,
            head_sha=env.get("HEAD_SHA", ""),
            head_repository=env.get("HEAD_REPO", ""),
            enabled=enabled,
            allowlist=allowlist,
            summary_path=summary_path,
        )
    try:
        source_run_id = parse_positive_int_env(env, "SOURCE_RUN_ID")
    except ConfigError as error:
        write_summary(
            summary_path,
            heading="PR walkthrough recovery",
            lines=[
                "Source run: unknown",
                "Attempt: unknown",
                "Result: failed",
                f"Reason: {error}",
            ],
        )
        return 1
    return recover(
        client,
        repository=repository,
        source_run_id=source_run_id,
        enabled=enabled,
        allowlist=allowlist,
        summary_path=summary_path,
    )


if __name__ == "__main__":
    raise SystemExit(main())
