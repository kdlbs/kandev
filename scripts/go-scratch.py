#!/usr/bin/env python3
"""Run a repository Go command with opt-in owned scratch on Linux.

The command runs in a transient user-systemd scope. Only the child receives a
private GOTMPDIR; GOCACHE and all other environment values are unchanged. A
subsequent opt-in run reclaims only abandoned scratch with proven ownership and
an inactive scope after 24 hours. Shared temporary directories are never
scanned and existing GOTMPDIR values pass through unmanaged.
"""

from __future__ import annotations

import argparse
import fcntl
import hashlib
import json
import os
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

RUN_ID_PATTERN = re.compile(r"^[0-9a-f]{32}$")
MARKER_NAME = ".kandev-go-scratch-owner"
MARKER_VERSION = "kandev-go-scratch-v1"
RECORD_VERSION = 1
AGE_SECONDS = 24 * 60 * 60
JANITOR_LIMIT = 100
CURSOR_FILE = ".janitor-cursor"
LOCK_FILE = ".janitor.lock"
SCOPE_PREFIX = "kandev-go-scratch-"
CGROUP_ROOT = "/sys/fs/cgroup"
O_NOFOLLOW = getattr(os, "O_NOFOLLOW", 0)
O_DIRECTORY = getattr(os, "O_DIRECTORY", 0)
O_CLOEXEC = getattr(os, "O_CLOEXEC", 0)
SCOPE_QUERY_TIMEOUT = 2.0
PREREQUISITE_TIMEOUT = 5.0


class ScratchError(RuntimeError):
    """Raised for a visible prerequisite, configuration or ownership failure."""


def uid() -> int:
    return os.geteuid()


def parent_path() -> str:
    override = os.environ.get("KANDEV_GO_SCRATCH_PARENT")
    if override:
        return os.path.abspath(override)
    return os.path.join(tempfile.gettempdir(), f"kandev-go-scratch-{uid()}")


def state_dir_path() -> str:
    override = os.environ.get("KANDEV_GO_SCRATCH_STATE_DIR")
    if override:
        return os.path.abspath(override)
    base = os.environ.get("XDG_STATE_HOME") or os.path.join(
        os.path.expanduser("~"), ".local", "state"
    )
    return os.path.join(base, "kandev", "go-scratch")


def current_time() -> int:
    override = os.environ.get("KANDEV_GO_SCRATCH_NOW")
    if override:
        try:
            return int(override)
        except ValueError as error:
            raise ScratchError("invalid KANDEV_GO_SCRATCH_NOW value") from error
    return int(time.time())


def read_text_file(path: str) -> str | None:
    try:
        return Path(path).read_text(encoding="utf-8").strip()
    except OSError:
        return None


def current_boot_id() -> str | None:
    value = read_text_file("/proc/sys/kernel/random/boot_id")
    return value or None


def current_machine_id() -> str | None:
    for path in ("/etc/machine-id", "/var/lib/dbus/machine-id"):
        value = read_text_file(path)
        if value:
            return value
    return None


def marker_bytes(run_id: str, boot_id: str) -> bytes:
    return f"{MARKER_VERSION}\n{run_id}\n{boot_id}\n".encode("utf-8")


def scope_name(run_id: str) -> str:
    return f"{SCOPE_PREFIX}{run_id}.scope"


def root_name(run_id: str) -> str:
    return f"run-{run_id}"


def check_private_dir(path: str, label: str) -> None:
    try:
        info = os.lstat(path)
    except FileNotFoundError as error:
        raise ScratchError(f"{label} does not exist: {path}") from error
    if os.path.islink(path) or not os.path.isdir(path):
        raise ScratchError(f"{label} must be a real directory: {path}")
    if info.st_uid != uid():
        raise ScratchError(f"{label} must be owned by the current user: {path}")
    if info.st_mode & 0o077:
        raise ScratchError(f"{label} must be owner-only (0700): {path}")


def ensure_private_dir(path: str, label: str) -> None:
    if os.path.lexists(path):
        check_private_dir(path, label)
        return
    parent = os.path.dirname(path)
    if parent and not os.path.isdir(parent):
        ensure_state_ancestors(parent)
    os.mkdir(path, 0o700)
    os.chmod(path, 0o700)
    check_private_dir(path, label)


def ensure_state_ancestors(path: str) -> None:
    missing: list[str] = []
    current = path
    while current and not os.path.lexists(current):
        missing.append(current)
        next_parent = os.path.dirname(current)
        if next_parent == current:
            break
        current = next_parent
    for directory in reversed(missing):
        os.mkdir(directory, 0o700)
        os.chmod(directory, 0o700)


