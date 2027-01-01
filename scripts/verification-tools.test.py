"""Offline regression tests for managed host builds and workflow preflight."""
import json
import os
import sys
from pathlib import Path
import subprocess
import tempfile
import unittest

from git_fixture import git_fixture_env

ROOT = Path(__file__).resolve().parents[1]
RUNNER = Path("apps/web/e2e/scripts/run-e2e.sh")


class HostBuild(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="host build ")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        for name in (
            RUNNER,
            RUNNER.with_name("resource-guard.sh"),
            RUNNER.with_name("host-build.py"),
            RUNNER.with_name("fixture-selection.cjs"),
        ):
            if (ROOT / name).exists():
                self.write(name, (ROOT / name).read_text())
        self.write("pluginsdk/sdk.go")
        self.write("apps/backend/server.go")
        self.write("apps/web/app.ts")
        self.write("apps/web/e2e/tests/example.spec.ts")
        self.write(".gitignore", "apps/backend/bin/\napps/backend/.build/\napps/web/dist/\n")
        for cmd in (["init", "-q"], ["add", "."], ["-c", "user.name=test", "-c", "user.email=t@example.org", "commit", "-qm", "base"]):
            subprocess.run(["git", *cmd], cwd=self.root, check=True, env=git_fixture_env())
        self.tool("make", """cd "$2"
case "$3" in
  build-e2e-dev)
    echo backend >> "$LOG"
    mkdir -p bin
    for target in kandev-e2e mock-agent agentctl winjob acpdbg codexdbg agentctl-linux-amd64; do
      echo ok > "bin/$target"; chmod +x "bin/$target"
    done
    shift 3
    for target do
      case "$target" in
        build-e2e-*-fixture)
          artifact="${target#build-}"
          echo ok > "bin/$artifact"; chmod +x "bin/$artifact" ;;
      esac
    done ;;
  e2e-plugin-ui)
    echo plugin >> "$LOG"
    mkdir -p cmd/plugin-fixture/fixture-package/ui; echo ok > cmd/plugin-fixture/fixture-package/ui/bundle.js
    mkdir -p .build
    echo ok > .build/kandev-plugin-e2e-1.0.0.tar.gz
    echo ok > .build/e2e-plugin-identity.json
    echo ok > .build/plugin-package-verify; chmod +x .build/plugin-package-verify ;;
esac""")
        self.tool("pnpm", """case "$1" in
  --filter) echo web >> "$LOG"; mkdir -p web/dist; echo ok > web/dist/index.html
    if [ -n "${FAIL_WEB:-}" ]; then exit 1; fi ;;
  exec) echo "run $*" >> "$LOG"
    if [ -n "${FAKE_CAPTURE:-}" ]; then printf %s "$FAKE_CAPTURE" > .pr-assets/test.png; fi ;;
esac""")
        self.tool("go", "echo go-test")
        self.tool("df", "printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\\nmock 100000000 1 %s 1%% /\\n' \"${FREE:-99999999}\"")

    def write(self, name, text="input"):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
        return path

    def tool(self, name, body):
        self.write("tools/" + name, "#!/bin/sh\nset -e\n" + body + "\n").chmod(0o755)

    def invoke(self, *args, fail=False, **env):
        log = self.write("calls", "")
        result = subprocess.run(["bash", RUNNER, "--host", *args], cwd=self.root, text=True,
                                capture_output=True, env={**git_fixture_env(), "PATH": f"{self.root}/tools:{os.environ['PATH']}",
                                "LOG": str(log), "CI": "", **env})
        self.assertEqual(result.returncode != 0, fail, result.stderr)
        return log.read_text()

    def test_capture_isolation_and_explicit_cleanup(self):
        web = self.root / "apps/web"
        for label in ("desktop", "phone"):
            self.invoke("--no-build", CAPTURE_PR_ASSETS="1", FAKE_CAPTURE=label)
        self.assertEqual((web / ".pr-assets/test.png").read_text(), "phone")
        self.assertEqual([p.read_text() for p in (web / ".pr-assets-history").rglob("test.png")], ["desktop"])
        subprocess.run(["bash", RUNNER, "clean"], cwd=self.root, check=True,
                       env={**git_fixture_env(), "KANDEV_E2E_DOCKER_PROBE_TIMEOUT": "0"})
        self.assertFalse((web / ".pr-assets-history").exists())
        self.assertFalse((web / ".pr-assets").exists())

    def test_broken_archive_does_not_destroy_prior_capture(self):
        self.write("apps/web/.pr-assets-history")
        proof = self.write("apps/web/.pr-assets/example.png")
        self.invoke("--no-build", CAPTURE_PR_ASSETS="1", fail=True)
        self.assertEqual(proof.read_text(), "input")

    def test_overlapping_capture_cannot_rotate_active_writer(self):
        self.tool("pnpm", """if [ -n "${FIRST:-}" ]; then
  printf desktop > .pr-assets/test.png
  if FIRST="" bash e2e/scripts/run-e2e.sh --host --no-build; then exit 2; fi
  if bash e2e/scripts/run-e2e.sh clean; then exit 3; fi
  printf test.png > .pr-assets/manifest
else
  printf phone > .pr-assets/test.png
fi""")
        self.invoke("--no-build", CAPTURE_PR_ASSETS="1", FIRST="yes")
        assets = self.root / "apps/web/.pr-assets"
        self.assertEqual((assets / (assets / "manifest").read_text()).read_text(), "desktop")
        self.assertFalse((assets.parent / ".pr-assets-history").exists())

    def verify(self, *args, expected=0, **env):
        p = subprocess.run([sys.executable, ROOT / "scripts/verify.py", *args],
                           cwd=self.root, env={**git_fixture_env(), **env}, text=True,
                           timeout=15, capture_output=True)
        self.assertEqual(p.returncode, expected, p.stdout + p.stderr)
        return json.loads(p.stdout)

    def test_go_contention_is_advisory_and_matches_lock_identity(self):
        import verify
        lock = self.write("locks/kandev-go-build.lock")
        info = lock.stat()
        key = f"{os.major(info.st_dev):x}:{os.minor(info.st_dev):x}:{info.st_ino}"
        records = self.write("locks.txt", f"1: FLOCK ADVISORY WRITE 7 {key} 0 EOF\n"
                             f"1: -> FLOCK ADVISORY WRITE 8 {key} 0 EOF\n"
                             "2: FLOCK ADVISORY WRITE 9 00:01:456 0 EOF\n")
        self.assertEqual(verify.go_locks(lock.parent, records), {"build": {"holders": 1, "waiting": 1}})
        records.unlink()
        self.assertIsNone(verify.go_locks(lock.parent, records))

    def test_backend_lint_coverage_and_manual_hook(self):
        import yaml
        config = yaml.safe_load((ROOT / ".pre-commit-config.yaml").read_text())
        hooks = {h["id"]: h for repo in config["repos"] for h in repo["hooks"]}
        self.assertEqual(hooks["go-lint"]["stages"], ["manual"])
        self.assertNotIn("stages", hooks["gofmt"])
        workflow = yaml.safe_load((ROOT / ".github/workflows/backend-tests.yml").read_text())
        jobs = workflow["jobs"]
        detect = next(s for s in jobs["changes"]["steps"] if s.get("id") == "detect")
        self.assertIn("apps/backend/**", detect["env"]["PATTERNS"].splitlines())
        self.assertTrue(any('golangci-lint run "${packages[@]}" --new-from-rev=' in s.get("run", "")
                            for s in jobs["static_checks"]["steps"]))
        self.assertIn("static_checks", jobs["test"]["needs"])

    def test_select_known_and_unmapped_inputs(self):
        for path in ("apps/backend/foo.go", "apps/backend/go.mod", "pluginsdk/go.sum",
                     "apps/backend/query.sql", "pluginsdk/sdk.proto", "apps/web/e2e/README.md", "unmapped"):
            self.write(path)
        selection = self.verify("select", "--base", "HEAD", "--json")
        self.assertTrue(selection["advisory"])
        self.assertIn("backend-tests.yml", selection["ci_candidates"])
        self.assertIn("unmapped", selection["unmapped"])
        self.assertFalse(any(path.startswith(("apps/backend/", "pluginsdk/"))
                             for path in selection["unmapped"]))
        self.assertNotIn("e2e-tests.yml", selection["ci_candidates"])

    def test_resume_one_command_across_temp_directories(self):
        command = """import time
from pathlib import Path
deadline = time.monotonic() + 10
while not Path('release').exists():
    if time.monotonic() > deadline:
        raise TimeoutError()
    time.sleep(.02)
with open('counter', 'a') as counter:
    counter.write('x')
raise SystemExit(3)
"""
        job = self.verify("run", "--timeout", "0", "--", sys.executable, "-c", command,
                          expected=124, TMPDIR=str(self.root))
        self.assertEqual(job["state"], "pending")
        self.write("release")
        for _ in range(2):
            self.assertEqual(self.verify("wait", job["handle"], expected=3)["exit_code"], 3)
        self.assertEqual((self.root / "counter").read_text(), "x")

    def test_missing_exit_after_worker_loss(self):
        job = self.verify("run", "--", sys.executable, "-c", "pass", TMPDIR=str(self.root))
        (Path(job["handle"]) / "exit").unlink()
        lost = self.verify("wait", job["handle"], "--timeout", "0", expected=125, TMPDIR=str(self.root))
        self.assertEqual(lost["state"], "lost")
        self.assertIsNone(lost["exit_code"])

    def test_selective_reuse(self):
        args = ("--reuse-build", "tests/a", "tests/b")
        # Keep the version embedded by Make (git describe --dirty) constant.
        self.write("apps/web/e2e/tests/example.spec.ts", "first draft")
        self.assertIn("backend\nweb\nplugin\n", self.invoke(*args))
        self.write("apps/web/e2e/tests/example.spec.ts", "new test")
        calls = self.invoke(*args)
        self.assertEqual(len(calls.splitlines()), 1)
        self.assertIn("tests/a tests/b", calls)
        self.write("pluginsdk/sdk.go", "changed")
        self.assertTrue(self.invoke(*args).startswith("backend\nplugin\nrun "))
        self.write("apps/web/app.ts", "changed")
        self.assertTrue(self.invoke(*args).startswith("web\nrun "))
        self.write("apps/backend/bin/kandev", "ordinary build")
        calls = self.invoke(*args).splitlines()
        self.assertEqual(len(calls), 1)
        self.assertTrue(calls[0].startswith("run "))
        self.write("apps/backend/bin/kandev-e2e", "tampered")
        self.assertTrue(self.invoke(*args).startswith("backend\nrun "))
        (self.root / "apps/backend/.build/e2e-plugin-identity.json").unlink()
        self.assertTrue(self.invoke(*args).startswith("plugin\nrun "))
        self.write("apps/backend/new.go")
        self.assertTrue(self.invoke(*args).startswith("backend\nplugin\nrun "))
        self.assertTrue(self.invoke(*args, VITE_FLAG="yes").startswith("web\nrun "))

    def test_failed_build_and_mode_guards(self):
        self.invoke("--reuse-build", FAIL_WEB="1", fail=True)
        self.assertIn("web\nplugin\n", self.invoke("--reuse-build"))
        for flag in ("--no-build", "--docker", "--project=containers"):
            self.assertEqual(self.invoke("--reuse-build", flag, fail=True), "")
        self.assertTrue(self.invoke().startswith("backend\nweb\nplugin\n"))

    def test_low_disk_before_any_build(self):
        self.assertEqual(self.invoke(FREE="1", fail=True), "")
        self.assertEqual(self.invoke("--reuse-build", FREE="1", fail=True), "")


