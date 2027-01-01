"""Where repository tools keep private run output. Mirrors task-artifacts.mjs."""
import os
from pathlib import Path

ARTIFACTS_ENV = "KANDEV_TASK_ARTIFACTS_DIR"


def legacy_runs_root():
    return Path.home() / ".cache/kdev-control/runs"


def artifacts_dir():
    """Return the task folder, None outside a task, or raise when it is invalid."""
    value = os.environ.get(ARTIFACTS_ENV)
    if not value:
        return None
    path = Path(value)
    if (not path.is_absolute() or path.name != ".kandev-artifacts"
            or not (path.parent / ".kandev-workspace.json").is_file()
            or path.is_symlink() or (path.exists() and not path.is_dir())):
        raise ValueError(f"Invalid {ARTIFACTS_ENV}: {value}")
    return path


def owned_child(folder, name):
    """Return a real directory inside the task folder; refuse links and files."""
    path = folder / name
    if path.is_symlink() or (path.exists() and not path.is_dir()):
        raise ValueError(f"Invalid {ARTIFACTS_ENV} entry: {path}")
    path.mkdir(mode=0o700, exist_ok=True)
    return path


def runs_root():
    folder = artifacts_dir()
    if folder is None:
        return legacy_runs_root()
    folder.mkdir(mode=0o700, exist_ok=True)
    return owned_child(folder, "runs")


def proof_roots():
    folder = artifacts_dir()
    return (legacy_runs_root(),) if folder is None else (legacy_runs_root(), folder)


def is_task_output(path):
    """True for a file under runs/ of any task's artifact folder.

    A reviewer in another task reads an implementer's evidence this way, since
    the environment variable names only the reviewer's own folder.
    """
    for folder in path.parents:
        if folder.name == ".kandev-artifacts" and (folder.parent / ".kandev-workspace.json").is_file():
            return path.is_relative_to(folder / "runs")
    return False