def open_dir(path: str, label: str) -> int:
    try:
        fd = os.open(path, os.O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC)
    except OSError as error:
        raise ScratchError(f"unable to open {label}: {error.strerror or error}") from error
    info = os.fstat(fd)
    if info.st_uid != uid():
        os.close(fd)
        raise ScratchError(f"{label} must be owned by the current user")
    if info.st_mode & 0o077:
        os.close(fd)
        raise ScratchError(f"{label} must be owner-only (0700)")
    return fd


def ensure_separate_dirs(scratch_parent: str, state_dir: str) -> None:
    if scratch_parent == state_dir:
        raise ScratchError("scratch parent and state directory must be separate")
    if os.path.commonpath([scratch_parent, state_dir]) in (scratch_parent, state_dir):
        raise ScratchError("scratch parent and state directory must not contain each other")


def have_user_manager() -> tuple[str, str]:
    if not sys.platform.startswith("linux"):
        raise ScratchError("go-scratch requires Linux with a user systemd manager")
    if not os.path.exists(os.path.join(CGROUP_ROOT, "cgroup.controllers")):
        raise ScratchError("go-scratch requires unified cgroups (cgroup v2)")
    cgroup_self = read_text_file("/proc/self/cgroup") or ""
    if not any(line.startswith("0::") for line in cgroup_self.splitlines()):
        raise ScratchError("go-scratch requires a unified cgroup v2 process membership")
    systemd_run = shutil.which("systemd-run")
    systemctl = shutil.which("systemctl")
    if not systemd_run or not systemctl:
        raise ScratchError("go-scratch requires systemd-run and systemctl")
    try:
        probe = subprocess.run(
            [systemctl, "--user", "show", "-p", "Version", "--value"],
            text=True,
            capture_output=True,
            check=False,
            timeout=PREREQUISITE_TIMEOUT,
        )
    except (OSError, subprocess.TimeoutExpired):
        raise ScratchError("go-scratch requires a reachable systemd user manager") from None
    if probe.returncode != 0 or not probe.stdout.strip():
        raise ScratchError("go-scratch requires a reachable systemd user manager")
    return systemd_run, systemctl


def read_boot_id_or_fail() -> str:
    boot_id = current_boot_id()
    if not boot_id:
        raise ScratchError("unable to read the host boot ID")
    return boot_id


def read_self_cgroup() -> str:
    contents = read_text_file("/proc/self/cgroup") or ""
    for line in contents.splitlines():
        if line.startswith("0::"):
            path = line[3:].strip()
            if path.startswith("/"):
                return path
    raise ScratchError("unable to determine the scope cgroup membership")


def normalize_status(returncode: int) -> int:
    if returncode < 0:
        return 128 + (-returncode)
    return returncode


def run_passthrough(command: list[str]) -> int:
    try:
        return normalize_status(subprocess.run(command, check=False).returncode)
    except OSError as error:
        print(f"go-scratch: unable to run command: {error}", file=sys.stderr)
        return 127


def write_all(fd: int, payload: bytes) -> None:
    view = memoryview(payload)
    while view:
        written = os.write(fd, view)
        if written <= 0:
            raise OSError("short write")
        view = view[written:]


def write_record(state_fd: int, record: dict) -> None:
    run_id = record["run_id"]
    temporary = f".{run_id}.json.tmp"
    final = f"{run_id}.json"
    payload = (json.dumps(record, sort_keys=True, separators=(",", ":")) + "\n").encode()
    try:
        fd = os.open(
            temporary,
            os.O_WRONLY | os.O_CREAT | os.O_EXCL | O_NOFOLLOW | O_CLOEXEC,
            0o600,
            dir_fd=state_fd,
        )
        try:
            write_all(fd, payload)
            os.fsync(fd)
        finally:
            os.close(fd)
        os.replace(temporary, final, src_dir_fd=state_fd, dst_dir_fd=state_fd)
        os.fsync(state_fd)
    except OSError:
        try:
            os.unlink(temporary, dir_fd=state_fd)
        except OSError:
            pass
        raise


def load_record_text(raw: str) -> dict | None:
    try:
        data = json.loads(raw)
    except (json.JSONDecodeError, RecursionError):
        return None
    if not isinstance(data, dict) or data.get("version") != RECORD_VERSION:
        return None
    required_strings = (
        "run_id",
        "scope",
        "cgroup",
        "boot_id",
        "machine_id",
        "parent",
        "root_name",
        "marker_digest",
    )
    if any(not isinstance(data.get(field), str) or not data[field] for field in required_strings):
        if not isinstance(data.get("machine_id"), str):
            return None
        return None
    for field in ("created_at", "device", "inode", "work_inode", "mount_id", "owner_uid"):
        if type(data.get(field)) is not int:
            return None
    if not RUN_ID_PATTERN.fullmatch(data["run_id"]):
        return None
    if data["scope"] != scope_name(data["run_id"]):
        return None
    if data["root_name"] != root_name(data["run_id"]):
        return None
    if not data["cgroup"].startswith("/") or data["cgroup"].split("/")[-1] != data["scope"]:
        return None
    if any(part in ("", ".", "..") for part in data["cgroup"].split("/")[1:]):
        return None
    if not os.path.isabs(data["parent"]):
        return None
    if data["owner_uid"] != uid():
        return None
    return data


