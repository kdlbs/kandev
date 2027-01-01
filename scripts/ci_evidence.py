"""Read-only GitHub Actions evidence for the Kandev repository."""
import hashlib
import importlib.util
import io
import json
import re
import subprocess
import sys
import tempfile
import urllib.parse
from datetime import datetime
from pathlib import Path
from zipfile import BadZipFile, ZipFile

REPO = "kdlbs/kandev"
LIMIT = 128 * 1024 * 1024
PARENT_WORKFLOW = "full-ci.yml"
PARENT_JOB_PREFIX = {
    "backend-tests.yml": "Backend full suite",
    "frontend-tests.yml": "Frontend full suite",
    "e2e-tests.yml": "E2E full suite",
    "sso-account-lifecycle-validation.yml": "SSO full suite",
}
FULL_CI_ADMITTED_JOB = "Full CI Request Admitted"
CANDIDATE_REVISION_STEP_PREFIX = "Verify tested revision "
WORKFLOW_DEFINITION_STEP_PREFIX = "Verify workflow definition revision "

GATE_SPEC = importlib.util.spec_from_file_location(
    "ci_evidence_full_ci_gate",
    Path(__file__).resolve().parents[1] / ".github/scripts/full-ci-gate.py",
)
if GATE_SPEC is None or GATE_SPEC.loader is None:
    raise RuntimeError("could not load the trusted Full CI Gate evidence contract")
GATE = importlib.util.module_from_spec(GATE_SPEC)
sys.modules[GATE_SPEC.name] = GATE
GATE_SPEC.loader.exec_module(GATE)


class EvidenceGateApi(GATE.GitHubApi):
    """Use the existing read-only gh client for the shared gate contract."""

    def __init__(self):
        super().__init__("kdlbs", "kandev", "", "https://api.github.com")

    def request(self, method, path, params=None, body=None):
        if method != "GET" or body is not None:
            raise ValueError("CI evidence adapter only allows GitHub reads")
        endpoint = path.removeprefix(self.repository_path(""))
        if params:
            endpoint += ("&" if "?" in endpoint else "?") + urllib.parse.urlencode(params)
        return api(endpoint.lstrip("/"))


def validate(spec):
    fields = {"workflow", "job", "step", "approval"}
    if not isinstance(spec, dict) or set(spec) not in (fields, fields | {"go"}):
        raise ValueError("ci requires workflow, job, step, approval and optional go")
    if not re.fullmatch(r"[a-zA-Z0-9_-]+\.ya?ml", spec["workflow"]):
        raise ValueError("ci requires a workflow filename")
    approval = spec["approval"]
    if (not isinstance(approval, dict) or set(approval) != {"approved_by", "scope", "rationale"}
            or approval["scope"] != "delivery"):
        raise ValueError("ci requires explicit delivery approval")
    names = [spec["job"], spec["step"], approval["approved_by"], approval["rationale"]]
    if "go" in spec:
        go = spec["go"]
        if (not isinstance(go, dict) or set(go) != {"artifact", "report", "package", "tests"}
                or not isinstance(go["tests"], list) or not go["tests"]):
            raise ValueError("ci go requires artifact, report, package and exact test names")
        names.extend([go["artifact"], go["report"], go["package"], *go["tests"]])
    if not all(isinstance(s, str) and s.strip() for s in names):
        raise ValueError("ci selectors and approval must be nonempty strings")


def api(endpoint, binary=False, paginate=False):
    # Never extract or execute contributor artifacts. Keep diagnostics free of response bodies.
    try:
        with tempfile.TemporaryFile() as output:
            command = ["gh", "api", "--hostname", "github.com"]
            if paginate:
                command.extend(["--paginate", "--slurp"])
            command.append(f"repos/{REPO}/{endpoint}")
            subprocess.run(command,
                           stdout=output, stderr=subprocess.DEVNULL, timeout=60, check=True)
            if output.tell() > LIMIT:
                raise ValueError("CI evidence exceeds size limit")
            output.seek(0)
            return output.read() if binary else json.load(output)
    except (OSError, subprocess.SubprocessError) as exc:
        raise ValueError("CI evidence unavailable. Check GitHub access or request maintainer help.") from exc


