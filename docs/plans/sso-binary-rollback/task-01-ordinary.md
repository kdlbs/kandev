---
id: "01-ordinary"
specification_version: 1
title: "Ordinary startup and access"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-ROLLBACK-001
  - REQ-AUTH-ROLLBACK-002
acceptance_criteria:
  - AC-AUTH-ROLLBACK-001.1
  - AC-AUTH-ROLLBACK-001.2
  - AC-AUTH-ROLLBACK-001.3
  - AC-AUTH-ROLLBACK-002.2
  - AC-AUTH-ROLLBACK-002.3
system_design:
  - ../../specs/auth/system-design/sso-binary-rollback.md
---

# Task 01: Ordinary startup and access

## Summary

Keep ordinary storage compatible and serve manual access safely. Deny unprepared controls.

## In scope

Before production edits, introduce the local process probe described in 03. Run against an unmodified production build of 2d07ee808dc921f337e3140f275a9f67c0155d0a and the verified release. Retain the failing trace separately from green evidence. The baseline case asserts the exact expected third-start rejection and fails on any other failure or unexpected success. Disable this historical expectation outside the pinned baseline probe. Order 03 owns the final positive run.

After parent coordination own the ordinary profiles for Team SSO 01–05, pinned prior fixtures, startup runners, Go marker comparisons and corresponding strict report expectations and negative tests. Require missing-to-v1 only for absent structures, 1/1 unchanged for 04 and 2/2 unchanged for 05. No coverage delta on ordinary 05. Preserve the outer revision checks and unchanged prior/control evidence. Keep active-only auth and grant fixtures isolated. Provide the parent with unchanged-marker expectations for inactive 06. No 06 branch edits.

Separate version profiles and gate every path in the design. Keep prepared fixtures explicit. Do not publish this intermediate order before forward recovery is available.

## Out of scope

Activation, deployment, external adapter work and uncoordinated edits to shared Team SSO contracts.

## Acceptance criteria

1. Capture the baseline failure, then prove startup and retry preserve each supported legacy shape and deny active production mode.
2. Manual access and cleanup succeed with strict denial controls.
3. Unprepared control requests leave no changes.

## ASCII UI preview

UI-01. Settings on desktop and phone, eligible local operator in legacy mode.
Reuse existing layouts, labels and focus behavior. No new preparation control.

```text
Unprepared                     Prepared
Settings                       Settings > Single sign-on
  Security                       [Create draft]
  (no SSO entry)                 Policy  [Save draft]
Direct link > Access denied      Reload > Draft (disabled)
  [Back to settings]             Failed save > Error + edits
```

