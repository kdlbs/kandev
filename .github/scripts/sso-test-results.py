#!/usr/bin/env python3
"""Validate required SSO Go test selectors and historical upgrade reports."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import stat
import struct
import subprocess
import sys
import zlib
from pathlib import Path
from typing import Any

from sso_editor_clock_overlay import patch_editor_source


CONTROL_REVISION = "b5d683e292bd3982a079a3bc94d930c2961cdced"
ORDER06_PRIOR_REVISION = "2fa6783a19bb5030ad2b17544837afc8cb75cf63"
UPGRADE_CONTROL_REVISIONS = {
    "01": CONTROL_REVISION,
    "02": CONTROL_REVISION,
    "03": "2414ef406edbf9efdad0f32394a96f1385e61e52",
    "04": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6",
    "05": "5292bb9219da4b7b86107cfe478bbc5736319ca3",
    "06": "cabaad17fe37d17665789095db3683ad616fea60",
}
ORDER06_PRIOR_SOURCE_DIGEST = "941ca63d0bea532581dae0d8846d6057d5dd74abb9eff1b7d2faaba8954dea1c"
ORDER06_ARCHIVE_DIGEST = "6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1"
ORDER06_ARCHIVE_BYTES = 30950541
ORDER06_PACKAGE_TREE = "sha256:b0cd6f053486344ac7f346bfbe36416ae931a06d5855e7a99948679009480e64"
ORDER06_EDITOR_SOURCE = "apps/backend/internal/editors/store/sqlite.go"
ORDER06_OVERLAY_TEST_FILES = (
    "sso_upgrade_harness_test.go",
    "sso_upgrade_snapshot_test.go",
    "sso_upgrade_seed_test.go",
    "sso_upgrade_prior_runner_test.go",
    "sso_upgrade_access_test.go",
    "sso_upgrade_legacy_test.go",
    "sso_upgrade_overlay_support_test.go",
)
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
UPGRADE_ORDER06_CHECKPOINTS = frozenset(
    set(UPGRADE_ORDER05_CHECKPOINTS) | {
        "upgrade-installed",
        "restart-1-installed",
        "restart-2-installed",
    }
)
UPGRADE_CHECKPOINTS["06"] = UPGRADE_ORDER06_CHECKPOINTS
UPGRADE_ORDER06_MATCH_BASELINE = {
    checkpoint: checkpoint != "auth-interrupt-before-commit"
    for checkpoint in UPGRADE_ORDER06_CHECKPOINTS
}
UPGRADE_ORDER06_SCHEMA_MARKERS = {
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
    "upgrade-installed": "candidate",
    "restart-1-installed": "candidate",
    "restart-2-installed": "candidate",
}
UPGRADE_ORDER06_BUILD_REVISIONS = {
    "baseline": "prior",
    "base-control": "control",
    "base-control-restart-1": "control",
    "base-control-restart-2": "control",
    "matched-prior-restore": "prior",
}
UPGRADE_ORDER06_BUILDS = {
    "baseline": "prior",
    "base-control": "base-control",
    "base-control-restart-1": "base-control",
    "base-control-restart-2": "base-control",
    "matched-prior-restore": "prior",
}
UPGRADE_ORDER06_PROBE_CHECKPOINTS = frozenset(
    {
        "baseline",
        "upgrade",
        "restart-1",
        "restart-2",
        "unsupported-opt-in",
        "matched-prior-restore",
        "auth-post-commit-retry-1",
        "auth-post-commit-retry-2",
        "upgrade-installed",
        "restart-1-installed",
        "restart-2-installed",
    }
)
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
REFRESH_ALLOWED_EXTRA_ROOTS = frozenset(
    {
        "TestSSOUpgradeComparatorRejectsUnapprovedDifferences",
        "TestSSOUpgradeManifestPinsHistoricalRevision",
    }
)
REFRESH_ORDER06_COMPARATOR = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06"
REFRESH_ORDER06_MANIFEST = "TestSSOUpgradeManifestPinsHistoricalRevision/06"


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


def refresh_order06_control_test(test: str) -> bool:
    return (
        test == REFRESH_ORDER06_COMPARATOR
        or test.startswith(REFRESH_ORDER06_COMPARATOR + "/")
        or test == REFRESH_ORDER06_MANIFEST
    )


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


def verify_upgrade_order06_events(events: list[dict[str, Any]], cell_names: tuple[str, ...] = UPGRADE_CELLS) -> None:
    root = "TestSSOUpgradeCompatibility"
    expected = (root,) + tuple(f"{root}/{name}" for name in cell_names)
    verify_package_results(events, {ACCESS_UI_PACKAGE: frozenset(expected)}, "upgrade-06 matrix")
    package_starts = [
        event for event in events
        if event.get("Package") == ACCESS_UI_PACKAGE and event.get("Action") == "start" and "Test" not in event
    ]
    if len(package_starts) != 1:
        raise ValueError("upgrade-06 matrix requires exactly one backendapp package start")
    package_start_index = events.index(package_starts[0])
    observed_runs = [
        event.get("Test") for event in events
        if event.get("Package") == ACCESS_UI_PACKAGE and event.get("Action") == "run"
    ]
    if observed_runs != list(expected):
        raise ValueError("upgrade-06 matrix run hierarchy is missing, duplicated or out of order")
    run_indexes = [
        index for index, event in enumerate(events)
        if event.get("Package") == ACCESS_UI_PACKAGE and event.get("Action") == "run"
        and isinstance(event.get("Test"), str)
    ]
    if not run_indexes or package_start_index >= min(run_indexes):
        raise ValueError("upgrade-06 matrix package start must precede test runs")
    expected_terminals = [f"{root}/{name}" for name in cell_names] + [root]
    observed_terminals = [
        event.get("Test") for event in events
        if event.get("Package") == ACCESS_UI_PACKAGE and event.get("Action") in ("pass", "fail", "skip")
        and isinstance(event.get("Test"), str)
    ]
    if observed_terminals != expected_terminals:
        raise ValueError("upgrade-06 matrix terminal hierarchy is missing, duplicated or out of order")
    package_pass = next(
        index for index, event in enumerate(events)
        if event.get("Package") == ACCESS_UI_PACKAGE and event.get("Action") == "pass" and "Test" not in event
    )
    test_terminal_indexes = [
        index for index, event in enumerate(events)
        if event.get("Package") == ACCESS_UI_PACKAGE and event.get("Action") in ("pass", "fail", "skip")
        and isinstance(event.get("Test"), str)
    ]
    if test_terminal_indexes and package_pass <= max(test_terminal_indexes):
        raise ValueError("upgrade-06 matrix package pass must follow test results")


def verify_prerequisite_focused(events: list[dict[str, Any]]) -> None:
    verify_package_results(events, PREREQUISITE_FOCUSED_TESTS, "prerequisite-focused")


def managed_slot_required_tests() -> frozenset[str]:
    return ordered_hierarchy_tests("TestSSOManagedSlot06", {
        "sqlite": MANAGED_SLOT_LEAVES,
        "postgres": MANAGED_SLOT_LEAVES,
    })[0]


def ordered_hierarchy_tests(root: str, groups: dict[str, tuple[str, ...]]) -> tuple[frozenset[str], list[str], list[str]]:
    required = {root}
    run_order = [root]
    terminal_order: list[str] = []
    for group, leaves in groups.items():
        group_name = f"{root}/{group}"
        required.add(group_name)
        run_order.append(group_name)
        for leaf in leaves:
            name = f"{group_name}/{leaf}"
            required.add(name)
            run_order.append(name)
            terminal_order.append(name)
        terminal_order.append(group_name)
    terminal_order.append(root)
    return frozenset(required), run_order, terminal_order


def verify_ordered_hierarchy(
    events: list[dict[str, Any]], package: str, suite: str, root: str,
    groups: dict[str, tuple[str, ...]],
) -> None:
    required, run_order, terminal_order = ordered_hierarchy_tests(root, groups)
    verify_package_results(events, {package: required}, suite)
    observed_runs = [
        event["Test"] for event in events
        if event.get("Package") == package and event.get("Action") == "run"
    ]
    if observed_runs != run_order:
        raise ValueError(f"{suite}: run events are missing, duplicated or out of order")
    observed_terminals = [
        event["Test"] for event in events
        if event.get("Package") == package
        and event.get("Action") in ("pass", "fail", "skip")
        and isinstance(event.get("Test"), str)
    ]
    if observed_terminals != terminal_order:
        raise ValueError(f"{suite}: terminal events are missing, duplicated or out of order")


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

    verify_ordered_hierarchy(
        events,
        MANAGED_SLOT_PACKAGE,
        "managed-slot-06",
        "TestSSOManagedSlot06",
        {"sqlite": MANAGED_SLOT_LEAVES, "postgres": MANAGED_SLOT_LEAVES},
    )


def verify_oidc_06(events: list[dict[str, Any]]) -> None:
    verify_ordered_hierarchy(
        events,
        REFRESH_PACKAGE,
        "oidc",
        "TestSSOOIDC06",
        OIDC06_SCENARIOS,
    )


def verify_oidc_06_offline(events: list[dict[str, Any]]) -> None:
    verify_ordered_hierarchy(
        events,
        REFRESH_PACKAGE,
        "oidc-offline",
        "TestSSOOIDC06",
        OIDC06_OFFLINE_SCENARIOS,
    )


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
        if refresh_order06_control_test(test) or (
            test not in required and root not in REFRESH_ALLOWED_EXTRA_ROOTS
        ):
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


def verify_upgrade_report(
    path: Path, order: str, prior: str, candidate: str, postgres_major: str | None = None,
    order06_inputs: dict[str, Any] | None = None, order06_cells: tuple[str, ...] = UPGRADE_CELLS,
) -> None:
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
    expected_cells = order06_cells if order == "06" else UPGRADE_CELLS
    if order != "06" and order06_cells != UPGRADE_CELLS:
        raise ValueError("single-cell upgrade verification is only supported for Order 06")
    if not isinstance(cells, dict) or set(cells) != set(expected_cells):
        found = sorted(cells) if isinstance(cells, dict) else cells
        raise ValueError(f"upgrade report cells = {found!r}, want exactly {sorted(expected_cells)!r}")
    for name in expected_cells:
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
    if order == "06":
        if order06_inputs is None:
            raise ValueError("Order 06 upgrade verification requires independent build inputs")
        verify_order06_upgrade_report(
            report, cells, prior, candidate, postgres_major, order06_inputs, expected_cells,
        )


def sha256_file(path: Path, description: str) -> str:
    digest = hashlib.sha256()
    try:
        with path.open("rb") as source:
            for block in iter(lambda: source.read(1024 * 1024), b""):
                digest.update(block)
    except OSError as error:
        raise ValueError(f"cannot read Order 06 {description}: {path}: {error}") from error
    return digest.hexdigest()


def git_blob_bytes(checkout: Path, revision: str, relative_path: str) -> bytes:
    try:
        result = subprocess.run(
            ["git", "-C", str(checkout), "show", f"{revision}:{relative_path}"],
            check=True,
            capture_output=True,
        )
    except (OSError, subprocess.CalledProcessError) as error:
        raise ValueError(f"cannot read Order 06 build source {revision}:{relative_path}: {error}") from error
    return result.stdout


def git_blob_sha256(checkout: Path, revision: str, relative_path: str) -> str:
    return hashlib.sha256(git_blob_bytes(checkout, revision, relative_path)).hexdigest()


def validate_order06_replacement_source(
    checkout: Path, candidate: str, relative_path: str, replacement: Path, role: str,
) -> str:
    expected = git_blob_sha256(checkout, candidate, relative_path)
    actual = sha256_file(replacement, f"{role} overlay replacement source")
    if actual != expected:
        raise ValueError(f"Order 06 {role} overlay replacement source differs from candidate Git blob: {relative_path}")
    return actual


def read_order06_overlay(path: Path, description: str) -> dict[str, str]:
    def reject_duplicate_keys(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
        result: dict[str, Any] = {}
        for key, value in pairs:
            if key in result:
                raise ValueError(f"duplicate key {key!r}")
            result[key] = value
        return result

    try:
        raw = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=reject_duplicate_keys)
    except (OSError, UnicodeDecodeError, json.JSONDecodeError, ValueError) as error:
        raise ValueError(f"cannot read Order 06 {description}: {path}: {error}") from error
    if not isinstance(raw, dict) or set(raw) != {"Replace"} or not isinstance(raw.get("Replace"), dict):
        raise ValueError(f"Order 06 {description} must contain only a Replace map")
    replacements = raw["Replace"]
    if any(not isinstance(source, str) or not isinstance(target, str) for source, target in replacements.items()):
        raise ValueError(f"Order 06 {description} has a malformed Replace map")
    if not replacements or any(not Path(source).is_absolute() or not Path(target).is_absolute() for source, target in replacements.items()):
        raise ValueError(f"Order 06 {description} requires absolute replacement paths")
    return replacements


def order06_overlay_relative_path(source: str) -> str | None:
    path = Path(source)
    suffixes = (ORDER06_EDITOR_SOURCE,) + tuple(
        f"apps/backend/internal/backendapp/{name}" for name in ORDER06_OVERLAY_TEST_FILES
    )
    for relative in suffixes:
        relative_parts = Path(relative).parts
        if path.parts[-len(relative_parts) :] == relative_parts:
            return relative
    return None


def validate_order06_overlay(
    checkout: Path, overlay_path: Path, editor_overlay: Path, revision: str, candidate: str, role: str,
) -> dict[str, str]:
    replacements = read_order06_overlay(overlay_path, f"{role} build overlay")
    expected_relatives = {ORDER06_EDITOR_SOURCE}
    if role in {"prior", "control"}:
        expected_relatives.update(
            f"apps/backend/internal/backendapp/{name}" for name in ORDER06_OVERLAY_TEST_FILES
        )
    sources_by_relative: dict[str, str] = {}
    roots: set[Path] = set()
    for source, target in replacements.items():
        relative = order06_overlay_relative_path(source)
        if relative is None or relative not in expected_relatives or relative in sources_by_relative:
            raise ValueError(f"Order 06 {role} overlay replacement inventory is invalid")
        source_path = Path(source)
        relative_parts = Path(relative).parts
        root = source_path
        for _ in relative_parts:
            root = root.parent
        roots.add(root)
        sources_by_relative[relative] = source

        if relative == ORDER06_EDITOR_SOURCE:
            expected_target = editor_overlay.resolve(strict=True)
            expected_source_digest = git_blob_sha256(checkout, revision, relative)
            if role == "candidate":
                try:
                    resolved_source = source_path.resolve(strict=True)
                    expected_source = (checkout / relative).resolve(strict=True)
                except OSError as error:
                    raise ValueError(
                        "Order 06 candidate editor overlay source must resolve under checkout"
                    ) from error
                if resolved_source != expected_source:
                    raise ValueError(
                        "Order 06 candidate editor overlay source must resolve under checkout"
                    )
                if source != str(expected_source):
                    raise ValueError(
                        "Order 06 candidate editor overlay source key is not canonical"
                    )
            if source_path.exists():
                actual_source_digest = sha256_file(source_path, f"{role} pinned editor input")
                if actual_source_digest != expected_source_digest:
                    raise ValueError(f"Order 06 {role} editor overlay input does not match pinned source")
            try:
                pinned_candidate_source = git_blob_bytes(checkout, candidate, ORDER06_EDITOR_SOURCE).decode("utf-8")
                expected_editor_overlay = patch_editor_source(pinned_candidate_source).encode("utf-8")
                actual_editor_overlay = editor_overlay.read_bytes()
            except (OSError, UnicodeDecodeError, ValueError) as error:
                raise ValueError(
                    "Order 06 fixed-time editor overlay cannot be regenerated from the pinned candidate source"
                ) from error
            if actual_editor_overlay != expected_editor_overlay:
                raise ValueError(
                    "Order 06 fixed-time editor overlay differs from deterministic generator output"
                )
        else:
            expected_target = (checkout / relative).resolve(strict=True)
            validate_order06_replacement_source(checkout, candidate, relative, expected_target, role)
        if Path(target).resolve(strict=True) != expected_target:
            raise ValueError(f"Order 06 {role} overlay replacement source is not the approved file: {relative}")
        if target != str(expected_target):
            raise ValueError(f"Order 06 {role} overlay replacement target is not canonical: {relative}")

        source_file = Path(source)
        if relative == "apps/backend/internal/backendapp/sso_upgrade_overlay_support_test.go":
            try:
                git_blob_sha256(checkout, revision, relative)
            except ValueError:
                if source_file.exists():
                    raise ValueError(f"Order 06 {role} overlay unexpectedly replaces historical source: {relative}")
            else:
                raise ValueError(f"Order 06 {role} overlay support file unexpectedly exists in the pinned source: {revision}")
        else:
            expected_source_digest = git_blob_sha256(checkout, revision, relative)
            if source_file.exists():
                actual_source_digest = sha256_file(source_file, f"{role} pinned overlay input")
                if actual_source_digest != expected_source_digest:
                    raise ValueError(f"Order 06 {role} overlay input does not match pinned source: {relative}")
    if set(sources_by_relative) != expected_relatives:
        raise ValueError(f"Order 06 {role} overlay replacement inventory is incomplete")
    if len(roots) != 1:
        raise ValueError(f"Order 06 {role} overlay inputs do not share one pinned source root")
    return {
        relative: sha256_file(Path(replacements[source]), f"{role} overlay replacement source")
        for relative, source in sources_by_relative.items()
    }


def git_tree_for_revision(checkout: Path, revision: str) -> str:
    try:
        result = subprocess.run(
            ["git", "-C", str(checkout), "rev-parse", f"{revision}^{{tree}}"],
            check=True, capture_output=True, text=True,
        )
    except (OSError, subprocess.CalledProcessError) as error:
        raise ValueError(f"cannot resolve Order 06 source tree for {revision}: {error}") from error
    tree = result.stdout.strip()
    if not re.fullmatch(r"[0-9a-f]{40}", tree):
        raise ValueError(f"Order 06 source tree for {revision} is invalid")
    return tree


def collect_order06_build_inputs(
    checkout: Path, evidence_dir: Path, editor_overlay: Path, candidate_overlay: Path,
    prior: str, candidate: str,
) -> dict[str, Any]:
    checkout = Path(checkout).resolve(strict=True)
    evidence_dir = Path(evidence_dir).resolve(strict=True)
    artifacts = {
        "prior": (evidence_dir / "prior-binaries/prior-backendapp.test", evidence_dir / "prior-binaries/overlay.json"),
        "control": (evidence_dir / "control-binaries/base-control-backendapp.test", evidence_dir / "control-binaries/control-overlay.json"),
        "candidate": (evidence_dir / "candidate-backendapp.test", candidate_overlay),
    }
    revisions = {"prior": prior, "control": UPGRADE_CONTROL_REVISIONS["06"], "candidate": candidate}
    editor_overlay = Path(editor_overlay).resolve(strict=True)
    candidate_overlay = Path(candidate_overlay).resolve(strict=True)
    result: dict[str, Any] = {"editor_overlay_sha256": sha256_file(editor_overlay, "editor overlay source")}
    overlay_paths = {
        "prior": evidence_dir / "prior-binaries/overlay.json",
        "control": evidence_dir / "control-binaries/control-overlay.json",
        "candidate": candidate_overlay,
    }
    replacement_sources: dict[str, dict[str, str]] = {}
    for role, overlay_path in overlay_paths.items():
        replacement_sources[role] = validate_order06_overlay(
            checkout, overlay_path, editor_overlay, revisions[role], candidate, role,
        )
    for role, revision in revisions.items():
        binary_path, overlay_path = artifacts[role]
        result[role] = {
            "revision": revision,
            "source_tree": git_tree_for_revision(checkout, revision),
            "binary_sha256": sha256_file(binary_path, f"{role} executed binary"),
            "build_overlay_sha256": sha256_file(overlay_path, f"{role} build overlay"),
            "replacement_source_sha256": replacement_sources[role],
        }
    return result


def go_json_digest(value: Any) -> str:
    encoded = json.dumps(value, ensure_ascii=False, separators=(",", ":"))
    encoded = encoded.replace("&", "\\u0026").replace("<", "\\u003c").replace(">", "\\u003e")
    return hashlib.sha256(encoded.encode("utf-8")).hexdigest()


def verify_order06_upgrade_report(
    report: dict[str, Any], cells: dict[str, Any], prior: str, candidate: str, postgres_major: str | None,
    order06_inputs: dict[str, Any], cell_names: tuple[str, ...] = UPGRADE_CELLS,
) -> None:
    provenance = report.get("provenance")
    if not isinstance(provenance, dict):
        raise ValueError("upgrade report has no Order 06 build provenance")
    expected_revisions = {
        "prior": prior,
        "control": UPGRADE_CONTROL_REVISIONS["06"],
        "candidate": candidate,
    }
    for role, revision in expected_revisions.items():
        build = provenance.get(role)
        if not isinstance(build, dict) or build.get("revision") != revision:
            raise ValueError(f"Order 06 {role} provenance revision does not match its report pin")
        trusted = order06_inputs.get(role)
        if not isinstance(trusted, dict) or trusted.get("revision") != revision:
            raise ValueError(f"Order 06 independent {role} build inputs are missing")
        for field in ("source_tree", "binary_sha256"):
            value = build.get(field)
            if not isinstance(value, str) or not re.fullmatch(r"[0-9a-f]{40}" if field == "source_tree" else r"[0-9a-f]{64}", value):
                raise ValueError(f"Order 06 {role} provenance has invalid {field}")
            if value != trusted.get(field):
                raise ValueError(f"Order 06 {role} {field} does not match independent build inputs")
        overlay_field = {
            "prior": "prior_helper_overlay_sha256",
            "control": "control_helper_overlay_sha256",
            "candidate": "candidate_overlay_sha256",
        }[role]
        if provenance.get(overlay_field) != trusted.get("build_overlay_sha256"):
            raise ValueError(f"Order 06 {role} build overlay does not match its independent file")
    if provenance["prior"].get("source_digest") != ORDER06_PRIOR_SOURCE_DIGEST:
        raise ValueError("Order 06 prior source digest does not match the pinned historical sources")
    for field, expected in (
        ("oidc_archive_sha256", ORDER06_ARCHIVE_DIGEST),
        ("oidc_package_tree", ORDER06_PACKAGE_TREE),
    ):
        if provenance.get(field) != expected:
            raise ValueError(f"Order 06 provenance {field} does not match the reviewed package")
    if provenance.get("oidc_archive_bytes") != ORDER06_ARCHIVE_BYTES:
        raise ValueError("Order 06 provenance archive length does not match the reviewed package")
    if provenance.get("editor_overlay_sha256") != order06_inputs.get("editor_overlay_sha256"):
        raise ValueError("Order 06 editor overlay does not match its independent source file")

    has_postgres = any(name.startswith("postgres/") for name in cell_names)
    if has_postgres and postgres_major not in {"16", "18"}:
        raise ValueError(f"Order 06 PostgreSQL major {postgres_major!r} is unsupported")
    if postgres_major is not None and postgres_major not in {"16", "18"}:
        raise ValueError(f"Order 06 PostgreSQL major {postgres_major!r} is unsupported")
    expected_retry_effects = {
        "auth-interrupt-before-commit": 0,
        "auth-interrupt-retry-1": 1,
        "auth-interrupt-retry-2": 1,
        "auth-interrupt-after-commit-before-version-ack": 1,
        "auth-post-commit-retry-1": 1,
        "auth-post-commit-retry-2": 1,
    }
    revisions = {"prior": prior, "control": UPGRADE_CONTROL_REVISIONS["06"], "candidate": candidate}
    if not isinstance(cells, dict) or set(cells) != set(cell_names):
        found = sorted(cells) if isinstance(cells, dict) else cells
        raise ValueError(f"Order 06 cell report = {found!r}, want exactly {sorted(cell_names)!r}")
    for name in cell_names:
        cell = cells[name]
        engine = name.split("/", 1)[0]
        prefix = f"upgrade report cell {name}"
        if not isinstance(cell, dict) or cell.get("engine") != engine:
            raise ValueError(f"{prefix} engine = {cell.get('engine')!r}, want {engine!r}")
        probes = cell.get("baseline_probes")
        if not isinstance(probes, dict):
            raise ValueError(f"{prefix} has no baseline probe object")
        engine_version = probes.get("engine_version")
        if not isinstance(engine_version, str) or engine_version != cell.get("engine_version"):
            raise ValueError(f"{prefix} engine version provenance is inconsistent")
        if engine == "postgres":
            version_match = re.match(r"^postgres:(\d+)(?:\.|$)", engine_version)
            if not version_match or version_match.group(1) != postgres_major:
                raise ValueError(f"{prefix} PostgreSQL major differs from requested major {postgres_major}")
        elif not engine_version.startswith("sqlite:"):
            raise ValueError(f"{prefix} engine version = {engine_version!r}")
        if probes.get("readiness") is not True:
            raise ValueError(f"{prefix} readiness probe did not pass")
        mode = "disabled" if "auth-off" in name else "enabled"
        if probes.get("state_mode") != mode or probes.get("auth_mode") != mode:
            raise ValueError(f"{prefix} auth/state mode is incorrect")
        if probes.get("admin_count") != "1":
            raise ValueError(f"{prefix} baseline admin count is not exactly one")
        settings = probes.get("settings")
        if not isinstance(settings, dict) or settings.get("seed.setting.theme") != "dark" or settings.get("seed.setting.workspace_order") != "manual":
            raise ValueError(f"{prefix} baseline settings are incomplete")
        logins = probes.get("logins")
        if not isinstance(logins, dict):
            raise ValueError(f"{prefix} baseline login probes are malformed")
        if mode == "disabled":
            if logins.get("admin-old") != "auth-disabled":
                raise ValueError(f"{prefix} baseline local admin login did not match disabled mode")
        else:
            required_logins = {
                "admin-old": "ok:seed-user-admin",
                "member-new": "ok:seed-user-member",
                "disabled": "invalid_credentials",
                "wrong": "invalid_credentials",
                "suspended-tenant": "org_unavailable" if "tenancy-on" in name else "not-applicable",
                "legacy-plugin": "ok:seed-user-legacy" if "legacy-plugin" in name else "not-applicable",
            }
            for login, expected in required_logins.items():
                if logins.get(login) != expected:
                    raise ValueError(f"{prefix} baseline login {login} = {logins.get(login)!r}, want {expected!r}")
        credentials = probes.get("credentials")
        if not isinstance(credentials, dict):
            raise ValueError(f"{prefix} baseline credentials are malformed")
        credential_expected = {
            "session-valid": "ok:seed-user-admin",
            "pat-valid": "ok:seed-user-admin",
            "session-expired": "denied",
            "session-disabled": "denied",
            "session-revoked": "denied",
            "session-missing": "denied",
            "pat-expired": "denied",
            "pat-disabled": "denied",
            "pat-revoked": "denied",
        }
        for credential, expected in credential_expected.items():
            actual = "auth-disabled" if mode == "disabled" else expected
            if credentials.get(credential) != actual:
                raise ValueError(f"{prefix} baseline credential {credential} = {credentials.get(credential)!r}, want {actual!r}")
        links = probes.get("identity_links")
        if not isinstance(links, dict) or links.get("legacy-subject") != "ok:seed-user-legacy":
            raise ValueError(f"{prefix} baseline legacy identity link is missing")
        roles = probes.get("roles")
        if not isinstance(roles, list) or not any(item.startswith("seed-user-admin|admin|active|") for item in roles if isinstance(item, str)):
            raise ValueError(f"{prefix} baseline admin role is missing")
        for field in ("manual_grants", "workspace_access"):
            values = probes.get(field)
            if not isinstance(values, list) or not values:
                raise ValueError(f"{prefix} baseline {field} is empty or malformed")
        providers = probes.get("sso_providers")
        if "legacy-plugin" in name and (not isinstance(providers, list) or not providers):
            raise ValueError(f"{prefix} baseline legacy provider is missing")
        if providers is not None and not isinstance(providers, list):
            raise ValueError(f"{prefix} baseline provider list is malformed")

        checkpoints = cell["checkpoints"]
        baseline_probe = checkpoints["baseline"].get("probe_digest")
        if not isinstance(baseline_probe, str) or not re.fullmatch(r"[0-9a-f]{64}", baseline_probe):
            raise ValueError(f"{prefix} baseline probe digest is invalid")
        if baseline_probe != go_json_digest(probes):
            raise ValueError(f"{prefix} baseline probe digest does not match the recorded probe data")
        retry_effects = cell.get("retry_effects")
        if retry_effects != expected_retry_effects:
            raise ValueError(f"{prefix} measured retry_effects are missing, duplicated or incorrect")
        for checkpoint in sorted(UPGRADE_ORDER06_CHECKPOINTS):
            check = checkpoints[checkpoint]
            checkpoint_prefix = f"{prefix} checkpoint {checkpoint}"
            if not isinstance(check, dict):
                raise ValueError(f"{checkpoint_prefix} is malformed")
            if check.get("match_baseline") is not UPGRADE_ORDER06_MATCH_BASELINE[checkpoint]:
                raise ValueError(f"{checkpoint_prefix} match_baseline is incorrect")
            role = UPGRADE_ORDER06_BUILD_REVISIONS.get(checkpoint, "candidate")
            expected_revision = revisions[role]
            if check.get("revision") != expected_revision or check.get("schema_version") != revisions[UPGRADE_ORDER06_SCHEMA_MARKERS[checkpoint]]:
                raise ValueError(f"{checkpoint_prefix} has the wrong build or schema marker")
            details = check.get("details")
            if not isinstance(details, dict):
                raise ValueError(f"{checkpoint_prefix} has no details object")
            expected_build = UPGRADE_ORDER06_BUILDS.get(checkpoint, "candidate")
            if details.get("build") != expected_build or details.get("engine") != engine:
                raise ValueError(f"{checkpoint_prefix} build/engine is incorrect")
            provenance_role = "control" if expected_build == "base-control" else expected_build
            build_provenance = provenance[provenance_role]
            if details.get("source_tree") != build_provenance.get("source_tree") or details.get("binary_sha256") != build_provenance.get("binary_sha256"):
                raise ValueError(f"{checkpoint_prefix} is not bound to its recorded build source and binary")
            if details.get("editor_overlay_sha256") != provenance["editor_overlay_sha256"]:
                raise ValueError(f"{checkpoint_prefix} is not bound to the reviewed editor overlay")
            if details.get("build_overlay_sha256") != order06_inputs[provenance_role].get("build_overlay_sha256"):
                raise ValueError(f"{checkpoint_prefix} is not bound to its independently hashed build overlay")
            if expected_build == "prior" and details.get("prior_source_digest") != ORDER06_PRIOR_SOURCE_DIGEST:
                raise ValueError(f"{checkpoint_prefix} is not bound to the pinned prior source digest")
            expected_probe = baseline_probe if checkpoint in UPGRADE_ORDER06_PROBE_CHECKPOINTS else ""
            if check.get("probe_digest") != expected_probe:
                raise ValueError(f"{checkpoint_prefix} probe digest is incorrect")
            if expected_probe and not re.fullmatch(r"[0-9a-f]{64}", expected_probe):
                raise ValueError(f"{checkpoint_prefix} probe digest is invalid")
            if not isinstance(check.get("table_count"), int) or isinstance(check.get("table_count"), bool) or check["table_count"] <= 0:
                raise ValueError(f"{checkpoint_prefix} has no table count")
            for field in ("table_digest", "file_digest"):
                if not isinstance(check.get(field), str) or not re.fullmatch(r"[0-9a-f]{64}", check[field]):
                    raise ValueError(f"{checkpoint_prefix} has invalid {field}")
            if checkpoint.startswith("base-control"):
                count = {"base-control": "1", "base-control-restart-1": "2", "base-control-restart-2": "3"}[checkpoint]
                if details.get("schema_delta") != "0" or details.get("matched_startups") != count:
                    raise ValueError(f"{checkpoint_prefix} does not prove zero-delta matched control startup")
            if checkpoint == "matched-prior-restore":
                if details.get("matched_startups") != "2" or "strict prior snapshot" not in details.get("comparison", ""):
                    raise ValueError(f"{checkpoint_prefix} does not prove a matched prior restore")
                prior_reference_count = details.get("prior_reference_table_count")
                if not isinstance(prior_reference_count, str) or not re.fullmatch(r"[1-9][0-9]*", prior_reference_count):
                    raise ValueError(f"{checkpoint_prefix} has an invalid matched prior reference table count")
                prior_reference_fields = {
                    "prior_reference_table_count": "table_count",
                    "prior_reference_table_digest": "table_digest",
                    "prior_reference_file_digest": "file_digest",
                }
                for reference_field, check_field in prior_reference_fields.items():
                    expected_reference = str(check.get(check_field))
                    if details.get(reference_field) != expected_reference:
                        raise ValueError(f"{checkpoint_prefix} matched prior reference {check_field} differs")

            expected_details: dict[str, str] = {}
            if checkpoint in {"upgrade", "restart-1", "restart-2"}:
                expected_details.update({
                    "auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2",
                    "sso_mode": "legacy", "oidc_plugin_installed": "false",
                })
            if checkpoint in {"upgrade-installed", "restart-1-installed", "restart-2-installed"}:
                expected_details.update({
                    "auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2",
                    "sso_mode": "legacy", "oidc_plugin_installed": "true",
                    "oidc_approval_ledger_empty": "true", "oidc_archive_bytes": str(ORDER06_ARCHIVE_BYTES),
                    "oidc_archive_sha256": ORDER06_ARCHIVE_DIGEST,
                    "oidc_package_tree": ORDER06_PACKAGE_TREE,
                })
            if checkpoint == "unsupported-opt-in":
                expected_details.update({
                    "auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2",
                    "legacy_login_unchanged": "true", "declared_v2_files": "1",
                })
            if checkpoint == "auth-interrupt-before-commit":
                expected_details.update({"failure": "SSO schema version constraint", "auth_sso_schema_version": "2", "outer_version": prior})
            if checkpoint in {"auth-interrupt-retry-1", "auth-interrupt-retry-2"}:
                expected_details.update({"auth_sso_schema_version": "3", "outer_version": prior})
            if checkpoint == "auth-interrupt-retry-2":
                expected_details["duplicate_rows"] = "0"
            if checkpoint == "auth-interrupt-after-commit-before-version-ack":
                expected_details.update({"auth_sso_schema_version": "3", "outer_version": prior, "table_present": "true"})
            if checkpoint in {"auth-post-commit-retry-1", "auth-post-commit-retry-2"}:
                expected_details.update({
                    "auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2",
                    "outer_version": candidate, "duplicate_rows": "0",
                })
            if checkpoint in expected_retry_effects:
                marker_rows = str(expected_retry_effects[checkpoint])
                expected_details.update({
                    "auth_sso_v3_marker_rows": marker_rows,
                    "retry_origin": "isolated-pre-order05-auth-expansion-copy",
                })
            for key, expected_value in expected_details.items():
                if details.get(key) != expected_value:
                    raise ValueError(f"{checkpoint_prefix} {key} = {details.get(key)!r}, want {expected_value!r}")

        for absent_name, installed_name in (
            ("upgrade", "upgrade-installed"),
            ("restart-1", "restart-1-installed"),
            ("restart-2", "restart-2-installed"),
        ):
            absent = checkpoints[absent_name]
            installed = checkpoints[installed_name]
            if absent["table_count"] != installed["table_count"] or absent["table_digest"] != installed["table_digest"]:
                raise ValueError(f"{prefix} {absent_name} table state changed after package installation")
            if absent["probe_digest"] != installed["probe_digest"]:
                raise ValueError(f"{prefix} {absent_name} probes changed after package installation")
            if absent["file_digest"] == installed["file_digest"]:
                raise ValueError(f"{prefix} {absent_name} did not record package installation files")
        restore = checkpoints["matched-prior-restore"]
        matched_prior = checkpoints["base-control"]
        for field in ("table_count", "table_digest", "file_digest"):
            if restore[field] != matched_prior[field]:
                raise ValueError(f"{prefix} matched prior restore {field} differs from its matching prior checkpoint")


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
UPGRADE_NEGATIVE_ORDER06_COMPARATOR = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06"
UPGRADE_NEGATIVE_ORDER06_CASES = (
    "valid", "missing-archive", "altered-archive", "wrong-source", "missing-install", "wrong-installed-binary",
    "missing-checkpoint", "missing-cell", "wrong-engine", "wrong-prior", "wrong-control", "wrong-candidate",
    "wrong-overlay", "control-difference", "candidate-control-difference", "auth-marker-value", "orgunit-marker-value", "mode-changed",
    "existing-row-changed", "extra-install-row", "unexpected-table", "file-change", "setup-changed", "login-changed",
    "cookie-changed", "pat-changed", "link-changed", "manual-grant-changed", "access-changed", "restore-mismatch",
    "duplicate-retry", "missing-retry-effect", "extra-retry-effect",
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


def upgrade_negative_06_tests() -> frozenset[str]:
    names = {
        "TestSSOUpgradeComparatorRejectsUnapprovedDifferences",
        UPGRADE_NEGATIVE_ORDER06_COMPARATOR,
        "TestSSOUpgradeManifestPinsHistoricalRevision",
        "TestSSOUpgradeManifestPinsHistoricalRevision/06",
    }
    names.update(f"{UPGRADE_NEGATIVE_ORDER06_COMPARATOR}/{case}" for case in UPGRADE_NEGATIVE_ORDER06_CASES)
    return frozenset(names)


def verify_access_ui(events: list[dict[str, Any]]) -> None:
    verify_package_results(events, {ACCESS_UI_PACKAGE: access_ui_required_tests()}, "access-ui")


def verify_upgrade_negative_05(events: list[dict[str, Any]]) -> None:
    verify_package_results(
        events, {ACCESS_UI_PACKAGE: upgrade_negative_05_tests()}, "upgrade-negative-05"
    )


def verify_upgrade_negative_06(events: list[dict[str, Any]]) -> None:
    verify_package_results(
        events, {ACCESS_UI_PACKAGE: upgrade_negative_06_tests()}, "upgrade-negative-06"
    )
    comparator = "TestSSOUpgradeComparatorRejectsUnapprovedDifferences"
    order06 = f"{comparator}/order06"
    manifest = "TestSSOUpgradeManifestPinsHistoricalRevision"
    expected_runs = [comparator, order06]
    expected_runs.extend(f"{order06}/{case}" for case in UPGRADE_NEGATIVE_ORDER06_CASES)
    expected_runs.extend((manifest, f"{manifest}/06"))
    expected_terminals = [f"{order06}/{case}" for case in UPGRADE_NEGATIVE_ORDER06_CASES]
    expected_terminals.extend((order06, comparator, f"{manifest}/06", manifest))
    observed_runs = [
        event["Test"] for event in events
        if event.get("Package") == ACCESS_UI_PACKAGE and event.get("Action") == "run"
    ]
    if observed_runs != expected_runs:
        raise ValueError("upgrade-negative-06: run events are missing, duplicated or out of order")
    observed_terminals = [
        event["Test"] for event in events
        if event.get("Package") == ACCESS_UI_PACKAGE
        and event.get("Action") in ("pass", "fail", "skip")
        and isinstance(event.get("Test"), str)
    ]
    if observed_terminals != expected_terminals:
        raise ValueError("upgrade-negative-06: terminal events are missing, duplicated or out of order")
    package_terminals = [
        event["Action"] for event in events
        if event.get("Package") == ACCESS_UI_PACKAGE
        and "Test" not in event and event.get("Action") in ("start", "pass", "fail", "skip")
    ]
    if package_terminals != ["start", "pass"]:
        raise ValueError(f"upgrade-negative-06: package events = {package_terminals!r}, want ['start', 'pass']")
    package_start = next(
        index for index, event in enumerate(events)
        if event.get("Package") == ACCESS_UI_PACKAGE and "Test" not in event and event.get("Action") == "start"
    )
    package_pass = next(
        index for index, event in enumerate(events)
        if event.get("Package") == ACCESS_UI_PACKAGE and "Test" not in event and event.get("Action") == "pass"
    )
    test_event_indexes = [
        index for index, event in enumerate(events)
        if event.get("Package") == ACCESS_UI_PACKAGE and isinstance(event.get("Test"), str)
        and event.get("Action") in ("run", "pass", "fail", "skip")
    ]
    if test_event_indexes and package_start >= min(test_event_indexes):
        raise ValueError("upgrade-negative-06: package start must precede test events")
    if test_event_indexes and package_pass <= max(test_event_indexes):
        raise ValueError("upgrade-negative-06: package pass must follow test events")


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
OIDC_BROWSER_CAPTURES = {
    "desktop": {
        "desktop-empty.png": "fresh-unselected-source",
        "desktop-invalid.png": "required-source-error-with-focus",
        "desktop-saving.png": "held-save-busy-disabled",
        "desktop-saved.png": "reloaded-values-and-mask",
        "desktop-retry.png": "mocked-save-rejection-focused-retry",
        "desktop-suspended.png": "changed-set-suspended-review-action",
        "desktop-reapproved.png": "fresh-approval-sign-in-required",
        "desktop-fresh-signin.png": "anonymous-login-with-provider-start-action",
    },
    "phone": {
        "phone-empty.png": "fresh-unselected-source",
        "phone-invalid.png": "required-source-error-with-focus",
        "phone-saving.png": "held-save-busy-disabled",
        "phone-saved.png": "reloaded-values-and-mask",
        "phone-retry.png": "mocked-save-rejection-focused-retry",
        "phone-suspended.png": "changed-set-suspended-review-action",
        "phone-reapproved.png": "fresh-approval-sign-in-required",
        "phone-fresh-signin.png": "anonymous-login-with-provider-start-action",
    },
}
OIDC_BROWSER_VIEWPORTS = {"desktop": (1440, 900), "phone": (390, 844)}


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


def _read_oidc_browser_report(path: Path, project: str) -> tuple[dict[str, Any], dict[str, Any]]:
    if path.is_symlink() or not path.is_file():
        raise ValueError(f"{project}: Playwright report is not a regular file")
    try:
        report = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as error:
        raise ValueError(f"{project}: invalid Playwright JSON report: {error}") from error
    if not isinstance(report, dict):
        raise ValueError(f"{project}: Playwright JSON report must be an object")
    errors = report.get("errors", [])
    if not isinstance(errors, list) or errors:
        raise ValueError(f"{project}: browser report contains errors")
    tests = _playwright_tests(report)
    if not tests:
        raise ValueError(f"{project}: no browser tests collected")
    if len(tests) != 1:
        raise ValueError(f"{project}: expected exactly one browser test, collected {len(tests)}")
    test = tests[0]
    if test.get("projectName") != project:
        raise ValueError(f"{project}: browser test project = {test.get('projectName')!r}")
    title = str(test.get("title", ""))
    tags = test.get("tags")
    tag_text = " ".join(str(tag) for tag in tags) if isinstance(tags, list) else ""
    if "@sso06-settings" not in title and "@sso06-settings" not in tag_text:
        raise ValueError(f"{project}: browser test {title!r} is missing @sso06-settings")
    if test.get("status") not in ("expected", "passed"):
        raise ValueError(f"{project}: @sso06-settings status = {test.get('status')!r}")
    results = test.get("results")
    if not isinstance(results, list) or len(results) != 1:
        raise ValueError(f"{project}: @sso06-settings must have exactly one first-attempt result")
    result = results[0]
    if not isinstance(result, dict) or result.get("retry") != 0:
        raise ValueError(f"{project}: @sso06-settings did not pass on the first attempt")
    if result.get("status") != "passed":
        raise ValueError(f"{project}: @sso06-settings result status = {result.get('status')!r}")
    for owner in (test, result):
        nested_errors = owner.get("errors", [])
        if not isinstance(nested_errors, list) or nested_errors or owner.get("error"):
            raise ValueError(f"{project}: @sso06-settings contains test errors")
    return report, test


def _decode_oidc_png(path: Path, layout: str) -> tuple[str, str, int, int]:
    try:
        data = path.read_bytes()
    except OSError as error:
        raise ValueError(f"invalid PNG capture {layout}/{path.name}: {error}") from error
    if not data:
        raise ValueError(f"empty PNG capture {layout}/{path.name}")
    signature = b"\x89PNG\r\n\x1a\n"
    if not data.startswith(signature):
        raise ValueError(f"invalid PNG capture {layout}/{path.name}: bad signature")
    cursor = len(signature)
    header: bytes | None = None
    image_chunks: list[bytes] = []
    saw_end = False
    while cursor < len(data):
        if cursor + 12 > len(data):
            raise ValueError(f"invalid PNG capture {layout}/{path.name}: truncated chunk")
        length = struct.unpack_from(">I", data, cursor)[0]
        cursor += 4
        chunk_type = data[cursor : cursor + 4]
        cursor += 4
        end = cursor + length
        if end + 4 > len(data):
            raise ValueError(f"invalid PNG capture {layout}/{path.name}: truncated chunk data")
        chunk_data = data[cursor:end]
        recorded_crc = struct.unpack_from(">I", data, end)[0]
        if zlib.crc32(chunk_type + chunk_data) != recorded_crc:
            raise ValueError(f"invalid PNG capture {layout}/{path.name}: bad chunk checksum")
        cursor = end + 4
        if chunk_type == b"IHDR":
            if header is not None or len(chunk_data) != 13 or cursor != 33:
                raise ValueError(f"invalid PNG capture {layout}/{path.name}: malformed header")
            header = chunk_data
        elif chunk_type == b"IDAT":
            image_chunks.append(chunk_data)
        elif chunk_type == b"IEND":
            if chunk_data or cursor != len(data):
                raise ValueError(f"invalid PNG capture {layout}/{path.name}: malformed end")
            saw_end = True
            break
        elif chunk_type and chunk_type[0] & 0x20 == 0:
            raise ValueError(f"invalid PNG capture {layout}/{path.name}: unsupported critical chunk")
    if header is None or not image_chunks or not saw_end:
        raise ValueError(f"invalid PNG capture {layout}/{path.name}: incomplete PNG")
    width, height, bit_depth, color_type, compression, filtering, interlace = struct.unpack(">IIBBBBB", header)
    expected_width, expected_height = OIDC_BROWSER_VIEWPORTS[layout]
    if (width, height) != (expected_width, expected_height):
        raise ValueError(
            f"{layout}/{path.name} dimensions = {width}x{height}, want {expected_width}x{expected_height}"
        )
    if bit_depth != 8 or color_type not in (2, 6) or compression != 0 or filtering != 0 or interlace != 0:
        raise ValueError(f"invalid PNG capture {layout}/{path.name}: unsupported pixel format")
    channels = 3 if color_type == 2 else 4
    row_bytes = width * channels
    decoded_size = height * (row_bytes + 1)
    try:
        decompressor = zlib.decompressobj()
        decoded = decompressor.decompress(b"".join(image_chunks), decoded_size + 1)
        if len(decoded) > decoded_size or decompressor.unconsumed_tail:
            raise ValueError(f"invalid PNG capture {layout}/{path.name}: decoded size exceeds the viewport")
        decoded += decompressor.flush()
    except zlib.error as error:
        raise ValueError(f"invalid PNG capture {layout}/{path.name}: image data cannot be decoded") from error
    if not decompressor.eof or decompressor.unused_data or decompressor.unconsumed_tail:
        raise ValueError(f"invalid PNG capture {layout}/{path.name}: incomplete image stream")
    if len(decoded) != height * (row_bytes + 1):
        raise ValueError(f"invalid PNG capture {layout}/{path.name}: decoded size mismatch")

    pixel_hash = hashlib.sha256()
    pixel_hash.update(struct.pack(">II", width, height))
    previous = bytearray(row_bytes)
    first_pixel: bytes | None = None
    varied = False
    position = 0
    for _ in range(height):
        filter_kind = decoded[position]
        position += 1
        row = bytearray(decoded[position : position + row_bytes])
        position += row_bytes
        if filter_kind > 4:
            raise ValueError(f"invalid PNG capture {layout}/{path.name}: unknown row filter")
        if filter_kind:
            for index, value in enumerate(row):
                left = row[index - channels] if index >= channels else 0
                above = previous[index]
                upper_left = previous[index - channels] if index >= channels else 0
                if filter_kind == 1:
                    value += left
                elif filter_kind == 2:
                    value += above
                elif filter_kind == 3:
                    value += (left + above) // 2
                elif filter_kind == 4:
                    predictor = left + above - upper_left
                    left_distance = abs(predictor - left)
                    above_distance = abs(predictor - above)
                    upper_left_distance = abs(predictor - upper_left)
                    if left_distance <= above_distance and left_distance <= upper_left_distance:
                        value += left
                    elif above_distance <= upper_left_distance:
                        value += above
                    else:
                        value += upper_left
                row[index] = value & 0xFF
        if color_type == 6:
            pixels = row
        else:
            pixels = bytearray()
            for index in range(0, row_bytes, 3):
                pixels.extend(row[index : index + 3])
                pixels.append(255)
        pixel_hash.update(pixels)
        if first_pixel is None:
            first_pixel = bytes(pixels[:4])
        elif not varied and pixels != first_pixel * width:
            varied = True
        previous = row
    if not varied:
        raise ValueError(f"blank PNG capture {layout}/{path.name}")
    return hashlib.sha256(data).hexdigest(), pixel_hash.hexdigest(), width, height


def _oidc_capture_files(root: Path, layout: str) -> dict[str, Path]:
    output = root / layout
    if output.is_symlink() or not output.is_dir():
        raise ValueError(f"invalid capture root {layout}: expected a real directory")
    files: list[Path] = []
    pending = [output]
    while pending:
        directory = pending.pop()
        try:
            with os.scandir(directory) as scan:
                entries = list(scan)
        except OSError as error:
            raise ValueError(f"cannot scan capture root {layout}: {error}") from error
        for entry in entries:
            path = Path(entry.path)
            if entry.name.startswith("."):
                raise ValueError(f"hidden path in {layout} captures: {path.relative_to(root)}")
            if entry.is_symlink():
                raise ValueError(f"symlink component in {layout} captures: {path.relative_to(root)}")
            if entry.is_dir(follow_symlinks=False):
                pending.append(path)
            elif entry.is_file(follow_symlinks=False):
                files.append(path)
            else:
                raise ValueError(f"invalid capture entry in {layout}: {path.relative_to(root)}")
    expected_names = set(OIDC_BROWSER_CAPTURES[layout])
    by_name: dict[str, list[Path]] = {}
    for path in files:
        by_name.setdefault(path.name, []).append(path)
    missing = sorted(expected_names - set(by_name))
    if missing:
        raise ValueError(f"missing required capture {layout}/{missing[0]}")
    duplicates = sorted(name for name, matches in by_name.items() if len(matches) != 1)
    if duplicates:
        raise ValueError(f"duplicate required capture {layout}/{duplicates[0]}")
    unexpected = sorted(set(by_name) - expected_names)
    if unexpected:
        raise ValueError(f"unexpected image in {layout} captures: {unexpected}")
    return {name: by_name[name][0] for name in sorted(expected_names)}


def verify_oidc_browser(desktop: Path, phone: Path, capture_map: Path) -> None:
    if capture_map.name != "capture-map.json":
        raise ValueError("oidc-browser capture map must be named capture-map.json")
    reports = {"desktop": (desktop, "auth"), "phone": (phone, "mobile-chrome")}
    report_info: dict[str, tuple[Path, dict[str, Any], dict[str, Any], str]] = {}
    for layout, (path, project) in reports.items():
        report, test = _read_oidc_browser_report(path, project)
        report_info[layout] = (path, report, test, hashlib.sha256(path.read_bytes()).hexdigest())
    if desktop.parent != phone.parent or desktop.parent != capture_map.parent:
        raise ValueError("oidc-browser reports and capture map must share one evidence root")
    root = desktop.parent
    if root.is_symlink() or capture_map.is_symlink():
        raise ValueError("oidc-browser evidence root and capture map cannot use symlinks")

    captures: list[dict[str, Any]] = []
    pixel_digests: set[str] = set()
    for layout in ("desktop", "phone"):
        report_path, _, test, _ = report_info[layout]
        capture_files = _oidc_capture_files(root, layout)
        for name, state in OIDC_BROWSER_CAPTURES[layout].items():
            path = capture_files[name]
            raw_digest, pixel_digest, width, height = _decode_oidc_png(path, layout)
            if pixel_digest in pixel_digests:
                raise ValueError(f"duplicate pixel content in OIDC browser captures: {layout}/{name}")
            pixel_digests.add(pixel_digest)
            captures.append({
                "height": height,
                "path": path.relative_to(root).as_posix(),
                "pixel_sha256": pixel_digest,
                "project": reports[layout][1],
                "report": report_path.relative_to(root).as_posix(),
                "sha256": raw_digest,
                "state": state,
                "test": test["title"],
                "width": width,
            })

    manifest = {
        "captures": captures,
        "reports": [
            {
                "path": path.relative_to(root).as_posix(),
                "project": reports[layout][1],
                "sha256": report_info[layout][3],
                "test": report_info[layout][2]["title"],
            }
            for layout, (path, _) in reports.items()
        ],
        "version": 1,
    }
    try:
        capture_map.write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    except OSError as error:
        raise ValueError(f"cannot write OIDC capture map: {error}") from error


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
    if args.kind == "oidc-browser":
        if args.desktop is None or args.phone is None or args.capture_map is None:
            raise ValueError("oidc-browser verification requires --desktop, --phone and --capture-map")
        verify_oidc_browser(args.desktop, args.phone, args.capture_map)
        print("oidc-browser: exact projects passed on the first attempt and 16 captures were decoded and mapped")
        return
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
        order06_inputs = None
        order06_cells = UPGRADE_CELLS
        if args.order == "06":
            if any(value is None for value in (
                args.checkout, args.evidence_dir, args.editor_overlay, args.candidate_overlay,
            )):
                raise ValueError(
                    "Order 06 upgrade verification requires checkout, evidence directory and overlay files"
                )
            if args.cell is not None:
                order06_cells = (args.cell,)
            verify_upgrade_order06_events(events, order06_cells)
            order06_inputs = collect_order06_build_inputs(
                args.checkout, args.evidence_dir, args.editor_overlay, args.candidate_overlay,
                args.prior, args.candidate,
            )
        else:
            if args.cell is not None:
                raise ValueError("--cell is only supported with Order 06 upgrade verification")
            expected = ("TestSSOUpgradeCompatibility",) + tuple(
                f"TestSSOUpgradeCompatibility/{name}" for name in UPGRADE_CELLS
            )
            verify_exact_selectors(events, expected, "upgrade matrix")
        verify_upgrade_report(
            args.report, args.order, args.prior, args.candidate, args.postgres_major, order06_inputs, order06_cells,
        )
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
    elif args.kind == "oidc":
        verify_oidc_06(events)
    elif args.kind == "oidc-offline":
        verify_oidc_06_offline(events)
    elif args.kind == "refresh":
        verify_refresh(events)
    elif args.kind == "access-ui":
        verify_access_ui(events)
    elif args.kind == "upgrade-negative-05":
        verify_upgrade_negative_05(events)
    elif args.kind == "upgrade-negative-06":
        verify_upgrade_negative_06(events)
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
            "oidc",
            "oidc-offline",
            "refresh",
            "access-ui",
            "upgrade-negative-05",
            "upgrade-negative-06",
            "access-ui-browser",
            "oidc-browser",
        ),
    )
    verify.add_argument("--jsonl", type=Path)
    verify.add_argument("--report", type=Path)
    verify.add_argument("--order", choices=("01", "02", "03", "04", "05", "06"))
    verify.add_argument("--prior")
    verify.add_argument("--candidate")
    verify.add_argument("--postgres-major", choices=("16", "18"))
    verify.add_argument("--cell", choices=UPGRADE_CELLS)
    verify.add_argument("--checkout")
    verify.add_argument("--evidence-dir", type=Path)
    verify.add_argument("--editor-overlay", type=Path)
    verify.add_argument("--candidate-overlay", type=Path)
    verify.add_argument("--recorded-head")
    verify.add_argument("--desktop", type=Path)
    verify.add_argument("--phone", type=Path)
    verify.add_argument("--capture-map", type=Path)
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
        if args.cell is not None and not (args.kind == "upgrade" and args.order == "06"):
            parser.error("--cell is only supported with Order 06 upgrade verification")
        if args.kind == "upgrade" and any(value is None for value in (args.report, args.order, args.prior, args.candidate)):
            parser.error("upgrade verification requires --report, --order, --prior and --candidate")
        if args.kind == "upgrade" and args.order == "06" and args.postgres_major is None and (
            args.cell is None or args.cell.startswith("postgres/")
        ):
            parser.error("order 06 upgrade verification requires --postgres-major 16 or 18")
        elif args.kind == "managed-slot-06" and any(
            value is None for value in (args.candidate, args.checkout, args.recorded_head)
        ):
            parser.error("managed-slot-06 verification requires --candidate, --checkout and --recorded-head")
        elif args.kind == "access-ui-browser":
            if args.desktop is None or args.phone is None:
                parser.error("access-ui-browser verification requires --desktop and --phone")
        elif args.kind == "oidc-browser":
            if any(value is None for value in (args.desktop, args.phone, args.capture_map)):
                parser.error("oidc-browser verification requires --desktop, --phone and --capture-map")
        elif args.jsonl is None:
            parser.error(f"{args.kind} verification requires --jsonl")
        verify_command(args)
        return 0
    except (OSError, ValueError, json.JSONDecodeError) as error:
        print(f"SSO verification failed: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