def one(items, name):
    matches = [item for item in items if item["name"] == name]
    if len(matches) != 1:
        raise ValueError(f"missing or ambiguous CI evidence: {name}")
    return matches[0]


def passed(item):
    if "action_required" in (item.get("status"), item.get("conclusion")):
        raise ValueError("CI awaits maintainer approval")
    if item["status"] != "completed" or item["conclusion"] != "success":
        raise ValueError(f"CI incomplete: {item['status']} {item.get('conclusion')}")


def go_tests(blob, spec):
    expected = set(spec["tests"])
    seen = set()
    try:
        with ZipFile(io.BytesIO(blob)) as archive:
            entries = [f for f in archive.infolist() if f.filename == spec["report"]]
            if len(entries) != 1 or entries[0].file_size > LIMIT:
                raise ValueError("missing, ambiguous or oversized Go report")
            with archive.open(entries[0]) as stream:
                for line in stream:
                    row = json.loads(line)
                    if row.get("Package") != spec["package"] or row.get("Test") not in expected:
                        continue
                    if row["Action"] in ("skip", "fail"):
                        raise ValueError(f"required test {row['Test']}: {row['Action']}")
                    if row["Action"] == "pass":
                        seen.add(row["Test"])
    except (BadZipFile, RuntimeError, EOFError) as exc:
        raise ValueError("invalid CI artifact") from exc
    if seen != expected:
        raise ValueError(f"missing required tests: {sorted(expected - seen)}")


def page(endpoint, field):
    payloads = api(endpoint + ("&" if "?" in endpoint else "?") + "per_page=100", paginate=True)
    if not isinstance(payloads, list):
        raise ValueError(f"incomplete {field} response")
    items, total_count = [], None
    for payload in payloads:
        values = payload.get(field) if isinstance(payload, dict) else None
        count = payload.get("total_count") if isinstance(payload, dict) else None
        if not isinstance(values, list) or not isinstance(count, int) or count < 0:
            raise ValueError(f"invalid {field} response")
        if total_count is None:
            total_count = count
        elif count != total_count:
            raise ValueError(f"inconsistent {field} response")
        items.extend(values)
    if total_count is None or len(items) != total_count:
        raise ValueError(f"incomplete {field} response")
    return items


def paginated_array(endpoint):
    payloads = api(endpoint, paginate=True)
    if not isinstance(payloads, list) or any(not isinstance(page, list) for page in payloads):
        raise ValueError("incomplete pull request association response")
    return [item for page in payloads for item in page]


def pull_association_matches(association, pull):
    if not isinstance(association, dict):
        return False
    source = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    source_repo = source.get("repo") if isinstance(source.get("repo"), dict) else {}
    associated_head = association.get("head") or {}
    associated_base = association.get("base") or {}
    return (
        association.get("number") == pull["number"]
        and (associated_head.get("repo") or {}).get("id") == source_repo.get("id")
        and associated_head.get("ref") == source.get("ref")
        and (associated_base.get("repo") or {}).get("id") == (base.get("repo") or {}).get("id")
        and associated_base.get("sha") == base.get("sha")
        and associated_base.get("ref") == base.get("ref")
    )


def belongs_to_pr(run, pull, source_sha):
    source = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    source_repo = source.get("repo") if isinstance(source.get("repo"), dict) else {}
    if run.get("head_sha") != source_sha or (run.get("head_repository") or {}).get("id") != source_repo.get("id"):
        return False
    associations = run.get("pull_requests")
    if isinstance(associations, list) and associations:
        return len(associations) == 1 and pull_association_matches(associations[0], pull)
    candidates = paginated_array(f"commits/{source_sha}/pulls?per_page=100")
    if len(candidates) != 1:
        return False
    matches = [item for item in candidates if pull_association_matches(item, pull)]
    return len(matches) == 1


