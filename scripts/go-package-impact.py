#!/usr/bin/env python3
"""Evaluate the proposed Go package impact against recorded backend evidence.

The evaluator is offline and read-only.  It verifies the supplied base and
tested merge revisions and snapshots, performs paired Go package discovery
across build variants, projects the affected package closure, and reconciles
all recorded ordinary, SQLite repository and mandatory job evidence.

Usage:
    python3 scripts/go-package-impact.py --manifest PATH --output PATH

See docs/specs/platform/system-design/go-package-impact.md for the contract.
"""

from __future__ import annotations

import argparse
from collections import defaultdict, deque
from contextlib import contextmanager
import hashlib
import importlib.util
import itertools
import json
import os
from pathlib import Path
import platform
import re
import resource
import shutil
import subprocess
import sys
import threading
import time

import yaml

REPO_ROOT = Path(__file__).resolve().parents[1]
CI_SCRIPTS = REPO_ROOT / ".github" / "scripts"

SQLITE_PACKAGE = "github.com/kandev/kandev/internal/task/repository/sqlite"
MODULE_PREFIX = "apps/backend/"
MODULE_FILES = {"go.mod", "go.sum", "go.work", "go.work.sum"}
REQUIRED_ARTIFACTS = (
    "backend-test-results-1",
    "backend-test-results-2",
    "backend-test-results-3",
    "backend-test-results-4",
    "backend-repository-1",
    "backend-repository-2",
    "backend-repository-3",
    "postgres-repository-1",
    "postgres-repository-2",
    "postgres-repository-3",
)
ARTIFACT_PRODUCERS = {
    **{f"backend-test-results-{n}": f"Backend Tests ({n}/4)" for n in range(1, 5)},
    **{f"backend-repository-{n}": f"Backend Repository ({n}/3)" for n in range(1, 4)},
    **{f"postgres-repository-{n}": f"Backend Postgres ({n})" for n in range(1, 4)},
    **{
        f"sidebar-resource-evidence-{mode}": f"Sidebar resource bounds ({mode})"
        for mode in ("memory-1", "memory-2", "memory-3", "timing")
    },
}

LIST_FIELDS = (
    "ImportPath,Dir,Incomplete,Error,DepsErrors,Imports,TestImports,XTestImports,"
    "GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles"
)

# Distinct toolchain/platform configurations exercised by the historical
# backend workflow.  The first Linux and Windows entries are required by
# ci-dependencies.affected; every configuration is listed once per tree.
CONFIGURATIONS = (
    {"id": "linux", "goos": "linux", "goarch": "amd64", "cgo": "1", "race": False, "tags": []},
    {"id": "linux-race", "goos": "linux", "goarch": "amd64", "cgo": "1", "race": True, "tags": []},
    {"id": "linux-fts5", "goos": "linux", "goarch": "amd64", "cgo": "1", "race": False, "tags": ["fts5"]},
    {"id": "linux-sqlite_fts5", "goos": "linux", "goarch": "amd64", "cgo": "1", "race": False, "tags": ["sqlite_fts5"]},
    {"id": "windows", "goos": "windows", "goarch": "amd64", "cgo": "1", "race": False, "tags": []},
    {"id": "windows-race", "goos": "windows", "goarch": "amd64", "cgo": "1", "race": True, "tags": []},
    {"id": "windows-race-fts5", "goos": "windows", "goarch": "amd64", "cgo": "1", "race": True, "tags": ["fts5"]},
)

FILE_FIELDS = (
    ("GoFiles", "source"),
    ("CgoFiles", "cgo"),
    ("TestGoFiles", "internal-test"),
    ("XTestGoFiles", "external-test"),
    ("EmbedFiles", "embed"),
    ("TestEmbedFiles", "internal-test-embed"),
    ("XTestEmbedFiles", "external-test-embed"),
)
IMPORT_FIELDS = (("Imports", "Imports"), ("TestImports", "TestImports"), ("XTestImports", "XTestImports"))
EMBED_ROLES = {"embed", "internal-test-embed", "external-test-embed"}
TEST_ROLES = {"internal-test", "external-test", "internal-test-embed", "external-test-embed"}
SHA_RE = re.compile(r"[0-9a-f]{40}")
DOCS_EXEMPT_RE = re.compile(r"docs/(plans|specs|decisions)/[^\x00-\x1f]+\.md")
DOCS_HEADER_RE = re.compile(r":(?:100644|000000) (?:100644|000000) [a-f0-9]{40} [a-f0-9]{40} [AMD]")
DIFF_HEADER_RE = re.compile(r":([0-7]{6}) ([0-7]{6}) ([0-9a-f]{40}) ([0-9a-f]{40}) ([A-Z][0-9]*)")
SIDEBAR_INPUT_RE = re.compile(
    r"^(apps/backend/internal/task/repository/sqlite/sidebar_task_query.*[.]go"
    r"|apps/backend/internal/testutil/sqlitememory/"
    r"|[.]github/workflows/backend-tests[.]yml$)"
)


def _load_ci_dependencies():
    path = CI_SCRIPTS / "ci-dependencies.py"
    spec = importlib.util.spec_from_file_location("go_package_impact_ci_dependencies", path)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


ci_dependencies = _load_ci_dependencies()


# POSIX cksum CRC table (same value as `cksum <<<"$package"` in the workflow).
_CRC_TABLE = []
for _index in range(256):
    _crc = _index << 24
    for _ in range(8):
        _crc = ((_crc << 1) ^ 0x04C11DB7) & 0xFFFFFFFF if _crc & 0x80000000 else (_crc << 1) & 0xFFFFFFFF
    _CRC_TABLE.append(_crc)


def posix_cksum(data: bytes) -> int:
    crc = 0
    for byte in data:
        crc = ((crc << 8) ^ _CRC_TABLE[((crc >> 24) ^ byte) & 0xFF]) & 0xFFFFFFFF
    length = len(data)
    while length:
        crc = ((crc << 8) ^ _CRC_TABLE[((crc >> 24) ^ (length & 0xFF)) & 0xFF]) & 0xFFFFFFFF
        length >>= 8
    return crc ^ 0xFFFFFFFF


def package_shard(package: str) -> int:
    """Return the historical newline-inclusive cksum shard number (1..4)."""
    if package in (
        "github.com/kandev/kandev/internal/backendapp",
        "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp",
        "github.com/kandev/kandev/internal/coordinator",
    ):
        return 3
    return posix_cksum((package + "\n").encode("utf-8")) % 4 + 1


def _proc_children(pid):
    """Return immediate child PIDs from procfs, or None when unavailable."""
    try:
        return [int(item) for item in Path(f"/proc/{pid}/task/{pid}/children").read_text().split()]
    except (OSError, ValueError):
        return None


def _proc_rss_bytes(pid, page_size):
    try:
        fields = Path(f"/proc/{pid}/statm").read_text().split()
        return int(fields[1]) * page_size
    except (OSError, ValueError, IndexError):
        return 0


def _all_proc_children():
    children = {}
    try:
        names = os.listdir("/proc")
    except OSError:
        return children
    for name in names:
        if not name.isdigit():
            continue
        try:
            status = Path(f"/proc/{name}/status").read_text()
            parent = next(int(line.split()[1]) for line in status.splitlines() if line.startswith("PPid:"))
        except (OSError, StopIteration, ValueError):
            continue
        children.setdefault(parent, []).append(int(name))
    return children


def process_tree_rss_bytes(root_pid=None):
    """Sum resident memory of the evaluator and every descendant process."""
    if not Path("/proc/self/statm").exists():
        return 0
    page_size = os.sysconf("SC_PAGE_SIZE")
    root = os.getpid() if root_pid is None else root_pid
    total = 0
    seen = set()
    stack = [root]
    fallback = None
    while stack:
        pid = stack.pop()
        if pid in seen:
            continue
        seen.add(pid)
        total += _proc_rss_bytes(pid, page_size)
        children = _proc_children(pid)
        if children is None:
            if fallback is None:
                fallback = _all_proc_children()
            children = fallback.get(pid, [])
        stack.extend(children)
    return total


_MONITOR_CODE = r"""
import json, os, select, sys
root = int(sys.argv[1])
self_pid = os.getpid()
page = os.sysconf("SC_PAGE_SIZE")
def children(pid):
    try:
        return [int(x) for x in open(f"/proc/{pid}/task/{pid}/children").read().split()]
    except OSError:
        return None
def rss(pid):
    try:
        return int(open(f"/proc/{pid}/statm").read().split()[1]) * page
    except (OSError, ValueError, IndexError):
        return 0
print(json.dumps({"ready": True}), flush=True)
peak = 0
samples = 0
fallback = None
while True:
    readable, _, _ = select.select([0], [], [], 0.01)
    if readable:
        break
    total = 0
    seen = set()
    stack = [root]
    while stack:
        pid = stack.pop()
        if pid in seen or pid == self_pid:
            continue
        seen.add(pid)
        total += rss(pid)
        kids = children(pid)
        if kids is None:
            if fallback is None:
                fallback = {}
                for name in os.listdir("/proc"):
                    if not name.isdigit():
                        continue
                    try:
                        status = open(f"/proc/{name}/status").read()
                        ppid = next(int(line.split()[1]) for line in status.splitlines() if line.startswith("PPid:"))
                        fallback.setdefault(ppid, []).append(int(name))
                    except (OSError, ValueError, StopIteration):
                        pass
            kids = fallback.get(pid, [])
        stack.extend(kids)
    samples += 1
    if total > peak:
        peak = total
print(json.dumps({"peak": peak, "samples": samples}), flush=True)
"""


class ProcessTreeSampler:
    """Measure combined evaluator + descendant RSS from a separate process.

    Sampling runs in a child process so it cannot contend for the evaluator's
    interpreter lock and does not distort the measured analysis CPU.
    """

    def __init__(self, interval=0.01):
        self.interval = interval
        self._proc = None

    def start(self):
        if self._proc is not None or not Path("/proc/self/statm").exists():
            return
        try:
            self._proc = subprocess.Popen(
                [sys.executable, "-c", _MONITOR_CODE, str(os.getpid())],
                stdin=subprocess.PIPE,
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                text=True,
            )
            ready = self._proc.stdout.readline()
            if not ready.strip():
                raise OSError("monitor did not start")
        except (OSError, subprocess.SubprocessError):
            if self._proc is not None:
                try:
                    self._proc.kill()
                    self._proc.wait(timeout=1)
                except (OSError, subprocess.SubprocessError):
                    pass
            self._proc = None

    def stop(self):
        if self._proc is None:
            return 0, 0
        proc = self._proc
        self._proc = None
        try:
            if proc.stdin is not None:
                proc.stdin.close()
            lines = proc.stdout.read().splitlines()
            proc.stdout.close()
            proc.wait(timeout=2)
        except (OSError, subprocess.SubprocessError):
            try:
                proc.kill()
                proc.wait(timeout=1)
            except (OSError, subprocess.SubprocessError):
                pass
            return 0, 0
        result = {}
        for line in reversed(lines):
            try:
                value = json.loads(line)
            except ValueError:
                continue
            if isinstance(value, dict) and isinstance(value.get("peak"), int):
                result = value
                break
        return max(0, int(result.get("peak", 0))), max(0, int(result.get("samples", 0)))


class Measure:
    """Collect bounded analysis resource measurements."""

    def __init__(self):
        self.start = time.perf_counter()
        self.stages = {}
        self.graph_calls = 0
        self.bytes_by_kind = defaultdict(int)
        self._seen = set()
        self.go_version = None
        self.monitor = None

    def start_monitoring(self):
        if self.monitor is None:
            self.monitor = ProcessTreeSampler()
            self.monitor.start()

    @contextmanager
    def stage(self, name):
        started = time.perf_counter()
        try:
            yield
        finally:
            self.stages[name] = self.stages.get(name, 0.0) + (time.perf_counter() - started)

    def count_file(self, path, kind):
        try:
            resolved = str(Path(path).resolve())
        except OSError:
            resolved = str(path)
        key = (kind, resolved)
        if key in self._seen:
            return
        self._seen.add(key)
        try:
            self.bytes_by_kind[kind] += Path(path).stat().st_size
        except OSError:
            pass

    def count_bytes(self, kind, amount):
        self.bytes_by_kind[kind] += max(0, int(amount))

    def finish(self, manifest):
        self_usage = resource.getrusage(resource.RUSAGE_SELF)
        child_usage = resource.getrusage(resource.RUSAGE_CHILDREN)
        cpu_self = self_usage.ru_utime + self_usage.ru_stime
        cpu_children = child_usage.ru_utime + child_usage.ru_stime
        # Linux reports ru_maxrss in KiB; it is a per-process maximum, not the
        # combined resident memory of the evaluator and concurrent children.
        self_peak = self_usage.ru_maxrss * 1024
        child_peak = child_usage.ru_maxrss * 1024
        monitor_peak, monitor_samples = 0, 0
        if self.monitor is not None:
            monitor_peak, monitor_samples = self.monitor.stop()
        if not monitor_peak:
            monitor_peak = max(self_peak, child_peak)
        toolchain = manifest.get("toolchain") if isinstance(manifest.get("toolchain"), dict) else {}
        gocache = toolchain.get("gocache") or os.environ.get("GOCACHE")
        gomodcache = toolchain.get("gomodcache") or os.environ.get("GOMODCACHE")
        input_total = sum(self.bytes_by_kind.values())
        retrieval = manifest.get("retrieval")
        return {
            "retrieval": retrieval if isinstance(retrieval, dict) else None,
            "analysis": {
                "elapsed_seconds": round(time.perf_counter() - self.start, 6),
                "stages": {key: round(value, 6) for key, value in self.stages.items()},
                "cpu_seconds": {
                    "self": round(cpu_self, 6),
                    "children": round(cpu_children, 6),
                    "total": round(cpu_self + cpu_children, 6),
                },
                "peak_memory_bytes": monitor_peak,
                "peak_memory_method": "sampled combined process-group/process-tree /proc descendant RSS sum (evaluator plus concurrent children) every 10 ms",
                "process_group_memory": {
                    "peak_rss_bytes": monitor_peak,
                    "samples": monitor_samples,
                    "interval_seconds": 0.01,
                    "method": "procfs process-tree resident pages summed for evaluator and all descendants",
                },
                "rusage_max_rss_bytes": {"self": self_peak, "largest_child": child_peak},
                "graph_calls": self.graph_calls,
                "input_bytes": {
                    "evidence": self.bytes_by_kind.get("evidence", 0),
                    "snapshot": self.bytes_by_kind.get("snapshot", 0),
                    "graph_output": self.bytes_by_kind.get("graph_output", 0),
                    "total": input_total,
                },
                "host": {
                    "platform": platform.platform(),
                    "system": platform.system(),
                    "machine": platform.machine(),
                    "cpu_count": os.cpu_count(),
                    "python": sys.version.split()[0],
                    "go_version": self.go_version,
                },
                "cache": {
                    "gocache": gocache,
                    "gocache_present": bool(gocache and Path(gocache).is_dir()),
                    "gomodcache": gomodcache,
                    "gomodcache_present": bool(gomodcache and Path(gomodcache).is_dir()),
                    "network": "disabled for discovery (GOPROXY=off, GOSUMDB=off)",
                },
            },
        }


def gap(gaps, code, message, **extra):
    entry = {"code": code, "message": message}
    entry.update(extra)
    gaps.append(entry)
    return entry


def load_json(path, *, strict=True):
    raw = Path(path).read_bytes()
    if raw.startswith(b"\xef\xbb\xbf"):
        raw = raw[3:]
    if strict:
        def no_duplicates(pairs):
            result = {}
            for key, value in pairs:
                if key in result:
                    raise ValueError(f"duplicate JSON key: {key}")
                result[key] = value
            return result
        return json.loads(raw.decode("utf-8"), object_pairs_hook=no_duplicates)
    return json.loads(raw.decode("utf-8"))


def sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def resolve_path(base_dir, value):
    path = Path(value)
    return path if path.is_absolute() else Path(base_dir) / path


def safe_relative(name):
    if not isinstance(name, str) or not name or Path(name).is_absolute():
        return False
    parts = Path(name).parts
    return bool(parts) and ".." not in parts and "\x00" not in name