class WorkflowChecks(unittest.TestCase):
    def test_validate_without_running(self):
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp) / "check.yml"
            marker = Path(temp) / "unexpected"
            for body, valid in [(f"touch '{marker}'", True), ("if true; then", False),
                                ("python - <<'PY'\nprint(\nPY", False),
                                ("python3 - \\\n  arg <<'PY_CHECK'\ninvalid =\nPY_CHECK", False),
                                ("python3 - <<'PY'\nprint(1)\nPY", True),
                                ("python3 - <<'PY' # syntax\nprint(\nPY", False),
                                ("python <<PY > out\nprint(\nPY", False),
                                ("python3 -c 'print(input())' <<PY\nhello world\nPY", True),
                                ("python script.py <<PY\nhello world\nPY", True),
                                ("echo ok\n  broken: \nunindented", False)]:
                path.write_text("on: push\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: |\n          " +
                                body.replace("\n", "\n          ") + "\n")
                if "unindented" in body:
                    path.write_text(path.read_text().replace("          unindented", "unindented"))
                check = subprocess.run(["python3", ROOT/"scripts/check-workflows.py", path], capture_output=True, env=git_fixture_env())
                self.assertEqual(check.returncode == 0, valid, check.stderr)
                self.assertFalse(marker.exists())


if __name__ == "__main__":
    unittest.main()
