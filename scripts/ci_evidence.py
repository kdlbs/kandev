"""Read-only GitHub Actions evidence for the Kandev repository."""
import hashlib
import io
import json
import re
import subprocess
import tempfile
from urllib.parse import urlencode
from zipfile import BadZipFile, ZipFile

REPO = "kdlbs/kandev"
LIMIT = 128 * 1024 * 1024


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


def api(endpoint, binary=False):
    # Never extract or execute contributor artifacts. Keep diagnostics free of response bodies.
    try:
        with tempfile.TemporaryFile() as output:
            subprocess.run(["gh", "api", "--hostname", "github.com", f"repos/{REPO}/{endpoint}"],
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
    payload = api(endpoint + ("&" if "?" in endpoint else "?") + "per_page=100")
    if len(payload[field]) != payload["total_count"]:
        raise ValueError(f"incomplete {field} response")
    return payload[field]


def belongs_to_pr(run, pull):
    source = pull["head"]
    if run["pull_requests"]:
        return any(entry["number"] == pull["number"] for entry in run["pull_requests"])
    # GitHub can omit PR links for forks. Require unambiguous branch ownership
    # across closed and open PRs as well as the exact repository and SHA.
    if source["repo"]["full_name"] == REPO:
        return False
    owner = source["repo"]["full_name"].split("/")[0]
    query = urlencode(dict(state="all", head=owner + ":" + source["ref"], per_page=2))
    candidates = api("pulls?" + query)
    return (len(candidates) == 1 and candidates[0]["number"] == pull["number"]
            and candidates[0]["head"]["sha"] == source["sha"]
            and run["created_at"] >= pull["created_at"])


def clean_head():
    if subprocess.check_output(["git", "status", "--porcelain", "--untracked-files=all"]):
        raise ValueError("CI evidence requires a clean checkout at the PR head")
    return subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()


def collect(pr, obligations):
    if not obligations or not pr or pr < 1:
        raise ValueError("CI evidence requires declared checks and --pr NUMBER")
    head = clean_head()
    pull = api(f"pulls/{pr}")
    if (pull["number"] != pr or pull["state"] != "open" or pull["base"]["repo"]["full_name"] != REPO
            or pull["base"]["ref"] != "main" or pull["head"]["sha"] != head):
        raise ValueError("expected open Kandev PR to main at current head")
    source = pull["head"]
    results, workflows = [], {}
    for item in obligations:
        spec = item["ci"]
        filename = spec["workflow"]
        if filename not in workflows:
            runs = page(f"actions/workflows/{filename}/runs?event=pull_request&head_sha={head}", "workflow_runs")
            matching = [r for r in runs if r["event"] == "pull_request" and r["head_sha"] == head
                        and r["path"] == ".github/workflows/" + filename and r["head_branch"] == source["ref"]
                        and (r.get("head_repository") or {}).get("full_name") == source["repo"]["full_name"]
                        and belongs_to_pr(r, pull)]
            if not matching:
                raise ValueError(f"{filename}: no run attributable to this PR head. Check filters and fork approval.")
            run = max(matching, key=lambda r: r["id"])
            passed(run)
            jobs = page(f"actions/runs/{run['id']}/attempts/{run['run_attempt']}/jobs", "jobs")
            workflows[filename] = run, jobs
        run, jobs = workflows[filename]
        job = one(jobs, spec["job"])
        passed(job)
        passed(one(job["steps"], spec["step"]))
        result = dict(order=item["order"], scenario=item["scenario"], pr=pr, head=head,
                      workflow=filename, run=run["id"], attempt=run["run_attempt"], job=job["id"],
                      step=spec["step"], verdict="pass")
        if "go" in spec:
            go = spec["go"]
            artifact = one(page(f"actions/runs/{run['id']}/artifacts", "artifacts"), go["artifact"])
            if (artifact["expired"] or artifact["size_in_bytes"] > LIMIT
                    or artifact["created_at"] < run["run_started_at"]):
                raise ValueError("expired, oversized or stale CI artifact")
            blob = api(f"actions/artifacts/{artifact['id']}/zip", binary=True)
            digest = hashlib.sha256(blob).hexdigest()
            if artifact.get("digest") != "sha256:" + digest:
                raise ValueError("artifact digest mismatch")
            go_tests(blob, go)
            result.update(artifact=artifact["id"], sha256=digest, tests=go["tests"])
        results.append(result)
    latest = api(f"pulls/{pr}")
    if (clean_head() != head or latest["head"]["sha"] != head or latest["state"] != "open"
            or latest["base"]["sha"] != pull["base"]["sha"] or latest["base"]["ref"] != "main"):
        raise ValueError("PR changed while collecting CI evidence")
    return results