Phone uses the existing settings list then a single scrolling page with wrapped fields and a reachable back action. Desktop retains its sidebar. Never flash the editor on denied or loading states.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/auth/httpapi/sso_browser_test.go",
    "apps/backend/internal/auth/service_sso_authority_mutation_test.go",
    "apps/backend/internal/auth/service_sso_database_lifecycle_test.go",
    "apps/backend/internal/auth/service_sso_link_authority_test.go",
    "apps/backend/internal/auth/service_sso_login_generation_test.go",
    "apps/backend/internal/auth/service_sso_policy_recovery_test.go",
    "apps/backend/internal/auth/service_sso_recovery_test.go",
    "apps/backend/internal/auth/service_sso_v2_test.go",
    "apps/backend/internal/auth/service_test.go",
    "apps/backend/internal/auth/store/sso_attempts_test.go",
    "apps/backend/internal/auth/store/store.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/boot_state_sso_active_test.go",
    "apps/backend/internal/backendapp/orgunits.go",
    "apps/backend/internal/backendapp/sso_account_lifecycle_test.go",
    "apps/backend/internal/backendapp/sso_refresh_test.go",
    "apps/backend/internal/backendapp/sso_unit_grants_test.go",
    "apps/backend/internal/orgunit/sso_grants_projection_test.go",
    "apps/backend/internal/auth/store/sso_schema_validation.go",
    "apps/backend/internal/db/schema.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/db/schema_checks.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/backendapp/sso_upgrade_prepared_test.go",
    "apps/web/e2e/fixtures/team-sso.ts",
    "apps/web/lib/api/domains/org-units-api.ts",
    "apps/backend/internal/orgunit/sso_grants_checks_test.go",
    "apps/backend/internal/auth/httpapi/sso_control_test.go",
    "apps/backend/internal/auth/service_sso_controls_test.go",
    "apps/backend/internal/backendapp/sso_binary_process_test.go",
    "apps/web/e2e/tests/auth/team-sso.spec.ts",
    "apps/web/e2e/tests/auth/mobile-team-sso.spec.ts",
    "apps/backend/internal/backendapp/sso_access_ui_browser_fixture_test.go",
    "apps/web/components/settings/sso/sso-settings.tsx",
    "apps/backend/internal/auth/store/sso_schema.go",
    "apps/backend/internal/orgunit/sso_grants_schema.go",
    "apps/backend/internal/orgunit/sso_grants_checks.go",
    "apps/backend/internal/auth/store/sso_schema_test.go",
    "apps/backend/internal/orgunit/sso_grants_test.go",
    "apps/backend/internal/auth/service_sso_access.go",
    "apps/backend/internal/auth/offline_recovery.go",
    "apps/backend/internal/auth/service_sso_controls.go",
    "apps/backend/internal/auth/service_sso_cleanup.go",
    "apps/backend/internal/auth/service_sso_refresh.go",
    "apps/backend/internal/auth/store/sso_links.go",
    "apps/backend/internal/auth/store/sso_bindings.go",
    "apps/backend/internal/auth/store/sso_attempts.go",
    "apps/backend/internal/auth/store/sso_refresh.go",
    "apps/backend/internal/orgunit/sso_grants.go",
    "apps/backend/internal/orgunit/unit_member_access.go",
    "apps/backend/internal/orgunit/sso_rule_targets.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_ordinary_profiles_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_legacy_test.go",
    "apps/backend/internal/auth/state.go",
    "apps/backend/internal/org/service.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/backendapp/auth_test.go",
    "apps/backend/internal/backendapp/sso_binary_rollback_test.go",
    "apps/web/e2e/fixtures/upgrade-backend.ts",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order02_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order03_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order05_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order05_runner_test.go",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_test_results_test.py"
  ],
  "scenarios": [
    {
      "id": "startup",
      "ac": [
        "AC-AUTH-ROLLBACK-001.1"
      ],
      "setup": "SQLite and PostgreSQL 16, fresh and populated legacy across auth off without tenancy and local or old plugin with tenancy off/on. Include inactive adapter.",
      "action": "Boot, interrupt between stores, retry twice. Exercise setup, password, invite, session expiry, PAT rotation on a second token, offline local password recovery, old plugin callback, inactive install, config and removal.",
      "expected": "Compare schema, mode, principal, credentials, settings, links and session snapshots. Only v1 additions and intended writes occur. A required index on another table fails before auth store replay or preparation writes. Recovery commits the audit, password and account revocations together on ordinary and prepared profiles. An audit failure rolls back all three. Old plugin still signs in and inactive adapter provides no login.",
      "check": "TestOfflineRecoveryRotatesOnlySelectedLocalAuthority, TestOfflineRecoveryAuditFailureRollsBackCredentialAndRevocations, TestOrdinarySSOStartupPreservesSupportedAuthVersions, TestOrdinarySSOStartupRejectsCoverageVersionMismatches, TestSSOSchemaRejectsMisplacedIndex, TestSSOLegacyPluginProcess, and TestSSOUpgradeCompatibility",
      "owner": "01-ordinary",
      "surfaces": []
    },
    {
      "id": "access",
      "ac": [
        "AC-AUTH-ROLLBACK-001.2"
      ],
      "setup": "SQLite and PostgreSQL 16, fresh and populated legacy across auth off without tenancy and local or old plugin with tenancy off/on. Include inactive adapter. Seed manual parent, child, foreign tenant, retained inactive grant and empty unit.",
      "action": "Read workspace detail, list, assignment, event audiences and member sources. Edit manual grants and disable a user. Delete free and referenced units and tenants, interrupt and retry cleanup.",
      "expected": "Exact effective roles agree. No managed or foreign reach. Retained grant blocks before effects. Free cleanup converges without missing SQL or orphan rows.",
      "check": "TestSSOUnitGrantWorkspaceAccess and TestSSOGrantSources",
      "owner": "01-ordinary",
      "surfaces": []
    },
    {
      "id": "controls",
      "ac": [
        "AC-AUTH-ROLLBACK-002.3"
      ],
      "setup": "SQLite and PostgreSQL 16, fresh and populated legacy across auth off without tenancy and local or old plugin with tenancy off/on. Include inactive adapter. Local operator session and stale client. Repeat on valid legacy 2/2.",
      "action": "Inspect boot capability, open direct settings and submit draft and policy calls with valid proof.",
      "expected": "Admin capability false, denied page and API, zero adapter calls, sequence allocations, audit or draft writes. Legacy discovery unchanged.",
      "check": "TestSSOControlsStayDeniedUntilPrepared and @rollback-unprepared",
      "owner": "01-ordinary",
      "surfaces": [
        "desktop/denied",
        "phone/denied"
      ]
    },
    {
      "id": "baseline",
      "ac": [
        "AC-AUTH-ROLLBACK-001.3"
      ],
      "setup": "Pinned main production binary plus original release on both engines, same seed protocol as 03.",
      "action": "Run release, main and same release with the original credentials before any fix.",
      "expected": "Release and main succeed then return fails in required auth on unsupported SSO schema version 3. Record both hashes, 3/2 pair and redacted stderr per engine. No unrelated failure qualifies.",
      "check": "TestSSOBinaryRollbackBaseline",
      "owner": "01-ordinary",
      "surfaces": []
    },
    {
      "id": "expanded",
      "ac": [
        "AC-AUTH-ROLLBACK-002.2",
        "AC-AUTH-ROLLBACK-001.2",
        "AC-AUTH-ROLLBACK-002.3"
      ],
      "setup": "Populated #6084 legacy 2/2 and pinned main legacy 3/2 on both engines, local and plugin auth with both tenancy modes and auth off. Seed retained target-only references and an existing disabled draft on 3/2.",
      "action": "Boot candidate twice without maintenance. Reuse cookie and PAT, perform legacy login, edit manual roles and user data, inspect member access and attempt deletion of free and referenced tenants and units. Probe staging. Repeat production boot with active, unknown mode, missing coverage on 3/2 and extra coverage on 2/2.",
      "expected": "No automatic schema change, setup or reauthentication. Writes survive. Target-only deletion stays blocked, free deletion works. Only eligible 3/2 operators see drafts. Every invalid production boot fails before serving with unchanged SSO data, including active 3/2 with auth off.",
      "check": "TestSSOUpgradeCompatibility and TestProductionSSOModeAcceptsLegacyAndRefusesActive",
      "owner": "01-ordinary",
      "surfaces": []
    }
  ]
}
```

## Verification

Run this first on the pinned base with only the test probe added. Use absolute release paths, trusted checksums and disposable PostgreSQL. Keep its artifacts outside the candidate run.

```bash
set -euo pipefail
test "$(git rev-parse HEAD)" = 2d07ee808dc921f337e3140f275a9f67c0155d0a
test -n "$KANDEV_TEST_POSTGRES_DSN"
test -x "$KANDEV_RELEASE_BIN"
printf '%s  %s\n' "$KANDEV_RELEASE_SHA256" "$KANDEV_RELEASE_BIN" | sha256sum -c -
(cd apps && pnpm install --frozen-lockfile)
make -C apps/backend build-dev
make build-web-e2e
export KANDEV_CANDIDATE_BIN="$PWD/apps/backend/bin/kandev"
mkdir -p "$HOME/.cache/kdev-control/runs"
KANDEV_SSO_ROLLBACK_EVIDENCE_DIR=$(mktemp -d "$HOME/.cache/kdev-control/runs/sso-rollback-01-XXXXXX")
export KANDEV_SSO_ROLLBACK_EVIDENCE_DIR
(cd apps/backend && KANDEV_RUN_SSO_BINARY_BASELINE=1 go test -trimpath -tags fts5 -count=1 -timeout 30m -v -run '^TestSSOBinaryRollbackBaseline$' ./internal/backendapp)
```

After implementation run the following checks and the shared profile verification in 02 on integrated inputs.

Run from the root with private disposable databases. Require named cases on both engines without skips. Keep per-scenario logs, input hashes and sanitized observations under ~/.cache/kdev-control/runs/. Compare expected outcomes above and retain first failure and retry separately.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
for engine in sqlite postgres; do
  (cd apps/backend && KANDEV_SSO_TEST_ENGINE="$engine" go test -trimpath -tags fts5 -count=1 -v -run '^TestOfflineRecovery' ./internal/auth)
done
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run 'Test(ProductionSSOMode|ValidateSSOStoragePair|SSOSchema|OrdinarySSO|OrdinaryUnit|SSOUnitGrant|SSOGrantSources|SSOControl)' ./internal/backendapp ./internal/auth/store ./internal/orgunit ./internal/auth ./internal/auth/httpapi)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec playwright install chromium)
make -C apps/backend build-dev e2e-plugin-package build-e2e-sso-fixture
make build-web-e2e
(cd apps/web && pnpm e2e:raw --project=auth e2e/tests/auth/team-sso.spec.ts --grep @rollback-unprepared --retries=0)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome e2e/tests/auth/mobile-team-sso.spec.ts --grep @rollback-unprepared --retries=0)
git diff --check
```