def workflow_runs(filename, pull, source, source_repo):
    source_sha = source.get("sha")
    runs = page(f"actions/workflows/{filename}/runs?event=pull_request&head_sha={source_sha}", "workflow_runs")
    return sorted(
        [
            run for run in runs
            if run.get("event") == "pull_request"
            and run.get("head_sha") == source_sha
            and run.get("path", "").split("@", 1)[0] == ".github/workflows/" + filename
            and run.get("head_branch") == source.get("ref")
            and (run.get("head_repository") or {}).get("id") == source_repo.get("id")
            and belongs_to_pr(run, pull, source_sha)
        ],
        key=lambda item: item.get("id", 0),
        reverse=True,
    )


def run_attempts(run):
    count = run.get("run_attempt")
    if not isinstance(count, int) or count < 1 or count > 20:
        raise ValueError("CI run attempt history is invalid or exceeds the supported limit")
    attempts = []
    for attempt in range(1, count + 1):
        jobs = page(f"actions/runs/{run['id']}/attempts/{attempt}/jobs", "jobs")
        attempts.append((attempt, jobs))
    return attempts


def latest_job(attempts, name):
    for attempt, jobs in reversed(attempts):
        matches = [job for job in jobs if job.get("name") == name]
        if len(matches) > 1:
            raise ValueError(f"missing or ambiguous CI evidence: {name}")
        if matches:
            return attempt, matches[0]
    raise ValueError(f"missing CI evidence: {name}")


def complete_run(run):
    if "action_required" in (run.get("status"), run.get("conclusion")):
        raise ValueError("CI awaits maintainer approval")
    if run.get("status") != "completed":
        raise ValueError(f"CI incomplete: {run.get('status')} {run.get('conclusion')}")
    if run.get("conclusion") != "success":
        raise ValueError(f"CI aggregate run did not succeed: {run.get('conclusion') or 'unknown'}")


def complete_skipped_noop_run(run):
    if run.get("status") != "completed":
        raise ValueError(f"CI incomplete: {run.get('status')} {run.get('conclusion')}")
    if run.get("conclusion") not in {"success", "skipped"}:
        raise ValueError(
            f"CI all-skipped no-op run concluded {run.get('conclusion') or 'unknown'}"
        )


def is_completed_skipped_noop(attempts, markers, admission):
    if (
        not markers
        or admission is None
        or admission.get("status") != "completed"
        or admission.get("conclusion") != "skipped"
    ):
        return False
    return bool(attempts) and all(
        bool(jobs)
        and all(
            isinstance(job, dict)
            and job.get("status") == "completed"
            and job.get("conclusion") == "skipped"
            for job in jobs
        )
        for _, jobs in attempts
    )


def candidate_revision(job):
    return revision_from_step(job, CANDIDATE_REVISION_STEP_PREFIX)


def workflow_definition_revision(job):
    return revision_from_step(job, WORKFLOW_DEFINITION_STEP_PREFIX)


def revision_from_step(job, prefix):
    steps = job.get("steps") if isinstance(job, dict) else None
    if not isinstance(steps, list):
        return None
    matches = [
        step for step in steps
        if isinstance(step, dict)
        and isinstance(step.get("name"), str)
        and step["name"].startswith(prefix)
    ]
    if len(matches) != 1:
        return None
    step = matches[0]
    sha = step["name"][len(prefix):]
    if not re.fullmatch(r"[0-9a-f]{40}", sha):
        return None
    if step.get("status") != "completed" or step.get("conclusion") != "success":
        return None
    return sha