def git_cmd(repo_dir, *args, timeout=90):
    env = os.environ.copy()
    for key in ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"):
        env.pop(key, None)
    env["GIT_OPTIONAL_LOCKS"] = "0"
    env["GIT_NO_LAZY_FETCH"] = "1"
    env["GIT_TERMINAL_PROMPT"] = "0"
    env["GIT_ALLOW_PROTOCOL"] = "file"
    try:
        return subprocess.run(
            ["git", "-C", str(repo_dir), *args],
            capture_output=True,
            timeout=timeout,
            env=env,
            check=False,
        )
    except (OSError, subprocess.SubprocessError) as exc:
        return subprocess.CompletedProcess(["git", *args], 127, b"", str(exc).encode())


def _strip_log_prefix(line):
    line = line.lstrip("\ufeff")
    line = re.sub(r"^\d{4}-\d{2}-\d{2}T\S+\s+", "", line)
    return line.strip()


def verify_snapshot_tree(repo_dir, commit, scopes, snapshot_root, measure):
    entries = {}
    result = git_cmd(repo_dir, "ls-tree", "-r", "-z", commit, "--", *scopes)
    if result.returncode:
        return {"errors": [f"git ls-tree failed: {result.stderr.decode(errors='replace')[:200]}"], "bytes": 0}
    for item in result.stdout.split(b"\0"):
        if not item:
            continue
        try:
            meta, raw_path = item.split(b"\t", 1)
            mode, kind, blob = meta.decode().split(" ")
            rel = raw_path.decode("utf-8", "surrogateescape")
        except ValueError:
            return {"errors": ["malformed git ls-tree record"], "bytes": 0}
        if kind == "commit":
            entries[rel] = ("160000", blob)
        elif kind == "blob":
            entries[rel] = (mode, blob)
        else:
            return {"errors": [f"unsupported git tree object {kind} for {rel}"], "bytes": 0}
    local = {}
    local_bytes = 0
    stack = [snapshot_root]
    while stack:
        directory = stack.pop()
        try:
            with os.scandir(directory) as iterator:
                for item in iterator:
                    path = Path(item.path)
                    rel = path.relative_to(snapshot_root).as_posix()
                    if item.is_symlink():
                        target = os.readlink(path)
                        data = target.encode("utf-8", "surrogateescape")
                        digest = hashlib.sha1(f"blob {len(data)}\0".encode() + data).hexdigest()
                        local[rel] = ("120000", digest)
                        local_bytes += len(data)
                    elif item.is_dir(follow_symlinks=False):
                        stack.append(path)
                    elif item.is_file(follow_symlinks=False):
                        size = item.stat(follow_symlinks=False).st_size
                        digest = hashlib.sha1(f"blob {size}\0".encode())
                        with open(path, "rb") as stream:
                            for block in iter(lambda: stream.read(1024 * 1024), b""):
                                digest.update(block)
                        mode = "100755" if os.access(path, os.X_OK) else "100644"
                        local[rel] = (mode, digest.hexdigest())
                        local_bytes += size
                    else:
                        local[rel] = ("unknown", "")
        except OSError as exc:
            return {"errors": [f"snapshot read failed: {exc}"], "bytes": local_bytes}
    errors = []
    missing = sorted(set(entries) - set(local))
    extra = sorted(set(local) - set(entries))
    if missing:
        errors.append(f"snapshot missing {len(missing)} path(s): {', '.join(missing[:5])}")
    if extra:
        errors.append(f"snapshot has {len(extra)} unexpected path(s): {', '.join(extra[:5])}")
    mismatched = []
    for rel in sorted(set(entries) & set(local)):
        if entries[rel] != local[rel]:
            mismatched.append(rel)
    if mismatched:
        errors.append(f"snapshot differs from {commit[:12]} at {', '.join(mismatched[:5])}")
    if local.get(".git") is not None:
        errors.append("snapshot contains repository metadata")
    measure.count_bytes("snapshot", local_bytes)
    return {"errors": errors, "bytes": local_bytes, "checked": len(entries)}


def _verify_checkout(manifest, context, measure, gaps):
    checkout = manifest.get("checkout")
    pr = manifest.get("pr") if isinstance(manifest.get("pr"), dict) else {}
    run = manifest.get("run") if isinstance(manifest.get("run"), dict) else {}
    revisions = manifest.get("revisions") if isinstance(manifest.get("revisions"), dict) else {}
    if not isinstance(checkout, dict):
        gap(gaps, "checkout-unverified", "manifest has no checkout log record")
        return
    log_value = checkout.get("log_path")
    if not isinstance(log_value, str):
        gap(gaps, "checkout-unverified", "checkout log path is missing")
        return
    log_path = resolve_path(context["base_dir"], log_value)
    expected_sha = checkout.get("sha256")
    if not log_path.is_file():
        gap(gaps, "checkout-unverified", "checkout log is unavailable", path=str(log_path))
        return
    measure.count_file(log_path, "evidence")
    actual_sha = sha256_file(log_path)
    if not isinstance(expected_sha, str) or actual_sha != expected_sha:
        gap(gaps, "checkout-unverified", "checkout log digest does not match the manifest", path=str(log_path))
        return
    text = log_path.read_text(encoding="utf-8", errors="replace")
    lines = [_strip_log_prefix(line) for line in text.splitlines()]
    merge = revisions.get("merge")
    pr_number = pr.get("number")
    if not isinstance(merge, str) or not isinstance(pr_number, int):
        gap(gaps, "checkout-unverified", "checkout identity lacks merge or PR number")
        return
    fetch_ok = any(f"+{merge}:refs/remotes/pull/{pr_number}/merge" in line for line in lines)
    new_ref_ok = any(
        re.search(rf"\[new ref\]\s+{re.escape(merge)}\s+->\s+pull/{pr_number}/merge\b", line)
        for line in lines
    )
    checkout_ok = any(
        "git checkout" in line and f"refs/remotes/pull/{pr_number}/merge" in line for line in lines
    )
    head_ok = any(line.startswith(f"HEAD is now at {merge[:10]}") for line in lines)
    logged_head = None
    for index, line in enumerate(lines):
        if "git log -1 --format=%H" in line:
            for later in lines[index + 1:]:
                if later:
                    logged_head = later
                    break
            break
    head_log_ok = logged_head == merge
    if not all((fetch_ok, new_ref_ok, checkout_ok, head_ok, head_log_ok)):
        failed = [
            name for name, ok in (
                ("fetch-ref", fetch_ok), ("new-ref", new_ref_ok), ("checkout", checkout_ok),
                ("head-is-now", head_ok), ("logged-head", head_log_ok),
            ) if not ok
        ]
        gap(gaps, "checkout-unverified", "checkout log does not match the tested merge", failed=failed)
        return
    job_id = checkout.get("job_id")
    jobs = manifest.get("jobs") if isinstance(manifest.get("jobs"), list) else []
    matching = [job for job in jobs if isinstance(job, dict) and job.get("id") == job_id]
    if len(matching) != 1 or matching[0].get("name") != "Detect relevant changes":
        gap(gaps, "checkout-producer", "checkout log is not associated with the changes job", job_id=job_id)
        return
    job = matching[0]
    if job.get("run_id") != run.get("id") or job.get("run_attempt") != run.get("attempt"):
        gap(gaps, "checkout-producer", "checkout producer job belongs to another attempt or run", job_id=job_id)
        return
    context["checkout_verified"] = True


def verify_manifest(manifest, base_dir, measure, gaps):
    """Verify revisions, snapshots, workflow rules, and checkout identity."""
    context = {
        "base_dir": Path(base_dir),
        "snapshots": {},
        "snapshot_verified": {"base": False, "merge": False},
        "revision_verified": False,
        "checkout_verified": False,
        "workflow_verified": False,
        "repository_rules_verified": False,
        "sqlite_verified": False,
        "workflow": None,
        "repository_script": None,
        "repository_package": None,
        "repo_dir": None,
        "trees": {},
    }
    if manifest.get("version") != 1:
        gap(gaps, "unsupported-manifest", "manifest version must be 1")
    repo_value = manifest.get("repository_dir", ".")
    if not isinstance(repo_value, str):
        gap(gaps, "revision-unverified", "repository_dir must be a path string")
        return context
    repo_dir = resolve_path(base_dir, repo_value)
    context["repo_dir"] = repo_dir
    if not repo_dir.is_dir():
        gap(gaps, "revision-unverified", "repository directory is unavailable", path=str(repo_dir))
        return context
    revisions = manifest.get("revisions")
    if not isinstance(revisions, dict):
        gap(gaps, "revision-unverified", "manifest has no revisions object")
        return context
    base = revisions.get("base")
    head = revisions.get("head")
    merge = revisions.get("merge")
    if not all(isinstance(value, str) and SHA_RE.fullmatch(value) for value in (base, head, merge)):
        gap(gaps, "revision-unverified", "base, head and merge must be complete Git object IDs")
        return context
    commits_ok = True
    for label, commit in (("base", base), ("head", head), ("merge", merge)):
        result = git_cmd(repo_dir, "cat-file", "-e", f"{commit}^{{commit}}")
        if result.returncode:
            gap(gaps, "revision-unverified", f"{label} commit is unavailable", commit=commit)
            commits_ok = False
    if not commits_ok:
        return context
    parents_result = git_cmd(repo_dir, "show", "-s", "--format=%P", merge)
    parents = parents_result.stdout.decode().strip().split() if parents_result.returncode == 0 else []
    if parents != [base, head]:
        gap(
            gaps, "revision-unverified", "tested merge does not have the ordered base and PR head parents",
            parents=parents, expected=[base, head],
        )
        return context
    trees = {}
    for label, commit in (("base", base), ("head", head), ("merge", merge)):
        result = git_cmd(repo_dir, "rev-parse", f"{commit}^{{tree}}")
        if result.returncode:
            gap(gaps, "revision-unverified", f"{label} tree is unavailable", commit=commit)
            return context
        trees[label] = result.stdout.decode().strip()
    if revisions.get("base_tree") and revisions.get("base_tree") != trees["base"]:
        gap(gaps, "revision-unverified", "manifest base tree differs from the base commit tree")
        return context
    if revisions.get("merge_tree") and revisions.get("merge_tree") != trees["merge"]:
        gap(gaps, "revision-unverified", "manifest merge tree differs from the tested merge tree")
        return context
    if not revisions.get("base_tree") or not revisions.get("merge_tree"):
        gap(gaps, "revision-unverified", "manifest must record verified base and merge tree object IDs")
        return context
    if revisions.get("head_tree") and revisions.get("head_tree") != trees["head"]:
        gap(gaps, "revision-unverified", "manifest head tree differs from the PR head commit tree")
        return context
    context["trees"] = trees
    context["revision_verified"] = True

    # Verify local snapshots against the exact commits and scopes.
    snapshots_manifest = manifest.get("snapshots")
    if not isinstance(snapshots_manifest, dict):
        gap(gaps, "snapshot-unverified", "manifest has no snapshots object")
    else:
        for label, commit in (("base", base), ("merge", merge)):
            entry = snapshots_manifest.get(label)
            if not isinstance(entry, dict):
                gap(gaps, "snapshot-unverified", f"missing {label} snapshot record")
                continue
            path_value = entry.get("path")
            scopes = entry.get("scopes")
            if not isinstance(path_value, str) or not isinstance(scopes, list) or not scopes or not all(
                isinstance(scope, str) and scope and not Path(scope).is_absolute()
                and ".." not in Path(scope).parts for scope in scopes
            ):
                gap(gaps, "snapshot-unverified", f"{label} snapshot has an invalid path or scope list")
                continue
            snapshot_root = resolve_path(base_dir, path_value)
            if not snapshot_root.is_dir():
                gap(gaps, "snapshot-unverified", f"{label} snapshot is unavailable", path=str(snapshot_root))
                continue
            verification = verify_snapshot_tree(repo_dir, commit, scopes, snapshot_root, measure)
            if verification["errors"]:
                gap(
                    gaps, "snapshot-unverified", verification["errors"][0],
                    tree=label, path=str(snapshot_root),
                )
                continue
            context["snapshots"][label] = snapshot_root
            context["snapshot_verified"][label] = True

    module_root = manifest.get("module_root", "apps/backend")
    if not isinstance(module_root, str) or not safe_relative(module_root):
        module_root = "apps/backend"
        gap(gaps, "snapshot-unverified", "module_root is invalid")
    context["module_root"] = module_root
    if context["snapshot_verified"]["merge"]:
        sqlite_rel = Path(module_root) / "internal/task/repository/sqlite"
        sqlite_dir = context["snapshots"]["merge"] / sqlite_rel
        tree_result = git_cmd(repo_dir, "rev-parse", f"{merge}:{sqlite_rel.as_posix()}")
        if sqlite_dir.is_dir() and tree_result.returncode == 0:
            context["sqlite_source"] = {
                "commit": merge,
                "path": sqlite_rel.as_posix(),
                "tree": tree_result.stdout.decode().strip(),
            }
            context["sqlite_verified"] = True
        else:
            gap(gaps, "repository-source-unverified", "SQLite repository source does not match the tested merge")

    _verify_checkout(manifest, context, measure, gaps)

    # Workflow and repository shard rules come from the verified merge tree.
    workflow_manifest = manifest.get("workflow")
    if not isinstance(workflow_manifest, dict):
        gap(gaps, "workflow-unverified", "manifest has no workflow record")
    elif not context["snapshot_verified"]["merge"]:
        gap(gaps, "workflow-unverified", "workflow cannot be read without a verified merge snapshot")
    else:
        workflow_path = workflow_manifest.get("path", ".github/workflows/backend-tests.yml")
        rule_path = workflow_manifest.get("repository_test_shard", ".github/scripts/repository-test-shard.py")
        if not safe_relative(workflow_path) or not safe_relative(rule_path):
            gap(gaps, "workflow-unverified", "workflow or repository rule path is invalid")
        else:
            wf_file = context["snapshots"]["merge"] / workflow_path
            rule_file = context["snapshots"]["merge"] / rule_path
            if not wf_file.is_file() or not rule_file.is_file():
                gap(gaps, "workflow-unverified", "historical workflow or repository shard rules are missing")
            else:
                measure.count_file(wf_file, "evidence")
                measure.count_file(rule_file, "evidence")
                wf_sha = sha256_file(wf_file)
                rule_sha = sha256_file(rule_file)
                expected_wf = workflow_manifest.get("sha256")
                expected_rule = workflow_manifest.get("repository_test_shard_sha256")
                if not isinstance(expected_wf, str) or wf_sha != expected_wf:
                    gap(gaps, "workflow-unverified", "workflow snapshot digest does not match the manifest")
                elif not isinstance(expected_rule, str) or rule_sha != expected_rule:
                    gap(gaps, "repository-rules-unverified", "repository shard rule digest does not match the manifest")
                else:
                    try:
                        workflow_data = yaml.safe_load(wf_file.read_text(encoding="utf-8"))
                        if not isinstance(workflow_data, dict) or not isinstance(workflow_data.get("jobs"), dict):
                            raise ValueError("workflow has no jobs mapping")
                    except (OSError, UnicodeDecodeError, ValueError, yaml.YAMLError) as exc:
                        gap(gaps, "workflow-unverified", f"historical workflow cannot be parsed: {exc}")
                    else:
                        context["workflow"] = workflow_data
                        context["workflow_path"] = workflow_path
                        context["workflow_sha256"] = wf_sha
                        context["workflow_verified"] = True
                        rule_text = rule_file.read_text(encoding="utf-8")
                        match = re.search(r'^PACKAGE\s*=\s*"([^"]+)"', rule_text, re.MULTILINE)
                        if not match or match.group(1) != SQLITE_PACKAGE:
                            gap(gaps, "repository-rules-unverified", "historical repository shard package identity differs")
                        else:
                            context["repository_script"] = rule_text
                            context["repository_package"] = match.group(1)
                            context["repository_script_sha256"] = rule_sha
                            context["repository_rules_verified"] = True
    return context


_GENERATED_PREFIX = "// Code generated "
_GENERATED_SUFFIX = " DO NOT EDIT."
_GENERATED_LINE_RE = re.compile(r"^\s*// Code generated .* DO NOT EDIT\.\s*$")


def _generated_comment_line(text):
    """Match one line of Go comment text against the generated marker."""
    if text.endswith("\r"):
        text = text[:-1]
    return (
        text.startswith(_GENERATED_PREFIX)
        and text[len(_GENERATED_PREFIX):].endswith(_GENERATED_SUFFIX)
    )


