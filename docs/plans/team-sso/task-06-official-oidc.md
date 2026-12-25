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
        "isolated SQLite and PostgreSQL 16/18",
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
      "setup": "Historical populated copies, isolated SQLite and PostgreSQL 16 and 18",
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

For the future 06 workflow run separate focused jobs on PG16 and PG18 with SQLite in each job,
use the existing isolated DSN and checkout controls. Set EXPECTED_CANDIDATE_SHA from the trusted event head. Keep the focused step
independent of artifact acquisition. Include the db, secrets and affected
host paths in workflow filters. This check is outside the 01–05 refresh.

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
| Invalid scope, retry reachable | desktop-retry.png | phone-retry.png |
| Changed set, suspended and review action | desktop-suspended.png | phone-suspended.png |
| Fresh approval, sign-in required | desktop-reapproved.png | phone-reapproved.png |

For each layout independently tab through the form in field order, check
visible focus and accessible names, error association and live announcement,
and verify focus returns after dismissing review. Scroll every control into
view, check its bounding box within viewport and center hit target, no
overlap with navigation or keyboard, no horizontal overflow with long IDs.
Exercise phone back and touch actions. Inspect all seven images per layout
against the preview and state assertions. Record separate visual and
usability verdicts, including clipping, contrast and focus observations.
No desktop result can close a phone surface.

```bash
set -euo pipefail
test -s "${OIDC_ARCHIVE:?}"
e=${SSO_EVIDENCE_DIR:?}
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -json -run '^TestSSOOIDC06$' ./internal/backendapp) > "$e/oidc.jsonl"
python3 .github/scripts/sso-test-results.py verify oidc --jsonl "$e/oidc.jsonl"
e="$SSO_EVIDENCE_DIR/browser"
mkdir "$e"
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run i18n:check && pnpm exec playwright install --with-deps chromium)
make -C apps/backend build-dev e2e-plugin-package build-e2e-sso-fixture
make build-web-e2e
(cd apps/web && PLAYWRIGHT_JSON_OUTPUT_FILE="$e/desktop.json" pnpm e2e:raw --project=auth e2e/tests/auth/team-sso.spec.ts --grep '@sso06-settings\b' --retries=0 --reporter=json --output "$e/desktop")
(cd apps/web && PLAYWRIGHT_JSON_OUTPUT_FILE="$e/phone.json" pnpm e2e:raw --project=mobile-chrome e2e/tests/auth/mobile-team-sso.spec.ts --grep '@sso06-settings\b' --retries=0 --reporter=json --output "$e/phone")
python3 .github/scripts/sso-test-results.py verify oidc-browser --desktop "$e/desktop.json" --phone "$e/phone.json"
```

Run checker self-tests with each of the 14 captures removed, duplicated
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
  python3 .github/scripts/sso-test-results.py verify oidc-browser --desktop "$desktop" --phone "$phone" > "$n/$layout.log" 2>&1 || status=$?
  test "$status" -eq 1
  grep -Fq "$project: no browser tests collected" "$n/$layout.log"
done
```

Retain only reviewed sanitized files in the browser upload root, including
the two reports, capture map and 14 PNGs. In an always step after validation,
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

Extend the 05 runner and workflow pattern with order 06 PG16 and PG18 jobs,
each also running SQLite. Pin prior #6132 squash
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
Require rollback before commit, exactly one marker after recovery and no
repeated effects. Keep auth marker 3, unit marker 2 and legacy mode on
normal boots. No new schema delta. Allow only the specific new plugin
record and its files with validated values. Compare keyed counts and digests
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
e=${SSO_EVIDENCE_DIR:?}
go06() {
  (cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -overlay="${KANDEV_SSO_EDITOR_OVERLAY_FILE:?}" -timeout 120m -count=1 -json -run "$1" ./internal/backendapp)
}
go06 '^(TestSSOUpgradeComparatorRejectsUnapprovedDifferences|TestSSOUpgradeManifestPinsHistoricalRevision)$/^(order06|06)$' > "$e/negative.jsonl"
python3 .github/scripts/sso-test-results.py verify upgrade-negative-06 --jsonl "$e/negative.jsonl"
go06 '^TestSSOUpgradeCompatibility$' > "$e/upgrade-06.jsonl"
python3 .github/scripts/sso-test-results.py verify upgrade --order 06 --prior "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" --candidate "$(git rev-parse HEAD)" --jsonl "$e/upgrade-06.jsonl" --report "${KANDEV_SSO_UPGRADE_REPORT:?}"
```

Require TestSSOUpgradeCompatibility plus exactly the ten named cell paths
above. Require TestSSOUpgradeManifestPinsHistoricalRevision/06 and
TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order06 with both
roots and exactly these comparator children:

```text
valid missing-archive altered-archive wrong-source missing-install
wrong-installed-binary missing-checkpoint missing-cell wrong-engine
wrong-prior wrong-control wrong-candidate wrong-overlay control-difference
auth-marker-value orgunit-marker-value mode-changed existing-row-changed
extra-install-row unexpected-table file-change setup-changed login-changed
cookie-changed pat-changed link-changed manual-grant-changed access-changed
restore-mismatch duplicate-retry
```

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
