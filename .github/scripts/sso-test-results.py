#!/usr/bin/env python3
"""Validate required SSO Go test selectors and historical upgrade reports."""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any


CONTROL_REVISION = "b5d683e292bd3982a079a3bc94d930c2961cdced"
UPGRADE_CELLS = tuple(
    f"{engine}/{mode}"
    for engine in ("sqlite", "postgres")
    for mode in (
        "auth-off/no-tenancy",
        "local/tenancy-off",
        "local/tenancy-on",
        "legacy-plugin/tenancy-off",
        "legacy-plugin/tenancy-on",
    )
)
UPGRADE_CHECKPOINTS = {
    "01": frozenset(
        {
            "baseline",
            "base-control",
            "base-control-restart-1",
            "base-control-restart-2",
            "upgrade",
            "restart-1",
            "restart-2",
            "unsupported-opt-in",
            "matched-prior-restore",
            "interrupt-before-commit",
            "expansion-before-commit",
            "interrupt-retry-1",
            "expansion-after-commit",
            "interrupt-retry-2",
            "expansion-retry",
            "interrupt-after-commit-before-version-ack",
            "post-commit-retry-1",
            "post-commit-retry-2",
        }
    ),
    "02": frozenset(
        {
            "baseline",
            "base-control",
            "base-control-restart-1",
            "base-control-restart-2",
            "upgrade",
            "restart-1",
            "restart-2",
            "unsupported-opt-in",
            "matched-prior-restore",
            "interrupt-before-commit",
            "interrupt-retry-1",
            "interrupt-retry-2",
            "interrupt-after-commit-before-version-ack",
            "post-commit-retry-1",
            "post-commit-retry-2",
        }
    ),
}
RECOVERY_SELECTORS = (
    "TestOfflineRecoveryPostgresFence/other-home",
    "TestOfflineRecoveryPostgresFence/other-home/ordinary-database-owner-lacks-maintenance-proof",
    "TestOfflineRecoveryPostgresFence/late-writer",
    "TestOfflineRecoveryPostgresFence/startup-in-flight-object-lock-refuses-before-mutation",
    "TestOfflineRecoveryPostgresFence/interruption",
    "TestOfflineRecoveryPostgresFence/exclusive-commit",
)
BACKENDAPP_SELECTORS = (
    "TestPluginSSOV2AdapterWiresNonceAndRejectsApprovalRevokedDuringRPC",
    "TestSSOAccountLifecycle",
    "TestSSOAccountLifecycle/sqlite/identity/first-private-workspace",
    "TestSSOAccountLifecycle/postgres/identity/first-private-workspace",
)
AUTH_SELECTORS = (
    "TestSSOInstanceScopeIgnoresRetainedTenantAssignmentWhenTenancyIsOff",
    "TestSSOAdminGroupCannotBeTheOnlyAdmissionConstraint",
    "TestValidCanonicalSSOOriginRejectsEmptyValue",
    "TestSSOV2BindingCurrentRequiresActiveModeAndEnabledAuth",
    "TestSSOInstanceBindingIsRejectedAtCommitWhenTenancyIsEnabled",
    "TestSSOConnectCredentialStoreFailureRemainsRetryable",
    "TestSSOAttemptStoreFailureRemainsRetryable",
    "TestSSOProvisioningRejectsNormalizedEmailCollisionAcrossTenants",
    "TestSSOConnectDefersMappedAuthorityUntilAdmittedSignIn",
    "TestSSOConnectRejectsPrivilegedUserAtCommitEvenWithMemberProjection",
    "TestSSOV2ProvisioningLinksSubjectAndPreservesStoredEmail",
    "TestSSOV2ConcurrentSubjectCallbacksResolveOneAccount",
    "TestSSOV2LateFinishAfterPasswordLoginOrLogoutDoesNotWrite",
    "TestLoginWithBrowserReturnsCommittedGenerationForCookieName",
    "TestLocalAdminDemotesBeforeLinkAndFreshMappedSignInPreservesRecoveryAuthority",
    "TestServiceLoadsDurableSSOMode",
    "TestAuthenticateExternalRejectedInActiveSSOMode",
    "TestOfflineRecoveryRotatesOnlySelectedLocalAuthority",
    "TestOfflineRecoveryAuditFailureRollsBackCredentialAndRevocations",
    "TestOfflineRecoveryRequiresLocalRecoveryAuthorityInBoundScope",
    "TestOfflineRecoveryPreflightRejectsIneligibleTargets",
    "TestSSOControlMutationRequiresFreshLocalPasswordSession",
    "TestSSOControlMutationRejectsPATMappedAndUnprovenSessions",
    "TestSSOControlAuthorityRequiresIndependentLocalCredentialAcrossTenancyModes",
    "TestDisabledSSOLinkDoesNotRemoveLocalControlAuthority",
    "TestTenantOperatorLocalAuthorityRequiresActiveHomeTenant",
    "TestSSOLinkedAccountCannotBeManuallyPromoted",
    "TestActiveSSOMappedAdminCannotMutateLocalRecoveryAuthorities",
    "TestActiveSSODemotionRequiresIndependentLocalPasswordAdmin",
    "TestActiveSSORemovalProtectsTheLastIndependentOperator",
    "TestConcurrentActiveSSORemovalsKeepLocalAuthorities",
    "TestUpdateSSOPolicyRequiresLocalRecoveryAuthorityInBoundScope",
    "TestUpdateSSOPolicyAllowsGroupOnlyAdminRuleWithSeparateAdmissionConstraint",
)
USAGE_HISTORY_SELECTORS = ("TestUsageHistoryDisabledStartupReopensCompletedCursors",)