def _is_generated_go(stream):
    """Stream a Go preamble and return True/False/None for generated status."""
    in_block = False
    first_line = True
    for raw_line in stream:
        line = raw_line[:-1] if raw_line.endswith("\n") else raw_line
        if first_line:
            first_line = False
            if line.startswith("\ufeff"):
                line = line[1:]
        pos = 0
        if in_block:
            close = line.find("*/")
            segment = line if close < 0 else line[:close]
            if _generated_comment_line(segment):
                return True
            if close < 0:
                continue
            in_block = False
            pos = close + 2
        while pos < len(line):
            char = line[pos]
            if char in " \t\r":
                pos += 1
                continue
            if line.startswith("//", pos):
                if _generated_comment_line(line[pos:]):
                    return True
                pos = len(line)
                break
            if line.startswith("/*", pos):
                close = line.find("*/", pos + 2)
                if close < 0:
                    in_block = True
                    pos = len(line)
                    break
                pos = close + 2
                continue
            if line.startswith("package", pos):
                boundary = pos + len("package")
                if boundary == len(line) or not (
                    line[boundary].isalnum() or line[boundary] == "_"
                ):
                    return False
            # Any other token before a package clause makes the preamble
            # unparseable; retain full coverage instead of guessing.
            return None
    # EOF inside a block comment or before a package clause is truncated.
    return None


def _is_generated(path):
    """Return True/False for generated status, or None when indeterminate."""
    try:
        if path.suffix == ".go":
            with open(path, "r", encoding="utf-8", errors="strict", newline="") as stream:
                return _is_generated_go(stream)
        with open(path, "r", encoding="utf-8", errors="replace", newline="") as stream:
            for line in stream:
                if _GENERATED_LINE_RE.match(line.rstrip("\n")):
                    return True
    except (OSError, UnicodeDecodeError):
        return None
    return False


def build_diff(manifest, context, gaps):
    """Read the verified raw diff and apply the shared impact bounds."""
    diff_info = {
        "records": [],
        "policy_reasons": [],
        "candidate_module_paths": [],
        "diagnostic_module_paths": [],
        "module_paths": [],
        "valid": False,
    }
    if not context["revision_verified"]:
        diff_info["policy_reasons"].append({
            "code": "invalid-revision",
            "detail": "base/head/merge revision identity is not verified",
        })
        return diff_info
    base = manifest["revisions"]["base"]
    merge = manifest["revisions"]["merge"]
    result = git_cmd(
        context["repo_dir"], "diff", "--raw", "-z", "--no-abbrev", "--no-renames",
        "--no-ext-diff", "--no-textconv", base, merge, "--",
    )
    if result.returncode:
        gap(gaps, "diff-unverified", "git diff failed for the verified revisions")
        diff_info["policy_reasons"].append({"code": "unknown-diff", "detail": "git diff could not be read"})
        return diff_info
    raw = result.stdout
    parts = raw.split(b"\0")
    if parts and parts[-1] == b"":
        parts.pop()
    if not parts or len(parts) % 2:
        gap(gaps, "diff-unverified", "git diff produced malformed raw records")
        diff_info["policy_reasons"].append({"code": "unknown-diff", "detail": "git diff records are malformed"})
        return diff_info
    records = []
    for header_bytes, path_bytes in zip(parts[::2], parts[1::2]):
        header = header_bytes.decode("utf-8", "surrogateescape")
        path = path_bytes.decode("utf-8", "surrogateescape")
        match = DIFF_HEADER_RE.fullmatch(header)
        if not match:
            gap(gaps, "diff-unverified", "git diff produced an unrecognized raw header")
            diff_info["policy_reasons"].append({"code": "unknown-diff", "detail": "raw diff header is malformed"})
            return diff_info
        records.append({
            "path": path,
            "status": match.group(5),
            "old_mode": match.group(1),
            "new_mode": match.group(2),
            "old_sha": match.group(3),
            "new_sha": match.group(4),
            "header": header,
            "exempt_documentation": bool(DOCS_EXEMPT_RE.fullmatch(path) and DOCS_HEADER_RE.fullmatch(header)),
            "policy_codes": [],
            "module_path": None,
        })
    diff_info["records"] = records
    diff_info["valid"] = True
    reasons = diff_info["policy_reasons"]
    pr = manifest.get("pr") if isinstance(manifest.get("pr"), dict) else {}
    run = manifest.get("run") if isinstance(manifest.get("run"), dict) else {}
    event = pr.get("event", run.get("event", "pull_request"))
    if manifest.get("override"):
        reasons.append({"code": "operator-override", "detail": "explicit full override is active"})
    if event != "pull_request":
        reasons.append({"code": "integration-event", "detail": f"event {event!r} always retains full coverage"})

    non_exempt = [record for record in records if not record["exempt_documentation"]]
    if not non_exempt:
        reasons.append({"code": "no-application-change", "detail": "no non-exempt changed path was found"})
    if len(non_exempt) > 32:
        reasons.append({
            "code": "change-limit",
            "detail": f"{len(non_exempt)} changed application paths exceed the 32-path bound",
        })
    snapshots = context["snapshots"]
    module_root = context.get("module_root", "apps/backend")
    for record in non_exempt:
        path = record["path"]
        codes = record["policy_codes"]
        strict_regular = (
            record["status"] == "M"
            and record["old_mode"] == "100644" and record["new_mode"] == "100644"
        )
        diagnostic_regular = (
            strict_regular
            or (record["status"] == "A" and record["old_mode"] == "000000" and record["new_mode"] == "100644")
            or (record["status"] == "D" and record["old_mode"] == "100644" and record["new_mode"] == "000000")
        )
        if not strict_regular:
            codes.append("structural-change")
            reasons.append({
                "code": "structural-change",
                "detail": f"{path}: unsupported file mode or status {record['status']} "
                          f"{record['old_mode']}->{record['new_mode']}",
                "path": path,
            })
        if path.startswith(MODULE_PREFIX):
            rel = path[len(MODULE_PREFIX):]
            record["module_path"] = rel
            diff_info["module_paths"].append(rel)
            module_definition = rel in MODULE_FILES or rel.startswith("vendor/")
            if module_definition:
                codes.append("module-change")
                reasons.append({
                    "code": "module-change",
                    "detail": f"{path} changes the backend Go module definition",
                    "path": path,
                })
            else:
                generated_in = []
                indeterminate_in = []
                for side in ("base", "merge"):
                    absent_by_status = (
                        (record["status"] == "A" and side == "base")
                        or (record["status"] == "D" and side == "merge")
                    )
                    if absent_by_status:
                        continue
                    snapshot_root = snapshots.get(side)
                    candidate_file = snapshot_root / module_root / rel if snapshot_root else None
                    status = None
                    if candidate_file is not None and candidate_file.is_file():
                        status = _is_generated(candidate_file)
                    if status is True:
                        generated_in.append(side)
                    elif status is None:
                        indeterminate_in.append(side)
                if generated_in or indeterminate_in:
                    codes.append("generated-change")
                    if generated_in:
                        detail = (f"{path} is a generated source file in "
                                  f"{', '.join(generated_in)} revision(s)")
                    else:
                        detail = (f"{path} generated status is indeterminate in "
                                  f"{', '.join(indeterminate_in)} revision(s); full coverage retained")
                    reasons.append({
                        "code": "generated-change",
                        "detail": detail,
                        "path": path,
                        "revisions": sorted(set(generated_in + indeterminate_in)),
                    })
                if diagnostic_regular:
                    # A/D changes remain useful for the diagnostic closure, but
                    # only ordinary M edits may narrow execution.
                    diff_info["diagnostic_module_paths"].append(rel)
                    if strict_regular:
                        diff_info["candidate_module_paths"].append(rel)
        else:
            shared = (
                path.startswith(("pluginsdk/", ".github/", "scripts/", "config/"))
                or path in ("Makefile", "Dockerfile", "e2e.Dockerfile")
            )
            code = "shared-input" if shared else "unowned-input"
            codes.append(code)
            reasons.append({
                "code": code,
                "detail": f"{path} is outside the backend Go module"
                          + (" and affects shared repository inputs" if shared else " and has no package owner"),
                "path": path,
            })
    diff_info["candidate_module_paths"] = sorted(set(diff_info["candidate_module_paths"]))
    diff_info["diagnostic_module_paths"] = sorted(set(diff_info["diagnostic_module_paths"]))
    diff_info["module_paths"] = sorted(set(diff_info["module_paths"]))
    return diff_info


def discover(manifest, context, measure):
    """Run exact module-local go list discovery once per tree/configuration."""
    configurations = [dict(item) for item in CONFIGURATIONS]
    discovery = {
        "configurations": configurations,
        "inventories": {item["id"]: {"base": None, "merge": None} for item in configurations},
        "errors": [],
        "complete": False,
        "graph_calls": 0,
        "tree_packages": {},
        "module_roots": {},
    }
    if not context["snapshot_verified"]["base"] or not context["snapshot_verified"]["merge"]:
        discovery["errors"].append({
            "code": "unverified-snapshot",
            "detail": "both base and merge snapshots must be verified before discovery",
        })
        return discovery
    toolchain = manifest.get("toolchain") if isinstance(manifest.get("toolchain"), dict) else {}
    # Toolchain selection is restricted to the repository host PATH; manifests
    # only record the expected version and never name an executable.
    go_bin = shutil.which("go") or "go"
    expected_go = toolchain.get("go_version")
    try:
        version_run = subprocess.run([go_bin, "version"], capture_output=True, text=True, timeout=30, check=False)
    except (OSError, subprocess.SubprocessError) as exc:
        discovery["errors"].append({"code": "toolchain-mismatch", "detail": f"go version unavailable: {exc}"})
        return discovery
    match = re.search(r"go version (go\S+)", version_run.stdout or "")
    actual_go = match.group(1) if match else None
    measure.go_version = actual_go
    if version_run.returncode or not expected_go or actual_go != expected_go:
        discovery["errors"].append({
            "code": "toolchain-mismatch",
            "detail": f"expected toolchain {expected_go!r}, found {actual_go!r}",
        })
        return discovery
    module_root_rel = context.get("module_root", "apps/backend")
    env_base = os.environ.copy()
    for key in ("GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS", "GOPROXY", "GOSUMDB", "GOTOOLCHAIN", "GOWORK", "GOENV"):
        env_base.pop(key, None)
    if toolchain.get("gomodcache"):
        env_base["GOMODCACHE"] = str(toolchain["gomodcache"])
    if toolchain.get("gocache"):
        env_base["GOCACHE"] = str(toolchain["gocache"])
    env_base["GOFLAGS"] = str(toolchain.get("go_flags", "-trimpath"))
    env_base["GOPROXY"] = "off"
    env_base["GOSUMDB"] = "off"
    env_base["GOTOOLCHAIN"] = "local"
    env_base["GOWORK"] = "off"
    env_base["GOENV"] = "off"
    for tree in ("base", "merge"):
        snapshot_root = context["snapshots"][tree]
        module_dir = snapshot_root / module_root_rel
        discovery["module_roots"][tree] = module_dir
        discovery["tree_packages"][tree] = {}
        if not module_dir.is_dir():
            discovery["errors"].append({
                "code": "missing-module",
                "detail": f"{tree} snapshot lacks module root {module_root_rel}",
            })
            continue
        for config in configurations:
            config_id = config["id"]
            env = dict(env_base)
            env["GOOS"] = config["goos"]
            env["GOARCH"] = config["goarch"]
            env["CGO_ENABLED"] = config["cgo"]
            command = [go_bin, "list", "-mod=readonly"]
            if config["race"]:
                command.append("-race")
            if config["tags"]:
                command.extend(["-tags", ",".join(config["tags"])])
            command.extend(["-json=" + LIST_FIELDS, "./..."])
            measure.graph_calls += 1
            discovery["graph_calls"] += 1
            try:
                result = subprocess.run(
                    command, cwd=module_dir, env=env, capture_output=True, timeout=180, check=False
                )
            except (OSError, subprocess.SubprocessError) as exc:
                discovery["errors"].append({
                    "code": "graph-failed", "tree": tree, "configuration": config_id,
                    "detail": str(exc),
                })
                continue
            measure.count_bytes("graph_output", len(result.stdout))
            if result.returncode != 0:
                detail = result.stderr.decode("utf-8", errors="replace").strip()[-500:]
                discovery["errors"].append({
                    "code": "graph-failed", "tree": tree, "configuration": config_id,
                    "detail": detail or f"go list exited {result.returncode}",
                })
                continue
            try:
                text = result.stdout.decode("utf-8")
            except UnicodeDecodeError as exc:
                discovery["errors"].append({
                    "code": "graph-invalid", "tree": tree, "configuration": config_id,
                    "detail": f"go list output is not valid UTF-8: {exc}",
                })
                continue
            decoder = json.JSONDecoder()
            rows = []
            offset = 0
            failed = None
            seen_ids = set()
            while offset < len(text):
                if text[offset].isspace():
                    offset += 1
                    continue
                try:
                    row, offset = decoder.raw_decode(text, offset)
                except ValueError as exc:
                    failed = f"malformed go list JSON: {exc}"
                    break
                if not isinstance(row, dict) or not isinstance(row.get("ImportPath"), str) or not isinstance(row.get("Dir"), str):
                    failed = "go list row lacks ImportPath or Dir"
                    break
                if row["ImportPath"] in seen_ids:
                    failed = f"duplicate package {row['ImportPath']}"
                    break
                seen_ids.add(row["ImportPath"])
                rows.append(row)
            if failed:
                discovery["errors"].append({
                    "code": "graph-invalid", "tree": tree, "configuration": config_id, "detail": failed,
                })
                continue
            discovery["inventories"][config_id][tree] = rows
            discovery["tree_packages"][tree][config_id] = len(rows)
    discovery["complete"] = not discovery["errors"] and all(
        discovery["inventories"][config["id"]][tree] is not None
        for config in configurations for tree in ("base", "merge")
    )
    return discovery


def _normalize_inventories(manifest, context, discovery):
    module_rel = context.get("module_root", "apps/backend")
    normalized = {config["id"]: {"base": None, "merge": None} for config in discovery["configurations"]}
    reasons = []
    for tree in ("base", "merge"):
        snapshot = context["snapshots"].get(tree)
        module_dir = (snapshot / module_rel).resolve() if snapshot else None
        for config in discovery["configurations"]:
            cid = config["id"]
            rows = discovery["inventories"].get(cid, {}).get(tree)
            if rows is None:
                reasons.append({
                    "code": "unavailable-variant",
                    "detail": f"{cid}/{tree} Go package inventory is unavailable",
                })
                continue
            if module_dir is None:
                reasons.append({"code": "unavailable-variant", "detail": f"{cid}/{tree} snapshot is unavailable"})
                continue
            converted = []
            seen = set()
            problem = None
            for row in rows:
                if row.get("Incomplete") or row.get("Error") or row.get("DepsErrors"):
                    problem = f"{cid}/{tree} package {row.get('ImportPath')} has incomplete dependencies"
                    break
                try:
                    relative = Path(row["Dir"]).resolve().relative_to(module_dir)
                except ValueError:
                    problem = f"{cid}/{tree} package {row.get('ImportPath')} is outside the module"
                    break
                if row["ImportPath"] in seen:
                    problem = f"{cid}/{tree} package {row['ImportPath']} appears more than once"
                    break
                seen.add(row["ImportPath"])
                normalized_row = dict(row)
                normalized_row["Dir"] = "/module" if relative.as_posix() == "." else "/module/" + relative.as_posix()
                converted.append(normalized_row)
            if problem:
                reasons.append({"code": "incomplete-graph", "detail": problem})
                continue
            normalized[cid][tree] = converted
    return normalized, reasons


def _closure_from_graphs(graphs, candidate_paths):
    package_info = {}

    def entry(package):
        return package_info.setdefault(package, {
            "direct": {}, "via": {}, "variants": set(), "trees": set(), "roles": set(),
        })

    for (tree, config_id), graph in graphs.items():
        starts = []
        for path in candidate_paths:
            for package, role in graph["owners"].get(path, []):
                info = entry(package)
                info["variants"].add(config_id)
                info["trees"].add(tree)
                info["roles"].add(role)
                bucket = info["direct"].setdefault((path, role), {"variants": set(), "trees": set()})
                bucket["variants"].add(config_id)
                bucket["trees"].add(tree)
                starts.append(package)
        seen = set()
        queue = deque(starts)
        while queue:
            package = queue.popleft()
            if package in seen:
                continue
            seen.add(package)
            info = entry(package)
            info["variants"].add(config_id)
            info["trees"].add(tree)
            for consumer, edge in graph["reverse"].get(package, []):
                consumer_info = entry(consumer)
                consumer_info["variants"].add(config_id)
                consumer_info["trees"].add(tree)
                consumer_info["roles"].add("consumer")
                bucket = consumer_info["via"].setdefault((package, edge), {"variants": set(), "trees": set()})
                bucket["variants"].add(config_id)
                bucket["trees"].add(tree)
                queue.append(consumer)
    return package_info


