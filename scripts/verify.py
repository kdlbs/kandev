"""Suggest focused checks and wait on one long-running local command."""
import argparse
import shlex
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time


def git(*args):
    return subprocess.check_output(["git", *args])


def go_locks(directory=Path("/run/lock"), table=Path("/proc/locks")):
    """Host-wide snapshot only. Never take a lock or infer a job's progress."""
    keys, counts = {}, {}
    try:
        for name in ("admit", "build", "lint", "one", "two", "three"):
            try:
                info = (directory / f"kandev-go-{name}.lock").stat()
            except FileNotFoundError:
                continue
            keys[(os.major(info.st_dev), os.minor(info.st_dev), info.st_ino)] = name
            counts[name] = dict(holders=0, waiting=0)
        if not keys:
            return None
        for line in table.read_text().splitlines():
            fields = line.split()
            if len(fields) < 8:
                continue
            major, minor, inode = fields[-3].split(":")
            name = keys.get((int(major, 16), int(minor, 16), int(inode)))
            if name:
                counts[name]["waiting" if fields[1] == "->" else "holders"] += 1
    except (OSError, ValueError, AttributeError):
        return None
    return counts


def select(base):
    revision = git("rev-parse", "--verify", "--end-of-options", base + "^{commit}").strip()
    ancestor = git("merge-base", "HEAD", revision.decode()).decode().strip()
    paths = git("diff", "--no-renames", "--name-only", "-z", ancestor, "--")
    paths += git("ls-files", "--others", "--exclude-standard", "-z")
    local, ci, qa, unmapped = set(), set(), set(), []
    for path in sorted(set(os.fsdecode(paths).split("\0")) - {""}):
        if path.startswith(("apps/backend/", "pluginsdk/")) and (
                Path(path).name in ("go.mod", "go.sum") or path.endswith((".sql", ".proto"))):
            local.add("check affected module, persistence or protocol contracts for " + path)
            ci.add("backend-tests.yml")
            qa.add("check migration and compatibility risks before dependent work")
        elif path.startswith(("apps/backend/", "pluginsdk/")) and path.endswith(".go"):
            local.add("Go -run matching regression in " + str(Path(path).parent))
            ci.add("backend-tests.yml")
            qa.add("check affected integration boundaries")
        elif path.endswith(".md") or Path(path).name == ".gitignore":
            if path.startswith("docs/specs/"):
                local.add("validate changed specifications")
            elif path.startswith("docs/plans/"):
                local.add("validate the affected plan")
            else:
                local.add("check changed guidance, paths and examples")
            ci.add("lint-harness-files.yml")
        elif path.startswith("apps/web/e2e/scripts/"):
            local.add("run affected runner fixtures")
            ci.update(("frontend-tests.yml", "lint-harness-files.yml"))
        elif path.startswith("apps/web/"):
            if path.startswith("apps/web/e2e/"):
                qa.add("one managed run for affected Playwright journeys")
                ci.add("e2e-tests.yml")
            else:
                local.add("target related Vitest cases for " + path)
                ci.update(("frontend-tests.yml", "e2e-tests.yml"))
                qa.add("check affected UI journeys and layouts if rendered behavior changed")
        elif path.startswith((".agents/", "scripts/", ".github/")) or path == ".pre-commit-config.yaml":
            local.add("check changed guidance or run affected script regressions")
            ci.add("lint-harness-files.yml")
        else:
            unmapped.append(path)
    print(json.dumps(dict(advisory=True, host_go_locks=go_locks(), base=ancestor, local=sorted(local), review=sorted(qa),
                          ci_candidates=sorted(ci), unmapped=unmapped,
                          warning="Confirm risk, coverage, job registration and head before relying on CI.")))


def worker(folder, command):
    # stdout and stderr already point at the private log. Never replay a command.
    try:
        code = subprocess.call(command)
    except OSError as exc:
        print(exc, file=sys.stderr)
        code = 127
    temp = folder / "exit.tmp"
    temp.write_text(str(code if code >= 0 else 128 - code))
    temp.replace(folder / "exit")


def running(folder):
    # A shared probe cannot interfere with other observers. The exclusive lock
    # follows the supervisor descriptor across exec and closes on process loss.
    import fcntl
    lease = folder / "worker"
    if not lease.is_file() or lease.is_symlink():
        return False
    with lease.open("rb") as stream:
        try:
            fcntl.flock(stream, fcntl.LOCK_SH | fcntl.LOCK_NB)
        except BlockingIOError:
            return True
    return False


def wait(folder, timeout):
    if (not folder.is_absolute() or not folder.name.startswith("kdev-verify-")
            or folder.resolve() != folder or not folder.is_dir() or folder.stat().st_mode & 0o077
            or (hasattr(os, "getuid") and folder.stat().st_uid != os.getuid())):
        raise ValueError("invalid verification handle")
    deadline = time.monotonic() + timeout
    status = folder / "exit"
    while True:
        alive = running(folder)
        # Read after probing the lease so completion racing with exit wins.
        if status.is_symlink():
            raise ValueError("invalid verification status")
        if status.is_file():
            code = int(status.read_text())
            state, result = "finished", code
            break
        if not alive:
            state, result, code = "lost", 125, None
            break
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            state, result, code = "pending", 124, None
            break
        time.sleep(min(1, remaining))
    observation = dict(handle=str(folder), log=str(folder / "log"), exit_code=code, state=state)
    if state == "pending":
        observation["host_go_locks"] = go_locks()
    print(json.dumps(observation))
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    subs = parser.add_subparsers(dest="action", required=True)
    choice = subs.add_parser("select", help="advisory only, reads the current repository")
    choice.add_argument("--base", default="origin/main")
    choice.add_argument("--json", action="store_true", help="JSON is the default output")
    for action in ("run", "wait"):
        sub = subs.add_parser(action)
        sub.add_argument("--timeout", type=int, default=300, help="seconds to observe, never cancels")
        if action == "run":
            sub.add_argument("command", nargs=argparse.REMAINDER)
        else:
            sub.add_argument("handle", type=Path)
    args = parser.parse_args()
    if args.action == "select":
        return select(args.base)
    if args.timeout < 0:
        parser.error("timeout must be nonnegative")
    if args.action == "wait":
        return wait(args.handle, args.timeout)
    command = args.command[1:] if args.command[:1] == ["--"] else args.command
    if not command:
        parser.error("provide a command after --")
    import fcntl
    folder = Path(tempfile.mkdtemp(prefix="kdev-verify-")).resolve()
    with (folder / "log").open("xb") as log, (folder / "worker").open("xb") as lease:
        fcntl.flock(lease, fcntl.LOCK_EX)
        proc = subprocess.Popen([sys.executable, __file__, "_worker", str(folder), *command],
                                stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT,
                                start_new_session=True, pass_fds=(lease.fileno(),))
    print(f"Waiting on {proc.pid}. Resume with python3 scripts/verify.py wait {shlex.quote(str(folder))}", file=sys.stderr, flush=True)
    return wait(folder, args.timeout)


if __name__ == "__main__":
    if sys.argv[1:2] == ["_worker"]:
        worker(Path(sys.argv[2]), sys.argv[3:])
    else:
        sys.exit(main())
