import base64
import hashlib
import importlib.util
import io
import json
import os
import re
import subprocess
import struct
import tempfile
import unittest
import zlib
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from unittest.mock import patch

from sso_editor_clock_overlay import FIXED_TIME, patch_editor_source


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


OIDC06_SCENARIOS = {
    "handoff": ("exact", "truncated", "appended", "trailer-changed"),
    "stamped": ("floor", "no-registration"),
    "unstamped": ("install", "legacy-route", "legacy-header", "restart"),
    "inactive": (
        "absent", "empty", "partial", "outage", "restart", "discovery", "start", "callback", "local", "legacy",
    ),
    "exchange": (
        "id-token", "userinfo", "key-rotation", "complete-empty", "concurrent-finish", "replay", "expired", "restart",
        "state", "revision", "binding", "nonce", "invalid-token", "userinfo-subject", "cancelled", "outage", "destination",
        "absent-groups", "malformed-groups", "partial", "overage", "distributed", "continuation", "redaction",
    ),
    "settings": (
        "matching-slot", "missing-slot", "wrong-slot", "prefixed-id", "issuer", "client-id", "client-secret",
        "extra-scopes", "group-source", "confirmation", "managed-descendant", "manual-preserved", "reapproval-only",
        "fresh-sign-in", "same-slot-rotation", "slot-revision-only", "failed-write-restart", "stale-start", "stale-finish",
        "stale-callback", "blocked-start", "admission-set", "admin-set", "unit-set", "false-confirmation", "stale-revision",
        "stale-proof", "reapproval", "same-set", "no-op", "invalid-enum", "required-fields", "browser-schema", "invalid-scopes",
        "offline-access", "retry",
    ),
}

OIDC06_OFFLINE_SCENARIOS = {
    "handoff": ("exact", "truncated", "appended", "trailer-changed"),
    "stamped": ("floor", "no-registration"),
    "unstamped": ("install", "legacy-route", "legacy-header", "restart"),
    "inactive": (
        "absent", "empty", "partial", "outage", "restart", "discovery", "start", "callback", "local", "legacy",
    ),
    "settings": (
        "matching-slot", "missing-slot", "wrong-slot", "prefixed-id", "issuer", "client-id", "client-secret",
        "extra-scopes", "group-source", "confirmation", "false-confirmation", "managed-descendant",
        "manual-preserved", "reapproval-only", "fresh-sign-in", "same-slot-rotation", "stale-start", "stale-finish",
        "stale-callback", "blocked-start", "slot-revision-only", "admission-set", "admin-set", "unit-set", "stale-revision",
        "stale-proof", "reapproval", "same-set", "no-op", "failed-write-restart", "invalid-enum", "required-fields",
        "browser-schema", "retry",
    ),
}


def oidc06_events(scenarios=None):
    package = "github.com/kandev/kandev/internal/backendapp"
    root = "TestSSOOIDC06"
    events = [{"Action": "start", "Package": package}, {"Action": "run", "Package": package, "Test": root}]
    for group, leaves in (OIDC06_SCENARIOS if scenarios is None else scenarios).items():
        group_name = f"{root}/{group}"
        events.append({"Action": "run", "Package": package, "Test": group_name})
        for leaf in leaves:
            name = f"{group_name}/{leaf}"
            events.extend(
                [
                    {"Action": "run", "Package": package, "Test": name},
                    {"Action": "pass", "Package": package, "Test": name},
                ]
            )
        events.append({"Action": "pass", "Package": package, "Test": group_name})
    events.extend([{"Action": "pass", "Package": package, "Test": root}, {"Action": "pass", "Package": package}])
    return events


UPGRADE_NEGATIVE_06_CASES = (
    "valid", "missing-archive", "altered-archive", "wrong-source", "missing-install", "wrong-installed-binary",
    "missing-checkpoint", "missing-cell", "wrong-engine", "wrong-prior", "wrong-control", "wrong-candidate",
    "wrong-overlay", "control-difference", "candidate-control-difference", "auth-marker-value", "orgunit-marker-value", "mode-changed",
    "existing-row-changed", "extra-install-row", "unexpected-table", "file-change", "setup-changed", "login-changed",
    "cookie-changed", "pat-changed", "link-changed", "manual-grant-changed", "access-changed", "restore-mismatch",
    "duplicate-retry", "missing-retry-effect", "extra-retry-effect",
)


def upgrade_negative_06_events():
    package = "github.com/kandev/kandev/internal/backendapp"
    root = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences"
    comparator = f"{root}/order06"
    manifest = "TestSSOUpgradeManifestPinsHistoricalRevision"
    manifest_case = f"{manifest}/06"
    events = [
        {"Action": "start", "Package": package},
        {"Action": "run", "Package": package, "Test": root},
        {"Action": "run", "Package": package, "Test": comparator},
    ]
    for case in UPGRADE_NEGATIVE_06_CASES:
        name = f"{comparator}/{case}"
        events.extend(
            [
                {"Action": "run", "Package": package, "Test": name},
                {"Action": "pass", "Package": package, "Test": name},
            ]
        )
    events.extend(
        [
            {"Action": "pass", "Package": package, "Test": comparator},
            {"Action": "pass", "Package": package, "Test": root},
            {"Action": "run", "Package": package, "Test": manifest},
            {"Action": "run", "Package": package, "Test": manifest_case},
            {"Action": "pass", "Package": package, "Test": manifest_case},
            {"Action": "pass", "Package": package, "Test": manifest},
            {"Action": "pass", "Package": package},
        ]
    )
    return events


def upgrade_order06_events(cell_names=None):
    package = "github.com/kandev/kandev/internal/backendapp"
    root = "TestSSOUpgradeCompatibility"
    selected = RESULTS.UPGRADE_CELLS if cell_names is None else cell_names
    children = [f"{root}/{name}" for name in selected]
    events = [{"Action": "start", "Package": package}, {"Action": "run", "Package": package, "Test": root}]
    for test in children:
        events.extend([
            {"Action": "run", "Package": package, "Test": test},
            {"Action": "pass", "Package": package, "Test": test},
        ])
    events.extend([
        {"Action": "pass", "Package": package, "Test": root},
        {"Action": "pass", "Package": package},
    ])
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


