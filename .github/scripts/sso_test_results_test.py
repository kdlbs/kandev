import base64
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


def unit_grant_events():
    events = []
    for package, tests in sorted(RESULTS.UNIT_GRANT_TESTS.items()):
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


def managed_slot_events():
    package = RESULTS.MANAGED_SLOT_PACKAGE
    events = [{"Action": "start", "Package": package}]
    root = "TestSSOManagedSlot06"
    events.append({"Action": "run", "Package": package, "Test": root})
    for engine in ("sqlite", "postgres"):
        engine_root = f"{root}/{engine}"
        events.append({"Action": "run", "Package": package, "Test": engine_root})
        for leaf in RESULTS.MANAGED_SLOT_LEAVES:
            name = f"{engine_root}/{leaf}"
            events.extend(
                [
                    {"Action": "run", "Package": package, "Test": name},
                    {"Action": "pass", "Package": package, "Test": name},
                ]
            )
        events.append({"Action": "pass", "Package": package, "Test": engine_root})
    events.extend(
        [
            {"Action": "pass", "Package": package, "Test": root},
            {"Action": "pass", "Package": package},
        ]
    )
    return events


def package_test_events(events, package, test):
    return [
        (index, event)
        for index, event in enumerate(events)
        if event.get("Package") == package and event.get("Test") == test
    ]


def order03_upgrade_report():
    prior, candidate = "prior", "candidate"
    control = RESULTS.UPGRADE_CONTROL_REVISIONS["03"]
    revisions = {"prior": prior, "control": control, "candidate": candidate}
    schema_checkpoints = {
        "upgrade", "restart-1", "restart-2", "unsupported-opt-in",
        "interrupt-retry-1", "interrupt-retry-2",
        "interrupt-after-commit-before-version-ack",
        "post-commit-retry-1", "post-commit-retry-2",
    }
    cells = {}
    for name in RESULTS.UPGRADE_CELLS:
        engine = name.split("/", 1)[0]
        mode = "disabled" if "auth-off" in name else "enabled"
        digest = "baseline-probe-digest"
        checkpoints = {}
        for checkpoint in sorted(RESULTS.UPGRADE_CHECKPOINTS["03"]):
            details = {
                "build": RESULTS.UPGRADE_ORDER03_BUILDS.get(checkpoint, "candidate"),
                "engine": engine,
            }
            if checkpoint in schema_checkpoints:
                details["sso_unit_grant_schema_version"] = "2"
            if checkpoint in {"upgrade", "restart-1", "restart-2"}:
                details["sso_mode"] = "legacy"
            if checkpoint == "unsupported-opt-in":
                details["legacy_login_unchanged"] = "true"
            if checkpoint == "interrupt-before-commit":
                details["failure"] = "SSO unit grant schema version constraint"
            if checkpoint in {"interrupt-retry-1", "interrupt-after-commit-before-version-ack"}:
                details["outer_version"] = prior
            if checkpoint == "interrupt-retry-2":
                details["duplicate_rows"] = "0"
            if checkpoint in {"post-commit-retry-1", "post-commit-retry-2"}:
                details["outer_version"] = candidate
                details["duplicate_rows"] = "0"
            checkpoints[checkpoint] = {
                "revision": revisions[RESULTS.UPGRADE_ORDER03_BUILD_REVISIONS.get(checkpoint, "candidate")],
                "schema_version": revisions[RESULTS.UPGRADE_ORDER03_SCHEMA_MARKERS[checkpoint]],
                "table_count": 20,
                "table_digest": "table-digest",
                "file_digest": "file-digest",
                "probe_digest": digest if checkpoint in RESULTS.UPGRADE_ORDER03_PROBE_CHECKPOINTS else "",
                "match_baseline": RESULTS.UPGRADE_ORDER03_MATCH_BASELINE[checkpoint],
                "details": details,
            }
        cells[name] = {
            "engine": engine,
            "engine_version": f"{engine}:test",
            "baseline_probes": {
                "readiness": True,
                "engine_version": f"{engine}:test",
                "auth_mode": mode,
                "state_mode": mode,
                "admin_count": "1",
                "settings": {"seed.setting.theme": "dark"},
                "logins": {"admin-old": "ok:seed-user-admin"},
                "credentials": {"session-valid": "ok:seed-user-admin"},
                "identity_links": {"legacy-subject": "ok:seed-user-legacy"},
                "roles": ["seed-user-admin|admin|active||true"],
                "manual_grants": ["unit|user|viewer"],
                "workspace_access": ["user|workspace|viewer"],
                "sso_providers": (
                    ["legacy-oidc|/api/plugins/legacy-sso-plugin/webhooks/initiate"]
                    if "legacy-plugin" in name else None
                ),
            },
            "checkpoints": checkpoints,
        }
    return {
        "fixture_revision": "upgrade-03-prior-1",
        "prior_revision": prior,
        "control_revision": control,
        "candidate_revision": candidate,
        "cells": cells,
    }


