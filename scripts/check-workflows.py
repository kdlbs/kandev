#!/usr/bin/env python3
"""Check changed Actions files and embedded scripts without executing run steps."""
import argparse
import json
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys

try:
    import yaml
except ImportError:
    sys.exit("Install PyYAML (python3-yaml) to validate workflow files.")


class WorkflowLoader(yaml.BaseLoader):
    def construct_mapping(self, node, deep=False):
        result = super().construct_mapping(node, deep)
        if len(result) != len(node.value):
            raise ValueError(f"duplicate YAML key near line {node.start_mark.line + 1}")
        return result


PYTHON_BLOCK = re.compile(
    r"""(?m)^[^\n#]*?\bpython3?\b(?P<args>(?:\\\n|[^\n])*?)<<[ \t]*['"]?(?P<tag>\w+)['"]?[^\n]*\n"""
    r"""(?P<body>[\s\S]*?)^(?P=tag)[ \t]*$"""
)


SELF_REPOSITORY_WORKFLOW_USE = re.compile(
    r"""(?m)^(?P<prefix>[ \t]*uses:[ \t]*)(?P<quote>["']?)"""
    r"""\$/\.github/workflows/(?P<path>[A-Za-z0-9_.-]+\.ya?ml)(?P=quote)"""
    r"""(?P<suffix>[ \t]*(?:#.*)?$)"""
)


def reads_python_source(args):
    # A script, module or -c command consumes the heredoc as data.
    tokens = iter(shlex.split(args.replace("\\\n", " ")))
    for token in tokens:
        if token == "-":
            return True
        if not token.startswith("-") or token.startswith(("-c", "-m")):
            return False
        if token in ("-W", "-X"):
            next(tokens, None)
    return True


def syntax_check(script, shell, location):
    # Expressions are expanded on GitHub, before the runner parses the script.
    script = re.sub(r"\$\{\{.*?\}\}", "VALUE", script, flags=re.DOTALL)
    if shell in ("python", "python3"):
        compile(script, location, "exec")
    elif shell in ("bash", "sh"):
        result = subprocess.run([shell, "-n"], input=script, text=True, capture_output=True,
                                env={"PATH": "/usr/bin:/bin"})
        if result.returncode or "here-document" in result.stderr:
            raise ValueError(f"{location}: {result.stderr.strip()}")
        for match in PYTHON_BLOCK.finditer(script):
            if reads_python_source(match["args"]):
                compile(match["body"], location, "exec")


def default_shell(config, fallback):
    return config.get("defaults", {}).get("run", {}).get("shell", fallback)


def check(path):
    if path.is_symlink():
        raise ValueError("workflow must be a regular file")
    data = yaml.load(path.read_text(), Loader=WorkflowLoader)
    if not isinstance(data, dict) or not isinstance(data.get("jobs"), dict) or "on" not in data:
        raise ValueError("workflow requires triggers and jobs")
    for name, job in data["jobs"].items():
        fallback = "pwsh" if "windows" in str(job.get("runs-on", "")).lower() else "bash"
        default = default_shell(job, default_shell(data, fallback))
        for index, step in enumerate(job.get("steps", []), 1):
            if "run" in step:
                shell = step.get("shell", default).split()[0]
                syntax_check(step["run"], shell, f"{path}:{name} step {index}")


def actionlint(lint, files):
    # Keep syntax checks independent of optional shellcheck and pyflakes installs.
    results = []
    for path in files:
        source = path.read_text()
        normalized = SELF_REPOSITORY_WORKFLOW_USE.sub(
            lambda match: (
                f"{match['prefix']}{match['quote']}./.github/workflows/"
                f"{match['path']}{match['quote']}{match['suffix']}"
            ),
            source,
        )
        command = [lint, "-shellcheck=", "-pyflakes=", "-format", "{{json .}}"]
        if normalized != source:
            command.extend(["-stdin-filename", str(path.resolve()), "-"])
            results.append(subprocess.run(
                command,
                input=normalized,
                text=True,
                stdout=subprocess.PIPE,
            ))
        else:
            results.append(subprocess.run(
                [*command, str(path.resolve())],
                text=True,
                stdout=subprocess.PIPE,
            ))

    errors = []
    for result in results:
        if not result.returncode:
            continue
        if result.returncode != 1:
            return result.returncode
        try:
            errors.extend(json.loads(result.stdout))
        except ValueError:
            print(result.stdout, file=sys.stderr)
            return result.returncode
    if not errors:
        return 0

    failed = False
    for error in errors:
        # Older actionlint schemas predate GitHub's concurrency queue field.
        if (error["kind"] == "syntax-check"
                and error["message"].startswith('unexpected key "queue" for "concurrency" section.')
                and error.get("snippet", "").strip().split("\n")[0] == "queue: max"):
            continue
        print(f'{error["filepath"]}:{error["line"]}: {error["message"]}', file=sys.stderr)
        failed = True
    return int(failed)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("workflows", type=Path, nargs="+")
    files = parser.parse_args().workflows
    for path in files:
        try:
            check(path)
        except (yaml.YAMLError, OSError, ValueError, SyntaxError, AttributeError, IndexError, TypeError) as error:
            sys.exit(f"{path}: {error}")
    lint = shutil.which("actionlint")
    if lint:
        return actionlint(lint, files)
    print("actionlint unavailable. Checked YAML and supported embedded scripts only.", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
