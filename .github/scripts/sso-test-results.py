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
UPGRADE_CONTROL_REVISIONS = {
    "01": CONTROL_REVISION,
    "02": CONTROL_REVISION,
    "03": "2414ef406edbf9efdad0f32394a96f1385e61e52",
    "04": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6",
    "05": "5292bb9219da4b7b86107cfe478bbc5736319ca3",
}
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
    "03": frozenset(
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
UPGRADE_ORDER04_CHECKPOINTS = frozenset(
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
        "auth-interrupt-before-commit",
        "auth-interrupt-retry-1",
        "auth-interrupt-retry-2",
        "auth-interrupt-after-commit-before-version-ack",
        "auth-post-commit-retry-1",
        "auth-post-commit-retry-2",
        "orgunit-interrupt-before-commit",
        "orgunit-interrupt-retry-1",
        "orgunit-interrupt-retry-2",
        "orgunit-interrupt-after-commit-before-version-ack",
        "orgunit-post-commit-retry-1",
        "orgunit-post-commit-retry-2",
    }
)
UPGRADE_CHECKPOINTS["04"] = UPGRADE_ORDER04_CHECKPOINTS
UPGRADE_ORDER04_MATCH_BASELINE = {
    checkpoint: checkpoint
    not in {"auth-interrupt-before-commit", "orgunit-interrupt-before-commit"}
    for checkpoint in UPGRADE_ORDER04_CHECKPOINTS
}
UPGRADE_ORDER04_SCHEMA_MARKERS = {
    "baseline": "prior",
    "base-control": "control",
    "base-control-restart-1": "control",
    "base-control-restart-2": "control",
    "upgrade": "candidate",
    "restart-1": "candidate",
    "restart-2": "candidate",
    "unsupported-opt-in": "candidate",
    "matched-prior-restore": "prior",
    "auth-interrupt-before-commit": "prior",
    "auth-interrupt-retry-1": "prior",
    "auth-interrupt-retry-2": "prior",
    "auth-interrupt-after-commit-before-version-ack": "prior",
    "auth-post-commit-retry-1": "candidate",
    "auth-post-commit-retry-2": "candidate",
    "orgunit-interrupt-before-commit": "prior",
    "orgunit-interrupt-retry-1": "prior",
    "orgunit-interrupt-retry-2": "prior",
    "orgunit-interrupt-after-commit-before-version-ack": "prior",
    "orgunit-post-commit-retry-1": "candidate",
    "orgunit-post-commit-retry-2": "candidate",
}
UPGRADE_ORDER04_BUILD_REVISIONS = {
    "baseline": "prior",
    "base-control": "control",
    "base-control-restart-1": "control",
    "base-control-restart-2": "control",
    "matched-prior-restore": "prior",
}
UPGRADE_ORDER04_BUILDS = {
    "baseline": "prior",
    "base-control": "base-control",
    "base-control-restart-1": "base-control",
    "base-control-restart-2": "base-control",
    "matched-prior-restore": "prior",
}
UPGRADE_ORDER04_PROBE_CHECKPOINTS = frozenset(
    {
        "baseline",
        "upgrade",
        "restart-1",
        "restart-2",
        "unsupported-opt-in",
        "matched-prior-restore",
        "auth-post-commit-retry-1",
        "auth-post-commit-retry-2",
        "orgunit-post-commit-retry-1",
        "orgunit-post-commit-retry-2",
    }
)
UPGRADE_ORDER05_CHECKPOINTS = frozenset(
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
        "auth-interrupt-before-commit",
        "auth-interrupt-retry-1",
        "auth-interrupt-retry-2",
        "auth-interrupt-after-commit-before-version-ack",
        "auth-post-commit-retry-1",
        "auth-post-commit-retry-2",
    }
)
UPGRADE_CHECKPOINTS["05"] = UPGRADE_ORDER05_CHECKPOINTS
UPGRADE_ORDER05_MATCH_BASELINE = {
    checkpoint: checkpoint != "auth-interrupt-before-commit"
    for checkpoint in UPGRADE_ORDER05_CHECKPOINTS
}
UPGRADE_ORDER05_SCHEMA_MARKERS = {
    "baseline": "prior",
    "base-control": "control",
    "base-control-restart-1": "control",
    "base-control-restart-2": "control",
    "upgrade": "candidate",
    "restart-1": "candidate",
    "restart-2": "candidate",
    "unsupported-opt-in": "candidate",
    "matched-prior-restore": "prior",
    "auth-interrupt-before-commit": "prior",
    "auth-interrupt-retry-1": "prior",
    "auth-interrupt-retry-2": "prior",
    "auth-interrupt-after-commit-before-version-ack": "prior",
    "auth-post-commit-retry-1": "candidate",
    "auth-post-commit-retry-2": "candidate",
}
UPGRADE_ORDER05_BUILD_REVISIONS = {
    "baseline": "prior",
    "base-control": "control",
    "base-control-restart-1": "control",
    "base-control-restart-2": "control",
    "matched-prior-restore": "prior",
}
UPGRADE_ORDER05_BUILDS = {
    "baseline": "prior",
    "base-control": "base-control",
    "base-control-restart-1": "base-control",
    "base-control-restart-2": "base-control",
    "matched-prior-restore": "prior",
}
UPGRADE_ORDER05_PROBE_CHECKPOINTS = frozenset(
    {
        "baseline",
        "upgrade",
        "restart-1",
        "restart-2",
        "unsupported-opt-in",
        "matched-prior-restore",
        "auth-post-commit-retry-1",
        "auth-post-commit-retry-2",
    }
)
REFRESH_SCENARIOS = {
    "replace": (
        "exact-replacement",
        "complete-empty-admitted",
        "newest-across-browsers",
        "connect-only",
        "invalid-target",
    ),
    "rollback": (
        "denied-or-incomplete",
        "after-grant-delete",
        "session-write",
        "success-audit",
        "lost-acknowledgement",
    ),
    "revoke": (
        "admitted-loss",
        "selected-link",
        "disable-reenable",
        "older-unresolved-subject",
        "disconnect-retire",
    ),
    "deadline": (
        "verified-time-boundary",
        "no-renewal-on-failure",
        "idle-and-queued-socket",
    ),
    "invalidation": (
        "binding-revision",
        "user-and-link-generation",
        "protected-write-orders",
        "missed-notification",
        "fresh-login",
    ),
    "tenant-delete-fence-04": (
        "reference-first",
        "deletion-first",
        "scoped-cleanup",
        "interrupted-cleanup",
        "last-tenant",
    ),
    "binding-config-04": (
        "live-mismatch",
        "same-slot",
        "settings-and-vault-writers",
        "finish-orders",
        "write-failure",
        "restart-and-reapproval",
    ),
}
REFRESH_PACKAGE = "github.com/kandev/kandev/internal/backendapp"
MANAGED_SLOT_PACKAGE = "github.com/kandev/kandev/internal/backendapp"
MANAGED_SLOT_LEAVES = (
    "matching-slot", "single", "bulk", "members", "descendant",
    "missing-ref", "missing-value", "wrong-existing-slot", "prefixed-ref", "revision-error",
    "rotation", "manual-preserved", "reapproval-only", "fresh-sign-in", "slot-revision-only",
    "guarded-reader", "bounded-reads", "inactive", "legacy",
)
REFRESH_ALLOWED_EXTRA_ROOTS = frozenset(
    {
        "TestSSOUpgradeComparatorRejectsUnapprovedDifferences",
        "TestSSOUpgradeManifestPinsHistoricalRevision",
    }
)