def evaluate_projection(manifest, context, diff_info, discovery, measure):
    """Project affected packages and choose full coverage where uncertain."""
    reasons = [dict(item) for item in diff_info["policy_reasons"]]
    normalized, graph_reasons = _normalize_inventories(manifest, context, discovery)
    reasons.extend(graph_reasons)
    graphs = {}
    for config in discovery["configurations"]:
        config_id = config["id"]
        for tree in ("base", "merge"):
            rows = normalized[config_id][tree]
            if rows is None:
                continue
            owners = defaultdict(list)
            reverse = defaultdict(list)
            packages = set()
            bad = None
            for row in rows:
                package = row["ImportPath"]
                packages.add(package)
                for field, role in FILE_FIELDS:
                    for filename in row.get(field, []) or []:
                        if not isinstance(filename, str):
                            bad = f"{config_id}/{tree}/{package} has an invalid file list"
                            break
                        path = (Path(row["Dir"]) / filename).relative_to(Path("/module")).as_posix()
                        owners[path].append((package, role))
                    if bad:
                        break
                if bad:
                    break
                for field, edge in IMPORT_FIELDS:
                    for dependency in row.get(field, []) or []:
                        if not isinstance(dependency, str):
                            bad = f"{config_id}/{tree}/{package} has an invalid import list"
                            break
                        reverse[dependency].append((package, edge))
                    if bad:
                        break
                if bad:
                    break
            if bad:
                reasons.append({"code": "incomplete-graph", "detail": bad})
                continue
            graphs[(tree, config_id)] = {
                "owners": owners, "reverse": reverse, "packages": packages,
                "tree": tree, "config": config,
            }
    all_graphs_valid = all(
        normalized[config["id"]][tree] is not None
        for config in discovery["configurations"] for tree in ("base", "merge")
    ) and not graph_reasons
    projection_paths = list(diff_info["candidate_module_paths"])
    diagnostic_paths = list(diff_info.get("diagnostic_module_paths", projection_paths))
    diagnostic_ownership = {
        path: {
            tree: any(
                path in graph["owners"]
                for (graph_tree, _config_id), graph in graphs.items()
                if graph_tree == tree
            )
            for tree in ("base", "merge")
        }
        for path in diagnostic_paths
    }
    if all_graphs_valid:
        for path in projection_paths:
            ownership = diagnostic_ownership.get(path, {"base": False, "merge": False})
            missing_revisions = [tree for tree in ("base", "merge") if not ownership[tree]]
            if missing_revisions:
                reasons.append({
                    "code": "unowned-input",
                    "detail": f"{MODULE_PREFIX}{path} is not owned by any discovered package in "
                              f"{', '.join(missing_revisions)} revision(s)",
                    "path": MODULE_PREFIX + path,
                    "revisions": missing_revisions,
                })
    package_info = _closure_from_graphs(graphs, diagnostic_paths)
    if (all_graphs_valid and diagnostic_paths
            and all(all(ownership.values()) for ownership in diagnostic_ownership.values())):
        normalized_for_library = {
            config["id"]: [normalized[config["id"]]["base"], normalized[config["id"]]["merge"]]
            for config in discovery["configurations"]
        }
        try:
            library_result = ci_dependencies.affected(normalized_for_library, diagnostic_paths, Path("/module"))
        except Exception as exc:  # pragma: no cover - defensive
            library_result = None
            reasons.append({"code": "incomplete-graph", "detail": f"ci-dependencies raised {exc}"})
        if library_result is None:
            reasons.append({
                "code": "incomplete-graph",
                "detail": "ci-dependencies.affected could not establish a complete closure",
            })
        elif set(library_result) != set(package_info):
            reasons.append({
                "code": "closure-mismatch",
                "detail": "paired closure disagrees with ci-dependencies.affected",
            })
    base_ids = set()
    merge_any_linux_ids = set()
    merge_windows_ids = set()
    for (tree, _config_id), graph in graphs.items():
        if tree == "base":
            base_ids.update(graph["packages"])
        elif graph["config"]["goos"] == "windows":
            merge_windows_ids.update(graph["packages"])
        elif graph["config"]["goos"] == "linux":
            merge_any_linux_ids.update(graph["packages"])
    # Ordinary shard owners are exactly the default (untagged, non-race) Linux
    # package inventory at merge; race/tag-only variants stay diagnostic.
    linux_default_base = normalized["linux"]["base"]
    linux_default_merge = normalized["linux"]["merge"]
    base_default_linux_ids = (
        {row["ImportPath"] for row in linux_default_base} if linux_default_base is not None else set()
    )
    merge_default_linux_ids = (
        {row["ImportPath"] for row in linux_default_merge} if linux_default_merge is not None else set()
    )
    expected_ordinary = None
    if linux_default_merge is not None:
        expected_ordinary = sorted(
            row["ImportPath"] for row in linux_default_merge if row["ImportPath"] != SQLITE_PACKAGE
        )
    affected_packages = {}
    for package in sorted(package_info):
        info = package_info[package]
        if package in merge_default_linux_ids:
            klass = "sqlite_repository" if package == SQLITE_PACKAGE else "ordinary"
        elif package in merge_windows_ids and package not in merge_any_linux_ids:
            klass = "platform_only"
        elif package in base_default_linux_ids:
            klass = "old_only"
        else:
            klass = "variant_only"
        affected_packages[package] = {
            "class": klass,
            "variants": sorted(info["variants"]),
            "trees": sorted(info["trees"]),
            "roles": sorted(info["roles"]),
            "direct": [
                {"path": path, "role": role, "variants": sorted(value["variants"]), "trees": sorted(value["trees"])}
                for (path, role), value in sorted(info["direct"].items())
            ],
            "via": [
                {"dependency": dependency, "edge": edge, "variants": sorted(value["variants"]), "trees": sorted(value["trees"])}
                for (dependency, edge), value in sorted(info["via"].items())
            ],
        }
    closure_ordinary = sorted(
        package for package, info in affected_packages.items() if info["class"] == "ordinary"
    )
    platform_only = sorted(
        package for package, info in affected_packages.items() if info["class"] == "platform_only"
    )
    old_only = sorted(
        package for package, info in affected_packages.items() if info["class"] == "old_only"
    )
    variant_only = sorted(
        package for package, info in affected_packages.items() if info["class"] == "variant_only"
    )
    sqlite_affected = SQLITE_PACKAGE in package_info

    # De-duplicate identical reasons while keeping order.
    unique_reasons = []
    seen_reasons = set()
    for reason in reasons:
        key = (reason.get("code"), reason.get("detail"), reason.get("path"))
        if key not in seen_reasons:
            seen_reasons.add(key)
            unique_reasons.append(reason)
    reasons = unique_reasons
    full = bool(reasons)
    mode = "full" if full else "selected"
    if full:
        proposed_ordinary = expected_ordinary if expected_ordinary is not None else []
        explanation = "Full backend coverage retained: " + "; ".join(
            sorted({reason["code"] for reason in reasons})
        )
    else:
        proposed_ordinary = closure_ordinary
        explanation = (
            "Affected package closure from paired base/merge discovery; "
            "dedicated SQLite cohorts and mandatory checks remain separate."
        )
    changed_paths = []
    for record in diff_info["records"]:
        relative = record.get("module_path")
        roles = set()
        variants = set()
        trees = set()
        if relative:
            for (tree, config_id), graph in graphs.items():
                for package, role in graph["owners"].get(relative, []):
                    roles.add(role)
                    variants.add(config_id)
                    trees.add(tree)
        if record["exempt_documentation"]:
            kind = "exempt-documentation"
        elif not relative:
            kind = "shared-input" if "shared-input" in record["policy_codes"] else "outside-module"
        elif not roles:
            kind = "unowned-input"
        elif roles <= EMBED_ROLES:
            kind = "embedded-asset"
        elif roles & ({"source", "cgo"} | TEST_ROLES):
            kind = "go-source"
        else:
            kind = "package-input"
        changed_paths.append({
            "path": record["path"],
            "status": record["status"],
            "old_mode": record["old_mode"],
            "new_mode": record["new_mode"],
            "module_path": relative,
            "exempt_documentation": record["exempt_documentation"],
            "policy_codes": list(record["policy_codes"]),
            "kind": kind,
            "roles": sorted(roles),
            "variants": sorted(variants),
            "trees": sorted(trees),
        })
    diagnostic_closure = {
        "affected_packages": affected_packages,
        "ordinary_proposed": closure_ordinary,
        "platform_only_consumers": platform_only,
        "old_only_consumers": old_only,
        "variant_only_consumers": variant_only,
        "sqlite_repository_affected": sqlite_affected,
        "complete": all_graphs_valid and discovery["complete"],
    }
    return {
        "mode": mode,
        "reasons": reasons,
        "explanation": explanation,
        "changed_paths": changed_paths,
        "proposed_ordinary_packages": proposed_ordinary,
        "proposed_sqlite_repository": True if full else sqlite_affected,
        "sqlite_repository": {
            "package": SQLITE_PACKAGE,
            "affected": sqlite_affected,
            "always_required": True,
            "cohorts": [
                {"mode": mode, "shard": shard}
                for mode in ("normal", "postgres") for shard in (1, 2, 3)
            ],
        },
        "affected_packages": affected_packages,
        "platform_only_consumers": platform_only,
        "old_only_consumers": old_only,
        "variant_only_consumers": variant_only,
        "diagnostic_closure": diagnostic_closure,
        "discovery": {
            "complete": all_graphs_valid and discovery["complete"],
            "graph_calls": discovery["graph_calls"],
            "configurations": discovery["configurations"],
            "errors": list(discovery["errors"]) + graph_reasons,
            "tree_packages": discovery["tree_packages"],
            "expected_ordinary_packages": expected_ordinary,
        },
    }


def expand_workflow_jobs(workflow, changed_paths):
    """Derive expected historical workflow job identities and conditions."""
    jobs = workflow.get("jobs") if isinstance(workflow, dict) else None
    if not isinstance(jobs, dict) or not jobs:
        raise ValueError("workflow has no jobs mapping")
    sidebar_required = any(SIDEBAR_INPUT_RE.match(path) for path in changed_paths)
    expected = []

    def expand_name(template, combo):
        def replace(match):
            key = match.group(1)
            if key not in combo:
                raise ValueError(f"workflow matrix lacks {key}")
            return str(combo[key])
        name = re.sub(r"\$\{\{\s*matrix\.([A-Za-z0-9_]+)\s*\}\}", replace, template)
        if "${{" in name:
            raise ValueError(f"unsupported workflow name expression: {template}")
        return name

    for job_id, spec in jobs.items():
        if not isinstance(spec, dict):
            raise ValueError(f"workflow job {job_id} is malformed")
        template = spec.get("name", job_id)
        if not isinstance(template, str):
            raise ValueError(f"workflow job {job_id} has a non-string name")
        strategy = spec.get("strategy")
        matrix = strategy.get("matrix") if isinstance(strategy, dict) else None
        combos = []
        if isinstance(matrix, dict):
            include = matrix.get("include")
            if isinstance(include, list) and include:
                combos = [dict(item) if isinstance(item, dict) else {} for item in include]
            else:
                values = {key: value for key, value in matrix.items() if key not in ("include", "exclude")}
                if values and all(isinstance(value, list) for value in values.values()):
                    combos = [dict(zip(values.keys(), row)) for row in itertools.product(*values.values())]
                elif not values:
                    combos = [{}]
                else:
                    raise ValueError(f"unsupported matrix for workflow job {job_id}")
        elif matrix is not None:
            raise ValueError(f"unsupported matrix for workflow job {job_id}")
        if not combos:
            combos = [{}]
        condition = spec.get("if")
        if condition is None:
            condition_kind = "run"
        else:
            normalized = str(condition).strip()
            if normalized in ("always()", "${{ always() }}"):
                condition_kind = "gate"
            elif "needs.changes.outputs.sidebar_resources == 'true'" in normalized:
                condition_kind = "sidebar"
            elif "needs.changes.outputs.run == 'true'" in normalized:
                condition_kind = "run"
            else:
                raise ValueError(f"unsupported condition for workflow job {job_id}: {condition}")
        if condition_kind == "sidebar" and not sidebar_required:
            prefix = template.split("${{", 1)[0].rstrip(" (").strip()
            expected.append({
                "key": "sidebar-resources",
                "workflow_job": job_id,
                "name": None,
                "name_prefix": prefix,
                "condition": "sidebar",
                "required": False,
            })
            continue
        for combo in combos:
            expected.append({
                "key": f"{job_id}:{expand_name(template, combo)}",
                "workflow_job": job_id,
                "name": expand_name(template, combo),
                "condition": condition_kind,
                "required": True,
            })
    return {"jobs": expected, "sidebar_required": sidebar_required}


def _validate_attempt_records(
    manifest, attempt, jobs, artifacts, selected, measure, gaps, unavailable, seen_artifact_ids
):
    run = manifest.get("run") if isinstance(manifest.get("run"), dict) else {}
    run_id = run.get("id")
    job_by_id = {}
    job_by_name = defaultdict(list)
    invalid_jobs = set()
    if not isinstance(jobs, list):
        gap(gaps, "attempt-invalid", "attempt jobs must be a list", attempt=attempt)
        jobs = []
    for job in jobs:
        if not isinstance(job, dict):
            gap(gaps, "attempt-invalid", "job record is not an object", attempt=attempt)
            continue
        job_id = job.get("id")
        name = job.get("name")
        if not isinstance(job_id, int) or not isinstance(name, str):
            gap(gaps, "attempt-invalid", "job record lacks id or name", attempt=attempt)
            continue
        if job_id in job_by_id:
            gap(gaps, "duplicate-job", f"job id {job_id} appears more than once", attempt=attempt, job_id=job_id)
            invalid_jobs.add(job_id)
            continue
        if job.get("run_id") != run_id or job.get("run_attempt") != attempt:
            gap(
                gaps, "unrelated-job",
                f"job {name} belongs to another run or attempt",
                attempt=attempt, job_id=job_id, run_attempt=job.get("run_attempt"),
            )
            invalid_jobs.add(job_id)
            continue
        job_by_id[job_id] = job
        job_by_name[name].append(job)
    for name, entries in job_by_name.items():
        if len(entries) > 1:
            gap(gaps, "duplicate-job", f"job name {name} appears more than once in attempt {attempt}",
                attempt=attempt, job=name)
            for entry in entries:
                invalid_jobs.add(entry["id"])
    valid_artifacts = {}
    if not isinstance(artifacts, list):
        gap(gaps, "attempt-invalid", "attempt artifacts must be a list", attempt=attempt)
        artifacts = []
    grouped = defaultdict(list)
    for entry in artifacts:
        if not isinstance(entry, dict) or not isinstance(entry.get("name"), str):
            gap(gaps, "attempt-invalid", "artifact record is malformed", attempt=attempt)
            continue
        grouped[entry["name"]].append(entry)
    for name, entries in grouped.items():
        if len(entries) > 1:
            gap(gaps, "duplicate-artifact", f"artifact {name} is ambiguous in attempt {attempt}",
                attempt=attempt, artifact=name)
            continue
        entry = entries[0]
        artifact_id = entry.get("id")
        if not isinstance(artifact_id, int):
            gap(gaps, "attempt-invalid", f"artifact {name} lacks an id", attempt=attempt, artifact=name)
            continue
        if artifact_id in seen_artifact_ids:
            gap(gaps, "duplicate-artifact-id", f"artifact id {artifact_id} is reused",
                attempt=attempt, artifact=name, artifact_id=artifact_id)
            continue
        seen_artifact_ids.add(artifact_id)
        if name not in ARTIFACT_PRODUCERS:
            gap(gaps, "unrelated-artifact", f"artifact {name} is not a backend evidence producer",
                attempt=attempt, artifact=name)
            continue
        producer_id = entry.get("producer_job_id")
        producer = job_by_id.get(producer_id)
        if producer is None or producer_id in invalid_jobs:
            gap(gaps, "unverified-producer", f"artifact {name} has no verified producer job",
                attempt=attempt, artifact=name, producer_job_id=producer_id)
            continue
        if producer.get("name") != ARTIFACT_PRODUCERS[name]:
            gap(gaps, "unrelated-evidence",
                f"artifact {name} is not produced by {ARTIFACT_PRODUCERS[name]}",
                attempt=attempt, artifact=name, producer_job_id=producer_id, job_name=producer.get("name"))
            continue
        if entry.get("run_attempt") not in (None, attempt):
            gap(gaps, "wrong-attempt", f"artifact {name} records another attempt",
                attempt=attempt, artifact=name, artifact_attempt=entry.get("run_attempt"))
            continue
        if entry.get("expired") is True or entry.get("available") is False:
            unavailable.append({"artifact": name, "id": artifact_id, "reason": "expired"})
            gap(gaps, "artifact-expired", f"artifact {name} is expired or unavailable",
                attempt=attempt, artifact=name, artifact_id=artifact_id)
            continue
        path_value = entry.get("path")
        artifact_root = resolve_path(Path(manifest.get("_base_dir", ".")), path_value) if isinstance(path_value, str) else None
        if artifact_root is None or not artifact_root.is_dir():
            unavailable.append({"artifact": name, "id": artifact_id, "reason": "missing-path",
                                "path": path_value})
            gap(gaps, "missing-archive", f"artifact {name} directory is unavailable",
                attempt=attempt, artifact=name, artifact_id=artifact_id, path=path_value)
            continue
        files_declared = entry.get("files")
        if not isinstance(files_declared, dict) or not files_declared:
            gap(gaps, "manifest-incomplete", f"artifact {name} has no file digest inventory",
                attempt=attempt, artifact=name)
            continue
        integrity_ok = True
        for relative, meta in files_declared.items():
            if not safe_relative(relative) or not isinstance(meta, dict):
                gap(gaps, "manifest-incomplete", f"artifact {name} has an unsafe file entry",
                    attempt=attempt, artifact=name, file=str(relative))
                integrity_ok = False
                break
            file_path = artifact_root / relative
            if not file_path.is_file():
                gap(gaps, "artifact-integrity", f"artifact {name} is missing file {relative}",
                    attempt=attempt, artifact=name, file=relative)
                integrity_ok = False
                break
            measure.count_file(file_path, "evidence")
            size = file_path.stat().st_size
            expected_size = meta.get("bytes")
            expected_sha = meta.get("sha256")
            if not isinstance(expected_size, int) or size != expected_size:
                gap(gaps, "artifact-integrity", f"artifact {name} truncated file {relative}",
                    attempt=attempt, artifact=name, file=relative, expected_bytes=expected_size, actual_bytes=size)
                integrity_ok = False
                break
            if not isinstance(expected_sha, str) or sha256_file(file_path) != expected_sha:
                gap(gaps, "artifact-integrity", f"artifact {name} file {relative} digest mismatch",
                    attempt=attempt, artifact=name, file=relative)
                integrity_ok = False
                break
        if not integrity_ok:
            continue
        valid_entry = dict(entry)
        valid_entry["_dir"] = artifact_root
        valid_entry["_producer"] = producer
        valid_artifacts[name] = valid_entry
    for name in REQUIRED_ARTIFACTS:
        if name not in grouped:
            unavailable.append({"artifact": name, "reason": "missing-artifact"})
            gap(gaps, "missing-artifact", f"required artifact {name} is not recorded",
                attempt=attempt, artifact=name)
    return valid_artifacts, job_by_id, job_by_name, invalid_jobs


