#!/usr/bin/env python3
"""On-demand Go build and test cost diagnostics.

This tool is deliberately opt-in and read-only with respect to the live checkout
and shared caches. It snapshots one trusted Git revision into owner-only scratch,
runs a bounded serial matrix with private GOCACHE/GOTMPDIR/output directories,
and writes only allowlisted, sanitized metadata to the baseline report. Raw
traces, logs, patches and partial observations stay in the private run directory.

The protocol and exclusions live in:
  docs/specs/platform/system-design/go-build-diagnostics.md
"""

from __future__ import annotations

import argparse
import dataclasses
import datetime as _dt
import difflib
import errno
import fcntl
import hashlib
import importlib.util
import io
import json
import math
import os
import platform
import posixpath
import re
import secrets
import shlex
import shutil
import signal
import stat
import subprocess
import sys
import tarfile
import tempfile
import time
import uuid
from pathlib import Path
from typing import Any, Callable, Iterable, Sequence

SCRIPT_PATH = Path(__file__).resolve()
SCRIPT_DIR = SCRIPT_PATH.parent
REPO_ROOT = SCRIPT_DIR.parent

MARKER_NAME = ".kandev-go-diag-owner"
MARKER_VERSION = "kandev-go-diag-v1"
RUN_ID_PATTERN = re.compile(r"^[0-9a-f]{32}$")
TRACE_TRIAL_PATTERN = re.compile(r"^[A-Za-z0-9_.-]+$")
ANSI_ESCAPE = re.compile(r"\x1b\[[0-9;]*[A-Za-z]")