def refresh_required_tests() -> frozenset[str]:
    tests = {"TestSSORefresh"}
    for engine in ("sqlite", "postgres"):
        engine_root = f"TestSSORefresh/{engine}"
        tests.add(engine_root)
        for scenario, cases in REFRESH_SCENARIOS.items():
            scenario_root = f"{engine_root}/{scenario}"
            tests.add(scenario_root)
            for case in cases:
                tests.add(f"{scenario_root}/{case}")
    return frozenset(tests)


UPGRADE_ORDER03_MATCH_BASELINE = {
    checkpoint: checkpoint != "interrupt-before-commit"
    for checkpoint in UPGRADE_CHECKPOINTS["03"]
}
UPGRADE_ORDER03_SCHEMA_MARKERS = {
    "baseline": "prior",
    "base-control": "control",
    "base-control-restart-1": "control",
    "base-control-restart-2": "control",
    "upgrade": "candidate",
    "restart-1": "candidate",
    "restart-2": "candidate",
    "unsupported-opt-in": "candidate",
    "matched-prior-restore": "prior",
    "interrupt-before-commit": "prior",
    "interrupt-retry-1": "prior",
    "interrupt-retry-2": "prior",
    "interrupt-after-commit-before-version-ack": "prior",
    "post-commit-retry-1": "candidate",
    "post-commit-retry-2": "candidate",
}
UPGRADE_ORDER03_BUILD_REVISIONS = {
    "baseline": "prior",
    "base-control": "control",
    "base-control-restart-1": "control",
    "base-control-restart-2": "control",
    "matched-prior-restore": "prior",
}
UPGRADE_ORDER03_BUILDS = {
    "baseline": "prior",
    "base-control": "base-control",
    "base-control-restart-1": "base-control",
    "base-control-restart-2": "base-control",
    "matched-prior-restore": "prior",
}
UPGRADE_ORDER03_PROBE_CHECKPOINTS = frozenset(
    {
        "baseline",
        "upgrade",
        "restart-1",
        "restart-2",
        "unsupported-opt-in",
        "matched-prior-restore",
        "post-commit-retry-1",
        "post-commit-retry-2",
    }
)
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

PREREQUISITE_CLAIMS_CASES = (
    "approved_fixture_yields_validated_facts",
    "compatibility_variants",
    "current_approval",
    "failed_start_and_finish_leave_no_fallback",
    "in-flight_replacement_fails_closed",
    "start_rejects_stale_redirect_after_RPC",
)
PREREQUISITE_APPROVAL_CASES = (
    "finish/revision_changed_during_RPC",
    "finish/stale_revision",
    "finish/unwired",
    "finish/withdrawn",
    "start/revision_changed_during_RPC",
    "start/stale_revision",
    "start/unwired",
    "start/withdrawn",
)
PREREQUISITE_COMPATIBILITY_CASES = (
    "absent_declaration_retains_v1_discovery_and_rejects_v2",
    "declaration_without_methods_fails_both_phases",
    "unimplemented_at_either_phase_terminates_v2",
    "v2_fixture_never_emits_legacy_login_directive",
    "v2_records_skip_legacy_discovery",
)
PREREQUISITE_INFLIGHT_CASES = (
    "loaded_bytes_replaced_under_same_ID",
    "missing_groups_after_pause_fail_closed",
    "remote_process_replaced",
    "runtime_generation_replaced_with_unchanged_bytes",
)
PREREQUISITE_INCOMPLETE_CASES = (
    "binding_and_pre-dispatch_rejections",
    "finish_response_matrix",
    "start_response_matrix",
    "valid_boundaries",
)
PREREQUISITE_VALID_BOUNDARIES_CASES = (
    "128_KiB_encoded_response",
    "256_byte_UTF-8_group_ID",
    "256_unique_IDs",
    "complete_empty",
    "exact_duplicate_deduplication_preserves_case_and_whitespace",
)
PREREQUISITE_FINISH_MATRIX_CASES = (
    "257_byte_UTF-8_group_ID",
    "257_raw_entries_before_deduplication",
    "257_unique_raw_groups",
    "attempt_empty",
    "attempt_mismatched",
    "canceled_host_context",
    "email_display_name",
    "email_empty",
    "email_malformed",
    "email_missing_domain",
    "email_missing_local",
    "email_unverified",
    "email_whitespace",
    "error_cancelled",
    "error_deadline",
    "error_invalid_token",
    "error_unavailable",
    "error_unknown",
    "group_NUL_id",
    "group_empty_id",
    "group_invalid_UTF-8_id",
    "group_whitespace_id",
    "groups_absent",
    "groups_overage",
    "groups_pagination",
    "groups_partial",
    "groups_unknown_status",
    "groups_unspecified",
    "issuer_empty",
    "issuer_mismatched",
    "missing_result",
    "nil_response",
    "response_one_byte_over_128_KiB",
    "subject_empty",
    "subject_whitespace",
    "transport_Canceled",
    "transport_DeadlineExceeded",
    "transport_Internal",
    "transport_PermissionDenied",
    "transport_Unavailable",
    "version_wrong",
)
PREREQUISITE_START_MATRIX_CASES = (
    "attempt_empty",
    "attempt_mismatched",
    "changed_fixed_query",
    "duplicate_PKCE_challenge",
    "duplicate_client",
    "duplicate_nonce",
    "duplicate_redirect",
    "duplicate_response_mode",
    "duplicate_response_type",
    "duplicate_state",
    "empty_fragment_marker",
    "error_expired",
    "error_invalid_token",
    "error_unavailable",
    "error_unknown",
    "extra_fixed_query_value",
    "extra_unknown_parameter",
    "form_post_response_mode",
    "fragment",
    "http_endpoint",
    "missing_PKCE_challenge",
    "missing_result",
    "missing_state",
    "padded_PKCE_challenge",
    "plain_PKCE_method",
    "response_mode_query_accepted",
    "response_type_token",
    "short_PKCE_challenge",
    "wrong_client",
    "wrong_endpoint_host",
    "wrong_endpoint_path",
    "wrong_endpoint_port",
    "wrong_nonce",
    "wrong_redirect",
    "wrong_state",
)
PREREQUISITE_BINDING_CASES = (
    "auth_capability_absent",
    "disabled",
    "disk_bytes_changed",
    "duplicate_fixed_query",
    "empty_attempt",
    "empty_binding",
    "empty_client_id",
    "empty_finish_code",
    "empty_group_claim",
    "empty_nonce",
    "empty_plugin_id",
    "empty_state",
    "endpoint_fragment",
    "error_status",
    "group_claim_whitespace",
    "http_endpoint",
    "http_issuer",
    "http_redirect",
    "identity_unavailable",
    "issuer_fragment",
    "issuer_query",
    "issuer_userinfo",
    "legacy_contract",
    "loaded_digest_changed",
    "loaded_generation_changed",
    "loaded_plugin_id_changed",
    "malformed_package_digest",
    "missing_package_digest",
    "missing_plugin",
    "redirect_fragment",
    "remote_runtime",
    "runtime_missing",
    "unsupported_contract",
    "zero_revision",
    "zero_runtime_generation",
)


def _prefixed(prefix: str, names: tuple[str, ...]) -> frozenset[str]:
    return frozenset(f"{prefix}/{name}" for name in names)