def order04_upgrade_report():
    prior, candidate = "prior", "candidate"
    control = RESULTS.UPGRADE_CONTROL_REVISIONS["04"]
    revisions = {"prior": prior, "control": control, "candidate": candidate}
    cells = {}
    for name in RESULTS.UPGRADE_CELLS:
        engine = name.split("/", 1)[0]
        mode = "disabled" if "auth-off" in name else "enabled"
        digest = "baseline-probe-digest"
        checkpoints = {}
        for checkpoint in sorted(RESULTS.UPGRADE_ORDER04_CHECKPOINTS):
            details = {
                "build": RESULTS.UPGRADE_ORDER04_BUILDS.get(checkpoint, "candidate"),
                "engine": engine,
            }
            if checkpoint in {"upgrade", "restart-1", "restart-2"}:
                details["auth_sso_schema_version"] = "3"
                details["sso_unit_grant_schema_version"] = "2"
                details["sso_mode"] = "legacy"
            if checkpoint == "unsupported-opt-in":
                details["auth_sso_schema_version"] = "3"
                details["sso_unit_grant_schema_version"] = "2"
                details["legacy_login_unchanged"] = "true"
                details["declared_v2_files"] = "1"
            if checkpoint == "auth-interrupt-before-commit":
                details["failure"] = "SSO schema version constraint"
                details["auth_sso_schema_version"] = "0"
                details["outer_version"] = prior
            if checkpoint in {"auth-interrupt-retry-1", "auth-interrupt-retry-2"}:
                details["auth_sso_schema_version"] = "3"
                details["outer_version"] = prior
            if checkpoint == "auth-interrupt-retry-2":
                details["duplicate_rows"] = "0"
            if checkpoint == "auth-interrupt-after-commit-before-version-ack":
                details["auth_sso_schema_version"] = "3"
                details["outer_version"] = prior
                details["table_present"] = "true"
            if checkpoint in {"auth-post-commit-retry-1", "auth-post-commit-retry-2"}:
                details["auth_sso_schema_version"] = "3"
                details["sso_unit_grant_schema_version"] = "2"
                details["outer_version"] = candidate
                details["duplicate_rows"] = "0"
            if checkpoint == "orgunit-interrupt-before-commit":
                details["failure"] = "SSO unit grant schema version constraint"
                details["auth_sso_schema_version"] = "1"
                details["sso_unit_grant_schema_version"] = "0"
                details["outer_version"] = prior
            if checkpoint in {"orgunit-interrupt-retry-1", "orgunit-interrupt-retry-2"}:
                details["auth_sso_schema_version"] = "1"
                details["sso_unit_grant_schema_version"] = "2"
                details["outer_version"] = prior
            if checkpoint == "orgunit-interrupt-retry-2":
                details["duplicate_rows"] = "0"
            if checkpoint == "orgunit-interrupt-after-commit-before-version-ack":
                details["auth_sso_schema_version"] = "1"
                details["sso_unit_grant_schema_version"] = "2"
                details["outer_version"] = prior
                details["table_present"] = "true"
            if checkpoint in {"orgunit-post-commit-retry-1", "orgunit-post-commit-retry-2"}:
                details["auth_sso_schema_version"] = "3"
                details["sso_unit_grant_schema_version"] = "2"
                details["outer_version"] = candidate
                details["duplicate_rows"] = "0"
            checkpoints[checkpoint] = {
                "revision": revisions[RESULTS.UPGRADE_ORDER04_BUILD_REVISIONS.get(checkpoint, "candidate")],
                "schema_version": revisions[RESULTS.UPGRADE_ORDER04_SCHEMA_MARKERS[checkpoint]],
                "table_count": 40,
                "table_digest": "table-digest",
                "file_digest": "file-digest",
                "probe_digest": digest if checkpoint in RESULTS.UPGRADE_ORDER04_PROBE_CHECKPOINTS else "",
                "match_baseline": RESULTS.UPGRADE_ORDER04_MATCH_BASELINE[checkpoint],
                "details": details,
            }
        cells[name] = {
            "engine": engine,
            "engine_version": f"{engine}:test",
            "baseline_probes": {
                "readiness": True,
                "engine_version": f"{engine}:test",
                "auth_mode": mode,
                "state_mode": mode,
                "admin_count": "1",
                "settings": {"seed.setting.theme": "dark"},
                "logins": {"admin-old": "ok:seed-user-admin"},
                "credentials": {"session-valid": "ok:seed-user-admin"},
                "identity_links": {"legacy-subject": "ok:seed-user-legacy"},
                "roles": ["seed-user-admin|admin|active||true"],
                "manual_grants": ["unit|user|viewer"],
                "workspace_access": ["user|workspace|viewer"],
                "sso_providers": (
                    ["legacy-oidc|/api/plugins/legacy-sso-plugin/webhooks/initiate"]
                    if "legacy-plugin" in name else None
                ),
            },
            "checkpoints": checkpoints,
        }
    return {
        "fixture_revision": "upgrade-04-prior-1",
        "prior_revision": prior,
        "control_revision": control,
        "candidate_revision": candidate,
        "cells": cells,
    }