def _artifact_file(entry, relative, gaps, attempt, measure):
    meta = entry["files"].get(relative)
    if not isinstance(meta, dict):
        gap(gaps, "missing-artifact-file", f"artifact {entry['name']} lacks {relative}",
            attempt=attempt, artifact=entry["name"], file=relative)
        return None
    path = entry["_dir"] / relative
    if not path.is_file():
        gap(gaps, "missing-artifact-file", f"missing file {relative} in {entry['name']}",
            attempt=attempt, artifact=entry["name"], file=relative)
        return None
    measure.count_file(path, "evidence")
    return path


def _parse_ordinary_stream(events_path, artifact_name, entry, attempt, shard, expected_ordinary,
                           expected_shard_map, gaps, measure):
    errors = []
    seen_errors = set()

    def record_error(code, message, package=None):
        key = (code, package)
        if key in seen_errors:
            return
        seen_errors.add(key)
        if package is None:
            errors.append((code, message))
        else:
            errors.append((code, message, package))

    def package_error(package, code, message):
        record_error(code, message, package)
        stream["package_errors"].setdefault(package, set()).add(code)

    stream = {
        "artifact": artifact_name,
        "shard": shard,
        "events": 0,
        "terminals": {},
        "test_actions": defaultdict(set),
        "no_test": set(),
        "failures": [],
        "packages_with_tests": set(),
        "started": set(),
        "finished_packages": set(),
        "package_states": {},
        "package_errors": {},
        "valid": True,
    }
    producer = entry["_producer"]

    def add_failure(line_number, kind, package, test, **extra):
        record = {
            "attempt": attempt,
            "producer": {
                "artifact": artifact_name,
                "artifact_id": entry.get("id"),
                "job_id": producer.get("id"),
                "job_name": producer.get("name"),
            },
            "stream": f"test-results-{shard}.json",
            "line": line_number,
            "order": len(stream["failures"]),
            "kind": kind,
            "package": package,
            "test": test,
            "source_verified": True,
        }
        record.update(extra)
        stream["failures"].append(record)

    try:
        with open(events_path, "rb") as stream_file:
            for line_number, raw_line in enumerate(stream_file, 1):
                if not raw_line.strip():
                    continue
                stream["events"] += 1
                try:
                    raw_text = raw_line.decode("utf-8")
                except UnicodeDecodeError:
                    record_error("malformed-utf8", f"line {line_number} is not valid UTF-8")
                    continue
                try:
                    event = json.loads(raw_text)
                except ValueError:
                    record_error("malformed-json", f"malformed JSON at line {line_number}")
                    continue
                if not isinstance(event, dict):
                    record_error("malformed-event", f"line {line_number} is not an event object")
                    continue
                action = event.get("Action")
                package = event.get("Package")
                test = event.get("Test")
                if action in ("build-output", "build-fail", "build-start"):
                    if action == "build-fail":
                        build_package = (
                            package if isinstance(package, str) and package
                            else event.get("ImportPath")
                        )
                        if isinstance(build_package, str) and build_package:
                            add_failure(line_number, "build", build_package, None)
                        else:
                            record_error("malformed-event", f"line {line_number} build-fail lacks a package")
                    continue
                if action not in ("start", "run", "pause", "cont", "output", "pass", "fail", "skip", "bench"):
                    record_error("unexpected-action", f"line {line_number} has unknown action {action!r}")
                    continue
                if not isinstance(package, str) or not package:
                    record_error("missing-package", f"line {line_number} has no package")
                    continue
                if expected_ordinary is not None and package not in expected_ordinary:
                    record_error("unexpected-package", f"package {package} is not an expected ordinary owner",
                                 package)
                if expected_shard_map is not None and package in expected_shard_map:
                    if expected_shard_map[package] != shard:
                        record_error("wrong-shard", f"package {package} belongs to shard {expected_shard_map[package]}, not {shard}",
                                     package)
                state = stream["package_states"].setdefault(
                    package, {"started": False, "terminal": None, "test_runs": set(), "test_terminals": set()}
                )
                if test is not None:
                    if not isinstance(test, str) or not test:
                        package_error(package, "malformed-test", f"line {line_number} has a non-string test name")
                        if action == "fail":
                            add_failure(line_number, "test", package, None, malformed_test=True)
                        continue
                    if state["terminal"] is not None:
                        package_error(package, "event-after-completion",
                                      f"test event {test} after package terminal for {package}")
                    if not state["started"]:
                        package_error(package, "event-before-start",
                                      f"test event for {package} appeared before package start")
                    stream["packages_with_tests"].add(package)
                    if action == "run":
                        if test in state["test_runs"]:
                            package_error(package, "duplicate-test-run", f"duplicate run event for {package} {test}")
                        state["test_runs"].add(test)
                    elif action in ("pass", "fail", "skip"):
                        if test not in state["test_runs"]:
                            package_error(package, "test-terminal-without-run",
                                          f"test {package} {test} terminated without run")
                        if test in state["test_terminals"]:
                            package_error(package, "duplicate-test-terminal",
                                          f"duplicate test terminal for {package} {test}")
                        state["test_terminals"].add(test)
                        stream["test_actions"][(package, test)].add(action)
                        if action == "fail":
                            kind = "subtest" if "/" in test else "test"
                            add_failure(line_number, kind, package, test)
                    continue
                if state["terminal"] is not None:
                    if action in ("pass", "fail", "skip"):
                        package_error(package, "duplicate-terminal", f"duplicate terminal for {package}")
                        if action == "fail":
                            add_failure(line_number, "package", package, None)
                    else:
                        package_error(package, "event-after-completion",
                                      f"events after terminal for {package}")
                    continue
                if action == "start":
                    if state["started"]:
                        package_error(package, "duplicate-start", f"duplicate start for {package}")
                    state["started"] = True
                    stream["started"].add(package)
                    continue
                if not state["started"]:
                    package_error(package, "event-before-start",
                                  f"package {package} event appeared before start")
                if action == "output":
                    output = event.get("Output", "")
                    if isinstance(output, str):
                        for output_line in output.splitlines():
                            if re.fullmatch(r"\?\s+" + re.escape(package) + r"\t\[no test files\]", output_line):
                                stream["no_test"].add(package)
                elif action in ("pass", "fail", "skip"):
                    state["terminal"] = action
                    stream["terminals"][package] = {"action": action, "line": line_number}
                    stream["finished_packages"].add(package)
                    if action == "fail":
                        add_failure(line_number, "package", package, None)
    except OSError as exc:
        record_error("unreadable-stream", f"{artifact_name} cannot be read: {exc}")
    for package, state in sorted(stream["package_states"].items()):
        for test_name in sorted(state["test_runs"] - state["test_terminals"]):
            package_error(
                package, "unfinished-test",
                f"test {package} {test_name} ran without a terminal event",
            )
    for code, message, *extra in errors:
        entry_gap = {"artifact": artifact_name, "attempt": attempt}
        if extra:
            entry_gap["package"] = extra[0]
        gap(gaps, code, f"{artifact_name}: {message}", **entry_gap)
    stream["errors"] = errors
    stream["valid"] = not errors
    return stream


def _valid_selection_name(name):
    return (
        isinstance(name, str) and name and name.isidentifier() and name != "TestMain"
        and name.startswith(("Test", "Fuzz", "Example"))
    )


def _parse_selection_file(path, mode, shard, merge, entry, attempt, gaps):
    artifact_name = entry["name"]
    invalid = False

    def bad(message, **extra):
        nonlocal invalid
        invalid = True
        gap(gaps, "invalid-selection", f"{artifact_name}: {message}",
            artifact=artifact_name, attempt=attempt, **extra)

    try:
        selection = load_json(path)
    except (OSError, ValueError) as exc:
        bad(f"selection.json is unreadable: {exc}")
        return None
    if not isinstance(selection, dict):
        bad("selection.json is not an object")
        return None
    if selection.get("package") != SQLITE_PACKAGE:
        bad("selection package identity is wrong")
    if selection.get("mode") != mode:
        bad(f"selection mode is {selection.get('mode')!r}, expected {mode!r}")
    if selection.get("shard") != shard or selection.get("total") != 3:
        bad("selection shard or total is wrong")
    if selection.get("source") != merge:
        bad("selection source is not the tested merge revision")
    if selection.get("complete") is not True:
        invalid = True
        gap(gaps, "incomplete-selection", f"{artifact_name}: selection is not marked complete",
            artifact=artifact_name, attempt=attempt)
    inventory = selection.get("inventory")
    selected = selection.get("selected")
    if not isinstance(inventory, list) or not isinstance(selected, list):
        bad("selection inventory or selected list is missing")
        return None
    if not all(isinstance(name, str) for name in inventory):
        bad("selection inventory contains a non-string test name")
        return None
    if not all(isinstance(name, str) for name in selected):
        bad("selection selected list contains a non-string test name")
        return None
    if len(inventory) < 3 or len(set(inventory)) != len(inventory) or inventory != sorted(inventory):
        bad("selection inventory is incomplete, unsorted or duplicated")
        return None
    if not all(_valid_selection_name(name) for name in inventory):
        bad("selection inventory contains an invalid test name")
        return None
    expected_selected = sorted(inventory)[shard - 1::3]
    if selected != expected_selected or not selected:
        bad("selection is not the exact disjoint shard partition")
        return None
    return None if invalid else selection


def _event_actions(result_events, selected_set, package, artifact_name, attempt, gaps, *, inventory=False):
    """Validate goal test JSONL events and return (names, test_actions, package_terminal, failures, valid)."""
    errors = []
    names = set()
    test_actions = defaultdict(set)
    package_terminal = None
    failures = []
    completed = set()
    test_runs = set()
    test_terminals = set()
    failed = False
    after_completion = False
    started = False

    def add_gap(code, message, **extra):
        gap(gaps, code, f"{artifact_name}: {message}", artifact=artifact_name, attempt=attempt, **extra)

    def add_failure(line_number, kind, test, detail=None):
        record = {
            "attempt": attempt,
            "producer": {"artifact": artifact_name, "artifact_id": None, "job_id": None, "job_name": None},
            "stream": "results.jsonl",
            "line": line_number,
            "order": len(failures),
            "kind": kind,
            "package": package,
            "test": test,
            "source_verified": True,
        }
        if detail:
            record.update(detail)
        failures.append(record)

    for line_number, event in result_events:
        action = event.get("Action")
        event_package = event.get("Package")
        event_test = event.get("Test")
        if not event_package and action in ("build-start", "build-output"):
            continue
        if event_package != package:
            errors.append(("unexpected-package", "unexpected package"))
            add_gap("unexpected-package", "unexpected package", line=line_number, event_package=event_package)
            continue
        if action not in ("start", "run", "pause", "cont", "output", "pass", "fail", "skip", "bench"):
            errors.append(("unexpected-action", f"unknown Go test action {action!r}"))
            add_gap("unexpected-action", f"unknown Go test action {action!r}", line=line_number)
            continue
        if event_test is not None and not isinstance(event_test, str):
            errors.append(("malformed-test", "non-string test name"))
            add_gap("malformed-test", "non-string test name", line=line_number)
            if action == "fail":
                add_failure(line_number, "test", None, {"malformed_test": True})
            continue
        if after_completion:
            if action == "fail":
                if event_test is not None:
                    add_failure(line_number, "subtest" if "/" in event_test else "test", event_test)
                else:
                    add_failure(line_number, "package", None)
            if event_test is None and action in ("pass", "fail", "skip"):
                errors.append(("duplicate-terminal", "duplicate package terminal"))
                add_gap("duplicate-terminal", "duplicate package terminal", line=line_number)
            else:
                errors.append(("event-after-completion", "event after package completion"))
                add_gap("event-after-completion", "event after package completion", line=line_number)
            continue
        if inventory:
            if event_test is not None:
                errors.append(("unexpected-test-event", "test event appeared during inventory"))
                add_gap("unexpected-test-event", "test event appeared during inventory", line=line_number)
                continue
            if action == "start":
                if started:
                    errors.append(("duplicate-start", "duplicate package start"))
                    add_gap("duplicate-start", "duplicate package start", line=line_number)
                started = True
                continue
            if not started:
                errors.append(("event-before-start", "event before package start"))
                add_gap("event-before-start", "event before package start", line=line_number)
            if action == "output":
                for line in error_event_output(event):
                    if not line or line == "PASS" or line.startswith(("ok \t", "ok  \t", "ok\t", "ok ")):
                        continue
                    if not _valid_selection_name(line) or line in names:
                        errors.append(("invalid-inventory", f"invalid or duplicate native test name {line!r}"))
                        add_gap("invalid-inventory", f"invalid or duplicate native test name {line!r}",
                                line=line_number)
                        continue
                    names.add(line)
            if action == "fail":
                errors.append(("repository-failure", "Go reported a failure during inventory"))
                add_gap("repository-failure", "Go reported a failure during inventory", line=line_number)
            if event_test is None and action in ("pass", "skip", "fail"):
                if action == "skip":
                    errors.append(("repository-package-skip", "repository package was skipped"))
                    add_gap("repository-package-skip", "repository package was skipped", line=line_number)
                elif action == "pass":
                    package_terminal = "pass"
                else:
                    package_terminal = "fail"
                after_completion = True
            continue
        if action == "start":
            if started:
                errors.append(("duplicate-start", "duplicate package start"))
                add_gap("duplicate-start", "duplicate package start", line=line_number)
            started = True
            continue
        if not started:
            errors.append(("event-before-start", "event before package start"))
            add_gap("event-before-start", "event before package start", line=line_number)
        if event_test is not None:
            name = event_test
            top = name.split("/", 1)[0]
            if selected_set is not None and top not in selected_set:
                errors.append(("unselected-test", f"unselected test {name} executed"))
                add_gap("unselected-test", f"unselected test {name} executed", line=line_number, test=name)
            if action == "run":
                if name in test_runs:
                    errors.append(("duplicate-test-run", f"duplicate test run for {name}"))
                    add_gap("duplicate-test-run", f"duplicate test run for {name}", line=line_number, test=name)
                test_runs.add(name)
            if action in ("pass", "fail", "skip"):
                if name not in test_runs:
                    errors.append(("test-terminal-without-run", f"test {name} ended without run"))
                    add_gap("test-terminal-without-run", f"test {name} ended without run",
                            line=line_number, test=name)
                if name in test_terminals:
                    errors.append(("duplicate-test-terminal", f"duplicate test terminal for {name}"))
                    add_gap("duplicate-test-terminal", f"duplicate test terminal for {name}",
                            line=line_number, test=name)
                test_terminals.add(name)
                test_actions[(package, name)].add(action)
            if action == "fail":
                failed = True
                kind = "subtest" if "/" in name else "test"
                add_failure(line_number, kind, name)
            if "/" not in name and action in ("pass", "skip", "fail"):
                if name in completed:
                    errors.append(("duplicate-test", f"duplicate test completion {name}"))
                    add_gap("duplicate-test", f"duplicate test completion {name}", line=line_number, test=name)
                    continue
                completed.add(name)
                test_actions[(package, name)].add(action)
            continue
        if action in ("pass", "fail", "skip"):
            if package_terminal is not None:
                errors.append(("duplicate-terminal", "duplicate package terminal"))
                add_gap("duplicate-terminal", "duplicate package terminal", line=line_number)
                if action == "fail":
                    add_failure(line_number, "package", None)
                after_completion = True
                continue
            package_terminal = action
            if action == "fail":
                failed = True
                add_failure(line_number, "package", None)
            elif action == "skip":
                errors.append(("repository-package-skip", "repository package was skipped"))
                add_gap("repository-package-skip", "repository package was skipped", line=line_number)
            after_completion = True
    if not inventory:
        for unfinished in sorted(test_runs - test_terminals):
            errors.append(("unfinished-test", f"test {unfinished} ran without terminal"))
            add_gap("unfinished-test", f"test {unfinished} ran without terminal", test=unfinished)
        if package_terminal is None:
            errors.append(("missing-terminal", "missing package terminal"))
            add_gap("missing-terminal", "missing package terminal")
        if selected_set is not None:
            missing = sorted(selected_set - completed)
            if missing:
                errors.append(("missing-test", f"missing test completions: {', '.join(missing[:5])}"))
                add_gap("missing-test", f"missing {len(missing)} selected test completion(s)",
                        tests=missing[:20])
    else:
        if package_terminal is None:
            errors.append(("missing-terminal", "missing package terminal"))
            add_gap("missing-terminal", "missing package terminal")
        if package_terminal == "fail":
            errors.append(("repository-failure", "repository package failed"))
    return {
        "names": names,
        "test_actions": test_actions,
        "package_terminal": package_terminal,
        "failures": failures,
        "valid": not errors,
        "errors": errors,
        "failed": failed,
    }