def order06_upgrade_report():
    report = json.loads(json.dumps(order05_upgrade_report()))
    report["fixture_revision"] = "upgrade-06-prior-1"
    report["control_revision"] = RESULTS.UPGRADE_CONTROL_REVISIONS["06"]
    for cell_name, cell in report["cells"].items():
        checkpoints = cell["checkpoints"]
        cell["engine_version"] = "postgres:16.11" if cell["engine"] == "postgres" else "sqlite:3.51.1"
        probes = cell["baseline_probes"]
        probes["engine_version"] = cell["engine_version"]
        probes["settings"]["seed.setting.workspace_order"] = "manual"
        if "auth-off" in cell_name:
            probes["logins"] = {key: "auth-disabled" for key in (
                "admin-old", "member-new", "disabled", "wrong", "suspended-tenant", "legacy-plugin"
            )}
            probes["credentials"] = {key: "auth-disabled" for key in (
                "session-valid", "session-expired", "session-disabled", "session-revoked", "session-missing",
                "pat-valid", "pat-expired", "pat-disabled", "pat-revoked",
            )}
        else:
            probes["logins"] = {
                "admin-old": "ok:seed-user-admin",
                "member-new": "ok:seed-user-member",
                "disabled": "invalid_credentials",
                "wrong": "invalid_credentials",
                "suspended-tenant": "org_unavailable" if "tenancy-on" in cell_name else "not-applicable",
                "legacy-plugin": "ok:seed-user-legacy" if "legacy-plugin" in cell_name else "not-applicable",
            }
            probes["credentials"] = {
                "session-valid": "ok:seed-user-admin",
                "session-expired": "denied",
                "session-disabled": "denied",
                "session-revoked": "denied",
                "session-missing": "denied",
                "pat-valid": "ok:seed-user-admin",
                "pat-expired": "denied",
                "pat-disabled": "denied",
                "pat-revoked": "denied",
            }
        cell["retry_effects"] = {
            "auth-interrupt-before-commit": 0,
            "auth-interrupt-retry-1": 1,
            "auth-interrupt-retry-2": 1,
            "auth-interrupt-after-commit-before-version-ack": 1,
            "auth-post-commit-retry-1": 1,
            "auth-post-commit-retry-2": 1,
        }
        for name in ("base-control", "base-control-restart-1", "base-control-restart-2"):
            checkpoints[name]["revision"] = RESULTS.UPGRADE_CONTROL_REVISIONS["06"]
            checkpoints[name]["schema_version"] = RESULTS.UPGRADE_CONTROL_REVISIONS["06"]
            checkpoints[name]["details"]["schema_delta"] = "0"
            checkpoints[name]["details"]["matched_startups"] = {
                "base-control": "1",
                "base-control-restart-1": "2",
                "base-control-restart-2": "3",
            }[name]
        checkpoints["matched-prior-restore"]["details"].update({
            "comparison": "strict prior snapshot after the same startup count",
            "matched_startups": "2",
        })
        for name, count in cell["retry_effects"].items():
            checkpoints[name]["details"].update({
                "auth_sso_v3_marker_rows": str(count),
                "retry_origin": "isolated-pre-order05-auth-expansion-copy",
            })
        for name in ("upgrade", "restart-1", "restart-2"):
            absent = checkpoints[name]
            absent["details"]["oidc_plugin_installed"] = "false"
            installed = json.loads(json.dumps(absent))
            installed["file_digest"] = "c" * 64
            installed["details"].update({
                "auth_sso_schema_version": "3",
                "sso_unit_grant_schema_version": "2",
                "sso_mode": "legacy",
                "oidc_plugin_installed": "true",
                "oidc_approval_ledger_empty": "true",
                "oidc_archive_bytes": str(RESULTS.ORDER06_ARCHIVE_BYTES),
                "oidc_archive_sha256": "6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1",
                "oidc_package_tree": "sha256:b0cd6f053486344ac7f346bfbe36416ae931a06d5855e7a99948679009480e64",
            })
            checkpoints[name + "-installed"] = installed
    report["provenance"] = {
        "prior": {
            "revision": "prior",
            "source_tree": "1" * 40,
            "source_digest": RESULTS.ORDER06_PRIOR_SOURCE_DIGEST,
            "binary_sha256": "a" * 64,
        },
        "control": {
            "revision": RESULTS.UPGRADE_CONTROL_REVISIONS["06"],
            "source_tree": "2" * 40,
            "binary_sha256": "b" * 64,
        },
        "candidate": {"revision": "candidate", "source_tree": "3" * 40, "binary_sha256": "c" * 64},
        "editor_overlay_sha256": "d" * 64,
        "prior_helper_overlay_sha256": "e" * 64,
        "control_helper_overlay_sha256": "f" * 64,
        "candidate_overlay_sha256": "1" * 64,
        "oidc_archive_sha256": RESULTS.ORDER06_ARCHIVE_DIGEST,
        "oidc_archive_bytes": RESULTS.ORDER06_ARCHIVE_BYTES,
        "oidc_package_tree": RESULTS.ORDER06_PACKAGE_TREE,
    }
    for cell in report["cells"].values():
        for checkpoint in cell["checkpoints"].values():
            details = checkpoint["details"]
            role = {"base-control": "control", "prior": "prior"}.get(details["build"], "candidate")
            build = report["provenance"][role]
            details["source_tree"] = build["source_tree"]
            details["binary_sha256"] = build["binary_sha256"]
            details["editor_overlay_sha256"] = report["provenance"]["editor_overlay_sha256"]
            details["build_overlay_sha256"] = {
                "prior": report["provenance"]["prior_helper_overlay_sha256"],
                "control": report["provenance"]["control_helper_overlay_sha256"],
                "candidate": report["provenance"]["candidate_overlay_sha256"],
            }[role]
            if role == "prior":
                details["prior_source_digest"] = build["source_digest"]
        probe_digest = hashlib.sha256(
            json.dumps(cell["baseline_probes"], ensure_ascii=False, separators=(",", ":")).encode("utf-8")
        ).hexdigest()
        for checkpoint, check in cell["checkpoints"].items():
            check["table_digest"] = "a" * 64
            if checkpoint not in {"upgrade-installed", "restart-1-installed", "restart-2-installed"}:
                check["file_digest"] = "b" * 64
            check["probe_digest"] = probe_digest if checkpoint in RESULTS.UPGRADE_ORDER06_PROBE_CHECKPOINTS else ""
        cell["checkpoints"]["upgrade-installed"]["file_digest"] = "c" * 64
        cell["checkpoints"]["restart-1-installed"]["file_digest"] = "c" * 64
        cell["checkpoints"]["restart-2-installed"]["file_digest"] = "c" * 64
        restore = cell["checkpoints"]["matched-prior-restore"]
        restore["details"].update({
            "prior_reference_table_count": str(restore["table_count"]),
            "prior_reference_table_digest": restore["table_digest"],
            "prior_reference_file_digest": restore["file_digest"],
        })
    return report


def order06_trusted_inputs(report):
    provenance = report["provenance"]
    overlays = {
        "prior": provenance["prior_helper_overlay_sha256"],
        "control": provenance["control_helper_overlay_sha256"],
        "candidate": provenance["candidate_overlay_sha256"],
    }
    trusted = {"editor_overlay_sha256": provenance["editor_overlay_sha256"]}
    for role, build in ((name, provenance[name]) for name in ("prior", "control", "candidate")):
        trusted[role] = {
            "revision": build["revision"],
            "source_tree": build["source_tree"],
            "binary_sha256": build["binary_sha256"],
            "build_overlay_sha256": overlays[role],
        }
    return trusted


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

    def test_order06_upgrade_report_requires_candidate_package_checkpoint_pairs(self):
        path = Path(__file__).with_suffix(".order06.fixture.json")
        try:
            report = order06_upgrade_report()
            trusted_inputs = order06_trusted_inputs(report)
            path.write_text(json.dumps(report), encoding="utf-8")
            RESULTS.verify_upgrade_report(path, "06", "prior", "candidate", "16", trusted_inputs)

            def reject(mutate, pattern):
                candidate = order06_upgrade_report()
                mutate(candidate)
                path.write_text(json.dumps(candidate), encoding="utf-8")
                with self.assertRaisesRegex(ValueError, pattern):
                    RESULTS.verify_upgrade_report(path, "06", "prior", "candidate", "16", trusted_inputs)

            cell = RESULTS.UPGRADE_CELLS[0]
            reject(lambda r: r["cells"][cell]["checkpoints"].pop("restart-1-installed"), "checkpoints =")
            reject(lambda r: r["cells"][cell]["checkpoints"].pop("auth-interrupt-before-commit"), "checkpoints =")
            reject(lambda r: r["cells"][cell]["checkpoints"]["upgrade-installed"].__setitem__("table_digest", "different"), "invalid table_digest")
            reject(lambda r: r["cells"][cell]["checkpoints"]["upgrade"]["details"].pop("oidc_plugin_installed"), "oidc_plugin_installed")
            reject(lambda r: r["cells"][cell]["checkpoints"]["upgrade-installed"]["details"].__setitem__("oidc_archive_sha256", "wrong"), "oidc_archive_sha256")
            reject(lambda r: r["cells"][cell]["checkpoints"]["upgrade-installed"]["details"].__setitem__("oidc_approval_ledger_empty", "false"), "oidc_approval_ledger_empty")
            reject(lambda r: r["cells"][cell]["checkpoints"]["restart-2-installed"]["details"].__setitem__("oidc_package_tree", "wrong"), "oidc_package_tree")
            reject(lambda r: r["cells"][cell]["checkpoints"]["base-control"].__setitem__("match_baseline", False), "match_baseline")
            reject(lambda r: r["cells"][cell]["checkpoints"]["matched-prior-restore"].__setitem__("match_baseline", False), "match_baseline")
            reject(lambda r: r["cells"][cell]["checkpoints"]["restart-2"]["details"].__setitem__("auth_sso_schema_version", "2"), "auth_sso_schema_version")
            reject(lambda r: r["cells"]["sqlite/local/tenancy-off"]["baseline_probes"].__setitem__("auth_mode", "disabled"), "auth/state mode")
            reject(lambda r: r["cells"]["sqlite/local/tenancy-off"]["baseline_probes"]["logins"].__setitem__("admin-old", "invalid_credentials"), "baseline login admin-old")
            reject(lambda r: r["cells"]["sqlite/local/tenancy-off"]["checkpoints"]["matched-prior-restore"].__setitem__("file_digest", "not-a-digest"), "invalid file_digest")
            reject(lambda r: r["cells"]["sqlite/legacy-plugin/tenancy-off"]["baseline_probes"]["logins"].__setitem__("legacy-plugin", "denied"), "baseline login legacy-plugin")
            reject(lambda r: r["cells"]["sqlite/legacy-plugin/tenancy-off"]["baseline_probes"]["logins"].__setitem__("legacy-plugin", "accepted"), "baseline login legacy-plugin")
            reject(lambda r: r["cells"]["sqlite/local/tenancy-off"]["checkpoints"]["baseline"].__setitem__("probe_digest", "f" * 64), "does not match the recorded probe data")
            reject(lambda r: r["cells"][cell]["checkpoints"]["matched-prior-restore"].__setitem__("table_digest", "f" * 64), "matched prior reference table_digest differs")
            reject(lambda r: r["cells"][cell]["checkpoints"]["matched-prior-restore"].__setitem__("file_digest", "f" * 64), "matched prior reference file_digest differs")
            reject(lambda r: r["cells"][cell]["checkpoints"]["matched-prior-restore"]["details"].__setitem__("prior_reference_table_count", "999"), "matched prior reference table_count differs")
            reject(lambda r: r["cells"][cell]["checkpoints"]["matched-prior-restore"]["details"].__setitem__("prior_reference_table_digest", "f" * 64), "matched prior reference table_digest differs")
            reject(lambda r: r["cells"][cell]["checkpoints"]["matched-prior-restore"]["details"].__setitem__("prior_reference_file_digest", "f" * 64), "matched prior reference file_digest differs")
            def change_prior_tree_and_references(candidate):
                candidate["provenance"]["prior"]["source_tree"] = "9" * 40
                for cell_report in candidate["cells"].values():
                    for checkpoint in cell_report["checkpoints"].values():
                        if checkpoint["details"]["build"] == "prior":
                            checkpoint["details"]["source_tree"] = "9" * 40

            reject(change_prior_tree_and_references, "independent build inputs")

            def change_prior_binary_and_references(candidate):
                candidate["provenance"]["prior"]["binary_sha256"] = "8" * 64
                for cell_report in candidate["cells"].values():
                    for checkpoint in cell_report["checkpoints"].values():
                        if checkpoint["details"]["build"] == "prior":
                            checkpoint["details"]["binary_sha256"] = "8" * 64

            reject(change_prior_binary_and_references, "independent build inputs")

            def change_editor_overlay_and_references(candidate):
                candidate["provenance"]["editor_overlay_sha256"] = "7" * 64
                for cell_report in candidate["cells"].values():
                    for checkpoint in cell_report["checkpoints"].values():
                        checkpoint["details"]["editor_overlay_sha256"] = "7" * 64

            reject(change_editor_overlay_and_references, "independent source file")

            def change_prior_helper_overlay_and_references(candidate):
                candidate["provenance"]["prior_helper_overlay_sha256"] = "6" * 64
                for cell_report in candidate["cells"].values():
                    for checkpoint in cell_report["checkpoints"].values():
                        if checkpoint["details"]["build"] == "prior":
                            checkpoint["details"]["build_overlay_sha256"] = "6" * 64

            reject(change_prior_helper_overlay_and_references, "independent file")

            def wrong_postgres_major(candidate):
                pg_cell = candidate["cells"]["postgres/local/tenancy-off"]
                pg_cell["engine_version"] = "postgres:17.2"
                pg_cell["baseline_probes"]["engine_version"] = "postgres:17.2"

            reject(wrong_postgres_major, "PostgreSQL major")
            reject(lambda r: r["cells"][cell]["retry_effects"].__setitem__("auth-interrupt-retry-2", 2), "retry_effects")
            reject(lambda r: r["cells"][cell]["checkpoints"]["base-control"]["details"].__setitem__("binary_sha256", "wrong"), "recorded build source and binary")
            reject(lambda r: r["provenance"].__setitem__("oidc_archive_sha256", "wrong"), "reviewed package")
        finally:
            path.unlink(missing_ok=True)

    def test_upgrade_cli_accepts_order_06_for_candidate_report(self):
        stderr = io.StringIO()
        with redirect_stderr(stderr):
            with self.assertRaises(SystemExit) as raised:
                RESULTS.main(["verify", "upgrade", "--order", "06"])
        self.assertEqual(raised.exception.code, 2)
        self.assertIn("upgrade verification requires --report, --order, --prior and --candidate", stderr.getvalue())

    def test_upgrade_order06_cli_requires_expected_postgres_major(self):
        with tempfile.TemporaryDirectory() as directory:
            jsonl = Path(directory) / "upgrade.jsonl"
            report = Path(directory) / "upgrade.json"
            jsonl.write_text("[]\n", encoding="utf-8")
            report.write_text("{}", encoding="utf-8")
            stderr = io.StringIO()
            with redirect_stderr(stderr):
                with self.assertRaises(SystemExit) as raised:
                    RESULTS.main([
                        "verify", "upgrade", "--order", "06", "--prior", "prior", "--candidate", "candidate",
                        "--jsonl", str(jsonl), "--report", str(report),
                    ])
            self.assertEqual(raised.exception.code, 2)
            self.assertIn("order 06 upgrade verification requires --postgres-major", stderr.getvalue())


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


