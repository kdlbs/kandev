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

    def test_other_task_output_is_readable_only_under_runs(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp).resolve()
            other = root / "other-task"
            folder = other / ".kandev-artifacts"
            (folder / "runs").mkdir(parents=True)
            (other / ".kandev-workspace.json").write_text("{}")
            proof = folder / "runs" / "report.txt"
            proof.write_text("ok")
            notes = folder / "notes.txt"
            notes.write_text("not run output")
            bare = root / "bare" / ".kandev-artifacts" / "runs"
            bare.mkdir(parents=True)
            unmarked = bare / "report.txt"
            unmarked.write_text("ok")
            with mock.patch.dict(os.environ, {task_artifacts.ARTIFACTS_ENV: ""}):
                self.assertIsNone(plan.proof_gap(str(proof), {str(proof): plan.file_digest(proof).hex()}))
                self.assertIn("unsafe", plan.proof_gap(str(notes), {str(notes): plan.file_digest(notes).hex()}))
                self.assertIn("unsafe", plan.proof_gap(str(unmarked), {str(unmarked): plan.file_digest(unmarked).hex()}))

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
                # Another task's run output stays readable when this task has no folder.
                self.assertIsNone(plan.proof_gap(str(proof), {str(proof): digest}))
                self.assertEqual(task_artifacts.runs_root(), task_artifacts.legacy_runs_root())


if __name__ == "__main__":
    unittest.main()