## Files likely touched

- `apps/web/e2e/tests/auth/team-sso.spec.ts`
- `apps/web/e2e/tests/auth/mobile-team-sso.spec.ts`
- `apps/backend/internal/backendapp/sso_access_ui_browser_fixture_test.go`
- `apps/web/components/settings/sso/sso-settings.tsx`
- `apps/backend/internal/auth/store/sso_schema.go`
- `apps/backend/internal/orgunit/sso_grants_schema.go`
- `apps/backend/internal/orgunit/sso_grants_checks.go`
- `apps/backend/internal/auth/store/sso_schema_test.go`
- `apps/backend/internal/orgunit/sso_grants_test.go`
- `apps/backend/internal/auth/service_sso_access.go`
- `apps/backend/internal/auth/service_sso_controls.go`
- `apps/backend/internal/auth/service_sso_cleanup.go`
- `apps/backend/internal/auth/service_sso_refresh.go`
- `apps/backend/internal/auth/store/sso_links.go`
- `apps/backend/internal/auth/store/sso_bindings.go`
- `apps/backend/internal/auth/store/sso_attempts.go`
- `apps/backend/internal/auth/store/sso_refresh.go`
- `apps/backend/internal/orgunit/sso_grants.go`
- `apps/backend/internal/orgunit/unit_member_access.go`
- `apps/backend/internal/orgunit/sso_rule_targets.go`
- `apps/backend/internal/backendapp/auth.go`
- `apps/backend/internal/backendapp/sso_binary_rollback_test.go`
- `apps/backend/internal/persistence/requiredstores/catalog.go`
- `apps/backend/internal/backendapp/sso_upgrade_cells_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_control_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_ordinary_profiles_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_legacy_test.go`
- `apps/backend/internal/auth/state.go`
- `apps/backend/internal/org/service.go`
- `apps/backend/internal/orgunit/store.go`
- `apps/backend/internal/backendapp/auth_test.go`
- `apps/backend/internal/backendapp/sso_binary_rollback_test.go`
- `apps/web/e2e/fixtures/upgrade-backend.ts`
- `apps/backend/internal/backendapp/sso_upgrade_harness_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_comparison_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order02_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order03_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order04_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order04_runner_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order05_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order05_runner_test.go`
- `.github/scripts/sso-test-results.py`
- `.github/scripts/sso_test_results_test.py`

