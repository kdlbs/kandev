#!/usr/bin/env python3
"""Regression tests for scripts/go-build-diagnostics.py.

The isolation test uses a disposable Git checkout, fake Go child processes,
synthetic host probes and sentinels. The interval and matrix tests replay
controlled observations without invoking the Go toolchain.
"""

from __future__ import annotations

import importlib.util
import json
import os
import pathlib
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "go-build-diagnostics.py"
sys.path.insert(0, str(ROOT / "scripts"))

from git_fixture import git_fixture_env  # noqa: E402


def load_diagnostics_module():
    spec = importlib.util.spec_from_file_location("go_build_diagnostics", SCRIPT)
    if spec is None or spec.loader is None:
        raise RuntimeError("unable to load go-build-diagnostics.py")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def write_file(path: Path, text: str) -> Path:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    return path


def wait_for_file(path: Path, timeout: float = 8.0) -> None:
    deadline = time.monotonic() + timeout
    while not path.exists():
        if time.monotonic() > deadline:
            raise AssertionError(f"timed out waiting for {path.name}")
        time.sleep(0.02)


def process_alive(pid: int) -> bool:
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    try:
        status = Path(f"/proc/{pid}/stat").read_text(encoding="utf-8")
        after = status.rsplit(")", 1)[1].split()
        return after[0] != "Z"
    except (OSError, IndexError):
        return True


FAKE_GO = r'''#!/usr/bin/env python3
import json
import os
import pathlib
import signal
import subprocess
import sys
import time

args = sys.argv[1:]
log_path = os.environ.get("FAKE_GO_LOG")
if log_path:
    with open(log_path, "a", encoding="utf-8") as log:
        log.write(" ".join(args) + "\n")
shared = os.environ.get("FAKE_SHARED_GOCACHE")
if args[:1] == ["env"]:
    keys = args[2:] if len(args) > 1 and args[1] == "-json" else args[1:]
    values = {
        "GOVERSION": "go1.26.0",
        "GOOS": "linux",
        "GOARCH": "amd64",
        "CGO_ENABLED": "1",
        "GOFLAGS": "",
        "GOMODCACHE": os.environ.get("FAKE_GOMODCACHE", ""),
        "GOCACHE": os.environ.get("FAKE_SHARED_GOCACHE", os.environ.get("GOCACHE", "")),
        "GOMAXPROCS": "2",
        "CC": "cc",
    }
    print(json.dumps({key: values.get(key, "") for key in keys}))
    raise SystemExit(0)
if args[:1] == ["version"]:
    print("go version go1.26.0 linux/amd64")
    raise SystemExit(0)
if args[:1] == ["list"]:
    import os
    import pathlib
    cwd = pathlib.Path(os.getcwd())
    records = [
        {
            "ImportPath": "github.com/kandev/kandev/internal/orchestrator",
            "Dir": str(cwd / "internal" / "orchestrator"),
            "GoFiles": ["service.go"],
            "TestGoFiles": ["replay_fixture_evidence_test.go"],
            "Imports": [],
            "TestImports": [],
            "XTestImports": [],
        },
        {
            "ImportPath": "github.com/kandev/kandev/internal/consumer",
            "Dir": str(cwd / "internal" / "consumer"),
            "GoFiles": ["consumer.go"],
            "Imports": ["github.com/kandev/kandev/internal/orchestrator"],
            "TestImports": [],
            "XTestImports": [],
        },
    ]
    for record in records:
        print(json.dumps(record))
    raise SystemExit(0)
if args[:1] == ["test"] and "-c" in args:
    if shared and os.environ.get("GOCACHE") == shared:
        violation = os.environ.get("FAKE_GO_VIOLATION")
        if violation:
            pathlib.Path(violation).write_text("shared cache used\n", encoding="utf-8")
        raise SystemExit(9)
    output = None
    package = ""
    for index, arg in enumerate(args):
        if arg == "-o" and index + 1 < len(args):
            output = args[index + 1]
        if not arg.startswith("-") and arg.startswith("./"):
            package = arg
    mode = os.environ.get("FAKE_GO_MODE", "write")
    if mode == "fail":
        raise SystemExit(7)
    if mode in ("exhaust", "sleep"):
        pid_file = os.environ.get("FAKE_GO_PID_FILE")
        if pid_file:
            pathlib.Path(pid_file).write_text(str(os.getpid()), encoding="utf-8")
        if mode == "exhaust":
            gotmp = pathlib.Path(os.environ.get("GOTMPDIR", "."))
            gotmp.mkdir(parents=True, exist_ok=True)
            size = int(os.environ.get("FAKE_GO_BIG_BYTES", "2097152"))
            with (gotmp / "exhaust.bin").open("wb") as stream:
                stream.write(b"x" * size)
            child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)"])
            child_file = os.environ.get("FAKE_GO_CHILD_PID_FILE")
            if child_file:
                pathlib.Path(child_file).write_text(str(child.pid), encoding="utf-8")
        time.sleep(30)
        raise SystemExit(0)
    if not output:
        raise SystemExit(8)
    state_log = os.environ.get("FAKE_OUTPUT_STATE_LOG")
    if state_log:
        with open(state_log, "a", encoding="utf-8") as stream:
            stream.write("1\n" if pathlib.Path(output).exists() else "0\n")
    edit_during_run = os.environ.get("FAKE_EDIT_DURING_RUN")
    if edit_during_run:
        pathlib.Path(edit_during_run).write_text("changed during run\n", encoding="utf-8")
    peer_after = os.environ.get("FAKE_PEER_AFTER_FIRST")
    if peer_after:
        peer = pathlib.Path(peer_after) / "9999999"
        peer.mkdir(parents=True, exist_ok=True)
        (peer / "cmdline").write_bytes(b"go build ./...")
        (peer / "comm").write_text("go\n", encoding="utf-8")
    load_after = os.environ.get("FAKE_LOAD_AFTER_FIRST")
    if load_after:
        pathlib.Path(load_after).write_text("99.0 99.0 99.0 1/1 1\n", encoding="utf-8")
    lock_after = os.environ.get("FAKE_LOCK_AFTER_FIRST")
    if lock_after:
        pathlib.Path(lock_after).write_text(os.environ.get("FAKE_LOCK_CONTENT", ""), encoding="utf-8")
    test_name = {
        "orchestrator": "TestReplayFixtureEvidenceLayer",
        "lifecycle": "TestProcessActivityKind",
        "sqlite": "TestUnconfirmedPostSplitsSurroundingText",
        "task/service": "TestValidateAttachmentSizeAcceptsExact100MiB",
    }
    selected = "TestReplayFixtureEvidenceLayer"
    for needle, name in test_name.items():
        if needle in package:
            selected = name
            break
    body = (
        "#!/bin/sh\n"
        f"printf '%s\\n' '--- PASS: {selected} (0.00s)' 'PASS'\n"
    )
    pathlib.Path(output).write_text(body, encoding="utf-8")
    os.chmod(output, 0o755)
    raise SystemExit(0)
raise SystemExit(0)
'''


FAKE_MAKE = r'''#!/usr/bin/env python3
import os
import pathlib
import sys

args = sys.argv[1:]
log_path = os.environ.get("FAKE_MAKE_LOG")
if log_path:
    with open(log_path, "a", encoding="utf-8") as log:
        log.write(" ".join(args) + "\n")
build_dir = None
build_time = "unknown"
target = None
dry_run = False
index = 0
while index < len(args):
    arg = args[index]
    if arg == "-C" and index + 1 < len(args):
        index += 2
        continue
    if arg.startswith("BUILD_DIR="):
        build_dir = arg.split("=", 1)[1]
    elif arg.startswith("BUILD_TIME="):
        build_time = arg.split("=", 1)[1]
    elif arg == "-n":
        dry_run = True
    elif not arg.startswith("-"):
        target = arg
    index += 1
out = pathlib.Path(build_dir or "bin")
out.mkdir(parents=True, exist_ok=True)
if dry_run and target == "build-dev":
    for name, package in (
        ("kandev", "./cmd/kandev"),
        ("agentctl", "./cmd/agentctl"),
        ("mock-agent", "./cmd/mock-agent"),
        ("acpdbg", "./cmd/acpdbg"),
        ("codexdbg", "./cmd/codexdbg"),
        ("winjob", "./cmd/winjob"),
    ):
        print(f"CGO_ENABLED=1 go build -trimpath -ldflags \"-X main.BuildTime={build_time}\" -o {out}/{name} {package}")
    raise SystemExit(0)
if target == "build-dev":
    events_path = os.environ.get("KANDEV_GO_DIAG_EVENTS")
    trial = os.environ.get("KANDEV_GO_DIAG_TRIAL", "")
    import json
    import time
    names = ("kandev", "agentctl", "mock-agent", "acpdbg", "codexdbg", "winjob")
    if events_path:
        first_exists = (out / "kandev").exists()
        changed_timestamp = build_time.endswith("01Z")
        lines = []
        if (not first_exists) or changed_timestamp:
            for name in names:
                start = time.monotonic_ns()
                end = start + 1_000_000
                lines.append(json.dumps({
                    "trial": trial,
                    "tool": "link",
                    "import_path": "github.com/kandev/kandev/cmd/" + name,
                    "hint": "normal",
                    "output": "a.out",
                    "goos": os.environ.get("GOOS", ""),
                    "goarch": os.environ.get("GOARCH", ""),
                    "cgo_enabled": os.environ.get("CGO_ENABLED", ""),
                    "probe": False,
                    "inner_used": False,
                    "pid": os.getpid(),
                    "start_ns": start,
                    "end_ns": end,
                    "exit_code": 0,
                }))
        else:
            lines.append(json.dumps({
                "trial": trial,
                "tool": "link",
                "import_path": "",
                "hint": "normal",
                "output": "",
                "goos": os.environ.get("GOOS", ""),
                "goarch": os.environ.get("GOARCH", ""),
                "cgo_enabled": os.environ.get("CGO_ENABLED", ""),
                "probe": True,
                "inner_used": False,
                "pid": os.getpid(),
                "start_ns": time.monotonic_ns(),
                "end_ns": time.monotonic_ns() + 1,
                "exit_code": 0,
            }))
        with open(events_path, "a", encoding="utf-8") as stream:
            stream.write("\n".join(lines) + "\n")
    for name in names:
        path = out / name
        path.write_text(f"#!/bin/sh\necho {name} {build_time}\n", encoding="utf-8")
        os.chmod(path, 0o755)
    raise SystemExit(0)
if target == "build-e2e-delivery-fixture":
    path = out / "e2e-delivery-fixture"
    path.write_text("#!/bin/sh\necho TestDeliveryRecordRecoveryFixture\n", encoding="utf-8")
    os.chmod(path, 0o755)
    raise SystemExit(0)
if target == "build-e2e-send-now-fixture":
    path = out / "e2e-send-now-fixture"
    path.write_text("#!/bin/sh\necho TestSendNowNotDeliveredFixture\n", encoding="utf-8")
    os.chmod(path, 0o755)
    raise SystemExit(0)
raise SystemExit(1)
'''