def read_record_from_fd(state_fd: int, name: str) -> dict | None:
    try:
        info = os.lstat(name, dir_fd=state_fd)
    except OSError:
        return None
    if (info.st_mode & 0o170000) != 0o100000:
        return None
    try:
        fd = os.open(name, os.O_RDONLY | O_NOFOLLOW | O_CLOEXEC, dir_fd=state_fd)
    except OSError:
        return None
    try:
        chunks = []
        while True:
            chunk = os.read(fd, 65536)
            if not chunk:
                break
            chunks.append(chunk)
            if sum(len(item) for item in chunks) > 65536:
                return None
        return load_record_text(b"".join(chunks).decode("utf-8"))
    except (OSError, UnicodeDecodeError):
        return None
    finally:
        os.close(fd)


def cgroup_directory(cgroup: str) -> str | None:
    if not cgroup.startswith("/"):
        return None
    parts = cgroup.strip("/").split("/")
    if not parts or any(part in ("", ".", "..") for part in parts):
        return None
    path = os.path.join(CGROUP_ROOT, *parts)
    resolved_root = os.path.realpath(CGROUP_ROOT)
    resolved_path = os.path.realpath(path)
    if not (resolved_path == resolved_root or resolved_path.startswith(resolved_root + os.sep)):
        return None
    return resolved_path


def cgroup_is_empty(cgroup: str) -> bool:
    path = cgroup_directory(cgroup)
    if path is None:
        return False
    if not os.path.exists(path):
        return True
    try:
        procs = Path(path, "cgroup.procs").read_text(encoding="utf-8").strip()
    except OSError:
        return False
    if procs:
        return False
    try:
        for entry in os.scandir(path):
            if entry.is_dir(follow_symlinks=False):
                return False
    except OSError:
        return False
    return True


def scope_properties(
    systemctl: str, scope: str, timeout: float | None = SCOPE_QUERY_TIMEOUT
) -> dict[str, str] | None:
    try:
        result = subprocess.run(
            [
                systemctl,
                "--user",
                "show",
                "--no-pager",
                "--property=LoadState,ActiveState,SubState,TasksCurrent,ControlGroup",
                scope,
            ],
            text=True,
            capture_output=True,
            check=False,
            timeout=timeout,
        )
    except (OSError, subprocess.TimeoutExpired):
        return None
    if result.returncode != 0:
        return None
    properties: dict[str, str] = {}
    for line in result.stdout.splitlines():
        if "=" in line:
            key, value = line.split("=", 1)
            properties[key] = value.strip()
    return properties or None


def scope_terminated(
    systemctl: str, scope: str, cgroup: str | None, timeout: float | None = SCOPE_QUERY_TIMEOUT
) -> bool:
    properties = scope_properties(systemctl, scope, timeout)
    if properties is None:
        return False
    load_state = properties.get("LoadState", "")
    active_state = properties.get("ActiveState", "")
    tasks = properties.get("TasksCurrent", "")
    if load_state != "not-found" and active_state not in ("inactive", "failed"):
        return False
    if tasks.isdigit() and int(tasks) > 0:
        return False
    control_group = properties.get("ControlGroup", "")
    for path in (control_group, cgroup):
        if path and not cgroup_is_empty(path):
            return False
    return True


def wait_for_scope_termination(
    systemctl: str, scope: str, cgroup: str | None, timeout: float = 1.0
) -> bool:
    deadline = time.monotonic() + timeout
    while True:
        remaining = max(0.05, deadline - time.monotonic())
        if scope_terminated(systemctl, scope, cgroup, timeout=remaining):
            return True
        if time.monotonic() >= deadline:
            return False
        time.sleep(0.05)


def read_mount_id(fd: int) -> int:
    path = f"/proc/self/fdinfo/{fd}"
    try:
        contents = Path(path).read_text(encoding="utf-8")
    except OSError as error:
        raise ScratchError("unable to read scratch mount identity") from error
    for line in contents.splitlines():
        if line.startswith("mnt_id:"):
            value = line.split(":", 1)[1].strip()
            try:
                return int(value)
            except ValueError:
                break
    raise ScratchError("scratch mount identity is unavailable")


