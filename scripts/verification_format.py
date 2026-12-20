"""Check changed source files before collecting proof. Only --write edits named files."""

import argparse
from pathlib import Path
import re
import subprocess
import sys

import yaml


def format_files(names, *, write=False):
    """Use the hook selectors and work directories without touching the Git index."""
    config = Path(__file__).resolve().parents[1] / ".pre-commit-config.yaml"
    hooks = {hook["id"]: hook for repo in yaml.safe_load(config.read_text())["repos"]
             if repo["repo"] == "local" for hook in repo["hooks"]}
    commands = {
        "gofmt": (Path("."), ["gofmt", "-w" if write else "-l"]),
        "prettier-format": (Path("apps"), ["pnpm", "exec", "prettier",
                                          "--write" if write else "--list-different", "--ignore-unknown"]),
    }
    names = sorted(set(names))
    selected = {}
    for hook in commands:
        pattern = re.compile(hooks[hook]["files"])
        selected[hook] = [name for name in names if pattern.search(name)]
    for name in names:
        path = Path(name)
        if (path.is_absolute() or ".." in path.parts or path.as_posix() != name
                or path.resolve() != Path.cwd() / path or not path.is_file()):
            raise ValueError(f"expected a regular repository-relative file: {name}")

    if write:
        diff = ["git", "--literal-pathspecs", "diff", "--name-only", "-z"]
        staged = subprocess.check_output([*diff, "--cached", "--", *names])
        dirty = subprocess.check_output([*diff, "--", *names])
        partial = (set(staged.split(b"\0")) & set(dirty.split(b"\0"))) - {b""}
        if partial:
            raise ValueError("reconcile partial staging before formatting")

    errors = []
    for hook, (cwd, command) in commands.items():
        targets = selected[hook]
        if not targets:
            continue
        paths = [str(Path(name).relative_to(cwd)) for name in targets]
        run = subprocess.run([*command, *paths], cwd=cwd, capture_output=True, text=True)
        if run.returncode or (not write and run.stdout.strip()):
            detail = (run.stderr.strip() or run.stdout.strip() or f"exit {run.returncode}")[:1200]
            errors.append(f"{hook} ({cwd}): {detail}")
    if errors:
        raise ValueError("Check formatting before recording evidence. " + " / ".join(errors))
    return sum(map(len, selected.values()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true", help="format only listed files matching a format hook")
    parser.add_argument("files", nargs="+", help="exact repository-relative file paths, no directories")
    args = parser.parse_args()
    try:
        count = format_files(args.files, write=args.write)
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError, yaml.YAMLError) as exc:
        parser.exit(1, f"{exc}\n")
    print(f"{'Formatted' if args.write else 'Checked'} {count} hook-selected files")


if __name__ == "__main__":
    main()