class Fixture:
    def __init__(self, root: Path):
        self.root = root
        self.root.mkdir(parents=True, exist_ok=True)
        self.repo = root / "repo"
        self.repo.mkdir()
        self.private = root / "private"
        self.output = root / "baseline.md"
        self.shared_cache = root / "shared-gocache"
        self.shared_cache.mkdir()
        self.sentinel = self.shared_cache / "sentinel"
        self.sentinel.write_text("shared cache sentinel\n", encoding="utf-8")
        self.module_cache = root / "module-cache"
        self.module_cache.mkdir()
        self.tools = root / "tools"
        self.tools.mkdir()
        self.go = self.tools / "go"
        self.go.write_text(FAKE_GO, encoding="utf-8")
        os.chmod(self.go, 0o755)
        self.make = self.tools / "make"
        self.make.write_text(FAKE_MAKE, encoding="utf-8")
        os.chmod(self.make, 0o755)
        self.locks = root / "locks"
        self.locks.mkdir()
        for name in ("admit", "build", "lint", "one", "two", "three"):
            (self.locks / f"kandev-go-{name}.lock").write_text("", encoding="utf-8")
        self.proc_locks = root / "proc-locks"
        self.proc_locks.write_text("", encoding="utf-8")
        self.loadavg = root / "loadavg"
        self.loadavg.write_text("0.01 0.01 0.01 1/1 1\n", encoding="utf-8")
        self.proc_root = root / "proc"
        self.proc_root.mkdir()
        self.git_env = git_fixture_env()
        self._create_repo()

    def write(self, relative: str, text: str) -> Path:
        return write_file(self.repo / relative, text)

    def _create_repo(self):
        required = {
            "apps/backend/go.mod": (
                "module github.com/kandev/kandev\n\n"
                "go 1.26.0\n\n"
                "replace github.com/kandev/kandev/pluginsdk => ../../pluginsdk\n"
            ),
            "apps/backend/go.sum": "",
            "apps/backend/Makefile": "build-dev:\n\t@true\n",
            "pluginsdk/go.mod": "module github.com/kandev/kandev/pluginsdk\n\ngo 1.26.0\n",
            "pluginsdk/go.sum": "",
            "apps/backend/internal/webapp/embedded/generated/keep.txt": "keep\n",
            "apps/backend/internal/externalagent/apiv1/contract.gen.go": "package apiv1\n",
            "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go": "package plugin\n",
            "apps/backend/internal/agent/runtime/lifecycle/e2e_delivery_record_fixture_test.go": (
                "package lifecycle\n\nfunc TestDeliveryRecordRecoveryFixture(t *testing.T) {}\n"
            ),
            "apps/backend/internal/orchestrator/e2e_send_now_not_delivered_fixture_test.go": (
                "package orchestrator\n\nfunc TestSendNowNotDeliveredFixture(t *testing.T) {}\n"
            ),
            "apps/backend/internal/orchestrator/goleak_test.go": "package orchestrator\n",
            "apps/backend/internal/orchestrator/service.go": (
                "package orchestrator\n\nfunc NewService() {}\n"
            ),
            "apps/backend/internal/orchestrator/replay_fixture_evidence_test.go": (
                "package orchestrator\n\n"
                "func TestReplayFixtureEvidenceLayer(t *testing.T) {}\n"
            ),
            "dirty-sentinel.txt": "committed\n",
        }
        for relative, text in required.items():
            self.write(relative, text)
        self.dirty_path = self.write("dirty-sentinel.txt", "committed\n")
        subprocess.run(["git", "init", "-q"], cwd=self.repo, env=self.git_env, check=True)
        subprocess.run(["git", "add", "."], cwd=self.repo, env=self.git_env, check=True)
        subprocess.run(
            ["git", "-c", "user.name=test", "-c", "user.email=t@example.org", "commit", "-qm", "base"],
            cwd=self.repo,
            env=self.git_env,
            check=True,
        )
        self.head = subprocess.check_output(
            ["git", "rev-parse", "HEAD"], cwd=self.repo, env=self.git_env, text=True
        ).strip()
        # Live checkout edits must never enter the snapshot.
        write_file(self.repo / "apps/backend/internal/orchestrator/service.go", "package orchestrator\n\nfunc DirtyLiveEdit() {}\n")
        self.untracked_sentinel = write_file(self.repo / "untracked-dirty-sentinel.txt", "keep dirty\n")
        self.dirty_hash = self._hash_file(self.untracked_sentinel)

    @staticmethod
    def _hash_file(path: Path) -> str:
        import hashlib

        return hashlib.sha256(path.read_bytes()).hexdigest()

    def env(self, **extra):
        env = dict(self.git_env)
        env.update(
            {
                "PATH": f"{self.tools}:{os.environ['PATH']}",
                "GOCACHE": str(self.shared_cache),
                "FAKE_SHARED_GOCACHE": str(self.shared_cache),
                "FAKE_GOMODCACHE": str(self.module_cache),
                "FAKE_GO_VIOLATION": str(self.root / "shared-cache-violation"),
                "KANDEV_GO_DIAG_LOCK_DIR": str(self.locks),
                "KANDEV_GO_DIAG_PROC_LOCKS": str(self.proc_locks),
                "KANDEV_GO_DIAG_LOADAVG": str(self.loadavg),
                "KANDEV_GO_DIAG_PROC": str(self.proc_root),
                "KANDEV_GO_DIAG_POLL_SECONDS": "0.05",
            }
        )
        env.update(extra)
        return env

    def command(self, *extra: str):
        return [
            sys.executable,
            str(SCRIPT),
            "--repo-root",
            str(self.repo),
            "--revision",
            "HEAD",
            "--samples",
            "1",
            "--disk-budget-gib",
            "0.01",
            "--min-free-gib",
            "0",
            "--private-root",
            str(self.private),
            "--output",
            str(self.output),
            "--package",
            "orchestrator",
            "--no-fixtures",
            "--no-dev",
            "--no-inventory",
            "--no-ci",
            "--sentinel",
            str(self.sentinel),
            *extra,
        ]

    def run_cli(self, *extra: str, env: dict | None = None, timeout: float = 30):
        return subprocess.run(
            self.command(*extra),
            cwd=self.repo,
            env=env or self.env(FAKE_GO_MODE="write"),
            text=True,
            capture_output=True,
            timeout=timeout,
        )