def order05_upgrade_report():
    prior, candidate = "prior", "candidate"
    control = RESULTS.UPGRADE_CONTROL_REVISIONS["05"]
    revisions = {"prior": prior, "control": control, "candidate": candidate}
    cells = {}
    for name in RESULTS.UPGRADE_CELLS:
        engine = name.split("/", 1)[0]
        mode = "disabled" if "auth-off" in name else "enabled"
        digest = "baseline-probe-digest"
        checkpoints = {}
        for checkpoint in sorted(RESULTS.UPGRADE_ORDER05_CHECKPOINTS):
            details = {
                "build": RESULTS.UPGRADE_ORDER05_BUILDS.get(checkpoint, "candidate"),
                "engine": engine,
            }
            if checkpoint in {"upgrade", "restart-1", "restart-2"}:
                details.update({
                    "auth_sso_schema_version": "3",
                    "sso_unit_grant_schema_version": "2",
                    "sso_mode": "legacy",
                })
            if checkpoint == "unsupported-opt-in":
                details.update({
                    "auth_sso_schema_version": "3",
                    "sso_unit_grant_schema_version": "2",
                    "legacy_login_unchanged": "true",
                    "declared_v2_files": "1",
                })
            if checkpoint == "auth-interrupt-before-commit":
                details.update({
                    "failure": "SSO schema version constraint",
                    "auth_sso_schema_version": "2",
                    "outer_version": prior,
                })
            if checkpoint in {"auth-interrupt-retry-1", "auth-interrupt-retry-2"}:
                details.update({"auth_sso_schema_version": "3", "outer_version": prior})
            if checkpoint == "auth-interrupt-retry-2":
                details["duplicate_rows"] = "0"
            if checkpoint == "auth-interrupt-after-commit-before-version-ack":
                details.update({
                    "auth_sso_schema_version": "3",
                    "outer_version": prior,
                    "table_present": "true",
                })
            if checkpoint in {"auth-post-commit-retry-1", "auth-post-commit-retry-2"}:
                details.update({
                    "auth_sso_schema_version": "3",
                    "sso_unit_grant_schema_version": "2",
                    "outer_version": candidate,
                    "duplicate_rows": "0",
                })
            checkpoints[checkpoint] = {
                "revision": revisions[RESULTS.UPGRADE_ORDER05_BUILD_REVISIONS.get(checkpoint, "candidate")],
                "schema_version": revisions[RESULTS.UPGRADE_ORDER05_SCHEMA_MARKERS[checkpoint]],
                "table_count": 40,
                "table_digest": "table-digest",
                "file_digest": "file-digest",
                "probe_digest": digest if checkpoint in RESULTS.UPGRADE_ORDER05_PROBE_CHECKPOINTS else "",
                "match_baseline": RESULTS.UPGRADE_ORDER05_MATCH_BASELINE[checkpoint],
                "details": details,
            }
        cells[name] = {
            "engine": engine,
            "engine_version": f"{engine}:test",
            "baseline_probes": {
                "readiness": True,
                "engine_version": f"{engine}:test",
                "auth_mode": mode,
                "state_mode": mode,
                "admin_count": "1",
                "settings": {"seed.setting.theme": "dark"},
                "logins": {"admin-old": "ok:seed-user-admin"},
                "credentials": {"session-valid": "ok:seed-user-admin"},
                "identity_links": {"legacy-subject": "ok:seed-user-legacy"},
                "roles": ["seed-user-admin|admin|active||true"],
                "manual_grants": ["unit|user|viewer"],
                "workspace_access": ["user|workspace|viewer"],
                "sso_providers": (
                    ["legacy-oidc|/api/plugins/legacy-sso-plugin/webhooks/initiate"]
                    if "legacy-plugin" in name else None
                ),
            },
            "checkpoints": checkpoints,
        }
    return {
        "fixture_revision": "upgrade-05-prior-1",
        "prior_revision": prior,
        "control_revision": control,
        "candidate_revision": candidate,
        "cells": cells,
    }


def refresh_events(include_extra=True):
    package = RESULTS.REFRESH_PACKAGE
    tests = sorted(RESULTS.refresh_required_tests(), key=lambda name: (name.count("/"), name))
    events = [{"Action": "start", "Package": package}]
    for test in tests:
        events.extend(
            [
                {"Action": "run", "Package": package, "Test": test},
                {"Action": "pass", "Package": package, "Test": test},
            ]
        )
    if include_extra:
        for test in (
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04",
            "TestSSOUpgradeManifestPinsHistoricalRevision",
            "TestSSOUpgradeManifestPinsHistoricalRevision/04",
        ):
            events.extend(
                [
                    {"Action": "run", "Package": package, "Test": test},
                    {"Action": "pass", "Package": package, "Test": test},
                ]
            )
    events.append({"Action": "pass", "Package": package})
    return events