def admitted_parent(pull, source, source_repo, tested_sha):
    runs = workflow_runs(PARENT_WORKFLOW, pull, source, source_repo)
    for run in runs:
        attempts = run_attempts(run)
        markers = []
        admission = None
        for _, jobs in attempts:
            found = [job for job in jobs if job.get("name") == FULL_CI_ADMITTED_JOB]
            if len(found) > 1:
                raise ValueError("Full CI admission marker is ambiguous")
            if found:
                markers.append(found[0])
            found_admission = [job for job in jobs if job.get("name") == "Admit Full CI Request"]
            if len(found_admission) > 1:
                raise ValueError("Full CI admission job is ambiguous")
            if found_admission:
                admission = found_admission[0]
        marker = next((job for job in reversed(markers) if job.get("conclusion") != "skipped"), None)
        if marker is None:
            if is_completed_skipped_noop(attempts, markers, admission):
                complete_skipped_noop_run(run)
                continue
            if admission is not None and admission.get("conclusion") != "success":
                raise ValueError("newest Full CI admission failed or did not complete successfully")
            explicitly_not_admitted = (
                bool(markers)
                and admission is not None
                and admission.get("status") == "completed"
                and admission.get("conclusion") == "success"
            )
            if explicitly_not_admitted:
                complete_run(run)
                continue
            raise ValueError("newest Full CI run has no explicit admission evidence")
        if marker.get("head_sha") != source.get("sha"):
            continue
        revision = candidate_revision(marker)
        if revision is None:
            raise ValueError("newest Full CI admission marker does not prove its tested revision")
        if revision != tested_sha:
            continue
        if workflow_definition_revision(marker) != tested_sha:
            raise ValueError("Full CI admission marker does not prove the current workflow definition revision")
        complete_run(run)
        if marker.get("status") != "completed" or marker.get("conclusion") != "success":
            raise ValueError("Full CI admission did not complete successfully")
        return run, attempts
    return None


def effective_attempt_jobs(attempts):
    latest = {}
    for attempt, jobs in attempts:
        grouped = {}
        for job in jobs:
            name = job.get("name") if isinstance(job, dict) else None
            if not isinstance(name, str) or not name:
                raise ValueError("Full CI returned a job without a name")
            grouped.setdefault(name, []).append(job)
        latest.update(grouped)
    return [job for rows in latest.values() for job in rows]


def verified_reuse_locator(gate_api, pull, tested_sha, parent_run, attempts, kind):
    jobs = effective_attempt_jobs(attempts)
    verdict_name = GATE.full_ci_leaf_verdict_name(kind)
    verdict = GATE.job_by_name(jobs, verdict_name)
    source = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    decision = GATE.candidate_job_decision(
        verdict,
        verdict_name,
        source.get("sha"),
        tested_sha,
        parent_run.get("html_url"),
    )
    if decision is not None:
        raise ValueError(decision.description)
    decision = GATE.verify_full_ci_leaf_evidence(
        gate_api, pull, tested_sha, parent_run, jobs, kind
    )
    if decision is not None:
        raise ValueError(decision.description)
    markers = [
        step for step in (verdict.get("steps") or [])
        if isinstance(step, dict)
        and isinstance(step.get("name"), str)
        and step["name"].startswith(f"{GATE.FULL_CI_LEAF_EVIDENCE_PREFIX}kind={kind};")
    ] if verdict is not None else []
    if not markers:
        return None
    marker = GATE.parse_full_ci_leaf_evidence(markers[0], kind)
    if marker is None or marker["mode"] != "reused":
        return None
    locator = GATE.quick_reuse_locator(gate_api, pull, tested_sha, kind)
    if locator is None or (
        marker["producer_run"] != str(locator["run_id"])
        or marker["producer_job"] != str(locator["job_id"])
        or marker["producer_attempt"] != str(locator["attempt"])
        or marker["input_key"] != locator["input_key"]
    ):
        raise ValueError(f"{kind} quick producer changed during exact-step readback")
    return locator


