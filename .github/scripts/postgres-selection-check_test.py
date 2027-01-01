#!/usr/bin/env python3
"""Contracts for the PostgreSQL selection backstop."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("postgres-selection-check.py")
PACKAGE = "github.com/kandev/kandev/internal/db"


def skipped(name, reason, package=PACKAGE):
    return [{"Action": "output", "Package": package, "Test": name, "Output": reason + "\n"},
            {"Action": "skip", "Package": package, "Test": name}]


class PostgresSelectionCheckTests(unittest.TestCase):
    def check(self, events, selected=("TestSelected",)):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "tests.txt").write_text("".join(f"{PACKAGE} {name}\n" for name in selected))
            (root / "packages.txt").write_text("internal/db\n")
            (root / "results").mkdir()
            (root / "results/test-results-1.json").write_text(
                "not json\n" + "".join(json.dumps(event) + "\n" for event in events))
            return subprocess.run(
                [sys.executable, str(SCRIPT), "--selection", str(root / "tests.txt"),
                 "--packages", str(root / "packages.txt"), "--results", str(root / "results")],
                capture_output=True, text=True, timeout=60)

    def test_selected_subtests_unrelated_skips_and_unlisted_packages_pass(self):
        result = self.check(
            skipped("TestSelected/postgres", "set KANDEV_TEST_POSTGRES_DSN to run Postgres tests")
            + skipped("TestWindowsOnly", "requires windows")
            + skipped("TestElsewhere", "set KANDEV_TEST_POSTGRES_DSN", PACKAGE + "/other"))
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_unselected_postgres_skip_fails_and_names_the_test(self):
        for reason in ("set KANDEV_TEST_POSTGRES_DSN to run", "PostgreSQL DSN not set"):
            result = self.check(skipped("TestForgotten/sub", reason))
            self.assertEqual(result.returncode, 1, reason)
            self.assertIn("TestForgotten", result.stdout)

    def test_missing_results_or_selection_fails(self):
        self.assertEqual(self.check([]).returncode, 1)
        self.assertEqual(self.check(skipped("TestA", "windows"), selected=()).returncode, 1)


if __name__ == "__main__":
    unittest.main()