PREREQUISITE_FOCUSED_TESTS = {
    "github.com/kandev/kandev/internal/auth": frozenset(
        {"TestServiceLoadsDurableSSOMode"}
    ),
    "github.com/kandev/kandev/internal/auth/httpapi": frozenset(
        {
            "TestSSOBrowserRoutesPreserveAttemptAndCookieOwnership",
            "TestSSOBrowserCallbackDeliveryUsesNewestGeneration",
        }
    ),
    "github.com/kandev/kandev/internal/auth/httpmw": frozenset(
        {
            "TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding",
        }
    )
    | _prefixed(
        "TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding",
        ("untrusted_host", "ambiguous_proto", "ambiguous_host"),
    ),
    "github.com/kandev/kandev/internal/backendapp": frozenset(
        {
            "TestSSOProvidersForBootUsesSeededHostBinding",
            "TestProductionSSOModeAcceptsLegacyAndRefusesActive",
            "TestSSOProvidersForBootGuards",
            "TestUsageHistoryDisabledStartupReopensCompletedCursors",
        }
    )
    | _prefixed(
        "TestSSOProvidersForBootGuards",
        (
            "no_auth_service",
            "auth_disabled_short-circuits_before_the_plugin_lookup",
            "auth_enabled_but_no_services",
            "auth_enabled_but_no_plugin_service",
            "auth_enabled,_plugin_service_present,_no_auth-capable_plugin",
        ),
    ),
    "github.com/kandev/kandev/internal/plugins": frozenset(
        {
            "TestSSOProvidersPreservesLegacyPublicDefault",
            "TestSSOV2Contract",
            "TestSSOV2Contract/claims",
            "TestSSOV2Contract/incomplete",
        }
    )
    | _prefixed("TestSSOV2Contract/claims", PREREQUISITE_CLAIMS_CASES)
    | _prefixed(
        "TestSSOV2Contract/claims/current_approval",
        PREREQUISITE_APPROVAL_CASES,
    )
    | _prefixed(
        "TestSSOV2Contract/claims/compatibility_variants",
        PREREQUISITE_COMPATIBILITY_CASES,
    )
    | _prefixed(
        "TestSSOV2Contract/claims/in-flight_replacement_fails_closed",
        PREREQUISITE_INFLIGHT_CASES,
    )
    | _prefixed("TestSSOV2Contract/incomplete", PREREQUISITE_INCOMPLETE_CASES)
    | _prefixed(
        "TestSSOV2Contract/incomplete/valid_boundaries",
        PREREQUISITE_VALID_BOUNDARIES_CASES,
    )
    | _prefixed(
        "TestSSOV2Contract/incomplete/finish_response_matrix",
        PREREQUISITE_FINISH_MATRIX_CASES,
    )
    | _prefixed(
        "TestSSOV2Contract/incomplete/start_response_matrix",
        PREREQUISITE_START_MATRIX_CASES,
    )
    | _prefixed(
        "TestSSOV2Contract/incomplete/binding_and_pre-dispatch_rejections",
        PREREQUISITE_BINDING_CASES,
    ),
}


UNIT_GRANT_TESTS = {
    "github.com/kandev/kandev/internal/orgunit": frozenset(
        {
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
        }
    ),
    "github.com/kandev/kandev/internal/backendapp": frozenset(
        {
            "TestSSOUnitGrantWorkspaceAccess",
            "TestSSOUnitGrantWorkspaceAccess/sqlite",
            "TestSSOUnitGrantWorkspaceAccess/sqlite/workspace-entry-points",
            "TestSSOUnitGrantWorkspaceAccess/sqlite/tenant-delete",
            "TestSSOUnitGrantWorkspaceAccess/postgres",
            "TestSSOUnitGrantWorkspaceAccess/postgres/workspace-entry-points",
            "TestSSOUnitGrantWorkspaceAccess/postgres/tenant-delete",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/background_command_backfill",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/background_command_default",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/background_source_provenance_backfill",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/changed_historical_data",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/access-result",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/control-difference",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/credential-result",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/existing-manual-role",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/grant-column-type",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/grant-emptiness",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/grant-foreign-key",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/marker-value",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/missing-grant-index",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/missing-grant-table",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/mode",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/unexpected-grant-index",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/unexpected-schema",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/valid",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03/wrong-outer-version",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/auth-marker-value",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/control-difference",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/existing-row-changed",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/foreign-key",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/missing-audit-index",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/missing-index",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/missing-table",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/orgunit-marker-value",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/populated-new-table",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/unexpected-column",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/unexpected-index",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/unexpected-table",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/valid",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/wrong-backfill",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/wrong-default",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04/wrong-outer-version",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/startup_row_changes_require_matching_boot_counts",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/unexpected_added_index_definition",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/unexpected_column",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/unexpected_schema",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/unexpected_table_contents",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/wrong_default",
            "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/wrong_existing-row_value",
            "TestSSOUpgradeManifestPinsHistoricalRevision",
            "TestSSOUpgradeManifestPinsHistoricalRevision/01",
            "TestSSOUpgradeManifestPinsHistoricalRevision/02",
            "TestSSOUpgradeManifestPinsHistoricalRevision/03",
            "TestSSOUpgradeManifestPinsHistoricalRevision/04",
        }
    ),
}


GO_TEST_PACKAGE_ACTIONS = frozenset({"start", "output", "pass", "fail", "skip"})
GO_TEST_CASE_ACTIONS = frozenset(
    {"run", "pause", "cont", "pass", "bench", "fail", "output", "skip"}
)
GO_BUILD_ACTIONS = frozenset({"build-output", "build-fail"})


def validate_package_event(
    event: dict[str, Any], index: int, suite: str
) -> tuple[str, str | None, str | None]:
    prefix = f"{suite}: event {index + 1}"
    action = event.get("Action")
    if not isinstance(action, str) or not action:
        raise ValueError(f"{prefix} has missing or invalid Action")
    if action in GO_BUILD_ACTIONS:
        if "Package" in event or "Test" in event:
            raise ValueError(
                f"{prefix} build event has invalid Package or Test fields"
            )
        import_path = event.get("ImportPath")
        if not isinstance(import_path, str) or not import_path:
            raise ValueError(f"{prefix} build event has invalid ImportPath")
        if action == "build-output" and not isinstance(event.get("Output"), str):
            raise ValueError(f"{prefix} build-output event has invalid Output")
        return action, None, None
    if action not in GO_TEST_PACKAGE_ACTIONS and action not in GO_TEST_CASE_ACTIONS:
        raise ValueError(f"{prefix} has unknown Action {action!r}")
    package = event.get("Package")
    if not isinstance(package, str) or not package:
        raise ValueError(f"{prefix} has missing or invalid Package")
    has_test = "Test" in event
    test = event.get("Test")
    if has_test:
        if not isinstance(test, str) or not test:
            raise ValueError(f"{prefix} has invalid Test")
        if action not in GO_TEST_CASE_ACTIONS:
            raise ValueError(f"{prefix} has invalid test Action {action!r}")
    elif action not in GO_TEST_PACKAGE_ACTIONS:
        raise ValueError(f"{prefix} has invalid package Action {action!r}")
    if action == "output" and not isinstance(event.get("Output"), str):
        raise ValueError(f"{prefix} output event has invalid Output")
    if "Elapsed" in event and (
        isinstance(event["Elapsed"], bool)
        or not isinstance(event["Elapsed"], (int, float))
    ):
        raise ValueError(f"{prefix} has invalid Elapsed")
    if "Time" in event and not isinstance(event["Time"], str):
        raise ValueError(f"{prefix} has invalid Time")
    return action, package, test if has_test else None


def validate_prerequisite_event(
    event: dict[str, Any], index: int
) -> tuple[str, str | None, str | None]:
    return validate_package_event(event, index, "prerequisite-focused")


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