def same_file_identity(left: os.stat_result, right: os.stat_result) -> bool:
    return (
        left.st_dev == right.st_dev
        and left.st_ino == right.st_ino
        and (left.st_mode & 0o170000) == (right.st_mode & 0o170000)
        and left.st_uid == right.st_uid
    )


def verify_mount(fd: int, device: int, mount_id: int, label: str) -> os.stat_result:
    info = os.fstat(fd)
    if info.st_dev != device or info.st_uid != uid():
        raise ScratchError(f"{label} crosses an ownership or device boundary")
    if read_mount_id(fd) != mount_id:
        raise ScratchError(f"{label} crosses a mount boundary")
    return info


def inspect_work_tree(dir_fd: int, device: int, mount_id: int, depth: int) -> None:
    if depth > 64:
        raise ScratchError("scratch work subtree exceeds the depth limit")
    try:
        dir_info = verify_mount(dir_fd, device, mount_id, "scratch work directory")
    except ScratchError:
        raise
    if (dir_info.st_mode & 0o170000) != 0o040000:
        raise ScratchError("scratch work directory changed identity")
    try:
        names = os.listdir(dir_fd)
    except OSError as error:
        raise ScratchError("unable to read scratch work directory") from error
    for name in names:
        try:
            before = os.lstat(name, dir_fd=dir_fd)
        except OSError as error:
            raise ScratchError("unable to inspect scratch work entry") from error
        mode = before.st_mode & 0o170000
        if mode == 0o120000:
            raise ScratchError("scratch work subtree contains a symlink")
        if before.st_dev != device or before.st_uid != uid():
            raise ScratchError("scratch work subtree crosses an ownership or device boundary")
        if mode == 0o040000:
            child = os.open(name, os.O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC, dir_fd=dir_fd)
            try:
                child_info = verify_mount(child, device, mount_id, "scratch work directory")
                if not same_file_identity(before, child_info):
                    raise ScratchError("scratch work directory changed identity")
                inspect_work_tree(child, device, mount_id, depth + 1)
            finally:
                os.close(child)
        elif mode == 0o100000:
            child = os.open(name, os.O_RDONLY | O_NOFOLLOW | O_CLOEXEC, dir_fd=dir_fd)
            try:
                child_info = verify_mount(child, device, mount_id, "scratch work file")
                if not same_file_identity(before, child_info):
                    raise ScratchError("scratch work file changed identity")
            finally:
                os.close(child)
        else:
            raise ScratchError("scratch work subtree contains an unexpected entry type")


def remove_work_tree(
    dir_fd: int, expected: os.stat_result, device: int, mount_id: int, depth: int
) -> None:
    if depth > 64:
        raise ScratchError("scratch work subtree exceeds the depth limit")
    current = verify_mount(dir_fd, device, mount_id, "scratch work directory")
    if not same_file_identity(expected, current) or (current.st_mode & 0o170000) != 0o040000:
        raise ScratchError("scratch work directory changed identity")
    for name in os.listdir(dir_fd):
        before = os.lstat(name, dir_fd=dir_fd)
        mode = before.st_mode & 0o170000
        if mode == 0o040000:
            child = os.open(name, os.O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC, dir_fd=dir_fd)
            try:
                child_info = verify_mount(child, device, mount_id, "scratch work directory")
                if not same_file_identity(before, child_info):
                    raise ScratchError("scratch work directory changed identity")
                remove_work_tree(child, child_info, device, mount_id, depth + 1)
                current_info = verify_mount(child, device, mount_id, "scratch work directory")
                if not same_file_identity(child_info, current_info):
                    raise ScratchError("scratch work directory changed before removal")
                entry = os.lstat(name, dir_fd=dir_fd)
                if not same_file_identity(child_info, entry) or entry.st_dev != device or entry.st_uid != uid():
                    raise ScratchError("scratch work directory changed before removal")
                os.rmdir(name, dir_fd=dir_fd)
            finally:
                os.close(child)
        elif mode == 0o100000:
            child = os.open(name, os.O_RDONLY | O_NOFOLLOW | O_CLOEXEC, dir_fd=dir_fd)
            try:
                child_info = verify_mount(child, device, mount_id, "scratch work file")
                if not same_file_identity(before, child_info):
                    raise ScratchError("scratch work file changed identity")
                entry = os.lstat(name, dir_fd=dir_fd)
                if not same_file_identity(child_info, entry) or entry.st_dev != device or entry.st_uid != uid():
                    raise ScratchError("scratch work file changed before removal")
                os.unlink(name, dir_fd=dir_fd)
            finally:
                os.close(child)
        else:
            raise ScratchError("scratch work subtree changed before removal")