def error_event_output(event):
    output = event.get("Output", "")
    return output.splitlines() if isinstance(output, str) else []


def _public_event_parse(parsed):
    """Convert parsed event sets/tuples into report-safe JSON values."""
    actions = parsed.get("test_actions", {})
    return {
        "package_terminal": parsed.get("package_terminal"),
        "failures": parsed.get("failures", []),
        "valid": parsed.get("valid", False),
        "failed": parsed.get("failed", False),
        "errors": [list(error) for error in parsed.get("errors", [])],
        "test_actions": [
            {"package": key[0], "test": key[1], "actions": sorted(value)}
            for key, value in sorted(actions.items(), key=lambda item: (str(item[0][0]), str(item[0][1])))
        ],
    }


def _parse_repository_attempt(attempt_records, jobs_by_id, attempt, selected, expected_shard_map,
                              merge, gaps, measure):
    """Reconcile normal and PostgreSQL repository cohorts separately."""
    result = {
        "normal": {"cohorts": {}, "inventory": None, "complete": False, "failures": []},
        "postgres": {"cohorts": {}, "inventory": None, "complete": False, "failures": []},
    }
    observations = {}
    inventories_by_mode = {"normal": {}, "postgres": {}}
    for mode, prefix in (("normal", "backend-repository"), ("postgres", "postgres-repository")):
        for shard in (1, 2, 3):
            name = f"{prefix}-{shard}"
            entry = attempt_records.get(name)
            cohort = {"artifact": name, "shard": shard, "mode": mode, "status": "missing", "failures": []}
            result[mode]["cohorts"][str(shard)] = cohort
            if entry is None:
                continue
            path = _artifact_file(entry, "selection.json", gaps, attempt, measure)
            inventory_path = _artifact_file(entry, "inventory.jsonl", gaps, attempt, measure)
            results_path = _artifact_file(entry, "results.jsonl", gaps, attempt, measure)
            coverage_ok = True
            if mode == "normal":
                coverage_ok = _artifact_file(entry, "coverage.out", gaps, attempt, measure) is not None
            selection = _parse_selection_file(path, mode, shard, merge, entry, attempt, gaps) if path is not None else None
            selection_ok = selection is not None
            cohort["selection_valid"] = selection_ok
            inventory_names = None
            if inventory_path is not None:
                parsed_inventory = _read_repository_events(
                    inventory_path, entry, attempt, mode, shard, None, gaps, measure, inventory=True
                )
                inventory_names = parsed_inventory["names"]
                if not parsed_inventory["valid"]:
                    selection_ok = False
            inventory_match = False
            if selection is not None and inventory_names is not None:
                if inventory_names != set(selection["inventory"]):
                    gap(gaps, "invalid-inventory",
                        f"{name}: inventory.jsonl does not match selection.json inventory",
                        artifact=name, attempt=attempt)
                else:
                    inventory_match = True
            if not inventory_match:
                selection_ok = False
            if selection is not None:
                inventories_by_mode[mode][shard] = selection["inventory"]
                cohort["inventory_size"] = len(selection["inventory"])
                cohort["selected_size"] = len(selection["selected"])
            parsed_results = None
            if results_path is not None:
                if selection is not None:
                    selected_set = set(selection["selected"])
                elif inventory_names:
                    selected_set = set(sorted(inventory_names)[shard - 1::3])
                else:
                    selected_set = None
                parsed_results = _read_repository_events(
                    results_path, entry, attempt, mode, shard, selected_set, gaps, measure, inventory=False
                )
                cohort["results"] = _public_event_parse(parsed_results)
                if not selection_ok or not coverage_ok or not parsed_results["valid"]:
                    cohort["status"] = "invalid"
                elif parsed_results["package_terminal"] == "pass":
                    cohort["status"] = "complete"
                elif parsed_results["package_terminal"] == "fail":
                    cohort["status"] = "failed"
                else:
                    cohort["status"] = "invalid"
                for failure in parsed_results["failures"]:
                    failure["producer"] = {
                        "artifact": name,
                        "artifact_id": entry.get("id"),
                        "job_id": entry["_producer"].get("id"),
                        "job_name": entry["_producer"].get("name"),
                    }
                    failure["stream"] = "results.jsonl"
                result[mode]["failures"].extend(parsed_results["failures"])
                observations[name] = {
                    "valid": bool(selection_ok and parsed_results["valid"]),
                    "test_actions": parsed_results["test_actions"],
                    "package_terminals": {SQLITE_PACKAGE: parsed_results["package_terminal"]}
                    if parsed_results["package_terminal"] else {},
                }
            else:
                cohort["status"] = "invalid"
    return result, observations, inventories_by_mode


def _read_repository_events(path, entry, attempt, mode, shard, selected_set, gaps, measure, *, inventory):
    """Read one SQLite JSONL stream with strict Go test event validation."""
    package = SQLITE_PACKAGE
    events = []
    parse_errors = []
    try:
        with open(path, "rb") as stream:
            for line_number, raw_line in enumerate(stream, 1):
                if not raw_line.strip():
                    continue
                try:
                    raw_text = raw_line.decode("utf-8")
                except UnicodeDecodeError:
                    parse_errors.append(("malformed-utf8", f"line {line_number} is not valid UTF-8"))
                    continue
                try:
                    event = json.loads(raw_text)
                except ValueError as exc:
                    parse_errors.append(("malformed-json", f"malformed JSON at line {line_number}: {exc}"))
                    continue
                if not isinstance(event, dict):
                    parse_errors.append(("malformed-event", f"line {line_number} is not an event object"))
                    continue
                events.append((line_number, event))
    except OSError as exc:
        gap(gaps, "unreadable-stream", f"{entry['name']}: {exc}", artifact=entry["name"], attempt=attempt)
        return {
            "names": set(), "test_actions": defaultdict(set), "package_terminal": None,
            "failures": [], "valid": False,
        }
    for code, detail in parse_errors:
        gap(gaps, code, f"{entry['name']}: {detail}", artifact=entry["name"], attempt=attempt)
    parsed = _event_actions(
        events, selected_set, package, entry["name"], attempt, gaps, inventory=inventory
    )
    if parse_errors:
        parsed["valid"] = False
    return parsed