class OIDC06ResultsTests(unittest.TestCase):
    PACKAGE = "github.com/kandev/kandev/internal/backendapp"
    CANDIDATE = "c" * 40

    def run_checker(self, events):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "oidc.jsonl"
            path.write_text("".join(json.dumps(event) + "\n" for event in events), encoding="utf-8")
            output = io.StringIO()
            with redirect_stdout(output), redirect_stderr(output):
                status = RESULTS.main(["verify", "oidc", "--jsonl", str(path)])
            return status, output.getvalue()

    def test_exact_core_oidc_hierarchy_passes(self):
        events = oidc06_events()
        self.assertEqual(80, sum(len(leaves) for leaves in OIDC06_SCENARIOS.values()))
        status, output = self.run_checker(events)
        self.assertEqual(0, status, output)
        self.assertIn("oidc", output)

    def test_core_oidc_checker_rejects_missing_duplicate_skip_and_reordered_cases(self):
        expected = "TestSSOOIDC06/settings/retry"
        mutations = []
        mutations.append(([event for event in oidc06_events() if event.get("Test") != expected], "missing required tests"))
        duplicated = oidc06_events()
        duplicate_run = next(event for event in duplicated if event.get("Action") == "run" and event.get("Test") == expected)
        duplicated.insert(duplicated.index(duplicate_run) + 1, dict(duplicate_run))
        mutations.append((duplicated, "duplicate actions"))
        skipped = oidc06_events()
        next(event for event in skipped if event.get("Action") == "pass" and event.get("Test") == expected)["Action"] = "skip"
        mutations.append((skipped, "unexpected skips"))
        reordered = oidc06_events()
        exact_index = next(index for index, event in enumerate(reordered) if event.get("Action") == "run" and event.get("Test") == "TestSSOOIDC06/handoff/exact")
        truncated_index = next(index for index, event in enumerate(reordered) if event.get("Action") == "run" and event.get("Test") == "TestSSOOIDC06/handoff/truncated")
        exact_pair = reordered[exact_index : exact_index + 2]
        truncated_pair = reordered[truncated_index : truncated_index + 2]
        reordered[exact_index : exact_index + 2] = truncated_pair
        reordered[truncated_index : truncated_index + 2] = exact_pair
        mutations.append((reordered, "out of order"))
        for events, diagnostic in mutations:
            with self.subTest(diagnostic=diagnostic):
                status, output = self.run_checker(events)
                self.assertEqual(1, status)
                self.assertIn(diagnostic, output)

    def test_core_oidc_checker_rejects_no_match_and_unexpected_leaf(self):
        status, output = self.run_checker([{"Action": "start", "Package": self.PACKAGE}, {"Action": "pass", "Package": self.PACKAGE}])
        self.assertEqual(1, status)
        self.assertIn("missing required tests", output)

        skipped_root = oidc06_events()
        next(event for event in skipped_root if event.get("Action") == "pass" and event.get("Test") == "TestSSOOIDC06")["Action"] = "skip"
        status, output = self.run_checker(skipped_root)
        self.assertEqual(1, status)
        self.assertIn("unexpected skips", output)

        events = oidc06_events()
        parent_pass = next(index for index, event in enumerate(events) if event.get("Action") == "pass" and event.get("Test") == "TestSSOOIDC06")
        events.insert(parent_pass, {"Action": "run", "Package": self.PACKAGE, "Test": "TestSSOOIDC06/handoff/unexpected"})
        status, output = self.run_checker(events)
        self.assertEqual(1, status)
        self.assertIn("unexpected test names", output)

    def test_core_oidc_checker_rejects_missing_parent_wrong_package_and_failed_leaf(self):
        events = oidc06_events()
        parent = "TestSSOOIDC06/exchange"
        status, output = self.run_checker([event for event in events if event.get("Test") != parent])
        self.assertEqual(1, status)
        self.assertIn("missing required tests", output)

        events = oidc06_events()
        target = "TestSSOOIDC06/handoff/exact"
        next(event for event in events if event.get("Test") == target)["Package"] = "wrong/package"
        status, output = self.run_checker(events)
        self.assertEqual(1, status)
        self.assertIn("unexpected packages", output)

        events = oidc06_events()
        next(event for event in events if event.get("Action") == "pass" and event.get("Test") == target)["Action"] = "fail"
        status, output = self.run_checker(events)
        self.assertEqual(1, status)
        self.assertIn("failed results", output)