def validate_marker_fd(fd: int, expected: bytes) -> os.stat_result:
    info = os.fstat(fd)
    if (info.st_mode & 0o170000) != 0o100000 or info.st_uid != uid():
        raise ScratchError("scratch marker has unexpected ownership or type")
    contents = b""
    while True:
        chunk = os.read(fd, 4096)
        if not chunk:
            break
        contents += chunk
        if len(contents) > 4096:
            raise ScratchError("scratch marker is oversized")
    if contents != expected:
        raise ScratchError("scratch marker does not match the record")
    return info


def read_marker(
    root_fd: int, expected: bytes, device: int, mount_id: int
) -> None:
    try:
        fd = os.open(MARKER_NAME, os.O_RDONLY | O_NOFOLLOW | O_CLOEXEC, dir_fd=root_fd)
    except OSError as error:
        raise ScratchError("scratch marker is unavailable") from error
    try:
        verify_mount(fd, device, mount_id, "scratch marker")
        validate_marker_fd(fd, expected)
    finally:
        os.close(fd)


def remove_marker(
    root_fd: int, expected: bytes, device: int, mount_id: int
) -> None:
    try:
        fd = os.open(MARKER_NAME, os.O_RDONLY | O_NOFOLLOW | O_CLOEXEC, dir_fd=root_fd)
    except OSError as error:
        raise ScratchError("scratch marker is unavailable") from error
    try:
        verify_mount(fd, device, mount_id, "scratch marker")
        marker_info = validate_marker_fd(fd, expected)
        entry = os.lstat(MARKER_NAME, dir_fd=root_fd)
        if (
            not same_file_identity(marker_info, entry)
            or entry.st_dev != device
            or entry.st_uid != uid()
        ):
            raise ScratchError("scratch marker changed before removal")
        os.unlink(MARKER_NAME, dir_fd=root_fd)
    finally:
        os.close(fd)


def validate_owned_root(
    parent_fd: int, record: dict, expected_marker: bytes
) -> tuple[int, int, os.stat_result, os.stat_result]:
    root_fd = os.open(
        record["root_name"],
        os.O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC,
        dir_fd=parent_fd,
    )
    work_fd = None
    try:
        root_info = verify_mount(root_fd, record["device"], record["mount_id"], "scratch root")
        if root_info.st_ino != record["inode"]:
            raise ScratchError("scratch root identity does not match the record")
        if root_info.st_uid != uid() or root_info.st_mode & 0o077:
            raise ScratchError("scratch root ownership or mode changed")
        names = sorted(os.listdir(root_fd))
        marker_only = sorted([MARKER_NAME])
        marker_and_work = sorted([MARKER_NAME, "work"])
        if names not in (marker_only, marker_and_work):
            raise ScratchError("scratch root contains unexpected entries")
        read_marker(root_fd, expected_marker, record["device"], record["mount_id"])
        if names == marker_only:
            return root_fd, None, root_info, None
        work_fd = os.open("work", os.O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC, dir_fd=root_fd)
        work_info = verify_mount(
            work_fd, record["device"], record["mount_id"], "scratch work directory"
        )
        if (work_info.st_mode & 0o170000) != 0o040000 or work_info.st_mode & 0o077:
            raise ScratchError("scratch work directory ownership or mode changed")
        if work_info.st_ino != record.get("work_inode"):
            raise ScratchError("scratch work directory identity does not match the record")
        inspect_work_tree(work_fd, record["device"], record["mount_id"], 0)
        return root_fd, work_fd, root_info, work_info
    except:
        if work_fd is not None:
            os.close(work_fd)
        os.close(root_fd)
        raise


def remove_record_file(state_fd: int, name: str) -> None:
    info = os.lstat(name, dir_fd=state_fd)
    if (info.st_mode & 0o170000) != 0o100000:
        raise ScratchError("state record is not a regular file")
    os.unlink(name, dir_fd=state_fd)