def _parse_attempt(attempt_number, candidate, manifest, selected, projection, workflow_info,
                   gaps, measure, seen_artifact_ids, unavailable, attempt_conclusion=None):
    gap_start = len(gaps)
    run = manifest.get("run") if isinstance(manifest.get("run"), dict) else {}
    revisions = manifest.get("revisions") if isinstance(manifest.get("revisions"), dict) else {}
    merge = revisions.get("merge")
    expected_ordinary = projection["discovery"].get("expected_ordinary_packages")
    expected_shard_map = (
        {package: package_shard(package) for package in expected_ordinary}
        if expected_ordinary is not None else None
    )
    jobs = candidate.get("jobs", []) if isinstance(candidate, dict) else []
    artifacts = candidate.get("artifacts", []) if isinstance(candidate, dict) else []
    valid_artifacts, job_by_id, job_by_name, invalid_jobs = _validate_attempt_records(
        manifest, attempt_number, jobs, artifacts, selected, measure, gaps, unavailable, seen_artifact_ids
    )
    state = {
        "attempt": attempt_number,
        "selected": selected,
        "artifact_obs": {},
        "test_actions": defaultdict(set),
        "package_terminals": {},
        "failures": [],
        "job_results": {},
        "job_failures": [],
    }
    # Ordinary shard streams.
    ordinary_streams = {}
    for shard in range(1, 5):
        name = f"backend-test-results-{shard}"
        entry = valid_artifacts.get(name)
        if entry is None:
            continue
        events_path = _artifact_file(entry, f"test-results-{shard}.json", gaps, attempt_number, measure)
        if events_path is None:
            continue
        stream = _parse_ordinary_stream(
            events_path, name, entry, attempt_number, shard, set(expected_ordinary) if expected_ordinary else None,
            expected_shard_map, gaps, measure,
        )
        ordinary_streams[name] = stream
        for failure in stream["failures"]:
            failure["producer"]["artifact_id"] = entry.get("id")
            failure["producer"]["job_id"] = entry["_producer"].get("id")
            failure["producer"]["job_name"] = entry["_producer"].get("name")
        for key, actions in stream["test_actions"].items():
            state["test_actions"][key].update(actions)
        state["artifact_obs"][name] = {
            "valid": stream["valid"],
            "test_actions": stream["test_actions"],
            "package_terminals": {pkg: data["action"] for pkg, data in stream["terminals"].items()},
        }
    # Global consistency of package terminals across ordinary shards.
    all_terminals = defaultdict(list)
    for name, stream in ordinary_streams.items():
        for package, data in stream["terminals"].items():
            all_terminals[package].append((name, data["action"]))
    package_results = {}
    unexplained = set()
    duplicates = set()
    wrong_shards = {
        error[2] for stream in ordinary_streams.values() for error in stream["errors"]
        if error[0] == "wrong-shard" and len(error) > 2
    }
    if expected_shard_map is not None:
        for package, shard in expected_shard_map.items():
            name = f"backend-test-results-{shard}"
            stream = ordinary_streams.get(name)
            if stream is None:
                continue
            if package not in stream["terminals"]:
                # Only flag a missing terminal when the package was not observed
                # in a different stream (that case is already wrong-shard).
                if not any(package in other["terminals"] for other in ordinary_streams.values()):
                    stream["valid"] = False
                    gap(
                        gaps, "missing-terminal",
                        f"{name}: missing terminal for expected package {package}",
                        attempt=attempt_number, artifact=name, package=package,
                    )
    for package, entries in sorted(all_terminals.items()):
        if expected_ordinary is not None and package not in set(expected_ordinary):
            continue
        if len(entries) > 1:
            duplicates.add(package)
            gap(
                gaps, "duplicate-terminal",
                f"package {package} has multiple terminals across streams",
                attempt=attempt_number, package=package,
                terminals=[{"artifact": name, "action": action} for name, action in entries],
            )
            package_results[package] = {"status": "duplicate", "terminal_count": len(entries), "shard": None}
            continue
        name, action = entries[0]
        shard = int(name.rsplit("-", 1)[1])
        no_test = (package in ordinary_streams[name]["no_test"]
                   and package not in ordinary_streams[name]["packages_with_tests"])
        package_errors = ordinary_streams[name]["package_errors"].get(package, set())
        if package in wrong_shards:
            status = "wrong_shard"
        elif action == "fail":
            status = "failure"
        elif package_errors:
            status = "invalid"
        elif action == "pass":
            status = "success"
        elif action == "skip":
            if no_test:
                status = "no_test"
            else:
                status = "skipped"
                unexplained.add(package)
                gap(gaps, "unexplained-skip", f"package {package} skipped without no-test corroboration",
                    attempt=attempt_number, artifact=name, package=package)
        else:
            status = "invalid"
        package_results[package] = {
            "status": status,
            "terminal": action,
            "terminal_count": 1,
            "shard": shard,
            "artifact": name,
            "producer_job_id": valid_artifacts[name]["_producer"].get("id"),
        }
    if expected_ordinary is not None and selected:
        for package, shard in sorted(expected_shard_map.items()):
            if package in package_results:
                continue
            name = f"backend-test-results-{shard}"
            if name in ordinary_streams:
                # Missing terminal was already reported above.
                package_results[package] = {"status": "missing", "shard": shard, "artifact": name}
            else:
                package_results[package] = {"status": "missing", "shard": shard, "artifact": name}
    # Repository cohorts.
    repository, repo_obs, repo_inventories = _parse_repository_attempt(
        valid_artifacts, job_by_id, attempt_number, selected, expected_shard_map, merge, gaps, measure
    )
    state["artifact_obs"].update(repo_obs)
    for mode in ("normal", "postgres"):
        mode_inventories = repo_inventories[mode]
        if mode_inventories:
            first_shard = sorted(mode_inventories)[0]
            reference = mode_inventories[first_shard]
            if all(value == reference for value in mode_inventories.values()) and len(mode_inventories) == 3:
                repository[mode]["inventory"] = reference
                repository[mode]["complete"] = all(
                    repository[mode]["cohorts"][str(shard)]["status"] == "complete" for shard in (1, 2, 3)
                )
            else:
                gap(gaps, "repository-inventory-mismatch",
                    f"{mode} repository cohorts do not share one verified inventory",
                    attempt=attempt_number, mode=mode)
    normal_inventory = repository["normal"].get("inventory")
    postgres_inventory = repository["postgres"].get("inventory")
    if normal_inventory is not None and postgres_inventory is not None and normal_inventory != postgres_inventory:
        gap(gaps, "repository-inventory-mismatch",
            "normal and PostgreSQL cohorts do not share the same repository inventory",
            attempt=attempt_number)
    # Job-level evidence.
    job_results = {}
    job_conclusions = {}
    failures_by_artifact = defaultdict(list)
    for shard in range(1, 5):
        name = f"backend-test-results-{shard}"
        stream = ordinary_streams.get(name)
        if stream:
            failures_by_artifact[name].extend(stream["failures"])
    for mode in ("normal", "postgres"):
        for cohort in repository[mode]["cohorts"].values():
            results = cohort.get("results")
            if results:
                failures_by_artifact[cohort["artifact"]].extend(results.get("failures", []))
    job_artifacts = {}
    for number in range(1, 5):
        job_artifacts[f"Backend Tests ({number}/4)"] = f"backend-test-results-{number}"
    for number in range(1, 4):
        job_artifacts[f"Backend Repository ({number}/3)"] = f"backend-repository-{number}"
        job_artifacts[f"Backend Postgres ({number})"] = f"postgres-repository-{number}"
    if workflow_info is not None:
        expected_jobs = workflow_info["jobs"]
        for expectation in expected_jobs:
            key = expectation["key"]
            if expectation["condition"] == "sidebar" and expectation.get("name") is None:
                prefix = expectation.get("name_prefix", "")
                matches = [
                    job for job in jobs if isinstance(job, dict)
                    and isinstance(job.get("name"), str) and job["name"].startswith(prefix)
                ]
                if not matches:
                    gap(gaps, "missing-job", f"expected sidebar job {prefix!r} is absent",
                        attempt=attempt_number, job_key=key)
                    job_results[key] = {"status": "missing", "conclusion": None, "job_ids": []}
                    continue
                conclusions = {job.get("conclusion") for job in matches}
                if any(job.get("id") in invalid_jobs for job in matches):
                    job_results[key] = {"status": "invalid", "conclusion": None, "job_ids": [j.get("id") for j in matches]}
                    continue
                if conclusions == {"skipped"}:
                    job_results[key] = {
                        "status": "skipped_inapplicable",
                        "conclusion": "skipped",
                        "job_ids": [job.get("id") for job in matches],
                        "names": [job.get("name") for job in matches],
                        "reason": "sidebar_resources predicate false for this diff",
                    }
                else:
                    gap(gaps, "unexpected-job-state",
                        f"sidebar job expected skipped, found {sorted(str(c) for c in conclusions)}",
                        attempt=attempt_number, job_key=key)
                    job_results[key] = {
                        "status": "unexpected", "conclusion": sorted(str(c) for c in conclusions),
                        "job_ids": [job.get("id") for job in matches],
                    }
                continue
            name = expectation["name"]
            matches = [job for job in jobs if isinstance(job, dict) and job.get("name") == name]
            if not matches:
                gap(gaps, "missing-job", f"expected job {name} is absent",
                    attempt=attempt_number, job_key=key, job=name)
                job_results[key] = {"status": "missing", "conclusion": None, "job_ids": []}
                continue
            if len(matches) > 1 or any(job.get("id") in invalid_jobs for job in matches):
                job_results[key] = {"status": "duplicate", "conclusion": None, "job_ids": [j.get("id") for j in matches]}
                continue
            job = matches[0]
            conclusion = job.get("conclusion")
            status = job.get("status")
            if status != "completed":
                gap(gaps, "job-not-completed", f"job {name} status is {status!r}",
                    attempt=attempt_number, job=name)
                job_results[key] = {"status": "missing_proof", "conclusion": conclusion, "job_ids": [job.get("id")]}
            elif conclusion == "success":
                job_results[key] = {"status": "success", "conclusion": conclusion, "job_ids": [job.get("id")]}
            elif conclusion == "failure":
                job_results[key] = {"status": "failure", "conclusion": conclusion, "job_ids": [job.get("id")]}
            elif conclusion == "skipped":
                gap(gaps, "unexpected-skip", f"job {name} was skipped without a matching predicate",
                    attempt=attempt_number, job=name)
                job_results[key] = {"status": "unexpected_skip", "conclusion": conclusion, "job_ids": [job.get("id")]}
            elif conclusion in ("cancelled", "timed_out", "action_required", "startup_failure", "neutral", "stale"):
                gap(gaps, "job-not-completed", f"job {name} concluded {conclusion}",
                    attempt=attempt_number, job=name, conclusion=conclusion)
                job_results[key] = {"status": "missing_proof", "conclusion": conclusion, "job_ids": [job.get("id")]}
            else:
                gap(gaps, "job-not-completed", f"job {name} has unknown conclusion {conclusion!r}",
                    attempt=attempt_number, job=name)
                job_results[key] = {"status": "missing_proof", "conclusion": conclusion, "job_ids": [job.get("id")]}
    job_failures = []

    def add_job_failure(name, job_id=None):
        job_failures.append({
            "attempt": attempt_number,
            "producer": {
                "artifact": None, "artifact_id": None,
                "job_id": job_id, "job_name": name,
            },
            "stream": "job",
            "line": None,
            "order": 0,
            "kind": "job",
            "package": None,
            "test": None,
            "job": name,
            "source_verified": True,
        })

    for name, entries in sorted(job_by_name.items()):
        valid_entries = [job for job in entries if job.get("id") not in invalid_jobs]
        if len(valid_entries) == 1:
            job = valid_entries[0]
            conclusion = job.get("conclusion")
            job_conclusions[name] = {"conclusion": conclusion, "status": job.get("status")}
            mapped_artifact = job_artifacts.get(name)
            if conclusion == "failure":
                if mapped_artifact:
                    if not failures_by_artifact.get(mapped_artifact):
                        gap(gaps, "missing-failure-evidence",
                            f"job {name} failed without recorded failures in {mapped_artifact}",
                            attempt=attempt_number, job=name, artifact=mapped_artifact)
                        add_job_failure(name, job.get("id"))
                elif name == "Run Backend Tests":
                    pass
                elif name == "Detect relevant changes":
                    gap(gaps, "missing-failure-evidence",
                        f"job {name} failed without recorded failure evidence",
                        attempt=attempt_number, job=name)
                    add_job_failure(name, job.get("id"))
                else:
                    add_job_failure(name, job.get("id"))
            elif conclusion == "success" and mapped_artifact and failures_by_artifact.get(mapped_artifact):
                gap(gaps, "job-evidence-mismatch",
                    f"job {name} succeeded while {mapped_artifact} records failures",
                    attempt=attempt_number, job=name, artifact=mapped_artifact)
    base_failures = []
    for shard in range(1, 5):
        stream = ordinary_streams.get(f"backend-test-results-{shard}")
        if stream:
            base_failures.extend(stream["failures"])
    base_failures.extend(repository["normal"]["failures"])
    base_failures.extend(repository["postgres"]["failures"])
    if workflow_info is not None:
        gate_key = next(
            (key for key in job_results if key.endswith(":Run Backend Tests") or key == "Run Backend Tests"),
            None,
        )
        gate_result = job_results.get(gate_key) if gate_key else None
        other_bad = [
            key for key, result in job_results.items()
            if key != gate_key and result.get("status") not in ("success", "skipped_inapplicable")
        ]
        if gate_result is not None:
            gate_job = next((job for job in job_by_name.get("Run Backend Tests", [])
                             if job.get("id") not in invalid_jobs), None)
            if gate_result.get("status") == "success" and other_bad:
                gap(gaps, "gate-inconsistency",
                    "Run Backend Tests succeeded while required jobs are not successful",
                    attempt=attempt_number, failed_jobs=other_bad)
            elif gate_result.get("status") == "failure" and not (base_failures or job_failures):
                gap(gaps, "missing-failure-evidence",
                    "Run Backend Tests failed without any recorded failure evidence",
                    attempt=attempt_number, job="Run Backend Tests")
                add_job_failure("Run Backend Tests", gate_job.get("id") if gate_job else None)
    run_conclusion = attempt_conclusion if attempt_conclusion is not None else run.get("conclusion")
    total_failures_so_far = base_failures or job_failures
    if run_conclusion == "failure":
        if not total_failures_so_far:
            gap(gaps, "missing-failure-evidence",
                "run conclusion is failure without any recorded failure evidence",
                attempt=attempt_number)
            job_failures.append({
                "attempt": attempt_number,
                "producer": {"artifact": None, "artifact_id": None, "job_id": None, "job_name": "run"},
                "stream": "run",
                "line": None,
                "order": 0,
                "kind": "run",
                "package": None,
                "test": None,
                "job": None,
                "source_verified": True,
            })
    elif run_conclusion == "success":
        if total_failures_so_far:
            gap(gaps, "run-conclusion-mismatch",
                "run conclusion is success while failure evidence exists",
                attempt=attempt_number)
    elif run_conclusion is not None:
        gap(gaps, "run-not-completed", f"run conclusion is {run_conclusion!r}",
            attempt=attempt_number)
    attempt_failures = base_failures + job_failures
    for index, failure in enumerate(attempt_failures):
        failure["order"] = index
    state["failures"] = attempt_failures
    state["job_results"] = job_results
    state["job_conclusions"] = job_conclusions
    state["ordinary"] = {
        "expected_packages": len(expected_ordinary) if expected_ordinary is not None else None,
        "package_results": package_results,
        "failures": [failure for stream in ordinary_streams.values() for failure in stream["failures"]],
        "no_test_packages": sorted(pkg for pkg, data in package_results.items() if data["status"] == "no_test"),
        "stream_status": {
            name: {
                "events": stream["events"],
                "valid": stream["valid"],
                "packages": len(stream["terminals"]),
                "failures": len(stream["failures"]),
            }
            for name, stream in sorted(ordinary_streams.items())
        },
    }
    state["repository"] = repository
    return state


def _attempt_job_metadata(meta):
    """Check optional job count/list metadata for internal consistency."""
    detail = None
    has_count = "job_count" in meta
    job_count = meta.get("job_count")
    if has_count and (type(job_count) is not int or job_count < 0):
        detail = "job_count must be a non-negative integer"
    has_ids = "job_ids" in meta or "jobs" in meta
    ids_value = meta.get("job_ids") if "job_ids" in meta else meta.get("jobs")
    if "job_ids" in meta and "jobs" in meta:
        if meta.get("job_ids") != meta.get("jobs"):
            detail = detail or "job_ids and jobs disagree"
    if has_ids:
        if (not isinstance(ids_value, list)
                or not all(type(item) is int for item in ids_value)
                or len(set(ids_value)) != len(ids_value)):
            detail = detail or "job_ids must be a unique list of integers"
        elif detail is None and has_count and isinstance(job_count, int) and len(ids_value) != job_count:
            detail = f"job_count {job_count} contradicts {len(ids_value)} job_ids"
    no_jobs = False
    if detail is None:
        if has_count and job_count == 0:
            no_jobs = True
        if has_ids and isinstance(ids_value, list) and len(ids_value) == 0:
            no_jobs = True
        if has_count and isinstance(job_count, int) and job_count > 0:
            no_jobs = False
        if has_ids and isinstance(ids_value, list) and len(ids_value) > 0:
            no_jobs = False
    return {
        "consistent": detail is None,
        "detail": detail,
        "no_jobs": no_jobs,
        "job_count": job_count if has_count and type(job_count) is int else None,
        "job_ids": ids_value if has_ids and isinstance(ids_value, list) else None,
    }


def _job_outcomes(job_results):
    outcomes = {"success": 0, "failure": 0, "skip": 0, "missing_proof": 0, "justified_inapplicable": 0}
    for result in job_results.values():
        status = result.get("status")
        if status == "success":
            outcomes["success"] += 1
        elif status == "failure":
            outcomes["failure"] += 1
        elif status == "skipped_inapplicable":
            outcomes["justified_inapplicable"] += 1
        elif status == "unexpected_skip":
            outcomes["skip"] += 1
        else:
            outcomes["missing_proof"] += 1
    return outcomes


