import contextlib
import importlib.util
import io
from pathlib import Path
import shutil
import tempfile
import unittest
import uuid
from unittest.mock import patch


SCRIPT = Path(__file__).with_name("check-workflows.py")
SPEC = importlib.util.spec_from_file_location("check_workflows_under_test", SCRIPT)
check_workflows = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(check_workflows)


class ActionlintCompatibilityTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.repo = Path(self.temp.name)
        self.workflow_dir = self.repo / ".github" / "workflows"
        self.workflow_dir.mkdir(parents=True)
        self.source = self.workflow_dir / "full-ci.yml"
        self.source.write_text("name: full ci\n")

    def test_normalizes_only_literal_job_level_self_repository_workflow_calls(self):
        source = (
            "jobs:\n"
            "  caller:\n"
            '    uses: "$/.github/workflows/backend-tests.yml" # child\n'
            "    with:\n"
            "      mode: full\n"
            "    steps:\n"
            "      - uses: $/.github/workflows/step.yml\n"
            "  dynamic:\n"
            "    uses: $/.github/workflows/${{ inputs.name }}.yml\n"
            "  nested:\n"
            "    uses: $/.github/workflows/nested/test.yml\n"
        )
        normalized = check_workflows.SELF_REPOSITORY_WORKFLOW_USE.sub(
            lambda match: (
                f"{match['prefix']}{match['quote']}./.github/workflows/"
                f"{match['path']}{match['quote']}{match['suffix']}"
            ),
            source,
        )

        self.assertIn('uses: "./.github/workflows/backend-tests.yml" # child', normalized)
        self.assertIn("- uses: $/.github/workflows/step.yml", normalized)
        self.assertIn("uses: $/.github/workflows/${{ inputs.name }}.yml", normalized)
        self.assertIn("uses: $/.github/workflows/nested/test.yml", normalized)

    def test_actionlint_receives_normalized_workflow_with_its_source_path(self):
        self.source.write_text(
            "jobs:\n  call:\n    uses: $/.github/workflows/backend-tests.yml\n"
        )
        calls = []

        def capture(command, **kwargs):
            calls.append((command, kwargs))
            return type("ActionlintResult", (), {"returncode": 0, "stdout": "[]"})()

        with patch.object(check_workflows.subprocess, "run", side_effect=capture):
            status = check_workflows.actionlint("actionlint", [self.source])

        self.assertEqual(status, 0)
        command, kwargs = calls[0]
        self.assertEqual(
            command[-3:],
            ["-stdin-filename", str(self.source.resolve()), "-"],
        )
        self.assertIn(
            "uses: ./.github/workflows/backend-tests.yml",
            kwargs["input"],
        )

    @unittest.skipUnless(shutil.which("actionlint"), "actionlint unavailable")
    def test_normalized_calls_still_validate_required_workflow_inputs(self):
        workflow_dir = Path(__file__).parents[1] / ".github" / "workflows"
        suffix = uuid.uuid4().hex
        callee = workflow_dir / f"actionlint-input-callee-{suffix}.yml"
        caller = workflow_dir / f"actionlint-input-caller-{suffix}.yml"
        callee.write_text(
            "name: backend\n"
            "on:\n"
            "  workflow_call:\n"
            "    inputs:\n"
            "      mode:\n"
            "        type: string\n"
            "        required: true\n"
            "jobs:\n"
            "  test:\n"
            "    runs-on: ubuntu-latest\n"
            "    steps:\n"
            "      - run: echo ok\n"
        )
        try:
            caller.write_text(
                "name: caller\n"
                "on:\n"
                "  workflow_dispatch:\n"
                "jobs:\n"
                "  call:\n"
                "    uses: $/.github/workflows/"
                f"{callee.name}\n"
            )
            stderr = io.StringIO()
            with contextlib.redirect_stderr(stderr):
                status = check_workflows.actionlint(shutil.which("actionlint"), [caller])

            self.assertEqual(status, 1)
            self.assertIn("mode", stderr.getvalue())

            caller.write_text(
                "name: caller\n"
                "on:\n"
                "  workflow_dispatch:\n"
                "jobs:\n"
                "  call:\n"
                "    uses: $/.github/workflows/"
                f"{callee.name}\n"
                "    with:\n"
                "      mode: full\n"
            )
            with contextlib.redirect_stderr(io.StringIO()):
                status = check_workflows.actionlint(shutil.which("actionlint"), [caller])
            self.assertEqual(status, 0)
        finally:
            callee.unlink(missing_ok=True)
            caller.unlink(missing_ok=True)


if __name__ == "__main__":
    unittest.main()