def remove_owned_record(record: dict, state_fd: int) -> bool:
    expected_parent = os.path.abspath(record.get("parent", ""))
    if expected_parent != parent_path():
        return False
    run_id = record.get("run_id", "")
    if not RUN_ID_PATTERN.fullmatch(run_id):
        return False
    parent_fd = None
    root_fd = None
    work_fd = None
    try:
        parent_fd = open_dir(expected_parent, "scratch parent")
        parent_info = os.fstat(parent_fd)
        if (
            parent_info.st_dev != record["device"]
            or read_mount_id(parent_fd) != record["mount_id"]
        ):
            return False
        expected_marker = marker_bytes(run_id, record["boot_id"])
        if hashlib_marker_digest(expected_marker) != record.get("marker_digest"):
            return False
        try:
            root_entry = os.lstat(record["root_name"], dir_fd=parent_fd)
        except FileNotFoundError:
            remove_record_file(state_fd, f"{run_id}.json")
            return True
        root_fd, work_fd, root_info, work_info = validate_owned_root(
            parent_fd, record, expected_marker
        )
        if not same_file_identity(root_entry, root_info):
            return False
        if work_fd is not None:
            remove_work_tree(work_fd, work_info, record["device"], record["mount_id"], 0)
            work_entry = os.lstat("work", dir_fd=root_fd)
            if (
                not same_file_identity(work_info, work_entry)
                or work_entry.st_dev != record["device"]
                or work_entry.st_uid != uid()
            ):
                return False
            os.rmdir("work", dir_fd=root_fd)
            os.close(work_fd)
            work_fd = None
        if os.listdir(root_fd) != [MARKER_NAME]:
            return False
        remove_marker(root_fd, expected_marker, record["device"], record["mount_id"])
        current_root = verify_mount(
            root_fd, record["device"], record["mount_id"], "scratch root"
        )
        if not same_file_identity(root_info, current_root) or current_root.st_ino != record["inode"]:
            return False
        parent_entry = os.lstat(record["root_name"], dir_fd=parent_fd)
        if (
            not same_file_identity(root_info, parent_entry)
            or parent_entry.st_dev != record["device"]
            or parent_entry.st_uid != uid()
        ):
            return False
        os.rmdir(record["root_name"], dir_fd=parent_fd)
        remove_record_file(state_fd, f"{run_id}.json")
        return True
    except (OSError, ScratchError):
        return False
    finally:
        if work_fd is not None:
            os.close(work_fd)
        if root_fd is not None:
            os.close(root_fd)
        if parent_fd is not None:
            os.close(parent_fd)


def hashlib_marker_digest(marker: bytes) -> str:
    return hashlib.sha256(marker).hexdigest()


def release_own_scratch(run_id: str, state_dir: str) -> bool:
    state_fd = open_dir(state_dir, "state directory")
    try:
        record = read_record_from_fd(state_fd, f"{run_id}.json")
        if record is None:
            return False
        return remove_owned_record(record, state_fd)
    finally:
        os.close(state_fd)


def record_age_allows_reclaim(record: dict, now: int) -> bool:
    created_at = record.get("created_at")
    if type(created_at) is not int:
        return False
    return now - created_at >= AGE_SECONDS


def boot_evidence_allows_reclaim(systemctl: str, record: dict) -> bool:
    current_boot = current_boot_id()
    current_machine = current_machine_id()
    if not current_boot or not current_machine:
        return False
    if record.get("machine_id") != current_machine:
        return False
    if record.get("boot_id") == current_boot:
        return scope_terminated(systemctl, record["scope"], record["cgroup"])
    return True


def state_entries(state_fd: int) -> list[tuple[str, dict | None, tuple]]:
    entries: list[tuple[str, dict | None, tuple]] = []
    for name in os.listdir(state_fd):
        if not name.endswith(".json"):
            continue
        record = read_record_from_fd(state_fd, name)
        if record is not None:
            key = (record["created_at"], record["run_id"])
        else:
            try:
                info = os.lstat(name, dir_fd=state_fd)
                key = (int(info.st_mtime), name)
            except OSError:
                key = (0, name)
        entries.append((name, record, key))
    entries.sort(key=lambda item: item[2])
    return entries


def read_cursor(state_fd: int) -> tuple[int, str] | None:
    try:
        fd = os.open(CURSOR_FILE, os.O_RDONLY | O_NOFOLLOW | O_CLOEXEC, dir_fd=state_fd)
    except OSError:
        return None
    try:
        raw = os.read(fd, 4096).decode("utf-8", "replace").strip()
    except OSError:
        return None
    finally:
        os.close(fd)
    if not raw:
        return None
    parts = raw.split(" ", 1)
    if len(parts) != 2:
        return None
    try:
        return int(parts[0]), parts[1]
    except ValueError:
        return None


def write_cursor(state_fd: int, key: tuple[int, str]) -> None:
    temporary = f".{CURSOR_FILE}.tmp"
    try:
        fd = os.open(
            temporary,
            os.O_WRONLY | os.O_CREAT | os.O_TRUNC | O_NOFOLLOW | O_CLOEXEC,
            0o600,
            dir_fd=state_fd,
        )
        try:
            write_all(fd, f"{key[0]} {key[1]}\n".encode("utf-8"))
            os.fsync(fd)
        finally:
            os.close(fd)
        os.replace(temporary, CURSOR_FILE, src_dir_fd=state_fd, dst_dir_fd=state_fd)
        os.fsync(state_fd)
    except OSError:
        try:
            os.unlink(temporary, dir_fd=state_fd)
        except OSError:
            pass


