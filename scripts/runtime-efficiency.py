"""Run paired debug workloads via the isolated host E2E runner on Linux."""
import argparse
import collections
import json
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import tempfile

import task_artifacts

ROOT = Path(__file__).resolve().parents[1]
SPEC = "tests/task/runtime-efficiency.spec.ts"


def export_tree(dest, revision):
    dest.mkdir()
    if revision == "working-tree":
        files = subprocess.check_output(
            ["git", "ls-files", "-co", "--exclude-standard", "-z"], cwd=ROOT
        )
        for name in files.rstrip(b"\0").split(b"\0"):
            src = ROOT / os.fsdecode(name)
            if src.is_file() or src.is_symlink():
                target = dest / src.relative_to(ROOT)
                target.parent.mkdir(exist_ok=True, parents=True)
                shutil.copy2(src, target, follow_symlinks=False)
    else:
        with tempfile.TemporaryFile() as archive:
            subprocess.run(["git", "archive", revision], cwd=ROOT, stdout=archive, check=True)
            archive.seek(0)
            subprocess.run(["tar", "-xf", "-"], cwd=dest, stdin=archive, check=True)
        for name in (SPEC, "helpers/runtime-efficiency.ts", "helpers/runtime-sample.ts"):
            file = Path("apps/web/e2e") / name
            shutil.copy2(ROOT / file, dest / file)
    subprocess.run(["pnpm", "--dir", "apps", "install", "--offline", "--frozen-lockfile"],
                   cwd=dest, check=True, stdout=subprocess.DEVNULL)


def read_pressure():
    return dict(load=os.getloadavg(), cores=len(os.sched_getaffinity(0)),
                pressure=Path("/proc/pressure/cpu").read_text().splitlines()[0])


def paired(args, output):
    base = subprocess.check_output(["git", "rev-parse", "--verify", "--end-of-options",
                                    args.base + "^{commit}"], cwd=ROOT, text=True).strip()
    labels = ["base", "candidate"]
    samples = collections.defaultdict(list)
    with tempfile.TemporaryDirectory(prefix="runtime-pairs-") as scratch:
        for size in args.tasks:
            for pair in range(args.pairs):
                result = {}
                for label in labels[::(-1 if pair % 2 else 1)]:
                    host = read_pressure()
                    tree = Path(scratch) / label
                    reuse = tree.exists()
                    if not reuse:
                        export_tree(tree, base if label == "base" else args.candidate)
                    target = output / f"{size}-{pair}-{label}.json"
                    cmd = ["scripts/run-quiet", "e2e", "--summary", "--", "pnpm", "--dir",
                           "apps/web", "e2e:run", "--host", "--shards", "1",
                           "--project", "chromium", SPEC]
                    if reuse:
                        cmd.insert(-1, "--no-build")
                    subprocess.run(cmd, cwd=tree, check=True, env={
                        **os.environ, "RUNTIME_SMOKE": "", "KANDEV_LOG_LEVEL": "debug", "RUNTIME_TASKS": str(size),
                        "RUNTIME_SAMPLE": str(target),
                    })
                    record = json.loads(target.read_text())
                    record.update(host=host, base=base, after=read_pressure())
                    target.write_text(json.dumps(record, indent=2))
                    result[label] = record
                samples[size].append(result)
    return samples


def summarize(samples):
    passed = True
    for size, pairs in samples.items():
        for pair in pairs:
            load = [record["after"]["load"][1] for record in pair.values()]
            if max(load) - min(load) > pair["base"]["host"]["cores"]:
                print(size, "Uneven host load", load)
                passed = False
        for label in ("base", "candidate"):
            for key in ("openMs", "ackMs"):
                values = sorted(x for pair in pairs for x in pair[label][key])
                print(size, label, key, "p50", statistics.median(values),
                      "p95", values[(95 * len(values) - 1) // 100])
        for key in ("steadyGit", "cpuSeconds"):
            differences = [pair["candidate"][key] - pair["base"][key] for pair in pairs]
            delta = statistics.median(differences)
            print(size, key, "paired deltas", differences, "median", delta)
            if size in (20, 40) and delta >= 0:
                passed = False
    if not passed:
        raise SystemExit("Comparison inconclusive or required reduction missing")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tasks", type=lambda s: list(map(int, s.split(","))), required=True)
    parser.add_argument("--pairs", type=int, required=True)
    parser.add_argument("--base", required=True)
    parser.add_argument("--candidate", required=True, choices=["working-tree"])
    parser.add_argument("--debug", action="store_true", required=True)
    options = parser.parse_args()
    if options.pairs < 1 or min(options.tasks) < 1:
        parser.error("pairs and task counts must be positive")
    cache = task_artifacts.runs_root()
    cache.mkdir(parents=True, exist_ok=True)
    destination = Path(tempfile.mkdtemp(prefix="runtime-efficiency-", dir=cache))
    print("Samples", destination, flush=True)
    summarize(paired(options, destination))
