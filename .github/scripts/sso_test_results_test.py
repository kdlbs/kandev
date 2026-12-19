import importlib.util
import io
import unittest
from contextlib import redirect_stdout
from pathlib import Path


SCRIPT_PATH = Path(__file__).with_name("sso-test-results.py")
SPEC = importlib.util.spec_from_file_location("sso_test_results", SCRIPT_PATH)
assert SPEC is not None and SPEC.loader is not None
RESULTS = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RESULTS)


def events_for(selectors):
    events = []
    for selector in selectors:
        events.extend(
            [
                {"Test": selector, "Action": "run"},
                {"Test": selector, "Action": "pass"},
            ]
        )
    return events


class SSOTestResultsTests(unittest.TestCase):
    def test_exact_selectors_pass(self):
        expected = ("TestExample", "TestExample/case")
        RESULTS.verify_exact_selectors(events_for(expected), expected, "example")

    def test_missing_selector_fails(self):
        expected = ("TestExample", "TestExample/case")
        with self.assertRaisesRegex(ValueError, "missing run event"):
            RESULTS.verify_exact_selectors(events_for(expected[:1]), expected, "example")

    def test_skipped_nested_selector_fails(self):
        expected = ("TestExample",)
        events = events_for(expected) + [{"Test": "TestExample/optional", "Action": "skip"}]
        with self.assertRaisesRegex(ValueError, "unexpected skips"):
            RESULTS.verify_exact_selectors(events, expected, "example")

    def test_unexpected_selector_fails(self):
        expected = ("TestExample",)
        events = events_for(expected) + events_for(("TestOther",))
        with self.assertRaisesRegex(ValueError, "unexpected test roots"):
            RESULTS.verify_exact_selectors(events, expected, "example")

    def test_recovery_gate_requires_every_case(self):
        expected = ("TestOfflineRecoveryPostgresFence",) + RESULTS.RECOVERY_SELECTORS
        RESULTS.verify_exact_selectors(events_for(expected), expected, "recovery")
        with self.assertRaisesRegex(ValueError, "missing run event"):
            RESULTS.verify_exact_selectors(events_for(expected[:-1]), expected, "recovery")

    def test_dsn_only_gate_accepts_only_the_explicit_root_skip(self):
        RESULTS.verify_dsn_only(
            [
                {"Test": "TestOfflineRecoveryPostgresFence", "Action": "run"},
                {
                    "Test": "TestOfflineRecoveryPostgresFence",
                    "Action": "output",
                    "Output": "    set KANDEV_TEST_SSO_RECOVERY_POSTGRES=1 to run PostgreSQL offline recovery fence cases\n",
                },
                {"Test": "TestOfflineRecoveryPostgresFence", "Action": "skip"},
            ]
        )
        with self.assertRaisesRegex(ValueError, "only an explicit root skip"):
            RESULTS.verify_dsn_only(events_for(("TestOfflineRecoveryPostgresFence",)))

    def test_upgrade_report_rejects_wrong_pins_and_cell_sets(self):
        report = {
            "fixture_revision": "upgrade-01-prior-1",
            "prior_revision": "prior",
            "control_revision": RESULTS.CONTROL_REVISION,
            "candidate_revision": "candidate",
            "cells": {
                cell: {
                    "baseline_probes": {"engine_version": "test"},
                    "checkpoints": {
                        checkpoint: {"match_baseline": True}
                        for checkpoint in RESULTS.UPGRADE_CHECKPOINTS["01"]
                    },
                }
                for cell in RESULTS.UPGRADE_CELLS
            },
        }
        path = Path(__file__).with_suffix(".fixture.json")
        try:
            path.write_text(__import__("json").dumps(report), encoding="utf-8")
            RESULTS.verify_upgrade_report(path, "01", "prior", "candidate")
            report["control_revision"] = "unexpected"
            path.write_text(__import__("json").dumps(report), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "control"):
                RESULTS.verify_upgrade_report(path, "01", "prior", "candidate")
            report["control_revision"] = RESULTS.CONTROL_REVISION
            report["cells"][RESULTS.UPGRADE_CELLS[0]]["checkpoints"].pop("restart-2")
            path.write_text(__import__("json").dumps(report), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "checkpoints ="):
                RESULTS.verify_upgrade_report(path, "01", "prior", "candidate")
        finally:
            path.unlink(missing_ok=True)

    def test_backendapp_selector_uses_test_roots_without_slash_regexes(self):
        output = io.StringIO()
        with redirect_stdout(output):
            self.assertEqual(0, RESULTS.main(["selector", "backendapp"]))
        self.assertNotIn("/", output.getvalue())
        self.assertIn("TestSSOAccountLifecycle", output.getvalue())


if __name__ == "__main__":
    unittest.main()
