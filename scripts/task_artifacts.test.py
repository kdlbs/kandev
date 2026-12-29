import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock

sys.dont_write_bytecode = True
import plan
import task_artifacts


class TaskArtifactsTest(unittest.TestCase):
    def test_runs_folder_refuses_links_outside_the_task(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp).resolve()
            folder = root / ".kandev-artifacts"
            outside = root / "elsewhere"
            folder.mkdir()
            outside.mkdir()
            (root / ".kandev-workspace.json").write_text("{}")
            (folder / "runs").symlink_to(outside, target_is_directory=True)
            with mock.patch.dict(os.environ, {task_artifacts.ARTIFACTS_ENV: str(folder)}):
                with self.assertRaises(ValueError):
                    task_artifacts.runs_root()
            self.assertEqual(list(outside.iterdir()), [])

    def test_folder_rule_and_proof_roots(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp).resolve()
            folder = root / ".kandev-artifacts"
            env = {task_artifacts.ARTIFACTS_ENV: str(folder)}
            with mock.patch.dict(os.environ, env):
                with self.assertRaises(ValueError):
                    task_artifacts.runs_root()
                (root / ".kandev-workspace.json").write_text("{}")
                proof = task_artifacts.runs_root() / "report.txt"
                proof.parent.mkdir(exist_ok=True)
                proof.write_text("ok")
                digest = plan.file_digest(proof).hex()
                self.assertIsNone(plan.proof_gap(str(proof), {str(proof): digest}))
            with mock.patch.dict(os.environ, {task_artifacts.ARTIFACTS_ENV: ""}):
                self.assertIn("unsafe", plan.proof_gap(str(proof), {str(proof): digest}))
                self.assertEqual(task_artifacts.runs_root(), task_artifacts.legacy_runs_root())


if __name__ == "__main__":
    unittest.main()
