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
      "action": "Boot, interrupt between stores, retry twice. Exercise setup, password, invite, session expiry, PAT rotation on a second token, old plugin callback, inactive install, config and removal.",
      "expected": "Compare schema, mode, principal, credentials, settings, links and session snapshots. Only v1 additions and intended writes occur. Old plugin still signs in and inactive adapter provides no login.",
      "check": "TestOrdinarySSOStartupPreservesSupportedAuthVersions, TestOrdinarySSOStartupRejectsCoverageVersionMismatches, TestSSOLegacyPluginProcess, and TestSSOUpgradeCompatibility",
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
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout 30m -v -run '^TestSSOBinaryRollbackBaseline$' ./internal/backendapp)
```

After implementation run the following checks and the shared profile verification in 02 on integrated inputs.

Run from the root with private disposable databases. Require named cases on both engines without skips. Keep per-scenario logs, input hashes and sanitized observations under ~/.cache/kdev-control/runs/. Compare expected outcomes above and retain first failure and retry separately.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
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
  }
]
```