def refresh_test_events(events, test):
    return [
        (index, event)
        for index, event in enumerate(events)
        if event.get("Package") == RESULTS.REFRESH_PACKAGE and event.get("Test") == test
    ]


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

    def test_order03_upgrade_report_requires_identity_and_outcomes(self):
        report = order03_upgrade_report()
        path = Path(__file__).with_suffix(".order03.fixture.json")
        try:
            path.write_text(json.dumps(report), encoding="utf-8")
            RESULTS.verify_upgrade_report(path, "03", "prior", "candidate")

            def reject(mutate, pattern):
                candidate = order03_upgrade_report()
                mutate(candidate)
                path.write_text(json.dumps(candidate), encoding="utf-8")
                with self.assertRaisesRegex(ValueError, pattern):
                    RESULTS.verify_upgrade_report(path, "03", "prior", "candidate")

            reject(lambda r: r.__setitem__("control_revision", RESULTS.CONTROL_REVISION), "control")
            reject(lambda r: r.__setitem__("prior_revision", "other"), "prior")
            reject(lambda r: r.__setitem__("fixture_revision", "upgrade-02-prior-1"), "fixture")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["checkpoints"].pop("post-commit-retry-2"), "checkpoints =")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["checkpoints"]["interrupt-before-commit"].__setitem__("match_baseline", True), "match_baseline")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["checkpoints"]["upgrade"].__setitem__("schema_version", "other"), "schema_version")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["checkpoints"]["upgrade"].__setitem__("probe_digest", "wrong"), "probe_digest")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["checkpoints"]["upgrade"]["details"].pop("sso_unit_grant_schema_version"), "grant schema version")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["checkpoints"]["interrupt-retry-1"]["details"].pop("outer_version"), "outer_version")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["baseline_probes"].__setitem__("readiness", False), "readiness")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["baseline_probes"].__setitem__("engine_version", "postgres:test"), "engine version")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["baseline_probes"].__setitem__("state_mode", "other"), "auth/state mode")
            reject(lambda r: r["cells"][RESULTS.UPGRADE_CELLS[0]]["baseline_probes"].__setitem__("sso_providers", "bad"), "sso_providers is malformed")
            reject(lambda r: next(cell for name, cell in r["cells"].items() if "legacy-plugin" in name)["baseline_probes"].__setitem__("sso_providers", None), "missing the legacy fixture provider")
        finally:
            path.unlink(missing_ok=True)


    def test_order04_upgrade_report_requires_identity_and_migration_outcomes(self):
        report = order04_upgrade_report()
        path = Path(__file__).with_suffix(".order04.fixture.json")
        try:
            path.write_text(json.dumps(report), encoding="utf-8")
            RESULTS.verify_upgrade_report(path, "04", "prior", "candidate")

            def reject(mutate, pattern):
                candidate = order04_upgrade_report()
                mutate(candidate)
                path.write_text(json.dumps(candidate), encoding="utf-8")
                with self.assertRaisesRegex(ValueError, pattern):
                    RESULTS.verify_upgrade_report(path, "04", "prior", "candidate")

            cell = RESULTS.UPGRADE_CELLS[0]
            reject(lambda r: r.__setitem__("control_revision", RESULTS.CONTROL_REVISION), "control")
            reject(lambda r: r["cells"][cell]["checkpoints"].pop("auth-post-commit-retry-2"), "checkpoints =")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-interrupt-before-commit"].__setitem__("match_baseline", True), "match_baseline")
            reject(lambda r: r["cells"][cell]["checkpoints"]["orgunit-interrupt-before-commit"].__setitem__("schema_version", "candidate"), "schema_version")
            reject(lambda r: r["cells"][cell]["checkpoints"]["upgrade"]["details"].pop("auth_sso_schema_version"), "auth_sso_schema_version")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-interrupt-before-commit"]["details"].pop("failure"), "failure")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-interrupt-retry-1"]["details"].__setitem__("outer_version", "candidate"), "outer_version")
            reject(lambda r: r["cells"][cell]["checkpoints"]["orgunit-interrupt-before-commit"]["details"].__setitem__("sso_unit_grant_schema_version", "1"), "sso_unit_grant_schema_version")
            reject(lambda r: r["cells"][cell]["checkpoints"]["orgunit-post-commit-retry-1"]["details"].pop("duplicate_rows"), "duplicate_rows")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-post-commit-retry-1"].__setitem__("probe_digest", ""), "probe_digest")
        finally:
            path.unlink(missing_ok=True)


    def test_order05_upgrade_report_requires_identity_and_migration_outcomes(self):
        report = order05_upgrade_report()
        path = Path(__file__).with_suffix(".order05.fixture.json")
        try:
            path.write_text(json.dumps(report), encoding="utf-8")
            RESULTS.verify_upgrade_report(path, "05", "prior", "candidate")

            def reject(mutate, pattern):
                candidate = order05_upgrade_report()
                mutate(candidate)
                path.write_text(json.dumps(candidate), encoding="utf-8")
                with self.assertRaisesRegex(ValueError, pattern):
                    RESULTS.verify_upgrade_report(path, "05", "prior", "candidate")

            cell = RESULTS.UPGRADE_CELLS[0]
            reject(lambda r: r.__setitem__("control_revision", RESULTS.CONTROL_REVISION), "control")
            reject(lambda r: r["cells"][cell]["checkpoints"].pop("auth-post-commit-retry-2"), "checkpoints =")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-interrupt-before-commit"].__setitem__("match_baseline", True), "match_baseline")
            reject(lambda r: r["cells"][cell]["checkpoints"]["upgrade"]["details"].pop("auth_sso_schema_version"), "auth_sso_schema_version")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-interrupt-before-commit"]["details"].pop("failure"), "failure")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-interrupt-retry-1"]["details"].__setitem__("outer_version", "candidate"), "outer_version")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-post-commit-retry-1"]["details"].pop("duplicate_rows"), "duplicate_rows")
            reject(lambda r: r["cells"][cell]["checkpoints"]["auth-post-commit-retry-1"].__setitem__("probe_digest", ""), "probe_digest")
        finally:
            path.unlink(missing_ok=True)


