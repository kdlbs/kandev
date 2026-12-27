---
id: "06-official-oidc"
specification_version: 1
title: "Verify the packaged OIDC adapter on the host"
status: in_progress
wave: 6
depends_on: ["05-access-ui"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-003
  - REQ-AUTH-SSO-004
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-003.2
  - AC-AUTH-SSO-004.3
  - AC-AUTH-SSO-006.1
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 06: Verify the packaged OIDC adapter on the host

## Summary

Consume the separately verified development package in disposable hosts.
Require approval of the [prerequisite transfer](plan.md#prerequisite-for-order-06)
before integration. All six scenarios block Implement.

## In scope

Core owns the scoped credential check and managed binding projection,
archive acquisition and readback, host controls, generated settings,
the upgrade fixture, strict result checker and hosted workflow. The plugin
owner supplies protocol and package evidence. Verify it without rebuilding.

## Out of scope

No adapter edits, copied plugin, production activation, new login mode,
provider certification, 07, release, marketplace or publication. Escalate
any exposed production gap with the failing case before expanding scope.

## Acceptance

- Trace the installed executable through both producer artifacts to the
  reviewed source, SDK and notice. Reject substitutions before use.
- Prove live managed reach, legacy isolation, typed exchange and recovery.
- Preserve populated installations under every compatibility checkpoint.

## ASCII UI preview

### UI-OIDC-01

Settings > Plugins > OpenID Connect > Installation settings. AC-AUTH-SSO-006.1,
`settings-06`. Reuse PluginConfigForm and existing navigation.

```text
Desktop 1440x900 | saved draft
Settings         | OpenID Connect > Installation settings
> Plugins        | Issuer URL           [https://id.example]
                 | Client ID            [team-app]
                 | Client secret        [********]
                 | Extra scopes         [groups]
                 | Group source         [id_token v]
                 | [x] Confirm group coverage
                 | [Save]

Phone 390x844 | new draft
< Plugins
OpenID Connect
Installation settings
Issuer URL
[https://id.example]
Client ID
[team-app]
Client secret
[Enter secret]
Extra scopes
[groups]
Group source
[Select source v]
Choose a source
[ ] Confirm group coverage
[Save]
```

Keep one field per row, field order, explicit id_token or userinfo selection, masked
replacement and a reachable Save. Keep desktop navigation separate. Phone
scrolls vertically in one pane with back navigation. Preserve nonsecret
input on failure, announce errors, focus the invalid field, prevent duplicate
saves while busy and confirm persistence on reload. Use localized host
feedback. Labels and spacing are illustrative.

```text
Saving... [Save disabled]       Failed to save [Retry]
Sign-in unavailable [Retry]    Access Control > Coverage
After correction: [Save]       Added: team   Removed: old
                               Suspended [Review and approve]
```

Access Control owns callback, claim name, exact policy group IDs and approval.
The checkbox describes source coverage only. No sign-in change on draft save.

[Full plan preview](plan.md#ui-oidc-01)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_editor_clock_overlay.py",
    ".github/scripts/sso_editor_clock_overlay_test.py",
    ".github/scripts/sso_oidc_archive.py",
    ".github/scripts/sso_oidc_archive_test.py",
    ".github/scripts/sso_test_results_test.py",
    ".github/workflows/e2e-tests.yml",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    "Makefile",
    "apps/backend/Makefile",
    "apps/backend/cmd/plugin-fixture/auth_v2.go",
    "apps/backend/cmd/plugin-fixture/fixture-package/manifest.yaml",
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/internal/auth/httpapi/handlers.go",
    "apps/backend/internal/auth/httpapi/sso.go",
    "apps/backend/internal/auth/httpapi/sso_access.go",
    "apps/backend/internal/auth/httpapi/sso_access_test.go",
    "apps/backend/internal/auth/httpapi/sso_browser_test.go",
    "apps/backend/internal/auth/httpapi/sso_control_test.go",
    "apps/backend/internal/auth/httpapi/sso_controls.go",
    "apps/backend/internal/auth/httpmw/sso_origin.go",
    "apps/backend/internal/auth/offline_recovery.go",
    "apps/backend/internal/auth/service_sso_access.go",
    "apps/backend/internal/auth/service_sso_cleanup.go",
    "apps/backend/internal/auth/service_sso_controls.go",
    "apps/backend/internal/auth/service_sso_link_authority_test.go",
    "apps/backend/internal/auth/service_sso_refresh.go",
    "apps/backend/internal/auth/service_sso_v2.go",
    "apps/backend/internal/auth/service_sso_v2_test.go",
    "apps/backend/internal/auth/state.go",
    "apps/backend/internal/auth/store/sso_attempts.go",
    "apps/backend/internal/auth/store/sso_bindings.go",
    "apps/backend/internal/auth/store/sso_links.go",
    "apps/backend/internal/auth/store/sso_models.go",
    "apps/backend/internal/auth/store/sso_refresh.go",
    "apps/backend/internal/auth/store/sso_schema.go",
    "apps/backend/internal/auth/store/sso_schema_test.go",
    "apps/backend/internal/authz/resolve.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/boot_state.go",
    "apps/backend/internal/backendapp/boot_state_sso_active_test.go",
    "apps/backend/internal/backendapp/boot_state_sso_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/sso_access_ui_browser_fixture_test.go",
    "apps/backend/internal/backendapp/sso_access_ui_connection_test.go",
    "apps/backend/internal/backendapp/sso_access_ui_test.go",
    "apps/backend/internal/backendapp/sso_account_lifecycle_test.go",
    "apps/backend/internal/backendapp/sso_live_config_test.go",
    "apps/backend/internal/backendapp/sso_managed_slot06_cases_test.go",
    "apps/backend/internal/backendapp/sso_managed_slot06_fixture_test.go",
    "apps/backend/internal/backendapp/sso_oidc06_test.go",
    "apps/backend/internal/backendapp/sso_refresh_access_test.go",
    "apps/backend/internal/backendapp/sso_refresh_binding_test.go",
    "apps/backend/internal/backendapp/sso_refresh_test.go",
    "apps/backend/internal/backendapp/sso_unit_grants_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_access_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_legacy_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_overlay_support_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_overlay_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order02_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order03_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order05_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order05_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order06_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order06_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_precommit_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_prior_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_seed_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-postgres.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-sqlite.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-05/manifest.json",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-06/manifest.json",
    "apps/backend/internal/db/org_secret_reader.go",
    "apps/backend/internal/editors/store/sqlite.go",
    "apps/backend/internal/orgunit/controller.go",
    "apps/backend/internal/orgunit/controller_test.go",
    "apps/backend/internal/orgunit/models.go",
    "apps/backend/internal/orgunit/service.go",
    "apps/backend/internal/orgunit/sso_grants.go",
    "apps/backend/internal/orgunit/sso_grants_schema.go",
    "apps/backend/internal/orgunit/sso_grants_test.go",
    "apps/backend/internal/orgunit/sso_rule_targets.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/orgunit/unit_member_access.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/plugins/config.go",
    "apps/backend/internal/plugins/host.go",
    "apps/backend/internal/plugins/manifest/manifest.go",
    "apps/backend/internal/plugins/pkgtar/digest.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar.go",
    "apps/backend/internal/plugins/pkgtar/themes.go",
    "apps/backend/internal/plugins/runtime/manager.go",
    "apps/backend/internal/plugins/service_config.go",
    "apps/backend/internal/plugins/service_install.go",
    "apps/backend/internal/plugins/sso.go",
    "apps/backend/internal/plugins/sso_fence.go",
    "apps/backend/internal/plugins/sso_fence_test.go",
    "apps/backend/internal/secrets/sqlite_store.go",
    "apps/backend/internal/secrets/store.go",
    "apps/backend/internal/secrets/value_revisions.go",
    "apps/backend/internal/task/service/service_access.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/backend/internal/task/service/service_unit_reach.go",
    "apps/package.json",
    "apps/pnpm-lock.yaml",
    "apps/web/app/auth/login-page.tsx",
    "apps/web/app/globals.css",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts",
    "apps/web/components/app-sidebar/sections/settings/settings-tree.tsx",
    "apps/web/components/settings/account/security-settings.tsx",
    "apps/web/components/settings/account/sso-account-card.tsx",
    "apps/web/components/settings/plugins/plugin-config-form.tsx",
    "apps/web/components/settings/plugins/use-plugin-config-form.ts",
    "apps/web/components/settings/settings-breadcrumb-labels.ts",
    "apps/web/components/settings/settings-native-select.tsx",
    "apps/web/components/settings/sso/sso-binding-status.tsx",
    "apps/web/components/settings/sso/sso-coverage-panel.tsx",
    "apps/web/components/settings/sso/sso-create-draft-form.tsx",
    "apps/web/components/settings/sso/sso-links-panel.tsx",
    "apps/web/components/settings/sso/sso-policy-editor.test.tsx",
    "apps/web/components/settings/sso/sso-policy-editor.tsx",
    "apps/web/components/settings/sso/sso-policy-panels.tsx",
    "apps/web/components/settings/sso/sso-policy-utils.test.ts",
    "apps/web/components/settings/sso/sso-policy-utils.ts",
    "apps/web/components/settings/sso/sso-recovery-panel.tsx",
    "apps/web/components/settings/sso/sso-rule-editor.tsx",
    "apps/web/components/settings/sso/sso-settings.tsx",
    "apps/web/components/settings/units/unit-members-dialog.tsx",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/fixtures/team-sso.ts",
    "apps/web/e2e/global-setup.test.ts",
    "apps/web/e2e/global-setup.ts",
    "apps/web/e2e/helpers/auth.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/scripts/fixture-selection.cjs",
    "apps/web/e2e/scripts/run-e2e.test.ts",
    "apps/web/e2e/tests/auth/mobile-team-sso.spec.ts",
    "apps/web/e2e/tests/auth/team-sso.spec.ts",
    "apps/web/e2e/tests/auth/workspace-maintainer-helpers.ts",
    "apps/web/hooks/domains/auth/use-sso-account.ts",
    "apps/web/hooks/domains/auth/use-sso-policy-editor.ts",
    "apps/web/hooks/domains/auth/use-sso-settings.ts",
    "apps/web/hooks/domains/settings/use-settings-discovery.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/lib/api/domains/auth-api.ts",
    "apps/web/lib/api/domains/org-units-api.ts",
    "apps/web/lib/i18n/index.ts",
    "apps/web/lib/settings-discovery/catalog/standalone.ts",
    "apps/web/lib/settings-discovery/catalog/system.ts",
    "apps/web/lib/settings-discovery/resolve.ts",
    "apps/web/lib/settings-discovery/types.ts",
    "apps/web/lib/state/slices/auth/types.ts",
    "apps/web/package.json",
    "apps/web/src/locales/en/account.json",
    "apps/web/src/locales/en/auth.json",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/account.json",
    "apps/web/src/locales/fr/auth.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/account.json",
    "apps/web/src/locales/ja/auth.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/account.json",
    "apps/web/src/locales/ko/auth.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/account.json",
    "apps/web/src/locales/pseudo/auth.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/account.json",
    "apps/web/src/locales/pt-pt/auth.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/account.json",
    "apps/web/src/locales/zh-cn/auth.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/account.json",
    "apps/web/src/locales/zh-hk/auth.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/account.json",
    "apps/web/src/locales/zh-tw/auth.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "apps/web/src/settings-routes.tsx",
    "pluginsdk/plugin.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/sdk-release.json"
  ],
  "scenarios": [
    {
      "id": "managed-slot-06",
      "ac": [
        "AC-AUTH-SSO-003.2",
        "AC-AUTH-SSO-004.3",
        "AC-AUTH-SSO-006.1"
      ],
      "owner": "06-official-oidc",
      "setup": "Isolated SQLite and PostgreSQL, real config and revision reader, two populated slots, seeded typed sign-in, managed-only descendant and independent manual control",
      "action": "Approve the matching slot, sign in, compare single, bulk and member access, remove or rotate the slot, reapprove and sign in again",
      "expected": "Only the actual slot qualifies. Managed access works immediately, disappears on drift and returns only on fresh sign-in. Manual access and legacy behavior survive.",
      "check": "TestSSOManagedSlot06 with managed-slot-06 JSONL checker and mutation controls, nonvisual live authorization boundary",
      "verification_kind": "hosted",
      "prerequisites": [
        "isolated SQLite and PostgreSQL 19",
        "existing typed fixture and disposable vault"
      ],
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    },
    {
      "id": "protocol",
      "ac": [
        "AC-AUTH-SSO-006.1"
      ],
      "owner": "06-official-oidc",
      "setup": "Pinned producer evidence ZIP and independent review",
      "action": "Compare signed fixture cases and negative reports to reviewed required list",
      "expected": "All 49 exact names pass and three malformed controls fail without disclosure",
      "check": "sso_oidc_archive.py protocol report validation, nonvisual RPC",
      "verification_kind": "hosted",
      "prerequisites": [
        "producer run and evidence"
      ],
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    },
    {
      "id": "package-06",
      "ac": [
        "AC-AUTH-SSO-006.1"
      ],
      "owner": "06-official-oidc",
      "setup": "Both pinned raw ZIPs and SDK receipt",
      "action": "Verify provenance, package inventory and digest, inject missing, altered and wrong-source inputs",
      "expected": "Only the original validation tar is admitted",
      "check": "sso_oidc_archive.py and sso_oidc_archive_test.py, nonvisual ingestion",
      "verification_kind": "hosted",
      "prerequisites": [
        "approved artifact access",
        "pinned verifier"
      ],
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    },
    {
      "id": "protocol-old-host",
      "ac": [
        "AC-AUTH-SSO-006.1"
      ],
      "owner": "06-official-oidc",
      "setup": "Same verified tar, stamped and unstamped old hosts, unactivated candidate and disposable seeded v2",
      "action": "Install, restart offline, attempt legacy and typed login, then race valid and invalid finishes",
      "expected": "Old hosts cannot invoke adapter, ordinary access survives, only a valid single use yields session and managed rights",
      "check": "TestSSOOIDC06/{handoff,stamped,unstamped,inactive,exchange}, nonvisual host and provider observations",
      "verification_kind": "hosted",
      "prerequisites": [
        "approved HTTPS fixture",
        "historical binaries",
        "verified tar"
      ],
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    },
    {
      "id": "settings-06",
      "ac": [
        "AC-AUTH-SSO-006.1"
      ],
      "owner": "06-official-oidc",
      "setup": "Local operator with installed plugin and separate seeded pending attempt",
      "action": "Save and reload, correct invalid scope, rotate same slot and change covered groups, reapprove",
      "expected": "Masked persistent draft, stale attempts denied, only fresh approval permits new attempt",
      "check": "TestSSOOIDC06/settings and both @sso06-settings projects with UI review",
      "verification_kind": "hosted",
      "prerequisites": [
        "verified tar",
        "browser fixture",
        "approved HTTPS fixture"
      ],
      "risk": "standard",
      "cadence": "integrated",
      "surfaces": [
        "desktop/empty",
        "desktop/invalid",
        "desktop/saving",
        "desktop/saved",
        "desktop/retry",
        "desktop/suspended",
        "desktop/reapproved",
        "phone/empty",
        "phone/invalid",
        "phone/saving",
        "phone/saved",
        "phone/retry",
        "phone/suspended",
        "phone/reapproved"
      ]
    },
    {
      "id": "upgrade-06",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "06-official-oidc",
      "setup": "Historical populated copies, isolated SQLite and PostgreSQL 19",
      "action": "Compare prior, control and candidate with and without package through restart, interruption, retries and restore",
      "expected": "All ten cells per job preserve legacy access and data with only enumerated installation differences",
      "check": "TestSSOUpgradeCompatibility plus order 06 comparator, manifest and strict report checks, nonvisual persistence",
      "verification_kind": "hosted",
      "prerequisites": [
        "verified tar",
        "historical sources",
        "isolated databases"
      ],
      "risk": "standard",
      "cadence": "integrated",
      "surfaces": []
    }
  ]
}
```

## Verification

These are proposed Implement commands and profiles. Run cheap checker tests
first. Run the hosted blocks only in the approved disposable workflow.
Keep existing 01–05 selectors and historical pins intact. Explicitly exclude
new 06 children from the older broad order 03 comparator/manifest selector
and require them independently in 06. Add path filters for new scripts.
Use pinned actions, read-only contents, clean exact-head checkout, no persisted
credentials, no deployment environment and no production data.

### managed-slot-06

AC-AUTH-SSO-003.2, AC-AUTH-SSO-004.3 and AC-AUTH-SSO-006.1.
This early host check uses an isolated typed assertion fixture. It needs no
OIDC archive, external issuer, production switch or provider credentials.
Run it separately from archive-dependent steps after prerequisites clear.

**Read path.** Extend the existing binding join in `managedGrantBaseSQL`
with `b.client_secret_ref`. Carry that authoritative raw ID on
`managedGrantCandidate` and `ManagedBindingApproval`, through
`bindingApprovalCurrent`, the production checker in helpers.go and
`auth.SSOBindingLiveApproved` into `buildSSOBindingLiveConfig`. Preserve
the matching binding ID, plugin, revision, approved and config digests,
package and slot revision. Keep coverage and placement checks on each
candidate. Carry any additional live-check fields from that same row.
Update both refresh fixture callbacks including restart. No schema change,
secret disclosure, client-provided replacement or per-grant binding reload.

Use the existing plugin configuration APIs to check that the declared
secret field resolves to the exact persisted reference for this installation.
Compare the raw slot before lookup at approval, reapproval and live use.
A real revision for another slot cannot qualify. Keep unrelated plugins
unchanged. Preserve the caller's context and pool-scoped `db.QueryerFor`
through authority reads, including `ValueRevisions` on the matching pool.
Close cursors before nested queries. Never escape a guarded transaction via
a fresh connection. Evaluate live metadata once per distinct full approval
tuple per read, including the reference and revision. Never cache across
calls, revisions or transactions.

**Red then green.** Extend sso_live_config_test.go using the refresh fixture
and production checker wiring. Seed the manifest-declared secret via actual
plugin config persistence and a second unrelated populated slot. Use
`buildSSOBindingLiveConfig` and the real vault `ValueRevisionReader` with
synthetic values. Stub only external exchange and loaded process identity
where necessary. Never return a canned revision or bypass the approval
checker. Before the fix record independent red failures for wrong-existing-slot
approval and absent managed reach on matching-slot sign-in. Use a valid
binding for the latter even if the former fails. Retain the same selectors
and failure reasons for green comparison. A setup failure is no regression
proof.

Require `TestSSOManagedSlot06/{sqlite,postgres}` in
`github.com/kandev/kandev/internal/backendapp` with these exact leaves
under each engine. Reset fixtures between cases.

| Leaves | Required observations |
|---|---|
| `matching-slot`, `single`, `bulk`, `members`, `descendant` | Approve the correct slot with local proof and complete a typed sign-in. Use a non-owner member with no direct, manual or admin path to a shared parent and child workspace. Immediately require maintainer via InheritedRoleForWorkspace, InheritedRolesForWorkspaces, UserRoles, ListMembers, ListUnitMemberAccess and AncestorMemberIDs. Check GetWorkspace, WorkspaceDecisionByID and ListWorkspaces agree on the child and exclude an unrelated workspace. |
| `missing-ref`, `missing-value`, `wrong-existing-slot`, `prefixed-ref`, `revision-error` | Reject invalid approval and reapproval. Independently seed drift on a previously valid binding, including a different existing ID with its own matching stored revision. Recheck every projection above. No managed reach, stale effective membership or new sign-in. Retained inactive provenance is permissible. |
| `rotation`, `manual-preserved`, `reapproval-only`, `fresh-sign-in` | Start with proven managed-only reach and a separate workspace with independent viewer membership. Replace the secret via UpdateConfig. Require suspension before effects, the same raw slot, a new value revision and a changed config digest from AgentToolPolicyVersion. Verify immediate denial on the managed-only child and viewer-only access on the manual control. Reject stale callbacks. Fresh explicit approval alone restores neither old grants nor managed reach. Only a new admitted sign-in restores maintainer. Check manual rows unchanged throughout. |
| `slot-revision-only` | Separate disposable vault fixture. After positive reach, change only the synthetic value in the backing test store without calling UpdateConfig. Assert the raw ID, persisted settings, policy version, package and config digest are identical, and the real revision differs. Require stale approval to fail live validation and manual rights to survive. This drift injection tests the revision comparison only. It cannot prove normal write fencing. |
| `guarded-reader`, `bounded-reads` | Change the projected reference and slot metadata inside a guarded transaction. Observe the uncommitted refusal, roll back and observe valid reach again. Exercise each drift separately. Count calls while increasing grants on one binding and require one live lookup per tuple per read, including when unrelated and matching slots coexist, no extra binding SELECT, no pool escape and a fresh evaluation next call. |
| `inactive`, `legacy` | Keep staged v2 invisible and verify ordinary password and legacy provider access, sessions and manual rights with no new slot dependency. |

Require root, both engines and every leaf exactly once with ordered run/pass
and one package pass. The `managed-slot-06` checker rejects no-match,
parent-only, missing, duplicate, skipped, failed or unexpected children,
wrong package, missing terminal or engine, malformed events and any stale
candidate identity (compare the job checkout and recorded head before accepting JSONL). Add a passing fixture and one mutation for each in
sso_test_results_test.py. Require the specific diagnostic. Retain redacted
JSONL, actual engine versions and comparison outcomes, linked to the job
and checkout. Do not retain secrets or nonce values.

Focused SQLite red/green selector from repository root:

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestSSOManagedSlot06$/^sqlite$' ./internal/backendapp)
```

Run managed-slot-06 for SQLite and PostgreSQL 19 in the existing
prerequisite-focused job. Use that job's isolated DSN and verify the checkout
against the workflow event SHA. Retain the Order 06 results and no-match
controls in the focused job's artifact. These checks require no archive or issuer.

```bash
set -euo pipefail
test -n "${KANDEV_TEST_POSTGRES_DSN:?}"
test "$(git rev-parse HEAD)" = "${EXPECTED_CANDIDATE_SHA:?}"
e=${SSO_EVIDENCE_DIR:?}
python3 .github/scripts/sso_test_results_test.py -v
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -json -run '^TestSSOManagedSlot06$' ./internal/backendapp) > "$e/managed-slot-06.jsonl"
python3 .github/scripts/sso-test-results.py verify managed-slot-06 --jsonl "$e/managed-slot-06.jsonl"
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -json -run '^$' ./internal/backendapp) > "$e/slot-empty.jsonl"
status=0
python3 .github/scripts/sso-test-results.py verify managed-slot-06 --jsonl "$e/slot-empty.jsonl" > "$e/slot-empty.log" 2>&1 || status=$?
test "$status" -eq 1
grep -Fq 'managed-slot-06: missing required tests:' "$e/slot-empty.log"
```

### protocol and package-06 · AC-AUTH-SSO-006.1

Credit Clément Fiere (@Fclem) for the [original adapter and tests](https://github.com/Fclem/kandev-plugin-oidc/pull/1)
and SanderKnape for Okta and completeness guidance. Retain the MIT notice,
template ancestry 972ead935dd97b2150844eea28a83cd0e19f7ae0 and original
commits e43fdb9f1c6cb8f8487211efdd983e57168da84e,
fc539a40dde9386ed6ea0f0105a4ace483be978c and
155bcd3e0d5e898e328c1c4e3c11d051410b0d90. The old draft is reference only.

Pin [PR #2](https://github.com/kdlbs/kandev-plugin-oidc/pull/2) at
962baba320395468081bd4311f520992945a3657, tree
a7b85a80082ad67583187b3663e8aefcc54373dc. Match producer
`.github/workflows/ci.yml`, pull_request, [run 51304292859](https://github.com/kdlbs/kandev-plugin-oidc/actions/runs/51304292859),
attempt 1, job 158486916277, conclusion success. Require the independent
public SDK review (SHA-256 e386287bc2e649c65cba88c040f5214b3873089720ab8f3bf2736fefb4d59462).
It verifies GOWORK=off, no replacement, public github.com/kdlbs/kandev/pluginsdk
v0.10.0, sum `h1:DYSTnkx4XxW1JxFkyvt2ZwHbs48mOQ/tfVEWb3YBUf8=`.
Signed SDK and host v0.110.0 tags bind a7cdfb9b4da941f5ae7008bbde3943a733da85f0.
Require receipt, tag signer FFB03BCD68F5BCBBD2D1767A84EAB9CE3B8EF52F,
module record SHA-256 f675a9e47d8cdb6797bbe226b06416e4119d1cd8aaeaf5ab498a6f09d259701d
and matching manifest minimum. Tooling checkout 2414ef406edbf9efdad0f32394a96f1385e61e52
has pluginsdk tree 1210d553e62977f38a6c7df9581153273931c180. Keep those
tooling inputs separate from the public dependency.

#### Reader and transfer

Proposed route for each approved 06 job on a disposable Ubuntu runner:
use the runner's `gh api` and **only** the existing job-scoped GitHub token
as GH_TOKEN for the read step below, with contents and Actions read-only.
Require owner confirmation that this reader can fetch the public producer's
two raw ZIPs by ID. Cross-repository download is unproven. Do this before
checkout in a trusted, reviewed workflow on an exact protected ref, never
via candidate-supplied scripts, fork jobs or pull_request_target. Disable
shell tracing and GH_DEBUG. Do not print signed download locations.
Check HTTP success, JSON shape, repository and head repository ID 1503499339,
run, job, attempt, head and artifact IDs against the pins before extraction.
Verify original ZIP hashes there. Write only the four JSON records and two
ZIPs into a fresh private runner temp directory. Pass only the directory
path as OIDC_INPUT via GITHUB_ENV to the same job. End token scope before
checkout and run candidate code without the token, persisted Git credentials
or access to the reader. Reverify bytes in the consumer. Do not relay
archives through public core workflow uploads, repository files or caches.

Read-only inventory on 2026-12-24 found the SSO workflow on ubuntu-latest
with contents read. The cross-repository download helper accepts an optional
token and extracts artifacts. It does not establish a reader or preserve
the outer bytes. The plugin owner's authenticated readback establishes
artifact availability only. Neither repository exposed a matching Actions
variable or dedicated environment in the inspected lists. No secret values
were inspected. Require the owner to identify an already authorized reader
and trusted ref before proceeding. If the standard job reader lacks access,
stop. No personal token, new credential or borrowed release environment.
The owner may separately approve a preprovisioned read-only mount of the
same verified directory on an isolated runner. No such mount is confirmed.

Producer expiry is 2027-03-23T10:01:17Z. Preserve authenticated metadata
and both original ZIPs privately before expiry. After expiry only an approved
retained set with matching pre-expiry provenance can qualify. Missing,
expired without retention, unavailable or changed inputs block the job.
Never accept a rebuild or an automatically selected replacement run.

```bash
set -euo pipefail
set +x
unset GH_DEBUG
umask 077
repo=kdlbs/kandev-plugin-oidc
out=$(mktemp -d "${RUNNER_TEMP:?}/oidc-input.XXXXXXXX")
gh api "repos/$repo/actions/runs/51304292859/attempts/1" > "$out/run.json"
gh api "repos/$repo/actions/jobs/158486916277" > "$out/job.json"
for id in 17651076530 17651186404; do
  gh api "repos/$repo/actions/artifacts/$id" > "$out/$id.json"
  gh api "repos/$repo/actions/artifacts/$id/zip" > "$out/$id.zip"
done
(cd "$out" && sha256sum -c <<'SUMS'
8ce6371b068486b3ac94bb43da856d846565b0b5ca9e4b5787480ef6966de801  17651076530.zip
18a6e8d0891054643b388a49d1a76e748a1149fe53767c5b4fceefdf0a1ae7c1  17651186404.zip
SUMS
)
printf 'OIDC_INPUT=%s\n' "$out" >> "${GITHUB_ENV:?}"
```

Transfer this verified directory as OIDC_INPUT. Match artifact names
`oidc-development-{validation,evidence}-<full head>` respectively, sizes
30,807,625 and 7,716 bytes. Require evidence.json SHA-256
3446f974652ccb5819b3b1c155a84f235a469ffbe262d60b3db996ab3fbfb5f8,
its sidecar and all 12 bound hashes. Compare protocol.json with pinned
`scripts/verify-oidc-results.mjs` expectations for all 49 exact names including
parents under `server/oidc_test.go#TestOIDCExchange`. Require zero errors,
matching package, SDK and head, race and Node passes and rejection of
no-match, malformed package-pass and invalid action with expected reasons.
Retain issuer/key rotation, signature, audience, expiry, nonce, group source,
scope bounds and redaction results. These are producer checks only.
Pin protocol.json SHA-256
`e1badf07cae8fe09ed771bf0ebcd2c7d540d48adc2b0b2887177c1f60cb62ed1`.
Expand the following relative paths under TestOIDCExchange, including the
root and each parent once. Match required and observed sets exactly, one
run and one pass per test, one package pass and zero skips or failures.

```text
authorization_request key_rotation invalid_binding stale_revision
invalid_config/{issuer,client_id,secret}
invalid_extra_scopes/{characters,count,token_length,input_size,offline_access}
invalid_token/{issuer,audience,authorized_party,signature,time,nonce}
unavailable cancelled concurrent_finish complete_nonempty complete_empty
absent_groups malformed_groups
uncertain_groups/{unconfirmed_coverage,hasgroups,distributed_claim,continuation,malformed_metadata}
over_limit/{group_count,group_bytes,response_bytes}
source_mismatch userinfo_subject_mismatch userinfo_unapproved_endpoint
userinfo_identity userinfo_conflict userinfo_domain_case userinfo_partial_pair
replay restart redaction
```

Require missing_root for no-match, invalid_test_shape and missing_package_pass
for malformed-package-pass, invalid_action for invalid-action.

Reject missing files, duplicate names, path escapes, links, unexpected members,
wrong repository, job, attempt, head or ID even with correct bytes, modified
tar or reports, rewritten internal checksums and wrong SDK before install.
Check exactly eight regular files, checksums.txt and its seven entries,
LICENSE SHA-256 0d0caa55f91212b3944ce75243dc580dfe0b8f03c81c734903fc67ff28f56b99,
manifest SHA-256 581a6ccd236fe477d9c0b9a86c84ad860f344faa12401b2c15511803e48ed73c
and executable formats, modes and build identity for Linux and Darwin amd64
and arm64 plus Windows amd64. Require auth capability, API and contract 2.
Enforce the existing 50 MiB compressed and 200 MiB reader limits.
The 30,950,541-byte tar remains validation-only.

```bash
set -euo pipefail
actionlint .github/workflows/sso-account-lifecycle-validation.yml
python3 .github/scripts/sso_oidc_archive_test.py -v
python3 .github/scripts/sso_test_results_test.py -v
python3 .github/scripts/sso_editor_clock_overlay_test.py
export OIDC_ARCHIVE="${RUNNER_TEMP:?}/kandev-plugin-oidc-validation.tar.gz"
python3 .github/scripts/sso_oidc_archive.py --input "${OIDC_INPUT:?}" --output "$OIDC_ARCHIVE"
echo "6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1  $OIDC_ARCHIVE" | sha256sum -c -
test "$(git -C "${TOOLING:?}" rev-parse HEAD)" = 2414ef406edbf9efdad0f32394a96f1385e61e52
test -z "$(git -C "$TOOLING" status --porcelain)"
(cd "$TOOLING/apps/backend" && GOWORK=off go run -trimpath ./cmd/plugin-package-verify \
  -archive "$OIDC_ARCHIVE" -expected-kind plugin -expected-id kandev-plugin-oidc -expected-version 0.1.0)
```

Keep the tar outside uploaded evidence. Never rebuild or repack it. Compare verifier output to the bound
report. At every install boundary read the compressed archive into one
private buffer bounded at the pinned length plus one byte. Reject read errors,
any length other than 30,950,541 and any mismatch of the full buffer SHA-256
against the archive pin before calling `Service.Install`. Pass a fresh
`bytes.NewReader` over exactly that verified buffer. Never reopen the path
or infer identity from the prefix consumed by the tar parser. Include
truncation, appended byte and same-length trailer mutation negatives in
sso_oidc_archive_test.py and the host handoff. Require zero installer calls
for each invalid input. Read back record, version, installation ID and path.
Compare installed checksums.txt byte-for-byte with the trusted tar member,
rehash installed manifest, notice and executables against the archive and
verify the spawned platform path and bytes after load and restart. Bind
runtime generation and `SSOV2PackageDigest` to that directory. Record the
runtime digest separately from compressed SHA-256. The eight original files
yield expected pkgtar.DigestTree
`sha256:b0cd6f053486344ac7f346bfbe36416ae931a06d5855e7a99948679009480e64`.
Require this value on disk and in the loaded identity. The archive-derived
expectation alone proves no install. Reject substitution
after verification, missing install, wrong platform or fixture substitution.

### protocol-old-host · AC-AUTH-SSO-006.1

#### Issuer prerequisite

The existing 05 browser fixture serves /__idp on its local host. The
pinned adapter rejects loopback, private destinations and proxy substitution.
No approved routable fixture was identified in the inspected workflow,
environment or variable names. Require the infrastructure owner to name
an existing disposable issuer, accountable operator, availability window,
runner network policy and cleanup mechanism. No deployment is authorized.
Block the exchange and dependent settings checks if any are unavailable.

Require isolated per-run issuer, tenant, synthetic accounts, confidential
test client, exact callback, DNS resolving only to approved public addresses,
valid trusted TLS chain and hostname, discovery, authorization, token, JWKS
and UserInfo endpoints on the approved origin. Confirm runner and browser
reachability, normal TLS validation, clock bounds, key rotation, deterministic
claim/error controls and per-attempt request counters before use. Restrict
egress to approved destinations. Keep control access separate from candidate
code. Use no production identities or shared tenant. Never log query strings,
codes, cookies, state, nonce, tokens, private keys, secrets or raw claims.
Disable traces and video, scrub reports before retention. On success, failure
or cancellation revoke test sessions and client material, clear fixture data,
destroy disposable storage and runner, and record cleanup. Require an owner
TTL backstop for lost jobs. Failed cleanup blocks acceptance.

#### Required core Go cases

For `github.com/kandev/kandev/internal/backendapp`, require TestSSOOIDC06
plus every parent and leaf below with the same strict event rules as above.
Use one independent fixture reset per case. Require the specific refusal
and unchanged authority for each negative. A generic setup error fails.

TestSSOOIDC06 is an explicit integration test. Ordinary backend test runs
leave `KANDEV_SSO_OIDC_INTEGRATION` unset and skip this root without reading
`OIDC_ARCHIVE`. The selected OIDC integration command sets
`KANDEV_SSO_OIDC_INTEGRATION=1` and requires the verified archive. Its JSONL
must pass the exact hierarchy checker; a missing archive fails the Go test,
and an empty selection or any skipped root, group or leaf fails the checker.

```text
handoff/{exact,truncated,appended,trailer-changed}
stamped/{floor,no-registration}
unstamped/{install,legacy-route,legacy-header,restart}
inactive/{absent,empty,partial,outage,restart,discovery,start,callback,local,legacy}
exchange/{id-token,userinfo,key-rotation,complete-empty,concurrent-finish,replay,expired,restart}
exchange/{state,revision,binding,nonce,invalid-token,userinfo-subject,cancelled,outage,destination}
exchange/{absent-groups,malformed-groups,partial,overage,distributed,continuation,redaction}
settings/{matching-slot,missing-slot,wrong-slot,prefixed-id,issuer,client-id,client-secret,extra-scopes,group-source,confirmation}
settings/{managed-descendant,manual-preserved,reapproval-only,fresh-sign-in}
settings/{same-slot-rotation,slot-revision-only,failed-write-restart,stale-start,stale-finish,stale-callback,blocked-start}
settings/{admission-set,admin-set,unit-set,false-confirmation,stale-revision,stale-proof,reapproval,same-set,no-op}
settings/{invalid-enum,required-fields,invalid-scopes,offline-access,retry}
```

- Build v0.109.0 (d953df1c5c7d92940f7844a9e22d1cce6dfeb60f) independently.
  Confirm no v2 RPC, record actual stamped version and minimum-version refusal.
  Require no surviving registration. Repeat unstamped with comparison absent,
  including restart and direct legacy route/header attempts. Prove no adapter
  callback, exchange, provider traffic or fallback even past version checks.
- On a stamped compatible candidate with legacy mode, compare no install,
  empty and partial settings and IdP outage. Restart and try discovery,
  Start and callback directly. Count zero adapter requests and compare
  setup, existing sessions, password and real legacy sign-in and access.
- Separately seed active test mode, approved binding and a host-owned browser
  attempt. Use a disposable signed HTTPS issuer with approved routable
  destination and trusted certificate. The binary rejects loopback/private
  destinations. Missing infrastructure blocks proof. Keep destination checks
  intact. Observe exact callback, state, nonce, code, S256 and scopes.
  Exercise both sources, key rotation, admitted full and domain-only empty
  groups. Read back the host session and managed rows after commit.
- Race Finish twice, require exactly one success. Reject replay, expired or
  restarted attempts, wrong state, revision, binding or nonce, invalid token,
  mismatched UserInfo, cancellation, provider failure, forbidden destination,
  absent, malformed, partial, overage, referenced or paginated groups.
  Count exchanges, compare before/after sessions, links and grants and check
  no credentials or private claims in errors, logs or retained evidence.

### settings-06 · AC-AUTH-SSO-006.1

Both projects use the actual package and generated form. At 1440x900 and
390x844 check UI-OIDC-01 on a fresh draft, reject missing required fields
and a forged enum, save, reload independently, check stored nonsecrets,
masked presence and no secret in read APIs, DOM after reload or captures.
Check inactive mode and existing access. Test a failed save and correction.
In seeded mode invalid scopes including offline_access must fail at Start
before provider traffic. Verify retry after correction and reapproval.
Record keyboard traversal, announced errors, touch reachability, focus
return, wrapping and separate usability and visual verdicts for each layout.

Repeat the managed-only descendant and separate manual viewer controls from
[managed-slot-06](#managed-slot-06) with the actual installed adapter and
production live reader after the successful exchange. Compare single, bulk
and member projections before and after rotation, after fresh approval alone
and after new sign-in. A successful session alone cannot prove managed reach.

Limit any proposed credential check to validating this adapter's declared client_secret
through existing plugin configuration and vault metadata APIs. Keep generic
plugin and unrelated slot behavior unchanged. Highest risk is approval
against a different valid slot. Populate two slots.
The current `buildSSOBindingLiveConfig` reads the supplied ID via ValueRevisions. Presence alone cannot prove slot identity. Use the real live-config reader, reject the unrelated ID, missing value and
wire-format vault prefix supplied as a raw ID. Independently change each
setting. For `same-slot-rotation`, replace the secret through the generated
form and normal UpdateConfig path. Check suspension before writes and
after a failed write and restart. A successful replacement retains the
slot ID and changes both the revision and ConfigSHA256 because the save
rotates AgentToolPolicyVersion. Check manual access and fresh approval
as above. Separately repeat `slot-revision-only` from managed-slot-06
on a disposable copy with the package loaded. Label this test-store
injection explicitly and require unchanged ConfigSHA256. Never present
it as a UI save. A changed issuer or client requires a new binding.
Hold Start and Finish across suspension. Check stale callbacks and new Starts
denied, no managed authority and retained manual access.

With plugin confirmation true, change admission, admin and unit groups
individually. Compare server fingerprint of sorted unique exact union,
visible additions/removals and suspension. Reject false confirmation,
stale revision and proof. Requalify with fresh local proof. Require fresh
Start and login for new grants. Old attempts stay invalid. A real same-set
role edit retains coverage but advances revision and revokes managed grants.
A no-op preserves revision. Retain both 04 and 05 prerequisite controls.

#### Browser evidence contract

Run one exact `@sso06-settings` journey per listed spec and project. Assert
one expected test, one first-attempt pass, no errors, skips or retries per
JSON report. Use fresh output roots. Capture via testInfo.outputPath and
page.screenshot with scale css at the state assertion. Require exactly one
regular nonempty file per basename recursively under its matching root,
with no symlink component, hidden path, cross-layout reuse or duplicate
pixel content. Fully decode each PNG, check the exact viewport dimensions
and reject truncated, blank, wrong-layout or unexpected images. Link each
capture to its report, test and state with a relative path and SHA-256.

| State and observation | desktop (auth) | phone (mobile-chrome) |
|---|---|---|
| Fresh, unselected source | desktop-empty.png | phone-empty.png |
| Required source error with focus | desktop-invalid.png | phone-invalid.png |
| Held save, busy and disabled | desktop-saving.png | phone-saving.png |
| Reloaded values and mask | desktop-saved.png | phone-saved.png |
| Mocked Save rejection, corrected scope and keyboard-focused retry | desktop-retry.png | phone-retry.png |
| Changed set, suspended and review action | desktop-suspended.png | phone-suspended.png |
| Fresh approval, sign-in required | desktop-reapproved.png | phone-reapproved.png |
| Anonymous login with OIDC start action | desktop-fresh-signin.png | phone-fresh-signin.png |

The final row is a supplemental view of the next UI step after the notice. It
uses a mocked anonymous boot payload and provider link. It proves capture
coverage and the visible next action only; it does not prove a new sign-in or
issuer exchange.

For each layout independently tab through the form in field order, check
visible focus and accessible names, error association and live announcement,
and verify focus returns after dismissing review. Scroll every control into
view, check its bounding box within viewport and center hit target, no
overlap with navigation or keyboard, no horizontal overflow with long IDs.
Exercise phone back and touch actions. Inspect all eight images per layout
against the preview and state assertions. Record separate visual and
usability verdicts, including clipping, contrast and focus observations.
No desktop result can close a phone surface.

```bash
set -euo pipefail
test -s "${OIDC_ARCHIVE:?}"
e=${SSO_EVIDENCE_DIR:?}
(cd apps/backend && KANDEV_SSO_OIDC_INTEGRATION=1 go test -trimpath -tags fts5 -count=1 -json -run '^TestSSOOIDC06$' ./internal/backendapp) > "$e/oidc.jsonl"
python3 .github/scripts/sso-test-results.py verify oidc --jsonl "$e/oidc.jsonl"
e="$SSO_EVIDENCE_DIR/browser"
mkdir "$e"
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run i18n:check && pnpm exec playwright install --with-deps chromium)
make -C apps/backend build-dev e2e-plugin-package build-e2e-sso-fixture
make build-web-e2e
(cd apps/web && PLAYWRIGHT_JSON_OUTPUT_FILE="$e/desktop.json" pnpm e2e:raw --project=auth e2e/tests/auth/oidc-settings.spec.ts --grep '@sso06-settings\b' --retries=0 --reporter=json --output "$e/desktop")
(cd apps/web && PLAYWRIGHT_JSON_OUTPUT_FILE="$e/phone.json" pnpm e2e:raw --project=mobile-chrome e2e/tests/auth/mobile-oidc-settings.spec.ts --grep '@sso06-settings\b' --retries=0 --reporter=json --output "$e/phone")
for layout in desktop phone; do
  if [[ -f "$e/$layout/.last-run.json" ]]; then
    mv "$e/$layout/.last-run.json" "$SSO_EVIDENCE_DIR/$layout-last-run.json"
  fi
done
python3 .github/scripts/sso-test-results.py verify oidc-browser --desktop "$e/desktop.json" --phone "$e/phone.json" --capture-map "$e/capture-map.json"
```

Run checker self-tests with each of the 16 captures removed, duplicated
under another directory, truncated, zero bytes, signature-only, wrong
dimensions, hidden or symlinked. Require specific rejection. For each
project run the same selector with `--grep @sso06-never-match --pass-with-no-tests`
in an isolated negative output tree. Pair its empty report with the other
valid layout and require checker exit 1 for zero collected tests. Also
reject duplicated tests, switched reports, retry, skip and missing states.
Keep controls outside the positive output directories. Run after the positive
checks with the same fixture environment. Only accept the expected diagnostic.

```bash
set -euo pipefail
e="${SSO_EVIDENCE_DIR:?}/browser"
n=$(mktemp -d "${RUNNER_TEMP:?}/oidc-negative.XXXXXXXX")
for layout in desktop phone; do
  desktop="$e/desktop.json"
  phone="$e/phone.json"
  if [[ "$layout" == desktop ]]; then
    project=auth
    spec=team-sso
    desktop="$n/desktop.json"
  else
    project=mobile-chrome
    spec=mobile-team-sso
    phone="$n/phone.json"
  fi
  (cd apps/web && PLAYWRIGHT_JSON_OUTPUT_FILE="$n/$layout.json" pnpm e2e:raw --project="$project" "e2e/tests/auth/$spec.spec.ts" --grep @sso06-never-match --pass-with-no-tests --retries=0 --reporter=json --output "$n/$layout")
  status=0
  python3 .github/scripts/sso-test-results.py verify oidc-browser --desktop "$desktop" --phone "$phone" --capture-map "$e/capture-map.json" > "$n/$layout.log" 2>&1 || status=$?
  test "$status" -eq 1
  grep -Fq "$project: no browser tests collected" "$n/$layout.log"
done
```

Retain only reviewed sanitized files in the browser upload root, including
the two reports, capture map and 16 PNGs. In an always step after validation,
mirror the 05 uploader's default hidden-path exclusion. Require the exact
visible file inventory on success. Never include .last-run.json or private
fixture material. Upload only this directory with if-no-files-found error,
14-day retention and hidden files off. Independently download, compare the
exact file set and rerun checksums and image validation before Results.

```bash
set -euo pipefail
cd "${SSO_EVIDENCE_DIR:?}/browser"
find . -type f ! -path '*/.*' ! -name SHA256SUMS -print0 | sort -z | xargs -0 -r sha256sum > SHA256SUMS
test -s SHA256SUMS
sha256sum -c SHA256SUMS
```

### upgrade-06 · AC-AUTH-SSO-006.5

Run the Order 06 upgrade matrix on PostgreSQL 19 and SQLite. Pin prior #6132 squash
`2fa6783a19bb5030ad2b17544837afc8cb75cf63`, clean main control
`cabaad17fe37d17665789095db3683ad616fea60` and actual candidate HEAD.
Build all three independently, record source trees, binary hashes and exact
editor clock overlay source and hash. Validate clean sources and pinned
prior-source digest map before building. Use fixture `upgrade-06-prior-1`,
an order-specific manifest and independently checked upgrade-01 SQL hashes
from the 05 manifest. Apply historical expansion and prove the populated
prior baseline with actual prior probes. Never treat a candidate-built
baseline as history. Re-review control if the integration base moves.

Each job requires exactly ten cells, SQLite and its actual PostgreSQL major
each with auth-off/no-tenancy, local/tenancy-off and on, legacy-plugin/tenancy-off
and on. Use isolated DSNs. Enforce every [compatibility step](plan.md#compatibility-release-gate).
Capture matched prior backups, independent unmodified control boots and
candidate boots on separate copies with and without the exact package.
For upgrade, restart-1, restart-2, failed opt-in, startup interruption,
pre-commit and post-commit/pre-ack interruptions of latest applicable expansion
on separate pre-expansion copies, two retries each and matched prior restore
to empty targets, bind each checkpoint to build, probes and snapshot.
Run the interruption and retry controls through explicit offline preparation
on isolated 2/2 copies. Require rollback before commit, exactly one auth v3
marker after recovery and identical state across retries. The historical prior
and control already have auth 3 and unit grants 2. Compare their prepared
profile without changing either marker. On each engine's local/tenancy-off
cell, separately compare ordinary 1/1 and supported legacy 2/2 boots and
restarts with and without the inactive package. Each pair must retain its
original markers and legacy mode. Allow only the specific new plugin
record and its files with validated values. The plugin install also creates
`plugins/approvals.json`; allow that host-owned sidecar only when approvals,
events, tombstones and idempotency records are all empty. For upgrade and both
restarts, require paired candidate checkpoints with and without the package,
matching table and probe digests, and an install-only file digest change.
Compare keyed counts and digests
of all tables before mutating probes. Require actual readiness, setup,
settings, provider list, old and revoked cookies/PATs, new local and legacy
login, identities, roles, links, ownership, manual grants and allowed/denied
workspace reads and writes. Compare restored config, keys and plugin bytes
to prior. Unexpected access, logout, duplicate rows or forced setup fail.

Use the current historical preparation and deterministic overlay steps,
with ORDER=06, pinned PRIOR_REVISION and CONTROL_REVISION. Export the
absolute verified OIDC_ARCHIVE in every job. Permit only the reviewed test runner and clock overlays, with hashes for every replacement. Never overlay candidate production code onto either historical build. Require parsed event and
comparison success even when the process exits zero.

```bash
set -euo pipefail
test "${KANDEV_SSO_UPGRADE_ORDER:?}" = 06
test "${KANDEV_SSO_UPGRADE_PRIOR_REVISION:?}" = 2fa6783a19bb5030ad2b17544837afc8cb75cf63
test -d "${KANDEV_SSO_UPGRADE_PRIOR_SOURCE:?}"
test -n "${KANDEV_TEST_POSTGRES_DSN:?}"
test -s "${OIDC_ARCHIVE:?}"
test "${KANDEV_SSO_UPGRADE_POSTGRES_MAJOR:?}" = 19
e=${SSO_EVIDENCE_DIR:?}
go06() {
  (cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -overlay="${KANDEV_SSO_EDITOR_OVERLAY_FILE:?}" -timeout 120m -count=1 -json -run "$1" ./internal/backendapp)
}
go06 '^(TestSSOUpgradeComparatorRejectsUnapprovedDifferences|TestSSOUpgradeManifestPinsHistoricalRevision)$/^(order06|06)$' > "$e/negative.jsonl"
python3 .github/scripts/sso-test-results.py verify upgrade-negative-06 --jsonl "$e/negative.jsonl"
go06 '^TestSSOUpgradeCompatibility$' > "$e/upgrade-06.jsonl"
test "${KANDEV_SSO_UPGRADE_CANDIDATE_BINARY_OUTPUT:?}" = "$e/candidate-backendapp.test"
test -s "$KANDEV_SSO_UPGRADE_CANDIDATE_BINARY_OUTPUT"
python3 .github/scripts/sso-test-results.py verify upgrade \
  --order 06 --prior "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" --candidate "$(git rev-parse HEAD)" \
  --postgres-major "$KANDEV_SSO_UPGRADE_POSTGRES_MAJOR" --jsonl "$e/upgrade-06.jsonl" \
  --report "${KANDEV_SSO_UPGRADE_REPORT:?}" --checkout "$(git rev-parse --show-toplevel)" \
  --evidence-dir "$e" --editor-overlay "${KANDEV_SSO_EDITOR_OVERLAY_SOURCE:?}" \
  --candidate-overlay "${KANDEV_SSO_EDITOR_OVERLAY_FILE:?}"
```

For a focused SQLite rerun, pass one exact `--cell` value such as
`sqlite/local/tenancy-off` or `sqlite/legacy-plugin/tenancy-on`. The JSONL and
report must contain exactly the root and selected cell; the same independent
build-input and checkpoint checks apply. Omit `--postgres-major` for SQLite.
This profile diagnoses an individual cell and does not replace the required
ten-cell matrix. A selected PostgreSQL cell still requires its exact major.

Require TestSSOUpgradeCompatibility plus exactly the ten named cell paths
above. Require TestSSOUpgradeManifestPinsHistoricalRevision/06 and
TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06 with both
roots and exactly these comparator children:

```text
valid missing-archive altered-archive wrong-source missing-install
wrong-installed-binary missing-checkpoint missing-cell wrong-engine
wrong-prior wrong-control wrong-candidate wrong-overlay control-difference
candidate-control-difference auth-marker-value orgunit-marker-value mode-changed existing-row-changed
extra-install-row unexpected-table file-change setup-changed login-changed
cookie-changed pat-changed link-changed manual-grant-changed access-changed
restore-mismatch duplicate-retry missing-retry-effect extra-retry-effect
```

Require each cell report to contain exactly these checkpoint names:

```text
baseline base-control base-control-restart-1 base-control-restart-2 upgrade
restart-1 restart-2 unsupported-opt-in matched-prior-restore
auth-interrupt-before-commit auth-interrupt-retry-1 auth-interrupt-retry-2
auth-interrupt-after-commit-before-version-ack auth-post-commit-retry-1
auth-post-commit-retry-2 upgrade-installed restart-1-installed
restart-2-installed
```

Bind each checkpoint to its actual build source tree, binary and overlay
digests. Require measured auth v3 marker-row counts for the six isolated
pre-expansion interruption/retry checkpoints: zero before commit and one after
recovery and every subsequent retry. Require the exact reviewed archive length,
archive digest and package-tree digest in provenance and installed checkpoints.

For each of oidc, upgrade-negative-06 and upgrade, feed JSONL from
`go06 '^$'` to its verifier with otherwise valid arguments. Require exit 1
with missing required tests. Mutate one expected leaf at a time to missing,
duplicate and skip. Verify specific rejection even with a passing parent.
For upgrade require both installed and absent candidate checkpoints for
each matched comparison. Reject a report containing only one side.

Extend checker tests with passing fixtures and one mutation per failure.
Reject malformed, out-of-order, duplicate, skipped, no-match, missing parent,
wrong package, missing terminal or failed Go events, wrong browser project,
missing state, retry or empty selection. Require exact cells and checkpoints,
actual engine/version, build, source, overlay and installation provenance.
Mutate each digest, probe outcome, schema marker, restore result and access
decision while keeping success labels intact. Require specific rejection.
Retain sanitized JSONL, reports, controls, workflow SHA, job IDs, run attempt,
artifact IDs and verified hashes even on failure. Keep captures and binaries
private. Use attempt-specific paths under `~/.cache/kdev-control/runs/`,
record hosted proof and per-file hashes. Never upload secrets or raw archives.

## Files likely touched

Under `apps/backend/internal/` update orgunit/{sso_grants,store}.go,
auth/service_sso_refresh.go, backendapp/helpers.go, plugins/{config,sso_fence}.go
and secrets/value_revisions.go as needed for the scoped live check. Extend
backendapp/{sso_live_config,sso_refresh,sso_refresh_binding}_test.go.
Under `apps/backend/internal/backendapp/` extend auth_plugin_bridge_test.go,
sso_upgrade_harness_test.go, comparison, control and prior runner tests.
Add sso_oidc06_test.go, sso_managed_slot06_fixture_test.go,
sso_managed_slot06_cases_test.go, sso_upgrade_order06_test.go,
sso_upgrade_order06_runner_test.go and testdata/team-sso/upgrade-06/manifest.json.
Extend the listed browser fixture and desktop/phone specs, workflow, checker
and checker tests. Add the acquisition validator and tests named above.
Other scenario inputs are dependencies. Reconcile all inputs before proof.

## Dependencies

05-access-ui with current 01–05 receipts, parent-reviewed pins, producer
handoff, approved artifact transport, isolated HTTPS fixture and hosted runners.

## Risks

A fake live reader can mask a slot mismatch. A different binary or a
candidate-only baseline can produce convincing but irrelevant results.
Block on any missing prerequisite, unsupported control or unexplained delta.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md),
[design](../../specs/auth/system-design/team-sso.md), frozen producer inputs
above and the existing 05 compatibility and browser patterns.

### Package checks

Run from the root after collecting evidence. Report the scoped result and
any package blockers separately. A scoped pass cannot certify 07.

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
python3 scripts/plan.py next docs/plans/team-sso --only 06-official-oidc --json
python3 scripts/plan.py handoff docs/plans/team-sso --phase implement --base origin/main --summary
```

## Results

### Local implementation attempt · 2026-12-24

Implemented the managed-slot read-path fix: the authoritative binding join now
carries the raw client-secret ID, live checks require it to match the
manifest-declared persisted plugin slot, and pool-scoped revision reads keep
the guarded transaction context. Approval metadata is evaluated once per
distinct full tuple per read. Added SQLite/PostgreSQL cases for matching and
invalid slots, all access projections, rotation, manual access, reapproval,
fresh sign-in, transaction isolation and bounded live checks.

Focused local proof:

Private attempt bundle: `/root/.cache/kdev-control/runs/team-sso-06-implementation-20261224-9P2TK7/`.
It contains the exact SQLite JSONL, archive-install and plugin-slot JSONL,
checker logs, static-check logs, candidate input hashes and a `SHA256SUMS`
manifest.

- `cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -v -run '^(TestSSOManagedSlot06|TestSSOOIDCArchiveInstallBuffer)$' ./internal/backendapp` passed all 19 SQLite leaves and the exact-buffer install test. The 19 PostgreSQL leaves skipped because `KANDEV_TEST_POSTGRES_DSN` is not configured.
- `cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -run '^TestSSOConfigSecretRefRequiresTheDeclaredPersistedSlot$' ./internal/plugins` passed.
- `python3 .github/scripts/sso_test_results_test.py -v` passed 46 tests; `python3 .github/scripts/sso_oidc_archive_test.py -v` passed 12 tests.
- Read-only validation of the cached producer ZIPs matched both pinned ZIP digests and sizes and the unchanged package digest `6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1`. The cache does not supply the four independently fetched authenticated metadata records and does not establish an approved transport.
- `bash scripts/lint-go-changed` passed with zero issues. `python3 scripts/check-workflows.py .github/workflows/sso-account-lifecycle-validation.yml`, `python3 .github/scripts/lint-action-pinning_test.py`, targeted `zizmor`, document catalog validation, specification lint and `git diff --check` passed. `actionlint` is unavailable; the workflow check reported that limitation.

The implementation handoff remains invalid: `python3 scripts/plan.py next docs/plans/team-sso --only 06-official-oidc --json` and `python3 scripts/plan.py handoff docs/plans/team-sso --phase implement --base cabaad17fe37d17665789095db3683ad616fea60 --check-format --summary` both report stale implement receipts for Orders 01–05. No hosted job, CI dispatch, browser journey, integrated OIDC exchange or Order 06 upgrade matrix ran. Integrated execution remains blocked on owner-approved read-only transport for the pinned producer artifacts and an approved routable HTTPS issuer with its operator, runner/browser network policy, cleanup and TTL backstop. Refresh the prerequisite receipts through the separately authorized exact-head workflow before relying on them; do not dispatch it without that authorization.

### Local continuation · 2026-12-25

Added the Order 06 upgrade manifest routing and prior-source digest pins for
#6132 (`2fa6783a19bb5030ad2b17544837afc8cb75cf63`) and the clean main control
(`cabaad17fe37d17665789095db3683ad616fea60`). The manifest test checks both
revision pins and the actual SQLite/PostgreSQL fixture bytes against the
upgrade-01 hashes carried forward from Order 05.

Focused local proof:

- `cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -json -run '^(TestSSOUpgradeManifestPinsHistoricalRevision|TestSSOManagedSlot06|TestSSOOIDCArchiveInstallBuffer)$' ./internal/backendapp` passed. It covered the 06 manifest, archive-buffer install controls and 19 SQLite managed-slot leaves. The 19 PostgreSQL leaves skipped because `KANDEV_TEST_POSTGRES_DSN` is not configured.
- `python3 .github/scripts/sso_test_results_test.py -v` passed 60 tests; `python3 .github/scripts/sso_oidc_archive_test.py -v` passed 12 tests.
- Harness lint passed all 224 files and its test suite passed 27 tests. The workflow contract check passed; `actionlint` is unavailable. `bash scripts/lint-go-changed`, document validation, specification lint and `git diff --check` passed.
- The first harness lint invocation used the wrong path and failed. The corrected `.github/scripts/lint-harness-files.py --all` invocation passed.

Private evidence: `/root/.cache/kdev-control/runs/team-sso-06-implement-20261225-03/`
with `SHA256SUMS` digest
`3a214ae6bf851e2bbc7f0c1352cff0ad8a533512c9b66261f1676e1a18bf0605`.

The implementation handoff remains blocked: `plan.py next` and `handoff
--phase implement` still report stale implement receipts for Orders 01–05.
No hosted checks, browser journey, integrated OIDC exchange or Order 06
upgrade matrix ran. The verified private producer metadata and trusted artifact
transport are not available here, and no approved routable HTTPS issuer and
runner/browser network policy are confirmed. Refresh the prerequisite receipts
and resolve those infrastructure dependencies before integrated execution.

### Hosted prerequisite and managed-slot proof · 2026-12-25

Parent dispatched [run 51711581871](https://github.com/kdlbs/kandev/actions/runs/51711581871)
once on `ci/sso06-managed-c572a332`, commit
`7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2`, tree
`c572a3327a54fafe0d18b1aa1dbce22e9359279f`. All 14 jobs completed successfully:
the 12 Order 01–05 prerequisite jobs and the PostgreSQL 16 and 18 managed-slot
06 jobs. All 14 artifact ZIP digests and sizes matched, every retained
`SHA256SUMS` entry passed, and the exact committed checker passed 34 profile
and negative-control invocations. Each managed-slot artifact passed all 19
leaves. Browser evidence passed both projects; the seven changed captures
passed a separate visual recheck. The evidence ledger and visual delta report
are recorded in the plan's [verification results](plan.md#verification-results).

These receipts bind the c572 snapshot only. The current feature checkout has
different 01–05 input fingerprints, so its prerequisite gate remains stale.
The run did not execute the integrated Order 06 upgrade, protocol exchange,
package installation or settings browser journeys.

### Independent checker hardening · 2026-12-25

Added a regression for a malformed protocol `required` list containing an
unhashable JSON object. The first run exposed an uncaught `TypeError`; the
checker now validates that every required name is a string before building a
set and returns the expected protocol mismatch error.

- `python3 .github/scripts/sso_oidc_archive_test.py -v` passed 13 tests.
- `python3 .github/scripts/sso_test_results_test.py -v` passed 60 tests.
- The Order 06 comparator-negative and manifest selectors passed; the exact
  `upgrade-negative-06` checker accepted all 30 leaves.
- The cached producer validation and evidence ZIPs matched their pinned sizes
  and SHA-256 values. The current checker accepted the producer evidence ZIP
  and validated the unchanged package tar inside the validation ZIP.

Private logs, the local input snapshot and checksums are retained at
`/root/.cache/kdev-control/runs/team-sso-06-checker-hardening-20261225-01/`.
The four authenticated API metadata records remain unavailable here, so this
payload check does not claim a complete `validate_input` run or establish
approved transport. It does not revise or broaden the hosted c572 receipts.

### Offline host handoff control · 2026-12-25

Moved the exact-byte installation regression under the required
`TestSSOOIDC06/handoff` hierarchy. With `OIDC_ARCHIVE` set to the validated
producer tar, the exact buffer reached the installer unchanged. The actual
package installed at a path under the plugin root and its on-disk tree digest
matched the reviewed pin. The loaded identity and `SSOV2PackageDigest` agreed;
disable and restart advanced the runtime generation while retaining the same
digest and installed bytes. Truncated, appended and same-length trailer-changed
buffers were rejected before any installer call.

From `apps/backend`:

```bash
unshare -n -- env OIDC_ARCHIVE=/root/.cache/kdev-control/runs/team-sso-06-acquisition-20261225-01/oidc-validation.tar.gz \
  go test -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -json -run '^TestSSOOIDC06$' ./internal/backendapp
```

The command passed the root, `handoff` parent and all four leaves. This is the
independent archive handoff slice only; it does not certify the full
protocol-old-host or settings matrix.

### Offline producer acquisition · 2026-12-25

The reviewer supplied the verified six-file input directory at
`/root/.cache/kdev-control/runs/oidc-producer-handoff-51304292859-FmjikHK4/input`.
`input.SHA256SUMS` matched SHA-256
`7e04970225ad54bee9431ee9a3c72be5d6bd892bdd48922b056a4556edc9cae8`, and all
six listed files passed checksum verification. The current checkout checker
(SHA-256 `28cc9a7e67411b18dde9afa0ee38e0f3cec41a808fa99fff878c4cc9ccde7041`)
accepted the authenticated records and both pinned ZIPs in a clean environment.
It emitted a private 30,950,541-byte archive with SHA-256
`6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1`, matching
the reviewed member and package-tree pins.

Two disposable negative controls were rejected before output creation: a
mutated job attempt and a one-byte mutation to the validation artifact ZIP.
The exact tooling commit `2414ef406edbf9efdad0f32394a96f1385e61e52`
(pluginsdk tree `1210d553e62977f38a6c7df9581153273931c180`) also accepted the
archive with `cmd/plugin-package-verify`. It ran using cached Go 1.26.0 with
`GOWORK=off`, module proxy disabled and an isolated network namespace.
The complete local run is retained at
`/root/.cache/kdev-control/runs/team-sso-06-acquisition-20261225-01/` with a
private checksum manifest. This proves offline acquisition validation only;
it does not establish an approved hosted transport or routable issuer.

### Local host and browser continuation · 2026-12-25

Extended the issuer-independent host settings cases. `stale-finish` now holds
Finish across the normal configured-slot rotation, then checks that the held
finish cannot commit and that the host session remains intact while managed
access is revoked. `stale-callback` checks a callback delivered after rotation
and verifies that links and successful sign-in audit rows do not change.
`retry` rejects a forged packaged enum without writing config or secrets, then
accepts a corrected save and verifies the stored setting and vault value.
The browser fixture and package manifest schema remain tied by
`settings/browser-schema`.

Fresh proof against the formatted worktree is retained separately at
`/root/.cache/kdev-control/runs/team-sso-06-focused-20261225-ZuxKVh/current-final-20261225-01/`.
Using the verified archive SHA-256
`6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1`, the
ordinary no-flag invocation skipped the OIDC integration root, opt-in with a
missing `OIDC_ARCHIVE` failed closed, and the opt-in isolated run passed all 54
issuer-independent leaves with `verify oidc-offline`. A separate isolated
handoff run passed exactly `exact`, `truncated`, `appended` and
`trailer-changed`, with no skips. The strict result-checker suite passed 65
tests and archive-checker suite passed 13 tests. The standalone Order 06
candidate installation checkpoint and exact comparator/manifest negative
checker also passed.

The desktop `auth` and phone `mobile-chrome` settings specs each passed once
with zero retries. The fresh reports and 16 captures passed `verify
oidc-browser`, which decoded and mapped each image. Playwright writes a hidden
`.last-run.json` into each output directory; that transient runner file was
removed from the private capture roots before strict verification. The retry
frames show corrected `groups` scope and keyboard focus on the reachable Retry
button while the Save rejection remains a mock. The supplemental anonymous
login frames show the next sign-in screen and a mocked provider link; they do
not claim a live issuer exchange. The separate parent runner check remains
45/45 at
`/var/tmp/oidc06-runner-WFTSDO/test.log` (SHA-256
`f2f04ee737de141c1d5a8533d54c3b4d447e50eecf242f95bf07e9b9322fbcdd`).

Keep the independent visual records scoped to their captured inputs. The
earlier report `/root/.cache/kdev-control/runs/team-sso-06-independent-settings-recheck-hgURgIA7/independent-settings-06-recheck.md`
(SHA-256 `a125cb458f5a88890860af2bf23b224f6230cb59926e497faf08b262a7ae8071`)
reviews its own 14-image capture set and is not a verdict on this run. The
later independent report `/root/.cache/kdev-control/runs/team-sso-06-ui-independent-recheck-DIj6f3N6/independent-coverage-approval-visual-review.md`
(SHA-256 `0159f9d8f4c0baed78cd28676c6b0281f0aa2f0d3d03913347ece068a2f727d2`)
checks the separate 14-image map `32161a2eccaa72be4130616a3f4ca8a6e147d43ca63e40bfa26c920deb76e61c`.
That browser run used `--no-build` at 15:10 UTC; the later 15:45 source
manifest did not bind the host and web binaries used by the run. Keep its
visual findings and provenance separate from r3.

The r3 evidence bundle records 57 changed and untracked paths. Its source-tree
digest is `96040f29a28105ef66cd1c0425edc80db5ce3d710e728f6bb0bbdcf1d2f5dee5`;
its inventory file SHA-256 is
`db786bbb2580fa2cee371d6171a6108907f7b2afc3c1b36a000c65782c85da0d`.
The exact reports and 16-image capture map are retained under
`/root/.cache/kdev-control/runs/team-sso-06-followup-20261225-TC8BYbQm/final-evidence/browser/oidc-browser-r3/`;
their map SHA-256 is `daeee91237accc6783885853efd5b89575063957c97276bcc4a0b90c0fdd4a7d`,
desktop report SHA-256 is `5498b21b75854b3c698d1b6b83d0e3523baee8a557f386ba54e337a065ae54df`,
and phone report SHA-256 is `6c7a91c4b941331baff67030ac8dd74c801cdbedd38d6beeed00f5ef80467da6`.
The build receipts in that bundle record backend input/output
`1c1742078200c3b793c70e70ee470db1a687dbad4f845c7db2e5ae678d9bdb58` /
`11d7a8775a5b2a58860006ed18eb5bdabf8a32b5ffbd39780d1ac13e2e5cf018`, plugin
`fb490b9cb0d67be10f4aacad403ab7fec417df88b0baabb240e00ab5e5e62c25` /
`a90781bb112ca8a6bc559cfa0d0eaa43e3b6fcd300b7b47dfbcb29a96d6ecc54`, and web
`06e563508c7b8cac9469a886caf27a741ca297c5c30f2a8629a0047196eee531` /
`d1003f944cde04d4b2c7254861c15d68ec27069d700c37a17466b09ce6c7b13b`.
Independent review of this exact r3 capture set passed simplicity and visual
quality for all 16 frames. The report
`/root/.cache/kdev-control/runs/team-sso-06-r3-independent-visual-VwpE7qL7/independent-r3-visual-review.md`
(SHA-256 `921b359f4f696cd7b2f650b66cf614b28f10403b2b4b2292af7d4c3b5d05af49`)
and audit
`/root/.cache/kdev-control/runs/team-sso-06-r3-independent-visual-VwpE7qL7/visual-audit.json`
(SHA-256 `dc6a8409d83b4f20e66493af8b2c038c99382e0970e878c6cdfdfdb05bc3215e`)
bind to the original bundle ledger
`8f3fc93aa38552a15defb23743d5121b86d061647276ca8912a586b491569669`.
The reviewer confirmed the input and build receipt hashes, the no-toast Retry
view, the approval controls and the separate keyboard-focused sign-in view.
The original bundle remains preserved at its review-bound ledger and all 98
entries pass. Its `context.json` intentionally retains the historical typo;
do not use that original field for package identity. The package-identity
handoff is the parent's separate [corrected evidence copy](/root/.cache/kdev-control/runs/team-sso-06-r3-parent-5gaQc49G/evidence/README.md),
with [corrected context](/root/.cache/kdev-control/runs/team-sso-06-r3-parent-5gaQc49G/evidence/context.json)
and [checksum ledger](/root/.cache/kdev-control/runs/team-sso-06-r3-parent-5gaQc49G/evidence/SHA256SUMS).
Its ledger digest is
`b072016f3b37f03ae11c1fdec42c79d3116dd8d2f1ae8426fa4605617f12abbf` and all
98 entries plus the detached seal pass. Only `context.json`'s package-tree
field and the copy's checksum files differ from the original evidence. The
corrected 64-character tree digest matches the pinned Go constant and archive
contents. Use that corrected copy for package identity. Physical keyboard
overlay behavior and live provider sign-in remain unverified.

The full `verify oidc` hierarchy remains strict at 80 leaves. The host test
tree still lacks the 24 exchange leaves and the Start-time `invalid-scopes`
and `offline-access` leaves. An isolated probe of those scopes against a
reserved `.invalid` issuer returned `plugins.ErrSSOV2Unavailable`; it did not
prove scope rejection or zero provider traffic. Keep those checks behind the
approved routable issuer. No full OIDC exchange or ten-cell Order 06 upgrade
matrix ran.

The workflow audit and review-only proposed job shape are retained outside the
repository at
`/root/.cache/kdev-control/runs/team-sso-06-focused-20261225-ZuxKVh/current-followup-20261225-01/hosted-jobs-review.md`
(SHA-256
`1c095918a0789a21741d2536182e1847b92190e0af4538cbd98100ded3de2091`). The
current workflow still has no OIDC acquisition, archive, exchange, settings
browser or Order 06 compatibility job. This checkout lacks an owner-approved
read-only artifact transport and an approved routable HTTPS issuer with
operator, network, cleanup and TTL controls. No workflow job was enabled or
dispatched. Implementation handoff also remains blocked on stale 01–05
receipts for the current inputs.

### Focused harness and persistence recheck · 2026-12-25

The host failure path now reopens the persistent auth store and service after
the simulated runtime restart failure. It verifies the binding remains
suspended, pending and unapproved, managed access stays revoked, manual access
and an existing host session remain valid, and local password sign-in still
works. The admission, administrator and unit policy mutations independently
compute the sorted unique required-group union and its digest, including each
new group. Live legacy route and callback checks use the registered host
handler and prove no v2 package dispatch, callback cookie or login-bridge call.

The regular manifest test no longer asks Git for an Order 06 historical blob.
The source-digest helper has positive and wrong-pin negative tests, and
`preparePriorBinary` keeps those exact pins mandatory in the full-history
Order 06 path. The current test sources also pass from a depth-one checkout
whose historical Order 06 blob is absent. Full-history integration remains
unexecuted here.

The newly retained focused evidence is under
`/root/.cache/kdev-control/runs/team-sso-06-followup-20261225-TC8BYbQm/final-evidence/`.
It binds the current changed and untracked source inventory, local tool/build
inputs, raw test outputs, the producer archive pin, both Playwright reports,
all 16 captures and their checker-generated map. The isolated `TestSSOOIDC06`
run passed all 54 issuer-independent leaves; the default invocation skipped
the root, and explicit opt-in without the archive failed before its leaves.
The exact, truncated, appended and trailer-changed handoff leaves passed in
the opt-in run. The standalone Order 06 package installation/checkpoint and
the shallow manifest/source-digest test passed. The browser test is a
mocked-host visual and keyboard check, not an actual sign-in.

No remote operation ran. The full protocol exchange, Start-time
`invalid-scopes` and `offline-access` controls, hosted transport and ten-cell
Order 06 upgrade matrix remain blocked by missing approved infrastructure and
the stale current-checkout 01–05 receipts.

### Historical overlay and negative-selector correction · 2026-12-25

The focused control-overlay regression first failed with the reproduced
compiler error: the candidate overlay supplied `sso_upgrade_cells_test.go`,
whose Order 06 branch called the absent `runSSOOrder06UpgradeCell`. The
correction keeps each pinned control's own cells, comparators and order tests.
Prior and control builds now share a narrow test-helper overlay; the only
production-path replacement remains the deterministic fixed-time
`internal/editors/store/sqlite.go` test overlay. The structural regression
checks the order-to-control mapping for 01–06 and that the historical maps do
not replace candidate production sources or inject the Order 06 dispatcher,
comparator or runner.

The isolated control compile passed for every distinct pinned control revision
used by orders 01–06. It runs the same `go test -p=1 -trimpath -tags fts5
-overlay ... -c` command used by `prepareControlBinary`. The first narrowed
attempt is retained separately; it exposed missing helper dependencies from
still-overlaid candidate order-specific tests, which were removed from the
historical control overlay before the passing run.

Order 03 now skips both Order 05 and Order 06 comparator/manifest subtests.
Order 04 excludes Order 06. A separate Order 06 workflow step selects only the
comparator and manifest controls, verifies the exact result tree with
`upgrade-negative-06`, and proves a no-match run is rejected. Checker
regressions reject Order 06 leaves from both the Order 03 `unit-grants`
contract and the Order 04 `refresh` contract.

The actual 03 and 04 Go selectors passed the local scope assertions: expected
in-scope cases were selected and no Order 06 cases appeared. Those local runs
had no PostgreSQL DSN, so PostgreSQL-specific 03/04 cases skipped and these
outputs are selector evidence only. With `OIDC_ARCHIVE` explicitly unset, the
Order 06 comparator/manifest selector passed the exact checker; its separate
no-match checker returned the expected exit 1. The full result-checker suite
passed 67 tests. Private logs and JSONL are retained at
`/var/tmp/sso06-overlay-red.Hb3D8C`,
`/var/tmp/sso06-overlay-controls-final.pgDn94` and
`/var/tmp/sso06-selector-proof.rnM3ly`.
The source-bound, checksum-sealed handoff copy is retained at
`/root/.cache/kdev-control/runs/team-sso-06-routing-correction-20261226-T4WbNb/`.

`python3 scripts/check-workflows.py .github/workflows/sso-account-lifecycle-validation.yml`
passed its YAML and embedded-script checks; `actionlint` is unavailable and
there is no dedicated contract-test file for this workflow. The implementation
handoff still reports stale receipts for Orders 01–05. The hosted 01–05 plus
managed-slot refresh, integrated Order 06 matrix and any external issuer
execution remain separate; no remote action ran.

### Order 06 runner and report verifier · 2026-12-26

Order 06 mainline capture now selects strict post-05 parity at every matched
startup count and records an explicit zero schema delta. Candidate-without-
package checkpoints retain their snapshots before mutating login probes. The
installed path pairs upgrade, restart-1 and restart-2 with control boot counts
1, 2 and 3. The separate local-session continuity probe proves a password
session survives restart on its own database copy. The installed checkpoint
path keeps its candidate rows intact and compares each startup with the control
snapshot for that same boot count. Final package validation uses control boot
3.

The runner now includes all six auth v3 interruption and retry checkpoints on
separate pre-expansion copies. It measures the count of auth v3 schema marker
rows at each checkpoint: zero on rollback before commit and one after recovery
and each later retry. The report binds every checkpoint to build source-tree,
binary and editor-overlay hashes; package evidence includes the reviewed
archive byte length, digest and package-tree digest.

Order 06 report validation now requires exact baseline/control/candidate
checkpoint semantics, admin/login/credential outcomes, the requested
PostgreSQL major (16 or 18), paired package checkpoints and complete provenance.
Its Go JSONL verifier rejects wrong-package results, package failures,
duplicate runs, extra leaves and out-of-order events. It also requires the
package start before the test hierarchy and the package pass after every test
terminal event. The 01–05 event verifier path remains unchanged.

Focused local verification passed:

- `cd apps/backend && go test -p=1 -parallel=1 -tags fts5 -count=1 -run '^(TestSSOOrder06MainlineControlRequiresStrictZeroDelta|TestSSOOrder06PreExpansionFaultRetriesMeasureOneAuthV3Effect|TestSSOOrder06RestartParityPreservesPersistedLocalSessionAndIsolatesProbeWrites|TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06|TestSSOUpgradeManifestPinsHistoricalRevision/06)$' ./internal/backendapp`
- The exact Order 06 comparator and manifest selector emitted JSONL accepted by `upgrade-negative-06` with all 33 negative-control leaves.
- The Order 06 event checker regression first accepted synthetic logs with a late package start and early package pass; after the fix, both cases were rejected.
- `python3 .github/scripts/sso_test_results_test.py` passed 71 tests, including malformed report and event controls for the review findings.
- `git diff --check` passed.

The focused Go tests cover SQLite locally, including an actual v3 rollback and
two retries, persisted local-session continuity across restart, and probe-write
isolation. With no opt-in flag, `TestSSOOIDC06` skipped at the root; with the
opt-in flag and no archive it failed closed before any leaves. The verified
30,950,541-byte producer archive then passed all 54 issuer-independent
`TestSSOOIDC06` leaves through `oidc-offline`, including each exact, truncated,
appended and trailer-changed handoff leaf. The standalone candidate
installation checkpoint passed against SQLite. Both archive runs used an
isolated network namespace with loopback only, `GOPROXY=off`, and private
`TMPDIR`/`GOTMPDIR` under `/var/tmp`. The first combined attempt using
the default `/tmp` failed while linking the pinned old-host build because that
filesystem had only 1.7 GiB free; the retained rerun on `/var/tmp` passed.
`KANDEV_TEST_POSTGRES_DSN` is absent, so no PostgreSQL or ten-cell Order 06
matrix ran. The implementation handoff remains blocked by stale
01–05 receipts; hosted execution and external issuer checks remain separate.
Focused source and logs are retained at
`/root/.cache/kdev-control/runs/team-sso-06-harness-review-20261226-attempt3/`.

### Canonical Order 06 SQLite digest recheck · 2026-12-26

The first focused harness run passed the strict Order 06 checkpoint comparisons
but failed the final aggregate digest comparison for `auth_sessions`: both
sides contained three rows, while the cross-driver snapshots exposed columns
in a different order. Order 06 now fingerprints table values by sorted column
name; earlier orders retain their existing digest. The regression
`TestSSOOrder06TableDigestsIgnoreColumnOrder` covers equivalent rows with
reordered columns and proves that changing `auth_sessions.user_id` or
`auth_sessions.credential_provenance` still changes the digest.

A later audit of the earlier sealed local report found a separate
`restart-1` mismatch (`460a9199` versus `8d791e77`) with matching probe
digests. That is pre-canonical failure evidence, not the later run-14 pass.
The recorded mismatch is in `auth_sessions`; the old snapshot uses `SELECT *`
column order and `expandSSOSessionColumns` adds `sso_browser_sha256`,
`sso_generation` and `credential_provenance` by iterating a Go map. The
retained failure report contains aggregate digests, not session rows. The
canonical path sorts column names and permutes row values by the same indexes,
so this nondeterministic physical order does not change parity and value
changes remain visible.

On local candidate `e8bf092ca3a00ee61bc3359b577f048f5505c39d` (tree
`8cf264727b8580c718092a6fdde1eaee6da00517`), the same SQLite
`local/tenancy-off` cell passed in isolated run 14 with 18 checkpoints. The
run used the exact pinned prior and control, the verified producer archive,
`unshare -n` and `GOPROXY=off`. It checked zero-delta control startup, strict
candidate parity at boot counts one through three, installed package parity at
each matching count, a directly empty approval ledger at each installed
checkpoint, and persisted local-session continuity on a separate database
copy. The six measured auth v3 effects were `0, 1, 1, 1, 1, 1` for the
interruption and retry checkpoints. Run 13 is retained as the red result.

The exact Order 06 comparator and manifest selector passed its checker, and
both package-start-late and package-pass-early mutations were rejected. The
Python result checker passed 74 tests. `TestSSOOIDC06` passed all 59
issuer-independent leaves with the verified local archive; ordinary invocation
skipped the opt-in root and explicit opt-in without an archive failed before
any leaf ran. Evidence is sealed at
`/root/.cache/kdev-control/runs/team-sso-06-harness-corrections-20261226-v5/`;
the handoff report SHA-256 is
`00bb84db7a6133aaedbc6f1df03173346208eab5fb72f30b71559a132464b5be`, and the
seal SHA-256 is
`9ceeb855fc8668db45a0e163c708331d6d31d790182b27a7610c035cf3b4d7b3`.

This focused result does not cover the ten-cell SQLite/PostgreSQL matrix or
issuer exchange. Orders 01–05 remain stale for the current inputs, so the
implementation handoff and any hosted refresh remain blocked pending the
separate prerequisite review and authorization.

### Policy editor reapproval lint and regression · 2026-12-26

The normal web lint hook found the policy editor above its function-size limit
and a duplicated test selector. Extracted the reapproval notice state and
approval wrapper into `useCoverageReapproval`, then named the repeated test
selector and password fixtures. The existing reapproval tests continue to
cover successful approval, preservation of an unrelated draft and clearing the
notice after renewed suspension, binding replacement or revision change.

On local candidate `d3017b89b012c5eea28b5b1de1c403428fcd7e17` (tree
`925c701c832217717dc7dda65880cada5ce321ca`),
`pnpm exec vitest run components/settings/sso/sso-policy-editor.test.tsx`
passed all 5 tests. The changed-file Oxlint check and formatter check passed.
The normal pre-commit and commit-message hooks passed with `bypass: false`;
the private hook log is included with the focused test output in the current
handoff bundle.

### Order 06 report and overlay provenance correction · 2026-12-26

The legacy-mode baseline now requires the host probe's actual successful
result, `ok:seed-user-legacy`. The matched prior restore records its reference
table count, canonical table digest and home-file digest from the historical
prior snapshot at the same startup count. The checker binds the restore to
those values and to the matching zero-delta control checkpoint. Regression
cases reject the old `accepted` value and valid-format replacement reference,
table and file digests.

The report collector now requires the exact eight prior/control overlay
replacements and the single candidate editor-clock replacement. It checks each
replacement target against the candidate Git blob, verifies pinned source
inputs against their historical Git blobs when those temporary files remain,
and rejects malformed or extra map entries. The historical build tree may be
removed by Go test cleanup before report collection; its overlay path and
pinned Git source remain bound in that case. The documented CLI invocation
now supplies the checkout, evidence directory and both overlay paths, and
checks the candidate binary output before validation.

Local verification on the sealed source candidate passed the complete result
checker suite (76 tests). A focused source-collector replay accepted the prior
archived build inputs with eight replacements per historical overlay and one
candidate replacement; it read the recorded legacy result from the prior
SQLite cell. The synthetic CLI regression accepted the actual legacy value
and rejected an incomplete overlay and changed restore digests. A separate
Git-blob hash regression rejected changed replacement bytes. The archived
SQLite report and build outputs remain historical evidence: this checker
correction did not rerun or relabel the runtime test.

The updated source snapshot and logs are retained at
`/root/.cache/kdev-control/runs/team-sso-06-harness-corrections-20261226-v7/`.
The stale 01–05 prerequisite receipts still block implementation handoff. The
ten-cell SQLite/PostgreSQL matrix, issuer exchange, approved transport and
routable issuer remain open. No remote action ran.

### Rebase onto the PostgreSQL 19 CI baseline

Rebased the local implementation onto main at
`0b859feca5c1d1e73233fca028958d0e922bd9e5`. Its SSO workflow runs the
01, 04 and 05 historical matrices on PostgreSQL 19. Order 02 retains a
separate recovery helper build. Order 03 retains its focused grant checks.
The 06 comparator and managed-slot selectors now share the PostgreSQL 19
focused prerequisite job. The three SSO path filters include the new OIDC
test inputs and host paths. The recovery checker requires the autovacuum-worker case added by #6306.
The old PostgreSQL 16 and 18 receipts retain their original provenance.

The rollback reconciliation adds distinct 1/1 and 2/2 install and restart
controls beside the historical 3/2 comparison. It moves the migration fault
checks to explicit offline preparation and adds a local operator draft
capability assertion after preparation using the pinned development package.
The workflow contract and admission suites passed locally. The implementation
handoff still reports stale Orders 01–05 receipts. The focused SQLite run passed all 13 leaves with separate 1/1 and 2/2
inactive package controls and the prepared 3/2 draft eligibility check.
The strict 06 selector accepted 34 leaves. The offline archive checker
accepted all 54 required leaves, including the source-built older-host
floor and all four archive handoff controls. Both browser layouts passed on
their first attempt with fresh candidate builds. The strict capture checker
validated 16 images after moving Playwright's hidden run metadata outside the
upload root. The test asserts the draft action is unavailable before
preparation and visible in the simulated prepared state. Live exchange and
the hosted matrix remain open.

```json
[{"id":"managed-slot-06","observed":"Exact hosted evidence passed; see the linked scenario proof ledger.","evidence":["/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/06-receipt-proof.json"],"revision":"58f4a30077aad7d7a2603b6036728ec318e3d6d3","attempt":1,"digest":"912f4631524d414c001f1aa5a91961781101c921d3321cd0a59557b8072ee5ee","verdict":"pass","proof_kind":"hosted","sha256":{"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/06-receipt-proof.json":"3de52913fc793f030b1942b94972a425ba9231ffd3ef2a1bb5b98926647a4011"}}]
```

## Resume

```json
{
  "code_complete": false,
  "progress": "Rebased Order 06 on the post-rollback and PostgreSQL 19 CI baseline. Added explicit preparation retries and separate 1/1, 2/2 and 3/2 controls. Fresh runtime proof remains open.",
  "files": "apps/backend/internal/backendapp/sso_upgrade_order06_runner_test.go, apps/backend/internal/backendapp/sso_upgrade_order06_test.go, apps/backend/internal/backendapp/sso_upgrade_cells_test.go, .github/scripts/sso-test-results.py, .github/scripts/sso_test_results_test.py, apps/web/components/settings/sso/sso-policy-editor.tsx, apps/web/components/settings/sso/sso-policy-editor.test.tsx, docs/plans/team-sso/task-06-official-oidc.md, and the other 51 source paths in the final snapshot",
  "evidence": "/root/.cache/kdev-control/runs/team-sso-06-harness-corrections-20261226-v7/review-handoff.md, snapshot.json, source-59.tar, checker-suite.log, actual-overlay-collection.log, and SHA256SUMS; prior Go runtime evidence remains separately sealed in v5",
  "remaining": "Independent review is pending. The 28 active Orders 01–05 receipts are stale for the current inputs. The ten-cell SQLite/PostgreSQL 19 matrix, 24 issuer-exchange leaves, Start-time invalid-scope and offline-access controls, and approved artifact transport and routable issuer evidence remain open.",
  "next": "Use the retained local profile proof for review. After authorization, refresh the active prerequisite scope once and keep the packaged historical matrix and live exchange separate."
}
```