class DiagnosticsTest(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="go-build-diagnostics-test ")
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.module = load_diagnostics_module()

    def test_isolation(self):
        # Snapshot safety: escaping links and missing generated inputs are rejected.
        fixture = Fixture(self.root / "snapshot-fixture")
        escape_repo = self.root / "escape-repo"
        escape_repo.mkdir()
        write_file(escape_repo / "apps/backend/go.mod", "module example.com/escape\n\ngo 1.26.0\n")
        write_file(escape_repo / "apps/backend/go.sum", "")
        write_file(escape_repo / "apps/backend/Makefile", "all:\n")
        os.symlink("../../outside", escape_repo / "escape-link")
        escape_env = git_fixture_env()
        subprocess.run(["git", "init", "-q"], cwd=escape_repo, env=escape_env, check=True)
        subprocess.run(["git", "add", "."], cwd=escape_repo, env=escape_env, check=True)
        subprocess.run(
            ["git", "-c", "user.name=test", "-c", "user.email=t@example.org", "commit", "-qm", "escape"],
            cwd=escape_repo,
            env=escape_env,
            check=True,
        )
        escape_commit, escape_tree = self.module.resolve_revision(escape_repo, "HEAD")
        with self.assertRaises(self.module.SnapshotError):
            self.module.create_snapshot(
                escape_repo,
                escape_commit,
                escape_tree,
                self.root / "escape-snapshot",
                required_inputs=(),
            )

        # Snapshot excludes dirty checkout edits, preserves local replacements and digests.
        commit, tree = self.module.resolve_revision(fixture.repo, "HEAD")
        snapshot = self.module.create_snapshot(
            fixture.repo,
            commit,
            tree,
            self.root / "valid-snapshot",
            required_inputs=("apps/backend/go.mod", "apps/backend/Makefile", "apps/backend/internal/orchestrator/service.go"),
        )
        self.assertEqual(snapshot["commit"], fixture.head)
        self.assertEqual(len(snapshot["driver_sha256"]), 64)
        self.assertEqual(len(snapshot["manifest_sha256"]), 64)
        self.assertIn(
            {"module_file": "apps/backend/go.mod", "target": "pluginsdk"},
            snapshot["local_replacements"],
        )
        self.assertFalse((self.root / "valid-snapshot" / "untracked-dirty-sentinel.txt").exists())
        self.assertEqual(
            (self.root / "valid-snapshot" / "apps/backend/internal/orchestrator/service.go").read_text(),
            "package orchestrator\n\nfunc NewService() {}\n",
        )
        self.assertEqual(fixture.untracked_sentinel.read_text(), "keep dirty\n")
        with self.assertRaises(self.module.SnapshotError):
            self.module.create_snapshot(
                fixture.repo,
                commit,
                tree,
                self.root / "missing-input-snapshot",
                required_inputs=("apps/backend/missing-generated.go",),
            )

        # Admission refuses occupied locks, low disk and peer activity without starting children.
        log_path = self.root / "admission-go.log"
        lock = fixture.locks / "kandev-go-build.lock"
        info = lock.stat()
        key = f"{os.major(info.st_dev):x}:{os.minor(info.st_dev):x}:{info.st_ino}"
        fixture.proc_locks.write_text(
            f"1: FLOCK ADVISORY WRITE 7 {key} 0 EOF\n", encoding="utf-8"
        )
        occupied = fixture.run_cli(
            "--no-ci", env=fixture.env(FAKE_GO_MODE="write", FAKE_GO_LOG=str(log_path))
        )
        self.assertEqual(occupied.returncode, 3, occupied.stdout + occupied.stderr)
        self.assertIn("shared Go lock contention", occupied.stderr)
        self.assertFalse(log_path.exists(), "build child ran while a shared lock was occupied")

        fixture.proc_locks.write_text("", encoding="utf-8")
        low_disk = fixture.run_cli(
            "--disk-budget-gib", "999999",
            env=fixture.env(FAKE_GO_MODE="write", FAKE_GO_LOG=str(log_path)),
        )
        self.assertEqual(low_disk.returncode, 3, low_disk.stdout + low_disk.stderr)
        self.assertIn("free disk", low_disk.stderr)
        self.assertFalse(log_path.exists())

        peer = fixture.proc_root / "1234"
        peer.mkdir()
        (peer / "cmdline").write_bytes(b"go test ./internal/orchestrator\x00")
        (peer / "comm").write_text("go\n", encoding="utf-8")
        occupied_peer = fixture.run_cli(
            env=fixture.env(FAKE_GO_MODE="write", FAKE_GO_LOG=str(log_path))
        )
        self.assertEqual(occupied_peer.returncode, 3, occupied_peer.stdout + occupied_peer.stderr)
        self.assertIn("active peer build work", occupied_peer.stderr)
        self.assertFalse(log_path.exists())
        (peer / "cmdline").unlink()
        (peer / "comm").unlink()
        peer.rmdir()

        # Between-stage budget enforcement refuses before starting a build.
        between_log = self.root / "between-go.log"
        between = fixture.run_cli(
            "--disk-budget-gib", "0.000001",
            env=fixture.env(FAKE_GO_MODE="write", FAKE_GO_LOG=str(between_log)),
            timeout=20,
        )
        self.assertEqual(between.returncode, 4, between.stdout + between.stderr)
        between_calls = between_log.read_text() if between_log.exists() else ""
        self.assertNotIn("test -c", between_calls, "build child ran after snapshot exceeded the budget")
        between_runs = sorted(fixture.private.glob("run-*"))
        self.assertEqual(len(between_runs), 1)
        self.assertFalse((between_runs[0] / "scratch").exists())
        self.assertIn("disk_budget_exceeded", (between_runs[0] / "evidence" / "partial-run.json").read_text())
        # Remove the between-stage refusal run so later assertions see clean distinct runs.
        shutil.rmtree(between_runs[0])

        # Failed build: partial evidence retained, owned scratch cleaned, baseline distinct.
        failed_log = self.root / "failed-go.log"
        failed = fixture.run_cli(
            env=fixture.env(FAKE_GO_MODE="fail", FAKE_GO_LOG=str(failed_log))
        )
        self.assertEqual(failed.returncode, 1, failed.stdout + failed.stderr)
        self.assertFalse(fixture.output.exists(), "failed run must not publish a baseline")
        first_runs = sorted(fixture.private.glob("run-*"))
        self.assertEqual(len(first_runs), 1)
        first_run = first_runs[0]
        self.assertFalse((first_run / "scratch").exists(), "owned scratch remained after failure")
        partials = sorted((first_run / "evidence").glob("partial-*.json"))
        self.assertTrue(partials, "partial evidence was not retained outside scratch")
        failed_partial_bytes = partials[0].read_bytes()
        self.assertTrue(failed_log.exists())

        # Mid-build exhaustion: fake child exceeds private budget, children die, partial stays distinct.
        exhaust_pid = self.root / "exhaust.pid"
        exhaust_child = self.root / "exhaust-child.pid"
        exhausted = fixture.run_cli(
            "--disk-budget-gib", "0.0005",
            env=fixture.env(
                FAKE_GO_MODE="exhaust",
                FAKE_GO_BIG_BYTES="2097152",
                FAKE_GO_PID_FILE=str(exhaust_pid),
                FAKE_GO_CHILD_PID_FILE=str(exhaust_child),
            ),
            timeout=20,
        )
        self.assertEqual(exhausted.returncode, 4, exhausted.stdout + exhausted.stderr)
        self.assertFalse(fixture.output.exists())
        runs_after_exhaust = sorted(fixture.private.glob("run-*"))
        self.assertEqual(len(runs_after_exhaust), 2)
        exhaust_run = [item for item in runs_after_exhaust if item != first_run][0]
        self.assertFalse((exhaust_run / "scratch").exists(), "owned scratch remained after exhaustion")
        self.assertTrue((exhaust_run / "evidence" / "partial-run.json").is_file())
        self.assertIn("disk_budget_exceeded", (exhaust_run / "evidence" / "partial-run.json").read_text())
        partial_texts = "\n".join(
            path.read_text() for path in (exhaust_run / "evidence").glob("partial-*.json")
        )
        self.assertIn("disk_budget_exceeded", partial_texts)
        self.assertIn("scratch_bytes", partial_texts)
        if exhaust_pid.exists():
            self.assertFalse(process_alive(int(exhaust_pid.read_text())))
        if exhaust_child.exists():
            self.assertFalse(process_alive(int(exhaust_child.read_text())))

        # Disk headroom is enforced during a subprocess, not only between stages.
        values = iter([10**12, 10**12, 10**12, 1, 1, 1])
        headroom_partial = self.root / "headroom-partial.json"
        headroom_scratch = self.root / "headroom-scratch"
        headroom_scratch.mkdir()
        headroom_result = self.module.run_guarded(
            [sys.executable, "-c", "import time; time.sleep(5)"],
            cwd=self.root,
            env=dict(os.environ),
            stdout_path=self.root / "headroom.out",
            stderr_path=self.root / "headroom.err",
            scratch_root=headroom_scratch,
            budget_bytes=10**9,
            min_free_bytes=100,
            stage="headroom-test",
            partial_path=headroom_partial,
            poll_interval=0.05,
            free_fn=lambda _path: next(values, 1),
            scratch_for_usage=headroom_scratch,
        )
        self.assertEqual(headroom_result["status"], "stopped")
        self.assertEqual(headroom_result["stop_reason"], "disk_headroom_exceeded")
        self.assertTrue(headroom_partial.is_file())
        self.assertIn("disk_headroom_exceeded", headroom_partial.read_text())

        # Interrupt: signal cancels the owned child group and cleans scratch.
        interrupt_pid = self.root / "interrupt.pid"
        interrupt_output = self.root / "interrupt.md"
        interrupt_private = self.root / "interrupt-private"
        interrupt_cmd = [
            sys.executable,
            str(SCRIPT),
            "--repo-root",
            str(fixture.repo),
            "--revision",
            "HEAD",
            "--samples",
            "1",
            "--disk-budget-gib",
            "0.01",
            "--min-free-gib",
            "0",
            "--private-root",
            str(interrupt_private),
            "--output",
            str(interrupt_output),
            "--package",
            "orchestrator",
            "--no-fixtures",
            "--no-dev",
            "--no-inventory",
            "--no-ci",
        ]
        interrupt_env = fixture.env(FAKE_GO_MODE="sleep", FAKE_GO_PID_FILE=str(interrupt_pid))
        driver = subprocess.Popen(
            interrupt_cmd,
            cwd=fixture.repo,
            env=interrupt_env,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
        )
        try:
            wait_for_file(interrupt_pid)
            os.kill(driver.pid, signal.SIGINT)
            stdout, stderr = driver.communicate(timeout=15)
        finally:
            if driver.poll() is None:
                driver.kill()
                driver.wait(timeout=5)
        self.assertEqual(driver.returncode, 130, stdout + stderr)
        self.assertFalse(interrupt_output.exists())
        self.assertFalse(process_alive(int(interrupt_pid.read_text())))
        interrupt_runs = sorted(interrupt_private.glob("run-*"))
        self.assertEqual(len(interrupt_runs), 1)
        self.assertFalse((interrupt_runs[0] / "scratch").exists())
        self.assertTrue((interrupt_runs[0] / "evidence" / "partial-run.json").is_file())
        self.assertIn("cancelled", (interrupt_runs[0] / "evidence" / "partial-run.json").read_text())

        # Clean retry gets a fresh run/trial identity and does not reuse partial evidence.
        retry_log = self.root / "retry-go.log"
        retry = fixture.run_cli(
            env=fixture.env(FAKE_GO_MODE="write", FAKE_GO_LOG=str(retry_log))
        )
        self.assertEqual(retry.returncode, 0, retry.stdout + retry.stderr)
        self.assertTrue(fixture.output.is_file())
        self.assertEqual(partials[0].read_bytes(), failed_partial_bytes, "earlier partial evidence was overwritten")
        run_dirs = sorted(fixture.private.glob("run-*"))
        self.assertEqual(len(run_dirs), 3)
        retry_run = run_dirs[-1]
        report = json.loads((retry_run / "evidence" / "report.json").read_text())
        self.assertEqual(report["status"], "pass")
        self.assertEqual(report["package_summary"]["expected_condition_count"], 5)
        self.assertEqual(len(report["package_summary"]["missing_conditions"]), 0)
        self.assertTrue(report["integrity"]["original_unchanged"])
        self.assertTrue(report["integrity"]["sentinels_unchanged"])
        self.assertTrue(report["cleanup"]["removed"])
        self.assertFalse(report["integrity"]["shared_cache_private_isolated"] is False)
        self.assertEqual(fixture.sentinel.read_text(), "shared cache sentinel\n")
        self.assertEqual(fixture.untracked_sentinel.read_text(), "keep dirty\n")
        self.assertEqual(Fixture._hash_file(fixture.untracked_sentinel), fixture.dirty_hash)
        self.assertFalse((self.root / "shared-cache-violation").exists())
        self.assertNotIn(str(fixture.private), fixture.output.read_text())
        self.assertNotIn(str(fixture.repo), fixture.output.read_text())
        self.assertIn("single sample", fixture.output.read_text())

        # Full path smoke: fixtures and development timestamp helpers run serially.
        full_private = self.root / "full-private"
        full_output = self.root / "full-baseline.md"
        full_make_log = self.root / "full-make.log"
        full_output_log = self.root / "full-output-state.log"
        full = subprocess.run(
            [
                sys.executable,
                str(SCRIPT),
                "--repo-root",
                str(fixture.repo),
                "--revision",
                "HEAD",
                "--samples",
                "1",
                "--disk-budget-gib",
                "0.01",
                "--min-free-gib",
                "0",
                "--private-root",
                str(full_private),
                "--output",
                str(full_output),
                "--package",
                "orchestrator",
                "--no-ci",
            ],
            cwd=fixture.repo,
            env=fixture.env(
                FAKE_GO_MODE="write",
                FAKE_MAKE_LOG=str(full_make_log),
                FAKE_OUTPUT_STATE_LOG=str(full_output_log),
            ),
            text=True,
            capture_output=True,
            timeout=30,
        )
        self.assertEqual(full.returncode, 0, full.stdout + full.stderr)
        self.assertTrue(full_output.is_file())
        full_report = json.loads(
            sorted(full_private.glob("run-*"))[-1].joinpath("evidence", "report.json").read_text()
        )
        self.assertEqual(full_report["fixture_summary"]["missing"], [])
        self.assertEqual(len(full_report["fixture_summary"]["rows"]), 4)
        self.assertTrue(all(row["listed_fixture"] for row in full_report["fixture_summary"]["rows"]))
        self.assertEqual(
            {
                row["fixture_id"]: row["recipe_branch"]
                for row in full_report["fixture_summary"]["rows"]
                if row["condition"] == "cold"
            },
            {"delivery": "full-lifecycle-package", "send-now": "unix-file-list"},
        )
        self.assertEqual(full_report["dev_summary"]["status"], "pass")
        self.assertTrue(full_report["dev_summary"]["dry_run"]["projection"])
        self.assertEqual(len(full_report["dev_summary"]["binaries"]), 6)
        self.assertTrue(all(item["digest_changed"] for item in full_report["dev_summary"]["binaries"]))
        self.assertTrue(
            all(
                item["changed_timestamp_link_status"] == "executed"
                for item in full_report["dev_summary"]["binaries"]
            )
        )
        self.assertTrue(
            all(
                item["warm_same_timestamp_link_status"] == "not_executed"
                for item in full_report["dev_summary"]["binaries"]
            )
        )
        output_states = full_output_log.read_text().split()
        self.assertEqual(output_states, ["0", "0", "1", "1", "1", "1", "0", "0", "1"])
        self.assertEqual(full_report["consumer_inventory"]["status"], "complete")
        production_consumers = full_report["consumer_inventory"]["consumers"]["orchestrator"]["production"]
        self.assertIn("github.com/kandev/kandev/internal/consumer", production_consumers["consumers"])
        self.assertEqual(
            production_consumers["outside_measured_command_status"], "unknown"
        )
        self.assertEqual(
            full_report["consumer_inventory"]["consumers"]["orchestrator"]["test_only"]["status"],
            "not_established",
        )
        self.assertIn("B2 incremental development builds (P0)", full_output.read_text())
        self.assertIn("B3 narrow E2E fixture compilation (P0)", full_output.read_text())

        # Uncertain ownership is preserved for manual inspection, never partially deleted.
        uncertain_root = self.root / "uncertain-scratch"
        uncertain_root.mkdir(mode=0o700)
        marker = uncertain_root / self.module.MARKER_NAME
        payload = json.dumps(
            {
                "version": self.module.MARKER_VERSION,
                "run_id": "0" * 32,
                "token": "token",
                "created_at": "2026-01-01T00:00:00Z",
                "owner_uid": os.geteuid(),
            },
            sort_keys=True,
            separators=(",", ":"),
        ).encode() + b"\n"
        marker.write_bytes(payload)
        digest = self.module.sha256_bytes(payload)
        write_file(uncertain_root / "unexpected", "file")
        os.symlink("../outside", uncertain_root / "escape")
        cleanup = self.module.cleanup_owned_scratch(uncertain_root, digest)
        self.assertFalse(cleanup["removed"])
        self.assertTrue(cleanup["retained_for_manual_inspection"])
        self.assertTrue(uncertain_root.exists())

    def test_review_output_integrity_and_sentinels(self):
        # Default CLI must not overwrite a dirty pre-existing repository baseline.
        fixture = Fixture(self.root / "dirty-default")
        baseline = fixture.repo / "docs/plans/go-build-diagnostics/baseline.md"
        baseline.parent.mkdir(parents=True, exist_ok=True)
        baseline.write_text("reviewer local edits\n", encoding="utf-8")
        cmd = fixture.command()
        del cmd[cmd.index("--output") : cmd.index("--output") + 2]
        result = subprocess.run(
            cmd,
            cwd=fixture.repo,
            env=fixture.env(FAKE_GO_MODE="write"),
            text=True,
            capture_output=True,
            timeout=30,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(baseline.read_text(), "reviewer local edits\n")
        report = json.loads(sorted(fixture.private.glob("run-*"))[-1].joinpath("evidence", "report.json").read_text())
        self.assertTrue(report["output_publication"]["written"])
        self.assertFalse(report["output_publication"]["replaced_existing"])
        self.assertIn("baseline_path", report)
        self.assertIn("<private-run>", report["baseline_path"])

        # Explicit pre-existing output requires an overwrite guard and is refused early.
        fixture = Fixture(self.root / "explicit-guard")
        baseline = fixture.output
        baseline.write_text("pre-existing explicit\n", encoding="utf-8")
        log_path = self.root / "explicit-guard.log"
        refused = fixture.run_cli(env=fixture.env(FAKE_GO_MODE="write", FAKE_GO_LOG=str(log_path)))
        self.assertEqual(refused.returncode, 2, refused.stdout + refused.stderr)
        self.assertEqual(baseline.read_text(), "pre-existing explicit\n")
        self.assertFalse(log_path.exists(), "driver started work before output guard refusal")

        # A target changed during the run is preserved even when overwrite was requested.
        fixture = Fixture(self.root / "explicit-changed")
        baseline = fixture.output
        baseline.write_text("initial explicit\n", encoding="utf-8")
        changed = fixture.run_cli(
            "--overwrite-output",
            env=fixture.env(
                FAKE_GO_MODE="write",
                FAKE_EDIT_DURING_RUN=str(baseline),
            ),
        )
        self.assertNotEqual(changed.returncode, 0)
        self.assertEqual(baseline.read_text(), "changed during run\n")
        report = json.loads(sorted(fixture.private.glob("run-*"))[-1].joinpath("evidence", "report.json").read_text())
        self.assertEqual(report["status"], "failed")
        self.assertTrue(report["mandatory_failures"])

        # No sentinel means unknown, never proven unchanged; root stat is reported independently.
        fixture = Fixture(self.root / "no-sentinel")
        cmd = fixture.command()
        cmd = cmd[:-2]  # drop --sentinel PATH
        result = subprocess.run(
            cmd,
            cwd=fixture.repo,
            env=fixture.env(FAKE_GO_MODE="write"),
            text=True,
            capture_output=True,
            timeout=30,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        report = json.loads(sorted(fixture.private.glob("run-*"))[-1].joinpath("evidence", "report.json").read_text())
        integrity = report["integrity"]
        self.assertEqual(integrity["sentinels_before"], [])
        self.assertIsNone(integrity["sentinels_unchanged"])
        self.assertIsNone(integrity["shared_cache_unchanged"])
        self.assertIn(integrity["shared_cache_root_unchanged"], (True, False, None))

    def test_review_dev_timestamp_failures_and_unknowns(self):
        cases = [
            ("fail_changed", "if build_time.endswith(\"01Z\"): raise SystemExit(7)\n", None, "build-dev changed_timestamp build 3 failed"),
            ("missing_binary", "if name == \"agentctl\":\n        continue\n    ", None, "expected outputs missing"),
            ("absent_trace", None, "absent", "observer trace is missing"),
        ]
        for label, make_patch, mode, expected_reason in cases:
            with self.subTest(label=label):
                fixture = Fixture(self.root / f"dev-{label}")
                cmd = fixture.command()
                cmd.remove("--no-dev")
                cmd.remove("--no-fixtures")
                cmd.remove("--no-inventory")
                cmd.remove("--no-ci")
                if label == "fail_changed":
                    fixture.make.write_text(
                        fixture.make.read_text().replace("out = pathlib", make_patch + "out = pathlib"),
                        encoding="utf-8",
                    )
                elif label == "missing_binary":
                    fixture.make.write_text(
                        fixture.make.read_text().replace(
                            "    for name in names:\n        path = out / name",
                            "    for name in names:\n        if name == \"agentctl\":\n            continue\n        path = out / name",
                        ),
                        encoding="utf-8",
                    )
                elif label == "absent_trace":
                    fixture.make.write_text(
                        fixture.make.read_text().replace(
                            'events_path = os.environ.get("KANDEV_GO_DIAG_EVENTS")',
                            'events_path = None',
                        ),
                        encoding="utf-8",
                    )
                result = subprocess.run(
                    cmd,
                    cwd=fixture.repo,
                    env=fixture.env(FAKE_GO_MODE="write"),
                    text=True,
                    capture_output=True,
                    timeout=30,
                )
                self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertFalse(fixture.output.exists(), "failed development trial published a baseline")
                run = sorted(fixture.private.glob("run-*"))[-1]
                report = json.loads((run / "evidence" / "report.json").read_text())
                self.assertEqual(report["status"], "failed")
                self.assertEqual(report["dev_summary"]["status"], "failed")
                reasons = " ".join(report["dev_summary"]["reasons"] + report["dev_summary"]["gaps"])
                self.assertIn(expected_reason, reasons)
                if label == "fail_changed":
                    self.assertEqual(
                        [build["exit_code"] for build in report["dev_summary"]["builds"]],
                        [0, 0, 7],
                    )
                if label == "absent_trace":
                    self.assertEqual(len(report["dev_summary"]["binaries"]), 6)
                    for binary in report["dev_summary"]["binaries"]:
                        self.assertEqual(binary["changed_timestamp_link_status"], "unknown")
                        self.assertIsNone(binary["link_executed_on_changed_timestamp"])
                        self.assertIsNone(binary["link_interval_seconds"])
                        self.assertIn("trace is missing", binary["link_unknown_reason"])
                    b2 = report["ranking"][0]["observed_evidence"]
                    self.assertFalse(any("0/6 development binaries executed" in item for item in b2))
                    self.assertTrue(any("no link claim" in item or "failed" in item for item in b2))

    def test_review_boundary_contention(self):
        cases = [
            ("peer", "FAKE_PEER_AFTER_FIRST", "KANDEV_GO_DIAG_PROC"),
            ("load", "FAKE_LOAD_AFTER_FIRST", "KANDEV_GO_DIAG_LOADAVG"),
            ("lock", "FAKE_LOCK_AFTER_FIRST", "KANDEV_GO_DIAG_PROC_LOCKS"),
        ]
        for label, variable, path_env in cases:
            with self.subTest(label=label):
                fixture = Fixture(self.root / f"boundary-{label}")
                log_path = self.root / f"boundary-{label}.log"
                env = fixture.env(FAKE_GO_MODE="write", FAKE_GO_LOG=str(log_path))
                env[variable] = str(fixture.proc_root) if label == "peer" else (
                    str(fixture.loadavg) if label == "load" else str(fixture.proc_locks)
                )
                if label == "lock":
                    lock = fixture.locks / "kandev-go-build.lock"
                    info = lock.stat()
                    key = f"{os.major(info.st_dev):x}:{os.minor(info.st_dev):x}:{info.st_ino}"
                    env["FAKE_LOCK_CONTENT"] = f"1: FLOCK ADVISORY WRITE 7 {key} 0 EOF\n"
                result = fixture.run_cli(env=env)
                self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertFalse(fixture.output.exists())
                calls = log_path.read_text() if log_path.exists() else ""
                self.assertLessEqual(calls.count("test -c"), 1, "expensive builds continued after contention boundary")
                run = sorted(fixture.private.glob("run-*"))[-1]
                self.assertFalse((run / "scratch").exists())
                self.assertTrue((run / "evidence" / "partial-run.json").is_file())
                self.assertIn("contention", (run / "evidence" / "partial-run.json").read_text())

    def test_review_group_lifetime_and_timing(self):
        root = self.root / "guarded"
        root.mkdir()
        free_calls = {"count": 0}

        def slow_free(_path):
            free_calls["count"] += 1
            time.sleep(0.15)
            return 10_000_000

        timing = self.module.run_guarded(
            ["sleep", "0.02"],
            cwd=root,
            env=os.environ.copy(),
            stdout_path=root / "timing.out",
            stderr_path=root / "timing.err",
            scratch_root=root,
            budget_bytes=10_000_000,
            min_free_bytes=0,
            stage="timing",
            free_fn=slow_free,
        )
        self.assertEqual(timing["status"], "ok")
        self.assertLess(timing["elapsed_seconds"], 0.25)
        self.assertGreaterEqual(timing["accounting_elapsed_seconds"], 0.1)
        self.assertLessEqual(timing["polling_uncertainty_bound_seconds"], 0.05)
        self.assertTrue(timing["children_exited"])

        marker = f"diag-child-{os.getpid()}-{time.monotonic_ns()}"
        child_program = (
            "import subprocess, sys\n"
            f"subprocess.Popen([sys.executable, '-c', 'import time; time.sleep(30)', {marker!r}])\n"
            "raise SystemExit(7)\n"
        )
        child = self.module.run_guarded(
            [sys.executable, "-c", child_program],
            cwd=root,
            env=os.environ.copy(),
            stdout_path=root / "child.out",
            stderr_path=root / "child.err",
            scratch_root=root,
            budget_bytes=10_000_000,
            min_free_bytes=0,
            stage="child",
        )
        self.assertEqual(child["status"], "failed")
        self.assertEqual(child["exit_code"], 7)
        self.assertTrue(child["children_exited"])
        remaining = []
        for entry in pathlib.Path("/proc").iterdir():
            if not entry.name.isdigit():
                continue
            try:
                raw = (entry / "cmdline").read_bytes().replace(b"\0", b" ")
            except OSError:
                continue
            if marker.encode() in raw:
                remaining.append(entry.name)
        self.assertEqual(remaining, [], "owned child process survived after group cleanup")

        # Uncertain group exit must be surfaced as stopped with children_exited false.
        original_ensure = self.module._ensure_group_exit
        try:
            self.module._ensure_group_exit = lambda *_args, **_kwargs: {
                "terminated": False,
                "killed": False,
                "children_exited": False,
            }
            uncertain = self.module.run_guarded(
                ["sleep", "0.02"],
                cwd=root,
                env=os.environ.copy(),
                stdout_path=root / "uncertain.out",
                stderr_path=root / "uncertain.err",
                scratch_root=root,
                budget_bytes=10_000_000,
                min_free_bytes=0,
                stage="uncertain",
            )
        finally:
            self.module._ensure_group_exit = original_ensure
        self.assertEqual(uncertain["status"], "stopped")
        self.assertEqual(uncertain["stop_reason"], "children_not_exited")
        self.assertFalse(uncertain["children_exited"])

    def test_review_dual_target_matching(self):
        events = [
            {
                "trial": "dev", "tool": "link", "import_path": "github.com/kandev/kandev/cmd/agentctl",
                "output": "a.out", "goos": "darwin", "goarch": "arm64", "cgo_enabled": "1",
                "probe": False, "start_ns": 1_000_000_000, "end_ns": 2_000_000_000,
            },
            {
                "trial": "dev", "tool": "link", "import_path": "github.com/kandev/kandev/cmd/agentctl",
                "output": "a.out", "goos": "linux", "goarch": "amd64", "cgo_enabled": "0",
                "probe": False, "start_ns": 3_000_000_000, "end_ns": 4_000_000_000,
            },
        ]
        attribution = self.module.summarize_observer_trace(events=events, trial_id="dev")
        links = attribution["link"]["outputs"]
        self.assertEqual(len(links), 2)
        host = {"goos": "darwin", "goarch": "arm64", "cgo_enabled": "1"}
        native = self.module._match_dev_link(
            "agentctl",
            {"goos": "darwin", "goarch": "arm64", "cgo_enabled": "1"},
            links,
            host,
            trace_present=True,
            trace_complete=True,
            trace_reasons=[],
        )
        cross = self.module._match_dev_link(
            "agentctl",
            {"goos": "linux", "goarch": "amd64", "cgo_enabled": "0"},
            links,
            host,
            trace_present=True,
            trace_complete=True,
            trace_reasons=[],
        )
        self.assertEqual(native["status"], "executed")
        self.assertEqual(cross["status"], "executed")
        self.assertEqual(native["matches"][0]["goos"], "darwin")
        self.assertEqual(cross["matches"][0]["goos"], "linux")
        ambiguous_events = events + [
            {
                "trial": "dev", "tool": "link", "import_path": "github.com/kandev/kandev/cmd/agentctl",
                "output": "a.out", "goos": "darwin", "goarch": "arm64", "cgo_enabled": "1",
                "probe": False, "start_ns": 5_000_000_000, "end_ns": 6_000_000_000,
            }
        ]
        ambiguous_attr = self.module.summarize_observer_trace(events=ambiguous_events, trial_id="dev")
        ambiguous = self.module._match_dev_link(
            "agentctl",
            {"goos": "darwin", "goarch": "arm64", "cgo_enabled": "1"},
            ambiguous_attr["link"]["outputs"],
            host,
            trace_present=True,
            trace_complete=True,
            trace_reasons=[],
        )
        self.assertEqual(ambiguous["status"], "unknown")
        self.assertIn("ambiguous", ambiguous["reason"])
        missing = self.module._match_dev_link(
            "agentctl",
            {"goos": "darwin", "goarch": "arm64", "cgo_enabled": "1"},
            [],
            host,
            trace_present=False,
            trace_complete=False,
            trace_reasons=["observer trace is missing"],
        )
        self.assertEqual(missing["status"], "unknown")
        self.assertIn("missing", missing["reason"])
        config = {
            "goos": "darwin", "goarch": "arm64", "cgo_enabled": "1",
        }
        expected = self.module._expected_dev_binaries(
            config,
            [
                {"output_binary": "agentctl", "cross_env": {}, "go_target": "./cmd/agentctl"},
                {"output_binary": "agentctl-linux-amd64", "cross_env": {"GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0"}, "go_target": "./cmd/agentctl"},
            ],
        )
        identities = {item["name"]: item["target_identity"] for item in expected}
        self.assertNotEqual(identities["agentctl"], identities["agentctl-linux-amd64"])

    def test_review_flags_and_report_accuracy(self):
        fixture = Fixture(self.root / "flags")
        env = fixture.env(FAKE_GO_MODE="write", GOFLAGS="-race -trimpath -p=1")
        result = fixture.run_cli(env=env)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        report = json.loads(sorted(fixture.private.glob("run-*"))[-1].joinpath("evidence", "report.json").read_text())
        self.assertTrue(report["environment"]["race"])
        row = next(
            item
            for item in report["package_summary"]["observations"]
            if item["condition"] == "cold"
        )
        self.assertTrue(row["race"])
        self.assertIn("-race", row["flags_sanitized"])
        self.assertIn("selector", row)
        self.assertIn("activity_start", row)
        self.assertIn("cache_state", row)
        production_edit = next(
            item
            for item in report["package_summary"]["observations"]
            if item["condition"] == "production_edit"
        )
        self.assertEqual(production_edit["edit"]["scope"], "comment_only_production_line")
        self.assertTrue(production_edit["edit"]["comment_only"])
        self.assertEqual(
            production_edit["edit_invalidation"]["scope"],
            "comment_only_production_line",
        )
        test_edit = next(
            item
            for item in report["package_summary"]["observations"]
            if item["condition"] == "test_edit"
        )
        self.assertEqual(test_edit["edit"]["scope"], "comment_only_test_line")
        self.assertFalse(test_edit["edit_invalidation"]["production_fanout_established"])
        markdown = fixture.output.read_text()
        self.assertIn("### Package condition detail", markdown)
        self.assertIn("comment_only_production_line", markdown)
        self.assertIn("inherited_tags", markdown)

    def test_review_remaining_budget_boundary(self):
        fixture = Fixture(self.root / "remaining-budget")
        gib = 1024 ** 3
        budget = 12 * gib
        reserve = 1 * gib
        consumed = 2 * gib
        common = dict(
            lock_dir=fixture.locks,
            proc_locks=fixture.proc_locks,
            loadavg_path=fixture.loadavg,
            proc_root=fixture.proc_root,
        )
        reasons, checks = self.module.quiet_host_checks(
            budget,
            reserve,
            free_probe=lambda: 12 * gib,
            consumed_scratch_bytes=consumed,
            **common,
        )
        self.assertEqual(reasons, [], reasons)
        self.assertEqual(checks["remaining_budget_bytes"], 10 * gib)
        self.assertEqual(checks["consumed_scratch_bytes"], consumed)

        admission_reasons, admission_checks = self.module.quiet_host_checks(
            budget,
            reserve,
            free_probe=lambda: 12 * gib,
            consumed_scratch_bytes=0,
            **common,
        )
        self.assertTrue(
            any("remaining private scratch budget plus headroom" in reason for reason in admission_reasons)
        )
        self.assertEqual(admission_checks["remaining_budget_bytes"], 12 * gib)

        tight_reasons, _ = self.module.quiet_host_checks(
            budget,
            reserve,
            free_probe=lambda: 11 * gib - 1,
            consumed_scratch_bytes=consumed,
            **common,
        )
        self.assertTrue(
            any("remaining private scratch budget plus headroom" in reason for reason in tight_reasons)
        )

        class FakeState:
            def __init__(self, free_value):
                self.root = fixture.root / "fake-state"
                self.root.mkdir(parents=True, exist_ok=True)
                self.scratch_root = self.root / "scratch"
                self.snapshot_root = self.root / "snapshot"
                self.static_scratch_bytes = consumed
                self.budget_bytes = budget
                self.min_free_bytes = reserve
                self.uncertain_children = False
                self.free_value = free_value
                self.partials = []
                self.scratch_root.mkdir(exist_ok=True)
                self.snapshot_root.mkdir(exist_ok=True)

            def free(self, _path=None):
                return self.free_value

            def write_partial(self, name, data):
                self.partials.append((name, data))

        original_usage = self.module.scratch_usage_bytes
        original_env = {
            key: os.environ.get(key)
            for key in (
                "KANDEV_GO_DIAG_LOCK_DIR",
                "KANDEV_GO_DIAG_PROC_LOCKS",
                "KANDEV_GO_DIAG_LOADAVG",
                "KANDEV_GO_DIAG_PROC",
            )
        }
        try:
            self.module.scratch_usage_bytes = lambda *_args, **_kwargs: (0, 0)
            os.environ["KANDEV_GO_DIAG_LOCK_DIR"] = str(fixture.locks)
            os.environ["KANDEV_GO_DIAG_PROC_LOCKS"] = str(fixture.proc_locks)
            os.environ["KANDEV_GO_DIAG_LOADAVG"] = str(fixture.loadavg)
            os.environ["KANDEV_GO_DIAG_PROC"] = str(fixture.proc_root)
            state = FakeState(12 * gib)
            self.module.check_quiet_boundary(state, "remaining budget test")
            state.free_value = 11 * gib - 1
            with self.assertRaises(self.module.TrialAborted):
                self.module.check_quiet_boundary(state, "tight remaining budget test")
        finally:
            self.module.scratch_usage_bytes = original_usage
            for key, value in original_env.items():
                if value is None:
                    os.environ.pop(key, None)
                else:
                    os.environ[key] = value

    def test_intervals(self):
        # Overlapping compile intervals merge; link is separate; unrelated waiter ignored.
        events = [
            {"trial": "t1", "tool": "compile", "import_path": "example.com/p", "hint": "normal", "start_ns": 1_000_000_000, "end_ns": 3_000_000_000},
            {"trial": "t1", "tool": "compile", "import_path": "example.com/p", "hint": "normal", "start_ns": 2_000_000_000, "end_ns": 4_000_000_000},
            {"trial": "t1", "tool": "compile", "import_path": "example.com/p", "hint": "internal_test", "start_ns": 2_500_000_000, "end_ns": 3_500_000_000},
            {"trial": "t1", "tool": "compile", "import_path": "example.com/p.test", "hint": "test_binary", "start_ns": 4_000_000_000, "end_ns": 4_200_000_000},
            {"trial": "t1", "tool": "link", "import_path": "", "hint": "", "output": "p.test", "start_ns": 4_500_000_000, "end_ns": 5_500_000_000},
            {"trial": "t1", "tool": "compile", "probe": True, "start_ns": 1, "end_ns": 2},
        ]
        attribution = self.module.summarize_observer_trace(
            events=events,
            trial_id="t1",
            inner_toolexec_present=True,
            waiter_observations=[
                {"kind": "compiler_lock_wait", "trial_id": "other", "start": 0, "end": 100, "source": "owned_waiter"},
            ],
        )
        self.assertTrue(attribution["complete"])
        self.assertEqual(attribution["compile"]["interval_seconds"], 3.2)
        self.assertAlmostEqual(attribution["compile"]["work_seconds"], 2.0 + 2.0 + 1.0 + 0.2)
        self.assertEqual(attribution["compile"]["invocations"], 4)
        self.assertEqual(attribution["link"]["interval_seconds"], 1.0)
        self.assertEqual(attribution["link"]["work_seconds"], 1.0)
        self.assertEqual(attribution["tool_probes"], 1)
        # Link events with the same temporary output name stay separate by package identity.
        separate_links = self.module.summarize_observer_trace(
            events=[
                {"trial": "t1", "tool": "link", "import_path": "example.com/cmd/one", "output": "a.out", "start_ns": 1_000_000_000, "end_ns": 2_000_000_000},
                {"trial": "t1", "tool": "link", "import_path": "example.com/cmd/two", "output": "a.out", "start_ns": 3_000_000_000, "end_ns": 4_500_000_000},
            ],
            trial_id="t1",
        )
        self.assertEqual(len(separate_links["link"]["outputs"]), 2)
        self.assertEqual(separate_links["link"]["invocations"], 2)
        self.assertEqual(separate_links["link"]["interval_seconds"], 2.5)
        by_package = {item["import_path"]: item for item in separate_links["link"]["outputs"]}
        self.assertEqual(by_package["example.com/cmd/one"]["work_seconds"], 1.0)
        self.assertEqual(by_package["example.com/cmd/two"]["work_seconds"], 1.5)
        self.assertIsNone(attribution["queue_wait_seconds"])
        self.assertIn("host lock counts cannot time", attribution["queue_wait_reason"])
        self.assertTrue(attribution["unresolved_wrapper_wait_inside_tool_intervals"])
        self.assertEqual(attribution["ignored_unrelated_waits"], 1)
        variants = {(item["owner"], item["variant"]) for item in attribution["compile"]["variants"]}
        self.assertIn(("example.com/p", "normal"), variants)
        self.assertIn(("example.com/p", "internal_test"), variants)
        self.assertIn(("example.com/p", "test_binary"), variants)

        owned = self.module.summarize_observer_trace(
            events=events,
            trial_id="t1",
            waiter_observations=[
                {"kind": "compiler_lock_wait", "trial_id": "t1", "start": 0.5, "end": 1.5, "source": "owned_waiter"},
                {"kind": "compiler_lock_wait", "trial_id": "t1", "start": 1.0, "end": 2.0, "source": "owned_waiter"},
            ],
        )
        self.assertEqual(owned["queue_wait_seconds"], 1.5)
        self.assertEqual(owned["queue_wait_work_seconds"], 2.0)

        # Incomplete and missing traces stay explicit; never silently zero.
        incomplete = self.module.summarize_observer_trace(
            events=[
                {"trial": "t1", "tool": "compile", "import_path": "example.com/p", "start_ns": 1_000_000_000, "end_ns": 2_000_000_000},
                {"trial": "t1", "tool": "compile", "import_path": "example.com/p", "start_ns": 3_000_000_000, "end_ns": 1_000_000_000},
            ],
            trial_id="t1",
        )
        self.assertFalse(incomplete["complete"])
        self.assertTrue(incomplete["reasons"])
        self.assertEqual(incomplete["compile"]["invocations"], 1)
        missing_trace = self.module.summarize_observer_trace(
            self.root / "does-not-exist.jsonl", trial_id="t1"
        )
        self.assertFalse(missing_trace["present"])
        self.assertIsNone(missing_trace["compile"]["interval_seconds"])
        self.assertIsNone(missing_trace["link"]["interval_seconds"])
        self.assertTrue(any("missing" in reason for reason in missing_trace["reasons"]))
        empty_trace = self.module.summarize_observer_trace(events=[], trial_id="t1")
        self.assertFalse(empty_trace["complete"])
        self.assertIsNone(empty_trace["compile"]["interval_seconds"])

        # Required PASS is mandatory; absent or skipped tests fail even with exit zero.
        self.assertTrue(
            self.module.parse_test_output("=== RUN TestX\n--- PASS: TestX (0.1s)\nPASS\n", "TestX", 0)["passed"]
        )
        absent = self.module.parse_test_output("PASS\n", "TestX", 0)
        self.assertFalse(absent["passed"])
        self.assertIn("matching PASS line", " ".join(absent["reasons"]))
        skipped = self.module.parse_test_output("--- SKIP: TestX (0.0s)\nPASS\n", "TestX", 0)
        self.assertFalse(skipped["passed"])
        self.assertIn("skipped", " ".join(skipped["reasons"]))

        # Reverse consumers are separate; test-only edits do not establish production fan-out.
        graphs = {
            "linux": (
                [
                    {"ImportPath": "example.com/dep", "Dir": str(self.root / "apps/backend/internal/dep"), "GoFiles": ["dep.go"], "Imports": []},
                    {"ImportPath": "example.com/p", "Dir": str(self.root / "apps/backend/internal/p"), "GoFiles": ["p.go"], "Imports": ["example.com/dep"], "TestImports": ["example.com/dep"]},
                ],
                [
                    {"ImportPath": "example.com/dep", "Dir": str(self.root / "apps/backend/internal/dep"), "GoFiles": ["dep.go"], "Imports": []},
                    {"ImportPath": "example.com/p", "Dir": str(self.root / "apps/backend/internal/p"), "GoFiles": ["p.go"], "Imports": ["example.com/dep"], "TestImports": ["example.com/dep"]},
                ],
            ),
            "windows": (
                [
                    {"ImportPath": "example.com/dep", "Dir": str(self.root / "apps/backend/internal/dep"), "GoFiles": ["dep.go"], "Imports": []},
                    {"ImportPath": "example.com/p", "Dir": str(self.root / "apps/backend/internal/p"), "GoFiles": ["p.go"], "Imports": ["example.com/dep"], "TestImports": ["example.com/dep"]},
                ],
                [
                    {"ImportPath": "example.com/dep", "Dir": str(self.root / "apps/backend/internal/dep"), "GoFiles": ["dep.go"], "Imports": []},
                    {"ImportPath": "example.com/p", "Dir": str(self.root / "apps/backend/internal/p"), "GoFiles": ["p.go"], "Imports": ["example.com/dep"], "TestImports": ["example.com/dep"]},
                ],
            ),
        }
        consumers = self.module.potential_consumers_from_graphs(
            graphs, ["apps/backend/internal/dep/dep.go"], self.root
        )
        self.assertEqual(consumers["status"], "known")
        self.assertIn("example.com/p", consumers["consumers"])
        test_only = self.module.potential_consumers_from_graphs(
            graphs, ["apps/backend/internal/p/p_test.go"], self.root, test_only=True
        )
        self.assertEqual(test_only["status"], "not_established")
        self.assertEqual(test_only["consumers"], [])
        incomplete_graph = {"linux": (graphs["linux"][0], graphs["linux"][0]), "windows": ([], [])}
        self.assertEqual(
            self.module.potential_consumers_from_graphs(
                incomplete_graph, ["apps/backend/internal/dep/dep.go"], self.root
            )["status"],
            "unknown",
        )

        cold_attr = self.module.summarize_observer_trace(events=events, trial_id="t1")
        prod_events = [
            {"trial": "t2", "tool": "compile", "import_path": "example.com/p", "hint": "normal", "start_ns": 1, "end_ns": 2},
            {"trial": "t2", "tool": "compile", "import_path": "example.com/p", "hint": "internal_test", "start_ns": 3, "end_ns": 4},
            {"trial": "t2", "tool": "link", "output": "p.test", "start_ns": 5, "end_ns": 6},
        ]
        test_events = [
            {"trial": "t3", "tool": "compile", "import_path": "example.com/p", "hint": "internal_test", "start_ns": 1, "end_ns": 2},
            {"trial": "t3", "tool": "link", "output": "p.test", "start_ns": 3, "end_ns": 4},
        ]
        prod_attr = self.module.summarize_observer_trace(events=prod_events, trial_id="t2")
        test_attr = self.module.summarize_observer_trace(events=test_events, trial_id="t3")
        prod_compare = self.module.compare_observed_rebuilds(
            cold_attr, prod_attr, changed_inputs=["production line"]
        )
        self.assertTrue(prod_compare["observed_rebuilt_packages"])
        self.assertIn("production line", prod_compare["inferred_input_changes"])
        test_compare = self.module.compare_observed_rebuilds(
            cold_attr, test_attr, changed_inputs=["test line"], test_only_edit=True
        )
        self.assertFalse(test_compare["production_fanout_established"])
        self.assertEqual(
            {item["variant"] for item in test_compare["observed_rebuilt_packages"]},
            {"internal_test"},
        )

        # Retry implies no cache hit; missing logs remain explicit.
        log_one = (
            '2026-12-21T17:10:00Z   "moduleKey": "go-mod-v2-abc",\n'
            '2026-12-21T17:10:00Z   "buildPrefix": "go-build-v2-static-def-",\n'
            '2026-12-21T17:10:00Z   "buildKey": "go-build-v2-static-def-2026-12-21",\n'
            '2026-12-21T17:10:00Z   "lintPrefix": "go-lint-v2-ghi-",\n'
            '2026-12-21T17:10:00Z   "lintKey": "go-lint-v2-ghi-2026-12-21",\n'
            "2026-12-21T17:10:13Z Cache restored from key: go-mod-v2-abc\n"
            "2026-12-21T17:10:13Z Cache not found for input keys: go-build-v2-static-def-2026-12-21, go-build-v2-static-def-\n"
            "2026-12-21T17:10:14Z Cache not found for input keys: go-lint-v2-ghi-2026-12-21, go-lint-v2-ghi-\n"
        )
        cache = self.module.parse_ci_cache_log(log_one)
        self.assertEqual(cache["modules"]["state"], "hit_exact")
        self.assertEqual(cache["build"]["state"], "miss")
        self.assertEqual(cache["lint"]["state"], "miss")
        attempts = [
            {
                "run_attempt": 1,
                "job_id": 101,
                "cache": cache,
                "writer_eligible": False,
                "writer_reason": "pull_request",
            },
            {
                "run_attempt": 2,
                "job_id": 102,
                "cache": cache,
                "writer_eligible": False,
                "writer_reason": "pull_request",
            },
        ]
        retry = self.module.retry_cache_benefit(attempts)
        self.assertFalse(retry["established"])
        self.assertIn("retry cannot establish", retry["reason"])

        # Ready delay separates creation, prerequisite completion and reused prerequisites.
        run = {"run_started_at": "2026-12-21T18:04:54Z", "created_at": "2026-12-21T18:04:54Z"}
        job = {
            "created_at": "2026-12-21T18:04:57Z",
            "started_at": "2026-12-21T18:06:16Z",
            "completed_at": "2026-12-21T18:33:18Z",
        }
        changes = {"completed_at": "2026-12-21T17:02:58Z"}
        delay = self.module.ready_delay_summary(run, job, changes)
        self.assertTrue(delay["prerequisite_reused_before_attempt"])
        self.assertEqual(delay["ready_delay_from_prerequisite_seconds"], 3798.0)
        self.assertEqual(delay["attempt_local_ready_delay_seconds"], 82.0)
        self.assertEqual(delay["job_creation_to_runner_start_seconds"], 79.0)

    def test_matrix(self):
        def condition(package_id, name, *, sample=1, status="pass", build=1.0, test=0.5, compile_s=0.8, link_s=0.2, instrumented=True, edit=None):
            return {
                "trial_id": f"trial-{package_id}-{name}-{sample}",
                "package_id": package_id,
                "condition": name,
                "sample": sample,
                "instrumented": instrumented,
                "status": status,
                "selector": "TestX",
                "build": {"elapsed_seconds": build, "exit_code": 0 if status == "pass" else 1, "peak_rss_kib": 1024, "peak_rss_scope": "maximum individual process; not simultaneous tree memory"},
                "test_run": {
                    "elapsed_seconds": test,
                    "exit_code": 0,
                    "pass_observed": status == "pass",
                    "passed": status == "pass",
                    "reasons": [] if status == "pass" else ["test failed"],
                },
                "attribution": {
                    "present": True,
                    "complete": True,
                    "reasons": [],
                    "compile": {
                        "invocations": 2,
                        "interval_seconds": compile_s,
                        "work_seconds": compile_s,
                        "variants": [
                            {"owner": f"example.com/{package_id}", "import_path": f"example.com/{package_id}", "variant": "normal", "invocations": 1}
                        ],
                    },
                    "link": {
                        "invocations": 1,
                        "interval_seconds": link_s,
                        "work_seconds": link_s,
                        "outputs": [{"output": f"{package_id}.test", "invocations": 1}],
                    },
                    "queue_wait_seconds": None,
                    "queue_wait_reason": "no attributable wrapper wait",
                },
                "edit": edit,
                "cache": {"state": "cold" if name == "cold" else "retained", "before": {"bytes": 0}, "after": {"bytes": 10}, "retained_from_previous": name != "cold"},
                "output": {"sha256": "a" * 64, "bytes": 10},
                "flags_sanitized": ["-trimpath", "-p=2", "-mod=readonly", "-toolexec=<toolexec>"],
                "gaps": [],
                "reasons": [],
            }

        trials = []
        for package_index, spec in enumerate(self.module.PACKAGE_SPECS):
            conditions = []
            for condition_index, name in enumerate(self.module.CONDITIONS):
                conditions.append(
                    condition(
                        spec["id"],
                        name,
                        build=10.0 + package_index + condition_index * 0.1,
                        test=0.5,
                        compile_s=1.0 + package_index * 0.1,
                        link_s=0.2,
                        edit=(
                            {
                                "relative_path": spec["production_file"],
                                "line_number": 3,
                                "changed_lines": 1,
                                "patch_sha256": "b" * 64,
                                "patch_file": f"{spec['id']}.patch",
                            }
                            if name == "production_edit"
                            else None
                        ),
                    )
                )
            trials.append(
                {
                    "kind": "package",
                    "trial_id": f"pkg-{spec['id']}-s1",
                    "package_id": spec["id"],
                    "sample": 1,
                    "instrumented": True,
                    "status": "pass",
                    "conditions": conditions,
                    "edits": [],
                }
            )
        # Uninstrumented matched control for the first package.
        trials.append(
            {
                "kind": "package",
                "trial_id": "control-orchestrator-s1",
                "package_id": "orchestrator",
                "sample": 1,
                "instrumented": False,
                "status": "pass",
                "conditions": [
                    condition("orchestrator", name, build=9.5, test=0.5, instrumented=False)
                    for name in ("cold", "warm", "unchanged")
                ],
                "edits": [],
            }
        )
        # One failed/missing row and one contaminated sample must stay visible.
        trials.append(
            {
                "kind": "package",
                "trial_id": "pkg-orchestrator-s2",
                "package_id": "orchestrator",
                "sample": 2,
                "instrumented": True,
                "status": "failed",
                "conditions": [condition("orchestrator", "cold", sample=2, status="failed", build=2.0)],
                "reasons": ["build failed"],
            }
        )
        package_summary = self.module.summarize_package_trials(trials)
        self.assertEqual(package_summary["expected_condition_count"], 20)
        self.assertEqual(len([s for s in package_summary["summaries"] if s["instrumented"]]), 20)
        self.assertEqual(package_summary["failed_trials"][0]["trial_id"], "pkg-orchestrator-s2")
        orchestrator_cold = next(
            s
            for s in package_summary["summaries"]
            if s["package_id"] == "orchestrator" and s["condition"] == "cold" and s["instrumented"]
        )
        self.assertEqual(orchestrator_cold["attempted"], 2)
        self.assertEqual(orchestrator_cold["successful"], 1)
        self.assertEqual(orchestrator_cold["stats"]["build_seconds"]["median"], 10.0)
        self.assertFalse(orchestrator_cold["single_sample"])
        warm = next(
            s
            for s in package_summary["summaries"]
            if s["package_id"] == "orchestrator" and s["condition"] == "warm" and s["instrumented"]
        )
        self.assertTrue(warm["single_sample"])
        self.assertNotEqual(
            orchestrator_cold["stats"]["build_seconds"]["median"],
            warm["stats"]["build_seconds"]["median"],
        )
        # Observations never pool cold and warm.
        cold_rows = [
            row
            for row in package_summary["observations"]
            if row["package_id"] == "orchestrator" and row["condition"] == "cold"
        ]
        self.assertTrue(all(row["cache_state"] == "cold" for row in cold_rows))

        control = self.module.build_overhead_control(trials)
        self.assertTrue(control["rows"])
        cold_overhead = next(
            row
            for row in control["rows"]
            if row["condition"] == "cold" and row["metric"] == "build_seconds"
        )
        self.assertEqual(cold_overhead["overhead_seconds"], 0.5)
        self.assertTrue(cold_overhead["single_sample"])

        fixture_trials = [
            {
                "kind": "fixture",
                "trial_id": "fixture-delivery",
                "fixture_id": "delivery",
                "expected_test": "TestDeliveryRecordRecoveryFixture",
                "status": "pass",
                "conditions": [
                    {
                        "fixture_id": "delivery",
                        "condition": "cold",
                        "status": "pass",
                        "recipe": "go test -c -o <output> ./internal/agent/runtime/lifecycle",
                        "recipe_branch": "full-lifecycle-package",
                        "listed_fixture": True,
                        "listed_tests": ["TestDeliveryRecordRecoveryFixture"],
                        "build": {"elapsed_seconds": 12.0, "exit_code": 0, "peak_rss_kib": 1000, "peak_rss_scope": "max individual process"},
                        "attribution": {"compile": {"interval_seconds": 9.0, "work_seconds": 10.0, "invocations": 3}, "link": {"interval_seconds": 1.0, "invocations": 1}},
                        "output": {"sha256": "c" * 64, "bytes": 100},
                        "cache": {"state": "cold", "after": {"bytes": 100}},
                    },
                    {
                        "fixture_id": "delivery",
                        "condition": "warm",
                        "status": "pass",
                        "recipe": "go test -c -o <output> ./internal/agent/runtime/lifecycle",
                        "recipe_branch": "full-lifecycle-package",
                        "listed_fixture": True,
                        "listed_tests": ["TestDeliveryRecordRecoveryFixture"],
                        "build": {"elapsed_seconds": 2.0, "exit_code": 0, "peak_rss_kib": 900, "peak_rss_scope": "max individual process"},
                        "attribution": {"compile": {"interval_seconds": 0.0, "work_seconds": 0.0, "invocations": 0}, "link": {"interval_seconds": 0.5, "invocations": 1}},
                        "output": {"sha256": "c" * 64, "bytes": 100},
                        "cache": {"state": "retained", "after": {"bytes": 100}},
                    },
                ],
            },
            {
                "kind": "fixture",
                "trial_id": "fixture-send-now",
                "fixture_id": "send-now",
                "expected_test": "TestSendNowNotDeliveredFixture",
                "status": "pass",
                "conditions": [
                    {
                        "fixture_id": "send-now",
                        "condition": "cold",
                        "status": "pass",
                        "recipe": "go test -c ... goleak_test.go e2e_send_now_not_delivered_fixture_test.go",
                        "recipe_branch": "unix-file-list",
                        "listed_fixture": True,
                        "listed_tests": ["TestSendNowNotDeliveredFixture"],
                        "build": {"elapsed_seconds": 8.0, "exit_code": 0, "peak_rss_kib": 900, "peak_rss_scope": "max individual process"},
                        "attribution": {"compile": {"interval_seconds": 6.0, "work_seconds": 7.0, "invocations": 2}, "link": {"interval_seconds": 1.0, "invocations": 1}},
                        "output": {"sha256": "d" * 64, "bytes": 90},
                        "cache": {"state": "cold", "after": {"bytes": 80}},
                    },
                    {
                        "fixture_id": "send-now",
                        "condition": "warm",
                        "status": "pass",
                        "recipe": "go test -c ... goleak_test.go e2e_send_now_not_delivered_fixture_test.go",
                        "recipe_branch": "unix-file-list",
                        "listed_fixture": True,
                        "listed_tests": ["TestSendNowNotDeliveredFixture"],
                        "build": {"elapsed_seconds": 1.5, "exit_code": 0, "peak_rss_kib": 800, "peak_rss_scope": "max individual process"},
                        "attribution": {"compile": {"interval_seconds": 0.0, "work_seconds": 0.0, "invocations": 0}, "link": {"interval_seconds": 0.5, "invocations": 1}},
                        "output": {"sha256": "d" * 64, "bytes": 90},
                        "cache": {"state": "retained", "after": {"bytes": 80}},
                    },
                ],
            },
        ]
        fixture_summary = self.module.summarize_fixture_trials(fixture_trials)
        self.assertEqual(len(fixture_summary["rows"]), 4)
        self.assertEqual(fixture_summary["missing"], [])
        self.assertTrue(all(row["listed_fixture"] for row in fixture_summary["rows"]))
        self.assertEqual(
            {row["recipe_branch"] for row in fixture_summary["rows"]},
            {"full-lifecycle-package", "unix-file-list"},
        )

        dev_trial = {
            "kind": "dev-timestamp",
            "trial_id": "dev-timestamp-1",
            "status": "pass",
            "host_goos": "linux",
            "host_goarch": "amd64",
            "native_agentctl": True,
            "additional_linux_amd64_helper": False,
            "dry_run": {
                "status": "projection",
                "projection": True,
                "commands": [
                    {"output_binary": "kandev", "go_target": "./cmd/kandev", "cross_env": {}, "uses_ldflags": True, "projection": True},
                    {"output_binary": "agentctl", "go_target": "./cmd/agentctl", "cross_env": {}, "uses_ldflags": True, "projection": True},
                ],
            },
            "builds": [],
            "binaries": [
                {
                    "name": "kandev",
                    "role": "native",
                    "target": "build-kandev",
                    "before_sha256": "e" * 64,
                    "after_sha256": "f" * 64,
                    "digest_changed": True,
                    "warm_same_timestamp_digest_changed": False,
                    "changed_timestamp_digest_changed": True,
                    "warm_same_timestamp_link_status": "not_executed",
                    "changed_timestamp_link_status": "executed",
                    "link_executed_on_changed_timestamp": True,
                    "link_interval_seconds": 0.7,
                    "link_work_seconds": 0.7,
                },
                {
                    "name": "agentctl",
                    "role": "native-agentctl",
                    "target": "build-agentctl",
                    "before_sha256": "1" * 64,
                    "after_sha256": "2" * 64,
                    "digest_changed": True,
                    "warm_same_timestamp_digest_changed": False,
                    "changed_timestamp_digest_changed": True,
                    "warm_same_timestamp_link_status": "not_executed",
                    "changed_timestamp_link_status": "executed",
                    "link_executed_on_changed_timestamp": True,
                    "link_interval_seconds": 0.5,
                    "link_work_seconds": 0.5,
                },
            ],
            "gaps": ["single timestamp pair on one host"],
        }
        dev_summary = self.module.summarize_dev_trial(dev_trial)
        self.assertTrue(dev_summary["available"])
        self.assertTrue(dev_summary["dry_run"]["projection"])

        ci_attempts = [
            {
                "run_attempt": 1,
                "job_id": 156955097278,
                "cache": {"modules": {"state": "hit_exact"}, "build": {"state": "miss"}, "lint": {"state": "miss"}},
                "writer_eligible": False,
                "writer_reason": "static saves are limited to main pushes",
            },
            {
                "run_attempt": 2,
                "job_id": 156996693546,
                "cache": {"modules": {"state": "hit_exact"}, "build": {"state": "miss"}, "lint": {"state": "miss"}},
                "writer_eligible": False,
                "writer_reason": "static saves are limited to main pushes",
            },
        ]
        retry = self.module.retry_cache_benefit(ci_attempts)
        self.assertFalse(retry["established"])
        ci_evidence = {
            "attempts": [
                {
                    "job_id": 156955097278,
                    "run_attempt": 1,
                    "head_sha": "bd67c5934d",
                    "conclusion": "failure",
                    "delay": {
                        "job_created_at": "2026-12-21T17:02:58Z",
                        "prerequisite_completed_at": "2026-12-21T17:02:58Z",
                        "job_started_at": "2026-12-21T17:08:57Z",
                        "ready_delay_from_prerequisite_seconds": 359.0,
                        "attempt_local_ready_delay_seconds": 359.0,
                        "prerequisite_reused_before_attempt": False,
                    },
                    "ci_efficiency_ready_delay_seconds": 359.0,
                    "workflow_needs_verified": True,
                    "step_durations_seconds": {"Build": 187.0, "Run golangci-lint": 1297.0},
                    "cache": ci_attempts[0]["cache"],
                    "writer_eligible": False,
                    "writer_reason": "static saves are limited to main pushes",
                    "log_status": "available",
                    "log_reason": None,
                },
                {
                    "job_id": 156996693546,
                    "run_attempt": 2,
                    "head_sha": "bd67c5934d",
                    "conclusion": "success",
                    "delay": {
                        "job_created_at": "2026-12-21T18:04:57Z",
                        "prerequisite_completed_at": "2026-12-21T17:02:58Z",
                        "job_started_at": "2026-12-21T18:06:16Z",
                        "ready_delay_from_prerequisite_seconds": 3798.0,
                        "attempt_local_ready_delay_seconds": 82.0,
                        "prerequisite_reused_before_attempt": True,
                    },
                    "ci_efficiency_ready_delay_seconds": 3798.0,
                    "workflow_needs_verified": True,
                    "step_durations_seconds": {"Build": 166.0, "Run golangci-lint": 1175.0},
                    "cache": ci_attempts[1]["cache"],
                    "writer_eligible": False,
                    "writer_reason": "static saves are limited to main pushes",
                    "log_status": "available",
                    "log_reason": None,
                },
            ],
            "retry": retry,
            "producer_checks": [],
            "shard_timings": [
                {"name": "Backend Tests (1/4)", "run_attempt": 1, "execution_seconds": 1200.0, "conclusion": "success"},
                {"name": "Backend Tests (2/4)", "run_attempt": 1, "execution_seconds": 900.0, "conclusion": "success"},
            ],
            "gaps": [],
        }
        report = {
            "schema_version": 1,
            "generated_at": "2026-12-22T00:00:00Z",
            "identity": {
                "run_id": "test-run",
                "commit": "1" * 40,
                "tree_sha": "2" * 40,
                "driver_sha256": "3" * 64,
                "snapshot_manifest_sha256": "4" * 64,
            },
            "samples": 1,
            "disk_budget_gib": 12,
            "min_free_gib": 1,
            "environment": {
                "os": "linux",
                "cpu_model": "test cpu",
                "cpu_count": 4,
                "memory_total_kib": 1024,
                "loadavg": [0.1, 0.1, 0.1],
                "go_version": "go1.26.0",
                "goos": "linux",
                "goarch": "amd64",
                "cgo_enabled": "1",
                "tags": "fts5",
                "race": False,
                "parallelism": "2",
                "effective_flags_sanitized": ["-trimpath", "-p=2", "-toolexec=<toolexec>"],
                "dependency_cache": {"available": True, "method": "presence"},
                "host_wrapper_present": True,
            },
            "package_summary": package_summary,
            "overhead_control": control,
            "fixture_summary": fixture_summary,
            "dev_summary": dev_summary,
            "consumer_inventory": {
                "status": "complete",
                "tag_boundary": "linux/windows tags=fts5",
                "consumers": {
                    "orchestrator": {
                        "production_file": "apps/backend/internal/orchestrator/service.go",
                        "production": {
                            "status": "known",
                            "scope": "inventory_linux_windows_tags_fts5",
                            "consumers": ["github.com/kandev/kandev/internal/orchestrator"],
                            "outside_measured_command_status": "unknown",
                        },
                        "test_file": "apps/backend/internal/orchestrator/replay_fixture_evidence_test.go",
                        "test_only": {"status": "not_established", "reason": "test-only edit does not establish production fan-out"},
                    }
                },
                "gaps": [],
            },
            "ci_evidence": ci_evidence,
            "integrity": {
                "original_unchanged": True,
                "sentinels_unchanged": True,
                "shared_cache_unchanged": True,
                "shared_cache_private_isolated": True,
            },
            "cleanup": {"removed": True, "retained_for_manual_inspection": False, "reason": None},
            "private_evidence_sha256": {},
        }
        report["ranking"] = self.module.build_ranking(report)
        ranking = {item["id"]: item for item in report["ranking"]}
        self.assertEqual([item["id"] for item in report["ranking"]], ["B2", "B3", "B4", "B5"])
        self.assertEqual(ranking["B2"]["priority"], "P0")
        self.assertEqual(ranking["B3"]["priority"], "P0")
        self.assertEqual(ranking["B4"]["priority"], "P1")
        self.assertEqual(ranking["B5"]["priority"], "P1")
        self.assertIn("incremental development builds", ranking["B2"]["name"])
        self.assertIn("narrow E2E fixture compilation", ranking["B3"]["name"])
        self.assertIn("slow tests and shard balance", ranking["B4"]["name"])
        self.assertIn("orchestrator package pilot", ranking["B5"]["name"])
        for item in report["ranking"]:
            self.assertTrue(item["observed_evidence"])
            self.assertTrue(item["projections"])
            self.assertTrue(any("Projected (not measured)" in p for p in item["projections"]))
            self.assertTrue(item["gaps"])
            self.assertTrue(item["next_experiment"])
        markdown = self.module.render_baseline_markdown(report)
        for expected in (
            "Expected 20 package conditions",
            "single sample",
            "| Package | Condition | Samples (attempted/pass) | Contaminated |",
            "Queue wait is unknown",
            "Instrumentation overhead control",
            "delivery",
            "send-now",
            "B2 incremental development builds (P0)",
            "B3 narrow E2E fixture compilation (P0)",
            "B4 slow tests and shard balance (P1)",
            "B5 orchestrator package pilot (P1)",
            "Projected (not measured)",
            "Failed package attempts",
        ):
            self.assertIn(expected, markdown)
        self.assertNotIn(str(self.root), markdown)


if __name__ == "__main__":
    unittest.main()