def verify_package_results(
    events: list[dict[str, Any]], expected: dict[str, frozenset[str]], suite: str
) -> None:
    package_actions: dict[str, list[str]] = {package: [] for package in expected}
    test_actions: dict[str, dict[str, list[str]]] = {
        package: {test: [] for test in tests}
        for package, tests in expected.items()
    }
    unexpected_packages: set[str] = set()
    unexpected_tests: set[str] = set()
    skipped: list[str] = []
    failed: list[str] = []
    for index, event in enumerate(events):
        action, package, test = validate_package_event(event, index, suite)
        if package is None:
            if action == "build-fail":
                failed.append(f"{event['ImportPath']}:<build>")
            continue
        if package not in expected:
            unexpected_packages.add(package)
            continue
        if test is None:
            if action == "skip":
                skipped.append(f"{package}:<package>")
            elif action == "fail":
                failed.append(f"{package}:<package>")
            if action in ("pass", "fail", "skip"):
                package_actions[package].append(action)
            continue
        key = f"{package}:{test}"
        if test not in test_actions[package]:
            unexpected_tests.add(key)
            if action == "skip":
                skipped.append(key)
            elif action == "fail":
                failed.append(key)
            continue
        if action in ("run", "pass", "fail", "skip"):
            test_actions[package][test].append(action)
        if action == "skip":
            skipped.append(key)
        elif action == "fail":
            failed.append(key)

    failures: list[str] = []
    if unexpected_packages:
        failures.append(f"unexpected packages: {sorted(unexpected_packages)}")
    if unexpected_tests:
        failures.append(f"unexpected test names: {sorted(unexpected_tests)}")
    if skipped:
        failures.append(f"unexpected skips: {skipped}")
    if failed:
        failures.append(f"failed results: {failed}")
    missing: list[str] = []
    for package in sorted(expected):
        package_result = package_actions[package]
        if package_result != ["pass"]:
            failures.append(
                f"{package}: package result {package_result}, "
                "want exactly ['pass']"
            )
        for test in sorted(expected[package]):
            actions = test_actions[package][test]
            if not actions:
                missing.append(f"{package}:{test}")
            elif actions != ["run", "pass"]:
                terminals = sum(
                    action in ("pass", "fail", "skip") for action in actions
                )
                if actions.count("run") > 1 or terminals > 1:
                    failures.append(
                        f"{package}:{test}: duplicate actions {actions}"
                    )
                else:
                    failures.append(
                        f"{package}:{test}: incomplete or invalid sequence "
                        f"{actions}, want exactly ['run', 'pass']"
                    )
    if missing:
        failures.insert(0, f"missing required tests: {missing}")
    if failures:
        raise ValueError(f"{suite}: " + "; ".join(failures))


def verify_prerequisite_focused(events: list[dict[str, Any]]) -> None:
    verify_package_results(events, PREREQUISITE_FOCUSED_TESTS, "prerequisite-focused")


def managed_slot_required_tests() -> frozenset[str]:
    tests = {"TestSSOManagedSlot06"}
    for engine in ("sqlite", "postgres"):
        root = f"TestSSOManagedSlot06/{engine}"
        tests.add(root)
        tests.update(f"{root}/{leaf}" for leaf in MANAGED_SLOT_LEAVES)
    return frozenset(tests)


def verify_managed_slot_06(
    events: list[dict[str, Any]], candidate: str, checkout: str, recorded_head: str
) -> None:
    if not all(re.fullmatch(r"[0-9a-f]{40}", value or "") for value in (candidate, checkout, recorded_head)):
        raise ValueError("managed-slot-06: candidate identity must use full lowercase commit hashes")
    if candidate != checkout or candidate != recorded_head:
        raise ValueError(
            "managed-slot-06: stale candidate identity: "
            f"expected={candidate} checkout={checkout} recorded_head={recorded_head}"
        )

    expected = managed_slot_required_tests()
    verify_package_results(events, {MANAGED_SLOT_PACKAGE: expected}, "managed-slot-06")

    run_order = [
        "TestSSOManagedSlot06",
        *(
            name
            for engine in ("sqlite", "postgres")
            for name in (
                f"TestSSOManagedSlot06/{engine}",
                *(f"TestSSOManagedSlot06/{engine}/{leaf}" for leaf in MANAGED_SLOT_LEAVES),
            )
        ),
    ]
    observed_runs = [
        event["Test"] for event in events
        if event.get("Package") == MANAGED_SLOT_PACKAGE and event.get("Action") == "run"
    ]
    if observed_runs != run_order:
        raise ValueError("managed-slot-06: run events are missing, duplicated or out of order")

    terminal_order: list[str] = []
    for engine in ("sqlite", "postgres"):
        terminal_order.extend(
            f"TestSSOManagedSlot06/{engine}/{leaf}" for leaf in MANAGED_SLOT_LEAVES
        )
        terminal_order.append(f"TestSSOManagedSlot06/{engine}")
    terminal_order.append("TestSSOManagedSlot06")
    observed_terminals = [
        event["Test"] for event in events
        if event.get("Package") == MANAGED_SLOT_PACKAGE
        and event.get("Action") in ("pass", "fail", "skip")
        and isinstance(event.get("Test"), str)
    ]
    if observed_terminals != terminal_order:
        raise ValueError("managed-slot-06: terminal events are missing, duplicated or out of order")


def verify_unit_grants(events: list[dict[str, Any]]) -> None:
    verify_package_results(events, UNIT_GRANT_TESTS, "unit-grants")


def verify_refresh(events: list[dict[str, Any]]) -> None:
    required = refresh_required_tests()
    package_actions: list[str] = []
    test_actions: dict[str, list[str]] = {}
    unexpected_tests: list[str] = []
    unexpected_packages: set[str] = set()
    failures: list[str] = []
    for index, event in enumerate(events):
        action, package, test = validate_package_event(event, index, "refresh")
        if package is None:
            if action == "build-fail":
                failures.append(f"{event['ImportPath']}:<build>")
            continue
        if package != REFRESH_PACKAGE:
            unexpected_packages.add(package)
            continue
        if test is None:
            if action in ("pass", "fail", "skip"):
                package_actions.append(action)
            continue
        root = test.split("/", 1)[0]
        if test not in required and root not in REFRESH_ALLOWED_EXTRA_ROOTS:
            unexpected_tests.append(test)
            continue
        actions = test_actions.setdefault(test, [])
        if action in ("run", "pass", "fail", "skip"):
            actions.append(action)
    if unexpected_packages:
        failures.append(f"unexpected packages: {sorted(unexpected_packages)}")
    if unexpected_tests:
        failures.append(f"unexpected test names: {sorted(unexpected_tests)}")
    if package_actions != ["pass"]:
        failures.append(f"package result {package_actions}, want exactly ['pass']")
    missing = []
    for test in sorted(required):
        actions = test_actions.get(test, [])
        if not actions:
            missing.append(test)
        elif actions == ["skip"] or "skip" in actions:
            failures.append(f"{test}: skipped actions {actions}")
        elif actions == ["fail"] or "fail" in actions:
            failures.append(f"{test}: failed actions {actions}")
        elif actions != ["run", "pass"]:
            if actions.count("run") > 1 or actions.count("pass") > 1:
                failures.append(f"{test}: duplicate actions {actions}")
            else:
                failures.append(f"{test}: incomplete or invalid sequence {actions}")
    for test in sorted(set(test_actions) - required):
        actions = test_actions[test]
        if actions != ["run", "pass"]:
            if "skip" in actions:
                failures.append(f"{test}: skipped actions {actions}")
            elif "fail" in actions:
                failures.append(f"{test}: failed actions {actions}")
            elif actions.count("run") > 1 or actions.count("pass") > 1:
                failures.append(f"{test}: duplicate actions {actions}")
            else:
                failures.append(f"{test}: incomplete or invalid sequence {actions}")
    if missing:
        failures.insert(0, f"missing required tests: {missing}")
    if failures:
        raise ValueError("refresh: " + "; ".join(failures))