def load_events(path: Path) -> list[dict[str, Any]]:
    events: list[dict[str, Any]] = []
    with path.open(encoding="utf-8") as stream:
        for line_number, line in enumerate(stream, start=1):
            try:
                event = json.loads(line)
            except json.JSONDecodeError as error:
                raise ValueError(f"{path}:{line_number}: invalid Go JSON event: {error}") from error
            if not isinstance(event, dict):
                raise ValueError(f"{path}:{line_number}: Go JSON event must be an object")
            events.append(event)
    return events


def terminal_actions(events: list[dict[str, Any]]) -> dict[str, list[str]]:
    terminal = {"pass", "fail", "skip"}
    results: dict[str, list[str]] = {}
    for event in events:
        name, action = event.get("Test"), event.get("Action")
        if isinstance(name, str) and action in terminal:
            results.setdefault(name, []).append(action)
    return results


def verify_exact_selectors(events: list[dict[str, Any]], expected: tuple[str, ...], suite: str) -> None:
    results = terminal_actions(events)
    expected_roots = {name.split("/", 1)[0] for name in expected}
    observed_roots = {
        name.split("/", 1)[0]
        for event in events
        if isinstance((name := event.get("Test")), str)
    }
    unexpected = observed_roots - expected_roots
    if unexpected:
        raise ValueError(f"{suite}: unexpected test roots: {sorted(unexpected)}")
    failures: list[str] = []
    for selector in expected:
        actions = results.get(selector, [])
        starts = [event for event in events if event.get("Test") == selector and event.get("Action") == "run"]
        if not starts:
            failures.append(f"{selector}: missing run event")
        if actions != ["pass"]:
            failures.append(f"{selector}: terminal actions {actions}, want exactly ['pass']")
    skipped = sorted(
        name
        for name, actions in results.items()
        if any(action == "skip" for action in actions)
        and name.split("/", 1)[0] in expected_roots
    )
    if skipped:
        failures.append(f"unexpected skips: {skipped}")
    failed = sorted(
        name
        for name, actions in results.items()
        if any(action == "fail" for action in actions)
        and name.split("/", 1)[0] in expected_roots
    )
    if failed:
        failures.append(f"failed selectors: {failed}")
    if failures:
        raise ValueError(f"{suite}: " + "; ".join(failures))


def verify_upgrade_report(path: Path, order: str, prior: str, candidate: str) -> None:
    report = json.loads(path.read_text(encoding="utf-8"))
    expected_fixture = f"upgrade-{order}-prior-1"
    if report.get("fixture_revision") != expected_fixture:
        raise ValueError(f"upgrade report fixture = {report.get('fixture_revision')!r}, want {expected_fixture!r}")
    if report.get("prior_revision") != prior:
        raise ValueError(f"upgrade report prior = {report.get('prior_revision')!r}, want {prior!r}")
    if report.get("control_revision") != CONTROL_REVISION:
        raise ValueError(f"upgrade report control = {report.get('control_revision')!r}, want {CONTROL_REVISION!r}")
    if report.get("candidate_revision") != candidate:
        raise ValueError(f"upgrade report candidate = {report.get('candidate_revision')!r}, want {candidate!r}")
    cells = report.get("cells")
    if not isinstance(cells, dict) or set(cells) != set(UPGRADE_CELLS):
        found = sorted(cells) if isinstance(cells, dict) else cells
        raise ValueError(f"upgrade report cells = {found!r}, want exactly {sorted(UPGRADE_CELLS)!r}")
    for name in UPGRADE_CELLS:
        probes = cells[name].get("baseline_probes", {})
        if not probes.get("engine_version"):
            raise ValueError(f"upgrade report cell {name} has no engine version")
        checkpoints = cells[name].get("checkpoints", {})
        expected_checkpoints = UPGRADE_CHECKPOINTS[order]
        if set(checkpoints) != expected_checkpoints:
            raise ValueError(
                f"upgrade report cell {name} checkpoints = {sorted(checkpoints)!r}, "
                f"want exactly {sorted(expected_checkpoints)!r}"
            )
        if any("match_baseline" not in check for check in checkpoints.values()):
            raise ValueError(f"upgrade report cell {name} has a checkpoint without an explicit comparison result")