PACKAGE_SPECS: list[dict[str, Any]] = [
    {
        "id": "orchestrator",
        "import_path": "github.com/kandev/kandev/internal/orchestrator",
        "relative": "internal/orchestrator",
        "test": "TestReplayFixtureEvidenceLayer",
        "test_file": "apps/backend/internal/orchestrator/replay_fixture_evidence_test.go",
        "production_file": "apps/backend/internal/orchestrator/service.go",
    },
    {
        "id": "agent-runtime-lifecycle",
        "import_path": "github.com/kandev/kandev/internal/agent/runtime/lifecycle",
        "relative": "internal/agent/runtime/lifecycle",
        "test": "TestProcessActivityKind",
        "test_file": "apps/backend/internal/agent/runtime/lifecycle/activity_test.go",
        "production_file": "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    },
    {
        "id": "task-repository-sqlite",
        "import_path": "github.com/kandev/kandev/internal/task/repository/sqlite",
        "relative": "internal/task/repository/sqlite",
        "test": "TestUnconfirmedPostSplitsSurroundingText",
        "test_file": "apps/backend/internal/task/repository/sqlite/agent_delivery_posted_boundary_test.go",
        "production_file": "apps/backend/internal/task/repository/sqlite/admitted_grade.go",
    },
    {
        "id": "task-service",
        "import_path": "github.com/kandev/kandev/internal/task/service",
        "relative": "internal/task/service",
        "test": "TestValidateAttachmentSizeAcceptsExact100MiB",
        "test_file": "apps/backend/internal/task/service/attachment_service_test.go",
        "production_file": "apps/backend/internal/task/service/service.go",
    },
]

FIXTURE_SPECS: list[dict[str, Any]] = [
    {
        "id": "delivery",
        "target": "build-e2e-delivery-fixture",
        "output": "e2e-delivery-fixture",
        "expected_test": "TestDeliveryRecordRecoveryFixture",
        "recipe_unix": "go test -c -trimpath -tags fts5 -o <output> ./internal/agent/runtime/lifecycle",
        "recipe_windows": "go test -c -trimpath -tags fts5 -o <output> ./internal/agent/runtime/lifecycle",
        "recipe_branch_unix": "full-lifecycle-package",
        "recipe_branch_windows": "full-lifecycle-package",
    },
    {
        "id": "send-now",
        "target": "build-e2e-send-now-fixture",
        "output": "e2e-send-now-fixture",
        "expected_test": "TestSendNowNotDeliveredFixture",
        "recipe_unix": (
            "go list -tags fts5 -f '{{range .GoFiles}}...{{end}}' ./internal/orchestrator; "
            "go test -c -trimpath -tags fts5 -o <output> <production files> "
            "./internal/orchestrator/goleak_test.go "
            "./internal/orchestrator/e2e_send_now_not_delivered_fixture_test.go"
        ),
        "recipe_windows": (
            "go test -c -trimpath -tags fts5 -o <output> ./internal/orchestrator"
        ),
        "recipe_branch_unix": "unix-file-list",
        "recipe_branch_windows": "native-windows-package",
    },
]

CONDITIONS = ("cold", "warm", "unchanged", "production_edit", "test_edit")

REQUIRED_INPUTS: tuple[str, ...] = (
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/Makefile",
    "pluginsdk/go.mod",
    "pluginsdk/go.sum",
    "apps/backend/internal/webapp/embedded/generated/keep.txt",
    "apps/backend/internal/externalagent/apiv1/contract.gen.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go",
    "apps/backend/internal/agent/runtime/lifecycle/e2e_delivery_record_fixture_test.go",
    "apps/backend/internal/orchestrator/e2e_send_now_not_delivered_fixture_test.go",
    "apps/backend/internal/orchestrator/goleak_test.go",
)

OBSERVER_C_SOURCE = r"""
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <libgen.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

static long long now_ns(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (long long)ts.tv_sec * 1000000000LL + ts.tv_nsec;
}

static const char *find_arg(int argc, char **argv, const char *flag) {
    size_t len = strlen(flag);
    for (int i = 2; i < argc; i++) {
        if (strcmp(argv[i], flag) == 0 && i + 1 < argc) return argv[i + 1];
        if (strncmp(argv[i], flag, len) == 0 && argv[i][len] == '=') return argv[i] + len + 1;
    }
    return "";
}

static int contains_arg(int argc, char **argv, const char *needle) {
    for (int i = 2; i < argc; i++) {
        if (strstr(argv[i], needle) != NULL) return 1;
    }
    return 0;
}

static void write_escaped(FILE *stream, const char *value) {
    fputc('"', stream);
    for (const unsigned char *p = (const unsigned char *)value; *p; p++) {
        if (*p == '"' || *p == '\\') {
            fputc('\\', stream);
            fputc(*p, stream);
        } else if (*p < 0x20 || *p == 0x7f) {
            fprintf(stream, "\\u%04x", *p);
        } else {
            fputc(*p, stream);
        }
    }
    fputc('"', stream);
}

static void emit_event(const char *path, const char *tool, const char *import_path,
                       const char *hint, const char *output, int probe,
                       long long start_ns, long long end_ns, int exit_code,
                       int inner_used) {
    char line[4096];
    FILE *stream = fmemopen(line, sizeof(line) - 1, "w");
    if (!stream) return;
    const char *trial = getenv("KANDEV_GO_DIAG_TRIAL");
    if (!trial) trial = "";
    fprintf(stream, "{\"trial\":");
    write_escaped(stream, trial);
    fprintf(stream, ",\"tool\":");
    write_escaped(stream, tool);
    fprintf(stream, ",\"import_path\":");
    write_escaped(stream, import_path);
    fprintf(stream, ",\"hint\":");
    write_escaped(stream, hint);
    fprintf(stream, ",\"output\":");
    write_escaped(stream, output);
    const char *goos = getenv("GOOS");
    if (!goos) goos = "";
    const char *goarch = getenv("GOARCH");
    if (!goarch) goarch = "";
    const char *cgo_enabled = getenv("CGO_ENABLED");
    if (!cgo_enabled) cgo_enabled = "";
    fprintf(stream, ",\"goos\":");
    write_escaped(stream, goos);
    fprintf(stream, ",\"goarch\":");
    write_escaped(stream, goarch);
    fprintf(stream, ",\"cgo_enabled\":");
    write_escaped(stream, cgo_enabled);
    fprintf(stream, ",\"probe\":%s,\"inner_used\":%s,\"pid\":%d,\"start_ns\":%lld,"
                    "\"end_ns\":%lld,\"exit_code\":%d}\n",
            probe ? "true" : "false", inner_used ? "true" : "false", (int)getpid(),
            start_ns, end_ns, exit_code);
    long length = ftell(stream);
    fclose(stream);
    if (length <= 0 || length >= (long)sizeof(line)) return;
    int fd = open(path, O_WRONLY | O_CREAT | O_APPEND, 0600);
    if (fd < 0) return;
    ssize_t ignored = write(fd, line, (size_t)length);
    (void)ignored;
    close(fd);
}

int main(int argc, char **argv) {
    if (argc < 2) return 2;
    const char *events = getenv("KANDEV_GO_DIAG_EVENTS");
    if (!events || !*events) {
        execvp(argv[1], &argv[1]);
        perror("execvp");
        return 127;
    }
    const char *inner = getenv("KANDEV_GO_DIAG_INNER_TOOLEXEC");
    int inner_used = inner && *inner;
    char *tool_copy = strdup(argv[1]);
    const char *tool = tool_copy ? basename(tool_copy) : "unknown";
    const char *env_import = getenv("TOOLEXEC_IMPORTPATH");
    if (!env_import) env_import = "";
    const char *import_path = env_import;
    if (!*import_path) import_path = find_arg(argc, argv, "-p");
    const char *output_arg = find_arg(argc, argv, "-o");
    char *output_copy = output_arg && *output_arg ? strdup(output_arg) : NULL;
    const char *output = output_copy ? basename(output_copy) : "";
    int probe = contains_arg(argc, argv, "-V=full");
    char hint[32] = "normal";
    if (contains_arg(argc, argv, "_testmain.go") || strstr(import_path, ".test") != NULL) {
        strcpy(hint, "test_binary");
    } else if (strstr(import_path, " [") != NULL) {
        strcpy(hint, "internal_test");
    } else {
        size_t n = strlen(import_path);
        if (n > 5 && strcmp(import_path + n - 5, "_test") == 0) strcpy(hint, "external_test");
    }
    long long start_ns = now_ns();
    pid_t pid = fork();
    if (pid < 0) {
        perror("fork");
        return 127;
    }
    if (pid == 0) {
        if (inner_used) {
            char **new_argv = calloc((size_t)argc + 2, sizeof(char *));
            if (!new_argv) _exit(127);
            new_argv[0] = (char *)inner;
            for (int i = 1; i < argc; i++) new_argv[i] = argv[i];
            new_argv[argc] = NULL;
            execvp(inner, new_argv);
        } else {
            execvp(argv[1], &argv[1]);
        }
        perror("execvp");
        _exit(127);
    }
    int status = 0;
    while (waitpid(pid, &status, 0) < 0) {
        if (errno != EINTR) break;
    }
    long long end_ns = now_ns();
    int exit_code = 1;
    if (WIFEXITED(status)) exit_code = WEXITSTATUS(status);
    else if (WIFSIGNALED(status)) exit_code = 128 + WTERMSIG(status);
    emit_event(events, tool, import_path, hint, output, probe, start_ns, end_ns,
               exit_code, inner_used);
    free(tool_copy);
    free(output_copy);
    return exit_code;
}
"""

OBSERVER_PY_SOURCE = r'''#!/usr/bin/env python3
import json
import os
import subprocess
import sys
import time
from pathlib import Path


def main(argv):
    if len(argv) < 2:
        return 2
    events = os.environ.get("KANDEV_GO_DIAG_EVENTS", "")
    inner = os.environ.get("KANDEV_GO_DIAG_INNER_TOOLEXEC", "")
    if not events:
        os.execvp(argv[1], argv[1:])
    tool = os.path.basename(argv[1])
    import_path = os.environ.get("TOOLEXEC_IMPORTPATH", "")
    output = ""
    for index, arg in enumerate(argv[2:], start=2):
        if arg == "-p" and index + 1 < len(argv):
            import_path = import_path or argv[index + 1]
        if arg == "-o" and index + 1 < len(argv):
            output = os.path.basename(argv[index + 1])
    probe = any(arg == "-V=full" for arg in argv[2:])
    hint = "normal"
    if any("_testmain.go" in arg for arg in argv[2:]) or ".test" in import_path:
        hint = "test_binary"
    elif " [" in import_path:
        hint = "internal_test"
    elif import_path.endswith("_test"):
        hint = "external_test"
    command = ([inner, *argv[1:]] if inner else argv[1:])
    start = time.monotonic_ns()
    completed = subprocess.run(command, check=False)
    end = time.monotonic_ns()
    event = {
        "trial": os.environ.get("KANDEV_GO_DIAG_TRIAL", ""),
        "tool": tool,
        "import_path": import_path,
        "hint": hint,
        "output": output,
        "goos": os.environ.get("GOOS", ""),
        "goarch": os.environ.get("GOARCH", ""),
        "cgo_enabled": os.environ.get("CGO_ENABLED", ""),
        "probe": probe,
        "inner_used": bool(inner),
        "pid": os.getpid(),
        "start_ns": start,
        "end_ns": end,
        "exit_code": completed.returncode if completed.returncode >= 0 else 128 - completed.returncode,
    }
    try:
        fd = os.open(events, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
        try:
            os.write(fd, (json.dumps(event, separators=(",", ":")) + "\n").encode())
        finally:
            os.close(fd)
    except OSError:
        pass
    return completed.returncode if completed.returncode >= 0 else 128 - completed.returncode


if __name__ == "__main__":
    sys.exit(main(sys.argv))
'''


class DiagnosticsError(RuntimeError):
    """A visible prerequisite, safety or configuration failure."""


class SnapshotError(DiagnosticsError):
    """The requested revision cannot be isolated safely."""


class TrialAborted(DiagnosticsError):
    """A trial stopped because of resource exhaustion, cancellation or contention."""

    def __init__(self, reason: str, detail: str = "") -> None:
        super().__init__(reason if not detail else f"{reason}: {detail}")
        self.reason = reason
        self.detail = detail


def utc_now() -> str:
    return _dt.datetime.now(_dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        while True:
            chunk = stream.read(1024 * 1024)
            if not chunk:
                break
            digest.update(chunk)
    return digest.hexdigest()


def sha256_text(text: str) -> str:
    return sha256_bytes(text.encode("utf-8", "surrogateescape"))


def write_json(path: Path, data: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(f".{path.name}.{secrets.token_hex(4)}.tmp")
    temporary.write_text(json.dumps(data, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    os.replace(temporary, path)


def write_json_atomic_private(path: Path, data: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(f".{path.name}.{secrets.token_hex(4)}.tmp")
    fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        os.write(fd, (json.dumps(data, indent=2, sort_keys=True) + "\n").encode())
        os.fsync(fd)
    finally:
        os.close(fd)
    os.replace(temporary, path)


def normalize_status(returncode: int | None) -> int:
    if returncode is None:
        return 125
    if returncode < 0:
        return 128 + (-returncode)
    return returncode


def git_env() -> dict[str, str]:
    env = {
        key: value
        for key, value in os.environ.items()
        if not key.upper().startswith("GIT_")
    }
    return env


def run_git(
    repo_root: Path,
    args: Sequence[str],
    *,
    binary: bool = False,
    check: bool = True,
    timeout: float = 120,
) -> subprocess.CompletedProcess:
    try:
        completed = subprocess.run(
            ["git", *args],
            cwd=repo_root,
            env=git_env(),
            capture_output=True,
            text=not binary,
            check=False,
            timeout=timeout,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        raise DiagnosticsError(f"unable to run git: {error}") from error
    if check and completed.returncode != 0:
        stderr = completed.stderr if isinstance(completed.stderr, str) else completed.stderr.decode("utf-8", "replace")
        raise DiagnosticsError(f"git {' '.join(args[:2])} failed: {stderr.strip()[:200]}")
    return completed


def resolve_repo_root(start: Path) -> Path:
    completed = run_git(start, ["rev-parse", "--show-toplevel"])
    return Path(completed.stdout.strip()).resolve()


def resolve_revision(repo_root: Path, revision: str) -> tuple[str, str]:
    commit = run_git(
        repo_root, ["rev-parse", "--verify", "--end-of-options", f"{revision}^{{commit}}"]
    ).stdout.strip()
    tree = run_git(repo_root, ["rev-parse", f"{commit}^{{tree}}"]).stdout.strip()
    if not re.fullmatch(r"[0-9a-f]{40}", commit) or not re.fullmatch(r"[0-9a-f]{40}", tree):
        raise SnapshotError("unable to resolve the requested revision to a commit tree")
    return commit, tree


def parse_tree_entries(repo_root: Path, commit: str) -> list[dict[str, str]]:
    raw = run_git(repo_root, ["ls-tree", "-r", "-z", commit], binary=True).stdout
    entries: list[dict[str, str]] = []
    for record in raw.split(b"\0"):
        if not record:
            continue
        try:
            meta, path_bytes = record.split(b"\t", 1)
            mode, kind, object_id = meta.decode("ascii").split(" ", 2)
            path = path_bytes.decode("utf-8", "surrogateescape")
        except (ValueError, UnicodeDecodeError) as error:
            raise SnapshotError("unable to parse the revision tree") from error
        if not path or path.startswith("/") or ".." in path.split("/") or "\0" in path:
            raise SnapshotError("revision tree contains an unsafe path")
        entries.append(
            {
                "mode": mode,
                "type": kind,
                "object": object_id,
                "path": path,
            }
        )
    return entries


def validate_tree_links(repo_root: Path, entries: Sequence[dict[str, str]]) -> list[dict[str, str]]:
    links: list[dict[str, str]] = []
    for entry in entries:
        if entry["mode"] != "120000":
            continue
        target_bytes = run_git(
            repo_root, ["cat-file", "blob", entry["object"]], binary=True
        ).stdout
        try:
            target = target_bytes.decode("utf-8", "surrogateescape")
        except UnicodeDecodeError as error:
            raise SnapshotError("revision contains an undecodable symlink target") from error
        if not target or target.startswith("/") or "\0" in target:
            raise SnapshotError("revision contains an escaping or absolute symlink")
        normalized = posixpath.normpath(posixpath.join(posixpath.dirname(entry["path"]), target))
        if normalized == ".." or normalized.startswith("../"):
            raise SnapshotError("revision contains a symlink that escapes the snapshot")
        links.append({"path": entry["path"], "target": target})
    return links


def validate_local_replacements(snapshot_root: Path) -> list[dict[str, str]]:
    replacements: list[dict[str, str]] = []
    for relative_mod in ("apps/backend/go.mod", "pluginsdk/go.mod"):
        module_path = snapshot_root / relative_mod
        if not module_path.is_file():
            continue
        for raw_line in module_path.read_text(encoding="utf-8", errors="replace").splitlines():
            line = raw_line.split("//", 1)[0].strip()
            if not line.startswith("replace ") or "=>" not in line:
                continue
            right = line.split("=>", 1)[1].strip()
            if not right:
                continue
            target = right.split()[0]
            if not (
                target.startswith("./")
                or target.startswith("../")
                or target.startswith("/")
                or target.startswith(".")
            ):
                continue
            resolved = (module_path.parent / target).resolve()
            root_resolved = snapshot_root.resolve()
            try:
                relative_target = resolved.relative_to(root_resolved)
            except ValueError as error:
                raise SnapshotError("local module replacement escapes the snapshot") from error
            if not resolved.exists():
                raise SnapshotError("local module replacement target is missing")
            replacements.append(
                {
                    "module_file": relative_mod,
                    "target": relative_target.as_posix(),
                }
            )
    return replacements


def create_snapshot(
    repo_root: Path,
    commit: str,
    tree_sha: str,
    destination: Path,
    required_inputs: Sequence[str] = REQUIRED_INPUTS,
) -> dict[str, Any]:
    entries = parse_tree_entries(repo_root, commit)
    symlinks = validate_tree_links(repo_root, entries)
    destination.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    os.chmod(destination.parent, 0o700)
    destination.mkdir(mode=0o700)
    os.chmod(destination, 0o700)
    archive_path = destination.parent / f".snapshot-{secrets.token_hex(6)}.tar"
    try:
        with archive_path.open("wb") as archive:
            completed = subprocess.run(
                ["git", "archive", "--format=tar", commit],
                cwd=repo_root,
                env=git_env(),
                stdout=archive,
                stderr=subprocess.PIPE,
                check=False,
                timeout=120,
            )
        if completed.returncode != 0:
            raise SnapshotError("unable to archive the requested revision")
        try:
            with tarfile.open(archive_path, "r:") as archive:
                try:
                    archive.extractall(path=destination, filter="data")
                except TypeError:
                    # Older Python versions lack extraction filters; the tree was
                    # pre-validated for escaping paths and links above.
                    archive.extractall(path=destination)
        except (tarfile.TarError, OSError) as error:
            raise SnapshotError(f"unable to extract the revision snapshot: {error}") from error
    finally:
        try:
            archive_path.unlink()
        except OSError:
            pass
    replacements = validate_local_replacements(destination)
    missing = [
        relative
        for relative in required_inputs
        if not (destination / relative).is_file()
    ]
    if missing:
        raise SnapshotError("required generated or measurement inputs are missing: " + ", ".join(missing))
    manifest = hashlib.sha256()
    for entry in sorted(entries, key=lambda item: item["path"]):
        manifest.update(entry["path"].encode("utf-8", "surrogateescape"))
        manifest.update(b"\0")
        manifest.update(entry["mode"].encode("ascii"))
        manifest.update(b"\0")
        manifest.update(entry["object"].encode("ascii"))
        manifest.update(b"\0")
    return {
        "commit": commit,
        "tree_sha": tree_sha,
        "manifest_sha256": manifest.hexdigest(),
        "file_count": len(entries),
        "symlinks": symlinks,
        "local_replacements": replacements,
        "required_inputs": list(required_inputs),
        "driver_sha256": sha256_file(SCRIPT_PATH),
    }


def hash_path_manifest(paths: Iterable[Path], base: Path) -> tuple[str, int]:
    digest = hashlib.sha256()
    count = 0
    for path in sorted(paths, key=lambda item: item.as_posix()):
        try:
            relative = path.relative_to(base).as_posix()
        except ValueError:
            relative = path.as_posix()
        try:
            info = os.lstat(path)
            if stat.S_ISLNK(info.st_mode):
                payload = b"link:" + os.readlink(path).encode("utf-8", "surrogateescape")
            elif stat.S_ISREG(info.st_mode):
                payload = b"file:" + sha256_file(path).encode("ascii")
            else:
                payload = b"other:" + str(stat.S_IFMT(info.st_mode)).encode("ascii")
        except OSError:
            payload = b"missing"
        digest.update(relative.encode("utf-8", "surrogateescape"))
        digest.update(b"\0")
        digest.update(payload)
        digest.update(b"\0")
        count += 1
    return digest.hexdigest(), count


def original_state(repo_root: Path) -> dict[str, Any]:
    status = run_git(repo_root, ["status", "--porcelain=v1", "-z"], binary=True).stdout
    head = run_git(repo_root, ["rev-parse", "HEAD"]).stdout.strip()
    toplevel = run_git(repo_root, ["rev-parse", "--show-toplevel"]).stdout.strip()
    worktree = run_git(repo_root, ["config", "--local", "--get", "core.worktree"], check=False)
    core_worktree = worktree.stdout.strip() if worktree.returncode == 0 else None
    tracked = run_git(repo_root, ["ls-files", "-z"], binary=True).stdout
    others = run_git(
        repo_root, ["ls-files", "--others", "--exclude-standard", "-z"], binary=True
    ).stdout
    paths = [
        repo_root / os.fsdecode(item)
        for item in (tracked + others).split(b"\0")
        if item
    ]
    manifest_sha, count = hash_path_manifest(paths, repo_root)
    return {
        "head": head,
        "toplevel": toplevel,
        "core_worktree": core_worktree,
        "status_sha256": sha256_bytes(status),
        "status_entries": len([item for item in status.split(b"\0") if item]),
        "worktree_manifest_sha256": manifest_sha,
        "worktree_file_count": count,
    }


def sentinel_state(paths: Sequence[Path]) -> list[dict[str, Any]]:
    states: list[dict[str, Any]] = []
    for path in paths:
        item: dict[str, Any] = {"name": path.name}
        try:
            info = os.lstat(path)
            item.update(
                exists=True,
                is_symlink=stat.S_ISLNK(info.st_mode),
                size=info.st_size,
                sha256=sha256_file(path) if stat.S_ISREG(info.st_mode) else None,
            )
        except OSError:
            item.update(exists=False, is_symlink=False, size=None, sha256=None)
        states.append(item)
    return states


def split_go_flags(value: str) -> list[str]:
    tokens: list[str] = []
    index = 0
    while index < len(value):
        while index < len(value) and value[index] in " \t\n\r":
            index += 1
        if index >= len(value):
            break
        if value[index] in "\"'":
            quote = value[index]
            index += 1
            end = value.find(quote, index)
            if end < 0:
                raise DiagnosticsError("unterminated quoted GOFLAGS value")
            tokens.append(value[index:end])
            index = end + 1
            continue
        end = index
        while end < len(value) and value[end] not in " \t\n\r":
            end += 1
        tokens.append(value[index:end])
        index = end
    return tokens


def extract_toolexec(tokens: Sequence[str]) -> tuple[list[str], str | None]:
    remaining: list[str] = []
    toolexec: str | None = None
    index = 0
    while index < len(tokens):
        token = tokens[index]
        if token.startswith("-toolexec=") or token.startswith("--toolexec="):
            toolexec = token.split("=", 1)[1]
            index += 1
            continue
        if token in ("-toolexec", "--toolexec") and index + 1 < len(tokens):
            toolexec = tokens[index + 1]
            index += 2
            continue
        remaining.append(token)
        index += 1
    return remaining, toolexec


def sanitize_flag_token(token: str) -> str:
    if token.startswith("-toolexec=") or token.startswith("--toolexec="):
        return token.split("=", 1)[0] + "=<toolexec>"
    if token.startswith("-ldflags=") or token.startswith("--ldflags="):
        return token.split("=", 1)[0] + "=<ldflags>"
    if "/" in token or "\\" in token:
        if token.startswith("-"):
            key = token.split("=", 1)[0]
            return key + "=<value>"
        return "<value>"
    return token


def run_json_command(
    command: Sequence[str],
    cwd: Path,
    env: dict[str, str],
    timeout: float = 60,
) -> dict[str, Any]:
    try:
        completed = subprocess.run(
            list(command),
            cwd=cwd,
            env=env,
            capture_output=True,
            text=True,
            check=False,
            timeout=timeout,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        raise DiagnosticsError(f"unable to execute {' '.join(command[:2])}: {error}") from error
    if completed.returncode != 0:
        raise DiagnosticsError(f"{command[0]} {' '.join(command[1:2])} failed with exit code {completed.returncode}")
    try:
        data = json.loads(completed.stdout)
    except json.JSONDecodeError as error:
        raise DiagnosticsError(f"{command[0]} returned malformed JSON") from error
    if not isinstance(data, dict):
        raise DiagnosticsError(f"{command[0]} returned a non-object JSON response")
    return data


def resolve_go_config(repo_root: Path) -> dict[str, Any]:
    env = git_env()
    keys = [
        "GOVERSION",
        "GOOS",
        "GOARCH",
        "CGO_ENABLED",
        "GOFLAGS",
        "GOMODCACHE",
        "GOCACHE",
        "GOMAXPROCS",
        "CC",
    ]
    data = run_json_command(["go", "env", "-json", *keys], repo_root, env)
    if "GOFLAGS" in os.environ:
        raw_flags = os.environ.get("GOFLAGS", "")
    else:
        raw_flags = str(data.get("GOFLAGS") or "")
    tokens = split_go_flags(raw_flags)
    base_tokens, inner_toolexec = extract_toolexec(tokens)
    original_tokens = list(tokens)
    if not any(
        token in ("-trimpath", "--trimpath") or token.startswith("-trimpath=")
        for token in base_tokens
    ):
        base_tokens.append("-trimpath")
        original_tokens.append("-trimpath")
    if not any(token in ("-mod", "--mod") or token.startswith("-mod=") for token in base_tokens):
        base_tokens.append("-mod=readonly")
        original_tokens.append("-mod=readonly")
    if not any(
        token in ("-p", "--p") or token.startswith("-p=") or token.startswith("--p=")
        for token in base_tokens
    ):
        parallelism = str(data.get("GOMAXPROCS") or "").strip() or "2"
        if not parallelism.isdigit() or parallelism == "0":
            parallelism = "2"
        base_tokens.append(f"-p={parallelism}")
        original_tokens.append(f"-p={parallelism}")
    module_cache = str(data.get("GOMODCACHE") or "")
    module_available = bool(module_cache and os.path.isdir(module_cache))
    module_entries = None
    if module_available:
        try:
            module_entries = sum(1 for _ in os.scandir(module_cache))
        except OSError:
            module_available = False
    return {
        "goversion": str(data.get("GOVERSION") or "unknown"),
        "goos": str(data.get("GOOS") or "unknown"),
        "goarch": str(data.get("GOARCH") or "unknown"),
        "cgo_enabled": str(data.get("CGO_ENABLED") or "unknown"),
        "raw_goflags": raw_flags,
        "base_tokens": base_tokens,
        "original_tokens": original_tokens,
        "inner_toolexec": inner_toolexec,
        "host_wrapper_present": bool(inner_toolexec),
        "module_cache": module_cache,
        "shared_gocache": str(data.get("GOCACHE") or ""),
        "go_maxprocs": str(data.get("GOMAXPROCS") or ""),
        "cc": str(data.get("CC") or ""),
        "dependency_cache": {
            "available": module_available,
            "entries": module_entries,
            "method": "GOMODCACHE directory presence; network fetches disabled with GOPROXY=off",
            "reason": None if module_available else "module cache is missing or unreadable",
        },
    }


def effective_flags(
    config: dict[str, Any], observer_path: Path | None, *, instrumented: bool
) -> list[str]:
    if instrumented and observer_path is not None:
        return [*config["base_tokens"], f"-toolexec={observer_path}"]
    return list(config["original_tokens"])


def sanitized_flags(tokens: Sequence[str]) -> list[str]:
    return [sanitize_flag_token(token) for token in tokens]


def flags_attributes(tokens: Sequence[str]) -> dict[str, Any]:
    race = False
    tags: list[str] = []
    index = 0
    while index < len(tokens):
        token = tokens[index]
        if token in ("-race", "--race") or token.startswith("-race=") or token.startswith("--race="):
            value = token.split("=", 1)[1] if "=" in token else "true"
            if value.lower() not in ("false", "0"):
                race = True
        if token in ("-tags", "--tags") and index + 1 < len(tokens):
            tags.extend(item for item in tokens[index + 1].split(",") if item)
            index += 1
        elif token.startswith("-tags=") or token.startswith("--tags="):
            tags.extend(item for item in token.split("=", 1)[1].split(",") if item)
        index += 1
    return {"race": race, "inherited_tags": tags}


def _read_first_line(path: Path) -> str | None:
    try:
        return path.read_text(encoding="utf-8").splitlines()[0]
    except (OSError, IndexError):
        return None


def read_cpu_model() -> str | None:
    try:
        for line in Path("/proc/cpuinfo").read_text(encoding="utf-8").splitlines():
            if line.lower().startswith("model name"):
                return line.split(":", 1)[1].strip()
    except OSError:
        return None
    return None


def read_meminfo() -> dict[str, int | None]:
    values: dict[str, int | None] = {"total_kib": None, "available_kib": None}
    try:
        for line in Path("/proc/meminfo").read_text(encoding="utf-8").splitlines():
            if line.startswith("MemTotal:"):
                values["total_kib"] = int(line.split()[1])
            elif line.startswith("MemAvailable:"):
                values["available_kib"] = int(line.split()[1])
    except (OSError, ValueError, IndexError):
        pass
    return values


def read_cgroup_limits() -> dict[str, Any]:
    limits: dict[str, Any] = {"cpu_max": None, "memory_max_bytes": None}
    try:
        raw = Path("/sys/fs/cgroup/cpu.max").read_text(encoding="utf-8").strip().split()
        if len(raw) == 2:
            if raw[0] == "max":
                limits["cpu_max"] = "max"
            else:
                limits["cpu_max"] = int(raw[0]) / max(1, int(raw[1]))
    except (OSError, ValueError):
        pass
    try:
        raw_mem = Path("/sys/fs/cgroup/memory.max").read_text(encoding="utf-8").strip()
        limits["memory_max_bytes"] = None if raw_mem == "max" else int(raw_mem)
    except (OSError, ValueError):
        pass
    return limits


def read_loadavg(path: Path | None = None) -> list[float] | None:
    try:
        if path is None:
            override = os.environ.get("KANDEV_GO_DIAG_LOADAVG")
            if override:
                path = Path(override)
        if path is not None:
            fields = path.read_text(encoding="utf-8").split()[:3]
            return [float(item) for item in fields]
        return list(os.getloadavg())
    except (OSError, ValueError, IndexError):
        return None


def environment_snapshot(config: dict[str, Any], repo_root: Path) -> dict[str, Any]:
    cpu_count = os.cpu_count() or 0
    mem = read_meminfo()
    limits = read_cgroup_limits()
    load = read_loadavg()
    attributes = flags_attributes(config["base_tokens"])
    return {
        "os": platform.platform(),
        "kernel": platform.release(),
        "machine": platform.machine(),
        "cpu_model": read_cpu_model(),
        "cpu_count": cpu_count,
        "cpu_limit": limits["cpu_max"],
        "memory_total_kib": mem["total_kib"],
        "memory_available_kib": mem["available_kib"],
        "memory_limit_bytes": limits["memory_max_bytes"],
        "go_version": config["goversion"],
        "goos": config["goos"],
        "goarch": config["goarch"],
        "cgo_enabled": config["cgo_enabled"],
        "tags": "fts5",
        "inherited_tags": attributes["inherited_tags"],
        "race": attributes["race"],
        "parallelism": extract_parallelism(config["base_tokens"]),
        "effective_flags_sanitized": sanitized_flags(config["original_tokens"]),
        "host_wrapper_present": config["host_wrapper_present"],
        "dependency_cache": config["dependency_cache"],
        "loadavg": load,
        "concurrent_build_count": None,
        "repo_root_name": repo_root.name,
    }


def extract_parallelism(tokens: Sequence[str]) -> str:
    for index, token in enumerate(tokens):
        if token.startswith("-p=") or token.startswith("--p="):
            return token.split("=", 1)[1]
        if token in ("-p", "--p") and index + 1 < len(tokens):
            return tokens[index + 1]
    return "default"


def _import_script_module(name: str, path: Path):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise DiagnosticsError(f"unable to load helper {path.name}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def verify_module():
    return _import_script_module(
        "go_build_diag_verify", SCRIPT_DIR / "verify.py"
    )


def variants_module():
    return _import_script_module(
        "go_build_diag_variants", SCRIPT_DIR / "go-cache-variants.py"
    )


def ci_dependencies_module():
    return _import_script_module(
        "go_build_diag_ci_dependencies", SCRIPT_DIR.parent / ".github" / "scripts" / "ci-dependencies.py"
    )


def ci_efficiency_module():
    return _import_script_module(
        "go_build_diag_ci_efficiency", SCRIPT_DIR.parent / ".github" / "scripts" / "ci-efficiency.py"
    )


def go_locks_snapshot(
    lock_dir: Path | None = None, proc_locks: Path | None = None
) -> dict[str, dict[str, int]] | None:
    directory = lock_dir or Path(os.environ.get("KANDEV_GO_DIAG_LOCK_DIR", "/run/lock"))
    table = proc_locks or Path(os.environ.get("KANDEV_GO_DIAG_PROC_LOCKS", "/proc/locks"))
    try:
        return verify_module().go_locks(directory, table)
    except Exception:
        return None


def free_bytes(path: Path) -> int | None:
    try:
        info = os.statvfs(path)
        return int(info.f_bavail) * int(info.f_frsize)
    except OSError:
        return None


FREE_BYTES_FN: Callable[[Path], int | None] = free_bytes


def scan_peer_activity(proc_root: Path | None = None) -> dict[str, Any]:
    root = proc_root or Path(os.environ.get("KANDEV_GO_DIAG_PROC", "/proc"))
    if not root.is_dir():
        return {"available": False, "count": None, "peers": [], "reason": "process table unavailable"}
    own_pids: set[int] = set()
    current = os.getpid()
    for _ in range(32):
        if current <= 1 or current in own_pids:
            break
        own_pids.add(current)
        try:
            raw = Path(f"/proc/{current}/stat").read_text(encoding="utf-8")
            after = raw.rsplit(")", 1)[1].split()
            current = int(after[1])
        except (OSError, ValueError, IndexError):
            break
    peers: list[dict[str, Any]] = []
    names = {
        "go",
        "compile",
        "link",
        "asm",
        "cgo",
        "vet",
        "golangci-lint",
        "kandev-go-lock",
        "make",
    }
    try:
        entries = list(root.iterdir())
    except OSError:
        return {"available": False, "count": None, "peers": [], "reason": "process table unreadable"}
    for entry in entries:
        if not entry.name.isdigit():
            continue
        pid = int(entry.name)
        if pid in own_pids:
            continue
        try:
            raw_cmd = (entry / "cmdline").read_bytes()
            command = raw_cmd.replace(b"\0", b" ").decode("utf-8", "replace").strip()
            comm = (entry / "comm").read_text(encoding="utf-8", errors="replace").strip()
        except OSError:
            continue
        tokens = command.split()
        executable = posixpath.basename(tokens[0]) if tokens else comm
        is_peer = executable in names or "kandev-go-lock" in command or "/pkg/tool/" in command
        if executable == "make" and "apps/backend" not in command and "kandev" not in command:
            is_peer = False
        if is_peer:
            peers.append(
                {
                    "pid": pid,
                    "executable": executable,
                    "comm": comm,
                }
            )
    return {"available": True, "count": len(peers), "peers": peers, "reason": None}


def quiet_host_checks(
    disk_budget_bytes: int,
    min_free_bytes: int,
    *,
    free_probe: Callable[[], int | None],
    consumed_scratch_bytes: int = 0,
    lock_dir: Path | None = None,
    proc_locks: Path | None = None,
    loadavg_path: Path | None = None,
    proc_root: Path | None = None,
) -> tuple[list[str], dict[str, Any]]:
    reasons: list[str] = []
    checks: dict[str, Any] = {}
    lock_directory = lock_dir or Path(os.environ.get("KANDEV_GO_DIAG_LOCK_DIR", "/run/lock"))
    proc_table = proc_locks or Path(os.environ.get("KANDEV_GO_DIAG_PROC_LOCKS", "/proc/locks"))
    lock_files = []
    if lock_directory.is_dir():
        try:
            lock_files = [
                path
                for path in lock_directory.iterdir()
                if path.name.startswith("kandev-go-") and path.name.endswith(".lock")
            ]
        except OSError:
            lock_files = []
    if not lock_files:
        locks = None
        checks["go_locks"] = {"status": "not_installed"}
    else:
        locks = go_locks_snapshot(lock_directory, proc_table)
        checks["go_locks"] = locks
        if locks is None:
            reasons.append("shared Go lock snapshot is unknown")
        else:
            active = {
                name: counts
                for name, counts in locks.items()
                if counts.get("holders", 0) or counts.get("waiting", 0)
            }
            if active:
                reasons.append("shared Go lock contention: " + ", ".join(sorted(active)))
    loadavg = read_loadavg(loadavg_path)
    checks["loadavg"] = loadavg
    threshold = max(1.0, (os.cpu_count() or 1) * 0.5)
    checks["load_threshold"] = threshold
    if loadavg is None:
        reasons.append("load average is unknown")
    elif max(loadavg[0], loadavg[1]) > threshold:
        reasons.append(f"host load {loadavg[0]:.2f}/{loadavg[1]:.2f} exceeds quiet threshold {threshold:.2f}")
    peers = scan_peer_activity(proc_root)
    checks["peer_activity"] = peers
    if not peers.get("available"):
        reasons.append("peer process activity is unknown")
    elif peers.get("count"):
        reasons.append(f"active peer build work detected ({peers['count']} process(es))")
    free = free_probe()
    consumed = max(0, int(consumed_scratch_bytes))
    remaining_budget = max(0, disk_budget_bytes - consumed)
    checks["free_bytes"] = free
    checks["disk_budget_bytes"] = disk_budget_bytes
    checks["consumed_scratch_bytes"] = consumed
    checks["remaining_budget_bytes"] = remaining_budget
    checks["min_free_bytes"] = min_free_bytes
    if free is None:
        reasons.append("free disk space is unknown")
    else:
        if free < min_free_bytes:
            reasons.append("free disk headroom is below the minimum reserve")
        if free < remaining_budget + min_free_bytes:
            reasons.append(
                "free disk space cannot cover the remaining private scratch budget plus headroom"
            )
    return reasons, checks


def admission_check(
    repo_root: Path,
    revision: str,
    disk_budget_bytes: int,
    min_free_bytes: int,
    *,
    lock_dir: Path | None = None,
    proc_locks: Path | None = None,
    loadavg_path: Path | None = None,
    proc_root: Path | None = None,
) -> dict[str, Any]:
    reasons: list[str] = []
    checks: dict[str, Any] = {}
    try:
        commit, tree_sha = resolve_revision(repo_root, revision)
        checks["revision"] = {"commit": commit, "tree_sha": tree_sha}
    except DiagnosticsError as error:
        return {
            "admitted": False,
            "reasons": [f"revision unavailable: {error}"],
            "checks": checks,
        }
    state = original_state(repo_root)
    checks["original_checkout"] = state
    if state["toplevel"] != str(repo_root):
        reasons.append("repository toplevel does not match the requested root")
    quiet_reasons, quiet_checks = quiet_host_checks(
        disk_budget_bytes,
        min_free_bytes,
        free_probe=lambda: FREE_BYTES_FN(repo_root),
        lock_dir=lock_dir,
        proc_locks=proc_locks,
        loadavg_path=loadavg_path,
        proc_root=proc_root,
    )
    reasons.extend(quiet_reasons)
    checks.update(quiet_checks)
    if not shutil.which("go"):
        reasons.append("Go toolchain is unavailable")
    if not shutil.which("make"):
        reasons.append("make is unavailable")
    return {"admitted": not reasons, "reasons": reasons, "checks": checks}


def create_private_run(
    private_root: Path, revision: str, commit: str, tree_sha: str
) -> tuple[str, Path, Path, str]:
    private_root = private_root.resolve()
    if private_root.exists():
        info = os.lstat(private_root)
        if stat.S_ISLNK(info.st_mode) or not stat.S_ISDIR(info.st_mode):
            raise DiagnosticsError("private root must be a real directory")
        if info.st_uid != os.geteuid() or info.st_mode & 0o077:
            raise DiagnosticsError("private root must be owner-only")
    else:
        private_root.mkdir(parents=True, mode=0o700)
        os.chmod(private_root, 0o700)
    stamp = _dt.datetime.now(_dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    run_id = f"{stamp}-{uuid.uuid4().hex[:12]}"
    run_dir = private_root / f"run-{run_id}"
    run_dir.mkdir(mode=0o700)
    os.chmod(run_dir, 0o700)
    evidence = run_dir / "evidence"
    scratch = run_dir / "scratch"
    evidence.mkdir(mode=0o700)
    scratch.mkdir(mode=0o700)
    os.chmod(evidence, 0o700)
    os.chmod(scratch, 0o700)
    token = secrets.token_hex(16)
    marker = {
        "version": MARKER_VERSION,
        "run_id": run_id,
        "token": token,
        "created_at": utc_now(),
        "owner_uid": os.geteuid(),
    }
    marker_path = scratch / MARKER_NAME
    payload = (json.dumps(marker, sort_keys=True, separators=(",", ":")) + "\n").encode()
    fd = os.open(marker_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        os.write(fd, payload)
        os.fsync(fd)
    finally:
        os.close(fd)
    marker_digest = sha256_bytes(payload)
    return run_id, run_dir, scratch, marker_digest


def _validate_owned_tree(path: Path, root: Path) -> str | None:
    try:
        root_info = os.lstat(root)
    except OSError:
        return "scratch root disappeared"
    if stat.S_ISLNK(root_info.st_mode) or not stat.S_ISDIR(root_info.st_mode):
        return "scratch root is not a real directory"
    if root_info.st_uid != os.geteuid() or root_info.st_mode & 0o077:
        return "scratch root ownership or mode changed"
    stack = [path]
    while stack:
        current = stack.pop()
        try:
            info = os.lstat(current)
        except OSError:
            return "scratch entry disappeared during validation"
        if info.st_uid != os.geteuid():
            return "scratch contains a foreign-owned entry"
        relative = current.relative_to(root).as_posix()
        if stat.S_ISLNK(info.st_mode):
            if not relative.startswith("snapshot/"):
                return "scratch contains an unexpected symlink outside the snapshot"
            continue
        if stat.S_ISDIR(info.st_mode):
            try:
                for child in os.scandir(current):
                    stack.append(Path(child.path))
            except OSError:
                return "unable to enumerate scratch directory"
        elif not stat.S_ISREG(info.st_mode):
            return "scratch contains an unexpected entry type"
    return None


def cleanup_owned_scratch(
    scratch_root: Path, expected_marker_digest: str
) -> dict[str, Any]:
    if not scratch_root.exists() and not scratch_root.is_symlink():
        return {
            "removed": True,
            "retained_for_manual_inspection": False,
            "reason": "scratch already absent",
        }
    try:
        root_info = os.lstat(scratch_root)
    except OSError as error:
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": f"unable to inspect scratch root: {error}",
        }
    if stat.S_ISLNK(root_info.st_mode) or not stat.S_ISDIR(root_info.st_mode):
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": "scratch root is not a real directory",
        }
    if root_info.st_uid != os.geteuid() or root_info.st_mode & 0o077:
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": "scratch root ownership or mode changed",
        }
    marker_path = scratch_root / MARKER_NAME
    try:
        marker_info = os.lstat(marker_path)
        if stat.S_ISLNK(marker_info.st_mode) or not stat.S_ISREG(marker_info.st_mode):
            raise OSError("marker is not a regular file")
        if marker_info.st_uid != os.geteuid():
            raise OSError("marker ownership changed")
        marker_bytes = marker_path.read_bytes()
    except OSError as error:
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": f"scratch ownership marker is unavailable: {error}",
        }
    if sha256_bytes(marker_bytes) != expected_marker_digest:
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": "scratch ownership marker changed",
        }
    try:
        marker = json.loads(marker_bytes)
    except json.JSONDecodeError:
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": "scratch ownership marker is malformed",
        }
    if not isinstance(marker, dict) or marker.get("version") != MARKER_VERSION:
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": "scratch ownership marker version is unexpected",
        }
    problem = _validate_owned_tree(scratch_root, scratch_root)
    if problem:
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": problem,
        }
    try:
        shutil.rmtree(scratch_root)
    except OSError as error:
        return {
            "removed": False,
            "retained_for_manual_inspection": True,
            "reason": f"scratch cleanup failed: {error}",
        }
    return {
        "removed": True,
        "retained_for_manual_inspection": False,
        "reason": None,
    }


def cleanup_trial_dir(trial_dir: Path) -> bool:
    """Remove one owned trial scratch directory after all children have exited."""
    if not trial_dir.exists() and not trial_dir.is_symlink():
        return True
    try:
        info = os.lstat(trial_dir)
        if stat.S_ISLNK(info.st_mode) or not stat.S_ISDIR(info.st_mode):
            return False
        if info.st_uid != os.geteuid():
            return False
        stack = [trial_dir]
        while stack:
            current = stack.pop()
            try:
                entries = list(os.scandir(current))
            except OSError:
                return False
            for entry in entries:
                try:
                    entry_info = entry.stat(follow_symlinks=False)
                except OSError:
                    return False
                if entry_info.st_uid != os.geteuid():
                    return False
                if stat.S_ISDIR(entry_info.st_mode) and not stat.S_ISLNK(entry_info.st_mode):
                    stack.append(Path(entry.path))
        shutil.rmtree(trial_dir)
        return True
    except OSError:
        return False


def build_observer(directory: Path, evidence_dir: Path) -> Path:
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    source = directory / "observer.c"
    source.write_text(OBSERVER_C_SOURCE, encoding="utf-8")
    binary = directory / "observer"
    compiler = shutil.which("cc") or shutil.which("gcc")
    if compiler:
        completed = subprocess.run(
            [compiler, "-O2", "-std=c11", "-o", str(binary), str(source)],
            capture_output=True,
            text=True,
            check=False,
            timeout=60,
        )
        if completed.returncode == 0 and binary.is_file():
            os.chmod(binary, 0o700)
            return binary
        (evidence_dir / "observer-build.log").write_text(
            completed.stderr or completed.stdout, encoding="utf-8"
        )
    fallback = directory / "observer.py"
    fallback.write_text(OBSERVER_PY_SOURCE, encoding="utf-8")
    os.chmod(fallback, 0o700)
    return fallback


def scratch_usage_bytes(
    root: Path, skip_paths: Sequence[Path] = ()
) -> tuple[int, int]:
    logical = 0
    allocated = 0
    skipped = {path.resolve() for path in skip_paths}
    stack = [root]
    while stack:
        current = stack.pop()
        try:
            if current.resolve() in skipped:
                continue
        except OSError:
            continue
        try:
            with os.scandir(current) as entries:
                for entry in entries:
                    try:
                        info = entry.stat(follow_symlinks=False)
                    except OSError:
                        continue
                    if stat.S_ISDIR(info.st_mode):
                        stack.append(Path(entry.path))
                    elif stat.S_ISREG(info.st_mode):
                        logical += info.st_size
                        allocated += info.st_blocks * 512
        except OSError:
            continue
    return logical, allocated


def _process_group_rss_kib(pgid: int) -> tuple[int | None, int | None]:
    max_hwm: int | None = None
    max_rss: int | None = None
    pids: set[int] = set()
    stack = [pgid]
    while stack:
        pid = stack.pop()
        if pid in pids:
            continue
        pids.add(pid)
        children_path = Path(f"/proc/{pid}/task/{pid}/children")
        try:
            for token in children_path.read_text(encoding="utf-8", errors="replace").split():
                if token.isdigit():
                    stack.append(int(token))
        except OSError:
            pass
    if len(pids) == 1:
        # The process may not expose per-task children; scan process groups only as
        # a bounded fallback when the children file is unavailable.
        try:
            entries = list(Path("/proc").iterdir())
        except OSError:
            entries = []
        for entry in entries:
            if not entry.name.isdigit():
                continue
            try:
                raw = (entry / "stat").read_text(encoding="utf-8", errors="replace")
                after = raw.rsplit(")", 1)[1].split()
                if len(after) >= 3 and int(after[2]) == pgid:
                    pids.add(int(entry.name))
            except (OSError, ValueError, IndexError):
                continue
    for pid in pids:
        try:
            status = Path(f"/proc/{pid}/status").read_text(encoding="utf-8", errors="replace")
        except OSError:
            continue
        hwm = rss = None
        for line in status.splitlines():
            if line.startswith("VmHWM:"):
                hwm = int(line.split()[1])
            elif line.startswith("VmRSS:"):
                rss = int(line.split()[1])
        if hwm is not None and (max_hwm is None or hwm > max_hwm):
            max_hwm = hwm
        if rss is not None and (max_rss is None or rss > max_rss):
            max_rss = rss
    return max_hwm, max_rss


def _wait4_poll(proc: subprocess.Popen) -> tuple[int | None, Any]:
    if proc.returncode is not None:
        return proc.returncode, None
    try:
        pid, status, rusage = os.wait4(proc.pid, os.WNOHANG)
    except ChildProcessError:
        return proc.poll(), None
    except AttributeError:
        return proc.poll(), None
    if pid == 0:
        return None, None
    try:
        code = os.waitstatus_to_exitcode(status)
    except ValueError:
        code = 1
    proc.returncode = code
    return code, rusage


def _group_live_pids(pgid: int) -> list[int] | None:
    try:
        entries = list(Path("/proc").iterdir())
    except OSError:
        return None
    live: list[int] = []
    for entry in entries:
        if not entry.name.isdigit():
            continue
        try:
            raw = (entry / "stat").read_text(encoding="utf-8", errors="replace")
            after = raw.rsplit(")", 1)[1].split()
            state = after[0]
            pgrp = int(after[2])
        except (OSError, ValueError, IndexError):
            continue
        if pgrp == pgid and state != "Z":
            live.append(int(entry.name))
    return live


def _group_alive(pgid: int) -> bool:
    live = _group_live_pids(pgid)
    if live is not None:
        return bool(live)
    try:
        os.killpg(pgid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    return True


def _ensure_group_exit(pgid: int, grace: float = 1.0) -> dict[str, Any]:
    if not _group_alive(pgid):
        return {"terminated": False, "killed": False, "children_exited": True}
    terminated = False
    killed = False
    try:
        os.killpg(pgid, signal.SIGTERM)
        terminated = True
    except ProcessLookupError:
        return {"terminated": False, "killed": False, "children_exited": True}
    deadline = time.monotonic() + grace
    while time.monotonic() < deadline:
        if not _group_alive(pgid):
            return {"terminated": terminated, "killed": False, "children_exited": True}
        time.sleep(0.02)
    try:
        os.killpg(pgid, signal.SIGKILL)
        killed = True
    except ProcessLookupError:
        return {"terminated": terminated, "killed": False, "children_exited": True}
    deadline = time.monotonic() + 2.0
    while time.monotonic() < deadline:
        if not _group_alive(pgid):
            return {"terminated": terminated, "killed": True, "children_exited": True}
        time.sleep(0.02)
    return {
        "terminated": terminated,
        "killed": killed,
        "children_exited": not _group_alive(pgid),
    }


def _stop_owned_process(proc: subprocess.Popen, grace: float = 2.0) -> dict[str, Any]:
    pgid = proc.pid
    terminated = False
    killed = False
    if proc.returncode is None:
        try:
            os.killpg(pgid, signal.SIGTERM)
            terminated = True
        except ProcessLookupError:
            pass
        deadline = time.monotonic() + grace
        while proc.returncode is None and time.monotonic() < deadline:
            code, _ = _wait4_poll(proc)
            if code is not None:
                break
            time.sleep(0.02)
        if proc.returncode is None:
            try:
                os.killpg(pgid, signal.SIGKILL)
                killed = True
            except ProcessLookupError:
                pass
            kill_deadline = time.monotonic() + 5.0
            while proc.returncode is None and time.monotonic() < kill_deadline:
                code, _ = _wait4_poll(proc)
                if code is not None:
                    break
                time.sleep(0.02)
    cleanup = _ensure_group_exit(pgid, grace=0.5)
    return {
        "terminated": terminated or cleanup["terminated"],
        "killed": killed or cleanup["killed"],
        "children_exited": cleanup["children_exited"],
    }


CANCEL_REQUESTED: dict[str, Any] = {"signal": None}


def _signal_handler(signum, _frame):
    CANCEL_REQUESTED["signal"] = signum


def run_guarded(
    command: Sequence[str],
    *,
    cwd: Path,
    env: dict[str, str],
    stdout_path: Path,
    stderr_path: Path,
    scratch_root: Path,
    budget_bytes: int,
    min_free_bytes: int,
    stage: str,
    partial_path: Path | None = None,
    timeout: float | None = None,
    poll_interval: float | None = None,
    free_fn: Callable[[Path], int | None] | None = None,
    scratch_for_usage: Path | None = None,
    skip_usage_paths: Sequence[Path] = (),
    usage_base_bytes: int = 0,
) -> dict[str, Any]:
    stdout_path.parent.mkdir(parents=True, exist_ok=True)
    stderr_path.parent.mkdir(parents=True, exist_ok=True)
    if poll_interval is None:
        try:
            poll_interval = float(os.environ.get("KANDEV_GO_DIAG_POLL_SECONDS", "0.5"))
        except ValueError:
            poll_interval = 0.5
    poll_interval = max(0.02, poll_interval)
    poll_step = min(0.05, poll_interval)
    free_provider = free_fn or FREE_BYTES_FN
    usage_root = scratch_for_usage or scratch_root
    started_wall = utc_now()
    start = time.monotonic()
    result: dict[str, Any] = {
        "stage": stage,
        "command": [Path(command[0]).name, *command[1:]],
        "started_at": started_wall,
        "finished_at": None,
        "elapsed_seconds": None,
        "accounting_elapsed_seconds": None,
        "returncode": None,
        "exit_code": None,
        "status": "running",
        "stop_reason": None,
        "terminated": False,
        "killed": False,
        "children_exited": None,
        "group_cleanup": None,
        "peak_rss_kib": None,
        "peak_rss_scope": (
            "maximum individual process RSS observed via wait4 ru_maxrss and sampled "
            "/proc VmHWM for the owned process group; never simultaneous tree memory; sampled bound"
        ),
        "samples": [],
        "max_scratch_bytes": 0,
        "min_free_bytes": None,
        "poll_interval_seconds": poll_interval,
        "polling_step_seconds": poll_step,
        "polling_uncertainty_bound_seconds": poll_step,
        "stdout_file": str(stdout_path.name),
        "stderr_file": str(stderr_path.name),
    }
    if partial_path is not None:
        write_json_atomic_private(
            partial_path,
            {"trial_id": partial_path.stem, "stage": stage, "status": "running", "started_at": started_wall},
        )
    with stdout_path.open("wb") as stdout_file, stderr_path.open("wb") as stderr_file:
        try:
            proc = subprocess.Popen(
                list(command),
                cwd=cwd,
                env=env,
                stdin=subprocess.DEVNULL,
                stdout=stdout_file,
                stderr=stderr_file,
                start_new_session=True,
            )
        except OSError as error:
            result.update(
                status="failed",
                stop_reason="spawn_failed",
                exit_code=127,
                children_exited=True,
                finished_at=utc_now(),
                elapsed_seconds=time.monotonic() - start,
                error=str(error),
            )
            if partial_path is not None:
                write_json_atomic_private(partial_path, result)
            return result
        samples: list[dict[str, Any]] = []
        max_scratch = 0
        min_free: int | None = None
        peak_hwm: int | None = None
        rusage_maxrss: int | None = None
        stop_reason: str | None = None
        exit_monotonic: float | None = None
        exit_wall: str | None = None
        exit_code: int | None = None
        next_sample = start + poll_step
        try:
            while True:
                code, rusage = _wait4_poll(proc)
                if rusage is not None and getattr(rusage, "ru_maxrss", None):
                    value = int(rusage.ru_maxrss)
                    rusage_maxrss = value if rusage_maxrss is None else max(rusage_maxrss, value)
                now = time.monotonic()
                if code is not None:
                    exit_monotonic = now
                    exit_wall = utc_now()
                    exit_code = normalize_status(code)
                    break
                if CANCEL_REQUESTED["signal"] is not None:
                    stop_reason = "cancelled"
                elif timeout is not None and now - start > timeout:
                    stop_reason = "timeout"
                elif now >= next_sample:
                    logical_dynamic, allocated_dynamic = scratch_usage_bytes(
                        usage_root, skip_paths=skip_usage_paths
                    )
                    logical = logical_dynamic + usage_base_bytes
                    allocated = allocated_dynamic + usage_base_bytes
                    free = free_provider(cwd)
                    hwm, _ = _process_group_rss_kib(proc.pid)
                    if hwm is not None:
                        peak_hwm = hwm if peak_hwm is None else max(peak_hwm, hwm)
                    sample = {
                        "elapsed_seconds": round(now - start, 6),
                        "scratch_bytes": logical,
                        "scratch_allocated_bytes": allocated,
                        "free_bytes": free,
                        "process_group_vmhwm_kib": peak_hwm,
                    }
                    samples.append(sample)
                    max_scratch = max(max_scratch, logical)
                    if free is not None:
                        min_free = free if min_free is None else min(min_free, free)
                    remaining_budget = max(0, budget_bytes - logical)
                    if logical > budget_bytes:
                        stop_reason = "disk_budget_exceeded"
                    elif free is not None and free < min_free_bytes + remaining_budget:
                        stop_reason = "disk_headroom_exceeded"
                    next_sample = now + poll_interval
                if stop_reason:
                    stop_info = _stop_owned_process(proc)
                    result.update(stop_info)
                    if proc.returncode is None:
                        code, rusage = _wait4_poll(proc)
                        if rusage is not None and getattr(rusage, "ru_maxrss", None):
                            value = int(rusage.ru_maxrss)
                            rusage_maxrss = value if rusage_maxrss is None else max(rusage_maxrss, value)
                    exit_monotonic = time.monotonic()
                    exit_wall = utc_now()
                    exit_code = normalize_status(proc.returncode)
                    break
                time.sleep(poll_step)
            if exit_monotonic is None:
                exit_monotonic = time.monotonic()
                exit_wall = utc_now()
                exit_code = normalize_status(proc.returncode)
            if proc.returncode is None:
                code, rusage = _wait4_poll(proc)
                if rusage is not None and getattr(rusage, "ru_maxrss", None):
                    value = int(rusage.ru_maxrss)
                    rusage_maxrss = value if rusage_maxrss is None else max(rusage_maxrss, value)
                if code is not None:
                    exit_monotonic = time.monotonic()
                    exit_wall = utc_now()
                    exit_code = normalize_status(code)
            cleanup = _ensure_group_exit(proc.pid, grace=1.0)
            result["group_cleanup"] = cleanup
            result["terminated"] = bool(result.get("terminated")) or cleanup["terminated"]
            result["killed"] = bool(result.get("killed")) or cleanup["killed"]
            children_exited = bool(cleanup["children_exited"])
            if not children_exited:
                stop_reason = "children_not_exited"
            final_logical_dynamic, final_allocated_dynamic = scratch_usage_bytes(
                usage_root, skip_paths=skip_usage_paths
            )
            final_logical = final_logical_dynamic + usage_base_bytes
            final_allocated = final_allocated_dynamic + usage_base_bytes
            final_free = free_provider(cwd)
            final_sample = {
                "elapsed_seconds": round(time.monotonic() - start, 6),
                "scratch_bytes": final_logical,
                "scratch_allocated_bytes": final_allocated,
                "free_bytes": final_free,
                "process_group_vmhwm_kib": peak_hwm,
            }
            samples.append(final_sample)
            max_scratch = max(max_scratch, final_logical)
            if final_free is not None:
                min_free = final_free if min_free is None else min(min_free, final_free)
            if stop_reason is None:
                remaining_budget = max(0, budget_bytes - final_logical)
                if final_logical > budget_bytes:
                    stop_reason = "disk_budget_exceeded"
                elif final_free is not None and final_free < min_free_bytes + remaining_budget:
                    stop_reason = "disk_headroom_exceeded"
            peak_values = [value for value in (rusage_maxrss, peak_hwm) if value is not None]
            peak_rss = max(peak_values) if peak_values else None
            accounting_done = time.monotonic()
            if not children_exited:
                status = "stopped"
                stop_reason = "children_not_exited"
            elif stop_reason in ("disk_budget_exceeded", "disk_headroom_exceeded", "timeout"):
                status = "stopped"
            elif stop_reason == "cancelled":
                status = "cancelled"
            elif exit_code == 0:
                status = "ok"
            else:
                status = "failed"
            result.update(
                finished_at=exit_wall or utc_now(),
                elapsed_seconds=round((exit_monotonic or accounting_done) - start, 6),
                accounting_elapsed_seconds=round(accounting_done - (exit_monotonic or accounting_done), 6),
                returncode=proc.returncode,
                exit_code=exit_code,
                status=status,
                stop_reason=stop_reason,
                children_exited=children_exited,
                peak_rss_kib=peak_rss,
                samples=samples,
                max_scratch_bytes=max_scratch,
                min_free_bytes=min_free,
            )
        finally:
            if proc.returncode is None:
                try:
                    stop_info = _stop_owned_process(proc)
                    result.update(stop_info)
                except Exception:
                    pass
            try:
                cleanup = _ensure_group_exit(proc.pid, grace=0.5)
                result["group_cleanup"] = result.get("group_cleanup") or cleanup
                result["children_exited"] = bool(cleanup["children_exited"])
            except Exception:
                result["children_exited"] = False
            if result.get("children_exited") is False:
                result["status"] = "stopped"
                result["stop_reason"] = result.get("stop_reason") or "children_not_exited"
    if partial_path is not None:
        write_json_atomic_private(partial_path, result)
    return result


def merge_intervals(intervals: Sequence[Sequence[float]]) -> list[tuple[float, float]]:
    cleaned: list[tuple[float, float]] = []
    for interval in intervals:
        if len(interval) != 2:
            continue
        start, end = float(interval[0]), float(interval[1])
        if not math.isfinite(start) or not math.isfinite(end) or end < start:
            continue
        cleaned.append((start, end))
    cleaned.sort()
    merged: list[tuple[float, float]] = []
    for start, end in cleaned:
        if not merged or start > merged[-1][1]:
            merged.append((start, end))
        else:
            merged[-1] = (merged[-1][0], max(merged[-1][1], end))
    return merged


def intervals_elapsed(intervals: Sequence[Sequence[float]]) -> float:
    return sum(end - start for start, end in merge_intervals(intervals))


def classify_observer_variant(event: dict[str, Any]) -> dict[str, str]:
    variants = variants_module()
    raw = str(event.get("import_path") or "")
    hint = str(event.get("hint") or "")
    if not raw and hint == "test_binary":
        raw = "unknown.test"
    if not raw:
        return {"owner": "unknown", "import_path": "unknown", "variant": "unknown"}
    try:
        if " [" in raw:
            base, bracket = raw.split(" [", 1)
            bracket = bracket.rstrip("]")
            for_test = bracket[:-5] if bracket.endswith(".test") else bracket
            owner, import_path, variant = variants.variant_kind(
                {"ImportPath": base, "ForTest": for_test, "Name": ""}
            )
        elif hint == "test_binary" or raw.endswith(".test"):
            owner, import_path, variant = variants.variant_kind(
                {"ImportPath": raw, "ForTest": "", "Name": "main"}
            )
        elif hint == "internal_test":
            owner, import_path, variant = variants.variant_kind(
                {"ImportPath": raw, "ForTest": raw, "Name": ""}
            )
        elif raw.endswith("_test") or hint == "external_test":
            owner, import_path, variant = variants.variant_kind(
                {"ImportPath": raw, "ForTest": raw[:-5] if raw.endswith("_test") else "", "Name": ""}
            )
        else:
            owner, import_path, variant = variants.variant_kind(
                {"ImportPath": raw, "ForTest": "", "Name": ""}
            )
    except Exception:
        return {"owner": raw, "import_path": raw, "variant": "unknown"}
    return {"owner": owner, "import_path": import_path, "variant": variant}


def summarize_observer_trace(
    trace_path: Path | None = None,
    *,
    events: Sequence[dict[str, Any]] | None = None,
    trial_id: str | None = None,
    inner_toolexec_present: bool = False,
    waiter_observations: Sequence[dict[str, Any]] | None = None,
    wrapper_events: Sequence[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    reasons: list[str] = []
    malformed = 0
    raw_events: list[dict[str, Any]] = []
    present = events is not None
    if events is None and trace_path is not None:
        if trace_path.is_file():
            present = True
            try:
                lines = trace_path.read_text(encoding="utf-8", errors="replace").splitlines()
            except OSError:
                lines = []
                reasons.append("observer trace is unreadable")
            for line in lines:
                if not line.strip():
                    continue
                try:
                    record = json.loads(line)
                except json.JSONDecodeError:
                    malformed += 1
                    continue
                if not isinstance(record, dict):
                    malformed += 1
                    continue
                raw_events.append(record)
        else:
            present = False
    elif events is not None:
        for record in events:
            if isinstance(record, dict):
                raw_events.append(record)
            else:
                malformed += 1
    if malformed:
        reasons.append(f"{malformed} malformed observer event record(s)")
    compile_intervals: list[tuple[float, float]] = []
    link_intervals: list[tuple[float, float]] = []
    compile_events: list[dict[str, Any]] = []
    link_events: list[dict[str, Any]] = []
    tool_probes = 0
    invalid_intervals = 0
    for record in raw_events:
        if trial_id is not None and record.get("trial") and record.get("trial") != trial_id:
            continue
        if record.get("probe") is True:
            tool_probes += 1
            continue
        try:
            start_ns = int(record.get("start_ns"))
            end_ns = int(record.get("end_ns"))
        except (TypeError, ValueError):
            invalid_intervals += 1
            continue
        if end_ns < start_ns:
            invalid_intervals += 1
            continue
        tool = str(record.get("tool") or "")
        interval = (start_ns / 1e9, end_ns / 1e9)
        if tool == "compile":
            compile_intervals.append(interval)
            compile_events.append(record)
        elif tool == "link":
            link_intervals.append(interval)
            link_events.append(record)
    if invalid_intervals:
        reasons.append(f"{invalid_intervals} observer event record(s) had invalid intervals")
    complete = present and malformed == 0 and invalid_intervals == 0
    if not present:
        reasons.append("observer trace is missing; tool timings are unknown")
    elif not raw_events:
        complete = False
        reasons.append("observer trace contains no tool events; zero work cannot be distinguished from missing instrumentation")
    variants: dict[tuple[str, str, str], int] = {}
    for record in compile_events:
        classified = classify_observer_variant(record)
        key = (classified["owner"], classified["import_path"], classified["variant"])
        variants[key] = variants.get(key, 0) + 1
    linked_outputs: dict[tuple[str, str, str, str, str], int] = {}
    link_intervals_by_output: dict[tuple[str, str, str, str, str], list[tuple[float, float]]] = {}
    for record in link_events:
        output = str(record.get("output") or "unknown")
        import_path = str(record.get("import_path") or "")
        goos = str(record.get("goos") or "")
        goarch = str(record.get("goarch") or "")
        cgo_enabled = str(record.get("cgo_enabled") or "")
        key = (output, import_path, goos, goarch, cgo_enabled)
        linked_outputs[key] = linked_outputs.get(key, 0) + 1
        try:
            start_ns = int(record.get("start_ns"))
            end_ns = int(record.get("end_ns"))
        except (TypeError, ValueError):
            continue
        if end_ns >= start_ns:
            link_intervals_by_output.setdefault(key, []).append(
                (start_ns / 1e9, end_ns / 1e9)
            )
    has_valid_trace = present and bool(raw_events)
    compile_interval = intervals_elapsed(compile_intervals) if has_valid_trace else None
    compile_work = (
        sum(end - start for start, end in compile_intervals) if has_valid_trace else None
    )
    link_interval = intervals_elapsed(link_intervals) if has_valid_trace else None
    link_work = sum(end - start for start, end in link_intervals) if has_valid_trace else None
    wait_intervals: list[tuple[float, float]] = []
    ignored_waits = 0
    for source, records in (("wrapper", wrapper_events or ()), ("waiter", waiter_observations or ())):
        for record in records:
            if not isinstance(record, dict):
                continue
            kind = record.get("kind") or record.get("type")
            if kind not in ("compiler_lock_wait", "lock_wait"):
                continue
            record_trial = record.get("trial_id") or record.get("trial")
            if trial_id is not None and record_trial != trial_id:
                ignored_waits += 1
                continue
            if source == "waiter" and record.get("source") not in (None, "owned_waiter"):
                ignored_waits += 1
                continue
            if source == "wrapper" and record.get("source") not in (None, "wrapper"):
                ignored_waits += 1
                continue
            try:
                start = float(record.get("start"))
                end = float(record.get("end"))
            except (TypeError, ValueError):
                continue
            if end >= start:
                wait_intervals.append((start, end))
    if wait_intervals:
        queue_wait = intervals_elapsed(wait_intervals)
        queue_wait_work = sum(end - start for start, end in wait_intervals)
        queue_wait_source = "attributable wrapper/owned waiter observations"
        queue_wait_reason = None
    else:
        queue_wait = None
        queue_wait_work = None
        queue_wait_source = None
        queue_wait_reason = (
            "no attributable wrapper wait or owned waiter observations; "
            "host lock counts cannot time a command"
        )
        if inner_toolexec_present:
            queue_wait_reason += "; unresolved wrapper wait inside tool intervals"
    return {
        "present": present,
        "complete": complete,
        "reasons": reasons,
        "malformed_records": malformed,
        "invalid_intervals": invalid_intervals,
        "raw_events": len(raw_events),
        "tool_probes": tool_probes,
        "compile": {
            "invocations": len(compile_intervals) if has_valid_trace else None,
            "interval_seconds": compile_interval,
            "work_seconds": compile_work,
            "variants": [
                {"owner": key[0], "import_path": key[1], "variant": key[2], "invocations": count}
                for key, count in sorted(variants.items())
            ],
            "sampled_lower_bound": malformed > 0 or invalid_intervals > 0,
        },
        "link": {
            "invocations": len(link_intervals) if has_valid_trace else None,
            "interval_seconds": link_interval,
            "work_seconds": link_work,
            "outputs": [
                {
                    "output": output,
                    "import_path": import_path,
                    "goos": goos,
                    "goarch": goarch,
                    "cgo_enabled": cgo_enabled,
                    "invocations": count,
                    "interval_seconds": intervals_elapsed(
                        link_intervals_by_output.get((output, import_path, goos, goarch, cgo_enabled), [])
                    ),
                    "work_seconds": sum(
                        end - start
                        for start, end in link_intervals_by_output.get(
                            (output, import_path, goos, goarch, cgo_enabled), []
                        )
                    ),
                }
                for (output, import_path, goos, goarch, cgo_enabled), count in sorted(
                    linked_outputs.items()
                )
            ],
            "sampled_lower_bound": malformed > 0 or invalid_intervals > 0,
        },
        "queue_wait_seconds": queue_wait,
        "queue_wait_work_seconds": queue_wait_work,
        "queue_wait_source": queue_wait_source,
        "queue_wait_reason": queue_wait_reason,
        "unresolved_wrapper_wait_inside_tool_intervals": bool(inner_toolexec_present),
        "ignored_unrelated_waits": ignored_waits,
    }


def parse_test_output(
    stdout_text: str, test_name: str, returncode: int
) -> dict[str, Any]:
    pass_pattern = re.compile(rf"^--- PASS: {re.escape(test_name)}(?:\s|$)", re.MULTILINE)
    skip_pattern = re.compile(rf"^--- SKIP: {re.escape(test_name)}(?:\s|$)", re.MULTILINE)
    fail_pattern = re.compile(rf"^--- FAIL: {re.escape(test_name)}(?:\s|$)", re.MULTILINE)
    pass_observed = bool(pass_pattern.search(stdout_text))
    skip_observed = bool(skip_pattern.search(stdout_text))
    fail_observed = bool(fail_pattern.search(stdout_text))
    reasons: list[str] = []
    if returncode != 0:
        reasons.append(f"test binary exited with status {returncode}")
    if skip_observed:
        reasons.append("selected test was skipped")
    if fail_observed:
        reasons.append("selected test reported FAIL")
    if not pass_observed:
        reasons.append("matching PASS line for the selected test is missing")
    return {
        "passed": not reasons and pass_observed and not skip_observed,
        "pass_observed": pass_observed,
        "skip_observed": skip_observed,
        "fail_observed": fail_observed,
        "returncode": returncode,
        "reasons": reasons,
    }


def compare_observed_rebuilds(
    cold_attribution: dict[str, Any],
    condition_attribution: dict[str, Any],
    *,
    changed_inputs: Sequence[str] = (),
    test_only_edit: bool = False,
) -> dict[str, Any]:
    def variants(attribution: dict[str, Any]) -> set[tuple[str, str, str]]:
        return {
            (item["owner"], item["import_path"], item["variant"])
            for item in attribution.get("compile", {}).get("variants", [])
        }

    cold = variants(cold_attribution)
    observed = variants(condition_attribution)
    added = sorted(observed - cold)
    missing = sorted(cold - observed)
    linked = [item["output"] for item in condition_attribution.get("link", {}).get("outputs", [])]
    return {
        "observed_rebuilt_packages": [
            {"owner": owner, "import_path": path, "variant": variant}
            for owner, path, variant in sorted(observed)
        ],
        "added_since_cold": [
            {"owner": owner, "import_path": path, "variant": variant}
            for owner, path, variant in added
        ],
        "not_rebuilt_since_cold": [
            {"owner": owner, "import_path": path, "variant": variant}
            for owner, path, variant in missing
        ],
        "observed_linked_outputs": linked,
        "inferred_input_changes": list(changed_inputs),
        "production_fanout_established": False if test_only_edit else None,
        "production_fanout_note": (
            "test-only edit affects the test variant; production fan-out is not established"
            if test_only_edit
            else "fan-out inferred from inventory only; consumers outside the measured command have unknown rebuild status"
        ),
    }


def potential_consumers_from_graphs(
    graphs: dict[str, Any] | None,
    paths: Sequence[str],
    root: Path,
    *,
    test_only: bool = False,
) -> dict[str, Any]:
    if test_only:
        return {
            "status": "not_established",
            "scope": "test_only",
            "consumers": [],
            "reason": "a test-only edit does not establish production fan-out",
        }
    if not graphs:
        return {
            "status": "unknown",
            "scope": "unknown",
            "consumers": [],
            "reason": "reverse dependency inventory is unavailable",
        }
    try:
        affected = ci_dependencies_module().affected(graphs, list(paths), root)
    except Exception as error:
        return {
            "status": "unknown",
            "scope": "unknown",
            "consumers": [],
            "reason": f"reverse dependency inventory failed: {type(error).__name__}",
        }
    if affected is None:
        return {
            "status": "unknown",
            "scope": "unknown",
            "consumers": [],
            "reason": "reverse dependency inventory is incomplete or lacks a platform graph",
        }
    return {
        "status": "known",
        "scope": "inventory_linux_windows_tags_fts5",
        "consumers": affected,
        "reason": "consumers outside the measured command still have unknown rebuild status",
    }


def parse_ci_cache_log(text: str) -> dict[str, Any]:
    clean = text.lstrip("\ufeff")
    clean = ANSI_ESCAPE.sub("", clean)
    identity: dict[str, str] = {}
    for key in ("moduleKey", "buildPrefix", "buildKey", "lintPrefix", "lintKey"):
        match = re.search(rf'"{key}"\s*:\s*"([^"]+)"', clean)
        if match:
            identity[key] = match.group(1)
    restored = re.findall(r"Cache restored from key:\s*(\S+)", clean)
    saved = re.findall(r"Cache saved with key:\s*(\S+)", clean)
    not_found_lines = re.findall(r"Cache not found for input keys:\s*([^\r\n]+)", clean)
    not_found: list[str] = []
    for line in not_found_lines:
        not_found.extend(item.strip() for item in line.split(",") if item.strip())
    exact_hits = re.findall(
        r"Go cache exact hits:\s*modules=([^,\s]+),\s*compilation=([^.\s]+)", clean
    )
    cache_sizes = re.findall(r"Cache Size:\s*~?([0-9.]+)\s*([KMG]i?B|B)", clean)
    module_key = identity.get("moduleKey")
    build_key = identity.get("buildKey")
    build_prefix = identity.get("buildPrefix")
    lint_key = identity.get("lintKey")
    lint_prefix = identity.get("lintPrefix")

    def classify(key: str | None, prefix: str | None) -> dict[str, Any]:
        if not key:
            return {"state": "unknown", "exact": None, "fallback": None, "reason": "cache key missing from log"}
        if key in restored:
            return {"state": "hit_exact", "exact": True, "fallback": False, "key": key}
        if prefix:
            fallback = next((item for item in restored if item.startswith(prefix) and item != key), None)
            if fallback:
                return {"state": "hit_fallback", "exact": False, "fallback": True, "key": fallback}
        if key in not_found or any(item.startswith(key) for item in not_found):
            return {"state": "miss", "exact": False, "fallback": False, "key": key}
        return {"state": "unknown", "exact": None, "fallback": None, "key": key}

    family = None
    if identity.get("buildPrefix"):
        match = re.match(
            r"^go-build-v2-(static|test-[1-4]|repository-[1-3]|postgres-packages|postgres-[1-3]|ambient|e2e-helpers|e2e-build)-",
            identity["buildPrefix"],
        )
        if match:
            family = match.group(1)
    return {
        "identity": identity,
        "family": family,
        "key_components": {
            "exact_key": "buildKey/lintKey include the day; buildPrefix/lintPrefix are restore fallback prefixes",
            "toolchain_recipe_configuration": "embedded in hashed key components; individual inputs are not printed in the log",
        },
        "restored_keys": restored,
        "saved_keys": saved,
        "not_found_keys": not_found,
        "modules": classify(module_key, None),
        "build": classify(build_key, build_prefix),
        "lint": classify(lint_key, lint_prefix),
        "exact_hits_line": (
            {"modules": exact_hits[-1][0], "compilation": exact_hits[-1][1]}
            if exact_hits and "%" not in exact_hits[-1][0] and "%" not in exact_hits[-1][1]
            else None
        ),
        "cache_sizes": [{"value": float(value), "unit": unit} for value, unit in cache_sizes],
        "log_sha256": sha256_text(text),
    }


def retry_cache_benefit(attempts: Sequence[dict[str, Any]]) -> dict[str, Any]:
    if not attempts:
        return {"established": False, "reason": "no cache attempts available", "attempts": []}
    rows = []
    any_hit = False
    for attempt in attempts:
        cache = attempt.get("cache") or {}
        modules = cache.get("modules", {})
        build = cache.get("build", {})
        lint = cache.get("lint", {})
        hit = any(item.get("state") in ("hit_exact", "hit_fallback") for item in (modules, build, lint))
        any_hit = any_hit or hit
        rows.append(
            {
                "attempt": attempt.get("run_attempt"),
                "job_id": attempt.get("job_id"),
                "modules": modules.get("state", "unknown"),
                "build": build.get("state", "unknown"),
                "lint": lint.get("state", "unknown"),
                "writer_eligible": attempt.get("writer_eligible"),
                "writer_reason": attempt.get("writer_reason"),
            }
        )
    compilation_or_lint_hit = any(
        row["build"] in ("hit_exact", "hit_fallback") or row["lint"] in ("hit_exact", "hit_fallback")
        for row in rows
    )
    return {
        "established": compilation_or_lint_hit,
        "reason": (
            "compilation or lint cache hit observed"
            if compilation_or_lint_hit
            else "retries missed compilation and lint keys; a retry cannot establish a cache benefit"
        ),
        "attempts": rows,
    }


def timestamp_seconds(value: str | None) -> _dt.datetime | None:
    if not value:
        return None
    try:
        parsed = _dt.datetime.fromisoformat(value.replace("Z", "+00:00"))
        return parsed if parsed.tzinfo else None
    except (ValueError, TypeError):
        return None


def ready_delay_summary(run: dict[str, Any], job: dict[str, Any], changes_job: dict[str, Any] | None) -> dict[str, Any]:
    started = timestamp_seconds(job.get("started_at"))
    created = timestamp_seconds(job.get("created_at"))
    completed = timestamp_seconds(job.get("completed_at"))
    run_started = timestamp_seconds(run.get("run_started_at"))
    created_run = timestamp_seconds(run.get("created_at"))
    prereq_completed = timestamp_seconds(changes_job.get("completed_at")) if changes_job else None
    raw_ready = prereq_completed or run_started
    raw_delay = (
        (started - raw_ready).total_seconds()
        if started is not None and raw_ready is not None
        else None
    )
    local_ready = raw_ready
    if local_ready is not None and run_started is not None:
        local_ready = max(local_ready, run_started)
    local_delay = (
        (started - local_ready).total_seconds()
        if started is not None and local_ready is not None
        else None
    )
    return {
        "job_created_at": job.get("created_at"),
        "job_started_at": job.get("started_at"),
        "job_completed_at": job.get("completed_at"),
        "prerequisite_completed_at": changes_job.get("completed_at") if changes_job else None,
        "prerequisite_reused_before_attempt": bool(
            prereq_completed and run_started and prereq_completed < run_started
        ),
        "ready_delay_from_prerequisite_seconds": raw_delay,
        "attempt_local_ready_delay_seconds": local_delay,
        "job_creation_to_runner_start_seconds": (
            (started - created).total_seconds() if started and created else None
        ),
        "job_execution_seconds": (
            (completed - started).total_seconds() if completed and started else None
        ),
        "run_started_at": run.get("run_started_at"),
        "run_created_at": run.get("created_at"),
    }


def summarize_steps(job: dict[str, Any]) -> list[dict[str, Any]]:
    rows = []
    for step in job.get("steps", []):
        start = timestamp_seconds(step.get("started_at"))
        end = timestamp_seconds(step.get("completed_at"))
        rows.append(
            {
                "number": step.get("number"),
                "name": step.get("name"),
                "status": step.get("status"),
                "conclusion": step.get("conclusion"),
                "started_at": step.get("started_at"),
                "completed_at": step.get("completed_at"),
                "seconds": (end - start).total_seconds() if start and end and end >= start else None,
            }
        )
    return rows


def cache_state(path: Path) -> dict[str, Any]:
    if not path.exists():
        return {"exists": False, "files": 0, "bytes": 0, "allocated_bytes": 0}
    files = 0
    logical = 0
    allocated = 0
    stack = [path]
    while stack:
        current = stack.pop()
        try:
            with os.scandir(current) as entries:
                for entry in entries:
                    try:
                        info = entry.stat(follow_symlinks=False)
                    except OSError:
                        continue
                    if stat.S_ISDIR(info.st_mode):
                        stack.append(Path(entry.path))
                    elif stat.S_ISREG(info.st_mode):
                        files += 1
                        logical += info.st_size
                        allocated += info.st_blocks * 512
        except OSError:
            continue
    return {
        "exists": True,
        "files": files,
        "bytes": logical,
        "allocated_bytes": allocated,
    }


def apply_single_line_edit(
    path: Path,
    relative: str,
    marker: str,
    *,
    test_file: bool = False,
) -> dict[str, Any]:
    original_bytes = path.read_bytes()
    try:
        original = original_bytes.decode("utf-8")
    except UnicodeDecodeError as error:
        raise DiagnosticsError("selected edit file is not valid UTF-8") from error
    lines = original.splitlines(keepends=True)
    selected: int | None = None
    for index, raw_line in enumerate(lines):
        line = raw_line.rstrip("\r\n")
        stripped = line.strip()
        if not stripped or stripped.startswith("//") or stripped.startswith("/*"):
            continue
        if test_file:
            if re.match(r"^func\s+Test[A-Za-z0-9_]+\s*\(", line):
                selected = index
                break
        else:
            if re.match(r"^(func|type|var|const)\s+", line):
                selected = index
                break
    if selected is None:
        raise DiagnosticsError("unable to find a safe active line for the deterministic edit")
    raw_line = lines[selected]
    newline = ""
    if raw_line.endswith("\r\n"):
        newline = "\r\n"
        body = raw_line[:-2]
    elif raw_line.endswith("\n"):
        newline = "\n"
        body = raw_line[:-1]
    else:
        body = raw_line
    comment = f" // go-build-diagnostics: {marker}"
    if body.endswith("//"):
        comment = f" go-build-diagnostics: {marker}"
    edited_body = body + comment
    lines[selected] = edited_body + newline
    edited = "".join(lines)
    diff = list(
        difflib.unified_diff(
            original.splitlines(keepends=True),
            edited.splitlines(keepends=True),
            fromfile=relative,
            tofile=relative,
            n=3,
        )
    )
    removed = sum(1 for line in diff if line.startswith("-") and not line.startswith("---"))
    added = sum(1 for line in diff if line.startswith("+") and not line.startswith("+++"))
    if removed != 1 or added != 1:
        raise DiagnosticsError("deterministic edit did not change exactly one line")
    temporary = path.with_name(f".{path.name}.{secrets.token_hex(4)}.tmp")
    temporary.write_bytes(edited.encode("utf-8"))
    os.replace(temporary, path)
    return {
        "relative_path": relative,
        "line_number": selected + 1,
        "marker": marker,
        "before_sha256": sha256_bytes(original_bytes),
        "after_sha256": sha256_text(edited),
        "changed_lines": 1,
        "patch_text": "".join(diff),
        "patch_sha256": sha256_text("".join(diff)),
        "original_text": original,
    }


def restore_pristine_file(path: Path, original_text: str, expected_sha: str) -> None:
    temporary = path.with_name(f".{path.name}.{secrets.token_hex(4)}.tmp")
    temporary.write_bytes(original_text.encode("utf-8"))
    os.replace(temporary, path)
    if sha256_file(path) != expected_sha:
        raise DiagnosticsError("restored file does not match pristine bytes")


def measurement_env(
    state: "RunState",
    *,
    cache: Path,
    gotmp: Path,
    tmp: Path,
    flags: Sequence[str],
    events: Path | None,
    trial_id: str,
) -> dict[str, str]:
    env = git_env()
    for key in (
        "GOCACHE",
        "GOTMPDIR",
        "GOFLAGS",
        "GOPROXY",
        "GOSUMDB",
        "GONOSUMDB",
        "GOPRIVATE",
        "GONOPROXY",
        "GOENV",
        "GOWORK",
        "GO111MODULE",
        "TMPDIR",
    ):
        env.pop(key, None)
    env.update(
        {
            "GOCACHE": str(cache),
            "GOTMPDIR": str(gotmp),
            "TMPDIR": str(tmp),
            "GOPROXY": "off",
            "GOSUMDB": "off",
            "GOTOOLCHAIN": "local",
            "GOWORK": "off",
            "GOENV": "off",
            "GOFLAGS": " ".join(flags),
        }
    )
    if state.config["module_cache"]:
        env["GOMODCACHE"] = state.config["module_cache"]
    if state.config["cgo_enabled"]:
        env["CGO_ENABLED"] = state.config["cgo_enabled"]
    if state.config["goos"] and state.config["goos"] != "unknown":
        env["GOOS"] = state.config["goos"]
    if state.config["goarch"] and state.config["goarch"] != "unknown":
        env["GOARCH"] = state.config["goarch"]
    if state.config["inner_toolexec"]:
        env["KANDEV_GO_DIAG_INNER_TOOLEXEC"] = state.config["inner_toolexec"]
    if events is not None:
        env["KANDEV_GO_DIAG_EVENTS"] = str(events)
        env["KANDEV_GO_DIAG_TRIAL"] = trial_id
    else:
        env.pop("KANDEV_GO_DIAG_EVENTS", None)
        env.pop("KANDEV_GO_DIAG_TRIAL", None)
    return env


@dataclasses.dataclass
class RunState:
    run_id: str
    repo_root: Path
    run_dir: Path
    evidence_dir: Path
    scratch_root: Path
    marker_digest: str
    snapshot_root: Path
    snapshot_meta: dict[str, Any]
    config: dict[str, Any]
    budget_bytes: int
    min_free_bytes: int
    observer_path: Path
    commit: str
    tree_sha: str
    started_at: str
    free_fn: Callable[[Path], int | None] = FREE_BYTES_FN
    waiter_observations: list[dict[str, Any]] = dataclasses.field(default_factory=list)
    trials: list[dict[str, Any]] = dataclasses.field(default_factory=list)
    raw_evidence_files: list[str] = dataclasses.field(default_factory=list)
    static_scratch_bytes: int = 0
    uncertain_children: bool = False

    def trace_path(self, trial_id: str, condition: str) -> Path:
        path = self.evidence_dir / "traces" / f"{trial_id}-{condition}.jsonl"
        path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        return path

    def log_path(self, trial_id: str, stage: str) -> Path:
        path = self.evidence_dir / "logs" / f"{trial_id}-{stage}.log"
        path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        return path

    def patch_path(self, trial_id: str, kind: str) -> Path:
        path = self.evidence_dir / "patches" / f"{trial_id}-{kind}.patch"
        path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        return path

    def partial_path(self, trial_id: str) -> Path:
        return self.evidence_dir / f"partial-{trial_id}.json"

    def trial_dir(self, trial_id: str) -> Path:
        path = self.scratch_root / "trials" / trial_id
        path.mkdir(parents=True, exist_ok=True, mode=0o700)
        os.chmod(path, 0o700)
        return path

    def free(self, _path: Path | None = None) -> int | None:
        return self.free_fn(self.run_dir)

    def write_partial(self, trial_id: str, data: dict[str, Any]) -> None:
        write_json_atomic_private(self.partial_path(trial_id), data)


def _guarded(
    state: RunState,
    command: Sequence[str],
    *,
    cwd: Path,
    env: dict[str, str],
    trial_id: str,
    stage: str,
    timeout: float | None = None,
) -> dict[str, Any]:
    check_quiet_boundary(state, stage)
    result = run_guarded(
        command,
        cwd=cwd,
        env=env,
        stdout_path=state.log_path(trial_id, f"{stage}.stdout"),
        stderr_path=state.log_path(trial_id, f"{stage}.stderr"),
        scratch_root=state.scratch_root,
        scratch_for_usage=state.scratch_root,
        budget_bytes=state.budget_bytes,
        min_free_bytes=state.min_free_bytes,
        stage=stage,
        partial_path=state.partial_path(trial_id),
        timeout=timeout,
        free_fn=lambda _cwd: state.free(),
        skip_usage_paths=(state.snapshot_root,),
        usage_base_bytes=state.static_scratch_bytes,
    )
    if result.get("children_exited") is False:
        state.uncertain_children = True
    return result


def check_resource_limits(state: RunState, stage: str) -> int:
    dynamic, _allocated = scratch_usage_bytes(
        state.scratch_root, skip_paths=(state.snapshot_root,)
    )
    logical = dynamic + state.static_scratch_bytes
    free = state.free()
    if logical > state.budget_bytes:
        raise TrialAborted(
            "disk_budget_exceeded",
            f"between stages at {stage}: private scratch {logical} bytes exceeds budget {state.budget_bytes}",
        )
    if free is not None and free < state.min_free_bytes:
        raise TrialAborted(
            "disk_headroom_exceeded",
            f"between stages at {stage}: free bytes {free} below minimum {state.min_free_bytes}",
        )
    return logical


def check_quiet_boundary(state: RunState, stage: str) -> None:
    logical = check_resource_limits(state, stage)
    if state.uncertain_children:
        raise TrialAborted(
            "children_not_exited",
            f"{stage}: previous owned process group exit could not be confirmed",
        )
    reasons, checks = quiet_host_checks(
        state.budget_bytes,
        state.min_free_bytes,
        consumed_scratch_bytes=logical,
        free_probe=lambda: state.free(),
    )
    if reasons:
        state.write_partial(
            f"boundary-{stage.replace(' ', '_')}",
            {
                "stage": stage,
                "status": "stopped",
                "stop_reason": "contention",
                "reasons": reasons,
                "checks": checks,
            },
        )
        raise TrialAborted("contention", f"{stage}: " + "; ".join(reasons))


def _sanitized_build_result(result: dict[str, Any]) -> dict[str, Any]:
    return {
        "stage": result.get("stage"),
        "status": result.get("status"),
        "exit_code": result.get("exit_code"),
        "elapsed_seconds": result.get("elapsed_seconds"),
        "peak_rss_kib": result.get("peak_rss_kib"),
        "peak_rss_scope": result.get("peak_rss_scope"),
        "max_scratch_bytes": result.get("max_scratch_bytes"),
        "min_free_bytes": result.get("min_free_bytes"),
        "stop_reason": result.get("stop_reason"),
        "terminated": result.get("terminated"),
        "killed": result.get("killed"),
        "children_exited": result.get("children_exited"),
        "group_cleanup": result.get("group_cleanup"),
        "accounting_elapsed_seconds": result.get("accounting_elapsed_seconds"),
        "polling_step_seconds": result.get("polling_step_seconds"),
        "polling_uncertainty_bound_seconds": result.get("polling_uncertainty_bound_seconds"),
        "samples": result.get("samples", []),
    }


def _activity_snapshot() -> dict[str, Any]:
    return {
        "loadavg": read_loadavg(),
        "peer_build_count": scan_peer_activity().get("count"),
    }


def _trial_contaminated(start: dict[str, Any], end: dict[str, Any]) -> tuple[bool, list[str]]:
    reasons: list[str] = []
    start_peers = start.get("peer_build_count")
    end_peers = end.get("peer_build_count")
    if (end_peers or 0) > 0:
        reasons.append(f"peer build activity observed at trial finish ({end_peers})")
    if start_peers is not None and end_peers is not None and end_peers > start_peers:
        reasons.append("peer build count increased during trial")
    end_load = end.get("loadavg")
    threshold = max(1.0, (os.cpu_count() or 1) * 0.5)
    if end_load and max(end_load[0], end_load[1]) > threshold:
        reasons.append(f"host load exceeded quiet threshold at trial finish ({end_load[0]:.2f})")
    return bool(reasons), reasons


def _record_trial(state: RunState, trial: dict[str, Any]) -> None:
    state.trials.append(trial)
    write_json_atomic_private(
        state.evidence_dir / f"trial-{trial['trial_id']}.json",
        trial,
    )


def _abort_trial(state: RunState, trial_id: str, reason: str, detail: str) -> None:
    partial = state.partial_path(trial_id)
    existing: dict[str, Any] = {}
    if partial.is_file():
        try:
            existing = json.loads(partial.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError):
            existing = {}
    existing.update(
        {
            "trial_id": trial_id,
            "status": "aborted",
            "stop_reason": reason,
            "detail": detail,
            "updated_at": utc_now(),
        }
    )
    state.write_partial(trial_id, existing)


def _remove_owned_output(output: Path, output_dir: Path) -> bool:
    if not output.exists() and not output.is_symlink():
        return False
    info = os.lstat(output)
    if stat.S_ISLNK(info.st_mode) or not stat.S_ISREG(info.st_mode):
        raise DiagnosticsError("owned output path is not a regular file")
    try:
        output.resolve().relative_to(output_dir.resolve())
    except ValueError as error:
        raise DiagnosticsError("owned output path escapes the trial output directory") from error
    if info.st_uid != os.geteuid():
        raise DiagnosticsError("owned output path is not owned by the current user")
    output.unlink()
    if output.exists() or output.is_symlink():
        raise DiagnosticsError("owned output removal did not leave the path absent")
    return True


def run_package_condition(
    state: RunState,
    spec: dict[str, Any],
    trial_id: str,
    condition: str,
    sample_index: int,
    *,
    cache: Path,
    gotmp: Path,
    tmp: Path,
    output: Path,
    instrumented: bool,
    prebuild_output_exists: bool | None = None,
    output_removed_before_build: bool = False,
) -> dict[str, Any]:
    trace = state.trace_path(trial_id, condition) if instrumented else None
    if trace is not None:
        try:
            trace.unlink()
        except OSError:
            pass
    flags = effective_flags(state.config, state.observer_path, instrumented=instrumented)
    attributes = flags_attributes(flags)
    env = measurement_env(
        state,
        cache=cache,
        gotmp=gotmp,
        tmp=tmp,
        flags=flags,
        events=trace,
        trial_id=trial_id,
    )
    cache_before = cache_state(cache)
    condition_result: dict[str, Any] = {
        "trial_id": trial_id,
        "package_id": spec["id"],
        "condition": condition,
        "sample": sample_index,
        "instrumented": instrumented,
        "status": "running",
        "selector": spec["test"],
        "test_file": spec["test_file"],
        "production_file": spec["production_file"],
        "tags": "fts5",
        "inherited_tags": attributes["inherited_tags"],
        "race": attributes["race"],
        "flags_sanitized": sanitized_flags(flags),
        "prebuild_output_exists": prebuild_output_exists,
        "output_removed_before_build": output_removed_before_build,
        "cache": {
            "state": "cold" if condition == "cold" else "retained",
            "before": cache_before,
            "retained_from_previous": condition != "cold",
        },
        "build": None,
        "test_run": None,
        "attribution": None,
        "edit": None,
        "output": None,
        "gaps": [],
        "reasons": [],
    }
    build_stage = f"{condition}-build"
    build = _guarded(
        state,
        [
            "go",
            "test",
            "-c",
            "-trimpath",
            "-tags",
            "fts5",
            "-o",
            str(output),
            "./" + spec["relative"],
        ],
        cwd=state.snapshot_root / "apps" / "backend",
        env=env,
        trial_id=trial_id,
        stage=build_stage,
    )
    condition_result["build"] = _sanitized_build_result(build)
    if build["status"] in ("stopped", "cancelled"):
        raise TrialAborted(
            build.get("stop_reason") or build["status"],
            f"during {spec['id']} {condition} build",
        )
    if build["exit_code"] != 0:
        condition_result["status"] = "failed"
        condition_result["reasons"].append(f"build exited with status {build['exit_code']}")
        condition_result["gaps"].append("build failed; test execution not attempted")
        condition_result["cache"]["after"] = cache_state(cache)
        condition_result["attribution"] = summarize_observer_trace(
            trace,
            trial_id=trial_id,
            inner_toolexec_present=bool(state.config["inner_toolexec"]),
            waiter_observations=state.waiter_observations,
        ) if instrumented else {
            "present": False,
            "complete": False,
            "reasons": ["uninstrumented control"],
            "compile": {"invocations": None, "interval_seconds": None, "work_seconds": None, "variants": []},
            "link": {"invocations": None, "interval_seconds": None, "work_seconds": None, "outputs": []},
            "queue_wait_seconds": None,
            "queue_wait_reason": "uninstrumented control",
            "unresolved_wrapper_wait_inside_tool_intervals": False,
        }
        return condition_result
    if not output.is_file():
        condition_result["status"] = "failed"
        condition_result["reasons"].append("build succeeded without producing the owned output binary")
        condition_result["gaps"].append("missing test binary; test execution not attempted")
        condition_result["cache"]["after"] = cache_state(cache)
        return condition_result
    condition_result["output"] = {
        "sha256": sha256_file(output),
        "bytes": output.stat().st_size,
    }
    test_stage = f"{condition}-test"
    test_env = dict(env)
    test_env.pop("KANDEV_GO_DIAG_EVENTS", None)
    test_env.pop("KANDEV_GO_DIAG_TRIAL", None)
    test_run = _guarded(
        state,
        [
            str(output),
            "-test.v",
            "-test.count=1",
            "-test.run",
            f"^{spec['test']}$",
        ],
        cwd=state.snapshot_root / "apps" / "backend" / spec["relative"],
        env=test_env,
        trial_id=trial_id,
        stage=test_stage,
    )
    condition_result["test_run"] = _sanitized_build_result(test_run)
    if test_run["status"] in ("stopped", "cancelled"):
        raise TrialAborted(
            test_run.get("stop_reason") or test_run["status"],
            f"during {spec['id']} {condition} test execution",
        )
    stdout_log = state.log_path(trial_id, f"{test_stage}.stdout")
    try:
        stdout_text = stdout_log.read_text(encoding="utf-8", errors="replace")
    except OSError:
        stdout_text = ""
    test_verification = parse_test_output(
        stdout_text, spec["test"], normalize_status(test_run["returncode"])
    )
    condition_result["test_run"].update(test_verification)
    condition_result["test_run"]["stdout_sha256"] = sha256_text(stdout_text)
    if not test_verification["passed"]:
        condition_result["status"] = "failed"
        condition_result["reasons"].extend(test_verification["reasons"])
        condition_result["gaps"].append("required test PASS was not verified")
    else:
        condition_result["status"] = "pass"
    condition_result["cache"]["after"] = cache_state(cache)
    if instrumented:
        condition_result["attribution"] = summarize_observer_trace(
            trace,
            trial_id=trial_id,
            inner_toolexec_present=bool(state.config["inner_toolexec"]),
            waiter_observations=state.waiter_observations,
        )
    else:
        condition_result["attribution"] = {
            "present": False,
            "complete": False,
            "reasons": ["uninstrumented matched control"],
            "compile": {"invocations": None, "interval_seconds": None, "work_seconds": None, "variants": []},
            "link": {"invocations": None, "interval_seconds": None, "work_seconds": None, "outputs": []},
            "queue_wait_seconds": None,
            "queue_wait_reason": "uninstrumented matched control",
            "unresolved_wrapper_wait_inside_tool_intervals": False,
        }
    return condition_result


def run_package_trial(
    state: RunState,
    spec: dict[str, Any],
    sample_index: int,
    *,
    instrumented: bool = True,
    conditions: Sequence[str] = CONDITIONS,
    control_of: str | None = None,
) -> dict[str, Any]:
    trial_id = (
        f"{'control' if not instrumented else 'pkg'}-{spec['id']}-s{sample_index}-"
        f"{secrets.token_hex(4)}"
    )
    trial_dir = state.trial_dir(trial_id)
    cache = trial_dir / "gocache"
    gotmp = trial_dir / "gotmp"
    tmp = trial_dir / "tmp"
    output_dir = trial_dir / "output"
    for directory in (cache, gotmp, tmp, output_dir):
        directory.mkdir(parents=True, exist_ok=True, mode=0o700)
        os.chmod(directory, 0o700)
    output = output_dir / f"{spec['id']}.test"
    trial: dict[str, Any] = {
        "kind": "package",
        "trial_id": trial_id,
        "package_id": spec["id"],
        "sample": sample_index,
        "instrumented": instrumented,
        "control_of": control_of,
        "revision": state.commit,
        "tree_sha": state.tree_sha,
        "started_at": utc_now(),
        "status": "running",
        "conditions": [],
        "edits": [],
        "setup": {},
    }
    state.write_partial(trial_id, trial)
    production_path = state.snapshot_root / spec["production_file"]
    test_path = state.snapshot_root / spec["test_file"]
    production_pristine = production_path.read_bytes()
    test_pristine = test_path.read_bytes()
    production_sha = sha256_bytes(production_pristine)
    test_sha = sha256_bytes(test_pristine)
    trial["file_digests"] = {
        "production": {
            "relative_path": spec["production_file"],
            "pristine_sha256": production_sha,
        },
        "test": {
            "relative_path": spec["test_file"],
            "pristine_sha256": test_sha,
        },
    }
    activity_start = _activity_snapshot()
    trial["activity"] = {"start": activity_start}
    baseline_output_digest: str | None = None
    try:
        for condition in conditions:
            check_resource_limits(state, f"{spec['id']} {condition}")
            prebuild_output_exists = output.exists()
            output_removed = False
            if condition == "cold":
                if prebuild_output_exists:
                    raise DiagnosticsError("cold condition requires an absent output binary")
            elif condition == "warm":
                output_removed = _remove_owned_output(output, output_dir)
                prebuild_output_exists = output.exists()
                if prebuild_output_exists:
                    raise DiagnosticsError("warm condition requires the owned output binary to be absent")
            elif condition == "unchanged":
                if not output.is_file():
                    raise DiagnosticsError("unchanged condition requires the retained owned output binary")
            if condition == "production_edit" or condition == "test_edit":
                if condition == "production_edit":
                    restore_pristine_file(production_path, production_pristine.decode("utf-8"), production_sha)
                    marker = f"{state.run_id}-{trial_id}-production-{sample_index}"
                    edit = apply_single_line_edit(
                        production_path, spec["production_file"], marker, test_file=False
                    )
                else:
                    restore_pristine_file(production_path, production_pristine.decode("utf-8"), production_sha)
                    if sha256_file(production_path) != production_sha:
                        raise DiagnosticsError("production file did not return to pristine bytes")
                    restore_pristine_file(test_path, test_pristine.decode("utf-8"), test_sha)
                    if sha256_file(test_path) != test_sha:
                        raise DiagnosticsError("test file did not return to pristine bytes")
                    baseline = run_package_condition(
                        state,
                        spec,
                        f"{trial_id}-reestablish",
                        "baseline-reestablish",
                        sample_index,
                        cache=cache,
                        gotmp=gotmp,
                        tmp=tmp,
                        output=output,
                        instrumented=instrumented,
                        prebuild_output_exists=output.exists(),
                    )
                    trial["setup"]["baseline_reestablish"] = baseline
                    if baseline["status"] != "pass":
                        raise DiagnosticsError("baseline output could not be reestablished before test edit")
                    if baseline_output_digest and baseline["output"] and baseline["output"]["sha256"] != baseline_output_digest:
                        trial["setup"]["baseline_output_changed"] = True
                    marker = f"{state.run_id}-{trial_id}-test-{sample_index}"
                    edit = apply_single_line_edit(
                        test_path, spec["test_file"], marker, test_file=True
                    )
                patch_path = state.patch_path(trial_id, "production" if condition == "production_edit" else "test")
                patch_path.write_text(edit["patch_text"], encoding="utf-8")
                edit_record = {
                    key: value
                    for key, value in edit.items()
                    if key not in ("original_text", "patch_text")
                }
                edit_record["patch_file"] = patch_path.name
                edit_record["scope"] = (
                    "comment_only_production_line"
                    if condition == "production_edit"
                    else "comment_only_test_line"
                )
                edit_record["comment_only"] = True
                edit_record["semantics"] = "trailing comment on one active line preserves semantics"
                condition_result = run_package_condition(
                    state,
                    spec,
                    trial_id,
                    condition,
                    sample_index,
                    cache=cache,
                    gotmp=gotmp,
                    tmp=tmp,
                    output=output,
                    instrumented=instrumented,
                    prebuild_output_exists=prebuild_output_exists,
                    output_removed_before_build=output_removed,
                )
                condition_result["edit"] = edit_record
                trial["edits"].append(edit_record)
                # Restore pristine bytes immediately after the timed condition.
                if condition == "production_edit":
                    restore_pristine_file(
                        production_path, production_pristine.decode("utf-8"), production_sha
                    )
                else:
                    restore_pristine_file(
                        test_path, test_pristine.decode("utf-8"), test_sha
                    )
                    restore_pristine_file(
                        production_path, production_pristine.decode("utf-8"), production_sha
                    )
            else:
                condition_result = run_package_condition(
                    state,
                    spec,
                    trial_id,
                    condition,
                    sample_index,
                    cache=cache,
                    gotmp=gotmp,
                    tmp=tmp,
                    output=output,
                    instrumented=instrumented,
                    prebuild_output_exists=prebuild_output_exists,
                    output_removed_before_build=output_removed,
                )
                if condition == "unchanged" and condition_result.get("output"):
                    baseline_output_digest = condition_result["output"]["sha256"]
            condition_result["pristine_file_digests"] = trial["file_digests"]
            attribution = condition_result.get("attribution") or {}
            compile_info = attribution.get("compile") or {}
            observed_variants = compile_info.get("variants", []) or []
            condition_result["observed_compile_variant_count"] = len(observed_variants)
            condition_result["observed_target_variants"] = [
                item
                for item in observed_variants
                if item.get("owner") == spec["import_path"]
                or str(item.get("import_path") or "").startswith(spec["import_path"])
            ]
            condition_result["observed_link_outputs"] = (attribution.get("link") or {}).get("outputs", [])
            if condition in ("production_edit", "test_edit"):
                unchanged_condition = next(
                    (item for item in trial["conditions"] if item.get("condition") == "unchanged"),
                    None,
                )
                base_variants = (
                    (unchanged_condition.get("attribution") or {}).get("compile", {}).get("variants", [])
                    if unchanged_condition
                    else []
                )
                base_keys = {
                    (item.get("owner"), item.get("import_path"), item.get("variant"))
                    for item in base_variants
                }
                added_variants = [
                    item
                    for item in observed_variants
                    if (item.get("owner"), item.get("import_path"), item.get("variant"))
                    not in base_keys
                ]
                condition_result["edit_invalidation"] = {
                    "scope": (
                        "comment_only_production_line"
                        if condition == "production_edit"
                        else "comment_only_test_line"
                    ),
                    "comment_only": True,
                    "observed_rebuilds_after_edit": added_variants,
                    "observed_compile_variant_count": len(added_variants),
                    "production_fanout_established": False if condition == "test_edit" else None,
                    "note": (
                        "comment-only test edit; production fan-out is not established"
                        if condition == "test_edit"
                        else "comment-only production edit; potential reverse consumers are listed separately in inventory"
                    ),
                }
            cold_condition = next(
                (item for item in trial["conditions"] if item.get("condition") == "cold"),
                None,
            )
            if (
                cold_condition is not None
                and cold_condition.get("attribution")
                and condition_result.get("attribution")
            ):
                changed_inputs: list[str] = []
                if condition == "production_edit":
                    changed_inputs = [spec["production_file"]]
                elif condition == "test_edit":
                    changed_inputs = [spec["test_file"]]
                condition_result["rebuild_comparison"] = compare_observed_rebuilds(
                    cold_condition["attribution"],
                    condition_result["attribution"],
                    changed_inputs=changed_inputs,
                    test_only_edit=condition == "test_edit",
                )
            trial["conditions"].append(condition_result)
            state.write_partial(trial_id, trial)
            if condition_result["status"] != "pass":
                break
        else:
            trial["status"] = "pass"
        if trial["status"] == "running":
            trial["status"] = "failed"
            trial["reasons"] = [
                reason
                for condition in trial["conditions"]
                for reason in condition.get("reasons", [])
            ]
    except TrialAborted as error:
        trial["status"] = "aborted"
        trial["stop_reason"] = error.reason
        trial["detail"] = error.detail
        _abort_trial(state, trial_id, error.reason, error.detail)
        _record_trial(state, trial)
        raise
    except DiagnosticsError as error:
        trial["status"] = "failed"
        trial["reasons"] = [str(error)]
        restore_pristine_file(production_path, production_pristine.decode("utf-8"), production_sha)
        restore_pristine_file(test_path, test_pristine.decode("utf-8"), test_sha)
    finally:
        if production_path.exists() and sha256_file(production_path) != production_sha:
            try:
                restore_pristine_file(production_path, production_pristine.decode("utf-8"), production_sha)
            except DiagnosticsError:
                pass
        if test_path.exists() and sha256_file(test_path) != test_sha:
            try:
                restore_pristine_file(test_path, test_pristine.decode("utf-8"), test_sha)
            except DiagnosticsError:
                pass
        if not state.uncertain_children:
            cleanup_trial_dir(trial_dir)
    trial["finished_at"] = utc_now()
    activity_end = _activity_snapshot()
    trial["activity"]["end"] = activity_end
    contaminated, contamination_reasons = _trial_contaminated(activity_start, activity_end)
    trial["contaminated"] = contaminated
    if contamination_reasons:
        trial["contamination_reasons"] = contamination_reasons
        for condition in trial["conditions"]:
            condition["contaminated"] = True
            condition.setdefault("gaps", []).append("contaminated trial: " + "; ".join(contamination_reasons))
    trial["pristine_verified"] = (
        sha256_file(production_path) == production_sha and sha256_file(test_path) == test_sha
    )
    if not trial["pristine_verified"]:
        trial["status"] = "failed"
        trial.setdefault("reasons", []).append("pristine file bytes were not restored")
    _record_trial(state, trial)
    return trial


def run_fixture_trials(state: RunState) -> list[dict[str, Any]]:
    results: list[dict[str, Any]] = []
    is_windows = os.name == "nt"
    for fixture in FIXTURE_SPECS:
        trial_id = f"fixture-{fixture['id']}-{secrets.token_hex(4)}"
        trial_dir = state.trial_dir(trial_id)
        cache = trial_dir / "gocache"
        gotmp = trial_dir / "gotmp"
        tmp = trial_dir / "tmp"
        output_dir = trial_dir / "bin"
        for directory in (cache, gotmp, tmp, output_dir):
            directory.mkdir(parents=True, exist_ok=True, mode=0o700)
            os.chmod(directory, 0o700)
        output_binary = output_dir / (fixture["output"] + (".exe" if is_windows else ""))
        fixture_result: dict[str, Any] = {
            "kind": "fixture",
            "trial_id": trial_id,
            "fixture_id": fixture["id"],
            "target": fixture["target"],
            "expected_test": fixture["expected_test"],
            "recipe": fixture["recipe_windows"] if is_windows else fixture["recipe_unix"],
            "recipe_branch": (
                fixture["recipe_branch_windows"]
                if is_windows
                else fixture["recipe_branch_unix"]
            ),
            "conditions": [],
            "status": "running",
            "started_at": utc_now(),
        }
        activity_start = _activity_snapshot()
        fixture_result["activity"] = {"start": activity_start}
        state.write_partial(trial_id, fixture_result)
        try:
            for condition in ("cold", "warm"):
                check_quiet_boundary(state, f"{fixture['id']} fixture {condition}")
                prebuild_output_exists = output_binary.exists()
                output_removed = False
                if condition == "cold":
                    if prebuild_output_exists:
                        raise DiagnosticsError("cold fixture condition requires an absent output binary")
                elif condition == "warm":
                    output_removed = _remove_owned_output(output_binary, output_dir)
                    prebuild_output_exists = output_binary.exists()
                    if prebuild_output_exists:
                        raise DiagnosticsError("warm fixture condition requires the owned output binary to be absent")
                trace = state.trace_path(trial_id, condition)
                try:
                    trace.unlink()
                except OSError:
                    pass
                flags = effective_flags(state.config, state.observer_path, instrumented=True)
                env = measurement_env(
                    state,
                    cache=cache,
                    gotmp=gotmp,
                    tmp=tmp,
                    flags=flags,
                    events=trace,
                    trial_id=trial_id,
                )
                cache_before = cache_state(cache)
                build = _guarded(
                    state,
                    [
                        "make",
                        "-C",
                        str(state.snapshot_root / "apps" / "backend"),
                        f"BUILD_DIR={output_dir}",
                        fixture["target"],
                    ],
                    cwd=state.snapshot_root / "apps" / "backend",
                    env=env,
                    trial_id=trial_id,
                    stage=f"{fixture['id']}-{condition}",
                )
                row: dict[str, Any] = {
                    "trial_id": trial_id,
                    "fixture_id": fixture["id"],
                    "condition": condition,
                    "status": "failed",
                    "recipe": fixture_result["recipe"],
                    "recipe_branch": fixture_result["recipe_branch"],
                    "prebuild_output_exists": prebuild_output_exists,
                    "output_removed_before_build": output_removed,
                    "build": _sanitized_build_result(build),
                    "cache": {
                        "state": "cold" if condition == "cold" else "retained",
                        "before": cache_before,
                        "after": cache_state(cache),
                        "retained_from_previous": condition != "cold",
                    },
                    "output": None,
                    "listed_fixture": False,
                    "listed_tests": [],
                    "attribution": summarize_observer_trace(
                        trace,
                        trial_id=trial_id,
                        inner_toolexec_present=bool(state.config["inner_toolexec"]),
                        waiter_observations=state.waiter_observations,
                    ),
                    "gaps": [],
                    "reasons": [],
                }
                if build["status"] in ("stopped", "cancelled"):
                    raise TrialAborted(
                        build.get("stop_reason") or build["status"],
                        f"during {fixture['id']} fixture {condition}",
                    )
                if build["exit_code"] != 0:
                    row["reasons"].append(f"fixture build exited with status {build['exit_code']}")
                    fixture_result["conditions"].append(row)
                    break
                if not output_binary.is_file():
                    row["reasons"].append("fixture build did not produce the expected output")
                    fixture_result["conditions"].append(row)
                    break
                row["output"] = {
                    "sha256": sha256_file(output_binary),
                    "bytes": output_binary.stat().st_size,
                    "name": output_binary.name,
                }
                list_result = _guarded(
                    state,
                    [str(output_binary), "-test.list", ".*"],
                    cwd=state.snapshot_root / "apps" / "backend",
                    env={
                        key: value
                        for key, value in env.items()
                        if key not in ("KANDEV_GO_DIAG_EVENTS", "KANDEV_GO_DIAG_TRIAL")
                    },
                    trial_id=trial_id,
                    stage=f"{fixture['id']}-{condition}-list",
                )
                if list_result["status"] in ("stopped", "cancelled"):
                    raise TrialAborted(
                        list_result.get("stop_reason") or list_result["status"],
                        f"during {fixture['id']} fixture {condition} listing",
                    )
                list_log = state.log_path(trial_id, f"{fixture['id']}-{condition}-list.stdout")
                listed = []
                try:
                    listed = [
                        line.strip()
                        for line in list_log.read_text(encoding="utf-8", errors="replace").splitlines()
                        if line.strip()
                    ]
                except OSError:
                    pass
                row["listed_tests"] = listed
                row["listed_fixture"] = fixture["expected_test"] in listed
                if list_result["exit_code"] != 0:
                    row["reasons"].append("fixture test listing failed")
                if not row["listed_fixture"]:
                    row["reasons"].append("intended fixture test is absent from the binary test list")
                if not row["reasons"]:
                    row["status"] = "pass"
                fixture_result["conditions"].append(row)
                state.write_partial(trial_id, fixture_result)
                if row["status"] != "pass":
                    break
            fixture_result["status"] = (
                "pass"
                if fixture_result["conditions"]
                and len(fixture_result["conditions"]) == 2
                and all(item["status"] == "pass" for item in fixture_result["conditions"])
                else "failed"
            )
        except TrialAborted as error:
            fixture_result["status"] = "aborted"
            fixture_result["stop_reason"] = error.reason
            fixture_result["detail"] = error.detail
            _abort_trial(state, trial_id, error.reason, error.detail)
            _record_trial(state, fixture_result)
            if not state.uncertain_children:
                cleanup_trial_dir(trial_dir)
            raise
        fixture_result["finished_at"] = utc_now()
        activity_end = _activity_snapshot()
        fixture_result["activity"]["end"] = activity_end
        contaminated, contamination_reasons = _trial_contaminated(activity_start, activity_end)
        fixture_result["contaminated"] = contaminated
        if contamination_reasons:
            fixture_result["contamination_reasons"] = contamination_reasons
            for condition in fixture_result["conditions"]:
                condition["contaminated"] = True
                condition.setdefault("gaps", []).append("contaminated trial: " + "; ".join(contamination_reasons))
        _record_trial(state, fixture_result)
        if not state.uncertain_children:
            cleanup_trial_dir(trial_dir)
        results.append(fixture_result)
        if fixture_result.get("status") != "pass":
            break
    return results


def _parse_make_commands(text: str) -> list[dict[str, Any]]:
    commands: list[dict[str, Any]] = []
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#") or "go build" not in line:
            continue
        output_match = re.search(r"-o\s+(\S+)", line)
        target_match = re.search(r"(\./cmd/[A-Za-z0-9_./-]+)\s*$", line)
        if not output_match or not target_match:
            continue
        output_path = output_match.group(1)
        binary = posixpath.basename(output_path)
        env_tokens = {}
        for key in ("GOOS", "GOARCH", "CGO_ENABLED"):
            match = re.search(rf"\b{key}=([A-Za-z0-9_]+)", line)
            if match:
                env_tokens[key] = match.group(1)
        commands.append(
            {
                "output_binary": binary,
                "go_target": target_match.group(1),
                "cross_env": env_tokens,
                "uses_ldflags": "-ldflags" in line,
                "projection": True,
            }
        )
    return commands


def _expected_dev_binaries(
    config: dict[str, Any], dry_commands: Sequence[dict[str, Any]] | None = None
) -> list[dict[str, Any]]:
    binaries: list[dict[str, Any]] = [
        {"name": "kandev", "role": "native", "target": "build-kandev"},
        {"name": "agentctl", "role": "native-agentctl", "target": "build-agentctl"},
    ]
    if config["goos"] != "linux" or config["goarch"] != "amd64":
        binaries.append(
            {
                "name": "agentctl-linux-amd64",
                "role": "additional-linux-amd64-helper",
                "target": "build-agentctl-linux",
            }
        )
    binaries.extend(
        [
            {"name": "mock-agent", "role": "native", "target": "build-mock-agent"},
            {"name": "acpdbg", "role": "native", "target": "build-acpdbg"},
            {"name": "codexdbg", "role": "native", "target": "build-codexdbg"},
            {"name": "winjob", "role": "native", "target": "build-winjob"},
        ]
    )
    command_by_output = {
        str(command.get("output_binary")): command for command in (dry_commands or [])
    }
    for item in binaries:
        command = command_by_output.get(item["name"])
        env = (command or {}).get("cross_env", {})
        item["target_identity"] = {
            "goos": env.get("GOOS", config["goos"]),
            "goarch": env.get("GOARCH", config["goarch"]),
            "cgo_enabled": env.get("CGO_ENABLED", config["cgo_enabled"]),
        }
        if command:
            item["go_target"] = command.get("go_target")
            item["import_name"] = str(command.get("go_target") or "").rsplit("/", 1)[-1] or item["name"]
            item["projection"] = True
        else:
            item["import_name"] = item["name"]
    return binaries


def _match_dev_link(
    target_name: str,
    target_identity: dict[str, str],
    links: Sequence[dict[str, Any]],
    host_identity: dict[str, str],
    *,
    trace_present: bool,
    trace_complete: bool,
    trace_reasons: Sequence[str],
    import_name: str | None = None,
) -> dict[str, Any]:
    if not trace_present or not trace_complete:
        reason = "; ".join(trace_reasons) or "observer trace missing or incomplete"
        return {
            "status": "unknown",
            "reason": f"link observation unavailable: {reason}",
            "matches": [],
        }
    accepted_names = {target_name}
    if import_name:
        accepted_names.add(import_name)
    candidates = [
        entry
        for entry in links
        if str(entry.get("import_path") or "").rsplit("/", 1)[-1] in accepted_names
        or entry.get("output") == target_name
    ]
    if not candidates:
        return {"status": "not_executed", "reason": None, "matches": []}
    identity_missing = []
    matches = []
    for entry in candidates:
        event_goos = entry.get("goos")
        event_goarch = entry.get("goarch")
        event_cgo = entry.get("cgo_enabled")
        if not event_goos and not event_goarch and event_cgo in (None, ""):
            identity_missing.append(entry)
            continue
        event_identity = {
            "goos": event_goos or host_identity.get("goos"),
            "goarch": event_goarch or host_identity.get("goarch"),
            "cgo_enabled": event_cgo if event_cgo not in (None, "") else host_identity.get("cgo_enabled"),
        }
        if event_identity == target_identity:
            matches.append(entry)
    if len(matches) == 1:
        if int(matches[0].get("invocations") or 1) > 1:
            return {
                "status": "unknown",
                "reason": "ambiguous link match for target identity (multiple invocations)",
                "matches": matches,
            }
        return {"status": "executed", "reason": None, "matches": matches}
    if len(matches) > 1:
        return {
            "status": "unknown",
            "reason": "ambiguous link match for target identity",
            "matches": matches,
        }
    if identity_missing:
        return {
            "status": "unknown",
            "reason": "link target identity is unavailable in observer event",
            "matches": [],
        }
    return {"status": "not_executed", "reason": None, "matches": []}


def run_dev_timestamp_trial(state: RunState) -> dict[str, Any]:
    trial_id = f"dev-timestamp-{secrets.token_hex(4)}"
    trial_dir = state.trial_dir(trial_id)
    cache = trial_dir / "gocache"
    gotmp = trial_dir / "gotmp"
    tmp = trial_dir / "tmp"
    output_dir = trial_dir / "bin"
    for directory in (cache, gotmp, tmp, output_dir):
        directory.mkdir(parents=True, exist_ok=True, mode=0o700)
        os.chmod(directory, 0o700)
    result: dict[str, Any] = {
        "kind": "dev-timestamp",
        "trial_id": trial_id,
        "status": "running",
        "host_goos": state.config["goos"],
        "host_goarch": state.config["goarch"],
        "native_agentctl": True,
        "additional_linux_amd64_helper": False,
        "expected_binaries": [],
        "dry_run": None,
        "builds": [],
        "binaries": [],
        "comparison": {},
        "gaps": [],
        "reasons": [],
        "started_at": utc_now(),
    }
    activity_start = _activity_snapshot()
    result["activity"] = {"start": activity_start}
    state.write_partial(trial_id, result)
    fixed_version = "v0.0.0-diagnostics"
    fixed_commit = state.commit
    base_env = git_env()
    base_env["GOPROXY"] = "off"
    base_env["GOSUMDB"] = "off"
    base_env["GOTOOLCHAIN"] = "local"
    base_env["GOENV"] = "off"
    base_env["GOWORK"] = "off"
    if state.config["module_cache"]:
        base_env["GOMODCACHE"] = state.config["module_cache"]
    flags = effective_flags(state.config, state.observer_path, instrumented=True)
    build_specs = [
        ("cold", "2026-01-01T00:00:00Z"),
        ("warm_same_timestamp", "2026-01-01T00:00:00Z"),
        ("changed_timestamp", "2026-01-01T00:00:01Z"),
    ]
    try:
        check_quiet_boundary(state, "development dry run")
        # Dry-run is a projection only; it records helper selection and commands by host.
        try:
            dry_completed = subprocess.run(
                [
                    "make",
                    "-C",
                    str(state.snapshot_root / "apps" / "backend"),
                    f"BUILD_DIR={output_dir}",
                    "BUILD_TIME=2026-01-01T00:00:00Z",
                    f"VERSION={fixed_version}",
                    f"COMMIT={fixed_commit}",
                    "-n",
                    "build-dev",
                ],
                cwd=state.snapshot_root / "apps" / "backend",
                env=base_env,
                capture_output=True,
                text=True,
                check=False,
                timeout=60,
            )
            dry_log = state.log_path(trial_id, "dry-run.stdout")
            dry_log.write_text(dry_completed.stdout, encoding="utf-8")
            (state.log_path(trial_id, "dry-run.stderr")).write_text(
                dry_completed.stderr, encoding="utf-8"
            )
            dry_commands = _parse_make_commands(dry_completed.stdout)
            result["dry_run"] = {
                "status": "projection" if dry_completed.returncode == 0 else "failed",
                "exit_code": dry_completed.returncode,
                "projection": True,
                "commands": dry_commands,
                "gaps": [] if dry_completed.returncode == 0 else ["make -n build-dev failed"],
            }
            if dry_completed.returncode != 0:
                result["gaps"].append("build-dev dry-run projection is unavailable")
        except (OSError, subprocess.TimeoutExpired) as error:
            dry_commands = []
            result["dry_run"] = {
                "status": "failed",
                "projection": True,
                "commands": [],
                "gaps": [f"make -n build-dev failed: {type(error).__name__}"],
            }
            result["gaps"].append("build-dev dry-run projection is unavailable")
        expected = _expected_dev_binaries(state.config, dry_commands)
        result["expected_binaries"] = expected
        result["native_agentctl"] = "agentctl" in [item["name"] for item in expected]
        result["additional_linux_amd64_helper"] = any(
            item["role"] == "additional-linux-amd64-helper" for item in expected
        )
        build_traces: list[dict[str, Any]] = []
        build_outputs: list[dict[str, dict[str, Any]]] = []
        failed = False
        reasons: list[str] = []
        for index, (kind, timestamp) in enumerate(build_specs, start=1):
            if CANCEL_REQUESTED["signal"] is not None:
                raise TrialAborted("cancelled", "signal received before development timestamp build")
            check_quiet_boundary(state, f"development {kind} build {index}")
            trace = state.trace_path(trial_id, f"t{index}")
            try:
                trace.unlink()
            except OSError:
                pass
            env = measurement_env(
                state,
                cache=cache,
                gotmp=gotmp,
                tmp=tmp,
                flags=flags,
                events=trace,
                trial_id=trial_id,
            )
            build = _guarded(
                state,
                [
                    "make",
                    "-C",
                    str(state.snapshot_root / "apps" / "backend"),
                    f"BUILD_DIR={output_dir}",
                    f"BUILD_TIME={timestamp}",
                    f"VERSION={fixed_version}",
                    f"COMMIT={fixed_commit}",
                    "build-dev",
                ],
                cwd=state.snapshot_root / "apps" / "backend",
                env=env,
                trial_id=trial_id,
                stage=f"dev-build-t{index}",
            )
            attribution = summarize_observer_trace(
                trace,
                trial_id=trial_id,
                inner_toolexec_present=bool(state.config["inner_toolexec"]),
                waiter_observations=state.waiter_observations,
            )
            observed_outputs: dict[str, dict[str, Any]] = {}
            missing_outputs: list[str] = []
            for item in expected:
                path = output_dir / item["name"]
                if path.is_file() and not path.is_symlink():
                    observed_outputs[item["name"]] = {
                        "sha256": sha256_file(path),
                        "bytes": path.stat().st_size,
                    }
                else:
                    observed_outputs[item["name"]] = {"sha256": None, "bytes": None, "missing": True}
                    missing_outputs.append(item["name"])
            build_record = {
                "index": index,
                "kind": kind,
                "build_time": timestamp,
                "version": fixed_version,
                "commit": fixed_commit,
                "output_dir": "private-owned-bin",
                "status": build["status"],
                "exit_code": build["exit_code"],
                "elapsed_seconds": build["elapsed_seconds"],
                "peak_rss_kib": build["peak_rss_kib"],
                "peak_rss_scope": build["peak_rss_scope"],
                "stop_reason": build.get("stop_reason"),
                "children_exited": build.get("children_exited"),
                "attribution": attribution,
                "trace_present": attribution.get("present"),
                "trace_complete": attribution.get("complete"),
                "trace_reasons": attribution.get("reasons", []),
                "outputs": observed_outputs,
                "missing_outputs": missing_outputs,
            }
            result["builds"].append(build_record)
            if build["status"] in ("stopped", "cancelled"):
                raise TrialAborted(
                    build.get("stop_reason") or build["status"],
                    f"during build-dev {kind} build {index}",
                )
            if build["status"] != "ok" or build["exit_code"] != 0:
                message = (
                    f"build-dev {kind} build {index} failed with exit code {build['exit_code']} "
                    f"and status {build['status']}"
                )
                reasons.append(message)
                result["gaps"].append(message)
                failed = True
                break
            if missing_outputs:
                message = (
                    f"expected outputs missing after build-dev {kind} build {index}: "
                    + ", ".join(missing_outputs)
                )
                reasons.append(message)
                result["gaps"].append(message)
                failed = True
                break
            build_traces.append(attribution)
            build_outputs.append(observed_outputs)
            state.write_partial(trial_id, result)
        if not failed and len(build_outputs) == 3 and len(build_traces) == 3:
            host_identity = {
                "goos": state.config["goos"],
                "goarch": state.config["goarch"],
                "cgo_enabled": state.config["cgo_enabled"],
            }
            for build_index, attribution in enumerate(build_traces, start=1):
                if not attribution.get("present") or not attribution.get("complete"):
                    message = (
                        f"development timestamp build {build_index} observer trace is missing or incomplete: "
                        + "; ".join(attribution.get("reasons", []))
                    )
                    reasons.append(message)
                    result["gaps"].append(message)
                    failed = True
            for item in expected:
                name = item["name"]
                cold = build_outputs[0].get(name, {})
                warm = build_outputs[1].get(name, {})
                changed = build_outputs[2].get(name, {})
                warm_links = build_traces[1].get("link", {}).get("outputs", [])
                changed_links = build_traces[2].get("link", {}).get("outputs", [])
                warm_match = _match_dev_link(
                    name,
                    item["target_identity"],
                    warm_links,
                    host_identity,
                    trace_present=bool(build_traces[1].get("present")),
                    trace_complete=bool(build_traces[1].get("complete")),
                    trace_reasons=build_traces[1].get("reasons", []),
                    import_name=item.get("import_name"),
                )
                changed_match = _match_dev_link(
                    name,
                    item["target_identity"],
                    changed_links,
                    host_identity,
                    trace_present=bool(build_traces[2].get("present")),
                    trace_complete=bool(build_traces[2].get("complete")),
                    trace_reasons=build_traces[2].get("reasons", []),
                    import_name=item.get("import_name"),
                )
                if warm_match["status"] == "unknown" or changed_match["status"] == "unknown":
                    message = (
                        f"{name} link status is unknown: "
                        f"warm={warm_match['reason']}; changed={changed_match['reason']}"
                    )
                    reasons.append(message)
                    result["gaps"].append(message)
                    failed = True
                warm_interval = (
                    sum(float(entry.get("interval_seconds") or 0.0) for entry in warm_match["matches"])
                    if warm_match["status"] == "executed"
                    else None
                )
                changed_interval = (
                    sum(float(entry.get("interval_seconds") or 0.0) for entry in changed_match["matches"])
                    if changed_match["status"] == "executed"
                    else None
                )
                result["binaries"].append(
                    {
                        "name": name,
                        "role": item["role"],
                        "target": item["target"],
                        "target_identity": item["target_identity"],
                        "cold_sha256": cold.get("sha256"),
                        "warm_same_timestamp_sha256": warm.get("sha256"),
                        "changed_timestamp_sha256": changed.get("sha256"),
                        "before_sha256": cold.get("sha256"),
                        "after_sha256": changed.get("sha256"),
                        "warm_same_timestamp_digest_changed": (
                            cold.get("sha256") is not None
                            and warm.get("sha256") is not None
                            and cold.get("sha256") != warm.get("sha256")
                        ),
                        "changed_timestamp_digest_changed": (
                            warm.get("sha256") is not None
                            and changed.get("sha256") is not None
                            and warm.get("sha256") != changed.get("sha256")
                        ),
                        "digest_changed": (
                            warm.get("sha256") is not None
                            and changed.get("sha256") is not None
                            and warm.get("sha256") != changed.get("sha256")
                        ),
                        "warm_same_timestamp_link_status": warm_match["status"],
                        "warm_same_timestamp_link_reason": warm_match["reason"],
                        "warm_same_timestamp_link_interval_seconds": warm_interval,
                        "changed_timestamp_link_status": changed_match["status"],
                        "changed_timestamp_link_reason": changed_match["reason"],
                        "link_executed_on_changed_timestamp": (
                            True
                            if changed_match["status"] == "executed"
                            else False
                            if changed_match["status"] == "not_executed"
                            else None
                        ),
                        "link_status": changed_match["status"],
                        "link_unknown_reason": changed_match["reason"],
                        "link_match_ambiguous": changed_match["status"] == "unknown",
                        "link_interval_seconds": changed_interval,
                        "link_work_seconds": changed_interval,
                    }
                )
            result["comparison"] = {
                "warm_same_timestamp": {
                    "before_build_index": 1,
                    "after_build_index": 2,
                    "build_time_changed": False,
                },
                "changed_timestamp": {
                    "before_build_index": 2,
                    "after_build_index": 3,
                    "build_time_changed": True,
                },
            }
        else:
            if not reasons:
                reasons.append("development timestamp builds did not complete")
            failed = True
        result["reasons"] = reasons
        result["status"] = "failed" if failed else "pass"
    except TrialAborted as error:
        result["status"] = "aborted"
        result["stop_reason"] = error.reason
        result["detail"] = error.detail
        _abort_trial(state, trial_id, error.reason, error.detail)
        _record_trial(state, result)
        if not state.uncertain_children:
            cleanup_trial_dir(trial_dir)
        raise
    finally:
        if not state.uncertain_children:
            cleanup_trial_dir(trial_dir)
    result["finished_at"] = utc_now()
    activity_end = _activity_snapshot()
    result["activity"]["end"] = activity_end
    contaminated, contamination_reasons = _trial_contaminated(activity_start, activity_end)
    result["contaminated"] = contaminated
    if contamination_reasons:
        result["contamination_reasons"] = contamination_reasons
        result["gaps"].extend("contaminated trial: " + reason for reason in contamination_reasons)
    _record_trial(state, result)
    return result

def _host_reverse_closure(
    packages: Sequence[dict[str, Any]], paths: Sequence[str], root: Path
) -> list[str] | None:
    reverse: dict[str, set[str]] = {}
    owners: dict[str, set[str]] = {}
    for pkg in packages:
        if pkg.get("Incomplete") or pkg.get("Error") or pkg.get("DepsErrors"):
            return None
        name = pkg.get("ImportPath")
        if not isinstance(name, str) or not name:
            return None
        for key in ("Imports", "TestImports", "XTestImports"):
            for dep in pkg.get(key, []) or []:
                if isinstance(dep, str):
                    reverse[dep].add(name)
        for key in (
            "GoFiles",
            "CgoFiles",
            "TestGoFiles",
            "XTestGoFiles",
            "EmbedFiles",
            "TestEmbedFiles",
            "XTestEmbedFiles",
        ):
            for file_name in pkg.get(key, []) or []:
                try:
                    relative = (Path(pkg["Dir"]) / file_name).relative_to(root).as_posix()
                except (KeyError, ValueError, TypeError):
                    continue
                owners.setdefault(relative, set()).add(name)
    if any(path not in owners for path in paths):
        return None
    pending = [owner for path in paths for owner in owners[path]]
    seen: set[str] = set()
    while pending:
        package = pending.pop()
        if package not in seen:
            seen.add(package)
            pending.extend(reverse.get(package, ()))
    return sorted(seen)


def collect_consumer_inventory(
    state: RunState, package_specs: Sequence[dict[str, Any]]
) -> dict[str, Any]:
    trial_id = f"inventory-{secrets.token_hex(4)}"
    trial_dir = state.trial_dir(trial_id)
    cache = trial_dir / "gocache"
    gotmp = trial_dir / "gotmp"
    tmp = trial_dir / "tmp"
    for directory in (cache, gotmp, tmp):
        directory.mkdir(parents=True, exist_ok=True, mode=0o700)
        os.chmod(directory, 0o700)
    fields = (
        "ImportPath,Dir,Incomplete,Error,DepsErrors,Imports,TestImports,XTestImports,"
        "GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles"
    )
    flags = effective_flags(state.config, state.observer_path, instrumented=False)
    platforms = {
        "linux": {"GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0"},
        "windows": {"GOOS": "windows", "GOARCH": "amd64", "CGO_ENABLED": "0"},
    }
    graphs: dict[str, Any] = {}
    platform_status: dict[str, Any] = {}
    records_by_platform: dict[str, list[dict[str, Any]]] = {}
    try:
        for platform_name, extra in platforms.items():
            check_resource_limits(state, f"inventory {platform_name}")
            env = measurement_env(
                state,
                cache=cache,
                gotmp=gotmp,
                tmp=tmp,
                flags=flags,
                events=None,
                trial_id=trial_id,
            )
            env.update(extra)
            result = _guarded(
                state,
                [
                    "go",
                    "list",
                    "-mod=readonly",
                    "-tags=fts5",
                    f"-json={fields}",
                    "./...",
                ],
                cwd=state.snapshot_root / "apps" / "backend",
                env=env,
                trial_id=trial_id,
                stage=f"inventory-{platform_name}",
                timeout=180,
            )
            if result["status"] in ("stopped", "cancelled"):
                raise TrialAborted(
                    result.get("stop_reason") or result["status"],
                    f"during {platform_name} go list inventory",
                )
            if result["exit_code"] != 0:
                platform_status[platform_name] = {
                    "status": "failed",
                    "reason": f"go list exited with status {result['exit_code']}",
                }
                continue
            log_path = state.log_path(trial_id, f"inventory-{platform_name}.stdout")
            text = log_path.read_text(encoding="utf-8", errors="replace")
            try:
                rows = variants_module().parse_json_stream(text)
            except Exception as error:
                platform_status[platform_name] = {
                    "status": "failed",
                    "reason": f"go list JSON could not be parsed: {type(error).__name__}",
                }
                continue
            incomplete = [
                row.get("ImportPath")
                for row in rows
                if row.get("Incomplete") or row.get("Error") or row.get("DepsErrors")
            ]
            platform_status[platform_name] = {
                "status": "complete" if not incomplete else "incomplete",
                "packages": len(rows),
                "incomplete_packages": len(incomplete),
            }
            records_by_platform[platform_name] = rows
            if not incomplete:
                graphs[platform_name] = (rows, rows)
        complete_graphs = (
            graphs
            if "linux" in graphs and "windows" in graphs
            else None
        )
        consumers: dict[str, Any] = {}
        for spec in package_specs:
            production_relative = spec["production_file"]
            test_relative = spec["test_file"]
            if complete_graphs is not None:
                production = potential_consumers_from_graphs(
                    complete_graphs, [production_relative], state.snapshot_root
                )
            elif "linux" in records_by_platform:
                closure = _host_reverse_closure(
                    records_by_platform["linux"],
                    [production_relative],
                    state.snapshot_root,
                )
                production = {
                    "status": "known" if closure is not None else "unknown",
                    "scope": "host_linux_tags_fts5_only; windows graph unavailable",
                    "consumers": closure or [],
                    "reason": (
                        "consumers outside the measured command have unknown rebuild status"
                        if closure is not None
                        else "host reverse dependency inventory is incomplete"
                    ),
                }
            else:
                production = {
                    "status": "unknown",
                    "scope": "unknown",
                    "consumers": [],
                    "reason": "reverse dependency inventory is unavailable",
                }
            production["consumers_outside_measured_command"] = [
                item
                for item in production.get("consumers", [])
                if item != spec["import_path"]
            ]
            production["outside_measured_command_status"] = "unknown"
            test = potential_consumers_from_graphs(
                complete_graphs, [test_relative], state.snapshot_root, test_only=True
            )
            consumers[spec["id"]] = {
                "production_file": production_relative,
                "production": production,
                "test_file": test_relative,
                "test_only": test,
            }
        inventory_result = {
            "trial_id": trial_id,
            "status": "complete" if complete_graphs is not None else "partial",
            "platforms": platform_status,
            "tag_boundary": "inventory uses tags=fts5 for linux/amd64 and windows/amd64; measured commands use tags=fts5, race=false, host GOOS/GOARCH",
            "consumers": consumers,
            "gaps": (
                []
                if complete_graphs is not None
                else ["full linux+windows reverse graph unavailable; host-only or unknown results are labelled"]
            ),
        }
        if not state.uncertain_children:
            cleanup_trial_dir(trial_dir)
        return inventory_result
    except TrialAborted as error:
        _abort_trial(state, trial_id, error.reason, error.detail)
        if not state.uncertain_children:
            cleanup_trial_dir(trial_dir)
        raise


def analyze_ci_attempts(
    attempts: Sequence[dict[str, Any]],
    *,
    producer_checks: Sequence[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    rows: list[dict[str, Any]] = []
    gaps: list[str] = []
    for attempt in attempts:
        run = attempt.get("run") or {}
        job = attempt.get("job") or {}
        changes_job = attempt.get("changes_job")
        delay = ready_delay_summary(run, job, changes_job)
        steps = summarize_steps(job)
        cache = attempt.get("cache") or {}
        row = {
            "job_id": job.get("id"),
            "run_id": job.get("run_id") or run.get("id"),
            "run_attempt": job.get("run_attempt") or run.get("run_attempt"),
            "head_sha": job.get("head_sha") or run.get("head_sha"),
            "source_url": job.get("html_url")
            or (
                f"https://github.com/{(run.get('repository') or {}).get('full_name', 'kdlbs/kandev')}/actions/runs/{job.get('run_id')}/job/{job.get('id')}"
            ),
            "conclusion": job.get("conclusion"),
            "name": job.get("name"),
            "workflow": {
                key: run.get(key)
                for key in ("id", "workflow_id", "path", "event", "head_sha", "run_attempt", "run_started_at", "created_at")
            },
            "delay": delay,
            "ci_efficiency_ready_delay_seconds": attempt.get("ci_efficiency_ready_delay_seconds"),
            "workflow_needs_verified": attempt.get("workflow_needs_verified"),
            "steps": steps,
            "step_durations_seconds": {
                step["name"]: step["seconds"]
                for step in steps
                if step.get("name") in (
                    "Cache Go modules and compilation",
                    "Build",
                    "Run golangci-lint",
                    "Post Cache Go modules and compilation",
                )
            },
            "cache": cache,
            "log_status": attempt.get("log_status", "unknown"),
            "log_reason": attempt.get("log_reason"),
            "writer_eligible": attempt.get("writer_eligible"),
            "writer_reason": attempt.get("writer_reason"),
            "save_mode_expression": attempt.get("save_mode_expression"),
            "workflow_revision": attempt.get("workflow_revision"),
            "raw_evidence_sha256": attempt.get("raw_evidence_sha256", {}),
        }
        rows.append(row)
        if attempt.get("log_status") != "available":
            gaps.append(f"job {row['job_id']} log unavailable: {attempt.get('log_reason') or 'unknown reason'}")
        if row["ci_efficiency_ready_delay_seconds"] is None:
            gaps.append(f"job {row['job_id']} ci-efficiency ready delay unavailable; direct formula used")
    retry = retry_cache_benefit(rows)
    if producer_checks:
        for check in producer_checks:
            if check.get("status") != "available":
                gaps.append(f"producer evidence unavailable: {check.get('reason')}")
    return {
        "attempts": rows,
        "retry": retry,
        "producer_checks": list(producer_checks or []),
        "gaps": gaps,
    }


def _workflow_save_mode_and_needs(
    workflow_text: str,
) -> tuple[dict[str, Any], list[str]]:
    gaps: list[str] = []
    save_mode_expression = None
    needs_verified = False
    try:
        import yaml  # type: ignore

        data = yaml.safe_load(workflow_text)
        jobs = data.get("jobs", {}) if isinstance(data, dict) else {}
        static = jobs.get("static_checks", {}) if isinstance(jobs, dict) else {}
        needs = static.get("needs") if isinstance(static, dict) else None
        if isinstance(needs, str):
            needs = [needs]
        needs_verified = isinstance(needs, list) and "changes" in needs
        for step in static.get("steps", []) if isinstance(static, dict) else []:
            if isinstance(step, dict) and step.get("uses") == "./.github/actions/cache-go":
                with_block = step.get("with", {})
                if isinstance(with_block, dict) and "save-mode" in with_block:
                    save_mode_expression = str(with_block["save-mode"])
                    break
    except Exception:
        block_match = re.search(r"(?ms)^  static_checks:\n(.*?)(?=^  [A-Za-z0-9_-]+:\n)", workflow_text)
        block = block_match.group(1) if block_match else ""
        needs_verified = bool(re.search(r"(?m)^\s+needs:\s*(?:\[.*changes.*\]|changes)\s*$", block))
        save_match = re.search(r"(?m)^\s+save-mode:\s*(.+?)\s*$", block)
        if save_match:
            save_mode_expression = save_match.group(1)
        gaps.append("PyYAML unavailable; workflow dependency and save-mode parsed conservatively")
    if not needs_verified:
        gaps.append("workflow static_checks needs: changes could not be verified")
    if not save_mode_expression:
        gaps.append("workflow cache save-mode expression could not be read")
    return {
        "static_needs_changes_verified": needs_verified,
        "save_mode_expression": save_mode_expression,
    }, gaps


def fetch_ci_evidence(
    job_ids: Sequence[int],
    *,
    repo_root: Path,
    private_dir: Path,
    repo: str = "kdlbs/kandev",
    main_job_ids: Sequence[int] = (),
) -> dict[str, Any]:
    ci_dir = private_dir / "ci"
    ci_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
    os.chmod(ci_dir, 0o700)
    raw_hashes: dict[str, str] = {}
    gaps: list[str] = []

    def fetch(endpoint: str, name: str, *, text: bool = False) -> tuple[Any, str | None]:
        path = ci_dir / name
        try:
            completed = subprocess.run(
                ["gh", "api", endpoint],
                capture_output=True,
                check=False,
                timeout=60,
            )
        except (OSError, subprocess.TimeoutExpired) as error:
            return None, f"{type(error).__name__}: {error}"
        if completed.returncode != 0:
            return None, f"gh api exited with status {completed.returncode}"
        path.write_bytes(completed.stdout)
        raw_hashes[name] = sha256_bytes(completed.stdout)
        if text:
            return completed.stdout.decode("utf-8", "replace"), None
        try:
            return json.loads(completed.stdout.decode("utf-8", "replace")), None
        except json.JSONDecodeError:
            return None, "response was not valid JSON"

    def fetch_log(job_id: int) -> tuple[str | None, str | None, dict[str, str]]:
        path = ci_dir / f"job-{job_id}.log"
        try:
            completed = subprocess.run(
                ["gh", "api", f"repos/{repo}/actions/jobs/{job_id}/logs"],
                capture_output=True,
                check=False,
                timeout=60,
            )
        except (OSError, subprocess.TimeoutExpired) as error:
            return None, f"{type(error).__name__}: {error}", {}
        if completed.returncode != 0:
            return None, f"gh api logs exited with status {completed.returncode}", {}
        path.write_bytes(completed.stdout)
        digest = sha256_bytes(completed.stdout)
        raw_hashes[path.name] = digest
        return completed.stdout.decode("utf-8", "replace"), None, {path.name: digest}

    attempts: list[dict[str, Any]] = []
    shard_timings: list[dict[str, Any]] = []
    workflow_cache: dict[str, tuple[str | None, str | None]] = {}
    for job_id in job_ids:
        job, error = fetch(f"repos/{repo}/actions/jobs/{job_id}", f"job-{job_id}.json")
        if error or not isinstance(job, dict):
            gaps.append(f"job {job_id} metadata unavailable: {error}")
            continue
        run_id = job.get("run_id")
        attempt_number = job.get("run_attempt")
        run, error = fetch(
            f"repos/{repo}/actions/runs/{run_id}/attempts/{attempt_number}",
            f"run-{run_id}-attempt-{attempt_number}.json",
        )
        if error or not isinstance(run, dict):
            gaps.append(f"run {run_id} attempt {attempt_number} metadata unavailable: {error}")
            run = {
                "id": run_id,
                "run_attempt": attempt_number,
                "head_sha": job.get("head_sha"),
                "run_started_at": job.get("created_at"),
            }
        jobs_response, error = fetch(
            f"repos/{repo}/actions/runs/{run_id}/attempts/{attempt_number}/jobs?per_page=100",
            f"jobs-{run_id}-attempt-{attempt_number}.json",
        )
        if error or not isinstance(jobs_response, dict):
            gaps.append(f"run {run_id} attempt {attempt_number} job list unavailable: {error}")
            attempt_jobs: list[dict[str, Any]] = []
        else:
            attempt_jobs = jobs_response.get("jobs", [])
        changes_job = next(
            (
                item
                for item in attempt_jobs
                if item.get("name") == "Detect relevant changes"
                or item.get("id") == job_id
                and False
            ),
            None,
        )
        for item in attempt_jobs:
            name = str(item.get("name") or "")
            if name.startswith("Backend Tests (") or name == "Backend Static Checks":
                start = timestamp_seconds(item.get("started_at"))
                end = timestamp_seconds(item.get("completed_at"))
                shard_timings.append(
                    {
                        "job_id": item.get("id"),
                        "run_attempt": item.get("run_attempt"),
                        "name": name,
                        "conclusion": item.get("conclusion"),
                        "execution_seconds": (
                            (end - start).total_seconds() if start and end and end >= start else None
                        ),
                    }
                )
        head_sha = str(job.get("head_sha") or run.get("head_sha") or "")
        workflow_text = None
        workflow_revision = None
        try:
            local = run_git(
                repo_root,
                ["show", f"{head_sha}:.github/workflows/backend-tests.yml"],
                check=False,
            )
            if local.returncode == 0:
                workflow_text = local.stdout
                workflow_revision = head_sha
        except DiagnosticsError:
            pass
        if workflow_text is None and re.fullmatch(r"[0-9a-f]{40}", head_sha):
            cached = workflow_cache.get(head_sha)
            if cached is None:
                payload, error = fetch(
                    f"repos/{repo}/contents/.github/workflows/backend-tests.yml?ref={head_sha}",
                    f"workflow-{head_sha}.json",
                )
                if error or not isinstance(payload, dict) or "content" not in payload:
                    cached = (None, error or "workflow content unavailable")
                else:
                    try:
                        import base64

                        cached = (
                            base64.b64decode(payload["content"]).decode("utf-8", "replace"),
                            None,
                        )
                    except Exception as exc:
                        cached = (None, f"workflow content decode failed: {type(exc).__name__}")
                workflow_cache[head_sha] = cached
            workflow_text, wf_error = cached
            if workflow_text is not None:
                workflow_revision = head_sha
            elif wf_error:
                gaps.append(f"workflow at {head_sha[:12]} unavailable: {wf_error}")
        if workflow_text is None:
            workflow_info = {
                "static_needs_changes_verified": False,
                "save_mode_expression": None,
            }
        else:
            workflow_info, workflow_gaps = _workflow_save_mode_and_needs(workflow_text)
            gaps.extend(workflow_gaps)
        event_name = str(run.get("event") or job.get("event") or "")
        save_mode_expression = workflow_info.get("save_mode_expression")
        if save_mode_expression and "refs/heads/main" in save_mode_expression and "push" in save_mode_expression:
            writer_eligible = event_name == "push" and str(run.get("head_branch") or "main") == "main"
            writer_reason = (
                "static saves are limited to main pushes"
                if not writer_eligible
                else "main push permits cache saves"
            )
        else:
            writer_eligible = None
            writer_reason = "workflow save-mode eligibility could not be established"
        log_text, log_error, log_hashes = fetch_log(job_id)
        raw_hashes.update(log_hashes)
        if log_text is None:
            log_status = "missing"
            log_reason = log_error
            cache = {"modules": {"state": "unknown"}, "build": {"state": "unknown"}, "lint": {"state": "unknown"}}
        else:
            log_status = "available"
            log_reason = None
            cache = parse_ci_cache_log(log_text)
        ci_efficiency_delay = None
        if changes_job and isinstance(run.get("workflow_id"), int):
            try:
                efficiency = ci_efficiency_module()
                filtered_jobs = [changes_job, job]
                graph = {
                    "identity": {
                        key: run.get(key)
                        for key in ("workflow_id", "path", "head_sha")
                    },
                    "needs": {
                        changes_job.get("name"): [],
                        job.get("name"): [changes_job.get("name")],
                    },
                }
                summary = efficiency.summarize(
                    run,
                    {"total_count": len(filtered_jobs), "jobs": filtered_jobs},
                    graph,
                )
                row = next(
                    (item for item in summary["jobs"] if item.get("id") == job.get("id")),
                    None,
                )
                if row:
                    ci_efficiency_delay = row.get("dependency_ready_delay_seconds")
            except ValueError as exc:
                gaps.append(
                    f"ci-efficiency attempt semantics unavailable for job {job_id}: "
                    f"{str(exc) or type(exc).__name__}; direct formula used"
                )
            except Exception as exc:
                gaps.append(f"ci-efficiency attempt semantics unavailable for job {job_id}: {type(exc).__name__}")
        attempts.append(
            {
                "run": run,
                "job": job,
                "changes_job": changes_job,
                "cache": cache,
                "log_status": log_status,
                "log_reason": log_reason,
                "writer_eligible": writer_eligible,
                "writer_reason": writer_reason,
                "save_mode_expression": save_mode_expression,
                "workflow_revision": workflow_revision,
                "workflow_needs_verified": workflow_info.get("static_needs_changes_verified"),
                "ci_efficiency_ready_delay_seconds": ci_efficiency_delay,
                "raw_evidence_sha256": dict(raw_hashes),
            }
        )
    producer_checks: list[dict[str, Any]] = []
    for main_job_id in main_job_ids:
        main_job, error = fetch(f"repos/{repo}/actions/jobs/{main_job_id}", f"main-job-{main_job_id}.json")
        if error or not isinstance(main_job, dict):
            producer_checks.append(
                {"job_id": main_job_id, "status": "unavailable", "reason": error}
            )
            continue
        main_log, log_error, _ = fetch_log(main_job_id)
        if main_log is None:
            producer_checks.append(
                {
                    "job_id": main_job_id,
                    "status": "unavailable",
                    "reason": log_error,
                    "head_sha": main_job.get("head_sha"),
                    "created_at": main_job.get("created_at"),
                }
            )
            continue
        parsed = parse_ci_cache_log(main_log)
        saved_entries = []
        for key in parsed.get("saved_keys", []):
            saved_at = None
            for line in main_log.splitlines():
                if "Cache saved with key:" in line and key in line:
                    stamp_match = re.match(r"^(\d{4}-\d{2}-\d{2}T[0-9:.]+Z)", line)
                    if stamp_match:
                        saved_at = stamp_match.group(1)
            saved_entries.append({"key": key, "saved_at": saved_at})
        producer_checks.append(
            {
                "job_id": main_job_id,
                "status": "available",
                "head_sha": main_job.get("head_sha"),
                "created_at": main_job.get("created_at"),
                "started_at": main_job.get("started_at"),
                "conclusion": main_job.get("conclusion"),
                "identity": parsed.get("identity"),
                "saved_keys": saved_entries,
                "restored_keys": parsed.get("restored_keys"),
            }
        )
    analyzed = analyze_ci_attempts(attempts, producer_checks=producer_checks)
    attempt_starts = [
        timestamp_seconds((row.get("delay") or {}).get("job_started_at"))
        for row in analyzed.get("attempts", [])
    ]
    attempt_starts = [item for item in attempt_starts if item is not None]
    attempt_identities = [
        (row.get("cache") or {}).get("identity", {})
        for row in analyzed.get("attempts", [])
    ]
    earliest_attempt_start = min(attempt_starts) if attempt_starts else None
    for check in analyzed.get("producer_checks", []):
        if check.get("status") != "available":
            continue
        identity = check.get("identity") or {}
        relationships = []
        for saved in check.get("saved_keys", []):
            key = saved.get("key") or ""
            saved_at = timestamp_seconds(saved.get("saved_at"))
            category = "other"
            matches = False
            for attempt_identity in attempt_identities:
                prefixes = [
                    attempt_identity.get("buildPrefix"),
                    attempt_identity.get("lintPrefix"),
                ]
                exact = [
                    attempt_identity.get("buildKey"),
                    attempt_identity.get("lintKey"),
                ]
                if key in exact or any(prefix and key.startswith(prefix) for prefix in prefixes):
                    matches = True
                    category = "build" if (
                        key == attempt_identity.get("buildKey")
                        or (
                            attempt_identity.get("buildPrefix")
                            and key.startswith(attempt_identity.get("buildPrefix"))
                        )
                    ) else "lint"
                    break
                if attempt_identity.get("moduleKey") == key:
                    category = "module"
            if category == "other":
                relationship = "incompatible_prefix"
            elif saved_at is not None and earliest_attempt_start is not None and saved_at > earliest_attempt_start:
                relationship = "saved_after_attempts"
            elif saved_at is not None:
                relationship = "saved_before_attempts"
            else:
                relationship = "timestamp_unknown"
            relationships.append(
                {
                    "key": key,
                    "category": category,
                    "saved_at": saved.get("saved_at"),
                    "matches_attempt_prefix": matches,
                    "saved_before_attempts": (
                        saved_at < earliest_attempt_start
                        if saved_at is not None and earliest_attempt_start is not None
                        else None
                    ),
                    "relationship": relationship,
                }
            )
        check["key_relationships"] = relationships
        check["compatible_prefix_observed"] = any(
            item["matches_attempt_prefix"] for item in relationships
        )
        check["eligible_preceding_save_observed"] = any(
            item["relationship"] == "saved_before_attempts"
            and item.get("category") in ("build", "lint")
            for item in relationships
        )
        if check.get("eligible_preceding_save_observed"):
            check["conclusion"] = "eligible preceding main build/lint save observed"
        elif any(
            item["relationship"] == "saved_after_attempts"
            and item.get("category") in ("build", "lint")
            for item in relationships
        ):
            check["conclusion"] = "same-prefix build/lint save observed only after the attempts; not an eligible preceding writer"
        elif check.get("compatible_prefix_observed"):
            check["conclusion"] = "compatible module save observed, but no eligible preceding build/lint save"
        else:
            check["conclusion"] = "saved build/lint keys use an incompatible prefix; not an eligible writer for these attempts"
    analyzed["shard_timings"] = shard_timings
    analyzed["raw_evidence_sha256"] = raw_hashes
    analyzed["gaps"] = list(dict.fromkeys([*analyzed.get("gaps", []), *gaps]))
    return analyzed


def _median(values: Sequence[float]) -> float | None:
    if not values:
        return None
    ordered = sorted(values)
    middle = len(ordered) // 2
    if len(ordered) % 2:
        return ordered[middle]
    return (ordered[middle - 1] + ordered[middle]) / 2


def _range(values: Sequence[float]) -> list[float] | None:
    if not values:
        return None
    return [min(values), max(values)]


def _sanitize_text(text: str, replacements: Sequence[tuple[str, str]]) -> str:
    value = text
    for needle, replacement in replacements:
        if needle:
            value = value.replace(needle, replacement)
    return value


def sanitize_structure(value: Any, replacements: Sequence[tuple[str, str]]) -> Any:
    if isinstance(value, str):
        return _sanitize_text(value, replacements)
    if isinstance(value, list):
        return [sanitize_structure(item, replacements) for item in value]
    if isinstance(value, dict):
        return {
            sanitize_structure(key, replacements): sanitize_structure(item, replacements)
            for key, item in value.items()
        }
    return value


def summarize_package_trials(
    trials: Sequence[dict[str, Any]],
    package_specs: Sequence[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    observations: list[dict[str, Any]] = []
    groups: dict[tuple[str, str, bool], list[dict[str, Any]]] = {}
    failed_trials: list[dict[str, Any]] = []
    for trial in trials:
        if trial.get("kind") != "package":
            continue
        if trial.get("status") not in ("pass", "failed", "aborted"):
            continue
        for condition in trial.get("conditions", []):
            build = condition.get("build") or {}
            test_run = condition.get("test_run") or {}
            attribution = condition.get("attribution") or {}
            compile_info = attribution.get("compile") or {}
            link_info = attribution.get("link") or {}
            edit = condition.get("edit")
            row = {
                "package_id": condition.get("package_id") or trial.get("package_id"),
                "condition": condition.get("condition"),
                "sample": condition.get("sample"),
                "trial_id": condition.get("trial_id") or trial.get("trial_id"),
                "instrumented": condition.get("instrumented", trial.get("instrumented", True)),
                "status": condition.get("status"),
                "selector": condition.get("selector"),
                "tags": condition.get("tags"),
                "inherited_tags": condition.get("inherited_tags", []),
                "race": condition.get("race"),
                "build_seconds": build.get("elapsed_seconds"),
                "build_exit_code": build.get("exit_code"),
                "test_seconds": test_run.get("elapsed_seconds"),
                "test_exit_code": test_run.get("exit_code"),
                "test_pass_observed": test_run.get("pass_observed"),
                "compile_interval_seconds": compile_info.get("interval_seconds"),
                "compile_work_seconds": compile_info.get("work_seconds"),
                "compile_invocations": compile_info.get("invocations"),
                "compile_variants": compile_info.get("variants", []),
                "observed_compile_variant_count": condition.get(
                    "observed_compile_variant_count", len(compile_info.get("variants", []))
                ),
                "observed_target_variants": condition.get("observed_target_variants", []),
                "observed_link_outputs": condition.get(
                    "observed_link_outputs", link_info.get("outputs", [])
                ),
                "edit_invalidation": condition.get("edit_invalidation"),
                "prebuild_output_exists": condition.get("prebuild_output_exists"),
                "output_removed_before_build": condition.get("output_removed_before_build"),
                "link_interval_seconds": link_info.get("interval_seconds"),
                "link_work_seconds": link_info.get("work_seconds"),
                "link_invocations": link_info.get("invocations"),
                "link_outputs": link_info.get("outputs", []),
                "queue_wait_seconds": attribution.get("queue_wait_seconds"),
                "queue_wait_reason": attribution.get("queue_wait_reason"),
                "trace_present": attribution.get("present"),
                "trace_complete": attribution.get("complete"),
                "trace_reasons": attribution.get("reasons", []),
                "activity_start": (trial.get("activity") or {}).get("start"),
                "activity_end": (trial.get("activity") or {}).get("end"),
                "peak_rss_kib": build.get("peak_rss_kib"),
                "peak_rss_scope": build.get("peak_rss_scope"),
                "cache_before_bytes": (condition.get("cache") or {}).get("before", {}).get("bytes"),
                "cache_after_bytes": (condition.get("cache") or {}).get("after", {}).get("bytes"),
                "cache_state": (condition.get("cache") or {}).get("state"),
                "cache_retained": (condition.get("cache") or {}).get("retained_from_previous"),
                "output_sha256": (condition.get("output") or {}).get("sha256"),
                "output_bytes": (condition.get("output") or {}).get("bytes"),
                "edit": edit,
                "pristine_file_digests": condition.get("pristine_file_digests"),
                "rebuild_comparison": condition.get("rebuild_comparison"),
                "flags_sanitized": condition.get("flags_sanitized"),
                "gaps": condition.get("gaps", []),
                "reasons": condition.get("reasons", []),
                "contaminated": bool(condition.get("contaminated")),
            }
            observations.append(row)
            groups.setdefault(
                (row["package_id"], row["condition"], bool(row["instrumented"])), []
            ).append(row)
        if trial.get("status") != "pass":
            failed_trials.append(
                {
                    "trial_id": trial.get("trial_id"),
                    "kind": "package",
                    "package_id": trial.get("package_id"),
                    "sample": trial.get("sample"),
                    "status": trial.get("status"),
                    "reasons": trial.get("reasons", []),
                    "gaps": [
                        gap
                        for condition in trial.get("conditions", [])
                        for gap in condition.get("gaps", [])
                    ],
                }
            )
    summaries: list[dict[str, Any]] = []
    for (package_id, condition, instrumented), rows in sorted(groups.items()):
        successful = [row for row in rows if row["status"] == "pass"]
        metric_names = (
            "build_seconds",
            "test_seconds",
            "compile_interval_seconds",
            "compile_work_seconds",
            "link_interval_seconds",
            "link_work_seconds",
            "peak_rss_kib",
        )
        stats: dict[str, Any] = {}
        for metric in metric_names:
            values = [
                float(row[metric])
                for row in successful
                if row.get(metric) is not None
            ]
            stats[metric] = {
                "median": _median(values),
                "range": _range(values),
                "count": len(values),
            }
        summaries.append(
            {
                "package_id": package_id,
                "condition": condition,
                "instrumented": instrumented,
                "attempted": len(rows),
                "successful": len(successful),
                "failed": len(rows) - len(successful),
                "single_sample": len(rows) == 1,
                "contaminated_trials": [
                    row["trial_id"] for row in rows if row.get("contaminated")
                ],
                "stats": stats,
                "samples": rows,
                "failed_attempts": [row for row in rows if row["status"] != "pass"],
                "gaps": sorted({gap for row in rows for gap in row.get("gaps", [])}),
            }
        )
    missing: list[dict[str, Any]] = []
    present_keys = {(item["package_id"], item["condition"], item["instrumented"]) for item in summaries}
    expected_specs = list(package_specs) if package_specs is not None else PACKAGE_SPECS
    for spec in expected_specs:
        for condition in CONDITIONS:
            key = (spec["id"], condition, True)
            if key not in present_keys:
                missing.append({"package_id": spec["id"], "condition": condition, "instrumented": True})
    return {
        "observations": observations,
        "summaries": summaries,
        "failed_trials": failed_trials,
        "missing_conditions": missing,
        "expected_condition_count": len(expected_specs) * len(CONDITIONS),
    }


def summarize_fixture_trials(trials: Sequence[dict[str, Any]]) -> dict[str, Any]:
    rows: list[dict[str, Any]] = []
    failed: list[dict[str, Any]] = []
    for trial in trials:
        if trial.get("kind") != "fixture":
            continue
        for condition in trial.get("conditions", []):
            build = condition.get("build") or {}
            attribution = condition.get("attribution") or {}
            compile_info = attribution.get("compile") or {}
            link_info = attribution.get("link") or {}
            rows.append(
                {
                    "fixture_id": condition.get("fixture_id"),
                    "condition": condition.get("condition"),
                    "status": condition.get("status"),
                    "recipe": condition.get("recipe"),
                    "recipe_branch": condition.get("recipe_branch"),
                    "prebuild_output_exists": condition.get("prebuild_output_exists"),
                    "output_removed_before_build": condition.get("output_removed_before_build"),
                    "expected_test": trial.get("expected_test"),
                    "listed_fixture": condition.get("listed_fixture"),
                    "listed_tests_count": len(condition.get("listed_tests", [])),
                    "build_seconds": build.get("elapsed_seconds"),
                    "build_exit_code": build.get("exit_code"),
                    "compile_interval_seconds": compile_info.get("interval_seconds"),
                    "compile_work_seconds": compile_info.get("work_seconds"),
                    "compile_invocations": compile_info.get("invocations"),
                    "link_interval_seconds": link_info.get("interval_seconds"),
                    "link_invocations": link_info.get("invocations"),
                    "peak_rss_kib": build.get("peak_rss_kib"),
                    "peak_rss_scope": build.get("peak_rss_scope"),
                    "output_sha256": (condition.get("output") or {}).get("sha256"),
                    "output_bytes": (condition.get("output") or {}).get("bytes"),
                    "cache_state": (condition.get("cache") or {}).get("state"),
                    "cache_after_bytes": (condition.get("cache") or {}).get("after", {}).get("bytes"),
                    "activity_start": (trial.get("activity") or {}).get("start"),
                    "activity_end": (trial.get("activity") or {}).get("end"),
                    "contaminated": bool(condition.get("contaminated")),
                    "gaps": condition.get("gaps", []),
                    "reasons": condition.get("reasons", []),
                }
            )
        if trial.get("status") != "pass":
            failed.append(
                {
                    "trial_id": trial.get("trial_id"),
                    "fixture_id": trial.get("fixture_id"),
                    "status": trial.get("status"),
                    "reasons": trial.get("reasons", []),
                }
            )
    missing = [
        f"{spec['id']}:{condition}"
        for spec in FIXTURE_SPECS
        for condition in ("cold", "warm")
        if not any(
            row["fixture_id"] == spec["id"]
            and row["condition"] == condition
            and row["status"] == "pass"
            for row in rows
        )
    ]
    return {"rows": rows, "failed_trials": failed, "missing": missing}


def summarize_dev_trial(trial: dict[str, Any] | None) -> dict[str, Any]:
    if not trial:
        return {"available": False, "gaps": ["development timestamp trial not run"], "binaries": []}
    return {
        "available": True,
        "trial_id": trial.get("trial_id"),
        "status": trial.get("status"),
        "host_goos": trial.get("host_goos"),
        "host_goarch": trial.get("host_goarch"),
        "native_agentctl": trial.get("native_agentctl"),
        "additional_linux_amd64_helper": trial.get("additional_linux_amd64_helper"),
        "dry_run": trial.get("dry_run"),
        "builds": trial.get("builds", []),
        "binaries": trial.get("binaries", []),
        "comparison": trial.get("comparison", {}),
        "contaminated": trial.get("contaminated"),
        "contamination_reasons": trial.get("contamination_reasons", []),
        "gaps": trial.get("gaps", []),
        "reasons": trial.get("reasons", []),
    }


def build_overhead_control(trials: Sequence[dict[str, Any]]) -> dict[str, Any]:
    instrumented = summarize_package_trials(trials)
    rows = []
    gaps = []
    for spec in PACKAGE_SPECS:
        for condition in ("cold", "warm", "unchanged"):
            control_summaries = [
                item
                for item in instrumented["summaries"]
                if item["package_id"] == spec["id"]
                and item["condition"] == condition
                and not item["instrumented"]
            ]
            instrumented_summaries = [
                item
                for item in instrumented["summaries"]
                if item["package_id"] == spec["id"]
                and item["condition"] == condition
                and item["instrumented"]
            ]
            if not control_summaries or not instrumented_summaries:
                continue
            control = control_summaries[0]
            observed = instrumented_summaries[0]
            for metric in ("build_seconds", "test_seconds"):
                base = control["stats"][metric]["median"]
                current = observed["stats"][metric]["median"]
                if base is None or current is None:
                    continue
                rows.append(
                    {
                        "package_id": spec["id"],
                        "condition": condition,
                        "metric": metric,
                        "instrumented_seconds": current,
                        "control_seconds": base,
                        "overhead_seconds": current - base,
                        "overhead_percent": (
                            ((current - base) / base * 100.0) if base else None
                        ),
                        "instrumented_samples": observed["attempted"],
                        "control_samples": control["attempted"],
                        "single_sample": observed["attempted"] == 1 or control["attempted"] == 1,
                    }
                )
    if not rows:
        gaps.append("no matched uninstrumented control rows were collected")
    return {
        "rows": rows,
        "gaps": gaps,
        "scope": "matched cold/warm/unchanged control for the first selected package; sampling bound, not a fleet estimate",
    }


def build_ranking(report_data: dict[str, Any]) -> list[dict[str, Any]]:
    package_summary = report_data.get("package_summary", {})
    fixture_summary = report_data.get("fixture_summary", {})
    dev_summary = report_data.get("dev_summary", {})
    ci = report_data.get("ci_evidence", {}) or {}

    def condition_median(package_id: str, condition: str, metric: str) -> float | None:
        for item in package_summary.get("summaries", []):
            if (
                item["package_id"] == package_id
                and item["condition"] == condition
                and item["instrumented"]
            ):
                return item.get("stats", {}).get(metric, {}).get("median")
        return None

    dev_binaries = dev_summary.get("binaries", [])
    dev_passed = dev_summary.get("status") == "pass"
    relinked = [
        item
        for item in dev_binaries
        if item.get("changed_timestamp_link_status", item.get("link_status")) == "executed"
    ]
    link_unknown = [
        item
        for item in dev_binaries
        if item.get("changed_timestamp_link_status", item.get("link_status")) == "unknown"
    ]
    warm_unchanged_digest = [
        item for item in dev_binaries if item.get("warm_same_timestamp_digest_changed") is False
    ]
    warm_not_relinked = [
        item
        for item in dev_binaries
        if item.get("warm_same_timestamp_link_status") == "not_executed"
    ]
    digest_changed = [item for item in dev_binaries if item.get("changed_timestamp_digest_changed")]
    link_work_values = [
        float(item.get("link_work_seconds"))
        for item in dev_binaries
        if item.get("link_work_seconds") is not None
    ]
    link_work_total = sum(link_work_values) if len(link_work_values) == len(dev_binaries) and dev_binaries else None
    dev_contaminated = bool(
        "contaminated" in str(dev_summary.get("gaps", []))
        or any("contaminated" in str(gap) for gap in dev_summary.get("gaps", []))
        or dev_summary.get("contaminated")
    )
    dry_commands = (dev_summary.get("dry_run") or {}).get("commands", [])
    fixture_rows = fixture_summary.get("rows", [])
    delivery_cold = next(
        (
            row
            for row in fixture_rows
            if row.get("fixture_id") == "delivery" and row.get("condition") == "cold"
        ),
        None,
    )
    send_now_cold = next(
        (
            row
            for row in fixture_rows
            if row.get("fixture_id") == "send-now" and row.get("condition") == "cold"
        ),
        None,
    )
    lint_times = []
    shard_times = []
    for attempt in ci.get("attempts", []):
        duration = (attempt.get("step_durations_seconds") or {}).get("Run golangci-lint")
        if duration is not None:
            lint_times.append(duration)
    for item in ci.get("shard_timings", []):
        if (
            str(item.get("name", "")).startswith("Backend Tests (")
            and item.get("execution_seconds") is not None
            and item.get("conclusion") != "skipped"
        ):
            shard_times.append(float(item["execution_seconds"]))
    orchestrator_cold = condition_median("orchestrator", "cold", "build_seconds")
    orchestrator_test_edit = condition_median("orchestrator", "test_edit", "compile_interval_seconds")
    orchestrator_compile = condition_median("orchestrator", "production_edit", "compile_interval_seconds")
    package_contaminated = any(
        item.get("contaminated_trials")
        for item in package_summary.get("summaries", [])
        if item.get("instrumented")
    )
    fixture_contaminated = any(
        row.get("contaminated") or any("contaminated" in str(gap) for gap in row.get("gaps", []))
        for row in fixture_rows
    )
    ranking = [
        {
            "rank": 1,
            "id": "B2",
            "priority": "P0",
            "name": "incremental development builds",
            "observed_evidence": (
                [
                    f"{len(warm_not_relinked)}/{len(dev_binaries)} development binaries skipped linking on a warm same-timestamp repeat; "
                    f"{len(warm_unchanged_digest)}/{len(dev_binaries)} warm repeat digests unchanged",
                    f"{len(relinked)}/{len(dev_binaries)} development binaries executed a link on a changed BUILD_TIME alone"
                    if not link_unknown
                    else f"changed-timestamp link observation unknown for {len(link_unknown)}/{len(dev_binaries)} binaries",
                    (
                        f"{len(digest_changed)}/{len(dev_binaries)} output digests changed; summed observed link work {link_work_total:.3f}s"
                        if link_work_total is not None
                        else f"{len(digest_changed)}/{len(dev_binaries)} output digests changed; link work unknown with reasons"
                    ),
                    f"dry-run build-dev projection lists {len(dry_commands)} go build commands; native agentctl and additional linux/amd64 helper roles recorded separately"
                    if dry_commands
                    else "build-dev dry-run helper inventory unavailable (gap)",
                ]
                if dev_passed and dev_binaries
                else [
                    "development timestamp trial failed or produced unknown observations; no link claim published"
                ]
            ) + (["development timestamp trial is contaminated by sibling host load; treat timing as descriptive"] if dev_contaminated else []),
            "evidence_refs": ["dev_timestamp"],
            "assumptions": [
                "the measured host relink behavior represents development build usage",
                "revision, version, output directory and cache were held constant while only BUILD_TIME changed",
            ],
            "projections": [
                "Projected (not measured): avoiding relinks for unchanged binaries could reduce repeated build-dev time; fleet savings are not claimed."
            ],
            "gaps": (
                list(dev_summary.get("gaps", []))
                or list(dev_summary.get("reasons", []))
                or (["single timestamp pair on one host"] if dev_binaries else ["no development timestamp measurement"])
            ),
            "next_experiment": (
                "Repeat matched same-timestamp and changed-timestamp build-dev runs on a quiet host, "
                "vary host OS/arch, and record link count plus wall time per binary."
            ),
        },
        {
            "rank": 2,
            "id": "B3",
            "priority": "P0",
            "name": "narrow E2E fixture compilation",
            "observed_evidence": [
                (
                    f"delivery fixture cold build {delivery_cold.get('build_seconds')}s; "
                    f"send-now fixture cold build {send_now_cold.get('build_seconds')}s"
                    if delivery_cold and send_now_cold
                    else "fixture cold build observations unavailable (gap)"
                ),
                (
                    f"fixture test lists verified intended tests: delivery={delivery_cold.get('listed_fixture') if delivery_cold else None}, "
                    f"send-now={send_now_cold.get('listed_fixture') if send_now_cold else None}"
                ),
                (
                    f"send-now recipe branch observed as {send_now_cold.get('recipe_branch')}; "
                    f"delivery recipe branch observed as {delivery_cold.get('recipe_branch') if delivery_cold else None}"
                    if send_now_cold
                    else "fixture recipe branches not observed (gap)"
                ),
            ] + (["fixture trials are contaminated by sibling host load; cold/warm timings are descriptive"] if fixture_contaminated else []),
            "evidence_refs": ["fixture_trials"],
            "assumptions": [
                "fixture build wall time reflects the selected recipe and private cold cache",
                "the listed test names prove the intended fixture is present, not that the browser journey passed",
            ],
            "projections": [
                "Projected (not measured): narrowing fixture compilation to only required production files and fixture tests may reduce fixture build time; hosted savings are unmeasured."
            ],
            "gaps": list(fixture_summary.get("missing", []))
            or (
                (["contaminated fixture trials; single cold sample per fixture; native Windows recipe not measured on this host"]
                 if fixture_contaminated
                 else ["single cold sample per fixture; native Windows recipe not measured on this host"])
            ),
            "next_experiment": (
                "Repeat independent cold and warm fixture builds on Unix and Windows, compare selected "
                "files/packages and wall time, and verify each binary lists only intended fixtures."
            ),
        },
        {
            "rank": 3,
            "id": "B4",
            "priority": "P1",
            "name": "slow tests and shard balance",
            "observed_evidence": [
                (
                    "static attempt lint step durations: " + ", ".join(f"{value:.0f}s" for value in lint_times)
                    if lint_times
                    else "lint step durations unavailable (gap)"
                ),
                (
                    "hosted backend test shard execution seconds range: "
                    + f"{min(shard_times):.0f}-{max(shard_times):.0f}s"
                    if shard_times
                    else "hosted backend shard durations unavailable (gap)"
                ),
                "local matrix measures focused package build/run costs, not per-test slow cases",
            ],
            "evidence_refs": ["ci_evidence", "package_matrix"],
            "assumptions": [
                "hosted shard durations include runner overhead and test execution and are not pure test time",
                "lint timeout and shard balance are separate costs",
            ],
            "projections": [
                "Projected (not measured): rebalancing slow tests or shards could reduce critical-path wait; no target or saving is assumed."
            ],
            "gaps": [
                "per-test local timing and stable shard critical-path comparison are not collected in this baseline"
            ],
            "next_experiment": (
                "Collect per-package/per-test JSON durations on a quiet host and compare shard critical paths "
                "before and after a controlled slow-test move."
            ),
        },
        {
            "rank": 4,
            "id": "B5",
            "priority": "P1",
            "name": "orchestrator package pilot",
            "observed_evidence": [
                (
                    f"orchestrator cold build median {orchestrator_cold}s"
                    if orchestrator_cold is not None
                    else "orchestrator cold build unavailable (gap)"
                ),
                (
                    f"orchestrator production-edit compile interval median {orchestrator_compile}s; "
                    f"test-edit compile interval median {orchestrator_test_edit}s"
                    if orchestrator_compile is not None or orchestrator_test_edit is not None
                    else "orchestrator edit compile intervals unavailable (gap)"
                ),
                "test-only edit is recorded against the test variant; production fan-out is not established",
            ] + (["package trials are contaminated by sibling host load; edit compile intervals include unresolved wrapper wait"] if package_contaminated else []),
            "evidence_refs": ["package_matrix", "consumer_inventory"],
            "assumptions": [
                "the orchestrator package is a candidate pilot boundary",
                "focused fixed tests approximate package build cost but not full suite cost",
            ],
            "projections": [
                "Projected (not measured): a narrow orchestrator package pilot could reuse unchanged package work; CI impact is unmeasured."
            ],
            "gaps": [
                "single host local observations; no CI package pilot comparison; reverse consumers outside measured commands have unknown rebuild status"
            ] + (["package trials contaminated by sibling host load; timing is descriptive only"] if package_contaminated else []),
            "next_experiment": (
                "Repeat matched cold/warm/edit samples for orchestrator and compare a controlled CI pilot "
                "against full backend coverage, including dependency closure and failure detection."
            ),
        },
    ]
    return ranking


def render_baseline_markdown(report: dict[str, Any]) -> str:
    lines: list[str] = []
    lines.append("# Go build diagnostics baseline")
    lines.append("")
    lines.append(
        f"Generated by `scripts/go-build-diagnostics.py` on {report.get('generated_at', 'unknown')}. "
        "This is an on-demand, serial, local measurement; hosted evidence is read-only and no optimization or CI policy was changed."
    )
    lines.append("")
    lines.append("## Identity and environment")
    lines.append("")
    identity = report.get("identity", {})
    lines.append(f"- Run ID: `{identity.get('run_id')}`")
    lines.append(f"- Revision: `{identity.get('commit')}` (tree `{identity.get('tree_sha')}`)")
    lines.append(f"- Driver SHA-256 (measured): `{identity.get('driver_sha256')}`")
    if report.get("report_reanalysis"):
        note = report["report_reanalysis"]
        lines.append(
            f"- Report reanalysis: `{note.get('reason')}`; current script SHA-256 `{note.get('script_sha256')}`"
        )
    lines.append(f"- Snapshot manifest SHA-256: `{identity.get('snapshot_manifest_sha256')}`")
    lines.append(f"- Samples requested: {report.get('samples')}")
    lines.append(f"- Private scratch budget: {report.get('disk_budget_gib')} GiB; minimum free headroom: {report.get('min_free_gib')} GiB")
    env = report.get("environment", {})
    lines.append(
        f"- Host: {env.get('os')}; CPU: {env.get('cpu_model')} ({env.get('cpu_count')} logical); "
        f"memory total {env.get('memory_total_kib')} KiB; loadavg start {env.get('loadavg')}"
    )
    lines.append(
        f"- Go: {env.get('go_version')} {env.get('goos')}/{env.get('goarch')} CGO={env.get('cgo_enabled')}; "
        f"tags={env.get('tags')} inherited_tags={env.get('inherited_tags', [])} race={env.get('race')} parallelism={env.get('parallelism')}"
    )
    lines.append(
        f"- Effective flags (sanitized): `{' '.join(env.get('effective_flags_sanitized', []))}`"
    )
    dep = env.get("dependency_cache", {})
    lines.append(
        f"- Dependency cache availability: {dep.get('available')} ({dep.get('method')}); network fetches disabled during measurement"
    )
    lines.append(
        f"- Host wrapper present: {env.get('host_wrapper_present')}; dependency cache path and raw flags are kept private"
    )
    lines.append("")
    lines.append("## Package matrix")
    lines.append("")
    package_summary = report.get("package_summary", {})
    lines.append(
        f"Expected {package_summary.get('expected_condition_count', 20)} package conditions "
        "(4 packages x 5 conditions). Cold and warm rows are never pooled; single observations are labelled."
    )
    lines.append("")
    lines.append(
        "| Package | Condition | Samples (attempted/pass) | Contaminated | Build s (median, range) | Test run s (median, range) | Compile interval s | Compile work s | Link interval s | Links | Queue wait | Peak RSS KiB (scope) |"
    )
    lines.append("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
    for item in package_summary.get("summaries", []):
        if not item.get("instrumented"):
            continue
        stats = item.get("stats", {})
        build = stats.get("build_seconds", {})
        test = stats.get("test_seconds", {})
        compile_i = stats.get("compile_interval_seconds", {})
        compile_w = stats.get("compile_work_seconds", {})
        link_i = stats.get("link_interval_seconds", {})
        rss = stats.get("peak_rss_kib", {})
        sample_label = "single sample" if item.get("single_sample") else f"{item.get('successful')}/{item.get('attempted')}"
        queue = item.get("samples", [{}])[0].get("queue_wait_seconds") if item.get("samples") else None
        queue_label = "unknown (reason recorded)" if queue is None else f"{queue:.3f}s"
        rss_scope = item.get("samples", [{}])[0].get("peak_rss_scope") if item.get("samples") else None
        contaminated = "yes" if item.get("contaminated_trials") else "no"
        lines.append(
            f"| {item.get('package_id')} | {item.get('condition')} | {sample_label} | {contaminated} | "
            f"{build.get('median')} {build.get('range')} | {test.get('median')} {test.get('range')} | "
            f"{compile_i.get('median')} | {compile_w.get('median')} | {link_i.get('median')} | "
            f"{item.get('samples', [{}])[0].get('link_invocations') if item.get('samples') else None} | {queue_label} | "
            f"{rss.get('median')} ({'maximum individual process, not tree sum' if rss_scope else 'unknown'}) |"
        )
    missing = package_summary.get("missing_conditions", [])
    if missing:
        lines.append("")
        lines.append("Missing mandatory package conditions: " + ", ".join(f"{m['package_id']}:{m['condition']}" for m in missing))
    failed_trials = package_summary.get("failed_trials", [])
    if failed_trials:
        lines.append("")
        lines.append("Failed package attempts:")
        for item in failed_trials:
            lines.append(f"- `{item.get('trial_id')}` ({item.get('package_id')}): {item.get('status')}; reasons={item.get('reasons')}; gaps={item.get('gaps')}")
    else:
        lines.append("")
        lines.append("Failed package attempts: none observed.")
    lines.append("")
    lines.append("### Attribution notes")
    lines.append("")
    lines.append(
        "- Compile and link elapsed times merge overlapping intervals within each tool class; summed tool work is reported separately and never added to wall time."
    )
    lines.append(
        "- Queue wait is unknown unless attributable wrapper events or owned waiter observations exist; host lock counts alone never time a command. "
        "Unresolved wrapper wait inside observer tool intervals is flagged."
    )
    lines.append(
        "- Report JSON records observed compile variants; the baseline lists variant counts, target/edit invalidations and comment-only edit scope separately from potential reverse consumers. Consumers outside the measured command have unknown rebuild status."
    )
    lines.append("")
    lines.append("### Package condition detail")
    lines.append("")
    lines.append("| Package | Condition | Selector | Tags/race | Flags | Cache before→after (state) | Activity peers/load start→end | Target observed variants | Edit scope / observed rebuilds | Reasons/gaps |")
    lines.append("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
    for row in package_summary.get("observations", []):
        if not row.get("instrumented"):
            continue
        activity_start = row.get("activity_start") or {}
        activity_end = row.get("activity_end") or {}
        target_variants = ",".join(
            f"{item.get('import_path')}:{item.get('variant')}"
            for item in (row.get("observed_target_variants") or [])
        ) or "none"
        edit = row.get("edit") or {}
        invalidation = row.get("edit_invalidation") or {}
        if edit or invalidation:
            rebuilds = ",".join(
                f"{item.get('import_path')}:{item.get('variant')}"
                for item in (invalidation.get("observed_rebuilds_after_edit") or [])
            ) or "none"
            edit_label = f"{edit.get('scope') or invalidation.get('scope')}; observed_rebuilds={rebuilds}; comment_only={edit.get('comment_only', invalidation.get('comment_only'))}"
        else:
            edit_label = "none"
        reasons = "; ".join(
            [str(item) for item in row.get("reasons", [])]
            + [str(item) for item in row.get("gaps", [])]
        ) or "none"
        flags_label = " ".join(row.get("flags_sanitized") or [])
        lines.append(
            f"| {row.get('package_id')} | {row.get('condition')} | {row.get('selector')} | "
            f"tags={row.get('tags')} inherited={row.get('inherited_tags', [])} race={row.get('race')} | "
            f"`{flags_label}` | {row.get('cache_before_bytes')}→{row.get('cache_after_bytes')} ({row.get('cache_state')}) | "
            f"{activity_start.get('peer_build_count')}/{activity_start.get('loadavg')}→"
            f"{activity_end.get('peer_build_count')}/{activity_end.get('loadavg')} | {target_variants} | {edit_label} | {reasons} |"
        )
    control = report.get("overhead_control", {})
    lines.append("")
    lines.append("### Instrumentation overhead control")
    lines.append("")
    lines.append(control.get("scope", "uninstrumented matched control"))
    if control.get("rows"):
        lines.append("")
        lines.append("| Package | Condition | Metric | Instrumented s | Control s | Overhead s | Overhead % | Single sample |")
        lines.append("| --- | --- | --- | --- | --- | --- | --- | --- |")
        for row in control["rows"]:
            lines.append(
                f"| {row.get('package_id')} | {row.get('condition')} | {row.get('metric')} | "
                f"{row.get('instrumented_seconds')} | {row.get('control_seconds')} | "
                f"{row.get('overhead_seconds')} | {row.get('overhead_percent')} | {row.get('single_sample')} |"
            )
    else:
        lines.append("No matched control rows: " + "; ".join(control.get("gaps", [])))
    lines.append("")
    lines.append("## Fixture costs")
    lines.append("")
    fixture_summary = report.get("fixture_summary", {})
    lines.append(
        "Delivery builds the full lifecycle package tests; send-now selects production files, the leak guard and fixture on Unix and the package on native Windows. "
        "Each fixture used an independent cold then warm private cache and the binary was checked with `-test.list`."
    )
    lines.append("")
    lines.append("| Fixture | Condition | Status | Recipe branch | Build s | Compile interval s | Link interval s | Output SHA-256 | Listed intended fixture | Gaps |")
    lines.append("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
    for row in fixture_summary.get("rows", []):
        lines.append(
            f"| {row.get('fixture_id')} | {row.get('condition')} | {row.get('status')} | {row.get('recipe_branch')} | "
            f"{row.get('build_seconds')} | {row.get('compile_interval_seconds')} | {row.get('link_interval_seconds')} | "
            f"{row.get('output_sha256')} | {row.get('listed_fixture')} ({row.get('listed_tests_count')} listed) | {row.get('gaps')} |"
        )
    if fixture_summary.get("missing"):
        lines.append("")
        lines.append("Missing/failed fixture conditions: " + ", ".join(fixture_summary["missing"]))
    lines.append("")
    lines.append("## Development builds, timestamp and helpers")
    lines.append("")
    dev_summary = report.get("dev_summary", {})
    dry_run = dev_summary.get("dry_run") or {}
    lines.append(
        f"Host targets: {dev_summary.get('host_goos')}/{dev_summary.get('host_goarch')}; "
        f"native agentctl={dev_summary.get('native_agentctl')}; additional linux/amd64 helper on this host={dev_summary.get('additional_linux_amd64_helper')}. "
        "Dry-run commands are projections only; native agentctl and the additional linux/amd64 helper are separate roles on hosts that need both."
    )
    if dry_run:
        lines.append("")
        lines.append(f"Dry-run projection (`make -n build-dev`): status={dry_run.get('status')}, commands={len(dry_run.get('commands', []))}")
        for command in dry_run.get("commands", []):
            lines.append(
                f"- `{command.get('output_binary')}` from `{command.get('go_target')}`; cross_env={command.get('cross_env')}; ldflags={command.get('uses_ldflags')}; projection={command.get('projection')}"
            )
    lines.append("")
    lines.append(
        "Timestamp control: three `build-dev` builds held revision, version, output directory and cache constant: cold timestamp A, warm same-timestamp A repeat, then changed timestamp B. "
        "Link observations with missing or ambiguous target identity are reported as unknown, never as zero."
    )
    if dev_summary.get("builds"):
        lines.append("")
        lines.append("| Build | Kind | BUILD_TIME | Exit | Status | Trace present/complete |")
        lines.append("| --- | --- | --- | --- | --- | --- |")
        for row in dev_summary["builds"]:
            lines.append(
                f"| {row.get('index')} | {row.get('kind')} | {row.get('build_time')} | {row.get('exit_code')} | "
                f"{row.get('status')} | {row.get('trace_present')}/{row.get('trace_complete')} |"
            )
    if dev_summary.get("binaries"):
        lines.append("")
        lines.append("| Binary | Role / target identity | Warm repeat link / digest changed | Changed timestamp link / digest changed | Link interval s | Reasons |")
        lines.append("| --- | --- | --- | --- | --- | --- |")
        for row in dev_summary["binaries"]:
            reasons = "; ".join(
                str(item)
                for item in (
                    [row.get("warm_same_timestamp_link_reason"), row.get("changed_timestamp_link_reason")]
                )
                if item
            ) or "none"
            lines.append(
                f"| {row.get('name')} | {row.get('role')} {row.get('target_identity')} | "
                f"{row.get('warm_same_timestamp_link_status')} / {row.get('warm_same_timestamp_digest_changed')} | "
                f"{row.get('changed_timestamp_link_status')} / {row.get('changed_timestamp_digest_changed')} | "
                f"{row.get('link_interval_seconds')} | {reasons} |"
            )
    else:
        lines.append("Timestamp binary observations unavailable: " + "; ".join(dev_summary.get("gaps", [])))
    if dev_summary.get("status") != "pass":
        lines.append("")
        lines.append("Development timestamp trial status: " + str(dev_summary.get("status")))
        lines.append("Reasons: " + "; ".join(dev_summary.get("reasons", []) or dev_summary.get("gaps", [])))
    lines.append("")
    lines.append("## CI attempts, cache and queue evidence")
    lines.append("")
    ci = report.get("ci_evidence", {}) or {}
    if ci.get("attempts"):
        lines.append(
            "Ready delay follows `.github/scripts/ci-efficiency.py` attempt semantics with verified workflow dependencies. "
            "Job creation, prerequisite completion, runner start, restore, build, lint and save are kept separate."
        )
        lines.append("")
        lines.append("| Job | Attempt | Revision | Created | Prerequisite completed | Runner start | Ready delay from prereq s | Attempt-local ready delay s | Cache step s | Build s | Lint s | Post save s | Conclusion | Writer eligible | Source |")
        lines.append("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
        for attempt in ci["attempts"]:
            delay = attempt.get("delay", {})
            steps = attempt.get("step_durations_seconds", {})
            ready = attempt.get("ci_efficiency_ready_delay_seconds")
            if ready is None:
                ready = delay.get("ready_delay_from_prerequisite_seconds")
                ready_label = f"{ready} (direct formula; prerequisite reused)" if delay.get("prerequisite_reused_before_attempt") else f"{ready} (direct formula)"
            else:
                ready_label = str(ready)
            lines.append(
                f"| {attempt.get('job_id')} | {attempt.get('run_attempt')} | {attempt.get('head_sha')} | "
                f"{delay.get('job_created_at')} | {delay.get('prerequisite_completed_at')} | {delay.get('job_started_at')} | "
                f"{ready_label} | "
                f"{delay.get('attempt_local_ready_delay_seconds')} | {steps.get('Cache Go modules and compilation')} | "
                f"{steps.get('Build')} | {steps.get('Run golangci-lint')} | {steps.get('Post Cache Go modules and compilation')} | "
                f"{attempt.get('conclusion')} | {attempt.get('writer_eligible')} ({attempt.get('writer_reason')}) | {attempt.get('source_url')} |"
            )
        lines.append("")
        for attempt in ci["attempts"]:
            cache = attempt.get("cache", {})
            lines.append(
                f"- Job `{attempt.get('job_id')}` attempt {attempt.get('run_attempt')}: modules={cache.get('modules', {}).get('state')}, "
                f"build={cache.get('build', {}).get('state')}, lint={cache.get('lint', {}).get('state')}; "
                f"family={cache.get('family')}; exact/fallback keys recorded; toolchain/recipe/configuration are embedded in hashed keys; "
                f"prerequisite reused before attempt={attempt.get('delay', {}).get('prerequisite_reused_before_attempt')}; "
                f"log={attempt.get('log_status')} ({attempt.get('log_reason')}); workflow needs verified={attempt.get('workflow_needs_verified')}."
            )
        retry = ci.get("retry", {})
        lines.append("")
        lines.append(f"Retry/cache benefit: established={retry.get('established')}; {retry.get('reason')}")
        if ci.get("producer_checks"):
            lines.append("")
            lines.append("Producer checks:")
            for check in ci["producer_checks"]:
                if check.get("status") == "available":
                    lines.append(
                        f"- Main job `{check.get('job_id')}` ({check.get('head_sha')}): saved_keys={check.get('saved_keys')}; "
                        f"identity={check.get('identity')}; key_relationships={check.get('key_relationships')}; "
                        f"conclusion={check.get('conclusion')}"
                    )
                else:
                    lines.append(f"- Main job `{check.get('job_id')}`: unavailable ({check.get('reason')})")
        if ci.get("shard_timings"):
            lines.append("")
            lines.append(
                "Hosted job timings (attempt-qualified): "
                + "; ".join(
                    f"{item.get('name')} attempt {item.get('run_attempt')}={item.get('execution_seconds')}s"
                    for item in ci["shard_timings"]
                )
            )
        if ci.get("gaps"):
            lines.append("")
            lines.append("CI evidence gaps: " + "; ".join(ci["gaps"]))
    else:
        lines.append("CI evidence unavailable: " + "; ".join(ci.get("gaps", ["no --ci-job evidence supplied"])))
    lines.append("")
    lines.append("## Consumer inventory")
    lines.append("")
    inventory = report.get("consumer_inventory", {})
    if inventory:
        lines.append(f"Status: {inventory.get('status')}; boundary: {inventory.get('tag_boundary')}")
        for package_id, item in (inventory.get("consumers") or {}).items():
            production = item.get("production", {})
            test = item.get("test_only", {})
            lines.append(
                f"- `{package_id}` production file `{item.get('production_file')}`: status={production.get('status')}, scope={production.get('scope')}, "
                f"consumers={production.get('consumers')}, outside-measured-command status={production.get('outside_measured_command_status')}; "
                f"test file `{item.get('test_file')}`: {test.get('status')} ({test.get('reason')})."
            )
        if inventory.get("gaps"):
            lines.append("Inventory gaps: " + "; ".join(inventory["gaps"]))
    else:
        lines.append("Consumer inventory unavailable (gap).")
    lines.append("")
    lines.append("## Evidence-based ranking and next experiments")
    lines.append("")
    lines.append(
        "Observed evidence is kept separate from projections. The confirmed parent roadmap names and priorities are B2 incremental development builds (P0), "
        "B3 narrow E2E fixture compilation (P0), B4 slow tests and shard balance (P1), and B5 orchestrator package pilot (P1)."
    )
    lines.append("")
    for item in report.get("ranking", []):
        lines.append(
            f"### {item.get('rank')}. {item.get('id')} {item.get('name')} ({item.get('priority')})"
        )
        lines.append("")
        lines.append("Observed evidence:")
        for evidence in item.get("observed_evidence", []):
            lines.append(f"- {evidence}")
        lines.append("Assumptions:")
        for assumption in item.get("assumptions", []):
            lines.append(f"- {assumption}")
        lines.append("Projections (separate from observations):")
        for projection in item.get("projections", []):
            lines.append(f"- {projection}")
        lines.append("Gaps:")
        for gap in item.get("gaps", []):
            lines.append(f"- {gap}")
        lines.append(f"Next falsifying experiment: {item.get('next_experiment')}")
        lines.append("")
    lines.append("## Isolation, integrity and cleanup")
    lines.append("")
    integrity = report.get("integrity", {})
    lines.append(f"- Original checkout before/after unchanged: {integrity.get('original_unchanged')}")
    lines.append(f"- Repository root unchanged / matches requested root: {integrity.get('root_unchanged')} / {integrity.get('root_matches_requested')}")
    lines.append(
        f"- Sentinel hashes unchanged: {integrity.get('sentinels_unchanged')} "
        f"(configured={integrity.get('sentinels_configured', len(integrity.get('sentinels_before', [])))}; None means unknown/unavailable)"
    )
    lines.append(
        f"- Shared cache root unchanged (independent root stat): {integrity.get('shared_cache_root_unchanged')}; "
        f"shared cache preservation proven by sentinels: {integrity.get('shared_cache_unchanged')}; "
        f"private cache isolated: {integrity.get('shared_cache_private_isolated')}"
    )
    cleanup = report.get("cleanup", {})
    lines.append(
        f"- Owned scratch cleanup: removed={cleanup.get('removed')}, retained_for_manual_inspection={cleanup.get('retained_for_manual_inspection')}, reason={cleanup.get('reason')}"
    )
    publication = report.get("output_publication") or {}
    lines.append(
        f"- Output publication: written={publication.get('written')}, replaced_existing={publication.get('replaced_existing')}, reason={publication.get('reason')}"
    )
    lines.append(
        "- Snapshot excluded live checkout edits, verified required generated inputs, rejected escaping links and preserved local module replacements."
    )
    lines.append("")
    lines.append("## Commands, run identity and private evidence")
    lines.append("")
    lines.append("Verification commands:")
    lines.append("")
    lines.append("```bash")
    lines.append("python3 scripts/go-build-diagnostics.test.py -k isolation")
    lines.append("python3 scripts/go-build-diagnostics.test.py")
    lines.append("python3 scripts/verify.py select --json")
    lines.append("python3 scripts/go-build-diagnostics.py --revision HEAD --samples 1 --disk-budget-gib 12")
    lines.append("```")
    lines.append("")
    lines.append(
        f"Raw traces, logs, relative patches and partial observations are retained privately under the run directory (run `{identity.get('run_id')}`), outside Git; only allowlisted metadata and hashes appear here."
    )
    hashes = report.get("private_evidence_sha256", {})
    if hashes:
        lines.append("")
        lines.append("Private evidence hashes (logical names only):")
        for name in sorted(hashes):
            lines.append(f"- `{name}`: `{hashes[name]}`")
    lines.append("")
    return "\n".join(lines)


def _shared_cache_state(config: dict[str, Any]) -> dict[str, Any]:
    path = Path(config.get("shared_gocache") or "")
    try:
        info = os.stat(path)
        return {
            "exists": True,
            "dev": info.st_dev,
            "inode": info.st_ino,
            "mtime_ns": info.st_mtime_ns,
            "private_cache_is_distinct": bool(
                config.get("shared_gocache") and config.get("shared_gocache") != ""
            ),
        }
    except OSError:
        return {"exists": False, "private_cache_is_distinct": None}


def _evidence_hashes(directory: Path) -> dict[str, str]:
    hashes: dict[str, str] = {}
    if not directory.is_dir():
        return hashes
    for path in sorted(directory.rglob("*")):
        if not path.is_file() or path.is_symlink():
            continue
        try:
            relative = path.relative_to(directory).as_posix()
            if relative in ("report.json", "failed-report.md"):
                continue
            hashes[relative] = sha256_file(path)
        except OSError:
            continue
    return hashes


def _inspect_output_target(path: Path, overwrite: bool) -> dict[str, Any]:
    path = Path(os.path.abspath(path))
    if path.is_symlink():
        raise DiagnosticsError("output path must not be a symlink")
    parent = path.parent
    if not parent.exists() or not parent.is_dir() or parent.resolve() != parent:
        raise DiagnosticsError("output parent must be an existing real directory")
    if not os.path.lexists(path):
        return {"exists": False, "path": str(path)}
    info = os.lstat(path)
    if stat.S_ISLNK(info.st_mode) or not stat.S_ISREG(info.st_mode):
        raise DiagnosticsError("output path must be a regular file")
    if info.st_uid != os.geteuid():
        raise DiagnosticsError("output path is not owned by the current user")
    if info.st_nlink > 1:
        raise DiagnosticsError("output path is a hardlink alias")
    if not overwrite:
        raise DiagnosticsError("output path already exists; pass --overwrite-output to replace it")
    return {
        "exists": True,
        "path": str(path),
        "sha256": sha256_file(path),
        "size": info.st_size,
        "mtime_ns": info.st_mtime_ns,
        "dev": info.st_dev,
        "ino": info.st_ino,
        "nlink": info.st_nlink,
    }


def _output_target_unchanged(path: Path, initial: dict[str, Any]) -> bool:
    try:
        info = os.lstat(path)
    except OSError:
        return not initial.get("exists")
    if stat.S_ISLNK(info.st_mode) or not stat.S_ISREG(info.st_mode):
        return False
    if not initial.get("exists"):
        return False
    return (
        info.st_dev == initial.get("dev")
        and info.st_ino == initial.get("ino")
        and info.st_nlink == initial.get("nlink")
        and info.st_size == initial.get("size")
        and info.st_mtime_ns == initial.get("mtime_ns")
        and sha256_file(path) == initial.get("sha256")
    )


def _publish_output(
    path: Path,
    text: str,
    initial: dict[str, Any],
    *,
    overwrite: bool,
    owned_default: bool,
) -> dict[str, Any]:
    path = Path(os.path.abspath(path))
    if path.is_symlink():
        raise DiagnosticsError("output path became a symlink")
    parent = path.parent
    if not parent.exists() or not parent.is_dir() or parent.resolve() != parent:
        raise DiagnosticsError("output parent is no longer a real directory")
    if not owned_default:
        if initial.get("exists"):
            if not overwrite:
                raise DiagnosticsError("existing output was not authorized for overwrite")
            if not _output_target_unchanged(path, initial):
                raise DiagnosticsError("output target changed during the run; existing file preserved")
            temp = parent / f".{path.name}.{secrets.token_hex(6)}.tmp"
            fd = os.open(temp, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
            try:
                os.write(fd, text.encode("utf-8"))
                os.fsync(fd)
            finally:
                os.close(fd)
            try:
                if not _output_target_unchanged(path, initial):
                    raise DiagnosticsError("output target changed before replacement; existing file preserved")
                os.replace(temp, path)
            finally:
                if temp.exists():
                    try:
                        temp.unlink()
                    except OSError:
                        pass
            return {"written": True, "replaced_existing": True, "sha256": sha256_text(text)}
        if os.path.lexists(path):
            raise DiagnosticsError("output path appeared during the run; existing file preserved")
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        try:
            os.write(fd, text.encode("utf-8"))
            os.fsync(fd)
        finally:
            os.close(fd)
        return {"written": True, "replaced_existing": False, "sha256": sha256_text(text)}
    if os.path.lexists(path):
        raise DiagnosticsError("owned output path already exists")
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    try:
        os.write(fd, text.encode("utf-8"))
        os.fsync(fd)
    finally:
        os.close(fd)
    return {"written": True, "replaced_existing": False, "sha256": sha256_text(text)}


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="go-build-diagnostics.py",
        description=(
            "Run the opt-in, serial, private Go build diagnostics matrix and write a sanitized baseline. "
            "The driver requires a disk budget, checks quiet-host admission and shared Go locks, "
            "snapshots one revision, keeps raw captures private and removes only owned scratch."
        ),
    )
    parser.add_argument("--revision", default="HEAD", help="trusted Git revision to snapshot")
    parser.add_argument("--samples", type=int, default=1, help="serial samples per matched package condition")
    parser.add_argument(
        "--disk-budget-gib",
        type=float,
        required=True,
        help="maximum private scratch usage budget in GiB (required)",
    )
    parser.add_argument(
        "--min-free-gib",
        type=float,
        default=1.0,
        help="minimum free disk headroom in GiB, enforced at admission and during subprocesses",
    )
    parser.add_argument(
        "--repo-root",
        type=Path,
        default=None,
        help="repository checkout root (defaults to the current Git worktree)",
    )
    parser.add_argument(
        "--private-root",
        type=Path,
        default=None,
        help="owner-only private directory for raw evidence (defaults to XDG cache)",
    )
    parser.add_argument(
        "--output",
        type=Path,
        default=None,
        help="sanitized baseline markdown path (defaults to an owned file inside the private run directory)",
    )
    parser.add_argument(
        "--overwrite-output",
        action="store_true",
        help="allow explicitly replacing an existing regular --output file if it is unchanged during the run",
    )
    parser.add_argument("--json-output", type=Path, default=None, help="optional sanitized JSON report path")
    parser.add_argument(
        "--package",
        action="append",
        choices=[spec["id"] for spec in PACKAGE_SPECS],
        help="limit package matrix to selected package IDs (repeatable)",
    )
    parser.add_argument("--no-fixtures", action="store_true", help="skip fixture build trials")
    parser.add_argument("--no-dev", action="store_true", help="skip development timestamp trials")
    parser.add_argument("--no-inventory", action="store_true", help="skip reverse consumer inventory")
    parser.add_argument("--no-ci", action="store_true", help="skip CI evidence collection")
    parser.add_argument("--ci-job", type=int, action="append", default=[], help="GitHub Actions job ID to analyze (repeatable)")
    parser.add_argument("--ci-main-job", type=int, action="append", default=[], help="compatible main writer job ID to inspect (repeatable)")
    parser.add_argument("--ci-evidence", type=Path, default=None, help="saved sanitized CI evidence JSON")
    parser.add_argument("--repo", default="kdlbs/kandev", help="GitHub repository for read-only CI evidence")
    parser.add_argument("--sentinel", type=Path, action="append", default=[], help="file whose hash must remain unchanged (repeatable)")
    return parser


def main(argv: Sequence[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    if args.samples < 1:
        parser.error("--samples must be at least 1")
    if not math.isfinite(args.disk_budget_gib) or args.disk_budget_gib <= 0:
        parser.error("--disk-budget-gib must be a positive number")
    if not math.isfinite(args.min_free_gib) or args.min_free_gib < 0:
        parser.error("--min-free-gib must be nonnegative")
    budget_bytes = int(args.disk_budget_gib * 1024 * 1024 * 1024)
    min_free_bytes = int(args.min_free_gib * 1024 * 1024 * 1024)
    try:
        repo_root = resolve_repo_root((args.repo_root or Path.cwd()).resolve())
    except DiagnosticsError as error:
        print(f"go-build-diagnostics: {error}", file=sys.stderr)
        return 2
    explicit_output = args.output is not None
    output_path: Path | None = None
    output_initial_state: dict[str, Any] = {}
    if explicit_output:
        candidate_output = args.output
        if candidate_output is None:
            candidate_output = Path("")
        if not candidate_output.is_absolute():
            candidate_output = repo_root / candidate_output
        output_path = Path(os.path.abspath(candidate_output))
        try:
            output_initial_state = _inspect_output_target(output_path, args.overwrite_output)
        except DiagnosticsError as error:
            print(f"go-build-diagnostics: {error}", file=sys.stderr)
            return 2
    private_root = args.private_root
    if private_root is None:
        env_root = os.environ.get("KANDEV_GO_DIAG_PRIVATE_ROOT")
        if env_root:
            private_root = Path(env_root)
        else:
            base = os.environ.get("XDG_CACHE_HOME") or os.path.join(
                os.path.expanduser("~"), ".cache"
            )
            private_root = Path(base) / "kandev" / "go-build-diagnostics"
    admission = admission_check(
        repo_root,
        args.revision,
        budget_bytes,
        min_free_bytes,
    )
    if not admission["admitted"]:
        print(
            json.dumps(
                {
                    "admitted": False,
                    "reasons": admission["reasons"],
                    "checks": {
                        "go_locks": admission["checks"].get("go_locks"),
                        "loadavg": admission["checks"].get("loadavg"),
                        "peer_activity": {
                            "available": (admission["checks"].get("peer_activity") or {}).get("available"),
                            "count": (admission["checks"].get("peer_activity") or {}).get("count"),
                        },
                        "free_bytes": admission["checks"].get("free_bytes"),
                    },
                },
                indent=2,
            ),
            file=sys.stderr,
        )
        return 3
    try:
        commit, tree_sha = resolve_revision(repo_root, args.revision)
    except DiagnosticsError as error:
        print(f"go-build-diagnostics: {error}", file=sys.stderr)
        return 2
    try:
        run_id, run_dir, scratch_root, marker_digest = create_private_run(
            private_root, args.revision, commit, tree_sha
        )
    except DiagnosticsError as error:
        print(f"go-build-diagnostics: {error}", file=sys.stderr)
        return 2
    evidence_dir = run_dir / "evidence"
    if output_path is None:
        output_path = evidence_dir / "baseline.md"
        output_initial_state = {"exists": False, "path": str(output_path)}
    observer_dir = scratch_root / "observer"
    snapshot_root = scratch_root / "snapshot"
    started_at = utc_now()
    cleanup_result: dict[str, Any] = {
        "removed": False,
        "retained_for_manual_inspection": True,
        "reason": "not attempted",
    }
    state: RunState | None = None
    abort: TrialAborted | None = None
    signal.signal(signal.SIGINT, _signal_handler)
    signal.signal(signal.SIGTERM, _signal_handler)
    CANCEL_REQUESTED["signal"] = None
    try:
        snapshot_meta = create_snapshot(repo_root, commit, tree_sha, snapshot_root)
        config = resolve_go_config(repo_root)
        observer_path = build_observer(observer_dir, evidence_dir)
        state = RunState(
            run_id=run_id,
            repo_root=repo_root,
            run_dir=run_dir,
            evidence_dir=evidence_dir,
            scratch_root=scratch_root,
            marker_digest=marker_digest,
            snapshot_root=snapshot_root,
            snapshot_meta=snapshot_meta,
            config=config,
            budget_bytes=budget_bytes,
            min_free_bytes=min_free_bytes,
            observer_path=observer_path,
            commit=commit,
            tree_sha=tree_sha,
            started_at=started_at,
            static_scratch_bytes=(
                scratch_usage_bytes(snapshot_root)[0]
                + scratch_usage_bytes(observer_dir)[0]
            ),
        )
        selected_specs = [
            spec for spec in PACKAGE_SPECS if not args.package or spec["id"] in args.package
        ]
        env_start = environment_snapshot(config, repo_root)
        original_before = original_state(repo_root)
        sentinels = [path.resolve() for path in args.sentinel]
        if not sentinels and config.get("shared_gocache"):
            default_sentinel = Path(config["shared_gocache"]) / "README"
            if default_sentinel.is_file():
                sentinels = [default_sentinel.resolve()]
        sentinel_before = sentinel_state(sentinels)
        shared_cache_before = _shared_cache_state(config)
        metadata = {
            "identity": {
                "run_id": run_id,
                "commit": commit,
                "tree_sha": tree_sha,
                "driver_sha256": snapshot_meta["driver_sha256"],
                "snapshot_manifest_sha256": snapshot_meta["manifest_sha256"],
                "snapshot_file_count": snapshot_meta["file_count"],
                "snapshot_symlinks": snapshot_meta["symlinks"],
                "local_replacements": snapshot_meta["local_replacements"],
                "required_inputs": snapshot_meta["required_inputs"],
            },
            "started_at": started_at,
            "environment": env_start,
            "original_before": original_before,
            "sentinels_before": sentinel_before,
            "shared_cache_before": shared_cache_before,
            "output_target": output_initial_state,
            "admission": admission,
            "options": {
                "samples": args.samples,
                "disk_budget_gib": args.disk_budget_gib,
                "min_free_gib": args.min_free_gib,
                "packages": [spec["id"] for spec in selected_specs],
                "fixtures": not args.no_fixtures,
                "development": not args.no_dev,
                "inventory": not args.no_inventory,
                "ci": not args.no_ci,
            },
        }
        write_json_atomic_private(evidence_dir / "metadata.json", metadata)
        check_resource_limits(state, "snapshot and observer setup")
        if CANCEL_REQUESTED["signal"] is not None:
            raise TrialAborted("cancelled", "signal received before trials")
        dev_trial: dict[str, Any] | None = None
        fixture_trials: list[dict[str, Any]] = []
        consumer_inventory: dict[str, Any] = {}
        stop_remaining = False
        for sample_index in range(1, args.samples + 1):
            for spec in selected_specs:
                if CANCEL_REQUESTED["signal"] is not None:
                    raise TrialAborted("cancelled", "signal received between trials")
                check_quiet_boundary(state, f"before package {spec['id']} sample {sample_index}")
                trial = run_package_trial(state, spec, sample_index)
                if trial.get("status") != "pass":
                    stop_remaining = True
                    break
            if stop_remaining:
                break
            if CANCEL_REQUESTED["signal"] is not None:
                raise TrialAborted("cancelled", "signal received between trials")
            control_spec = selected_specs[0]
            check_quiet_boundary(state, f"before control {control_spec['id']} sample {sample_index}")
            control_trial = run_package_trial(
                state,
                control_spec,
                sample_index,
                instrumented=False,
                conditions=("cold", "warm", "unchanged"),
            )
            if control_trial.get("status") != "pass":
                stop_remaining = True
                break
        if not stop_remaining and not args.no_fixtures:
            if CANCEL_REQUESTED["signal"] is not None:
                raise TrialAborted("cancelled", "signal received before fixture trials")
            check_quiet_boundary(state, "before fixture trials")
            fixture_trials = run_fixture_trials(state)
            if any(item.get("status") != "pass" for item in fixture_trials):
                stop_remaining = True
        if not stop_remaining and not args.no_dev:
            if CANCEL_REQUESTED["signal"] is not None:
                raise TrialAborted("cancelled", "signal received before development trials")
            check_quiet_boundary(state, "before development trials")
            dev_trial = run_dev_timestamp_trial(state)
            if dev_trial.get("status") != "pass":
                stop_remaining = True
        if not stop_remaining and not args.no_inventory:
            if CANCEL_REQUESTED["signal"] is not None:
                raise TrialAborted("cancelled", "signal received before inventory")
            check_quiet_boundary(state, "before consumer inventory")
            consumer_inventory = collect_consumer_inventory(state, selected_specs)
        ci_evidence: dict[str, Any]
        if args.no_ci:
            ci_evidence = {"attempts": [], "gaps": ["CI evidence skipped by --no-ci"]}
        elif stop_remaining and args.ci_job:
            ci_evidence = {"attempts": [], "gaps": ["CI evidence collection skipped after trial failure"]}
        elif args.ci_evidence is not None:
            try:
                ci_evidence = json.loads(args.ci_evidence.read_text(encoding="utf-8"))
                if not isinstance(ci_evidence, dict):
                    raise ValueError("CI evidence must be an object")
            except (OSError, ValueError, json.JSONDecodeError) as error:
                ci_evidence = {"attempts": [], "gaps": [f"CI evidence file unreadable: {type(error).__name__}"]}
        elif args.ci_job:
            try:
                ci_evidence = fetch_ci_evidence(
                    args.ci_job,
                    repo_root=repo_root,
                    private_dir=run_dir,
                    repo=args.repo,
                    main_job_ids=args.ci_main_job,
                )
            except Exception as error:
                ci_evidence = {
                    "attempts": [],
                    "gaps": [f"CI evidence collection failed: {type(error).__name__}"],
                }
        else:
            default_ci = repo_root / "docs" / "plans" / "go-build-diagnostics" / "ci-evidence.json"
            if default_ci.is_file():
                try:
                    loaded = json.loads(default_ci.read_text(encoding="utf-8"))
                    ci_evidence = loaded if isinstance(loaded, dict) else {
                        "attempts": [],
                        "gaps": ["saved CI evidence file is not an object"],
                    }
                except (OSError, json.JSONDecodeError):
                    ci_evidence = {"attempts": [], "gaps": ["saved CI evidence file is unreadable"]}
            else:
                ci_evidence = {
                    "attempts": [],
                    "gaps": ["no --ci-job supplied and no saved sanitized CI evidence file is present"],
                }
        env_finish = environment_snapshot(config, repo_root)
        env_finish["loadavg_finish"] = read_loadavg()
        env_finish["concurrent_build_count_finish"] = scan_peer_activity().get("count")
        original_after = original_state(repo_root)
        sentinel_after = sentinel_state(sentinels)
        shared_cache_after = _shared_cache_state(config)
        original_unchanged = (
            original_before["head"] == original_after["head"]
            and original_before["status_sha256"] == original_after["status_sha256"]
            and original_before["worktree_manifest_sha256"] == original_after["worktree_manifest_sha256"]
            and original_before["core_worktree"] == original_after["core_worktree"]
        )
        root_unchanged = (
            original_before["toplevel"] == original_after["toplevel"]
            if original_before.get("toplevel") and original_after.get("toplevel")
            else None
        )
        root_matches_requested = (
            original_before.get("toplevel") == str(repo_root)
            and original_after.get("toplevel") == str(repo_root)
            if original_before.get("toplevel") is not None
            and original_after.get("toplevel") is not None
            else None
        )
        if not sentinel_before:
            sentinels_unchanged = None
        else:
            sentinels_unchanged = sentinel_before == sentinel_after
        shared_cache_root_unchanged = (
            (
                shared_cache_before.get("exists") == shared_cache_after.get("exists")
                and shared_cache_before.get("dev") == shared_cache_after.get("dev")
                and shared_cache_before.get("inode") == shared_cache_after.get("inode")
                and shared_cache_before.get("mtime_ns") == shared_cache_after.get("mtime_ns")
            )
            if shared_cache_before.get("exists") or shared_cache_after.get("exists")
            else None
        )
        shared_cache_unchanged = sentinels_unchanged
        if state.uncertain_children:
            cleanup_result = {
                "removed": False,
                "retained_for_manual_inspection": True,
                "reason": "owned process group exit could not be confirmed",
            }
        else:
            cleanup_result = cleanup_owned_scratch(scratch_root, marker_digest)
        package_summary = summarize_package_trials(state.trials, selected_specs)
        fixture_summary = summarize_fixture_trials(state.trials)
        dev_summary = summarize_dev_trial(dev_trial)
        report: dict[str, Any] = {
            "schema_version": 1,
            "generated_at": utc_now(),
            "identity": metadata["identity"],
            "started_at": started_at,
            "finished_at": utc_now(),
            "samples": args.samples,
            "disk_budget_gib": args.disk_budget_gib,
            "min_free_gib": args.min_free_gib,
            "environment": env_start,
            "environment_finish": env_finish,
            "admission": admission,
            "package_summary": package_summary,
            "overhead_control": build_overhead_control(state.trials),
            "fixture_summary": fixture_summary,
            "dev_summary": dev_summary,
            "consumer_inventory": consumer_inventory,
            "ci_evidence": ci_evidence,
            "integrity": {
                "original_before": {
                    "head": original_before["head"],
                    "status_sha256": original_before["status_sha256"],
                    "status_entries": original_before["status_entries"],
                    "worktree_manifest_sha256": original_before["worktree_manifest_sha256"],
                    "worktree_file_count": original_before["worktree_file_count"],
                    "core_worktree": original_before["core_worktree"],
                    "toplevel": original_before.get("toplevel"),
                },
                "original_after": {
                    "head": original_after["head"],
                    "status_sha256": original_after["status_sha256"],
                    "status_entries": original_after["status_entries"],
                    "worktree_manifest_sha256": original_after["worktree_manifest_sha256"],
                    "worktree_file_count": original_after["worktree_file_count"],
                    "core_worktree": original_after["core_worktree"],
                    "toplevel": original_after.get("toplevel"),
                },
                "original_unchanged": original_unchanged,
                "root_unchanged": root_unchanged,
                "root_matches_requested": root_matches_requested,
                "sentinels_before": sentinel_before,
                "sentinels_after": sentinel_after,
                "sentinels_configured": len(sentinel_before),
                "sentinels_unchanged": sentinels_unchanged,
                "shared_cache_before": shared_cache_before,
                "shared_cache_after": shared_cache_after,
                "shared_cache_root_unchanged": shared_cache_root_unchanged,
                "shared_cache_unchanged": shared_cache_unchanged,
                "shared_cache_private_isolated": (
                    bool(config.get("shared_gocache"))
                    and not str(scratch_root).startswith(str(config.get("shared_gocache")))
                ),
            },
            "cleanup": cleanup_result,
            "partial_runs_preserved": sorted(
                path.name
                for path in evidence_dir.glob("partial-*.json")
            ),
            "output_target": output_initial_state,
        }
        report["ranking"] = build_ranking(report)
        replacements = [
            (str(state.run_dir), "<private-run>"),
            (str(state.scratch_root), "<private-scratch>"),
            (str(state.snapshot_root), "<private-snapshot>"),
            (str(repo_root), "<repo>"),
            (str(output_path), "<output-target>"),
            (config.get("module_cache") or "", "<module-cache>"),
            (config.get("shared_gocache") or "", "<shared-gocache>"),
        ]
        report = sanitize_structure(report, replacements)
        mandatory_failures: list[str] = []
        if package_summary.get("failed_trials") or package_summary.get("missing_conditions"):
            mandatory_failures.append("package matrix has failed or missing conditions")
        if not args.no_fixtures and (fixture_summary.get("failed_trials") or fixture_summary.get("missing")):
            mandatory_failures.append("fixture trials have failed or missing conditions")
        if not args.no_dev and dev_summary.get("status") != "pass":
            mandatory_failures.append("development timestamp trial did not pass")
        if not original_unchanged:
            mandatory_failures.append("original checkout changed during the run")
        if root_unchanged is False:
            mandatory_failures.append("repository root changed during the run")
        if root_matches_requested is False:
            mandatory_failures.append("repository root does not match the requested root")
        if sentinels_unchanged is False:
            mandatory_failures.append("a sentinel changed during the run")
        if shared_cache_root_unchanged is False:
            mandatory_failures.append("shared cache root changed during the run")
        if report["integrity"].get("shared_cache_private_isolated") is False:
            mandatory_failures.append("private cache isolation could not be established")
        if state.uncertain_children:
            mandatory_failures.append("owned process group exit could not be confirmed; scratch retained")
        if not cleanup_result.get("removed") or cleanup_result.get("retained_for_manual_inspection"):
            mandatory_failures.append("owned scratch was retained for manual inspection")
        status = "pass" if not mandatory_failures else "failed"
        report["status"] = status
        report["mandatory_failures"] = mandatory_failures
        markdown = render_baseline_markdown(report)
        publication_result: dict[str, Any] = {"written": False, "reason": None}
        if status == "pass":
            pre_publish_state = original_state(repo_root)
            if (
                pre_publish_state["head"] != original_after["head"]
                or pre_publish_state["status_sha256"] != original_after["status_sha256"]
                or pre_publish_state["worktree_manifest_sha256"] != original_after["worktree_manifest_sha256"]
                or pre_publish_state["core_worktree"] != original_after["core_worktree"]
            ):
                mandatory_failures.append("original checkout changed before output publication")
                status = "failed"
                publication_result = {
                    "written": False,
                    "reason": "original checkout changed before output publication",
                }
            else:
                try:
                    publication_result = _publish_output(
                        output_path,
                        markdown,
                        output_initial_state,
                        overwrite=args.overwrite_output,
                        owned_default=not explicit_output,
                    )
                    publication_result["path"] = str(output_path)
                except (DiagnosticsError, OSError) as error:
                    publication_result = {
                        "written": False,
                        "reason": str(error),
                        "path": str(output_path),
                    }
                    mandatory_failures.append(f"output publication failed: {error}")
                    status = "failed"
        report["status"] = status
        report["mandatory_failures"] = mandatory_failures
        report["output_publication"] = sanitize_structure(publication_result, replacements)
        if status == "pass":
            report["baseline_path"] = sanitize_structure(str(output_path), replacements)
        else:
            (evidence_dir / "failed-report.md").write_text(markdown, encoding="utf-8")
        report["private_evidence_sha256"] = _evidence_hashes(evidence_dir)
        write_json_atomic_private(evidence_dir / "report.json", report)
        if args.json_output is not None:
            json_path = args.json_output
            if not json_path.is_absolute():
                json_path = repo_root / json_path
            write_json(json_path, report)
        print(
            json.dumps(
                {
                    "status": status,
                    "run_id": run_id,
                    "baseline": str(output_path) if status == "pass" else None,
                    "private_run": str(run_dir),
                    "mandatory_failures": mandatory_failures,
                },
                sort_keys=True,
            )
        )
        return 0 if status == "pass" else 1
    except TrialAborted as error:
        abort = error
        if state is not None and state.uncertain_children:
            cleanup_result = {
                "removed": False,
                "retained_for_manual_inspection": True,
                "reason": "owned process group exit could not be confirmed after abort",
            }
        else:
            try:
                cleanup_result = cleanup_owned_scratch(scratch_root, marker_digest)
            except Exception as cleanup_error:
                cleanup_result = {
                    "removed": False,
                    "retained_for_manual_inspection": True,
                    "reason": f"cleanup after abort failed: {type(cleanup_error).__name__}",
                }
        partial_payload = {
            "run_id": run_id,
            "status": "aborted",
            "stop_reason": error.reason,
            "detail": error.detail,
            "finished_at": utc_now(),
            "cleanup": cleanup_result,
        }
        try:
            write_json_atomic_private(evidence_dir / "partial-run.json", partial_payload)
        except OSError:
            pass
        print(
            json.dumps(
                {
                    "status": "aborted",
                    "run_id": run_id,
                    "stop_reason": error.reason,
                    "private_run": str(run_dir),
                    "cleanup": cleanup_result,
                },
                sort_keys=True,
            )
        )
        if error.reason == "cancelled":
            signum = CANCEL_REQUESTED.get("signal") or signal.SIGINT
            return 128 + int(signum)
        if error.reason == "timeout":
            return 124
        return 4
    except KeyboardInterrupt:
        error = TrialAborted("cancelled", "keyboard interrupt")
        if state is not None and state.uncertain_children:
            cleanup_result = {
                "removed": False,
                "retained_for_manual_inspection": True,
                "reason": "owned process group exit could not be confirmed after interrupt",
            }
        else:
            try:
                cleanup_result = cleanup_owned_scratch(scratch_root, marker_digest)
            except Exception as cleanup_error:
                cleanup_result = {
                    "removed": False,
                    "retained_for_manual_inspection": True,
                    "reason": f"cleanup after interrupt failed: {type(cleanup_error).__name__}",
                }
        try:
            write_json_atomic_private(
                evidence_dir / "partial-run.json",
                {
                    "run_id": run_id,
                    "status": "aborted",
                    "stop_reason": error.reason,
                    "detail": error.detail,
                    "finished_at": utc_now(),
                    "cleanup": cleanup_result,
                },
            )
        except OSError:
            pass
        print(
            json.dumps(
                {
                    "status": "aborted",
                    "run_id": run_id,
                    "stop_reason": error.reason,
                    "private_run": str(run_dir),
                    "cleanup": cleanup_result,
                },
                sort_keys=True,
            )
        )
        return 130
    except Exception as error:
        if state is not None and state.uncertain_children:
            cleanup_result = {
                "removed": False,
                "retained_for_manual_inspection": True,
                "reason": "owned process group exit could not be confirmed after error",
            }
        else:
            try:
                cleanup_result = cleanup_owned_scratch(scratch_root, marker_digest)
            except Exception:
                pass
        try:
            write_json_atomic_private(
                evidence_dir / "error.json",
                {
                    "run_id": run_id,
                    "status": "error",
                    "error_type": type(error).__name__,
                    "error": str(error),
                    "finished_at": utc_now(),
                    "cleanup": cleanup_result,
                },
            )
        except OSError:
            pass
        print(
            f"go-build-diagnostics: {type(error).__name__}: {error}",
            file=sys.stderr,
        )
        print(
            json.dumps(
                {
                    "status": "error",
                    "run_id": run_id,
                    "private_run": str(run_dir),
                    "cleanup": cleanup_result,
                },
                sort_keys=True,
            )
        )
        return 2


if __name__ == "__main__":
    sys.exit(main())
