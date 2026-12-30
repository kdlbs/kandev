"""Temporary Git checkout for handoff command tests."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parent


class HandoffFixture(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.env = {k: v for k, v in os.environ.items()
                    if not k.upper().startswith("GIT_") and k != "KANDEV_TASK_ARTIFACTS_DIR"}
        self.env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
        self.git("init", "-q")
        self.git("config", "user.name", "Fixture")
        self.git("config", "user.email", "test@example.invalid")
        self.source = self.root / "source.py"
        self.source.write_text("before")
        self.git("add", ".")
        self.git("commit", "-qm", "base")
        self.base = self.git("rev-parse", "HEAD").strip()
        self.source.write_text("after")
        self.folder = self.root / "docs/plans/pilot"
        self.folder.mkdir(parents=True)
        self.order = self.folder / "task-01-check.md"
        self.manifest = self.folder / "plan.md"
        self.proof = self.folder / "evidence/proof.txt"
        self.proof.parent.mkdir()
        self.proof.write_text("implementation output")
        for kind in ("requirements", "system-design"):
            directory = self.root / "docs/specs/platform" / kind
            directory.mkdir(parents=True)
            (directory / "pilot.md").write_text(
                "---\nrequirements: [REQ-TEST-001]\n---\n### REQ-TEST-001: Draft\n"
                "- **AC-TEST-001.1:** Cancel closes.\n")
        self.scenario = dict(id="cancel", ac=["AC-TEST-001.1"], owner="01-check", setup="open",
                             action="click Cancel", expected="closed", check="check dialog", surfaces=[])
        self.config = dict(version=1, inputs=["source.py"], scenarios=[self.scenario])
        self.package()

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.root, env=self.env, text=True)

    def cli(self, script, *args, ok=True):
        p = subprocess.run([sys.executable, SCRIPTS / script, *args, "--json"],
                           cwd=self.root, env=self.env, capture_output=True, text=True)
        self.assertEqual(p.returncode, 0 if ok else 1, p.stdout + p.stderr)
        return json.loads(p.stdout)

    def package(self, done=False):
        shared = ("requirements: [REQ-TEST-001]\n"
                  "system_design: [../../specs/platform/system-design/pilot.md]\n")
        self.manifest.write_text("---\n" + shared + "---\n- [ ] [check](task-01-check.md)\n")
        body = ("---\n" + shared + "id: 01-check\nplan: plan.md\nwave: 1\nstatus: pending\n"
                "specification_version: 1\nacceptance_criteria: [AC-TEST-001.1]\n---\n"
                "## Scenarios\n```json\n" + json.dumps(self.config) +
                "\n```\n## Verification\n```bash\npython3 source.py\n```\n## Results\n")
        self.order.write_text(body)
        if done:
            digest = self.cli("plan.py", "next", self.folder)["orders"][0]["digest"]
            proof = self.proof.relative_to(self.root).as_posix()
            review = dict(capture=proof, simplicity="one tap", visual="clear",
                          simplicity_verdict="pass", visual_verdict="pass")
            result = dict(id="cancel", digest=digest, attempt=1, revision=self.base,
                          observed="closed", verdict="pass", evidence=[proof],
                          review={k: review for k in self.scenario["surfaces"]},
                          sha256={proof: hashlib.sha256(self.proof.read_bytes()).hexdigest()})
            self.manifest.write_text(self.manifest.read_text().replace("[ ]", "[x]"))
            self.order.write_text(body.replace("status: pending", "status: done") +
                                  "```json\n" + json.dumps([result]) + "\n```\n")

    def handoff(self, phase="implement", ok=True, report=None):
        args = ["--base", self.base] if phase in ("implement", "delivery") else []
        if report is not None:
            args.extend(["--report", str(report)])
        return self.cli("plan.py", "handoff", self.folder, "--phase", phase, *args, ok=ok)