class OIDC06OfflineResultsTests(unittest.TestCase):
    PACKAGE = "github.com/kandev/kandev/internal/backendapp"

    def run_checker(self, events):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "oidc-offline.jsonl"
            path.write_text("".join(json.dumps(event) + "\n" for event in events), encoding="utf-8")
            output = io.StringIO()
            with redirect_stdout(output), redirect_stderr(output):
                status = RESULTS.main(["verify", "oidc-offline", "--jsonl", str(path)])
            return status, output.getvalue()

    def test_exact_offline_oidc_hierarchy_passes(self):
        events = oidc06_events(OIDC06_OFFLINE_SCENARIOS)
        self.assertEqual(54, sum(len(leaves) for leaves in OIDC06_OFFLINE_SCENARIOS.values()))
        status, output = self.run_checker(events)
        self.assertEqual(0, status, output)
        self.assertIn("oidc-offline", output)

    def test_offline_checker_rejects_missing_leaf_no_match_and_external_group(self):
        expected = "TestSSOOIDC06/settings/required-fields"
        events = oidc06_events(OIDC06_OFFLINE_SCENARIOS)
        status, output = self.run_checker([event for event in events if event.get("Test") != expected])
        self.assertEqual(1, status)
        self.assertIn("missing required tests", output)

        status, output = self.run_checker([
            {"Action": "start", "Package": self.PACKAGE},
            {"Action": "pass", "Package": self.PACKAGE},
        ])
        self.assertEqual(1, status)
        self.assertIn("missing required tests", output)

        status, output = self.run_checker(oidc06_events())
        self.assertEqual(1, status)
        self.assertIn("unexpected test names", output)

    def test_offline_checker_rejects_skipped_leaf(self):
        events = oidc06_events(OIDC06_OFFLINE_SCENARIOS)
        target = "TestSSOOIDC06/settings/required-fields"
        next(event for event in events if event.get("Action") == "pass" and event.get("Test") == target)["Action"] = "skip"
        status, output = self.run_checker(events)
        self.assertEqual(1, status)
        self.assertIn("unexpected skips", output)


class UpgradeNegative06ResultsTests(unittest.TestCase):
    PACKAGE = "github.com/kandev/kandev/internal/backendapp"

    def run_checker(self, events):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "negative.jsonl"
            path.write_text("".join(json.dumps(event) + "\n" for event in events), encoding="utf-8")
            output = io.StringIO()
            with redirect_stdout(output), redirect_stderr(output):
                status = RESULTS.main(["verify", "upgrade-negative-06", "--jsonl", str(path)])
            return status, output.getvalue()

    def test_exact_upgrade_negative_06_controls_pass(self):
        status, output = self.run_checker(upgrade_negative_06_events())
        self.assertEqual(0, status, output)
        self.assertIn("upgrade-negative-06", output)

    def test_upgrade_negative_06_rejects_missing_duplicate_skipped_and_no_match(self):
        events = upgrade_negative_06_events()
        leaf = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06/valid"
        cases = [([event for event in events if event.get("Test") != leaf], "missing required tests")]
        duplicated = upgrade_negative_06_events()
        duplicate = next(event for event in duplicated if event.get("Action") == "run" and event.get("Test") == leaf)
        duplicated.insert(duplicated.index(duplicate) + 1, dict(duplicate))
        cases.append((duplicated, "duplicate actions"))
        skipped = upgrade_negative_06_events()
        next(event for event in skipped if event.get("Action") == "pass" and event.get("Test") == leaf)["Action"] = "skip"
        cases.append((skipped, "unexpected skips"))
        cases.append(([{"Action": "start", "Package": self.PACKAGE}, {"Action": "pass", "Package": self.PACKAGE}], "missing required tests"))
        for events, diagnostic in cases:
            with self.subTest(diagnostic=diagnostic):
                status, output = self.run_checker(events)
                self.assertEqual(1, status)
                self.assertIn(diagnostic, output)

    def test_upgrade_negative_06_rejects_out_of_order_wrong_package_missing_parent_and_failure(self):
        events = upgrade_negative_06_events()
        first = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06/valid"
        second = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06/missing-archive"
        first_index = next(i for i, event in enumerate(events) if event.get("Action") == "run" and event.get("Test") == first)
        second_index = next(i for i, event in enumerate(events) if event.get("Action") == "run" and event.get("Test") == second)
        first_pair, second_pair = events[first_index:first_index + 2], events[second_index:second_index + 2]
        events[first_index:first_index + 2], events[second_index:second_index + 2] = second_pair, first_pair
        status, output = self.run_checker(events)
        self.assertEqual(1, status)
        self.assertIn("out of order", output)

        events = upgrade_negative_06_events()
        next(event for event in events if event.get("Test") == first)["Package"] = "wrong/package"
        status, output = self.run_checker(events)
        self.assertEqual(1, status)
        self.assertIn("unexpected packages", output)

        events = upgrade_negative_06_events()
        events = [event for event in events if event.get("Test") != "TestSSOUpgradeManifestPinsHistoricalRevision/06"]
        status, output = self.run_checker(events)
        self.assertEqual(1, status)
        self.assertIn("missing required tests", output)

        events = upgrade_negative_06_events()
        next(event for event in events if event.get("Action") == "pass" and event.get("Test") == first)["Action"] = "fail"
        status, output = self.run_checker(events)
        self.assertEqual(1, status)
        self.assertIn("failed results", output)

    def test_upgrade_negative_06_brackets_all_test_events_with_package_start_and_pass(self):
        late_start = upgrade_negative_06_events()
        start = late_start.pop(0)
        late_start.insert(2, start)
        status, output = self.run_checker(late_start)
        self.assertEqual(1, status, output)
        self.assertIn("package start must precede test events", output)

        early_pass = upgrade_negative_06_events()
        package_pass = early_pass.pop()
        early_pass.insert(-1, package_pass)
        status, output = self.run_checker(early_pass)
        self.assertEqual(1, status, output)
        self.assertIn("package pass must follow test events", output)

    def test_upgrade_negative_06_rejects_package_pass_immediately_after_start(self):
        events = upgrade_negative_06_events()
        package_pass = next(
            event for event in events
            if event.get("Action") == "pass" and event.get("Package") == self.PACKAGE and "Test" not in event
        )
        events.remove(package_pass)
        package_start_index = next(
            index for index, event in enumerate(events)
            if event.get("Action") == "start" and event.get("Package") == self.PACKAGE and "Test" not in event
        )
        events.insert(package_start_index + 1, package_pass)

        status, output = self.run_checker(events)
        self.assertEqual(1, status, output)
        self.assertIn("package pass must follow test events", output)


