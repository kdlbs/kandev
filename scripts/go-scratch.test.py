#!/usr/bin/env python3
"""Exercise owned repository Go scratch with disposable Linux fixtures."""

import json
import os
import runpy
import shutil
import stat
import subprocess
import sys
import tempfile
import time
import types
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "go-scratch.py"
REQUIRE_INTEGRATION = "--integration" in sys.argv


def systemd_ready() -> bool:
    if not sys.platform.startswith("linux"):
        return False
    if not Path("/sys/fs/cgroup/cgroup.controllers").exists():
        return False
    try:
        result = subprocess.run(
            ["systemctl", "--user", "show", "-p", "Version", "--value"],
            text=True,
            capture_output=True,
            check=False,
        )
    except OSError:
        return False
    return result.returncode == 0 and bool(result.stdout.strip())


def read_cgroup_procs(cgroup: str) -> list[str]:
    parts = [part for part in cgroup.strip("/").split("/") if part]
    path = Path("/sys/fs/cgroup", *parts, "cgroup.procs")
    try:
        return [line for line in path.read_text().splitlines() if line.strip()]
    except OSError:
        return []


class ScratchTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="go-scratch-test ")
        self.addCleanup(temporary.cleanup)
        self.temp = Path(temporary.name)
        self.parent = self.temp / "parent"
        self.state = self.temp / "state"
        self.cache = self.temp / "gocache"
        self.env = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
        self.env.pop("GOTMPDIR", None)
        self.env.update(
            {
                "KANDEV_GO_SCRATCH_PARENT": str(self.parent),
                "KANDEV_GO_SCRATCH_STATE_DIR": str(self.state),
                "GOCACHE": str(self.cache),
            }
        )
        self.scopes: list[str] = []
        self.processes: list[subprocess.Popen] = []
        self.addCleanup(self.cleanup_scopes)

    def cleanup_scopes(self):
        for process in self.processes:
            if process.poll() is None:
                process.kill()
                process.wait(timeout=5)
        for scope in self.scopes:
            subprocess.run(
                ["systemctl", "--user", "stop", scope],
                text=True,
                capture_output=True,
                check=False,
            )

    def run_scratch(self, command, *, env=None, input_text=None, timeout=30):
        return subprocess.run(
            [sys.executable, str(SCRIPT), "--", *command],
            cwd=ROOT,
            env=env or self.env,
            input=input_text,
            text=True,
            capture_output=True,
            timeout=timeout,
        )

    def records(self) -> list[dict]:
        if not self.state.is_dir():
            return []
        records = []
        for path in sorted(self.state.glob("*.json")):
            try:
                records.append(json.loads(path.read_text()))
            except (OSError, json.JSONDecodeError):
                continue
        return records

    def assert_scratch_released(self):
        leftovers = [path for path in self.parent.iterdir() if path.name.startswith("run-")]
        self.assertEqual(leftovers, [], f"scratch roots remained: {leftovers}")
        self.assertEqual(self.records(), [], "scratch records remained")

    def integration_prerequisites(self):
        if systemd_ready():
            return
        if REQUIRE_INTEGRATION:
            self.fail("Linux user manager and unified cgroup prerequisites are unavailable")
        self.skipTest("Linux user manager and unified cgroup prerequisites are unavailable")

    def test_exit(self):
        self.integration_prerequisites()
        child_program = (
            "import json, os, stat, sys\n"
            "gotmp = os.environ.get('GOTMPDIR')\n"
            "root = os.path.dirname(gotmp) if gotmp else ''\n"
            "print(json.dumps({\n"
            "  'gotmpdir': gotmp, 'gocache': os.environ.get('GOCACHE'),\n"
            "  'mode': stat.S_IMODE(os.stat(gotmp).st_mode) if gotmp and os.path.isdir(gotmp) else None,\n"
            "  'stdin': sys.stdin.readline().strip(),\n"
            "  'marker': os.path.isfile(os.path.join(root, '.kandev-go-scratch-owner')),\n"
            "  'records': len([n for n in os.listdir(os.environ['KANDEV_GO_SCRATCH_STATE_DIR']) if n.endswith('.json')]),\n"
            "}))\n"
            "print('child-stderr', file=sys.stderr)\n"
        )
        result = self.run_scratch(
            [sys.executable, "-c", child_program], input_text="hello-go\n"
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        observed = json.loads(result.stdout.strip())
        self.assertEqual(observed["gocache"], str(self.cache))
        self.assertEqual(observed["stdin"], "hello-go")
        self.assertIn("child-stderr", result.stderr)
        self.assertTrue(observed["marker"])
        self.assertEqual(observed["records"], 1)
        self.assertIsNotNone(observed["gotmpdir"])
        self.assertTrue(observed["gotmpdir"].startswith(str(self.parent) + os.sep))
        self.assertEqual(observed["mode"], 0o700)
        self.assertNotIn("GOTMPDIR", self.env)
        self.assert_scratch_released()

        failing = self.run_scratch(["sh", "-c", "echo out; echo err >&2; exit 7"])
        self.assertEqual(failing.returncode, 7, failing.stdout + failing.stderr)
        self.assertEqual(failing.stdout.strip(), "out")
        self.assertEqual(failing.stderr.strip(), "err")
        self.assert_scratch_released()

        inner_literal = self.run_scratch(
            [sys.executable, "-c", "import sys; print(sys.argv[1])", "--inner-run"]
        )
        self.assertEqual(
            inner_literal.returncode, 0, inner_literal.stdout + inner_literal.stderr
        )
        self.assertEqual(inner_literal.stdout.strip(), "--inner-run")
        self.assert_scratch_released()

        passthrough_root = self.temp / "passthrough"
        passthrough_parent = passthrough_root / "parent"
        passthrough_state = passthrough_root / "state"
        custom_tmp = passthrough_root / "custom-tmp"
        custom_tmp.mkdir(parents=True)
        passthrough_env = dict(self.env)
        passthrough_env.update(
            {
                "KANDEV_GO_SCRATCH_PARENT": str(passthrough_parent),
                "KANDEV_GO_SCRATCH_STATE_DIR": str(passthrough_state),
                "GOTMPDIR": str(custom_tmp),
            }
        )
        passthrough = self.run_scratch(
            [sys.executable, "-c", "import os; print(os.environ.get('GOTMPDIR'))"],
            env=passthrough_env,
        )
        self.assertEqual(passthrough.returncode, 0, passthrough.stdout + passthrough.stderr)
        self.assertEqual(passthrough.stdout.strip(), str(custom_tmp))
        self.assertFalse(passthrough_parent.exists())
        self.assertFalse(passthrough_state.exists())

        fake_bin = self.temp / "fake-bin"
        fake_bin.mkdir()
        fake_systemctl = fake_bin / "systemctl"
        fake_systemctl.write_text("#!/bin/sh\nexit 1\n", encoding="utf-8")
        fake_systemctl.chmod(0o755)
        missing_root = self.temp / "missing-manager"
        missing_env = dict(self.env)
        missing_env.update(
            {
                "KANDEV_GO_SCRATCH_PARENT": str(missing_root / "parent"),
                "KANDEV_GO_SCRATCH_STATE_DIR": str(missing_root / "state"),
                "PATH": f"{fake_bin}{os.pathsep}{os.environ.get('PATH', '')}",
            }
        )
        missing = self.run_scratch(["true"], env=missing_env)
        self.assertNotEqual(missing.returncode, 0)
        self.assertIn("systemd user manager", missing.stderr)
        self.assertFalse(missing_root.exists())

    def start_abandoned(self, label: str) -> tuple[subprocess.Popen, dict, Path]:
        ready = self.temp / f"{label}.ready"
        existing_ids = {record["run_id"] for record in self.records()}
        env = dict(self.env)
        env.update(
            {
                "KANDEV_GO_SCRATCH_NOW": str(self.created_at),
                "READY_FILE": str(ready),
            }
        )
        process = subprocess.Popen(
            [sys.executable, str(SCRIPT), "--", "sh", "-c", 'echo ready > "$READY_FILE"; sleep 300'],
            cwd=ROOT,
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        self.processes.append(process)
        deadline = time.monotonic() + 8
        record = None
        while True:
            new_records = [
                item for item in self.records() if item.get("run_id") not in existing_ids
            ]
            if ready.exists() and len(new_records) == 1:
                record = new_records[0]
                break
            if len(new_records) > 1:
                self.fail(f"scope command created multiple records for {label}")
            if time.monotonic() >= deadline:
                self.fail(f"scope command did not start for {label}")
            time.sleep(0.05)
        self.scopes.append(record["scope"])
        deadline = time.monotonic() + 5
        while not read_cgroup_procs(record["cgroup"]):
            if time.monotonic() >= deadline:
                self.fail(f"scope cgroup has no active processes for {label}")
            time.sleep(0.05)
        return process, record, self.parent / record["root_name"]


    def test_registration_collision_preserves_existing_root(self):
        script = runpy.run_path(str(SCRIPT))
        globals_map = script["run_inner"].__globals__
        parent = self.temp / "collision-parent"
        state = self.temp / "collision-state"
        parent.mkdir(mode=0o700)
        state.mkdir(mode=0o700)
        run_id = "a" * 32
        root = parent / script["root_name"](run_id)
        root.mkdir(mode=0o700)
        sentinel = root / "preserve.txt"
        sentinel.write_text("preexisting", encoding="utf-8")
        globals_map["read_self_cgroup"] = lambda: "/" + script["scope_name"](run_id)
        args = types.SimpleNamespace(
            command=["true"],
            run_id=run_id,
            scratch_parent=str(parent),
            state_dir=str(state),
            cwd=None,
        )
        self.assertNotEqual(script["run_inner"](args), 0)
        self.assertTrue(sentinel.is_file(), "preexisting root contents were removed")
        self.assertEqual(sentinel.read_text(encoding="utf-8"), "preexisting")
        self.assertEqual(list(state.glob("*.json")), [])

    def test_same_device_mount_crossing_is_preserved(self):
        script = runpy.run_path(str(SCRIPT))
        globals_map = script["run_inner"].__globals__
        parent = self.temp / "mount-parent"
        state = self.temp / "mount-state"
        parent.mkdir(mode=0o700)
        state.mkdir(mode=0o700)
        run_id = "b" * 32
        root = parent / script["root_name"](run_id)
        root.mkdir(mode=0o700)
        work = root / "work"
        work.mkdir(mode=0o700)
        nested = work / "same-device-mount"
        nested.mkdir(mode=0o700)
        sentinel = nested / "keep.txt"
        sentinel.write_text("mounted-data", encoding="utf-8")
        boot_id = "test-boot"
        marker = script["marker_bytes"](run_id, boot_id)
        (root / script["MARKER_NAME"]).write_bytes(marker)
        parent_fd = os.open(parent, os.O_RDONLY | os.O_DIRECTORY)
        root_fd = os.open(
            root.name,
            os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW,
            dir_fd=parent_fd,
        )
        try:
            root_info = os.fstat(root_fd)
            real_mount = script["read_mount_id"](root_fd)
        finally:
            os.close(root_fd)
            os.close(parent_fd)
        record = {
            "version": script["RECORD_VERSION"],
            "run_id": run_id,
            "scope": script["scope_name"](run_id),
            "cgroup": "/user.slice/" + script["scope_name"](run_id),
            "boot_id": boot_id,
            "machine_id": "test-machine",
            "created_at": int(time.time()),
            "parent": str(parent),
            "root_name": root.name,
            "marker_name": script["MARKER_NAME"],
            "marker_digest": script["hashlib_marker_digest"](marker),
            "device": root_info.st_dev,
            "inode": root_info.st_ino,
            "work_inode": work.stat().st_ino,
            "mount_id": real_mount,
            "owner_uid": os.geteuid(),
        }
        state_fd = script["open_dir"](str(state), "state directory")
        try:
            script["write_record"](state_fd, record)
        finally:
            os.close(state_fd)
        original_mount = globals_map["read_mount_id"]
        mounted_inode = nested.stat().st_ino

        def different_mount(fd):
            value = original_mount(fd)
            if os.fstat(fd).st_ino == mounted_inode:
                return value + 1000
            return value

        old_parent = os.environ.get("KANDEV_GO_SCRATCH_PARENT")
        os.environ["KANDEV_GO_SCRATCH_PARENT"] = str(parent)
        globals_map["read_mount_id"] = different_mount
        state_fd = None
        try:
            state_fd = script["open_dir"](str(state), "state directory")
            self.assertFalse(script["remove_owned_record"](record, state_fd))
        finally:
            if state_fd is not None:
                os.close(state_fd)
            globals_map["read_mount_id"] = original_mount
            if old_parent is None:
                os.environ.pop("KANDEV_GO_SCRATCH_PARENT", None)
            else:
                os.environ["KANDEV_GO_SCRATCH_PARENT"] = old_parent
        self.assertEqual(sentinel.read_text(encoding="utf-8"), "mounted-data")
        self.assertTrue(root.is_dir())
        self.assertTrue((state / f"{run_id}.json").is_file())

    def test_load_record_rejects_deep_json(self):
        script = runpy.run_path(str(SCRIPT))
        nested = "[" * 1500 + "]" * 1500
        self.assertIsNone(script["load_record_text"](nested))

    def test_replaced_work_directory_is_preserved_and_marker_only_retry_finishes(self):
        script = runpy.run_path(str(SCRIPT))
        parent = self.temp / "work-identity-parent"
        state = self.temp / "work-identity-state"
        parent.mkdir(mode=0o700)
        state.mkdir(mode=0o700)
        run_id = "c" * 32
        boot_id = "test-boot"
        marker = script["marker_bytes"](run_id, boot_id)
        root = parent / script["root_name"](run_id)
        root.mkdir(mode=0o700)
        work = root / "work"
        work.mkdir(mode=0o700)
        (root / script["MARKER_NAME"]).write_bytes(marker)
        parent_fd = os.open(parent, os.O_RDONLY | os.O_DIRECTORY)
        root_fd = os.open(
            root.name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=parent_fd
        )
        try:
            root_info = os.fstat(root_fd)
            real_mount = script["read_mount_id"](root_fd)
        finally:
            os.close(root_fd)
            os.close(parent_fd)
        record = {
            "version": script["RECORD_VERSION"],
            "run_id": run_id,
            "scope": script["scope_name"](run_id),
            "cgroup": "/user.slice/" + script["scope_name"](run_id),
            "boot_id": boot_id,
            "machine_id": "test-machine",
            "created_at": int(time.time()),
            "parent": str(parent),
            "root_name": root.name,
            "marker_name": script["MARKER_NAME"],
            "marker_digest": script["hashlib_marker_digest"](marker),
            "device": root_info.st_dev,
            "inode": root_info.st_ino,
            "work_inode": work.stat().st_ino,
            "mount_id": real_mount,
            "owner_uid": os.geteuid(),
        }
        old_parent = os.environ.get("KANDEV_GO_SCRATCH_PARENT")
        os.environ["KANDEV_GO_SCRATCH_PARENT"] = str(parent)
        state_fd = script["open_dir"](str(state), "state directory")
        try:
            script["write_record"](state_fd, record)
            backup = self.temp / "original-work"
            work.rename(backup)
            work.mkdir(mode=0o700)
            sentinel = work / "replacement.txt"
            sentinel.write_text("replacement", encoding="utf-8")
            self.assertFalse(script["remove_owned_record"](record, state_fd))
            self.assertEqual(sentinel.read_text(encoding="utf-8"), "replacement")
            self.assertTrue(backup.is_dir())
            self.assertTrue((state / f"{run_id}.json").is_file())

            sentinel.unlink()
            work.rmdir()
            # Finish an interrupted removal: work is gone, root and marker still verify.
            self.assertTrue(script["remove_owned_record"](record, state_fd))
            self.assertFalse(root.exists())
            self.assertFalse((state / f"{run_id}.json").exists())
        finally:
            os.close(state_fd)
            if old_parent is None:
                os.environ.pop("KANDEV_GO_SCRATCH_PARENT", None)
            else:
                os.environ["KANDEV_GO_SCRATCH_PARENT"] = old_parent

    def test_live_descendant(self):
        self.integration_prerequisites()
        created_at = int(time.time())
        env = dict(self.env)
        env["KANDEV_GO_SCRATCH_NOW"] = str(created_at)
        activity = self.temp / "descendant-activity"
        child_program = (
            "import pathlib, signal, sys, time\n"
            "activity = pathlib.Path(sys.argv[1])\n"
            "def stop(*args):\n"
            "    activity.write_text('terminated')\n"
            "    sys.exit(0)\n"
            "signal.signal(signal.SIGTERM, stop)\n"
            "activity.write_text('started')\n"
            "time.sleep(3)\n"
            "activity.write_text('completed')\n"
        )
        parent_program = (
            "import pathlib, subprocess, sys, time\n"
            "activity = pathlib.Path(sys.argv[1])\n"
            "subprocess.Popen([sys.executable, '-c', sys.argv[2], str(activity)],\n"
            "    stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)\n"
            "for _ in range(100):\n"
            "    if activity.exists():\n"
            "        break\n"
            "    time.sleep(0.02)\n"
            "print('launched', flush=True)\n"
        )
        result = self.run_scratch(
            [sys.executable, "-c", parent_program, str(activity), child_program],
            env=env,
            timeout=30,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("launched", result.stdout)
        self.assertEqual(activity.read_text(encoding="utf-8"), "started")
        records = self.records()
        self.assertEqual(len(records), 1, "live descendant scratch was not retained")
        record = records[0]
        self.scopes.append(record["scope"])
        root = self.parent / record["root_name"]
        self.assertTrue(root.is_dir())
        deadline = time.monotonic() + 8
        while True:
            if activity.exists() and activity.read_text(encoding="utf-8") == "completed":
                break
            if time.monotonic() >= deadline:
                self.fail(
                    "descendant did not complete after parent exit: "
                    + (activity.read_text(encoding="utf-8") if activity.exists() else "missing")
                )
            time.sleep(0.05)
        deadline = time.monotonic() + 5
        while read_cgroup_procs(record["cgroup"]):
            if time.monotonic() >= deadline:
                self.fail("scope descendant cgroup did not become empty")
            time.sleep(0.05)
        old_now = created_at + 24 * 60 * 60 + 60
        reclaimed = self.run_scratch(
            ["true"], env=dict(self.env, KANDEV_GO_SCRATCH_NOW=str(old_now))
        )
        self.assertEqual(reclaimed.returncode, 0, reclaimed.stdout + reclaimed.stderr)
        self.assertNotIn(record["run_id"], [r["run_id"] for r in self.records()])
        self.assertFalse(root.exists())
        self.assert_scratch_released()

    def test_orphan(self):
        self.integration_prerequisites()
        self.created_at = int(time.time())
        old_now = str(self.created_at + 24 * 60 * 60 + 60)
        unrelated = self.parent / "unrelated-sentinel"
        unrelated.mkdir(parents=True, mode=0o700)
        (unrelated / "keep.txt").write_text("unrelated", encoding="utf-8")
        unregistered = self.parent / ("run-" + "ab" * 16)
        unregistered.mkdir(mode=0o700)
        (unregistered / "sentinel.txt").write_text("unregistered", encoding="utf-8")
        self.parent.chmod(0o700)

        process, record, root = self.start_abandoned("active")
        process.kill()
        process.wait(timeout=5)
        self.assertIn(record["run_id"], [r["run_id"] for r in self.records()])
        active_sentinel = root / "work" / "active-sentinel"
        active_sentinel.parent.mkdir(exist_ok=True)
        active_sentinel.write_text("active", encoding="utf-8")

        idempotent_env = dict(self.env, KANDEV_GO_SCRATCH_NOW=old_now)
        active_skip = self.run_scratch(["true"], env=idempotent_env)
        self.assertEqual(active_skip.returncode, 0, active_skip.stdout + active_skip.stderr)
        self.assertIn(record["run_id"], [r["run_id"] for r in self.records()])
        self.assertEqual(active_sentinel.read_text(encoding="utf-8"), "active")
        self.assertEqual((unrelated / "keep.txt").read_text(encoding="utf-8"), "unrelated")
        self.assertEqual((unregistered / "sentinel.txt").read_text(encoding="utf-8"), "unregistered")

        fake_bin = self.temp / "fake-bin"
        fake_bin.mkdir(exist_ok=True)
        fake_systemctl = fake_bin / "systemctl"
        fake_systemctl.write_text("#!/bin/sh\nexit 1\n", encoding="utf-8")
        fake_systemctl.chmod(0o755)
        missing_env = dict(idempotent_env)
        missing_env["PATH"] = f"{fake_bin}{os.pathsep}{os.environ.get('PATH', '')}"
        missing = self.run_scratch(["true"], env=missing_env)
        self.assertNotEqual(missing.returncode, 0)
        self.assertIn("systemd user manager", missing.stderr)
        self.assertIn(record["run_id"], [r["run_id"] for r in self.records()])
        self.assertTrue(active_sentinel.exists())

        subprocess.run(
            ["systemctl", "--user", "stop", record["scope"]],
            text=True,
            capture_output=True,
            check=False,
        )
        deadline = time.monotonic() + 5
        while read_cgroup_procs(record["cgroup"]):
            if time.monotonic() >= deadline:
                self.fail("scope descendant did not shut down")
            time.sleep(0.05)
        reclaimed = self.run_scratch(["true"], env=idempotent_env)
        self.assertEqual(reclaimed.returncode, 0, reclaimed.stdout + reclaimed.stderr)
        self.assertNotIn(record["run_id"], [r["run_id"] for r in self.records()])
        self.assertFalse(root.exists())
        self.assertEqual((unrelated / "keep.txt").read_text(encoding="utf-8"), "unrelated")
        self.assertEqual((unregistered / "sentinel.txt").read_text(encoding="utf-8"), "unregistered")

        replaced_process, replaced_record, replaced_root = self.start_abandoned("replaced")
        replaced_process.kill()
        replaced_process.wait(timeout=5)
        subprocess.run(
            ["systemctl", "--user", "stop", replaced_record["scope"]],
            text=True,
            capture_output=True,
            check=False,
        )
        deadline = time.monotonic() + 5
        while read_cgroup_procs(replaced_record["cgroup"]):
            if time.monotonic() >= deadline:
                self.fail("replaced scope did not terminate")
            time.sleep(0.05)
        backup = self.temp / "replaced-backup"
        replaced_root.rename(backup)
        replaced_root.mkdir(mode=0o700)
        (replaced_root / "work").mkdir(mode=0o700)
        shutil.copy2(backup / ".kandev-go-scratch-owner", replaced_root / ".kandev-go-scratch-owner")
        replaced_sentinel = replaced_root / "work" / "replaced-sentinel"
        replaced_sentinel.write_text("replaced", encoding="utf-8")

        redirected_process, redirected_record, redirected_root = self.start_abandoned("redirected")
        redirected_process.kill()
        redirected_process.wait(timeout=5)
        subprocess.run(
            ["systemctl", "--user", "stop", redirected_record["scope"]],
            text=True,
            capture_output=True,
            check=False,
        )
        deadline = time.monotonic() + 5
        while read_cgroup_procs(redirected_record["cgroup"]):
            if time.monotonic() >= deadline:
                self.fail("redirected scope did not terminate")
            time.sleep(0.05)
        redirected_backup = self.temp / "redirected-backup"
        redirected_root.rename(redirected_backup)
        external = self.temp / "external-target"
        external.mkdir()
        external_sentinel = external / "external-sentinel"
        external_sentinel.write_text("external", encoding="utf-8")
        redirected_root.symlink_to(external, target_is_directory=True)

        protected = self.run_scratch(["true"], env=idempotent_env)
        self.assertEqual(protected.returncode, 0, protected.stdout + protected.stderr)
        protected_ids = {item["run_id"] for item in self.records()}
        self.assertIn(replaced_record["run_id"], protected_ids)
        self.assertIn(redirected_record["run_id"], protected_ids)
        self.assertEqual(replaced_sentinel.read_text(encoding="utf-8"), "replaced")
        self.assertEqual(external_sentinel.read_text(encoding="utf-8"), "external")
        self.assertEqual((backup / "work").exists() or backup.is_dir(), True)
        self.assertTrue(redirected_root.is_symlink())
        self.assertTrue(redirected_backup.is_dir())
        self.assertEqual((unrelated / "keep.txt").read_text(encoding="utf-8"), "unrelated")
        self.assertEqual((unregistered / "sentinel.txt").read_text(encoding="utf-8"), "unregistered")


if __name__ == "__main__":
    argv = [argument for argument in sys.argv if argument != "--integration"]
    unittest.main(argv=argv)