def selected_reused_producer(locator, filename, pull, source, source_repo, step_name):
    runs = workflow_runs(filename, pull, source, source_repo)
    matches = [item for item in runs if item.get("id") == locator["run_id"]]
    if len(matches) != 1:
        raise ValueError("reused quick producer run is missing or ambiguous")
    run = matches[0]
    complete_run(run)
    attempt, job = latest_job(run_attempts(run), GATE.QUICK_REUSE_PRODUCERS[
        "backend" if filename == "backend-tests.yml" else "frontend"
    ][1])
    tested_sha = pull.get("merge_commit_sha")
    if (
        attempt != locator["attempt"]
        or job.get("id") != locator["job_id"]
        or job.get("head_sha") != source.get("sha")
        or candidate_revision(job) != tested_sha
        or workflow_definition_revision(job) != tested_sha
    ):
        raise ValueError("reused quick producer job identity changed during readback")
    passed(job)
    passed(one(job.get("steps", []), step_name))
    return run, attempt, job


def selected_job(run, attempts, name, source_sha, tested_sha, step_name):
    attempt, job = latest_job(attempts, name)
    if job.get("head_sha") != source_sha:
        raise ValueError(f"{name} does not match the immutable PR source head")
    if candidate_revision(job) != tested_sha:
        raise ValueError(f"{name} does not prove the current PR merge revision")
    passed(job)
    passed(one(job.get("steps", []), step_name))
    return attempt, job


def timestamp(value):
    if not isinstance(value, str):
        raise ValueError("CI evidence timestamp is missing")
    try:
        return datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError as exc:
        raise ValueError("CI evidence timestamp is invalid") from exc


def artifact_for_job(artifacts, name, run, job, pull):
    candidates = [item for item in artifacts if item.get("name") == name]
    source = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    source_repo = source.get("repo") if isinstance(source.get("repo"), dict) else {}
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
    matching = []
    for item in candidates:
        workflow_run = item.get("workflow_run") if isinstance(item.get("workflow_run"), dict) else {}
        if (workflow_run.get("id") != run.get("id")
                or workflow_run.get("repository_id") != base_repo.get("id")
                or workflow_run.get("head_repository_id") != source_repo.get("id")
                or workflow_run.get("head_sha") != source.get("sha")):
            continue
        created_at = timestamp(item.get("created_at"))
        if timestamp(job.get("started_at")) <= created_at <= timestamp(job.get("completed_at")):
            matching.append(item)
    if len(matching) != 1:
        raise ValueError(f"missing, ambiguous or stale artifact for current candidate and selected job: {name}")
    return matching[0]


def clean_head():
    if subprocess.check_output(["git", "status", "--porcelain", "--untracked-files=all"]):
        raise ValueError("CI evidence requires a clean checkout at the PR head")
    return subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()


