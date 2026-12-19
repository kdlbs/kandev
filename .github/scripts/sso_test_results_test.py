import importlib.util
import io
import json
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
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


def focused_events():
    events = []
    for package, tests in sorted(RESULTS.PREREQUISITE_FOCUSED_TESTS.items()):
        events.append({"Action": "start", "Package": package})
        for test in sorted(tests, key=lambda name: (name.count("/"), name)):
            events.extend(
                [
                    {"Action": "run", "Package": package, "Test": test},
                    {"Action": "pass", "Package": package, "Test": test},
                ]
            )
        events.append({"Action": "pass", "Package": package})
    return events


def focused_test_events(events, package, test):
    return [
        (index, event)
        for index, event in enumerate(events)
        if event.get("Package") == package and event.get("Test") == test
    ]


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


class PrerequisiteFocusedResultsTests(unittest.TestCase):
    package = "github.com/kandev/kandev/internal/plugins"
    nested_case = "TestSSOV2Contract/incomplete/finish_response_matrix/groups_pagination"

    def test_reviewed_roots_and_case_groups_are_pinned(self):
        self.assertEqual(
            {
                "github.com/kandev/kandev/internal/auth",
                "github.com/kandev/kandev/internal/auth/httpapi",
                "github.com/kandev/kandev/internal/auth/httpmw",
                "github.com/kandev/kandev/internal/backendapp",
                "github.com/kandev/kandev/internal/plugins",
            },
            set(RESULTS.PREREQUISITE_FOCUSED_TESTS),
        )
        all_tests = set().union(*RESULTS.PREREQUISITE_FOCUSED_TESTS.values())
        for name in (
            "TestSSOV2Contract",
            "TestSSOV2Contract/claims",
            "TestSSOV2Contract/claims/approved_fixture_yields_validated_facts",
            "TestSSOV2Contract/claims/current_approval/start/revision_changed_during_RPC",
            "TestSSOV2Contract/claims/compatibility_variants/v2_records_skip_legacy_discovery",
            "TestSSOV2Contract/claims/in-flight_replacement_fails_closed/missing_groups_after_pause_fail_closed",
            "TestSSOV2Contract/incomplete",
            "TestSSOV2Contract/incomplete/valid_boundaries/complete_empty",
            "TestSSOV2Contract/incomplete/finish_response_matrix/groups_absent",
            "TestSSOV2Contract/incomplete/finish_response_matrix/groups_partial",
            "TestSSOV2Contract/incomplete/finish_response_matrix/groups_pagination",
            "TestSSOV2Contract/incomplete/finish_response_matrix/groups_overage",
            "TestSSOV2Contract/incomplete/start_response_matrix/response_mode_query_accepted",
            "TestSSOV2Contract/incomplete/binding_and_pre-dispatch_rejections/disk_bytes_changed",
            "TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding/untrusted_host",
            "TestSSOProvidersForBootGuards/auth_enabled,_plugin_service_present,_no_auth-capable_plugin",
            "TestServiceLoadsDurableSSOMode",
            "TestUsageHistoryDisabledStartupReopensCompletedCursors",
        ):
            self.assertIn(name, all_tests)

    def test_go_event_shapes_are_supported(self):
        results = focused_events()
        results.insert(1, {"Action": "output", "Package": self.package, "Output": "PASS\n"})
        index, _ = focused_test_events(results, self.package, self.nested_case)[-1]
        results[index:index] = [
            {"Action": "output", "Package": self.package, "Test": self.nested_case, "Output": "run\n"},
            {"Action": "pause", "Package": self.package, "Test": self.nested_case},
            {"Action": "cont", "Package": self.package, "Test": self.nested_case},
        ]
        RESULTS.verify_prerequisite_focused(results)

    def test_malformed_event_records_fail_closed(self):
        base = focused_events()
        run_event = focused_test_events(base, self.package, self.nested_case)[0][1]
        cases = (
            (
                "missing action",
                {"Package": base[0]["Package"]},
                "missing or invalid Action",
            ),
            (
                "unknown action",
                {**run_event, "Action": "invalid"},
                "unknown Action",
            ),
            (
                "missing package",
                {"Action": "pass", "Test": self.nested_case},
                "missing or invalid Package",
            ),
            (
                "invalid test field",
                {"Action": "run", "Package": self.package, "Test": 7},
                "invalid Test",
            ),
            (
                "package action with test",
                {"Action": "start", "Package": self.package, "Test": self.nested_case},
                "invalid test Action",
            ),
            (
                "test action without test",
                {"Action": "run", "Package": self.package},
                "invalid package Action",
            ),
            (
                "output without output field",
                {"Action": "output", "Package": self.package, "Test": self.nested_case},
                "invalid Output",
            ),
            (
                "malformed build event",
                {"Action": "build-fail", "Package": self.package},
                "invalid Package or Test fields",
            ),
            (
                "invalid elapsed",
                {"Action": "pass", "Package": self.package, "Elapsed": "bad"},
                "invalid Elapsed",
            ),
            (
                "invalid time",
                {"Action": "pass", "Package": self.package, "Time": 123},
                "invalid Time",
            ),
        )
        for label, event, pattern in cases:
            with self.subTest(label=label):
                with self.assertRaisesRegex(ValueError, pattern):
                    RESULTS.verify_prerequisite_focused([*focused_events(), event])

        with self.assertRaisesRegex(ValueError, "failed results"):
            RESULTS.verify_prerequisite_focused(
                [
                    *focused_events(),
                    {
                        "Action": "build-fail",
                        "ImportPath": "github.com/kandev/kandev/internal/plugins",
                    },
                ]
            )

    def test_complete_package_and_test_names_pass(self):
        results = focused_events()
        RESULTS.verify_prerequisite_focused(results)
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "prerequisite-focused.jsonl"
            path.write_text(
                "".join(json.dumps(event) + "\n" for event in results),
                encoding="utf-8",
            )
            output = io.StringIO()
            with redirect_stdout(output):
                self.assertEqual(
                    0,
                    RESULTS.main(
                        ["verify", "prerequisite-focused", "--jsonl", str(path)]
                    ),
                )
            self.assertIn("prerequisite-focused", output.getvalue())

    def test_empty_selection_fails(self):
        with self.assertRaisesRegex(ValueError, "missing required"):
            RESULTS.verify_prerequisite_focused([])

    def test_missing_named_case_fails(self):
        results = [
            event
            for event in focused_events()
            if not (
                event.get("Package") == self.package
                and event.get("Test") == self.nested_case
            )
        ]
        with self.assertRaisesRegex(ValueError, "missing required"):
            RESULTS.verify_prerequisite_focused(results)

    def test_duplicate_named_case_fails(self):
        results = focused_events()
        index, event = focused_test_events(
            results, self.package, self.nested_case
        )[-1]
        results.insert(index + 1, dict(event))
        with self.assertRaisesRegex(ValueError, "duplicate"):
            RESULTS.verify_prerequisite_focused(results)

    def test_skipped_named_case_fails(self):
        results = focused_events()
        _, event = focused_test_events(results, self.package, self.nested_case)[-1]
        event["Action"] = "skip"
        with self.assertRaisesRegex(ValueError, "skip"):
            RESULTS.verify_prerequisite_focused(results)

    def test_failed_named_case_fails(self):
        results = focused_events()
        _, event = focused_test_events(results, self.package, self.nested_case)[-1]
        event["Action"] = "fail"
        with self.assertRaisesRegex(ValueError, "fail"):
            RESULTS.verify_prerequisite_focused(results)

    def test_package_result_and_unexpected_names_fail(self):
        results = focused_events()
        results[:] = [
            event
            for event in results
            if not (
                event.get("Package") == self.package and "Test" not in event
                and event.get("Action") == "pass"
            )
        ]
        with self.assertRaisesRegex(ValueError, "package result"):
            RESULTS.verify_prerequisite_focused(results)

        results = focused_events()
        results.append(
            {"Action": "pass", "Package": self.package, "Test": "TestUnexpected"}
        )
        with self.assertRaisesRegex(ValueError, "unexpected test names"):
            RESULTS.verify_prerequisite_focused(results)

        results = focused_events()
        results.append({"Action": "pass", "Package": "example/unexpected"})
        with self.assertRaisesRegex(ValueError, "unexpected packages"):
            RESULTS.verify_prerequisite_focused(results)

    def test_malformed_jsonl_fails_closed(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "malformed.jsonl"
            path.write_text('{"Action":"run"\n', encoding="utf-8")
            output = io.StringIO()
            errors = io.StringIO()
            with redirect_stdout(output), redirect_stderr(errors):
                self.assertEqual(
                    1,
                    RESULTS.main(
                        ["verify", "prerequisite-focused", "--jsonl", str(path)]
                    ),
                )
            self.assertIn("SSO verification failed", errors.getvalue())


if __name__ == "__main__":
    unittest.main()