def verify_upgrade_report(path: Path, order: str, prior: str, candidate: str) -> None:
    report = json.loads(path.read_text(encoding="utf-8"))
    expected_fixture = f"upgrade-{order}-prior-1"
    if report.get("fixture_revision") != expected_fixture:
        raise ValueError(f"upgrade report fixture = {report.get('fixture_revision')!r}, want {expected_fixture!r}")
    if report.get("prior_revision") != prior:
        raise ValueError(f"upgrade report prior = {report.get('prior_revision')!r}, want {prior!r}")
    expected_control = UPGRADE_CONTROL_REVISIONS[order]
    if report.get("control_revision") != expected_control:
        raise ValueError(f"upgrade report control = {report.get('control_revision')!r}, want {expected_control!r}")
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
    if order == "03":
        verify_order03_upgrade_report(cells, prior, candidate)
    if order == "04":
        verify_order04_upgrade_report(cells, prior, candidate)
    if order == "05":
        verify_order05_upgrade_report(cells, prior, candidate)


def verify_order03_upgrade_report(cells: dict[str, Any], prior: str, candidate: str) -> None:
    control = UPGRADE_CONTROL_REVISIONS["03"]
    revisions = {"prior": prior, "control": control, "candidate": candidate}
    for name in UPGRADE_CELLS:
        cell = cells[name]
        engine = name.split("/", 1)[0]
        prefix = f"upgrade report cell {name}"
        if not isinstance(cell, dict) or cell.get("engine") != engine:
            raise ValueError(f"{prefix} engine = {cell.get('engine')!r}, want {engine!r}")
        probes = cell.get("baseline_probes")
        if not isinstance(probes, dict):
            raise ValueError(f"{prefix} has no baseline probe object")
        engine_version = probes.get("engine_version")
        if not isinstance(engine_version, str) or not engine_version.startswith(engine + ":"):
            raise ValueError(f"{prefix} engine version = {engine_version!r}")
        if probes.get("readiness") is not True:
            raise ValueError(f"{prefix} readiness probe did not pass")
        mode = "disabled" if "auth-off" in name else "enabled"
        if probes.get("state_mode") != mode or probes.get("auth_mode") != mode:
            raise ValueError(f"{prefix} auth/state mode = {probes.get('auth_mode')!r}/{probes.get('state_mode')!r}, want {mode!r}")
        for key in ("settings", "logins", "credentials", "identity_links"):
            if not isinstance(probes.get(key), dict) or not probes[key]:
                raise ValueError(f"{prefix} baseline probe {key} is empty or malformed")
        for key in ("roles", "manual_grants", "workspace_access"):
            if not isinstance(probes.get(key), list) or not probes[key]:
                raise ValueError(f"{prefix} baseline probe {key} is empty or malformed")
        providers = probes.get("sso_providers")
        if providers is not None and not isinstance(providers, list):
            raise ValueError(f"{prefix} baseline probe sso_providers is malformed")
        if "legacy-plugin" in name and not providers:
            raise ValueError(f"{prefix} baseline probe sso_providers is missing the legacy fixture provider")
        checkpoints = cell.get("checkpoints")
        baseline_digest = checkpoints["baseline"].get("probe_digest")
        if not isinstance(baseline_digest, str) or not baseline_digest:
            raise ValueError(f"{prefix} baseline has no probe digest")
        for checkpoint in sorted(UPGRADE_CHECKPOINTS["03"]):
            check = checkpoints[checkpoint]
            checkpoint_prefix = f"{prefix} checkpoint {checkpoint}"
            if not isinstance(check, dict):
                raise ValueError(f"{checkpoint_prefix} is malformed")
            expected_match = UPGRADE_ORDER03_MATCH_BASELINE[checkpoint]
            if check.get("match_baseline") is not expected_match:
                raise ValueError(f"{checkpoint_prefix} match_baseline = {check.get('match_baseline')!r}, want {expected_match!r}")
            expected_revision = revisions[UPGRADE_ORDER03_BUILD_REVISIONS.get(checkpoint, "candidate")]
            if check.get("revision") != expected_revision:
                raise ValueError(f"{checkpoint_prefix} revision = {check.get('revision')!r}, want {expected_revision!r}")
            expected_marker = revisions[UPGRADE_ORDER03_SCHEMA_MARKERS[checkpoint]]
            if check.get("schema_version") != expected_marker:
                raise ValueError(f"{checkpoint_prefix} schema_version = {check.get('schema_version')!r}, want {expected_marker!r}")
            details = check.get("details")
            if not isinstance(details, dict):
                raise ValueError(f"{checkpoint_prefix} has no details object")
            expected_build = UPGRADE_ORDER03_BUILDS.get(checkpoint, "candidate")
            if details.get("build") != expected_build or details.get("engine") != engine:
                raise ValueError(f"{checkpoint_prefix} build/engine = {details.get('build')!r}/{details.get('engine')!r}")
            expected_probe = baseline_digest if checkpoint in UPGRADE_ORDER03_PROBE_CHECKPOINTS else ""
            if check.get("probe_digest") != expected_probe:
                raise ValueError(f"{checkpoint_prefix} probe_digest = {check.get('probe_digest')!r}, want {expected_probe!r}")
            for field in ("table_digest", "file_digest"):
                if not isinstance(check.get(field), str) or not check[field]:
                    raise ValueError(f"{checkpoint_prefix} has no {field}")
            table_count = check.get("table_count")
            if isinstance(table_count, bool) or not isinstance(table_count, int) or table_count <= 0:
                raise ValueError(f"{checkpoint_prefix} table_count = {table_count!r}")
            schema_checkpoints = {
                "upgrade", "restart-1", "restart-2", "unsupported-opt-in",
                "interrupt-retry-1", "interrupt-retry-2",
                "interrupt-after-commit-before-version-ack",
                "post-commit-retry-1", "post-commit-retry-2",
            }
            if checkpoint in schema_checkpoints and details.get("sso_unit_grant_schema_version") != "2":
                raise ValueError(f"{checkpoint_prefix} did not record grant schema version 2")
            if checkpoint in {"upgrade", "restart-1", "restart-2"} and details.get("sso_mode") != "legacy":
                raise ValueError(f"{checkpoint_prefix} did not preserve legacy mode")
            if checkpoint == "unsupported-opt-in" and details.get("legacy_login_unchanged") != "true":
                raise ValueError(f"{checkpoint_prefix} did not preserve legacy login")
            if checkpoint == "interrupt-before-commit" and details.get("failure") != "SSO unit grant schema version constraint":
                raise ValueError(f"{checkpoint_prefix} did not record the grant schema constraint failure")
            if checkpoint in {"interrupt-retry-1", "interrupt-after-commit-before-version-ack"} and details.get("outer_version") != prior:
                raise ValueError(f"{checkpoint_prefix} outer_version = {details.get('outer_version')!r}, want {prior!r}")
            if checkpoint == "interrupt-retry-2" and details.get("duplicate_rows") != "0":
                raise ValueError(f"{checkpoint_prefix} duplicate_rows = {details.get('duplicate_rows')!r}, want '0'")
            if checkpoint in {"post-commit-retry-1", "post-commit-retry-2"}:
                if details.get("outer_version") != candidate or details.get("duplicate_rows") != "0":
                    raise ValueError(f"{checkpoint_prefix} post-commit replay details are incomplete")


