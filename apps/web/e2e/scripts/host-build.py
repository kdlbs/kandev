"""Local, checkout-scoped receipts for the managed host E2E runner."""
import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[4]
BACKEND = Path("apps/backend")
WEB = Path("apps/web")
PLUGIN = BACKEND / ".build"
FIXTURE_BINARIES = {
    "build-e2e-delivery-fixture": "e2e-delivery-fixture",
    "build-e2e-send-now-fixture": "e2e-send-now-fixture",
    "build-e2e-sso-fixture": "e2e-sso-fixture",
}


def digest(paths):
    result = hashlib.sha256()
    for path in sorted(paths):
        if path.is_symlink() or not path.is_file():
            raise ValueError(f"unsupported input or output: {path}")
        content = hashlib.sha256()
        with path.open("rb") as stream:
            for block in iter(lambda: stream.read(1024 * 1024), b""):
                content.update(block)
        result.update(os.fsencode(path) + b"\0" + str(path.stat().st_mode).encode() + content.digest())
    return result.hexdigest()


def command(*args, cwd=ROOT):
    return subprocess.check_output(args, cwd=cwd).strip()


def inputs(group):
    paths = ["apps/package.json", "apps/pnpm-lock.yaml", "apps/pnpm-workspace.yaml",
             "apps/web/e2e/scripts/run-e2e.sh", "apps/web/e2e/scripts/host-build.py"]
    context = [str(ROOT), platform.system(), platform.machine()]
    prefixes = ("MAKE", "KANDEV_", "NODE_", "npm_config_")
    if group == "web":
        paths += ["apps/web", "apps/packages", "apps/tsconfig.json", "CHANGELOG.md",
                  ":(exclude)apps/web/e2e/tests/**", ":(exclude)apps/web/e2e/test-results/**"]
        prefixes += ("VITE_",)
    else:
        paths += ["apps/backend", "pluginsdk", "go.work", "go.work.sum",
                  ":(exclude)apps/backend/cmd/plugin-fixture/fixture-package/ui/**"]
        prefixes += ("GO", "CGO", "CC", "CXX", "VERSION", "LDFLAGS", "BUILD_TIME")
        context += [command("go", "version", cwd=BACKEND).decode(),
                    command("go", "env", "GOFLAGS", "GOARCH", "GOOS", "CGO_ENABLED", "GOWORK", cwd=BACKEND).decode()]
        if group == "backend":
            context += [command("git", "rev-parse", "HEAD").decode(),
                        command("git", "describe", "--tags", "--match", "v[0-9]*",
                                "--exclude", "*/*", "--always", "--dirty").decode()]
        else:
            paths += ["apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js",
                      "apps/web/scripts/build-e2e-plugin.mjs", "apps/web/scripts/write-e2e-plugin-identity.mjs"]
    if group != "backend":
        context += [command("node", "--version").decode(), command("pnpm", "--version").decode()]
    context.append({k: v for k, v in os.environ.items() if k.startswith(prefixes)})
    paths.append(":(exclude)**/CLAUDE.md")
    raw = subprocess.check_output(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", *paths])
    files = {Path(os.fsdecode(name)) for name in raw.split(b"\0") if name}
    if group == "web":
        files.update(WEB.glob(".env*"))
    if group != "backend":
        files.update(Path("apps/node_modules").glob(".modules.yaml"))
    # Unstaged deletions disappear from the tree but remain in the index.
    context.append(digest(p for p in files if p.exists() or p.is_symlink()))
    return hashlib.sha256(json.dumps(context, sort_keys=True).encode()).hexdigest()


def verify_source_lookup(dist, lookup):
    import json
    spec = json.loads(lookup.read_text())
    for asset in spec["assets"]:
        path = dist / asset["path"]
        if path.is_symlink() or not path.is_file():
            raise ValueError(f"missing source lookup asset: {asset['path']}")
        content = path.read_bytes()
        if len(content) != asset["bytes"] or hashlib.sha256(content).hexdigest() != asset["sha256"]:
            raise ValueError(f"stale source lookup asset: {asset['path']}")
    if any(path.suffix == ".map" for path in dist.rglob("*")):
        raise ValueError("raw source map remains in dist")


def outputs(group):
    if group == "web":
        dist = WEB / "dist"
        files = {dist / "index.html"}
        files.update(p for p in dist.rglob("*") if not p.is_dir() or p.is_symlink())
        lookup = WEB / "source-map-lookup.json"
        if lookup.exists():
            verify_source_lookup(dist, lookup)
            files.add(lookup)
        return digest(files)
    if group == "plugin":
        binaries = [PLUGIN / "plugin-package-verify"]
        files = [PLUGIN / "kandev-plugin-e2e-1.0.0.tar.gz", PLUGIN / "e2e-plugin-identity.json",
                 BACKEND / "cmd/plugin-fixture/fixture-package/ui/bundle.js"]
    else:
        names = ["kandev-e2e", "agentctl", "mock-agent", "winjob", "acpdbg", "codexdbg"]
        targets = os.environ.get("KANDEV_E2E_HOST_FIXTURES", " ".join(FIXTURE_BINARIES)).split()
        if any(target not in FIXTURE_BINARIES for target in targets):
            raise ValueError("unknown backend fixture target")
        names.extend(FIXTURE_BINARIES[target] for target in targets)
        if (platform.system(), platform.machine()) != ("Linux", "x86_64"):
            names.append("agentctl-linux-amd64")
        binaries = [BACKEND / "bin" / name for name in names]
        files = []
    for path in binaries:
        if not os.access(path, os.X_OK):
            raise ValueError(f"missing executable: {path}")
    return digest(files + binaries)


def main(group, expected=None):
    if group not in ("backend", "web", "plugin"):
        raise ValueError("unknown build group")
    os.chdir(ROOT)
    stamp = PLUGIN / f"host-{group}.json"
    key = inputs(group)
    if expected is None:
        try:
            receipt = json.loads(stamp.read_text())
            if receipt["inputs"] == key and receipt["outputs"] == outputs(group):
                print("reuse")
                return
        except (OSError, ValueError, KeyError, TypeError):
            pass
        stamp.unlink(missing_ok=True)
        print(key)
        return
    if key != expected:
        raise ValueError(f"{group} inputs changed while building. Run again on a stable checkout.")
    receipt = {"inputs": key, "outputs": outputs(group)}
    stamp.parent.mkdir(exist_ok=True)
    with tempfile.NamedTemporaryFile("w", dir=stamp.parent, delete=False) as out:
        json.dump(receipt, out)
    os.replace(out.name, stamp)


if __name__ == "__main__":
    try:
        main(*sys.argv[1:])
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        sys.exit(f"Cannot verify host artifacts: {error}. Retry without --reuse-build.")