class Upgrade06MatrixEventTests(unittest.TestCase):
    PACKAGE = "github.com/kandev/kandev/internal/backendapp"

    @staticmethod
    def git_bytes(checkout, revision, relative):
        return subprocess.run(
            ["git", "-C", str(checkout), "show", f"{revision}:{relative}"],
            check=True,
            capture_output=True,
        ).stdout

    def write_historical_overlay(self, checkout, evidence_dir, editor_overlay, role, revision):
        if role == "prior":
            overlay_path = evidence_dir / "prior-binaries/overlay.json"
            source_root = evidence_dir / "prior-source"
        else:
            overlay_path = evidence_dir / "control-binaries/control-overlay.json"
            source_root = evidence_dir / "control-source"
        replacements = {}
        relative_files = [
            f"apps/backend/internal/backendapp/{name}"
            for name in RESULTS.ORDER06_OVERLAY_TEST_FILES
        ] + [RESULTS.ORDER06_EDITOR_SOURCE]
        for relative in relative_files:
            source = source_root / relative
            try:
                data = self.git_bytes(checkout, revision, relative)
            except subprocess.CalledProcessError:
                self.assertEqual("apps/backend/internal/backendapp/sso_upgrade_overlay_support_test.go", relative)
            else:
                source.parent.mkdir(parents=True, exist_ok=True)
                source.write_bytes(data)
            replacement = editor_overlay if relative == RESULTS.ORDER06_EDITOR_SOURCE else checkout / relative
            replacements[str(source.resolve())] = str(replacement.resolve())
        overlay_path.parent.mkdir(parents=True, exist_ok=True)
        overlay_path.write_text(json.dumps({"Replace": replacements}), encoding="utf-8")
        return overlay_path

    def run_checker(
        self, events, mutate_report=None, mutate_overlay=None, selected_cell=None, report_cell_names=None,
        postgres_major="16", use_fixture_inputs=False,
    ):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "upgrade-06.jsonl"
            report_path = Path(directory) / "upgrade-06.json"
            evidence_dir = Path(directory) / "evidence"
            prior_binary = evidence_dir / "prior-binaries/prior-backendapp.test"
            prior_overlay = evidence_dir / "prior-binaries/overlay.json"
            control_binary = evidence_dir / "control-binaries/base-control-backendapp.test"
            control_overlay = evidence_dir / "control-binaries/control-overlay.json"
            candidate_binary = evidence_dir / "candidate-backendapp.test"
            editor_overlay = evidence_dir / "editor-overlay-source.go"
            candidate_overlay = evidence_dir / "candidate-overlay.json"
            for artifact, data in (
                (prior_binary, b"prior helper binary"),
                (control_binary, b"control helper binary"),
                (candidate_binary, b"candidate test binary"),
            ):
                artifact.parent.mkdir(parents=True, exist_ok=True)
                artifact.write_bytes(data)
            checkout = Path(__file__).resolve().parents[2]
            prior = RESULTS.ORDER06_PRIOR_REVISION
            candidate = subprocess.run(
                ["git", "-C", str(checkout), "rev-parse", "HEAD"],
                check=True, capture_output=True, text=True,
            ).stdout.strip()
            pinned_editor_source = self.git_bytes(checkout, candidate, RESULTS.ORDER06_EDITOR_SOURCE)
            editor_overlay.write_text(
                patch_editor_source(pinned_editor_source.decode("utf-8")), encoding="utf-8",
            )
            prior_overlay = self.write_historical_overlay(checkout, evidence_dir, editor_overlay, "prior", prior)
            control_overlay = self.write_historical_overlay(
                checkout, evidence_dir, editor_overlay, "control", RESULTS.UPGRADE_CONTROL_REVISIONS["06"],
            )
            candidate_overlay.write_text(json.dumps({
                "Replace": {
                    str((checkout / RESULTS.ORDER06_EDITOR_SOURCE).resolve()): str(editor_overlay.resolve()),
                },
            }), encoding="utf-8")
            report = order06_upgrade_report()
            report["prior_revision"] = prior
            report["control_revision"] = RESULTS.UPGRADE_CONTROL_REVISIONS["06"]
            report["candidate_revision"] = candidate
            if report_cell_names is not None:
                report["cells"] = {name: report["cells"][name] for name in report_cell_names}
            if use_fixture_inputs:
                trusted_inputs = order06_trusted_inputs(report)
                trusted_inputs["prior"]["revision"] = prior
                trusted_inputs["candidate"]["revision"] = candidate
            else:
                trusted_inputs = RESULTS.collect_order06_build_inputs(
                    checkout, evidence_dir, editor_overlay, candidate_overlay, prior, candidate,
                )
            if mutate_overlay is not None:
                mutate_overlay({
                    "prior": prior_overlay,
                    "control": control_overlay,
                    "candidate": candidate_overlay,
                    "editor": editor_overlay,
                })
            role_revisions = {
                "prior": prior,
                "control": RESULTS.UPGRADE_CONTROL_REVISIONS["06"],
                "candidate": candidate,
            }
            for role in role_revisions:
                report["provenance"][role].update(trusted_inputs[role])
                report["provenance"][role].pop("build_overlay_sha256")
            report["provenance"]["editor_overlay_sha256"] = trusted_inputs["editor_overlay_sha256"]
            report["provenance"]["prior_helper_overlay_sha256"] = trusted_inputs["prior"]["build_overlay_sha256"]
            report["provenance"]["control_helper_overlay_sha256"] = trusted_inputs["control"]["build_overlay_sha256"]
            report["provenance"]["candidate_overlay_sha256"] = trusted_inputs["candidate"]["build_overlay_sha256"]
            for cell in report["cells"].values():
                for checkpoint, check in cell["checkpoints"].items():
                    role = RESULTS.UPGRADE_ORDER06_BUILD_REVISIONS.get(checkpoint, "candidate")
                    schema_role = RESULTS.UPGRADE_ORDER06_SCHEMA_MARKERS[checkpoint]
                    check["revision"] = role_revisions[role]
                    check["schema_version"] = role_revisions[schema_role]
                    details = check["details"]
                    details["source_tree"] = trusted_inputs[role]["source_tree"]
                    details["binary_sha256"] = trusted_inputs[role]["binary_sha256"]
                    details["editor_overlay_sha256"] = trusted_inputs["editor_overlay_sha256"]
                    details["build_overlay_sha256"] = trusted_inputs[role]["build_overlay_sha256"]
                    if details.get("outer_version") == "prior":
                        details["outer_version"] = prior
                    elif details.get("outer_version") == "candidate":
                        details["outer_version"] = candidate
            if mutate_report is not None:
                mutate_report(report)
            report_path.write_text(json.dumps(report), encoding="utf-8")
            path.write_text("".join(json.dumps(event) + "\n" for event in events), encoding="utf-8")
            output = io.StringIO()
            command = [
                "verify", "upgrade", "--order", "06", "--prior", prior, "--candidate", candidate,
                "--jsonl", str(path), "--report", str(report_path),
                "--checkout", str(checkout), "--evidence-dir", str(evidence_dir),
                "--editor-overlay", str(editor_overlay), "--candidate-overlay", str(candidate_overlay),
            ]
            if selected_cell is not None:
                command.extend(("--cell", selected_cell))
            if postgres_major is not None:
                command.extend(("--postgres-major", postgres_major))
            with redirect_stdout(output), redirect_stderr(output):
                if use_fixture_inputs:
                    with patch.object(RESULTS, "collect_order06_build_inputs", return_value=trusted_inputs):
                        status = RESULTS.main(command)
                else:
                    status = RESULTS.main(command)
            return status, output.getvalue()

    @staticmethod
    def symlink_parent_component_target(target, alias_root):
        target = target.resolve(strict=True)
        alias_root.mkdir(parents=True)
        parent_link = alias_root / "through-target-parent"
        parent_link.symlink_to(target.parent, target_is_directory=True)
        alias = parent_link / ".." / target.parent.name / target.name
        if alias.resolve(strict=True) != target:
            raise AssertionError("symlink-parent target must resolve to the approved file")
        go_cleaned = Path(os.path.normpath(str(alias)))
        if go_cleaned == target:
            raise AssertionError("Go's lexical path cleaning must reach a different file")
        go_cleaned.parent.mkdir(parents=True, exist_ok=True)
        go_cleaned.write_bytes(b"not the approved overlay replacement")
        return alias

    def test_candidate_editor_overlay_target_must_be_canonical_in_validator_and_cli(self):
        checkout = Path(__file__).resolve().parents[2]
        candidate = subprocess.run(
            ["git", "-C", str(checkout), "rev-parse", "HEAD"],
            check=True, capture_output=True, text=True,
        ).stdout.strip()
        pinned = self.git_bytes(checkout, candidate, RESULTS.ORDER06_EDITOR_SOURCE)
        expected_overlay = patch_editor_source(pinned.decode("utf-8")).encode("utf-8")

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            editor_overlay = root / "editors-store-fixed-time.go"
            editor_overlay.write_bytes(expected_overlay)
            source = (checkout / RESULTS.ORDER06_EDITOR_SOURCE).resolve(strict=True)
            alias_target = self.symlink_parent_component_target(editor_overlay, root / "candidate-target-alias")
            overlay_path = root / "candidate-overlay.json"
            overlay_path.write_text(json.dumps({
                "Replace": {str(source): str(alias_target)},
            }), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "overlay replacement target is not canonical"):
                RESULTS.validate_order06_overlay(
                    checkout, overlay_path, editor_overlay, candidate, candidate, "candidate",
                )

        def substitute_candidate_target(overlays):
            overlay = json.loads(overlays["candidate"].read_text(encoding="utf-8"))
            source, target = next(iter(overlay["Replace"].items()))
            alias_target = self.symlink_parent_component_target(
                Path(target), overlays["candidate"].parent / "candidate-target-alias",
            )
            overlay["Replace"] = {source: str(alias_target)}
            overlays["candidate"].write_text(json.dumps(overlay), encoding="utf-8")

        status, output = self.run_checker(
            upgrade_order06_events(), mutate_overlay=substitute_candidate_target,
        )
        self.assertEqual(1, status)
        self.assertIn("candidate overlay replacement target is not canonical", output)

    def test_historical_helper_overlay_target_must_be_canonical_in_validator_and_cli(self):
        checkout = Path(__file__).resolve().parents[2]
        candidate = subprocess.run(
            ["git", "-C", str(checkout), "rev-parse", "HEAD"],
            check=True, capture_output=True, text=True,
        ).stdout.strip()
        prior = RESULTS.ORDER06_PRIOR_REVISION

        def alias_historical_helper_target(overlay_path, alias_root):
            overlay = json.loads(overlay_path.read_text(encoding="utf-8"))
            relative = "apps/backend/internal/backendapp/sso_upgrade_harness_test.go"
            source = next(key for key in overlay["Replace"] if Path(key).as_posix().endswith(relative))
            alias_target = self.symlink_parent_component_target(
                Path(overlay["Replace"][source]), alias_root,
            )
            overlay["Replace"][source] = str(alias_target)
            overlay_path.write_text(json.dumps(overlay), encoding="utf-8")

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            editor_overlay = root / "editors-store-fixed-time.go"
            pinned = self.git_bytes(checkout, candidate, RESULTS.ORDER06_EDITOR_SOURCE)
            editor_overlay.write_text(patch_editor_source(pinned.decode("utf-8")), encoding="utf-8")
            overlay_path = self.write_historical_overlay(
                checkout, root / "evidence", editor_overlay, "prior", prior,
            )
            alias_historical_helper_target(overlay_path, root / "prior-target-alias")
            with self.assertRaisesRegex(ValueError, "prior overlay replacement target is not canonical"):
                RESULTS.validate_order06_overlay(
                    checkout, overlay_path, editor_overlay, prior, candidate, "prior",
                )

        def substitute_prior_target(overlays):
            alias_historical_helper_target(
                overlays["prior"], overlays["prior"].parent / "prior-target-alias",
            )

        status, output = self.run_checker(
            upgrade_order06_events(), mutate_overlay=substitute_prior_target,
        )
        self.assertEqual(1, status)
        self.assertIn("prior overlay replacement target is not canonical", output)

    def test_exact_package_and_cell_hierarchy_passes(self):
        status, output = self.run_checker(upgrade_order06_events())
        self.assertEqual(0, status, output)
        self.assertIn("upgrade", output)

    def test_selected_sqlite_cell_uses_exact_events_and_report_scope(self):
        cell = "sqlite/legacy-plugin/tenancy-on"
        events = upgrade_order06_events((cell,))
        status, output = self.run_checker(
            events, selected_cell=cell, report_cell_names=(cell,), postgres_major=None, use_fixture_inputs=True,
        )
        self.assertEqual(0, status, output)
        self.assertIn("upgrade", output)

        status, output = self.run_checker(
            events, report_cell_names=(cell,), postgres_major="16", use_fixture_inputs=True,
        )
        self.assertEqual(1, status)
        self.assertIn("missing required tests", output)

        status, output = self.run_checker(
            events, selected_cell=cell,
            report_cell_names=(cell, "sqlite/local/tenancy-off"), postgres_major=None, use_fixture_inputs=True,
        )
        self.assertEqual(1, status)
        self.assertIn("want exactly", output)

    def test_build_inputs_require_exact_overlay_inventory_and_replacement_sources(self):
        checkout = Path(__file__).resolve().parents[2]
        relative = "apps/backend/internal/backendapp/sso_upgrade_cells_test.go"
        source = self.git_bytes(checkout, "HEAD", relative)
        with tempfile.TemporaryDirectory() as directory:
            replacement = Path(directory) / "replacement.go"
            replacement.write_bytes(source)
            digest = RESULTS.validate_order06_replacement_source(checkout, "HEAD", relative, replacement, "test")
            self.assertEqual(hashlib.sha256(source).hexdigest(), digest)
            replacement.write_bytes(source + b"// changed\n")
            with self.assertRaisesRegex(ValueError, "differs from candidate Git blob"):
                RESULTS.validate_order06_replacement_source(checkout, "HEAD", relative, replacement, "test")

        def drop_historical_replacement(overlays):
            overlay = json.loads(overlays["prior"].read_text(encoding="utf-8"))
            overlay["Replace"].pop(next(iter(overlay["Replace"])))
            overlays["prior"].write_text(json.dumps(overlay), encoding="utf-8")

        status, output = self.run_checker(
            upgrade_order06_events(), mutate_overlay=drop_historical_replacement,
        )
        self.assertEqual(1, status)
        self.assertIn("replacement inventory is incomplete", output)

        def substitute_candidate_overlay(overlays):
            overlays["candidate"].write_text('{"Replace":{}}', encoding="utf-8")

        status, output = self.run_checker(
            upgrade_order06_events(), mutate_overlay=substitute_candidate_overlay,
        )
        self.assertEqual(1, status)
        self.assertIn("requires absolute replacement paths", output)

        def cleanup_temporary_control_sources(overlays):
            source_root = overlays["control"].parent.parent / "control-source"
            for path in sorted(source_root.rglob("*"), reverse=True):
                if path.is_file():
                    path.unlink()
                elif path.is_dir():
                    path.rmdir()
            source_root.rmdir()

        status, output = self.run_checker(
            upgrade_order06_events(), mutate_overlay=cleanup_temporary_control_sources,
        )
        self.assertEqual(0, status, output)

    def test_candidate_editor_overlay_source_resolves_under_checkout_in_validator_and_cli(self):
        checkout = Path(__file__).resolve().parents[2]
        candidate = subprocess.run(
            ["git", "-C", str(checkout), "rev-parse", "HEAD"],
            check=True, capture_output=True, text=True,
        ).stdout.strip()
        pinned = self.git_bytes(checkout, candidate, RESULTS.ORDER06_EDITOR_SOURCE)
        expected_overlay = patch_editor_source(pinned.decode("utf-8")).encode("utf-8")

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            editor_overlay = root / "editors-store-fixed-time.go"
            editor_overlay.write_bytes(expected_overlay)
            unrelated_source = root / "other-checkout" / RESULTS.ORDER06_EDITOR_SOURCE
            overlay_path = root / "candidate-overlay.json"
            overlay_path.write_text(json.dumps({
                "Replace": {str(unrelated_source): str(editor_overlay)},
            }), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "candidate editor overlay source must resolve under checkout"):
                RESULTS.validate_order06_overlay(
                    checkout, overlay_path, editor_overlay, candidate, candidate, "candidate",
                )

            canonical_source = (checkout / RESULTS.ORDER06_EDITOR_SOURCE).resolve(strict=True)
            symlink_source = root / "symlink-checkout" / RESULTS.ORDER06_EDITOR_SOURCE
            symlink_source.parent.mkdir(parents=True)
            symlink_source.symlink_to(canonical_source)
            overlay_path.write_text(json.dumps({
                "Replace": {str(symlink_source): str(editor_overlay)},
            }), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "candidate editor overlay source key is not canonical"):
                RESULTS.validate_order06_overlay(
                    checkout, overlay_path, editor_overlay, candidate, candidate, "candidate",
                )

        def substitute_candidate_source(overlays):
            overlay = json.loads(overlays["candidate"].read_text(encoding="utf-8"))
            target = next(iter(overlay["Replace"].values()))
            overlay["Replace"] = {
                str(Path("/unrelated/root") / RESULTS.ORDER06_EDITOR_SOURCE): target,
            }
            overlays["candidate"].write_text(json.dumps(overlay), encoding="utf-8")

        status, output = self.run_checker(
            upgrade_order06_events(), mutate_overlay=substitute_candidate_source,
        )
        self.assertEqual(1, status)
        self.assertIn("candidate editor overlay source must resolve under checkout", output)

        def substitute_candidate_source_with_symlink_alias(overlays):
            overlay = json.loads(overlays["candidate"].read_text(encoding="utf-8"))
            target = next(iter(overlay["Replace"].values()))
            source = (checkout / RESULTS.ORDER06_EDITOR_SOURCE).resolve(strict=True)
            symlink_source = overlays["candidate"].parent / "symlink-checkout" / RESULTS.ORDER06_EDITOR_SOURCE
            symlink_source.parent.mkdir(parents=True)
            symlink_source.symlink_to(source)
            overlay["Replace"] = {str(symlink_source): target}
            overlays["candidate"].write_text(json.dumps(overlay), encoding="utf-8")

        status, output = self.run_checker(
            upgrade_order06_events(), mutate_overlay=substitute_candidate_source_with_symlink_alias,
        )
        self.assertEqual(1, status)
        self.assertIn("candidate editor overlay source key is not canonical", output)

    def test_editor_clock_overlay_matches_pinned_git_blob_and_generator_in_validator_and_cli(self):
        checkout = Path(__file__).resolve().parents[2]
        candidate = subprocess.run(
            ["git", "-C", str(checkout), "rev-parse", "HEAD"],
            check=True, capture_output=True, text=True,
        ).stdout.strip()
        source = (checkout / RESULTS.ORDER06_EDITOR_SOURCE).resolve(strict=True)
        pinned = self.git_bytes(checkout, candidate, RESULTS.ORDER06_EDITOR_SOURCE)
        expected_overlay = patch_editor_source(pinned.decode("utf-8")).encode("utf-8")

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            editor_overlay = root / "editors-store-fixed-time.go"
            editor_overlay.write_bytes(expected_overlay)
            overlay_path = root / "candidate-overlay.json"
            overlay_path.write_text(json.dumps({"Replace": {str(source): str(editor_overlay)}}), encoding="utf-8")
            RESULTS.validate_order06_overlay(
                checkout, overlay_path, editor_overlay, candidate, candidate, "candidate",
            )

            altered_overlay = expected_overlay.replace(
                FIXED_TIME.encode("utf-8"),
                b"time.Date(2026, time.January, 1, 0, 0, 1, 0, time.UTC)",
            )
            self.assertNotEqual(expected_overlay, altered_overlay)
            editor_overlay.write_bytes(altered_overlay)
            with self.assertRaisesRegex(ValueError, "fixed-time editor overlay differs from deterministic generator output"):
                RESULTS.validate_order06_overlay(
                    checkout, overlay_path, editor_overlay, candidate, candidate, "candidate",
                )

        def shift_editor_clock(overlays):
            editor = Path(overlays["editor"])
            original = editor.read_bytes()
            shifted = original.replace(
                FIXED_TIME.encode("utf-8"),
                b"time.Date(2026, time.January, 1, 0, 0, 1, 0, time.UTC)",
            )
            self.assertNotEqual(original, shifted)
            editor.write_bytes(shifted)

        status, output = self.run_checker(
            upgrade_order06_events(), mutate_overlay=shift_editor_clock,
        )
        self.assertEqual(1, status)
        self.assertIn("fixed-time editor overlay differs from deterministic generator output", output)

    def test_overlay_inventory_matches_the_go_build_helper(self):
        checkout = Path(__file__).resolve().parents[2]
        source_path = checkout / "apps/backend/internal/backendapp/sso_upgrade_harness_test.go"
        source = source_path.read_text(encoding="utf-8")
        function = source.split("func ssoUpgradePriorOverlayTestFiles()", 1)[1].split("\n}", 1)[0]
        self.assertEqual(list(RESULTS.ORDER06_OVERLAY_TEST_FILES), re.findall(r'"([^"]+)"', function))
        self.assertIn(RESULTS.ORDER06_EDITOR_SOURCE, source)

    def test_report_rejects_provenance_fields_that_match_only_copied_references(self):
        def mutate_prior_tree(report):
            report["provenance"]["prior"]["source_tree"] = "9" * 40
            for cell in report["cells"].values():
                for checkpoint in cell["checkpoints"].values():
                    if checkpoint["details"]["build"] == "prior":
                        checkpoint["details"]["source_tree"] = "9" * 40

        status, output = self.run_checker(upgrade_order06_events(), mutate_prior_tree)
        self.assertEqual(1, status)
        self.assertIn("source_tree does not match independent build inputs", output)

        def mutate_control_binary(report):
            report["provenance"]["control"]["binary_sha256"] = "8" * 64
            for cell in report["cells"].values():
                for checkpoint in cell["checkpoints"].values():
                    if checkpoint["details"]["build"] == "base-control":
                        checkpoint["details"]["binary_sha256"] = "8" * 64

        status, output = self.run_checker(upgrade_order06_events(), mutate_control_binary)
        self.assertEqual(1, status)
        self.assertIn("binary_sha256 does not match independent build inputs", output)

        def mutate_candidate_overlay(report):
            report["provenance"]["candidate_overlay_sha256"] = "7" * 64
            for cell in report["cells"].values():
                for checkpoint in cell["checkpoints"].values():
                    if checkpoint["details"]["build"] == "candidate":
                        checkpoint["details"]["build_overlay_sha256"] = "7" * 64

        status, output = self.run_checker(upgrade_order06_events(), mutate_candidate_overlay)
        self.assertEqual(1, status)
        self.assertIn("candidate build overlay does not match its independent file", output)

    def test_rejects_wrong_package_package_failure_duplicate_and_extra_cell_events(self):
        events = upgrade_order06_events()
        wrong_package = json.loads(json.dumps(events))
        next(event for event in wrong_package if event.get("Action") == "run" and event.get("Test") == "TestSSOUpgradeCompatibility") ["Package"] = "wrong/package"
        cases = [(wrong_package, "unexpected packages")]

        package_failure = json.loads(json.dumps(events))
        package_failure[-1]["Action"] = "fail"
        cases.append((package_failure, "package result"))

        duplicate = json.loads(json.dumps(events))
        run = next(event for event in duplicate if event.get("Action") == "run" and event.get("Test") == "TestSSOUpgradeCompatibility/sqlite/local/tenancy-off")
        duplicate.insert(duplicate.index(run) + 1, dict(run))
        cases.append((duplicate, "duplicate"))

        extra = json.loads(json.dumps(events))
        extra.insert(-1, {"Action": "run", "Package": self.PACKAGE, "Test": "TestSSOUpgradeCompatibility/extra"})
        cases.append((extra, "unexpected test names"))

        for candidate, diagnostic in cases:
            with self.subTest(diagnostic=diagnostic):
                status, output = self.run_checker(candidate)
                self.assertEqual(1, status)
                self.assertIn(diagnostic, output)

    def test_requires_package_start_and_pass_to_bound_the_test_hierarchy(self):
        cases = []

        start_after_tests = json.loads(json.dumps(upgrade_order06_events()))
        package_start = next(event for event in start_after_tests if event.get("Action") == "start")
        start_after_tests.remove(package_start)
        start_after_tests.append(package_start)
        cases.append((start_after_tests, "package start must precede test runs"))

        pass_before_tests = json.loads(json.dumps(upgrade_order06_events()))
        package_pass = next(
            event for event in pass_before_tests
            if event.get("Package") == self.PACKAGE and "Test" not in event and event.get("Action") == "pass"
        )
        pass_before_tests.remove(package_pass)
        pass_before_tests.insert(1, package_pass)
        cases.append((pass_before_tests, "package pass must follow test results"))

        for candidate, diagnostic in cases:
            with self.subTest(diagnostic=diagnostic):
                status, output = self.run_checker(candidate)
                self.assertEqual(1, status)
                self.assertIn(diagnostic, output)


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

    def test_refresh_rejects_order06_upgrade_controls(self):
        events = refresh_events(include_extra=True)
        comparator = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06"
        manifest = "TestSSOUpgradeManifestPinsHistoricalRevision/06"
        events.extend(
            event
            for event in upgrade_negative_06_events()
            if (
                event.get("Test") == comparator
                or event.get("Test") == manifest
                or (
                    isinstance(event.get("Test"), str)
                    and event["Test"].startswith(comparator + "/")
                )
            )
        )
        with self.assertRaisesRegex(ValueError, "unexpected test names"):
            RESULTS.verify_refresh(events)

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

    def test_order06_negative_controls_are_rejected_from_unit_grants(self):
        results = unit_grant_events()
        comparator = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06"
        manifest = "TestSSOUpgradeManifestPinsHistoricalRevision/06"
        results.extend(
            event
            for event in upgrade_negative_06_events()
            if event.get("Test") == manifest
            or (
                isinstance(event.get("Test"), str)
                and event["Test"].startswith(comparator + "/")
            )
        )
        with self.assertRaisesRegex(ValueError, "unexpected test names"):
            RESULTS.verify_unit_grants(results)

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