def verify_order04_upgrade_report(cells: dict[str, Any], prior: str, candidate: str) -> None:
    control = UPGRADE_CONTROL_REVISIONS["04"]
    revisions = {"prior": prior, "control": control, "candidate": candidate}
    for name in UPGRADE_CELLS:
        cell = cells[name]
        engine = name.split("/", 1)[0]
        prefix = f"upgrade report cell {name}"
        if not isinstance(cell, dict) or cell.get("engine") != engine:
            raise ValueError(f"{prefix} engine = {cell.get('engine')!r}, want {engine!r}")
        probes = cell.get("baseline_probes")
        if not isinstance(probes, dict):
            raise ValueError(f"{prefix} has no baseline probe object")
        engine_version = probes.get("engine_version")
        if not isinstance(engine_version, str) or not engine_version.startswith(engine + ":"):
            raise ValueError(f"{prefix} engine version = {engine_version!r}")
        if probes.get("readiness") is not True:
            raise ValueError(f"{prefix} readiness probe did not pass")
        mode = "disabled" if "auth-off" in name else "enabled"
        if probes.get("state_mode") != mode or probes.get("auth_mode") != mode:
            raise ValueError(f"{prefix} auth/state mode = {probes.get('auth_mode')!r}/{probes.get('state_mode')!r}, want {mode!r}")
        for key in ("settings", "logins", "credentials", "identity_links"):
            if not isinstance(probes.get(key), dict) or not probes[key]:
                raise ValueError(f"{prefix} baseline probe {key} is empty or malformed")
        for key in ("roles", "manual_grants", "workspace_access"):
            if not isinstance(probes.get(key), list) or not probes[key]:
                raise ValueError(f"{prefix} baseline probe {key} is empty or malformed")
        providers = probes.get("sso_providers")
        if providers is not None and not isinstance(providers, list):
            raise ValueError(f"{prefix} baseline probe sso_providers is malformed")
        if "legacy-plugin" in name and not providers:
            raise ValueError(f"{prefix} baseline probe sso_providers is missing the legacy fixture provider")
        checkpoints = cell.get("checkpoints")
        baseline_digest = checkpoints["baseline"].get("probe_digest")
        if not isinstance(baseline_digest, str) or not baseline_digest:
            raise ValueError(f"{prefix} baseline has no probe digest")
        for checkpoint in sorted(UPGRADE_ORDER04_CHECKPOINTS):
            check = checkpoints[checkpoint]
            checkpoint_prefix = f"{prefix} checkpoint {checkpoint}"
            if not isinstance(check, dict):
                raise ValueError(f"{checkpoint_prefix} is malformed")
            expected_match = UPGRADE_ORDER04_MATCH_BASELINE[checkpoint]
            if check.get("match_baseline") is not expected_match:
                raise ValueError(f"{checkpoint_prefix} match_baseline = {check.get('match_baseline')!r}, want {expected_match!r}")
            expected_revision = revisions[UPGRADE_ORDER04_BUILD_REVISIONS.get(checkpoint, "candidate")]
            if check.get("revision") != expected_revision:
                raise ValueError(f"{checkpoint_prefix} revision = {check.get('revision')!r}, want {expected_revision!r}")
            expected_marker = revisions[UPGRADE_ORDER04_SCHEMA_MARKERS[checkpoint]]
            if check.get("schema_version") != expected_marker:
                raise ValueError(f"{checkpoint_prefix} schema_version = {check.get('schema_version')!r}, want {expected_marker!r}")
            details = check.get("details")
            if not isinstance(details, dict):
                raise ValueError(f"{checkpoint_prefix} has no details object")
            expected_build = UPGRADE_ORDER04_BUILDS.get(checkpoint, "candidate")
            if details.get("build") != expected_build or details.get("engine") != engine:
                raise ValueError(f"{checkpoint_prefix} build/engine = {details.get('build')!r}/{details.get('engine')!r}")
            expected_probe = baseline_digest if checkpoint in UPGRADE_ORDER04_PROBE_CHECKPOINTS else ""
            if check.get("probe_digest") != expected_probe:
                raise ValueError(f"{checkpoint_prefix} probe_digest = {check.get('probe_digest')!r}, want {expected_probe!r}")
            for field in ("table_digest", "file_digest"):
                if not isinstance(check.get(field), str) or not check[field]:
                    raise ValueError(f"{checkpoint_prefix} has no {field}")
            table_count = check.get("table_count")
            if isinstance(table_count, bool) or not isinstance(table_count, int) or table_count <= 0:
                raise ValueError(f"{checkpoint_prefix} table_count = {table_count!r}")
            require_detail = lambda key, value: (
                None if details.get(key) == value else (_ for _ in ()).throw(
                    ValueError(f"{checkpoint_prefix} {key} = {details.get(key)!r}, want {value!r}")
                )
            )
            if checkpoint in {"upgrade", "restart-1", "restart-2"}:
                require_detail("auth_sso_schema_version", "3")
                require_detail("sso_unit_grant_schema_version", "2")
                require_detail("sso_mode", "legacy")
            if checkpoint == "unsupported-opt-in":
                require_detail("auth_sso_schema_version", "3")
                require_detail("sso_unit_grant_schema_version", "2")
                require_detail("legacy_login_unchanged", "true")
                require_detail("declared_v2_files", "1")
            if checkpoint == "auth-interrupt-before-commit":
                require_detail("failure", "SSO schema version constraint")
                require_detail("auth_sso_schema_version", "0")
                require_detail("outer_version", prior)
            if checkpoint in {"auth-interrupt-retry-1", "auth-interrupt-retry-2"}:
                require_detail("auth_sso_schema_version", "3")
                require_detail("outer_version", prior)
            if checkpoint == "auth-interrupt-retry-2":
                require_detail("duplicate_rows", "0")
            if checkpoint == "auth-interrupt-after-commit-before-version-ack":
                require_detail("auth_sso_schema_version", "3")
                require_detail("outer_version", prior)
                require_detail("table_present", "true")
            if checkpoint in {"auth-post-commit-retry-1", "auth-post-commit-retry-2"}:
                require_detail("auth_sso_schema_version", "3")
                require_detail("sso_unit_grant_schema_version", "2")
                require_detail("outer_version", candidate)
                require_detail("duplicate_rows", "0")
            if checkpoint == "orgunit-interrupt-before-commit":
                require_detail("failure", "SSO unit grant schema version constraint")
                require_detail("auth_sso_schema_version", "1")
                require_detail("sso_unit_grant_schema_version", "0")
                require_detail("outer_version", prior)
            if checkpoint in {"orgunit-interrupt-retry-1", "orgunit-interrupt-retry-2"}:
                require_detail("auth_sso_schema_version", "1")
                require_detail("sso_unit_grant_schema_version", "2")
                require_detail("outer_version", prior)
            if checkpoint == "orgunit-interrupt-retry-2":
                require_detail("duplicate_rows", "0")
            if checkpoint == "orgunit-interrupt-after-commit-before-version-ack":
                require_detail("auth_sso_schema_version", "1")
                require_detail("sso_unit_grant_schema_version", "2")
                require_detail("outer_version", prior)
                require_detail("table_present", "true")
            if checkpoint in {"orgunit-post-commit-retry-1", "orgunit-post-commit-retry-2"}:
                require_detail("auth_sso_schema_version", "3")
                require_detail("sso_unit_grant_schema_version", "2")
                require_detail("outer_version", candidate)
                require_detail("duplicate_rows", "0")


ACCESS_UI_SCENARIOS = {
    "policy": ("draft-readback", "authority", "targets-and-conflict"),
    "binding-coverage-05": (
        "exact-union",
        "changed-set",
        "reapproval",
        "stale-start",
        "stale-finish",
        "same-set-policy-edit",
    ),
    "managed-05": ("independent-sources", "expiry", "scoped-revoke"),
    "connection": ("explicit-connect", "cancelled-or-obsolete", "provider-unavailable"),
}
ACCESS_UI_PACKAGE = "github.com/kandev/kandev/internal/backendapp"


def access_ui_required_tests() -> frozenset[str]:
    tests = {"TestSSOAccessUI"}
    for engine in ("sqlite", "postgres"):
        engine_root = f"TestSSOAccessUI/{engine}"
        tests.add(engine_root)
        for scenario, children in ACCESS_UI_SCENARIOS.items():
            scenario_root = f"{engine_root}/{scenario}"
            tests.add(scenario_root)
            for child in children:
                tests.add(f"{scenario_root}/{child}")
    return frozenset(tests)