def janitor_turn(systemctl: str, now: int) -> None:
    state_dir = state_dir_path()
    if not os.path.isdir(state_dir):
        return
    state_fd = open_dir(state_dir, "state directory")
    lock_fd = None
    try:
        lock_fd = os.open(
            LOCK_FILE,
            os.O_RDWR | os.O_CREAT | O_NOFOLLOW | O_CLOEXEC,
            0o600,
            dir_fd=state_fd,
        )
        fcntl.flock(lock_fd, fcntl.LOCK_EX)
        entries = [
            item
            for item in state_entries(state_fd)
            if item[1] is None or item[0] == f"{item[1]['run_id']}.json"
        ]
        if not entries:
            return
        cursor = read_cursor(state_fd)
        start = 0
        if cursor is not None:
            for index, (_, _, key) in enumerate(entries):
                if key > cursor:
                    start = index
                    break
            else:
                start = 0
        selected = []
        for offset in range(min(JANITOR_LIMIT, len(entries))):
            selected.append(entries[(start + offset) % len(entries)])
        last_key = None
        for name, record, key in selected:
            last_key = key
            if record is None:
                continue
            expected_state_name = f"{record['run_id']}.json"
            if name != expected_state_name:
                continue
            if not record_age_allows_reclaim(record, now):
                continue
            if not boot_evidence_allows_reclaim(systemctl, record):
                continue
            remove_owned_record(record, state_fd)
        if last_key is not None:
            write_cursor(state_fd, last_key)
    finally:
        if lock_fd is not None:
            try:
                fcntl.flock(lock_fd, fcntl.LOCK_UN)
            except OSError:
                pass
            os.close(lock_fd)
        os.close(state_fd)


def prepare_managed_dirs() -> tuple[str, str, str, str]:
    systemd_run, systemctl = have_user_manager()
    scratch_parent = parent_path()
    state_dir = state_dir_path()
    ensure_separate_dirs(scratch_parent, state_dir)
    ensure_private_dir(scratch_parent, "scratch parent")
    ensure_private_dir(state_dir, "state directory")
    return systemd_run, systemctl, scratch_parent, state_dir


def run_inner(args: argparse.Namespace) -> int:
    command = args.command
    if command and command[0] == "--":
        command = command[1:]
    if not command:
        print("go-scratch inner run requires a command", file=sys.stderr)
        return 2
    run_id = args.run_id
    if not RUN_ID_PATTERN.fullmatch(run_id):
        print("go-scratch inner run ID is invalid", file=sys.stderr)
        return 2
    scratch_parent = os.path.abspath(args.scratch_parent)
    state_dir = os.path.abspath(args.state_dir)
    ensure_separate_dirs(scratch_parent, state_dir)
    check_private_dir(scratch_parent, "scratch parent")
    check_private_dir(state_dir, "state directory")
    boot_id = read_boot_id_or_fail()
    machine_id = current_machine_id() or "unknown"
    cgroup = read_self_cgroup()
    scope = scope_name(run_id)
    if cgroup.split("/")[-1] != scope:
        print("go-scratch inner process is outside its assigned scope", file=sys.stderr)
        return 1
    parent_fd = open_dir(scratch_parent, "scratch parent")
    state_fd = open_dir(state_dir, "state directory")
    root_fd = None
    work_fd = None
    scratch_root = os.path.join(scratch_parent, root_name(run_id))
    try:
        os.mkdir(root_name(run_id), 0o700, dir_fd=parent_fd)
        root_fd = os.open(
            root_name(run_id), os.O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC, dir_fd=parent_fd
        )
        os.fchmod(root_fd, 0o700)
        os.mkdir("work", 0o700, dir_fd=root_fd)
        work_fd = os.open(
            "work", os.O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC, dir_fd=root_fd
        )
        work_info = os.fstat(work_fd)
        marker = marker_bytes(run_id, boot_id)
        marker_fd = os.open(
            MARKER_NAME,
            os.O_WRONLY | os.O_CREAT | os.O_EXCL | O_NOFOLLOW | O_CLOEXEC,
            0o600,
            dir_fd=root_fd,
        )
        try:
            write_all(marker_fd, marker)
            os.fsync(marker_fd)
        finally:
            os.close(marker_fd)
        root_info = os.fstat(root_fd)
        mount_id = read_mount_id(root_fd)
        checked_entry = os.lstat(root_name(run_id), dir_fd=parent_fd)
        if not same_file_identity(root_info, checked_entry):
            raise ScratchError("scratch root changed during registration")
        record = {
            "version": RECORD_VERSION,
            "run_id": run_id,
            "scope": scope,
            "cgroup": cgroup,
            "boot_id": boot_id,
            "machine_id": machine_id,
            "created_at": current_time(),
            "parent": scratch_parent,
            "root_name": root_name(run_id),
            "marker_name": MARKER_NAME,
            "marker_digest": hashlib_marker_digest(marker),
            "device": root_info.st_dev,
            "inode": root_info.st_ino,
            "work_inode": work_info.st_ino,
            "mount_id": mount_id,
            "owner_uid": uid(),
        }
        write_record(state_fd, record)
    except Exception as error:
        if root_fd is not None:
            try:
                os.close(root_fd)
                root_fd = None
            except OSError:
                pass
        print(f"go-scratch: unable to register scratch: {error}", file=sys.stderr)
        return 1
    finally:
        if work_fd is not None:
            os.close(work_fd)
        if root_fd is not None:
            os.close(root_fd)
        os.close(parent_fd)
        os.close(state_fd)
    child_env = os.environ.copy()
    child_env["GOTMPDIR"] = os.path.join(scratch_root, "work")
    try:
        completed = subprocess.run(command, env=child_env, cwd=args.cwd or None, check=False)
        return normalize_status(completed.returncode)
    except OSError as error:
        print(f"go-scratch: unable to run command: {error}", file=sys.stderr)
        return 127