class ManagedSlotResultsTests(unittest.TestCase):
    CANDIDATE = "a" * 40

    def test_exact_engine_and_leaf_set_passes_in_order(self):
        required = RESULTS.managed_slot_required_tests()
        self.assertEqual(1 + 2 * (1 + len(RESULTS.MANAGED_SLOT_LEAVES)), len(required))
        for engine in ("sqlite", "postgres"):
            for leaf in RESULTS.MANAGED_SLOT_LEAVES:
                self.assertIn(f"TestSSOManagedSlot06/{engine}/{leaf}", required)
        RESULTS.verify_managed_slot_06(
            managed_slot_events(), self.CANDIDATE, self.CANDIDATE, self.CANDIDATE
        )

    def test_missing_duplicate_skipped_unexpected_or_out_of_order_events_fail(self):
        events = managed_slot_events()
        leaf = "TestSSOManagedSlot06/sqlite/matching-slot"
        for mutated, diagnostic in (
            ([event for event in events if event.get("Test") != leaf], "missing required tests"),
            ([*events, dict(next(event for event in events if event.get("Test") == leaf and event.get("Action") == "run"))], "duplicate actions"),
        ):
            with self.subTest(diagnostic=diagnostic):
                with self.assertRaisesRegex(ValueError, diagnostic):
                    RESULTS.verify_managed_slot_06(
                        mutated, self.CANDIDATE, self.CANDIDATE, self.CANDIDATE
                    )

        skipped = [dict(event) for event in events]
        target = next(
            event for event in skipped
            if event.get("Test") == leaf and event.get("Action") == "pass"
        )
        target["Action"] = "skip"
        with self.assertRaisesRegex(ValueError, "unexpected skips"):
            RESULTS.verify_managed_slot_06(
                skipped, self.CANDIDATE, self.CANDIDATE, self.CANDIDATE
            )

        unexpected = [dict(event) for event in events]
        terminal = next(event for event in unexpected if event.get("Test") == "TestSSOManagedSlot06")
        unexpected.insert(unexpected.index(terminal), {
            "Action": "run", "Package": RESULTS.MANAGED_SLOT_PACKAGE,
            "Test": "TestSSOManagedSlot06/sqlite/unexpected",
        })
        with self.assertRaisesRegex(ValueError, "unexpected test names"):
            RESULTS.verify_managed_slot_06(
                unexpected, self.CANDIDATE, self.CANDIDATE, self.CANDIDATE
            )

        reordered = managed_slot_events()
        run_indexes = [
            index for index, event in enumerate(reordered)
            if event.get("Test") == "TestSSOManagedSlot06/sqlite/bulk" and event.get("Action") == "run"
        ]
        target_index = run_indexes[0]
        event = reordered.pop(target_index)
        reordered.insert(target_index + 1, event)
        with self.assertRaisesRegex(ValueError, "incomplete or invalid sequence"):
            RESULTS.verify_managed_slot_06(
                reordered, self.CANDIDATE, self.CANDIDATE, self.CANDIDATE
            )

    def test_stale_identity_and_missing_package_pass_fail(self):
        with self.assertRaisesRegex(ValueError, "stale candidate identity"):
            RESULTS.verify_managed_slot_06(managed_slot_events(), self.CANDIDATE, "b" * 40, self.CANDIDATE)
        missing_package_pass = [
            event for event in managed_slot_events()
            if not (event.get("Action") == "pass" and event.get("Package") == RESULTS.MANAGED_SLOT_PACKAGE and "Test" not in event)
        ]
        with self.assertRaisesRegex(ValueError, "package result"):
            RESULTS.verify_managed_slot_06(
                missing_package_pass, self.CANDIDATE, self.CANDIDATE, self.CANDIDATE
            )

    def test_cli_requires_and_checks_all_three_candidate_identities(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "managed-slot-06.jsonl"
            path.write_text("".join(json.dumps(event) + "\n" for event in managed_slot_events()), encoding="utf-8")
            args = ["verify", "managed-slot-06", "--jsonl", str(path)]
            with self.assertRaises(SystemExit):
                RESULTS.main(args)
            output = io.StringIO()
            with redirect_stdout(output):
                self.assertEqual(0, RESULTS.main(args + [
                    "--candidate", self.CANDIDATE, "--checkout", self.CANDIDATE,
                    "--recorded-head", self.CANDIDATE,
                ]))
            self.assertIn("managed-slot-06", output.getvalue())


class RefreshResultsTests(unittest.TestCase):
    def test_refresh_paths_pass_with_both_engines_and_optional_upgrade_controls(self):
        results = refresh_events(include_extra=True)
        RESULTS.verify_refresh(results)
        RESULTS.verify_refresh(refresh_events(include_extra=False))
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "refresh.jsonl"
            path.write_text("".join(json.dumps(event) + "\n" for event in results), encoding="utf-8")
            output = io.StringIO()
            with redirect_stdout(output):
                self.assertEqual(0, RESULTS.main(["verify", "refresh", "--jsonl", str(path)]))
            self.assertIn("refresh", output.getvalue())

    def test_refresh_requires_every_named_case_and_engine(self):
        required = RESULTS.refresh_required_tests()
        for case in (
            "TestSSORefresh/sqlite/replace/exact-replacement",
            "TestSSORefresh/postgres/replace/exact-replacement",
            "TestSSORefresh/postgres/rollback/lost-acknowledgement",
            "TestSSORefresh/sqlite/deadline/idle-and-queued-socket",
            "TestSSORefresh/postgres/tenant-delete-fence-04/interrupted-cleanup",
            "TestSSORefresh/sqlite/binding-config-04/restart-and-reapproval",
        ):
            self.assertIn(case, required)
        for case in required:
            results = [event for event in refresh_events() if event.get("Test") != case]
            with self.subTest(case=case):
                with self.assertRaisesRegex(ValueError, "missing required"):
                    RESULTS.verify_refresh(results)

    def test_refresh_rejects_duplicate_skipped_failed_missing_package_and_unexpected(self):
        case = "TestSSORefresh/sqlite/replace/exact-replacement"
        results = refresh_events()
        index, event = refresh_test_events(results, case)[-1]
        results.insert(index + 1, dict(event))
        with self.assertRaisesRegex(ValueError, "duplicate"):
            RESULTS.verify_refresh(results)

        results = refresh_events()
        _, event = refresh_test_events(results, case)[-1]
        event["Action"] = "skip"
        with self.assertRaisesRegex(ValueError, "skip"):
            RESULTS.verify_refresh(results)

        results = refresh_events()
        _, event = refresh_test_events(results, case)[-1]
        event["Action"] = "fail"
        with self.assertRaisesRegex(ValueError, "fail"):
            RESULTS.verify_refresh(results)

        results = [
            event
            for event in refresh_events()
            if not (event.get("Package") == RESULTS.REFRESH_PACKAGE and "Test" not in event and event.get("Action") == "pass")
        ]
        with self.assertRaisesRegex(ValueError, "package result"):
            RESULTS.verify_refresh(results)

        results = refresh_events()
        results.append({"Action": "pass", "Package": RESULTS.REFRESH_PACKAGE, "Test": "TestUnexpected"})
        with self.assertRaisesRegex(ValueError, "unexpected test names"):
            RESULTS.verify_refresh(results)

        results = refresh_events()
        results.append({"Action": "pass", "Package": "example/unexpected"})
        with self.assertRaisesRegex(ValueError, "unexpected packages"):
            RESULTS.verify_refresh(results)

        results = refresh_events()
        results.append({"Action": "build-fail", "ImportPath": "github.com/kandev/kandev/internal/backendapp"})
        with self.assertRaisesRegex(ValueError, "build"):
            RESULTS.verify_refresh(results)


class UnitGrantResultsTests(unittest.TestCase):
    orgunit = "github.com/kandev/kandev/internal/orgunit"
    backendapp = "github.com/kandev/kandev/internal/backendapp"
    missing_case = "TestSSOGrantSources/postgres/migration-replay"
    comparator_case = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/grant-emptiness"

    def test_reviewed_packages_and_case_groups_are_pinned(self):
        self.assertEqual({self.orgunit, self.backendapp}, set(RESULTS.UNIT_GRANT_TESTS))
        all_tests = set().union(*RESULTS.UNIT_GRANT_TESTS.values())
        for name in (
            "TestSSOGrantSources",
            "TestSSOGrantSources/sqlite",
            "TestSSOGrantSources/sqlite/sources",
            "TestSSOGrantSources/sqlite/authority",
            "TestSSOGrantSources/sqlite/unit-delete",
            "TestSSOGrantSources/sqlite/migration-replay",
            "TestSSOGrantSources/postgres",
            "TestSSOGrantSources/postgres/sources",
            "TestSSOGrantSources/postgres/authority",
            "TestSSOGrantSources/postgres/unit-delete",
            "TestSSOGrantSources/postgres/migration-replay",
            "TestSSOUnitGrantWorkspaceAccess/sqlite/workspace-entry-points",
            "TestSSOUnitGrantWorkspaceAccess/sqlite/tenant-delete",
            "TestSSOUnitGrantWorkspaceAccess/postgres/workspace-entry-points",
            "TestSSOUnitGrantWorkspaceAccess/postgres/tenant-delete",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/valid",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/credential-result",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/access-result",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/grant-emptiness",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/unexpected-schema",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/valid",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/wrong-backfill",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/missing-audit-index",
            "TestSSOUpgradeManifestPinsHistoricalRevision/03",
            "TestSSOUpgradeManifestPinsHistoricalRevision/04",
        ):
            self.assertIn(name, all_tests)

    def test_complete_package_and_test_names_pass(self):
        results = unit_grant_events()
        RESULTS.verify_unit_grants(results)
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "unit-grants.jsonl"
            path.write_text(
                "".join(json.dumps(event) + "\n" for event in results),
                encoding="utf-8",
            )
            output = io.StringIO()
            with redirect_stdout(output):
                self.assertEqual(
                    0, RESULTS.main(["verify", "unit-grants", "--jsonl", str(path)])
                )
            self.assertIn("unit-grants", output.getvalue())

    def test_malformed_event_records_fail_closed(self):
        cases = (
            ({"Package": self.orgunit}, "missing or invalid Action"),
            ({"Action": "invalid", "Package": self.orgunit}, "unknown Action"),
            ({"Action": "run", "Test": self.missing_case}, "missing or invalid Package"),
            ({"Action": "run", "Package": self.orgunit, "Test": 7}, "invalid Test"),
            ({"Action": "start", "Package": self.orgunit, "Test": self.missing_case}, "invalid test Action"),
            ({"Action": "run", "Package": self.orgunit}, "invalid package Action"),
            ({"Action": "output", "Package": self.orgunit, "Test": self.missing_case}, "invalid Output"),
            ({"Action": "build-fail", "Package": self.orgunit}, "invalid Package or Test fields"),
            ({"Action": "pass", "Package": self.orgunit, "Elapsed": "bad"}, "invalid Elapsed"),
        )
        for event, pattern in cases:
            with self.subTest(event=event):
                with self.assertRaisesRegex(ValueError, pattern):
                    RESULTS.verify_unit_grants([*unit_grant_events(), event])

    def test_empty_selection_fails(self):
        with self.assertRaisesRegex(ValueError, "missing required"):
            RESULTS.verify_unit_grants([])

    def test_missing_named_case_fails(self):
        results = [
            event
            for event in unit_grant_events()
            if not (
                event.get("Package") == self.orgunit
                and event.get("Test") == self.missing_case
            )
        ]
        with self.assertRaisesRegex(ValueError, "missing required"):
            RESULTS.verify_unit_grants(results)

    def test_duplicate_named_case_fails(self):
        results = unit_grant_events()
        index, event = package_test_events(results, self.backendapp, self.comparator_case)[-1]
        results.insert(index + 1, dict(event))
        with self.assertRaisesRegex(ValueError, "duplicate"):
            RESULTS.verify_unit_grants(results)

    def test_skipped_named_case_fails(self):
        results = unit_grant_events()
        _, event = package_test_events(results, self.backendapp, self.comparator_case)[-1]
        event["Action"] = "skip"
        with self.assertRaisesRegex(ValueError, "skip"):
            RESULTS.verify_unit_grants(results)

    def test_failed_named_case_fails(self):
        results = unit_grant_events()
        _, event = package_test_events(results, self.orgunit, self.missing_case)[-1]
        event["Action"] = "fail"
        with self.assertRaisesRegex(ValueError, "fail"):
            RESULTS.verify_unit_grants(results)

    def test_package_result_and_unexpected_names_fail(self):
        results = unit_grant_events()
        results[:] = [
            event
            for event in results
            if not (
                event.get("Package") == self.orgunit and "Test" not in event
                and event.get("Action") == "pass"
            )
        ]
        with self.assertRaisesRegex(ValueError, "package result"):
            RESULTS.verify_unit_grants(results)

        results = unit_grant_events()
        results.append({"Action": "pass", "Package": self.orgunit, "Test": "TestUnexpected"})
        with self.assertRaisesRegex(ValueError, "unexpected test names"):
            RESULTS.verify_unit_grants(results)

        results = unit_grant_events()
        results.append({"Action": "pass", "Package": "example/unexpected"})
        with self.assertRaisesRegex(ValueError, "unexpected packages"):
            RESULTS.verify_unit_grants(results)

    def test_malformed_jsonl_fails_closed(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "malformed.jsonl"
            path.write_text('{"Action":"run"\n', encoding="utf-8")
            output = io.StringIO()
            errors = io.StringIO()
            with redirect_stdout(output), redirect_stderr(errors):
                self.assertEqual(
                    1, RESULTS.main(["verify", "unit-grants", "--jsonl", str(path)])
                )
            self.assertIn("SSO verification failed", errors.getvalue())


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


class AccessUiCheckerProfileTests(unittest.TestCase):
    package = RESULTS.ACCESS_UI_PACKAGE

    def events(self, tests: frozenset[str]) -> list[dict]:
        events = [{"Action": "start", "Package": self.package}]
        for test in sorted(tests, key=lambda name: (name.count("/"), name)):
            events.extend(
                [
                    {"Action": "run", "Package": self.package, "Test": test},
                    {"Action": "pass", "Package": self.package, "Test": test},
                ]
            )
        events.append({"Action": "pass", "Package": self.package})
        return events

    def test_access_ui_profile_accepts_and_rejects_bad_results(self):
        required = RESULTS.access_ui_required_tests()
        events = self.events(required)
        RESULTS.verify_access_ui(events)

        case = "TestSSOAccessUI/postgres/binding-coverage-05/changed-set"
        self.assertIn(case, required)
        missing = [event for event in events if event.get("Test") != case]
        with self.assertRaisesRegex(ValueError, "missing required"):
            RESULTS.verify_access_ui(missing)

        index, event = package_test_events(events, self.package, case)[-1]
        duplicate = [*events[: index + 1], dict(event), *events[index + 1 :]]
        with self.assertRaisesRegex(ValueError, "duplicate"):
            RESULTS.verify_access_ui(duplicate)

        skipped = [dict(event) for event in events]
        _, target = package_test_events(skipped, self.package, case)[-1]
        target["Action"] = "skip"
        with self.assertRaisesRegex(ValueError, "skip"):
            RESULTS.verify_access_ui(skipped)

        failed = [dict(event) for event in events]
        _, target = package_test_events(failed, self.package, case)[-1]
        target["Action"] = "fail"
        with self.assertRaisesRegex(ValueError, "fail"):
            RESULTS.verify_access_ui(failed)

        no_package_pass = [
            event for event in events
            if not (event.get("Package") == self.package and "Test" not in event and event.get("Action") == "pass")
        ]
        with self.assertRaisesRegex(ValueError, "package result"):
            RESULTS.verify_access_ui(no_package_pass)

    def test_upgrade_negative_05_profile_is_pinned_and_rejects_bad_results(self):
        required = RESULTS.upgrade_negative_05_tests()
        self.assertIn("TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order05/wrong-backfill", required)
        self.assertIn("TestSSOUpgradeManifestPinsHistoricalRevision/05", required)
        events = self.events(required)
        RESULTS.verify_upgrade_negative_05(events)

        case = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order05/valid"
        skipped = [dict(event) for event in events]
        _, target = package_test_events(skipped, self.package, case)[-1]
        target["Action"] = "skip"
        with self.assertRaisesRegex(ValueError, "skip"):
            RESULTS.verify_upgrade_negative_05(skipped)

        with self.assertRaisesRegex(ValueError, "missing required"):
            RESULTS.verify_upgrade_negative_05([])

    def test_access_ui_profiles_require_jsonl(self):
        with self.assertRaises(SystemExit):
            RESULTS.main(["verify", "access-ui"])
        with self.assertRaises(SystemExit):
            RESULTS.main(["verify", "upgrade-negative-05"])


class AccessUiBrowserResultsTests(unittest.TestCase):
    DESKTOP_CAPTURES = (
        "desktop-draft.png", "desktop-conflict.png", "desktop-suspended.png",
        "desktop-mixed-sources.png", "desktop-revoked.png", "desktop-connected.png",
        "desktop-provider-outage.png", "desktop-keyboard-error.png", "desktop-unactivated-login.png",
    )
    PHONE_CAPTURES = (
        "phone-rule-editor.png", "phone-coverage-review.png", "phone-expired-members.png",
        "phone-revoke-confirmation.png", "phone-connect-cancelled.png", "phone-password-recovery.png",
        "phone-long-copy.png", "phone-short-landscape.png", "phone-unactivated-login.png",
    )
    PNG = base64.b64decode(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aRGsAAAAASUVORK5CYII="
    )

    def browser_report(self, project: str) -> dict:
        tags = (
            "sso05-policy",
            "sso05-managed",
            "sso05-connection",
            "sso05-accessible",
            "sso05-upgrade",
        )
        return {
            "suites": [
                {
                    "title": "file",
                    "specs": [
                        {
                            "title": f"@{tag} browser case",
                            "tags": [tag],
                            "tests": [
                                {
                                    "projectName": project,
                                    "status": "expected",
                                    "results": [{"status": "passed"}],
                                }
                            ],
                        }
                        for tag in tags
                    ],
                }
            ]
        }

    def write_browser_evidence(self, directory: str) -> tuple[Path, Path, list[Path]]:
        root = Path(directory)
        reports = []
        captures = []
        for project, layout, names in (
            ("auth", "desktop", self.DESKTOP_CAPTURES),
            ("mobile-chrome", "phone", self.PHONE_CAPTURES),
        ):
            report = root / f"browser-{layout}.json"
            report.write_text(json.dumps(self.browser_report(project)), encoding="utf-8")
            reports.append(report)
            output = root / layout / "playwright-case-output"
            output.mkdir(parents=True)
            for name in names:
                capture = output / name
                capture.write_bytes(self.PNG)
                captures.append(capture)
        return reports[0], reports[1], captures

    def test_browser_reports_require_each_tag_once_per_project(self):
        with tempfile.TemporaryDirectory() as directory:
            desktop, phone, _ = self.write_browser_evidence(directory)
            output = io.StringIO()
            with redirect_stdout(output):
                self.assertEqual(
                    0,
                    RESULTS.main(
                        [
                            "verify",
                            "access-ui-browser",
                            "--desktop",
                            str(desktop),
                            "--phone",
                            str(phone),
                        ]
                    ),
                )
            self.assertIn("required browser tags passed", output.getvalue())

            skipped = self.browser_report("auth")
            skipped["suites"][0]["specs"][0]["tests"][0]["results"][0]["status"] = "skipped"
            desktop.write_text(json.dumps(skipped), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "result status"):
                RESULTS.verify_access_ui_browser(desktop, phone)

            desktop.write_text(json.dumps(self.browser_report("auth")), encoding="utf-8")
            missing = self.browser_report("mobile-chrome")
            missing["suites"][0]["specs"].pop()
            phone.write_text(json.dumps(missing), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "missing required"):
                RESULTS.verify_access_ui_browser(desktop, phone)

    def test_browser_reports_reject_each_missing_capture(self):
        with tempfile.TemporaryDirectory() as directory:
            desktop, phone, captures = self.write_browser_evidence(directory)
            for capture in captures:
                with self.subTest(capture=capture.name):
                    capture.unlink()
                    try:
                        with self.assertRaisesRegex(ValueError, f"missing required capture .*{capture.name}"):
                            RESULTS.verify_access_ui_browser(desktop, phone)
                    finally:
                        capture.write_bytes(self.PNG)

    def test_browser_reports_reject_duplicate_and_unusable_captures(self):
        with tempfile.TemporaryDirectory() as directory:
            desktop, phone, captures = self.write_browser_evidence(directory)
            capture = captures[0]
            duplicate = capture.parents[1] / capture.name
            duplicate.write_bytes(self.PNG)
            with self.assertRaisesRegex(ValueError, "duplicate required capture"):
                RESULTS.verify_access_ui_browser(desktop, phone)
            duplicate.unlink()
            capture.write_bytes(b"not a PNG")
            with self.assertRaisesRegex(ValueError, "invalid PNG capture"):
                RESULTS.verify_access_ui_browser(desktop, phone)

    def test_browser_verification_requires_both_projects(self):
        with self.assertRaises(SystemExit):
            RESULTS.main(["verify", "access-ui-browser"])


if __name__ == "__main__":
    unittest.main()