UPGRADE_NEGATIVE_ORDER05_COMPARATOR = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order05"
UPGRADE_NEGATIVE_ORDER05_CASES = (
    "valid",
    "missing-coverage-column",
    "wrong-type",
    "wrong-nullability",
    "wrong-default",
    "wrong-backfill",
    "auth-marker-value",
    "orgunit-marker-value",
    "mode-changed",
    "wrong-outer-version",
    "existing-row-changed",
    "unexpected-table",
    "unexpected-column",
    "index-change",
    "constraint-change",
    "file-change",
    "control-difference",
)


def upgrade_negative_05_tests() -> frozenset[str]:
    names = {
        "TestSSOUpgradeComparatorRejectsUnapprovedDifferences",
        UPGRADE_NEGATIVE_ORDER05_COMPARATOR,
        "TestSSOUpgradeManifestPinsHistoricalRevision",
        "TestSSOUpgradeManifestPinsHistoricalRevision/05",
    }
    names.update(f"{UPGRADE_NEGATIVE_ORDER05_COMPARATOR}/{case}" for case in UPGRADE_NEGATIVE_ORDER05_CASES)
    return frozenset(names)


def verify_access_ui(events: list[dict[str, Any]]) -> None:
    verify_package_results(events, {ACCESS_UI_PACKAGE: access_ui_required_tests()}, "access-ui")


def verify_upgrade_negative_05(events: list[dict[str, Any]]) -> None:
    verify_package_results(
        events, {ACCESS_UI_PACKAGE: upgrade_negative_05_tests()}, "upgrade-negative-05"
    )


BROWSER_TAGS = (
    "@sso05-policy",
    "@sso05-managed",
    "@sso05-connection",
    "@sso05-accessible",
    "@sso05-upgrade",
)
BROWSER_CAPTURES = {
    "desktop": (
        "desktop-draft.png", "desktop-conflict.png", "desktop-suspended.png",
        "desktop-mixed-sources.png", "desktop-revoked.png", "desktop-connected.png",
        "desktop-provider-outage.png", "desktop-keyboard-error.png", "desktop-unactivated-login.png",
    ),
    "phone": (
        "phone-rule-editor.png", "phone-coverage-review.png", "phone-expired-members.png",
        "phone-revoke-confirmation.png", "phone-connect-cancelled.png", "phone-password-recovery.png",
        "phone-long-copy.png", "phone-short-landscape.png", "phone-unactivated-login.png",
    ),
}


def _playwright_tests(report: dict[str, Any]) -> list[dict[str, Any]]:
    found: list[dict[str, Any]] = []

    def add_test(spec: dict[str, Any] | None, test: dict[str, Any]) -> None:
        item = dict(test)
        if spec is not None:
            item.setdefault("title", spec.get("title", ""))
            if "tags" not in item and isinstance(spec.get("tags"), list):
                item["tags"] = spec["tags"]
        found.append(item)

    def walk(node: Any) -> None:
        if isinstance(node, dict):
            specs = node.get("specs")
            if isinstance(specs, list):
                for spec in specs:
                    if not isinstance(spec, dict):
                        continue
                    tests = spec.get("tests")
                    if isinstance(tests, list):
                        for test in tests:
                            if isinstance(test, dict):
                                add_test(spec, test)
            elif isinstance(node.get("tests"), list):
                for test in node["tests"]:
                    if isinstance(test, dict):
                        add_test(node, test)
            for key in ("suites", "children"):
                value = node.get(key)
                if isinstance(value, list):
                    for child in value:
                        walk(child)
        elif isinstance(node, list):
            for child in node:
                walk(child)

    walk(report.get("suites", []))
    return found


def verify_browser_report(path: Path, project: str) -> None:
    report = json.loads(path.read_text(encoding="utf-8"))
    suites = report.get("suites")
    if not isinstance(suites, list):
        raise ValueError(f"{project}: Playwright JSON report has no suites")
    tests = _playwright_tests(report)
    if not tests:
        raise ValueError(f"{project}: no browser tests collected")
    covered: set[str] = set()
    for test in tests:
        project_name = test.get("projectName")
        if project_name is not None and project_name != project:
            raise ValueError(f"{project}: browser test project = {project_name!r}")
        title = str(test.get("title", ""))
        tags = test.get("tags")
        tag_text = " ".join(str(tag) for tag in tags) if isinstance(tags, list) else ""
        matched = [tag for tag in BROWSER_TAGS if tag in title or tag in tag_text]
        if len(matched) != 1:
            raise ValueError(f"{project}: browser test {title!r} must match exactly one @sso05 tag")
        tag = matched[0]
        if tag in covered:
            raise ValueError(f"{project}: duplicate browser test for {tag}")
        status = test.get("status")
        results = test.get("results")
        if status not in ("expected", "passed"):
            raise ValueError(f"{project}: {tag} status = {status!r}")
        if not isinstance(results, list) or len(results) != 1:
            raise ValueError(f"{project}: {tag} must have exactly one result")
        if results[0].get("status") != "passed":
            raise ValueError(f"{project}: {tag} result status = {results[0].get('status')!r}")
        covered.add(tag)
    missing = sorted(set(BROWSER_TAGS) - covered)
    if missing:
        raise ValueError(f"{project}: missing required @sso05 tags: {missing}")
    if len(tests) != len(BROWSER_TAGS):
        raise ValueError(f"{project}: collected {len(tests)} browser tests, want {len(BROWSER_TAGS)}")


def verify_browser_captures(report: Path, layout: str) -> None:
    output = report.parent / layout
    captures = list(output.rglob("*.png"))
    for name in BROWSER_CAPTURES[layout]:
        matches = [path for path in captures if path.name == name]
        if not matches:
            raise ValueError(f"missing required capture {layout}/{name}")
        if len(matches) != 1:
            raise ValueError(f"duplicate required capture {layout}/{name}")
        capture = matches[0]
        if capture.is_symlink() or not capture.is_file():
            raise ValueError(f"invalid PNG capture {layout}/{name}")
        with capture.open("rb") as stream:
            if stream.read(16) != b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR":
                raise ValueError(f"invalid PNG capture {layout}/{name}")


def verify_access_ui_browser(desktop: Path, phone: Path) -> None:
    verify_browser_report(desktop, "auth")
    verify_browser_report(phone, "mobile-chrome")
    verify_browser_captures(desktop, "desktop")
    verify_browser_captures(phone, "phone")