def run_managed(command: list[str]) -> int:
    systemd_run, systemctl, scratch_parent, state_dir = prepare_managed_dirs()
    now = current_time()
    janitor_turn(systemctl, now)
    run_id = secrets.token_hex(16)
    scope = scope_name(run_id)
    inner_command = [
        sys.executable,
        os.path.abspath(__file__),
        "--inner-run",
        "--run-id",
        run_id,
        "--scratch-parent",
        scratch_parent,
        "--state-dir",
        state_dir,
        "--cwd",
        os.getcwd(),
        "--",
        *command,
    ]
    scope_command = [
        systemd_run,
        "--user",
        "--scope",
        "--quiet",
        f"--unit={scope}",
        "--",
        *inner_command,
    ]
    try:
        process = subprocess.Popen(scope_command)
    except OSError as error:
        print(f"go-scratch: unable to start user scope: {error}", file=sys.stderr)
        return 1
    try:
        returncode = process.wait()
    except KeyboardInterrupt:
        return 130
    child_status = normalize_status(returncode)
    if wait_for_scope_termination(systemctl, scope, None):
        try:
            release_own_scratch(run_id, state_dir)
        except (OSError, ScratchError) as error:
            print(
                f"go-scratch: unable to release scratch for {run_id}: {error}",
                file=sys.stderr,
            )
    else:
        print(
            f"go-scratch: scratch for {run_id} retained for later recovery",
            file=sys.stderr,
        )
    return child_status


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="go-scratch.py",
        description=(
            "Run a repository Go command with an opt-in private GOTMPDIR owned by a "
            "transient user-systemd scope. Requires Linux, a user systemd manager and "
            "unified cgroups. GOCACHE, stdin, output and exit status are preserved. "
            "An existing GOTMPDIR is passed through without management."
        ),
        epilog=(
            "Environment overrides: KANDEV_GO_SCRATCH_PARENT selects the private scratch "
            "parent, KANDEV_GO_SCRATCH_STATE_DIR selects the owner-only record directory, "
            "and KANDEV_GO_SCRATCH_NOW supplies the epoch second used for recovery age checks. "
            "Unregistered directories and shared temporary roots are never scanned."
        ),
    )
    parser.add_argument("command", nargs=argparse.REMAINDER, help="command to run (use -- before flags)")
    return parser


def build_inner_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(add_help=False)
    parser.add_argument("--inner-run", action="store_true")
    parser.add_argument("--run-id", required=True)
    parser.add_argument("--scratch-parent", required=True)
    parser.add_argument("--state-dir", required=True)
    parser.add_argument("--cwd", default="")
    parser.add_argument("command", nargs=argparse.REMAINDER)
    return parser


def main(argv: list[str] | None = None) -> int:
    arguments = list(sys.argv[1:] if argv is None else argv)
    if arguments and arguments[0] == "--inner-run":
        args = build_inner_parser().parse_args(arguments)
        return run_inner(args)
    parser = build_parser()
    args = parser.parse_args(arguments)
    command = list(args.command)
    if command and command[0] == "--":
        command = command[1:]
    if not command:
        parser.error("a command is required after --")
    if os.environ.get("GOTMPDIR"):
        return run_passthrough(command)
    try:
        return run_managed(command)
    except ScratchError as error:
        print(f"go-scratch: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    try:
        sys.exit(main())
    except ScratchError as error:
        print(f"go-scratch: {error}", file=sys.stderr)
        sys.exit(1)