## Dependencies

None

## Risks

Even empty joins can abort access. Capture allowed and denied IDs and both viewport screenshots with direct-link recovery. Verify keyboard back navigation and no clipped controls.

## Parallelism

sequential

## Inputs

Use the linked design, the plan's pinned revisions and the scenario inputs above.

## Results

```json
[
  {
    "id": "startup",
    "attempt": 1,
    "verdict": "pass",
    "observed": "The pinned prior and matched controls passed ordinary upgrade, restart and unsupported opt-in on both engines across auth-off, local and legacy login cells.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "9b9e25bf6371528dff8800f99cf83bca86027f0703bb041ab1be9088d600f172",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/service-sqlite.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/service-postgres.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/plugins.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix01-tfkg_43d/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix02-444ru3pu/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix03-52jiwnzq/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix04-icnpko50/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log": "4c31dc30b48b5ea69bbc756493540ea40be6e731b9b3da0595de1e31771f8c8d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/service-sqlite.log": "4d3e3954bca4c1221159ceddf24ba676f09e6cdd1f0ee7bb3ef92944d280d26c",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/service-postgres.log": "598c7b9fcb45de9473f4a9c0201e70217d713a3941fd7c1a222c6764b507ec36",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/plugins.log": "5c5444ae1cb42d5c8371e6981b7e2cdacb30331eaad4813eede9395e189fe8f3",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix01-tfkg_43d/report.json": "5840a8b0649204a21cd358f5aa63ea57a07cc307d4c0eeabc5129b1eff94e472",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix02-444ru3pu/report.json": "113fdc596d47cf0f6ade44baeb1bbb09d06f58eb0216ff12bf0aa16e586ac69e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix03-52jiwnzq/report.json": "ee701b23b802d260fa3f7090deefb0afbb385c669438c3318ade81199ff93b0d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix04-icnpko50/report.json": "2fb92491ddf3cb6cba799c2b5c7a2c9dff53e2759e1d6d5f9f812a8423c32dbf"
    }
  },
  {
    "id": "access",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Manual viewer access stayed effective over retained inactive maintainer rows on 1/1, 2/2 and 3/2. Referenced units and target-only rules blocked deletion. Workspace, audience and tenant checks passed.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "9b9e25bf6371528dff8800f99cf83bca86027f0703bb041ab1be9088d600f172",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/retained.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/conformance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log": "4c31dc30b48b5ea69bbc756493540ea40be6e731b9b3da0595de1e31771f8c8d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/retained.log": "ce48ced1a4b14fb3857c353ab07702f967955c695eec373f99837ce9b4c99c8b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/conformance.log": "d6645581fffd57e66a41c7670d68531626918d39885338780b5c89d54ee38e6b"
    }
  },
  {
    "id": "controls",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Both ordinary profiles denied admin deep links. Binding and draft requests returned 403. Prepared operator checks passed.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "9b9e25bf6371528dff8800f99cf83bca86027f0703bb041ab1be9088d600f172",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log": "4c31dc30b48b5ea69bbc756493540ea40be6e731b9b3da0595de1e31771f8c8d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth.log": "3bb1a88a59b0e75087a96dcbe94f1ae56943fb1d7944b6da8ceaddfd92f6352d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome.log": "0440d27dce1f888c8111cf9a6529237dfb8ed8803f21e4010df2feedf5dbf4a8",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth/auth-team-sso--rollback-un-596da-and-rejects-direct-requests-auth/desktop-denied.png": "3461cf2dc97b89c43a785165124bd43cd915a8dfaaa77eed345db0433746eec6",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome/auth-mobile-team-sso--roll-148de--the-phone-deep-link-denied-mobile-chrome/phone-denied.png": "4360d1b278ec6251fb7238fb725bf65fc806e7fed85f758ae42a67d9308e9731"
    },
    "review": {
      "desktop/denied": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth/auth-team-sso--rollback-un-596da-and-rejects-direct-requests-auth/desktop-denied.png",
        "simplicity": "The restricted page offers a return to settings without a draft editor.",
        "visual": "The heading, explanation and return action fit without clipping. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/denied": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome/auth-mobile-team-sso--roll-148de--the-phone-deep-link-denied-mobile-chrome/phone-denied.png",
        "simplicity": "The restricted page offers a return to settings without a draft editor.",
        "visual": "The heading, explanation and return action fit without clipping. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "baseline",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Before product edits, the third start of official v0.110.0 on both live targets rejected SSO schema version 3 after the pinned main build.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "9b9e25bf6371528dff8800f99cf83bca86027f0703bb041ab1be9088d600f172",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/release-v0.110.0/kandev-linux-x64.tar.gz.sha256"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log": "1ae62a352096316417f3aa23793bfaed0dcdec1a7d378d29b823d34315d27f80",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/release-v0.110.0/kandev-linux-x64.tar.gz.sha256": "86fa442575ffb34f7f0ed7e6ea2d4ee88c865d8d7c44e10f6143bb9fb50876ba"
    }
  },
  {
    "id": "expanded",
    "attempt": 1,
    "verdict": "pass",
    "observed": "The populated 2/2 upgrade stayed at 2/2. Explicit expansion and restart preserved 3/2 legacy access. Active production mode was rejected for each version.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "9b9e25bf6371528dff8800f99cf83bca86027f0703bb041ab1be9088d600f172",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix05-91d73nw_/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log": "4c31dc30b48b5ea69bbc756493540ea40be6e731b9b3da0595de1e31771f8c8d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix05-91d73nw_/report.json": "26f171cf9b6329553b0de532acfec660e25ed87bb7772d355fa8fdf8b194967a"
    }
  },
  {
    "id": "startup",
    "attempt": 2,
    "verdict": "pass",
    "observed": "The pinned prior and matched controls passed ordinary upgrade, restart and unsupported opt-in on both engines across auth-off, local and legacy login cells. Both engines refused misplaced indexes before base DDL or preparation. Password recovery and audit-trigger rollback preserved the profile on 1/1, 2/2 and 3/2.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "6b023d2ab8ae6cc9a52d6a1fe109eb0f7d2f6787e7a8a20601c0b895961847f0",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-sqlite.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-postgres.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-postgres.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-sqlite.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/clean-lint2.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-guard.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/plugins.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix01-jlx2cq7j/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix02-hj_rlmcg/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix03-ncvtzit_/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix04-z_aqbarq/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log": "ea14e9bf51d8487a9aa48b594c6db348fb2e10a16ed595258f36b522d2a7a3a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-sqlite.log": "f5813080c045761ba8b808fe77c236991e3b8e6f60891fd0dbfeeeca1e29080c",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-postgres.log": "5d44474cff9b28373e4b08d83103d791f36e054ce9fd083389268d5fa0a6529d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-postgres.log": "17d4d0294bf59852b668c5eaef45d729b187cc39caf056f18546945ba68767d8",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-sqlite.log": "a378ceec41b8ec6cce9f77198941d4e99ba1c98245632c9033bbb92e07a33b9d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/clean-lint2.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-guard.log": "934d85c40455afe2742a404dfe37f4a810d99762648361b39b12aeba231f1934",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/plugins.log": "5c5444ae1cb42d5c8371e6981b7e2cdacb30331eaad4813eede9395e189fe8f3",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix01-jlx2cq7j/report.json": "8de55546ff029c5b5e4ab099eaf03b68ca3c13a5dd46fa9dc151aebc0073e4db",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix02-hj_rlmcg/report.json": "5e59333114b9e8b149782a99f8719e74e6a441c9d5801dd95b764ff996fed197",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix03-ncvtzit_/report.json": "2f44e2234e68eef7e9bd064fa5fb9fc48dc43e23b5e94acaa6fe5a9acbd07fe8",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix04-z_aqbarq/report.json": "d7837834bc37484fa5f83c1c99b1c82d398dbb5ab4c8bd1af5f41e0f2ebbdaa6"
    },
    "resolution": "Rechecked the auth preflight and local recovery changes with both databases. Retained the original baseline failure and unaffected plugin and conformance evidence."
  },
  {
    "id": "access",
    "attempt": 2,
    "verdict": "pass",
    "observed": "Manual viewer access stayed effective over retained inactive maintainer rows on 1/1, 2/2 and 3/2. Referenced units and target-only rules blocked deletion. Workspace, audience and tenant checks passed.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "6b023d2ab8ae6cc9a52d6a1fe109eb0f7d2f6787e7a8a20601c0b895961847f0",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/retained.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/conformance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log": "ea14e9bf51d8487a9aa48b594c6db348fb2e10a16ed595258f36b522d2a7a3a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/retained.log": "ce48ced1a4b14fb3857c353ab07702f967955c695eec373f99837ce9b4c99c8b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/conformance.log": "d6645581fffd57e66a41c7670d68531626918d39885338780b5c89d54ee38e6b"
    },
    "resolution": "Rechecked the auth preflight and local recovery changes with both databases. Retained the original baseline failure and unaffected plugin and conformance evidence."
  },
  {
    "id": "controls",
    "attempt": 2,
    "verdict": "pass",
    "observed": "Both ordinary profiles denied admin deep links. Binding and draft requests returned 403. Prepared operator checks passed.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "6b023d2ab8ae6cc9a52d6a1fe109eb0f7d2f6787e7a8a20601c0b895961847f0",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log": "ea14e9bf51d8487a9aa48b594c6db348fb2e10a16ed595258f36b522d2a7a3a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth.log": "ef21a006a86ae51f3925b2a461650dcd54b1b39a5aae4fd62cca4ed7dc3c5295",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome.log": "2e54c1949b3ec0bddadd548ca3efdbfcc15fb1c4e64f32881eddfc69d1a2ef3c",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth/auth-team-sso--rollback-un-596da-and-rejects-direct-requests-auth/desktop-denied.png": "3461cf2dc97b89c43a785165124bd43cd915a8dfaaa77eed345db0433746eec6",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome/auth-mobile-team-sso--roll-148de--the-phone-deep-link-denied-mobile-chrome/phone-denied.png": "4360d1b278ec6251fb7238fb725bf65fc806e7fed85f758ae42a67d9308e9731"
    },
    "review": {
      "desktop/denied": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth/auth-team-sso--rollback-un-596da-and-rejects-direct-requests-auth/desktop-denied.png",
        "simplicity": "The restricted page offers a return to settings without a draft editor.",
        "visual": "The heading, explanation and return action fit without clipping. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/denied": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome/auth-mobile-team-sso--roll-148de--the-phone-deep-link-denied-mobile-chrome/phone-denied.png",
        "simplicity": "The restricted page offers a return to settings without a draft editor.",
        "visual": "The heading, explanation and return action fit without clipping. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Rechecked the auth preflight and local recovery changes with both databases. Retained the original baseline failure and unaffected plugin and conformance evidence."
  },
  {
    "id": "baseline",
    "attempt": 2,
    "verdict": "pass",
    "observed": "Before product edits, the third start of official v0.110.0 on both live targets rejected SSO schema version 3 after the pinned main build.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "6b023d2ab8ae6cc9a52d6a1fe109eb0f7d2f6787e7a8a20601c0b895961847f0",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/release-v0.110.0/kandev-linux-x64.tar.gz.sha256"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log": "1ae62a352096316417f3aa23793bfaed0dcdec1a7d378d29b823d34315d27f80",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/release-v0.110.0/kandev-linux-x64.tar.gz.sha256": "86fa442575ffb34f7f0ed7e6ea2d4ee88c865d8d7c44e10f6143bb9fb50876ba"
    },
    "resolution": "Rechecked the auth preflight and local recovery changes with both databases. Retained the original baseline failure and unaffected plugin and conformance evidence."
  },
  {
    "id": "expanded",
    "attempt": 2,
    "verdict": "pass",
    "observed": "The populated 2/2 upgrade stayed at 2/2. Explicit expansion and restart preserved 3/2 legacy access. Active production mode was rejected for each version.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "6b023d2ab8ae6cc9a52d6a1fe109eb0f7d2f6787e7a8a20601c0b895961847f0",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix05-t_sbod9n/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log": "ea14e9bf51d8487a9aa48b594c6db348fb2e10a16ed595258f36b522d2a7a3a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix05-t_sbod9n/report.json": "ef8168e24520e0c779f9ba3526f4cf9f24864a7529924cebb4edfb62c1f69248"
    },
    "resolution": "Rechecked the auth preflight and local recovery changes with both databases. Retained the original baseline failure and unaffected plugin and conformance evidence."
  },
  {
    "id": "startup",
    "attempt": 3,
    "verdict": "pass",
    "observed": "The pinned prior and matched controls passed ordinary upgrade, restart and unsupported opt-in on both engines across auth-off, local and legacy login cells. Both engines refused misplaced indexes. Unit schema validation preserved quoted defaults. Password recovery and audit-trigger rollback preserved the profile on 1/1, 2/2 and 3/2.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "f08771a0aa580e45cd4d89ab2b48b9a4d2247062f8381782bf273cf20aa46dc5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-adjusted.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-sqlite.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-postgres.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-postgres.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-sqlite.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-lint2.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-guard.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/plugins.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix01-chk5_pn4/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix02-rp1iovwu/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix03-gfkvpe6y/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix04-64_ggnd8/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-adjusted.log": "de714a953a297d43ef133846d7ec8df0c1dd6ff5ba7617be2b4c162ddff24def",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-sqlite.log": "f5813080c045761ba8b808fe77c236991e3b8e6f60891fd0dbfeeeca1e29080c",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-postgres.log": "5d44474cff9b28373e4b08d83103d791f36e054ce9fd083389268d5fa0a6529d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-postgres.log": "17d4d0294bf59852b668c5eaef45d729b187cc39caf056f18546945ba68767d8",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-sqlite.log": "a378ceec41b8ec6cce9f77198941d4e99ba1c98245632c9033bbb92e07a33b9d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-lint2.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-guard.log": "934d85c40455afe2742a404dfe37f4a810d99762648361b39b12aeba231f1934",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/plugins.log": "5c5444ae1cb42d5c8371e6981b7e2cdacb30331eaad4813eede9395e189fe8f3",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix01-chk5_pn4/report.json": "8b2958f87b42cf2cde3c9aa19283d8e7bab8d0e2f406b8035ebea3c7302eadcf",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix02-rp1iovwu/report.json": "40d4f02e7267e43b2b2861f98f0591c0f30c6cfc13ac8e9f3d7a097f62f28e2a",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix03-gfkvpe6y/report.json": "d2da8085b5b4759f1f723e1206effe97a296c337927a6cfa3876721340aa4846",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix04-64_ggnd8/report.json": "6312b21fa1b506bfc26972a9e7184d43ef2f4a026d3cd49ffa73be7c2791532e"
    },
    "resolution": "Rechecked unit schema validation and startup with both databases. Retained the original failure and unaffected password recovery, plugin and conformance evidence."
  },
  {
    "id": "access",
    "attempt": 3,
    "verdict": "pass",
    "observed": "Manual viewer access stayed effective over retained inactive maintainer rows on 1/1, 2/2 and 3/2. Referenced units and target-only rules blocked deletion. Workspace, audience and tenant checks passed.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "f08771a0aa580e45cd4d89ab2b48b9a4d2247062f8381782bf273cf20aa46dc5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/retained.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/conformance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/retained.log": "ce48ced1a4b14fb3857c353ab07702f967955c695eec373f99837ce9b4c99c8b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/conformance.log": "d6645581fffd57e66a41c7670d68531626918d39885338780b5c89d54ee38e6b"
    },
    "resolution": "Rechecked unit schema validation and startup with both databases. Retained the original failure and unaffected password recovery, plugin and conformance evidence."
  },
  {
    "id": "controls",
    "attempt": 3,
    "verdict": "pass",
    "observed": "Both ordinary profiles denied admin deep links. Binding and draft requests returned 403. Prepared operator checks passed.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "f08771a0aa580e45cd4d89ab2b48b9a4d2247062f8381782bf273cf20aa46dc5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth.log": "f6e7605b03d241d36b587b881a6535626199b2210683f736737235a986d4a44d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome.log": "48d8636ee908c7ef98d00399a78795e1426d0d78ceda04dcb07ab1cda1c702a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-un-596da-and-rejects-direct-requests-auth/desktop-denied.png": "3461cf2dc97b89c43a785165124bd43cd915a8dfaaa77eed345db0433746eec6",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-148de--the-phone-deep-link-denied-mobile-chrome/phone-denied.png": "4360d1b278ec6251fb7238fb725bf65fc806e7fed85f758ae42a67d9308e9731"
    },
    "review": {
      "desktop/denied": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-un-596da-and-rejects-direct-requests-auth/desktop-denied.png",
        "simplicity": "The restricted page offers a return to settings without a draft editor.",
        "visual": "The heading, explanation and return action fit without clipping. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/denied": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-148de--the-phone-deep-link-denied-mobile-chrome/phone-denied.png",
        "simplicity": "The restricted page offers a return to settings without a draft editor.",
        "visual": "The heading, explanation and return action fit without clipping. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Rechecked unit schema validation and startup with both databases. Retained the original failure and unaffected password recovery, plugin and conformance evidence."
  },
  {
    "id": "baseline",
    "attempt": 3,
    "verdict": "pass",
    "observed": "Before product edits, the third start of official v0.110.0 on both live targets rejected SSO schema version 3 after the pinned main build.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "f08771a0aa580e45cd4d89ab2b48b9a4d2247062f8381782bf273cf20aa46dc5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/release-v0.110.0/kandev-linux-x64.tar.gz.sha256"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log": "1ae62a352096316417f3aa23793bfaed0dcdec1a7d378d29b823d34315d27f80",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/release-v0.110.0/kandev-linux-x64.tar.gz.sha256": "86fa442575ffb34f7f0ed7e6ea2d4ee88c865d8d7c44e10f6143bb9fb50876ba"
    },
    "resolution": "Rechecked unit schema validation and startup with both databases. Retained the original failure and unaffected password recovery, plugin and conformance evidence."
  },
  {
    "id": "expanded",
    "attempt": 3,
    "verdict": "pass",
    "observed": "The populated 2/2 upgrade stayed at 2/2. Explicit expansion and restart preserved 3/2 legacy access. Active production mode was rejected for each version.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "f08771a0aa580e45cd4d89ab2b48b9a4d2247062f8381782bf273cf20aa46dc5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix05-9mfiy9lo/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix05-9mfiy9lo/report.json": "d0a3e81c3e2b6fc70efc1384aba4eb06aaf9f6f44a9976e17b9d238f9536448c"
    },
    "resolution": "Rechecked unit schema validation and startup with both databases. Retained the original failure and unaffected password recovery, plugin and conformance evidence."
  },
  {
    "id": "startup",
    "attempt": 4,
    "verdict": "pass",
    "observed": "The pinned prior and matched controls passed ordinary upgrade, restart and unsupported opt-in on both engines across auth-off, local and legacy login cells. Both engines refused misplaced indexes. Unit schema validation preserved quoted defaults. Password recovery and audit-trigger rollback preserved the profile on 1/1, 2/2 and 3/2.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "cf45b193f48b6c6c35dc991837c3fee845ad20fa9b0ef2f47b87d0c9349f9515",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-adjusted.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-sqlite.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-postgres.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-postgres.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-sqlite.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-lint2.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-guard.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/plugins.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix01-chk5_pn4/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix02-rp1iovwu/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix03-gfkvpe6y/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix04-64_ggnd8/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-adjusted.log": "de714a953a297d43ef133846d7ec8df0c1dd6ff5ba7617be2b4c162ddff24def",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-sqlite.log": "f5813080c045761ba8b808fe77c236991e3b8e6f60891fd0dbfeeeca1e29080c",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/adjacent-postgres.log": "5d44474cff9b28373e4b08d83103d791f36e054ce9fd083389268d5fa0a6529d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-postgres.log": "17d4d0294bf59852b668c5eaef45d729b187cc39caf056f18546945ba68767d8",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/recovery-final-sqlite.log": "a378ceec41b8ec6cce9f77198941d4e99ba1c98245632c9033bbb92e07a33b9d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-lint2.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-guard.log": "934d85c40455afe2742a404dfe37f4a810d99762648361b39b12aeba231f1934",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/plugins.log": "5c5444ae1cb42d5c8371e6981b7e2cdacb30331eaad4813eede9395e189fe8f3",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix01-chk5_pn4/report.json": "8b2958f87b42cf2cde3c9aa19283d8e7bab8d0e2f406b8035ebea3c7302eadcf",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix02-rp1iovwu/report.json": "40d4f02e7267e43b2b2861f98f0591c0f30c6cfc13ac8e9f3d7a097f62f28e2a",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix03-gfkvpe6y/report.json": "d2da8085b5b4759f1f723e1206effe97a296c337927a6cfa3876721340aa4846",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix04-64_ggnd8/report.json": "6312b21fa1b506bfc26972a9e7184d43ef2f4a026d3cd49ffa73be7c2791532e"
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only."
  },
  {
    "id": "access",
    "attempt": 4,
    "verdict": "pass",
    "observed": "Manual viewer access stayed effective over retained inactive maintainer rows on 1/1, 2/2 and 3/2. Referenced units and target-only rules blocked deletion. Workspace, audience and tenant checks passed.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "cf45b193f48b6c6c35dc991837c3fee845ad20fa9b0ef2f47b87d0c9349f9515",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/retained.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/conformance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/retained.log": "ce48ced1a4b14fb3857c353ab07702f967955c695eec373f99837ce9b4c99c8b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/conformance.log": "d6645581fffd57e66a41c7670d68531626918d39885338780b5c89d54ee38e6b"
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only."
  },
  {
    "id": "controls",
    "attempt": 4,
    "verdict": "pass",
    "observed": "Both ordinary profiles denied admin deep links. Binding and draft requests returned 403. Prepared operator checks passed.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "cf45b193f48b6c6c35dc991837c3fee845ad20fa9b0ef2f47b87d0c9349f9515",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth.log": "f6e7605b03d241d36b587b881a6535626199b2210683f736737235a986d4a44d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome.log": "48d8636ee908c7ef98d00399a78795e1426d0d78ceda04dcb07ab1cda1c702a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-un-596da-and-rejects-direct-requests-auth/desktop-denied.png": "3461cf2dc97b89c43a785165124bd43cd915a8dfaaa77eed345db0433746eec6",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-148de--the-phone-deep-link-denied-mobile-chrome/phone-denied.png": "4360d1b278ec6251fb7238fb725bf65fc806e7fed85f758ae42a67d9308e9731"
    },
    "review": {
      "desktop/denied": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-un-596da-and-rejects-direct-requests-auth/desktop-denied.png",
        "simplicity": "The restricted page offers a return to settings without a draft editor.",
        "visual": "The heading, explanation and return action fit without clipping. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/denied": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-148de--the-phone-deep-link-denied-mobile-chrome/phone-denied.png",
        "simplicity": "The restricted page offers a return to settings without a draft editor.",
        "visual": "The heading, explanation and return action fit without clipping. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only."
  },
  {
    "id": "baseline",
    "attempt": 4,
    "verdict": "pass",
    "observed": "Before product edits, the third start of official v0.110.0 on both live targets rejected SSO schema version 3 after the pinned main build.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "cf45b193f48b6c6c35dc991837c3fee845ad20fa9b0ef2f47b87d0c9349f9515",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/release-v0.110.0/kandev-linux-x64.tar.gz.sha256"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log": "1ae62a352096316417f3aa23793bfaed0dcdec1a7d378d29b823d34315d27f80",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/release-v0.110.0/kandev-linux-x64.tar.gz.sha256": "86fa442575ffb34f7f0ed7e6ea2d4ee88c865d8d7c44e10f6143bb9fb50876ba"
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only."
  },
  {
    "id": "expanded",
    "attempt": 4,
    "verdict": "pass",
    "observed": "The populated 2/2 upgrade stayed at 2/2. Explicit expansion and restart preserved 3/2 legacy access. Active production mode was rejected for each version.",
    "revision": "169a200fdb941e28c63cf714dbd69629ba4acc44-dirty",
    "digest": "cf45b193f48b6c6c35dc991837c3fee845ad20fa9b0ef2f47b87d0c9349f9515",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix05-9mfiy9lo/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/prerequisite-focused.jsonl",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/checker.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/checker-negative.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/outcomes.txt",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/upgrade-recheck.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix05-9mfiy9lo/report.json": "d0a3e81c3e2b6fc70efc1384aba4eb06aaf9f6f44a9976e17b9d238f9536448c",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/prerequisite-focused.jsonl": "5a68e40169475344e53487cec78f6f48b295cec6c1a17b74bf4c7f4d9eca6f2f",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/checker.log": "2bea4afd600399dba713ce14bbf50d5baee10c725f01374a432d3be9fdd19696",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/checker-negative.log": "bf4d8316e86a406b54224736445e244515296177032d0ad85852d4121d26eaaa",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/outcomes.txt": "088774bda270656d25c35fb1a24222252a069db70daa4e669924b68534587204",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/upgrade-recheck.log": "93f4428b4a17c2dd5228c50c53e6952c41b7148fda8574613f0b4f59036ecd97"
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only. The focused workflow passed with all SQLite and PostgreSQL cases. The updated checker also accepted the five retained historical upgrade reports."
  }
]
```