def verify_order05_upgrade_report(cells: dict[str, Any], prior: str, candidate: str) -> None:
    control = UPGRADE_CONTROL_REVISIONS["05"]
    revisions = {"prior": prior, "control": control, "candidate": candidate}
    for name in UPGRADE_CELLS:
        cell = cells[name]
        engine = name.split("/", 1)[0]
        prefix = f"upgrade report cell {name}"
        if not isinstance(cell, dict) or cell.get("engine") != engine:
            raise ValueError(f"{prefix} engine = {cell.get('engine')!r}, want {engine!r}")
        probes = cell.get("baseline_probes")
        if not isinstance(probes, dict):
            raise ValueError(f"{prefix} has no baseline probe object")
        engine_version = probes.get("engine_version")
        if not isinstance(engine_version, str) or not engine_version.startswith(engine + ":"):
            raise ValueError(f"{prefix} engine version = {engine_version!r}")
        if probes.get("readiness") is not True:
            raise ValueError(f"{prefix} readiness probe did not pass")
        mode = "disabled" if "auth-off" in name else "enabled"
        if probes.get("state_mode") != mode or probes.get("auth_mode") != mode:
            raise ValueError(f"{prefix} auth/state mode = {probes.get('auth_mode')!r}/{probes.get('state_mode')!r}, want {mode!r}")
        for key in ("settings", "logins", "credentials", "identity_links"):
            if not isinstance(probes.get(key), dict) or not probes[key]:
                raise ValueError(f"{prefix} baseline probe {key} is empty or malformed")
        for key in ("roles", "manual_grants", "workspace_access"):
            if not isinstance(probes.get(key), list) or not probes[key]:
                raise ValueError(f"{prefix} baseline probe {key} is empty or malformed")
        providers = probes.get("sso_providers")
        if providers is not None and not isinstance(providers, list):
            raise ValueError(f"{prefix} baseline probe sso_providers is malformed")
        if "legacy-plugin" in name and not providers:
            raise ValueError(f"{prefix} baseline probe sso_providers is missing the legacy fixture provider")
        checkpoints = cell.get("checkpoints")
        baseline_digest = checkpoints["baseline"].get("probe_digest")
        if not isinstance(baseline_digest, str) or not baseline_digest:
            raise ValueError(f"{prefix} baseline has no probe digest")
        for checkpoint in sorted(UPGRADE_ORDER05_CHECKPOINTS):
            check = checkpoints[checkpoint]
            checkpoint_prefix = f"{prefix} checkpoint {checkpoint}"
            if not isinstance(check, dict):
                raise ValueError(f"{checkpoint_prefix} is malformed")
            expected_match = UPGRADE_ORDER05_MATCH_BASELINE[checkpoint]
            if check.get("match_baseline") is not expected_match:
                raise ValueError(f"{checkpoint_prefix} match_baseline = {check.get('match_baseline')!r}, want {expected_match!r}")
            expected_revision = revisions[UPGRADE_ORDER05_BUILD_REVISIONS.get(checkpoint, "candidate")]
            if check.get("revision") != expected_revision:
                raise ValueError(f"{checkpoint_prefix} revision = {check.get('revision')!r}, want {expected_revision!r}")
            expected_marker = revisions[UPGRADE_ORDER05_SCHEMA_MARKERS[checkpoint]]
            if check.get("schema_version") != expected_marker:
                raise ValueError(f"{checkpoint_prefix} schema_version = {check.get('schema_version')!r}, want {expected_marker!r}")
            details = check.get("details")
            if not isinstance(details, dict):
                raise ValueError(f"{checkpoint_prefix} has no details object")
            expected_build = UPGRADE_ORDER05_BUILDS.get(checkpoint, "candidate")
            if details.get("build") != expected_build or details.get("engine") != engine:
                raise ValueError(f"{checkpoint_prefix} build/engine = {details.get('build')!r}/{details.get('engine')!r}")
            expected_probe = baseline_digest if checkpoint in UPGRADE_ORDER05_PROBE_CHECKPOINTS else ""
            if check.get("probe_digest") != expected_probe:
                raise ValueError(f"{checkpoint_prefix} probe_digest = {check.get('probe_digest')!r}, want {expected_probe!r}")
            for field in ("table_digest", "file_digest"):
                if not isinstance(check.get(field), str) or not check[field]:
                    raise ValueError(f"{checkpoint_prefix} has no {field}")
            table_count = check.get("table_count")
            if isinstance(table_count, bool) or not isinstance(table_count, int) or table_count <= 0:
                raise ValueError(f"{checkpoint_prefix} table_count = {table_count!r}")
            expected_details: dict[str, str] = {}
            if checkpoint in {"upgrade", "restart-1", "restart-2"}:
                expected_details.update({
                    "auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2", "sso_mode": "legacy",
                })
            if checkpoint == "unsupported-opt-in":
                expected_details.update({
                    "auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2",
                    "legacy_login_unchanged": "true", "declared_v2_files": "1",
                })
            if checkpoint == "auth-interrupt-before-commit":
                expected_details.update({
                    "failure": "SSO schema version constraint", "auth_sso_schema_version": "2",
                    "outer_version": prior,
                })
            if checkpoint in {"auth-interrupt-retry-1", "auth-interrupt-retry-2"}:
                expected_details.update({"auth_sso_schema_version": "3", "outer_version": prior})
            if checkpoint == "auth-interrupt-retry-2":
                expected_details["duplicate_rows"] = "0"
            if checkpoint == "auth-interrupt-after-commit-before-version-ack":
                expected_details.update({
                    "auth_sso_schema_version": "3", "outer_version": prior, "table_present": "true",
                })
            if checkpoint in {"auth-post-commit-retry-1", "auth-post-commit-retry-2"}:
                expected_details.update({
                    "auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2",
                    "outer_version": candidate, "duplicate_rows": "0",
                })
            for key, value in expected_details.items():
                if details.get(key) != value:
                    raise ValueError(f"{checkpoint_prefix} {key} = {details.get(key)!r}, want {value!r}")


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
    if args.kind == "access-ui-browser":
        if args.desktop is None or args.phone is None:
            raise ValueError("access-ui-browser verification requires --desktop and --phone")
        verify_access_ui_browser(args.desktop, args.phone)
        print("access-ui-browser: required browser tags passed without skips and all captures are present")
        return
    if args.jsonl is None:
        raise ValueError(f"{args.kind} verification requires --jsonl")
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
    elif args.kind == "prerequisite-focused":
        verify_prerequisite_focused(events)
    elif args.kind == "unit-grants":
        verify_unit_grants(events)
    elif args.kind == "managed-slot-06":
        if any(value is None for value in (args.candidate, args.checkout, args.recorded_head)):
            raise ValueError("managed-slot-06 verification requires --candidate, --checkout and --recorded-head")
        verify_managed_slot_06(events, args.candidate, args.checkout, args.recorded_head)
    elif args.kind == "refresh":
        verify_refresh(events)
    elif args.kind == "access-ui":
        verify_access_ui(events)
    elif args.kind == "upgrade-negative-05":
        verify_upgrade_negative_05(events)
    print(f"{args.kind}: required selectors passed without skips")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    subparsers = parser.add_subparsers(dest="command", required=True)
    selector = subparsers.add_parser("selector", help="print the exact -run expression for a suite")
    selector.add_argument("suite", choices=("auth", "backendapp", "usage-history", "recovery"))
    verify = subparsers.add_parser("verify", help="validate Go JSONL and optional matrix report")
    verify.add_argument(
        "kind",
        choices=(
            "upgrade",
            "recovery",
            "dsn-only",
            "auth",
            "backendapp",
            "usage-history",
            "prerequisite-focused",
            "unit-grants",
            "managed-slot-06",
            "refresh",
            "access-ui",
            "upgrade-negative-05",
            "access-ui-browser",
        ),
    )
    verify.add_argument("--jsonl", type=Path)
    verify.add_argument("--report", type=Path)
    verify.add_argument("--order", choices=("01", "02", "03", "04", "05"))
    verify.add_argument("--prior")
    verify.add_argument("--candidate")
    verify.add_argument("--checkout")
    verify.add_argument("--recorded-head")
    verify.add_argument("--desktop", type=Path)
    verify.add_argument("--phone", type=Path)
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
        if args.kind == "managed-slot-06" and any(
            value is None for value in (args.candidate, args.checkout, args.recorded_head)
        ):
            parser.error("managed-slot-06 verification requires --candidate, --checkout and --recorded-head")
        if args.kind == "access-ui-browser":
            if args.desktop is None or args.phone is None:
                parser.error("access-ui-browser verification requires --desktop and --phone")
        elif args.jsonl is None:
            parser.error(f"{args.kind} verification requires --jsonl")
        verify_command(args)
        return 0
    except (OSError, ValueError, json.JSONDecodeError) as error:
        print(f"SSO verification failed: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