def verify_dsn_only(events: list[dict[str, Any]]) -> None:
    results = terminal_actions(events)
    root = "TestOfflineRecoveryPostgresFence"
    if results != {root: ["skip"]}:
        raise ValueError(f"DSN-only launcher gate results = {results!r}, want only an explicit root skip")
    if not any(event.get("Test") == root and event.get("Action") == "run" for event in events):
        raise ValueError("DSN-only launcher gate did not execute its test selector")
    output = "\n".join(str(event.get("Output", "")) for event in events)
    if "KANDEV_TEST_SSO_RECOVERY_POSTGRES=1" not in output:
        raise ValueError("DSN-only launcher gate did not report its explicit specialized fixture gate")


def selector_regex(selectors: tuple[str, ...]) -> str:
    return "^(" + "|".join(re.escape(selector) for selector in selectors) + ")$"


def verify_command(args: argparse.Namespace) -> None:
    events = load_events(args.jsonl)
    if args.kind == "upgrade":
        expected = ("TestSSOUpgradeCompatibility",) + tuple(
            f"TestSSOUpgradeCompatibility/{name}" for name in UPGRADE_CELLS
        )
        verify_exact_selectors(events, expected, "upgrade matrix")
        verify_upgrade_report(args.report, args.order, args.prior, args.candidate)
    elif args.kind == "recovery":
        verify_exact_selectors(events, ("TestOfflineRecoveryPostgresFence",) + RECOVERY_SELECTORS, "PostgreSQL recovery fence")
    elif args.kind == "dsn-only":
        verify_dsn_only(events)
    elif args.kind == "auth":
        verify_exact_selectors(events, AUTH_SELECTORS, "database-backed auth lifecycle")
    elif args.kind == "backendapp":
        verify_exact_selectors(events, BACKENDAPP_SELECTORS, "backendapp SSO integration")
    elif args.kind == "usage-history":
        verify_exact_selectors(events, USAGE_HISTORY_SELECTORS, "disabled usage-history startup")
    print(f"{args.kind}: required selectors passed without skips")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    subparsers = parser.add_subparsers(dest="command", required=True)
    selector = subparsers.add_parser("selector", help="print the exact -run expression for a suite")
    selector.add_argument("suite", choices=("auth", "backendapp", "usage-history", "recovery"))
    verify = subparsers.add_parser("verify", help="validate Go JSONL and optional matrix report")
    verify.add_argument("kind", choices=("upgrade", "recovery", "dsn-only", "auth", "backendapp", "usage-history"))
    verify.add_argument("--jsonl", type=Path, required=True)
    verify.add_argument("--report", type=Path)
    verify.add_argument("--order", choices=("01", "02"))
    verify.add_argument("--prior")
    verify.add_argument("--candidate")
    args = parser.parse_args(argv)
    try:
        if args.command == "selector":
            selectors = {
                "auth": AUTH_SELECTORS,
                # Go splits -run patterns on slashes. Select the roots here and
                # verify the required nested engine/scenario events afterward.
                "backendapp": tuple(dict.fromkeys(name.split("/", 1)[0] for name in BACKENDAPP_SELECTORS)),
                "usage-history": USAGE_HISTORY_SELECTORS,
                "recovery": ("TestOfflineRecoveryPostgresFence",),
            }[args.suite]
            print(selector_regex(selectors))
            return 0
        if args.kind == "upgrade" and any(value is None for value in (args.report, args.order, args.prior, args.candidate)):
            parser.error("upgrade verification requires --report, --order, --prior and --candidate")
        verify_command(args)
        return 0
    except (OSError, ValueError, json.JSONDecodeError) as error:
        print(f"SSO verification failed: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
