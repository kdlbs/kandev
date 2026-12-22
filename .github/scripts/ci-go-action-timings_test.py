#!/usr/bin/env python3
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("ci-go-action-timings.py")
NEVER = "0001-01-01T00:00:00Z"


def action(mode, package, seconds=None, vetx_only=False):
    return {
        "Mode": mode,
        "Package": package,
        "VetxOnly": vetx_only,
        "TimeStart": NEVER if seconds is None else "2026-01-01T00:00:00.000000001Z",
        "TimeDone": NEVER if seconds is None else f"2026-01-01T00:{seconds // 60:02}:{seconds % 60:02}.500000001Z",
    }


class GoActionTimingsTest(unittest.TestCase):
    def run_script(self, content, selected=2, vet_status=0):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "actions.json"
            if content is not None:
                path.write_text(content, encoding="utf-8")
            result = subprocess.run(
                [
                    sys.executable, str(SCRIPT), str(path),
                    "--selected", str(selected), "--vet-status", str(vet_status),
                ],
                capture_output=True, text=True, timeout=30,
            )
        self.assertEqual(0, result.returncode, result.stderr)
        return result.stdout

    def test_reports_slowest_packages_and_analyzed_count(self):
        graph = [
            action("build", "example.org/slow", 60),
            action("build", "example.org/slow_test", 30),
            action("vet", "example.org/slow", 2),
            action("vet", "example.org/slow_test", 1),
            action("build", "example.org/fast", 3),
            action("vet", "example.org/fast", 1),
            action("vet", "example.org/dependency", 5, vetx_only=True),
        ]
        output = self.run_script(json.dumps(graph))
        self.assertIn("analyzed 2 of 2 selected packages", output)
        self.assertNotIn("::warning::", output)
        ranked = [line.split()[-1] for line in output.splitlines() if line.startswith("  ")]
        self.assertEqual(
            ["example.org/slow", "example.org/dependency", "example.org/fast"], ranked
        )
        self.assertIn("95.0s  example.org/slow", output)

    def test_warns_when_a_selected_package_was_not_analyzed(self):
        graph = [action("vet", "example.org/done", 1), action("vet", "example.org/skipped")]
        output = self.run_script(json.dumps(graph))
        self.assertIn("analyzed 1 of 2 selected packages", output)
        self.assertIn("::warning::", output)

    def test_gives_no_analyzed_count_when_vet_failed(self):
        # Go also records times for actions it skipped after a failure.
        graph = [action("vet", "example.org/broken", 1), action("vet", "example.org/skipped", 1)]
        output = self.run_script(json.dumps(graph), vet_status=1)
        self.assertIn("analyzed count unavailable", output)
        self.assertNotIn("of 2 selected", output)
        self.assertIn("example.org/broken", output)

    def test_missing_or_truncated_graph_is_only_a_warning(self):
        for content in (None, '[{"Mode": "vet"', "{}", "[1]"):
            with self.subTest(content=content):
                self.assertIn("::warning::", self.run_script(content))


if __name__ == "__main__":
    unittest.main()