def collect(pr, obligations):
    if not obligations or not pr or pr < 1:
        raise ValueError("CI evidence requires declared checks and --pr NUMBER")
    head = clean_head()
    pull = api(f"pulls/{pr}")
    if not isinstance(pull, dict):
        raise ValueError("expected open Kandev PR to main at current head")
    base = pull.get("base") if isinstance(pull.get("base"), dict) else {}
    source = pull.get("head") if isinstance(pull.get("head"), dict) else {}
    source_repo = source.get("repo") if isinstance(source.get("repo"), dict) else {}
    base_repo = base.get("repo") if isinstance(base.get("repo"), dict) else {}
    if (pull.get("number") != pr or pull.get("state") != "open" or base_repo.get("full_name") != REPO
            or base.get("ref") != "main" or source.get("sha") != head or not isinstance(source_repo.get("id"), int)):
        raise ValueError("expected open Kandev PR to main at current head")
    tested_sha = pull.get("merge_commit_sha")
    if not isinstance(tested_sha, str) or not re.fullmatch(r"[0-9a-f]{40}", tested_sha):
        raise ValueError("current PR merge revision is unavailable")
    results, direct_workflows = [], {}
    parent = None
    gate_api = None
    if any(item["ci"]["workflow"] in PARENT_JOB_PREFIX for item in obligations):
        parent = admitted_parent(pull, source, source_repo, tested_sha)
        if parent is not None:
            gate_api = EvidenceGateApi()
    for item in obligations:
        spec = item["ci"]
        filename = spec["workflow"]
        if parent is not None and filename in PARENT_JOB_PREFIX:
            parent_run, attempts = parent
            job_name = f"{PARENT_JOB_PREFIX[filename]} / {spec['job']}"
            reuse_kind = (
                "backend" if filename == "backend-tests.yml" and spec["job"] == "Backend Static Checks"
                else "frontend" if filename == "frontend-tests.yml" and spec["job"] == "Run Frontend Lint and Build"
                else None
            )
            locator = None
            if reuse_kind is not None and "go" not in spec:
                locator = verified_reuse_locator(
                    gate_api, pull, tested_sha, parent_run, attempts, reuse_kind
                )
            if locator is not None:
                run, attempt, job = selected_reused_producer(
                    locator, filename, pull, source, source_repo, spec["step"]
                )
                current = GATE.quick_reuse_locator(gate_api, pull, tested_sha, reuse_kind)
                if current != locator:
                    raise ValueError(f"{reuse_kind} quick producer changed during exact-step readback")
                parent_fields = {
                    "parent_workflow": PARENT_WORKFLOW,
                    "parent_job": job_name,
                    "parent_run": parent_run["id"],
                    "parent_attempt": parent_run.get("run_attempt"),
                    "reuse_input_key": locator["input_key"],
                }
            else:
                run, attempts = parent_run, attempts
                attempt, job = selected_job(run, attempts, job_name, source["sha"], tested_sha, spec["step"])
                parent_fields = {"parent_workflow": PARENT_WORKFLOW, "parent_job": job_name}
        else:
            if filename not in direct_workflows:
                matching = workflow_runs(filename, pull, source, source_repo)
                if not matching:
                    raise ValueError(f"{filename}: no run attributable to this PR head. Check filters and fork approval.")
                run = matching[0]
                complete_run(run)
                direct_workflows[filename] = run, run_attempts(run)
            run, attempts = direct_workflows[filename]
            attempt, job = selected_job(run, attempts, spec["job"], source["sha"], tested_sha, spec["step"])
            parent_fields = {}
        result = dict(order=item["order"], scenario=item["scenario"], pr=pr, head=head, tested_sha=tested_sha,
                      workflow=filename, run=run["id"], attempt=attempt, job=job["id"],
                      step=spec["step"], verdict="pass", **parent_fields)
        if "go" in spec:
            go = spec["go"]
            artifact = artifact_for_job(page(f"actions/runs/{run['id']}/artifacts", "artifacts"), go["artifact"], run, job, pull)
            if artifact["expired"] or artifact["size_in_bytes"] > LIMIT:
                raise ValueError("expired, oversized or stale CI artifact")
            blob = api(f"actions/artifacts/{artifact['id']}/zip", binary=True)
            digest = hashlib.sha256(blob).hexdigest()
            if artifact.get("digest") != "sha256:" + digest:
                raise ValueError("artifact digest mismatch")
            go_tests(blob, go)
            result.update(artifact=artifact["id"], sha256=digest, tests=go["tests"])
        results.append(result)
    latest = api(f"pulls/{pr}")
    latest = latest if isinstance(latest, dict) else {}
    latest_head = latest.get("head") if isinstance(latest.get("head"), dict) else {}
    latest_base = latest.get("base") if isinstance(latest.get("base"), dict) else {}
    latest_head_repo = latest_head.get("repo") if isinstance(latest_head.get("repo"), dict) else {}
    if (clean_head() != head or latest_head.get("sha") != head or latest.get("state") != "open"
            or latest_base.get("sha") != base.get("sha") or latest_base.get("ref") != "main"
            or latest.get("merge_commit_sha") != tested_sha
            or latest_head_repo.get("id") != source_repo["id"]
            or (latest_base.get("repo") or {}).get("id") != base_repo.get("id")):
        raise ValueError("PR changed while collecting CI evidence")
    return results