def reconcile_evidence(manifest, context, projection, diff_info, workflow_info, measure, gaps):
    """Reconcile selected attempt and retry history against the projection."""
    unavailable = []
    run = manifest.get("run") if isinstance(manifest.get("run"), dict) else {}
    revisions = manifest.get("revisions") if isinstance(manifest.get("revisions"), dict) else {}
    head_sha = revisions.get("head")
    run_id = run.get("id")
    selected_attempt = run.get("attempt")
    if not isinstance(run_id, int) or not isinstance(selected_attempt, int) or selected_attempt < 1:
        gap(gaps, "attempt-invalid", "run id and selected attempt must be integers")
        selected_attempt = selected_attempt if isinstance(selected_attempt, int) else 1
    if run.get("head_sha") != head_sha:
        gap(gaps, "revision-mismatch", "run head SHA does not match the verified PR head")
    workflow_manifest = manifest.get("workflow") if isinstance(manifest.get("workflow"), dict) else {}
    expected_wf_path = workflow_manifest.get("path", ".github/workflows/backend-tests.yml")
    if run.get("path") != expected_wf_path:
        gap(gaps, "revision-mismatch", "run workflow path does not match the verified workflow")
    attempts_meta = {}
    raw_attempts = run.get("attempts")
    if not isinstance(raw_attempts, list) or not raw_attempts:
        gap(gaps, "attempt-invalid", "run must record attempt metadata")
        raw_attempts = []
    for item in raw_attempts:
        if not isinstance(item, dict) or not isinstance(item.get("attempt"), int):
            gap(gaps, "attempt-invalid", "attempt metadata record is malformed")
            continue
        number = item["attempt"]
        if number in attempts_meta:
            gap(gaps, "ambiguous-attempt", f"attempt {number} is recorded more than once", attempt=number)
            continue
        attempts_meta[number] = item
        if item.get("head_sha") not in (None, head_sha):
            gap(gaps, "stale-retry", f"attempt {number} belongs to another head revision", attempt=number)
        if item.get("event") not in (None, "pull_request"):
            gap(gaps, "stale-retry", f"attempt {number} has another event identity", attempt=number)
        job_meta = _attempt_job_metadata(item)
        if not job_meta["consistent"]:
            gap(gaps, "inconsistent-attempt-metadata",
                f"attempt {number} job metadata is inconsistent: {job_meta['detail']}", attempt=number)
        if item.get("conclusion") is None:
            gap(gaps, "missing-conclusion", f"attempt {number} has no conclusion metadata", attempt=number)
        if number != selected_attempt and item.get("status") != "completed":
            gap(gaps, "attempt-not-completed", f"attempt {number} status is {item.get('status')!r}", attempt=number)
    for number in range(1, selected_attempt):
        if number not in attempts_meta:
            gap(gaps, "missing-attempt-metadata",
                f"attempt {number} metadata is missing before selected attempt {selected_attempt}",
                attempt=number)
    for number in attempts_meta:
        if number > selected_attempt:
            gap(gaps, "ambiguous-history",
                f"attempt {number} metadata is later than selected attempt {selected_attempt}",
                attempt=number)
    if run.get("conclusion") is None:
        gap(gaps, "missing-conclusion", "run has no conclusion metadata")
    elif run.get("conclusion") not in ("success", "failure"):
        gap(gaps, "unsupported-attempt", f"run conclusion {run.get('conclusion')!r} is not terminal success or failure")
    if selected_attempt not in attempts_meta:
        gap(gaps, "unverified-attempt", f"selected attempt {selected_attempt} has no verified metadata",
            attempt=selected_attempt)
    else:
        selected_meta = attempts_meta[selected_attempt]
        if selected_meta.get("conclusion") is None:
            gap(gaps, "missing-conclusion", f"selected attempt {selected_attempt} has no conclusion metadata",
                attempt=selected_attempt)
        elif selected_meta.get("conclusion") not in ("success", "failure"):
            gap(gaps, "unsupported-attempt",
                f"selected attempt {selected_attempt} conclusion {selected_meta.get('conclusion')!r} is not supported",
                attempt=selected_attempt)
        if run.get("conclusion") and selected_meta.get("conclusion") and selected_meta.get("conclusion") != run.get("conclusion"):
            gap(gaps, "inconsistent-attempt", "selected attempt conclusion differs from run metadata",
                attempt=selected_attempt)
        if selected_meta.get("status") != "completed":
            gap(gaps, "run-incomplete", f"selected attempt status is {selected_meta.get('status')!r}")
        selected_meta_jobs = _attempt_job_metadata(selected_meta)
        if selected_meta_jobs["consistent"]:
            selected_jobs = manifest.get("jobs", [])
            if isinstance(selected_jobs, list):
                selected_ids = {
                    job.get("id") for job in selected_jobs if isinstance(job, dict)
                }
                if (selected_meta_jobs["job_count"] is not None
                        and selected_meta_jobs["job_count"] != len(selected_jobs)):
                    gap(gaps, "inconsistent-attempt-metadata",
                        "selected attempt job_count contradicts recorded jobs",
                        attempt=selected_attempt)
                if (selected_meta_jobs["job_ids"] is not None
                        and set(selected_meta_jobs["job_ids"]) != selected_ids):
                    gap(gaps, "inconsistent-attempt-metadata",
                        "selected attempt job_ids contradict recorded jobs",
                        attempt=selected_attempt)
    if run.get("status") != "completed":
        gap(gaps, "run-incomplete", f"run status is {run.get('status')!r}")
    if run.get("event") not in (None, "pull_request"):
        gap(gaps, "revision-mismatch", "run event is not a pull request")
    selected_record = {"attempt": selected_attempt, "jobs": manifest.get("jobs", []), "artifacts": manifest.get("artifacts", [])}
    if projection.get("discovery", {}).get("expected_ordinary_packages") is None:
        gap(gaps, "missing-expected-inventory",
            "ordinary package owners could not be discovered from the verified merge tree")
    history = manifest.get("history", [])
    if history is None:
        history = []
    if not isinstance(history, list):
        gap(gaps, "attempt-invalid", "history must be a list")
        history = []
    seen_artifact_ids = set()
    candidate_attempts = []
    for item in history:
        if not isinstance(item, dict) or not isinstance(item.get("attempt"), int):
            gap(gaps, "attempt-invalid", "history attempt record is malformed")
            continue
        number = item["attempt"]
        if number in {entry["attempt"] for entry in candidate_attempts} or number == selected_attempt:
            gap(gaps, "ambiguous-attempt", f"history attempt {number} is duplicated or selected",
                attempt=number)
            continue
        if number >= selected_attempt:
            gap(gaps, "ambiguous-history", f"history attempt {number} is not earlier than selected attempt",
                attempt=number)
            continue
        meta = attempts_meta.get(number)
        if meta is None:
            gap(gaps, "unverified-attempt", f"history attempt {number} has no verified run metadata",
                attempt=number)
            continue
        if meta.get("head_sha") not in (None, head_sha) or meta.get("event") not in (None, "pull_request"):
            gap(gaps, "stale-retry", f"history attempt {number} does not match the tested revision",
                attempt=number)
            continue
        if item.get("head_sha") not in (None, head_sha):
            gap(gaps, "stale-retry", f"history attempt {number} records another head SHA", attempt=number)
            continue
        candidate_attempts.append(item)
    processed_history = {item["attempt"] for item in candidate_attempts}
    raw_history_numbers = {
        item.get("attempt") for item in history if isinstance(item, dict) and isinstance(item.get("attempt"), int)
    }
    accounted_no_job = []
    for number, meta in sorted(attempts_meta.items()):
        if number >= selected_attempt:
            continue
        conclusion = meta.get("conclusion")
        job_meta = _attempt_job_metadata(meta)
        history_item = next(
            (item for item in candidate_attempts if item["attempt"] == number),
            None,
        )
        if conclusion is None:
            if history_item is not None:
                jobs_value = history_item.get("jobs")
                if not isinstance(jobs_value, list) or not jobs_value:
                    gap(gaps, "missing-attempt-evidence",
                        f"prior attempt {number} has no recorded jobs", attempt=number)
            continue
        if conclusion not in ("success", "failure", "action_required"):
            gap(gaps, "unsupported-attempt",
                f"prior attempt {number} conclusion {conclusion!r} is not supported", attempt=number)
            if history_item is not None:
                jobs_value = history_item.get("jobs")
                if not isinstance(jobs_value, list) or not jobs_value:
                    gap(gaps, "missing-attempt-evidence",
                        f"prior attempt {number} has no recorded jobs", attempt=number)
            continue
        if conclusion == "action_required":
            evidence_ok = True
            if history_item is not None:
                jobs_value = history_item.get("jobs")
                artifacts_value = history_item.get("artifacts")
                if (not isinstance(jobs_value, list) or jobs_value
                        or not isinstance(artifacts_value, list) or artifacts_value):
                    gap(gaps, "inconsistent-attempt-metadata",
                        f"prior attempt {number} action_required history must be empty",
                        attempt=number)
                    evidence_ok = False
            if job_meta["consistent"] and job_meta["no_jobs"] and evidence_ok:
                accounted_no_job.append({
                    "attempt": number,
                    "conclusion": "action_required",
                    "job_count": 0,
                })
            elif job_meta["consistent"]:
                gap(gaps, "unaccounted-attempt",
                    f"prior attempt {number} action_required is not a verified zero-job hold",
                    attempt=number)
            continue
        if history_item is None:
            if number not in raw_history_numbers:
                gap(gaps, "unaccounted-attempt",
                    f"prior attempt {number} is not accounted by history or a verified no-job action_required gate",
                    attempt=number, conclusion=conclusion)
            continue
        jobs_value = history_item.get("jobs")
        artifacts_value = history_item.get("artifacts")
        if not isinstance(jobs_value, list) or not jobs_value:
            gap(gaps, "missing-attempt-evidence",
                f"prior attempt {number} has no recorded jobs", attempt=number)
        else:
            if job_meta["consistent"]:
                if job_meta["job_count"] is not None and job_meta["job_count"] != len(jobs_value):
                    gap(gaps, "inconsistent-attempt-metadata",
                        f"prior attempt {number} job_count contradicts recorded jobs", attempt=number)
                if job_meta["job_ids"] is not None:
                    actual_ids = {
                        job.get("id") for job in jobs_value if isinstance(job, dict)
                    }
                    if set(job_meta["job_ids"]) != actual_ids:
                        gap(gaps, "inconsistent-attempt-metadata",
                            f"prior attempt {number} job_ids contradict recorded jobs", attempt=number)
        if not isinstance(artifacts_value, list):
            gap(gaps, "attempt-invalid",
                f"prior attempt {number} artifacts must be a list", attempt=number)
        elif not artifacts_value:
            gap(gaps, "missing-attempt-evidence",
                f"prior attempt {number} has no recorded artifacts", attempt=number)
    verified_no_job_numbers = {entry["attempt"] for entry in accounted_no_job}
    attempts_to_process = sorted(
        (item for item in candidate_attempts if item["attempt"] not in verified_no_job_numbers),
        key=lambda item: item["attempt"],
    )
    attempts_to_process.append(selected_record)
    states = []
    for item in attempts_to_process:
        attempt_number = item["attempt"]
        is_selected = attempt_number == selected_attempt
        if not is_selected and attempt_number not in attempts_meta:
            continue
        meta = attempts_meta.get(attempt_number, {})
        attempt_conclusion = run.get("conclusion") if is_selected else meta.get("conclusion")
        state = _parse_attempt(
            attempt_number, item, manifest, is_selected, projection, workflow_info,
            gaps, measure, seen_artifact_ids, unavailable, attempt_conclusion,
        )
        states.append(state)
    for state in states:
        if state["selected"]:
            continue
        meta = attempts_meta.get(state["attempt"], {})
        conclusion = meta.get("conclusion")
        abnormal_jobs = [
            name for name, result in state["job_conclusions"].items()
            if result.get("conclusion") not in ("success", "skipped", None)
        ]
        if conclusion == "failure" and not state["failures"]:
            gap(gaps, "missing-failure-evidence",
                f"prior attempt {state['attempt']} concluded failure without recorded failure evidence",
                attempt=state["attempt"])
        elif conclusion == "success" and (state["failures"] or abnormal_jobs):
            gap(gaps, "attempt-conclusion-mismatch",
                f"prior attempt {state['attempt']} concluded success with recorded failures",
                attempt=state["attempt"])
    selected_state = next((state for state in states if state["selected"]), None)
    # Join retries by verified producer, attempt and original identity.
    all_failures = []
    for state in states:
        all_failures.extend(state["failures"])
    all_failures.sort(key=lambda item: (item["attempt"], item["order"], item["kind"], item["package"] or "", item["test"] or ""))
    proposed = set(projection.get("proposed_ordinary_packages", []))
    full = projection.get("mode") == "full"
    for failure in all_failures:
        recovered_attempt = None
        verified_later = False
        for later in states:
            if later["attempt"] <= failure["attempt"]:
                continue
            if failure["kind"] == "job":
                result = later.get("job_conclusions", {}).get(failure.get("job"))
                if result:
                    verified_later = True
                    if result.get("conclusion") == "success":
                        recovered_attempt = later["attempt"]
                        break
                continue
            observation = later["artifact_obs"].get(failure["producer"]["artifact"])
            if not observation or not observation.get("valid"):
                continue
            if failure["kind"] in ("test", "subtest"):
                actions = observation["test_actions"].get((failure["package"], failure["test"]))
                if actions:
                    verified_later = True
                    if "pass" in actions:
                        recovered_attempt = later["attempt"]
                        break
            elif failure["kind"] in ("package", "build"):
                terminal = observation["package_terminals"].get(failure["package"])
                if terminal:
                    verified_later = True
                    if terminal == "pass":
                        recovered_attempt = later["attempt"]
                        break
        failure["recovered"] = recovered_attempt is not None
        if recovered_attempt is not None:
            failure["recovered_in_attempt"] = recovered_attempt
        if full or failure["kind"] == "job" or failure["package"] == SQLITE_PACKAGE or failure["package"] is None:
            failure["outside_proposal"] = False
        else:
            failure["outside_proposal"] = failure["package"] not in proposed
        failure["retained"] = not failure["recovered"]
        if (not failure["recovered"] and not verified_later
                and failure["attempt"] != selected_attempt):
            gap(gaps, "unverified-retry",
                f"failure from attempt {failure['attempt']} has no verified outcome in a later attempt",
                attempt=failure["attempt"], package=failure["package"], test=failure["test"])
    misses = [failure for failure in all_failures if failure["outside_proposal"]]
    retained_failures = [failure for failure in all_failures if failure["retained"]]
    recovered_failures = [failure for failure in all_failures if failure["recovered"]]
    # Outcomes for the selected attempt.
    if selected_state is None:
        ordinary_outcomes = {"success": 0, "failure": 0, "skip": 0, "missing_proof": 0, "justified_inapplicable": 0}
        repo_outcomes = {"success": 0, "failure": 0, "skip": 0, "missing_proof": 0, "justified_inapplicable": 0}
        job_outcomes = {"success": 0, "failure": 0, "skip": 0, "missing_proof": 0, "justified_inapplicable": 0}
        ordinary = {"package_results": {}, "stream_status": {}, "no_test_packages": []}
        repository = {"normal": {"cohorts": {}, "inventory": None, "complete": False, "failures": []},
                      "postgres": {"cohorts": {}, "inventory": None, "complete": False, "failures": []}}
        job_results = {}
    else:
        ordinary = selected_state["ordinary"]
        ordinary_outcomes = {"success": 0, "failure": 0, "skip": 0, "missing_proof": 0, "justified_inapplicable": 0}
        for data in ordinary["package_results"].values():
            status = data["status"]
            if status == "success":
                ordinary_outcomes["success"] += 1
            elif status == "failure":
                ordinary_outcomes["failure"] += 1
            elif status == "skipped":
                ordinary_outcomes["skip"] += 1
            elif status == "no_test":
                ordinary_outcomes["justified_inapplicable"] += 1
            else:
                ordinary_outcomes["missing_proof"] += 1
        repository = selected_state["repository"]
        repo_outcomes = {"success": 0, "failure": 0, "skip": 0, "missing_proof": 0, "justified_inapplicable": 0}
        for mode in ("normal", "postgres"):
            for cohort in repository[mode]["cohorts"].values():
                results = cohort.get("results")
                seen_top_level = set()
                if results:
                    for item in results["test_actions"]:
                        test = item["test"]
                        if "/" in test:
                            continue
                        seen_top_level.add((item["package"], test))
                        actions = set(item["actions"])
                        if "fail" in actions:
                            repo_outcomes["failure"] += 1
                        elif "pass" in actions:
                            repo_outcomes["success"] += 1
                        elif "skip" in actions:
                            repo_outcomes["skip"] += 1
                        else:
                            repo_outcomes["missing_proof"] += 1
                expected = cohort.get("selected_size")
                if isinstance(expected, int):
                    repo_outcomes["missing_proof"] += max(0, expected - len(seen_top_level))
        job_results = selected_state["job_results"]
        job_outcomes = _job_outcomes(job_results)
    complete = not gaps
    eligible = complete and not misses and not retained_failures
    narrowing_supported = eligible and projection.get("mode") == "selected"
    evidence = {
        "ordinary": ordinary,
        "repository": repository,
        "jobs": job_results,
        "outcomes": {
            "ordinary_packages": ordinary_outcomes,
            "repository_tests": repo_outcomes,
            "jobs": job_outcomes,
        },
        "attempts": {
            "selected": selected_attempt,
            "evaluated": [state["attempt"] for state in states],
            "history": [state["attempt"] for state in states if not state["selected"]],
            "verified_no_job": accounted_no_job,
        },
    }
    return {
        "evidence": evidence,
        "failures": all_failures,
        "misses": misses,
        "retained_failures": retained_failures,
        "recovered_failures": recovered_failures,
        "complete": complete,
        "eligible": eligible,
        "narrowing_supported": narrowing_supported,
        "unavailable_inputs": sorted(unavailable, key=lambda item: (item.get("artifact", ""), item.get("reason", ""))),
    }


def analyze(manifest, base_dir="."):
    """Run the complete offline evaluation and return the report dictionary."""
    measure = Measure()
    measure.start_monitoring()
    gaps = []
    base_dir = Path(base_dir)
    if not isinstance(manifest, dict):
        gap(gaps, "manifest-invalid", "manifest must be a JSON object")
        manifest = {}
    else:
        manifest = dict(manifest)
    manifest["_base_dir"] = str(base_dir)
    with measure.stage("verify"):
        context = verify_manifest(manifest, base_dir, measure, gaps)
    with measure.stage("diff"):
        diff_info = build_diff(manifest, context, gaps)
    with measure.stage("discovery"):
        discovery = discover(manifest, context, measure)
    with measure.stage("projection"):
        projection = evaluate_projection(manifest, context, diff_info, discovery, measure)
    workflow_info = None
    if context.get("workflow") is not None:
        try:
            workflow_info = expand_workflow_jobs(
                context["workflow"], [record["path"] for record in diff_info["records"]]
            )
        except ValueError as exc:
            gap(gaps, "workflow-unverified", f"historical workflow jobs cannot be expanded: {exc}")
    with measure.stage("reconciliation"):
        reconciled = reconcile_evidence(
            manifest, context, projection, diff_info, workflow_info, measure, gaps
        )
    with measure.stage("report"):
        pr = manifest.get("pr") if isinstance(manifest.get("pr"), dict) else {}
        run = manifest.get("run") if isinstance(manifest.get("run"), dict) else {}
        revisions = manifest.get("revisions") if isinstance(manifest.get("revisions"), dict) else {}
        report = {
            "version": 1,
            "sample": {
                "repository": manifest.get("repository"),
                "pr": {
                    "number": pr.get("number"),
                    "draft": pr.get("draft"),
                    "state": pr.get("state"),
                    "event": pr.get("event", run.get("event")),
                },
                "run": {
                    "id": run.get("id"),
                    "attempt": run.get("attempt"),
                    "head_sha": run.get("head_sha"),
                    "event": run.get("event"),
                    "conclusion": run.get("conclusion"),
                    "status": run.get("status"),
                    "attempts": run.get("attempts", []),
                },
                "revisions": {
                    "base": revisions.get("base"),
                    "head": revisions.get("head"),
                    "merge": revisions.get("merge"),
                    "trees": context.get("trees", {}),
                    "revision_verified": context.get("revision_verified", False),
                    "checkout_verified": context.get("checkout_verified", False),
                    "sqlite_source_verified": context.get("sqlite_verified", False),
                    "sqlite_source": context.get("sqlite_source"),
                },
                "workflow": {
                    "path": context.get("workflow_path"),
                    "sha256": context.get("workflow_sha256"),
                    "repository_test_shard_sha256": context.get("repository_script_sha256"),
                    "verified": context.get("workflow_verified", False),
                    "repository_rules_verified": context.get("repository_rules_verified", False),
                },
                "toolchain": manifest.get("toolchain", {}),
            },
            "projection": projection,
            "outcomes": reconciled["evidence"]["outcomes"],
            "evidence": reconciled["evidence"],
            "failures": reconciled["failures"],
            "misses": reconciled["misses"],
            "retained_failures": reconciled["retained_failures"],
            "recovered_failures": reconciled["recovered_failures"],
            "gaps": gaps,
            "unavailable_inputs": reconciled["unavailable_inputs"],
            "complete": reconciled["complete"],
            "eligible": reconciled["eligible"],
            "narrowing_supported": reconciled["narrowing_supported"],
        }
    report["resources"] = measure.finish(manifest)
    return report


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args(argv)
    try:
        manifest = load_json(args.manifest)
    except (OSError, ValueError) as exc:
        print(f"go-package-impact: cannot read manifest: {exc}", file=sys.stderr)
        return 2
    report = analyze(manifest, args.manifest.resolve().parent)
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    sys.exit(main())