class OIDCSettingsBrowserResultsTests(unittest.TestCase):
    CAPTURES = {
        "desktop": (
            "desktop-empty.png", "desktop-invalid.png", "desktop-saving.png",
            "desktop-saved.png", "desktop-retry.png", "desktop-suspended.png",
            "desktop-reapproved.png", "desktop-fresh-signin.png",
        ),
        "phone": (
            "phone-empty.png", "phone-invalid.png", "phone-saving.png",
            "phone-saved.png", "phone-retry.png", "phone-suspended.png",
            "phone-reapproved.png", "phone-fresh-signin.png",
        ),
    }
    PROJECTS = {"desktop": "auth", "phone": "mobile-chrome"}
    VIEWPORTS = {"desktop": (1440, 900), "phone": (390, 844)}

    @staticmethod
    def png(width: int, height: int, seed: int, uniform: bool = False) -> bytes:
        def chunk(name: bytes, body: bytes) -> bytes:
            return struct.pack(">I", len(body)) + name + body + struct.pack(">I", zlib.crc32(name + body))

        pixels = bytearray()
        for y in range(height):
            pixels.append(0)
            value = seed if uniform else (seed + y) % 256
            pixels.extend(bytes((value, (seed * 3) % 256, (value + seed * 7) % 256, 255)) * width)
        header = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
        body = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", zlib.compress(bytes(pixels))) + chunk(b"IEND", b"")
        return body

    @staticmethod
    def report(project: str) -> dict:
        return {
            "errors": [],
            "suites": [
                {
                    "title": "file",
                    "specs": [
                        {
                            "title": "@sso06-settings OpenID Connect installation settings",
                            "tags": ["sso06-settings"],
                            "tests": [
                                {
                                    "projectName": project,
                                    "status": "expected",
                                    "results": [{"status": "passed", "retry": 0}],
                                }
                            ],
                        }
                    ],
                }
            ],
        }

    def write_evidence(self, directory: str, duplicate_pixels: bool = False) -> tuple[Path, Path, Path, list[Path]]:
        root = Path(directory)
        reports: dict[str, Path] = {}
        captures: list[Path] = []
        seed = 1
        for layout, names in self.CAPTURES.items():
            report = root / f"{layout}.json"
            report.write_text(json.dumps(self.report(self.PROJECTS[layout])), encoding="utf-8")
            reports[layout] = report
            width, height = self.VIEWPORTS[layout]
            output = root / layout / "spec-output"
            output.mkdir(parents=True)
            for name in names:
                capture = output / name
                image_seed = 1 if duplicate_pixels else seed
                capture.write_bytes(self.png(width, height, image_seed))
                captures.append(capture)
                seed += 1
        return reports["desktop"], reports["phone"], root / "capture-map.json", captures

    def verify(self, desktop: Path, phone: Path, capture_map: Path) -> int:
        return RESULTS.main([
            "verify", "oidc-browser", "--desktop", str(desktop), "--phone", str(phone),
            "--capture-map", str(capture_map),
        ])

    def assert_rejected(self, desktop: Path, phone: Path, capture_map: Path, diagnostic: str) -> None:
        output = io.StringIO()
        with redirect_stdout(output), redirect_stderr(output):
            status = self.verify(desktop, phone, capture_map)
        self.assertEqual(1, status, output.getvalue())
        self.assertIn(diagnostic, output.getvalue())

    def test_exact_reports_and_captures_write_capture_map(self):
        with tempfile.TemporaryDirectory() as directory:
            desktop, phone, capture_map, captures = self.write_evidence(directory)
            output = io.StringIO()
            with redirect_stdout(output):
                self.assertEqual(0, self.verify(desktop, phone, capture_map))
            self.assertIn("oidc-browser", output.getvalue())
            manifest = json.loads(capture_map.read_text(encoding="utf-8"))
            self.assertEqual(16, len(manifest["captures"]))
            records = {record["path"]: record for record in manifest["captures"]}
            self.assertEqual(16, len(records))
            for capture in captures:
                relative = capture.relative_to(capture_map.parent).as_posix()
                record = records[relative]
                self.assertEqual(hashlib.sha256(capture.read_bytes()).hexdigest(), record["sha256"])
                self.assertEqual("@sso06-settings OpenID Connect installation settings", record["test"])
                self.assertIn(record["report"], {"desktop.json", "phone.json"})
                self.assertTrue(record["state"])

    def test_reports_reject_empty_wrong_project_duplicate_retry_skip_and_error(self):
        mutations = (
            (lambda report: report["suites"][0]["specs"].clear(), "no browser tests collected"),
            (lambda report: report["suites"][0]["specs"][0]["tests"][0].__setitem__("projectName", "wrong"), "browser test project"),
            (lambda report: report["suites"][0]["specs"][0]["tests"][0]["results"][0].__setitem__("retry", 1), "first attempt"),
            (lambda report: report["suites"][0]["specs"][0]["tests"][0]["results"][0].__setitem__("status", "skipped"), "result status"),
            (lambda report: report["suites"][0]["specs"][0]["tests"][0]["results"][0].__setitem__("errors", [{"message": "inner error"}]), "contains test errors"),
            (lambda report: report["errors"].append({"message": "browser error"}), "browser report contains errors"),
        )
        with tempfile.TemporaryDirectory() as directory:
            desktop, phone, capture_map, _ = self.write_evidence(directory)
            for mutate, diagnostic in mutations:
                with self.subTest(diagnostic=diagnostic):
                    report = self.report("auth")
                    mutate(report)
                    desktop.write_text(json.dumps(report), encoding="utf-8")
                    self.assert_rejected(desktop, phone, capture_map, diagnostic)
            duplicate = self.report("auth")
            duplicate["suites"][0]["specs"].append(duplicate["suites"][0]["specs"][0])
            desktop.write_text(json.dumps(duplicate), encoding="utf-8")
            self.assert_rejected(desktop, phone, capture_map, "exactly one browser test")

    def test_captures_reject_missing_duplicate_hidden_symlink_truncated_wrong_size_blank_and_pixel_reuse(self):
        with tempfile.TemporaryDirectory() as directory:
            desktop, phone, capture_map, captures = self.write_evidence(directory)
            first = captures[0]
            saved = first.read_bytes()
            first.unlink()
            self.assert_rejected(desktop, phone, capture_map, "missing required capture")
            first.write_bytes(saved)

            duplicate = first.parents[1] / first.name
            duplicate.write_bytes(saved)
            self.assert_rejected(desktop, phone, capture_map, "duplicate required capture")
            duplicate.unlink()

            first.write_bytes(b"\\x89PNG\\r\\n\\x1a\\n")
            self.assert_rejected(desktop, phone, capture_map, "invalid PNG capture")
            first.write_bytes(saved)

            width, height = self.VIEWPORTS["desktop"]
            first.write_bytes(self.png(width - 1, height, 40))
            self.assert_rejected(desktop, phone, capture_map, "dimensions")
            first.write_bytes(self.png(width, height, 40, uniform=True))
            self.assert_rejected(desktop, phone, capture_map, "blank PNG")
            first.write_bytes(saved)

            hidden = first.parent / ".hidden.png"
            hidden.write_bytes(saved)
            self.assert_rejected(desktop, phone, capture_map, "hidden path")
            hidden.unlink()

            reused = captures[1]
            reused.write_bytes(saved)
            self.assert_rejected(desktop, phone, capture_map, "duplicate pixel content")
            reused.write_bytes(self.png(width, height, 2))

    def test_symlink_component_and_cross_layout_dimensions_are_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            desktop, phone, capture_map, captures = self.write_evidence(directory)
            capture = captures[0]
            real = capture.with_name("real.png")
            capture.rename(real)
            try:
                capture.symlink_to(real.name)
            except OSError as error:
                self.skipTest(f"symlink creation unavailable: {error}")
            self.assert_rejected(desktop, phone, capture_map, "symlink component")
            capture.unlink()
            real.rename(capture)

            phone_capture = captures[-1]
            phone_capture.write_bytes(self.png(*self.VIEWPORTS["desktop"], 200))
            self.assert_rejected(desktop, phone, capture_map, "dimensions")

    def test_all_fourteen_capture_paths_reject_missing_duplicate_and_bad_images(self):
        with tempfile.TemporaryDirectory() as directory:
            _, _, _, captures = self.write_evidence(directory)
            root = Path(directory)
            for capture in captures:
                layout = capture.relative_to(root).parts[0]
                original = capture.read_bytes()
                with self.subTest(capture=capture.name, condition="missing"):
                    capture.unlink()
                    with self.assertRaisesRegex(ValueError, "missing required capture"):
                        RESULTS._oidc_capture_files(root, layout)
                    capture.write_bytes(original)
                with self.subTest(capture=capture.name, condition="duplicate"):
                    duplicate_dir = capture.parent / "duplicate-control"
                    duplicate_dir.mkdir()
                    duplicate = duplicate_dir / capture.name
                    duplicate.write_bytes(original)
                    with self.assertRaisesRegex(ValueError, "duplicate required capture"):
                        RESULTS._oidc_capture_files(root, layout)
                    duplicate.unlink()
                    duplicate_dir.rmdir()
                with self.subTest(capture=capture.name, condition="hidden"):
                    hidden = capture.parent / f".{capture.name}"
                    hidden.write_bytes(original)
                    with self.assertRaisesRegex(ValueError, "hidden path"):
                        RESULTS._oidc_capture_files(root, layout)
                    hidden.unlink()
                with self.subTest(capture=capture.name, condition="symlink"):
                    target = capture.with_name(f"{capture.stem}-real.png")
                    capture.rename(target)
                    try:
                        capture.symlink_to(target.name)
                    except OSError as error:
                        capture.unlink(missing_ok=True)
                        target.rename(capture)
                        self.skipTest(f"symlink creation unavailable: {error}")
                    with self.assertRaisesRegex(ValueError, "symlink component"):
                        RESULTS._oidc_capture_files(root, layout)
                    capture.unlink()
                    target.rename(capture)
                width, height = self.VIEWPORTS[layout]
                corruptions = (
                    (b"", "empty PNG"),
                    (b"\\x89PNG\\r\\n\\x1a\\n", "invalid PNG capture"),
                    (original[:-8], "truncated chunk"),
                    (self.png(width - 1, height, 240), "dimensions"),
                )
                for content, diagnostic in corruptions:
                    with self.subTest(capture=capture.name, condition=diagnostic):
                        capture.write_bytes(content)
                        with self.assertRaisesRegex(ValueError, diagnostic):
                            RESULTS._decode_oidc_png(capture, layout)
                capture.write_bytes(original)

    def test_checker_requires_reports_and_capture_map(self):
        with self.assertRaises(SystemExit):
            RESULTS.main(["verify", "oidc-browser"])

    def test_empty_selection_reports_the_project_failure_before_root_mismatch(self):
        with tempfile.TemporaryDirectory() as directory:
            desktop, phone, capture_map, _ = self.write_evidence(directory)
            negative_root = Path(directory) / "negative"
            negative_root.mkdir()
            for layout, project in self.PROJECTS.items():
                negative = negative_root / f"{layout}.json"
                report = self.report(project)
                report["suites"][0]["specs"].clear()
                negative.write_text(json.dumps(report), encoding="utf-8")
                selected_desktop = negative if layout == "desktop" else desktop
                selected_phone = negative if layout == "phone" else phone
                self.assert_rejected(selected_desktop, selected_phone, capture_map, f"{project}: no browser tests collected")


if __name__ == "__main__":
    unittest.main()
