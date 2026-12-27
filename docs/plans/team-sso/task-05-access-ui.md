---
id: "05-access-ui"
specification_version: 1
title: "Configure and inspect team access"
status: done
wave: 5
depends_on: ["04-refresh"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-005
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-005.1
  - AC-AUTH-SSO-005.2
  - AC-AUTH-SSO-005.3
  - AC-AUTH-SSO-005.4
  - AC-AUTH-SSO-005.5
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 05: Configure and inspect team access

## Summary

Give the independent local operator a responsive place to stage a binding,
review exact group coverage and inspect or revoke managed access. Give
members a separate explicit connection flow and a usable password path
through provider failure. Preserve unactivated behavior with populated
upgrade evidence before handing the host contract to integrated order 06.

## In scope

1. **Stage and update policy.** Add Single sign-on under the existing Access
   Control settings group at the proposed `/settings/sso` route. Use an
   auth-owned capability to hide the entry and guard direct navigation.
   Read from `GET /api/v1/sso/admin/bindings`; reuse its `PUT .../:binding/policy`
   for revision-checked saves. Add the operator-only draft creation and
   recovery check to these controls. Validate completed setup, real local
   password cookie session, fresh password proof for sensitive actions,
   canonical same-origin HTTPS, fixed scope, and compatible installed
   adapter identity before effects. Refuse PAT, legacy/SSO session, mapped
   administrator, unit manager, regular member and synthetic admin. With
   Organizations off, require persisted manual local admin and instance
   scope. With Organizations on, require local instance operator and an
   eligible fixed tenant. Recheck under the shared writer. Route v2 draft
   and approval through the independent operator predicate in legacy mode
   as well. Cover plugin or vault writes that can replace the selected
   adapter or settings with the existing fence before effects. Refuse
   approval if another authority can still change those live inputs.
   Legacy provider operations retain their existing contract.
2. **Draft and coverage.** Use the existing binding and revision rows for a
   disabled, unapproved draft. Allow staged policy with incomplete provider
   readiness after shape and scope validation. Recheck active tenant,
   deletion intent and standard unit targets at every save and approval.
   Pending draft targets confer no reach or live deletion restrictions.
   Show scoped eligible units and the canonical callback after draft creation.
   Accept exact domain and group admission rules, independent narrower
   org-admin rules in organization scope, and viewer, collaborator or
   maintainer unit rules. In group-only admission, keep admission groups
   disjoint from admin groups as required by the existing validator. Refuse
   unsupported roles and root, personal, missing, foreign or
   deleting targets. Preserve existing rule identity and validation rules.
   Keep the editable policy above the responsive view branches. Preserve
   nonsecret edits on 400, 409 and retryable failures. Offer a current revision
   readback with explicit choice to keep/reapply edits after review or discard
   them. Clear password or replacement secret after submission or dismissal.
   Show distinct inactive, ready-for-cutover, active, suspended and disabled
   states from server readback. Save and approval in legacy leave discovery,
   sessions, setup and access intact.
3. **Live revision safety.** Review the exact sorted group union, added and
   removed IDs and the immediate binding-wide effects before apply. Keep
   config input and policy acknowledgement separate. The proposed
   `coverage_sha256` auth revision column is `TEXT NOT NULL DEFAULT ''`;
   no approval backfill. Compute and compare the coverage value server-side
   under the existing lock order. Bind the fresh approval to the emitted
   exact set, displayed revision, current package, config and slot. The
   adapter setting `group_coverage_confirmed` cannot approve the core policy.
   A changed union saves a suspended revision atomically with invalidation
   and audit. Duplicate use of an ID across policy sections and row order
   leave the union unchanged. A genuine same-set policy edit revokes
   authority and advances the revision while carrying valid coverage
   forward. A no-op keeps the revision. Returning to an old set after
   suspension still requires explicit reapproval. Block approval while a
   config writer is pending or live readback disagrees. A fresh request
   after reapproval can start sign-in; old sessions and snapshots cannot
   regain managed authority through approval alone.
4. **Inspect access.** Use the existing Unit members entry point and
   `GET /api/v1/units/:id/members`. Add a scoped unit-manager projection
   alongside the existing effective-member response so old consumers keep
   their active rows and meaning. The manager view groups each account by
   manual role and managed source, including retained expired/revoked
   rows. Show effective role for this unit using the same eligibility
   and rank as the host. Requery at the displayed deadline and on return
   to the view. A workspace continues to evaluate its independent
   direct and inherited rights through the existing resolver. Unit writes
   address only the manual row. The provider and last refresh/deadline
   labels use text and server UTC timestamps. Read back after writes and
   reload. The operator uses the 04 link read and revoke
   controls and can disable the selected binding. Confirm the scope
   (one link or the whole binding) and the loss of current managed rights.
   Link revocation retains the connected identity and independent access.
   Access Control can direct an operator to existing scoped cleanup
   for retained references or user disable for full offboarding.
5. **Connect and recover.** Keep legacy boot provider buttons, local login
   and setup behavior. In seeded active mode, use host-filtered boot
   discovery and existing same-origin Start. Account Security reads only
   the member's own eligible or connected status. Use a same-origin native
   form for the browser Connect POST to reach the existing host redirect
   without a cross-origin fetch. Keep JSON clients and error status
   contracts compatible. Verify fresh password and provider ownership.
   Cancel before submit with focus return. Consume a valid provider
   cancellation once, or let the member cancel their current handoff on
   return to Security through a same-origin post. Bind it to the owned
   attempt and current session. A stale cancellation cannot consume a
   newer attempt. Centralize coarse outcomes and fixed redirects to the
   clean sign-in or Security URL. Use localized success/denial/retry status
   with no provider-controlled message, callback parameters, account
   details or credentials. Connected status is reread from the host.
   Preserve the predecessor session on failure or cancellation. Explain
   that a fresh SSO sign-in obtains managed rights and that password login
   never extends them. During outage keep password sign-in visible and
   direct a user who cannot sign in locally to their local operator.
   Verify the independent operator can still sign in and check recovery.
6. **Responsive and localized behavior.** Use existing settings primitives
   and domain hooks, with `useResponsiveBreakpoint` for composition.
   Follow the phone Settings entry and the direct-navigation example in
   `kanban-with-preview.tsx` for the focused rule editor. Choose a full page
   because editing several fields needs room and can outlast a transient
   picker. Adapt the existing dialog for short confirmations. Use the same
   policy state across layouts. Give phone editors one dynamic-height
   scrolling region, in-flow actions, safe-area clearance and 44 CSS px
   hit targets, including narrow fine-pointer layouts. Label controls,
   associate field errors, focus the first invalid field, announce
   save/failure status, support Escape/back and restore focus to the
   trigger. Use text plus color, localized times and accessible full
   values for long IDs. Localize all new copy in `en`, `pt-pt`, `zh-cn`,
   `zh-tw`, `zh-hk`, `ja`, `ko`, `fr` and regenerate `pseudo`.
   Treat group IDs, URLs and role keys as data. Use the shared clipboard
   helper and keep the callback selectable if copying fails.

## Out of scope

Production activation, cutover, migration enrollment and new recovery
authority remain with order 07. Packaged OIDC and provider claims remain
with order 06. Use seeded v2 and legacy test fixtures for order 05.
Browser credentials and authority are decided by the host.

## Acceptance

- An eligible operator can prepare and read back a valid policy and recover
  from invalid or conflicting edits. On a seeded live binding, exact group
  coverage suspends changed sets and requires explicit reapproval. Same-set
  edits invalidate managed authority and stale attempts.
- Operators and unit managers can inspect current and expired/revoked
  access at both sizes. Only the operator's scoped managed controls affect
  managed authority. A member can connect deliberately, cancel safely and
  recover through password sign-in during provider failure.
- All translated and accessible states pass targeted desktop and phone
  checks. The `upgrade-05` populated databases and legacy login surface
  preserve pre-05 behavior across PostgreSQL 19 and SQLite.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview). These are excerpts of the same
views. Labels and spacing are illustrative.

**UI-01** · Access Control, desktop draft or suspended coverage (AC-AUTH-SSO-005.1, AC-AUTH-SSO-005.3)

```text
Access Control | Single sign-on                   Draft
               | Team IdP        [Open provider settings]
               | Callback        [Copy]       [Check access]
               | Admission       team
               | Administrators  platform-admin
               | team / Shared / Maintainer  [Edit]
               |                              [Save draft]

Suspended: Review exact groups [ ]            [Review and approve]
```

**UI-02** · Policy rule on a phone (AC-AUTH-SSO-005.1, AC-AUTH-SSO-005.3, AC-AUTH-SSO-005.5)

```text
< Single sign-on
Edit rule
Exact group ID [team]
Unit           [Choose unit]
Role           [Maintainer]
Choose a shared unit.
[Done]         [Cancel]
```

**UI-03** · Sign-in and Security (AC-AUTH-SSO-005.2, AC-AUTH-SSO-006.5)

```text
Sign in                        Account / Security
[Sign in with password]        Team IdP               [Connect]
Team IdP unavailable.          Confirm local password [       ]
[Try again]                    [Continue]              [Cancel]
```

On phone, each view has a separate route with its own heading and a clear
return path. Connection success shows the linked state and sign-in guidance
in Security. Loading, error and cancellation remain in the affected view.

**UI-04** · Members and managed controls (AC-AUTH-SSO-005.4)

```text
Desktop: Alex | Effective Viewer | Manual Viewer [Edit] | Managed Maintainer (expired)

Phone: < Shared / Members
       Alex / Effective Viewer
       Manual Viewer [Edit]
       Team IdP Maintainer / Expired at 16:00
```

Only the operator's Linked accounts panel has `Revoke managed access`.
Preview the action in a confirmation with the selected account and immediate
effect. Focus returns to the revised status or the invoking control.

## Scenarios


```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_editor_clock_overlay.py",
    ".github/scripts/sso_editor_clock_overlay_test.py",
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
    "apps/backend/internal/backendapp/sso_upgrade_prior_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_seed_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-postgres.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-sqlite.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-05/manifest.json",
    "apps/backend/internal/editors/store/sqlite.go",
    "apps/backend/internal/orgunit/controller.go",
    "apps/backend/internal/orgunit/controller_test.go",
    "apps/backend/internal/orgunit/models.go",
    "apps/backend/internal/orgunit/sso_grants.go",
    "apps/backend/internal/orgunit/sso_grants_test.go",
    "apps/backend/internal/orgunit/sso_rule_targets.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/orgunit/unit_member_access.go",
    "apps/backend/internal/plugins/service_config.go",
    "apps/backend/internal/plugins/sso.go",
    "apps/backend/internal/plugins/sso_fence.go",
    "apps/package.json",
    "apps/pnpm-lock.yaml",
    "apps/web/app/auth/login-page.tsx",
    "apps/web/app/globals.css",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts",
    "apps/web/components/app-sidebar/sections/settings/settings-tree.tsx",
    "apps/web/components/settings/account/security-settings.tsx",
    "apps/web/components/settings/account/sso-account-card.tsx",
    "apps/web/components/settings/plugins/plugin-config-form.tsx",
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
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto"
  ],
  "scenarios": [
    {
      "id": "policy",
      "ac": [
        "AC-AUTH-SSO-005.1",
        "AC-AUTH-SSO-005.3"
      ],
      "setup": "Independent operators for both tenancy settings, member, unit manager, mapped admin, unactivated and seeded active bindings, standard and ineligible units",
      "action": "Save a draft and reload, compare boot and old cookies, submit invalid and stale edits, check recovery, preview and save a changed group set, then review and approve the current set",
      "expected": "Only local operator policy writes persist. Invalid and conflicting edits remain visible. Legacy sign-in stays usable. Live changes show binding-wide revocation and changed-set suspension before status readback and separate approval.",
      "check": "TestSSOAccessUI/{sqlite,postgres}/policy and @sso05-policy in both Playwright projects",
      "prerequisites": [
        "GitHub Actions exact candidate and Playwright projects auth and mobile-chrome",
        "Disposable seeded v2 HTTPS browser fixture"
      ],
      "surfaces": [
        "desktop/draft",
        "desktop/conflict",
        "desktop/suspended",
        "phone/rule-editor",
        "phone/coverage-review"
      ],
      "owner": "05-access-ui",
      "verification_kind": "hosted"
    },
    {
      "id": "binding-coverage-05",
      "ac": [
        "AC-AUTH-SSO-005.3"
      ],
      "setup": "Seeded active binding with complete groups, two linked members, an independent manual role, a pinned revision, and controlled RPC barriers",
      "action": "Pause Start and Finish across a changed-set save, check restart readback and stale approval, confirm current coverage with fresh proof, replay old callbacks, then edit a mapping with the same exact group union",
      "expected": "Changed set suspends discovery and revokes existing managed rights. No stale attempt commits credentials, grants or success audit. Reapproval only permits fresh sign-in. Same-set edit keeps coverage and revokes old managed authority.",
      "check": "TestSSOAccessUI/{sqlite,postgres}/binding-coverage-05 with pinned children in the access-ui JSONL profile",
      "cadence": "early",
      "risk": "high",
      "prerequisites": [
        "GitHub Actions PostgreSQL 19 validation jobs",
        "Seeded v2 host and isolated SQLite/PostgreSQL test databases"
      ],
      "surfaces": [],
      "owner": "05-access-ui",
      "verification_kind": "hosted"
    },
    {
      "id": "managed-05",
      "ac": [
        "AC-AUTH-SSO-005.4"
      ],
      "setup": "Unit manager and local operator, synthetic user with a manual Viewer role and managed Maintainer role, another unaffected link and controlled UTC clock",
      "action": "Open member details, edit only manual membership, check the exact expiry boundary, refresh and revoke one link with confirmation, inspect scoped readback and reload",
      "expected": "Managed is read-only and the effective role falls back to the remaining source. Managed controls are operator-only. Other links, manual rights and persisted membership stay intact.",
      "check": "TestSSOAccessUI/{sqlite,postgres}/managed-05 and @sso05-managed in both Playwright projects",
      "prerequisites": [
        "GitHub Actions exact candidate and Playwright projects auth and mobile-chrome",
        "Disposable seeded v2 HTTPS browser fixture"
      ],
      "surfaces": [
        "desktop/mixed-sources",
        "desktop/revoked",
        "phone/expired",
        "phone/revoke-confirmation"
      ],
      "owner": "05-access-ui",
      "verification_kind": "hosted"
    },
    {
      "id": "connection",
      "ac": [
        "AC-AUTH-SSO-005.2"
      ],
      "setup": "Seeded active v2 adapter, anonymous browser, unlinked password member, recovery operator and account-collision controls",
      "action": "Cancel before submit and after provider handoff, retry and connect after fresh password proof, sign out and refresh with SSO, then simulate outage and use the local path",
      "expected": "Only the intended user's link changes on success. Connection retains its session and does not grant managed access. Later verified login grants eligible access. Cancellation, stale return and outage leave existing local login and access usable.",
      "check": "TestSSOAccessUI/{sqlite,postgres}/connection and @sso05-connection in both Playwright projects",
      "prerequisites": [
        "GitHub Actions exact candidate and Playwright projects auth and mobile-chrome",
        "Disposable seeded v2 HTTPS browser fixture"
      ],
      "surfaces": [
        "desktop/connected",
        "desktop/provider-outage",
        "phone/connect-cancelled",
        "phone/password-recovery"
      ],
      "owner": "05-access-ui",
      "verification_kind": "hosted"
    },
    {
      "id": "accessible-05",
      "ac": [
        "AC-AUTH-SSO-005.5"
      ],
      "setup": "Built locale catalogs, long synthetic values, overflowing unit picker and confirmations, Desktop Chrome and Pixel 5 Chromium",
      "action": "Switch locale, navigate from Settings, complete a long rule and confirm through keyboard and touch, submit an invalid field, dismiss and reopen, narrow the available viewport",
      "expected": "Names, live status, field errors and focus are usable. Translated copy wraps, the last picker item is reachable, no page overflow occurs and phone targets meet the required size.",
      "check": "pnpm run i18n:check and @sso05-accessible in both Playwright projects, with independent review of captures and focus/geometry assertions",
      "prerequisites": [
        "GitHub Actions exact candidate and Playwright projects auth and mobile-chrome",
        "Disposable seeded v2 HTTPS browser fixture"
      ],
      "surfaces": [
        "desktop/keyboard-error",
        "phone/long-copy",
        "phone/short-landscape"
      ],
      "owner": "05-access-ui",
      "verification_kind": "hosted"
    },
    {
      "id": "upgrade-05",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "setup": "Pinned #6084 historical and separate unmodified control builds, populated SQLite and PostgreSQL 19 disposable copies with all five auth/tenancy modes",
      "action": "Upgrade, restart twice, exercise interruption and replay on new copies, try unsupported opt-in, restore matched backups and compare the unactivated browser surface",
      "expected": "Ten cells per hosted job pass exact schema and data comparisons. Existing settings, identities, roles, data, boot and local/legacy credential outcomes are preserved. No additional login or provider appears after upgrade.",
      "check": "TestSSOUpgradeCompatibility with verify upgrade --order 05, the exact comparator and manifest cases with verify upgrade-negative-05 and its zero-match control, and @sso05-upgrade in both Playwright projects",
      "prerequisites": [
        "GitHub Actions 05 / PostgreSQL 19 with historical and control executables",
        "GitHub Actions browser job with disposable legacy fixture"
      ],
      "surfaces": [
        "desktop/unactivated-login",
        "phone/unactivated-login"
      ],
      "owner": "05-access-ui",
      "verification_kind": "hosted"
    }
  ]
}
```

## Verification

### Before coding

Parent clearance and the [bounded prerequisite refresh](plan.md#prerequisite-for-order-05)
are start gates. Retain the original merged attempt history. Freeze the
reviewed planning package, verify targeted selectors on the approved hosted
ref and require fresh 01–04 receipts before the order starts. During
Analysis run the cheap documentation and diff checks only, serially from
the repository root.

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check -- docs/specs/auth docs/plans/team-sso
python3 scripts/plan.py handoff docs/plans/team-sso --phase plan --json
python3 scripts/plan.py next docs/plans/team-sso --json
```

A stale prerequisite diagnosis belongs in the handoff. The planning gate
must return `ready` and the order must be eligible before implementation.
Recheck `next docs/plans/team-sso --only 05-access-ui --json` on the approved
ref. All runtime builds, Go/race suites, database matrices, browser suites
and broad front-end checks below are for GitHub Actions after clearance.

### Seeded v2 host checks

Reuse the order 04 fixture, its controllable UTC clock and RPC barriers
and the order 02 browser ownership tests. Add focused cases only where they
can distinguish the new behavior from existing backend-only coverage.
The highest risk is a policy write that advances revision but leaves a
changed group set usable, or a stale callback that grants rights after the
edit. Capture the initial failing focused case after clearance. During
verification compare independent readback of policy and approval,
discovery and callback results, link/grant state, session and audit writes,
and effective descendant access before and after the edit.

Plan `TestSSOAccessUI/{sqlite,postgres}/<scenario>` in
`apps/backend/internal/backendapp/sso_access_ui_test.go`. Pin these children
for both engines in the hosted access-ui checker.

| Scenario | Named children and outcome |
|---|---|
| `policy` | `draft-readback` saves and reloads a draft with preexisting discovery, cookie, roles and mode intact. `authority` covers both tenancy modes, password proof and read/write refusal for ineligible identities. `targets-and-conflict` exercises invalid scope, role, group-only admin overlap, deletion fence, wrong origin, stale revision, failed save and no writes on refusal. |
| `binding-coverage-05` | `exact-union` covers all three input sections, duplicates across sections, order, exact byte distinctions and an explicit empty array. `changed-set` verifies suspension, removal of public Start and managed rights immediately and after restart, old cookie/PAT scope limits and no lost manual access. `reapproval` refuses stale or missing confirmation, wrong authority/proof, drifted config and pending writes, then admits only a new Start and fresh verified sign-in. `stale-start`, `stale-finish` hold RPCs on both sides of suspension and verify old attempts have no durable authority even after reapproval. `same-set-policy-edit` changes the role/target with the same union, keeps coverage and revokes old managed grants, with a no-op control. |
| `managed-05` | `independent-sources` asserts redacted manual/managed detail and server-chosen effective role alongside the compatible existing projection. `expiry` compares just before and exactly at the deadline. `scoped-revoke` proves one link's loss, manual and unrelated access, and readback after a restart. |
| `connection` | `explicit-connect` proves same account/session and grants only on later fresh SSO. `cancelled-or-obsolete` covers provider denial and explicit cancel, stale callback/cancel after newer start, and unchanged session/links. `provider-unavailable` checks generic failure, same public response for collisions or ineligible connection where applicable, and local password and operator recovery. |

Use the read-only `SSO Account Lifecycle Validation` workflow on the exact
reviewed candidate. Use the `05 / PostgreSQL 19` and `05 / Browser` jobs. Check that the selected event and path filters cover
changed source, fixtures, UI and proof tooling and that the job uses exact
checkout. Existing profiles, comparator checks and runner permissions are
prerequisites. Scope candidate documentation and persistence guards to their
existing workflows. `Frontend Tests` owns lint, typecheck and catalog
checks on the candidate. Confirm actual check names and results before
crediting them. A normal E2E shard or unit job cannot substitute for the
seeded test-only host or historical upgrade.

Hosted commands from repository root after workflow setup supplies the
temporary DSN, historical build inputs and private evidence directory.
The `access-ui` and `upgrade-negative-05` checker profiles, 05 matrix
and its selectors are planned implementation deliverables.

Use the existing `verify_package_results` rules for `upgrade-negative-05`.
Pin the exact package `github.com/kandev/kandev/internal/backendapp` and
the following test names before reading JSONL. Append each listed child
to `TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order05`.

| Required test names | Comparison |
|---|---|
| `TestSSOUpgradeComparatorRejectsUnapprovedDifferences`, `TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order05` | Comparator root and order 05 parent. |
| `valid`, `missing-coverage-column`, `wrong-type`, `wrong-nullability`, `wrong-default`, `wrong-backfill` | Accept the exact additive column and reject omissions, definition drift and unintended values. |
| `auth-marker-value`, `orgunit-marker-value`, `mode-changed`, `wrong-outer-version` | Require the auth marker delta and preserve the intended orgunit marker, legacy mode and candidate schema identity. |
| `existing-row-changed`, `unexpected-table`, `unexpected-column`, `index-change`, `constraint-change`, `file-change`, `control-difference` | Reject unexplained row, schema and file differences, including between the historical source and its independent control. |
| `TestSSOUpgradeManifestPinsHistoricalRevision`, `TestSSOUpgradeManifestPinsHistoricalRevision/05` | Manifest root and exact 05 pin case. |

Both matrix jobs require one `run` followed by one `pass` for every
listed test and one terminal package `pass`. Reject unexpected packages
or names, malformed events, skips, failures, duplicate runs or terminal
events, and missing or incomplete results. The zero-match control runs
the same package with `-run '^$'`. Require Go to exit zero and the same
checker to exit one with missing required tests. Retain both JSONL
streams, checker diagnostics and exit codes. In checker unit tests, cover
missing, duplicate, skipped and failed events and missing package success.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
test -d "$SSO_EVIDENCE_DIR"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -race -count=1 -json \
  -run '^TestSSOAccessUI$' ./internal/backendapp) > "$SSO_EVIDENCE_DIR/access-ui-05.jsonl"
python3 .github/scripts/sso-test-results.py verify access-ui --jsonl "$SSO_EVIDENCE_DIR/access-ui-05.jsonl"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -json \
  -run '^(TestSSOUpgradeComparatorRejectsUnapprovedDifferences|TestSSOUpgradeManifestPinsHistoricalRevision)$/^(order05|05)$' \
  ./internal/backendapp) > "$SSO_EVIDENCE_DIR/upgrade-negative-05.jsonl"
python3 .github/scripts/sso-test-results.py verify upgrade-negative-05 \
  --jsonl "$SSO_EVIDENCE_DIR/upgrade-negative-05.jsonl"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -json \
  -run '^$' ./internal/backendapp) > "$SSO_EVIDENCE_DIR/upgrade-negative-05-no-match.jsonl"
sso05_no_match_status=0
python3 .github/scripts/sso-test-results.py verify upgrade-negative-05 \
  --jsonl "$SSO_EVIDENCE_DIR/upgrade-negative-05-no-match.jsonl" \
  > "$SSO_EVIDENCE_DIR/upgrade-negative-05-no-match-checker.log" 2>&1 || sso05_no_match_status=$?
printf '%s\n' "$sso05_no_match_status" > "$SSO_EVIDENCE_DIR/upgrade-negative-05-no-match-checker-exit.txt"
test "$sso05_no_match_status" -eq 1
grep -Fq 'upgrade-negative-05: missing required tests:' "$SSO_EVIDENCE_DIR/upgrade-negative-05-no-match-checker.log"
python3 .github/scripts/sso_test_results_test.py -v
python3 .github/scripts/sso_editor_clock_overlay_test.py
```

Require exact package, root and named child run and terminal pass, no
unexpected skip, failure or duplicate, and failing controls for absent,
partial or substituted proof. Retain unmodified Go JSONL and command exit
codes. Run the existing SQL guard and store conformance for the additive
auth schema in the hosted PostgreSQL 19 job.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -race -count=1 ./internal/persistence/storeconformance)
```

### Browser journeys and selectors

Use a test-only loopback HTTPS subprocess compiled from the backendapp
test package, using the existing seeded refresh fixtures, auth middleware,
real routes, boot state, unit service and production Vite client. The
disposable fixture alone seeds active mode. Exercise a separate synthetic
IdP origin with deterministic success, cancel and outage. Pass paths and
seed identities only through the E2E fixture, clean them up per test, and
leave production startup and routes without a test opt-in. Preserve
HTTPS and real cookie/origin rules. Wire the proposed
`build-e2e-sso-fixture` target into exact-spec fixture selection, global
setup and the normal E2E artifact bundle. Both projects must run on the
standard entry points. The browser upgrade probe renders the candidate
in a populated unactivated copy with the synthetic v1 adapter. The
historical executable, matched prior/control and old-cookie/PAT
comparisons run in the hosted database matrix. Use separate browser
sessions and database copies per case. Record binary and SPA asset digests.

Use role/name queries for controls and accessibility assertions. Keep
locators for data-driven rows or localized state stable. Proposed IDs
below identify real interactive nodes or status regions.

| Playwright tag (one test per tag per project) | Route and stable selectors | Observable evidence |
|---|---|---|
| `@sso05-policy` | `sso-policy-status`, `sso-callback-copy`, `sso-rule-editor`, `sso-policy-save`, `sso-policy-error`, `sso-coverage-review`, `sso-coverage-approve` | Operator signs in, saves, reloads and reads back the inactive draft. Compare fresh anonymous boot and existing legacy/password sign-in. A second operator change yields a visible 409 with the first form retained. Test one invalid target, recovery check, an active edit warning, changed-set suspension and explicit reapproval. Check member/manager direct route and policy API refusal. |
| `@sso05-managed` | Existing `unit-members-dialog` and `unit-member-row`, scoped `unit-member-manual`, `unit-member-managed`, `unit-member-effective`, `sso-link-revoke` | Compare manual and managed roles for the same account, change only the manual role, see deadline and expiry after fixture clock change and reload. Revoke a fresh snapshot through the operator confirmation and verify only that link loses managed descendants/admin. |
| `@sso05-connection` | `account-sso-connect`, `account-sso-status`, `sso-connect-cancel`, existing `login-sso-<provider-id>`, `login-email`, `login-password`, `login-submit` | Cancel without a link, return from provider cancellation, then connect and check the same account and session. Fresh SSO updates effective rights. Force outage and check localized retry plus valid local password login. Inspect the final clean URL and who-am-I readback. |
| `@sso05-accessible` | Reuse editor, error and status regions, labelled inputs and accessible confirmation roles | Verify keyboard Tab/Shift+Tab, Enter/Space and Escape/back, first-error focus, announcements, return focus and disabled-while-pending states. Measure containment and hit targets on Pixel 5 and a narrow fine-pointer window. In short landscape scroll to and select the last unit by touch. Check long pseudo/localized copy and dynamic viewport resizing. |
| `@sso05-upgrade` | `login-sso-<legacy-id>`, `login-submit`, `sso-policy-status` for eligible local operator | In the populated candidate confirm the legacy login entry, successful callback and password login, and stored settings after reload. Auth off retains its existing entry. Unsupported draft keeps current mode. Pair the capture with the database matrix's prior/control readback. |

Desktop runs at 1440×900. Use the configured Pixel 5 profile for primary phone
coverage and the 390×844 review viewport for wrapping. Check a narrow
fine-pointer viewport and just below/above the responsive boundary. For
short landscape use 568×320 with enough rows to overflow. Verify one scroll
owner, zero horizontal page overflow and a measured hit target of at least
44 CSS px for required touch controls inside their containers. Keep actions
reachable when height shrinks for input. Label simulated keyboard and
viewport coverage accurately. Review contrast, focus visibility, semantic
names, wrapping, error usefulness and action clarity. Inspect actual
captures for the surface keys under Scenarios. Record separate simplicity
and visual judgments for each. Check source locale keys across all supported
catalogs and walk English, pseudo and a non-Latin locale in the built client.
No English-only failures, raw i18n keys or secret fields in screenshots.

Run serially in the planned hosted browser job. The fixture target and the
two specs below are proposed implementation paths. Require five collected
and five passed tagged cases per project. The job
must fail on any missing project, skip, failed attempt or absent capture.

```bash
set -euo pipefail
test -d "$SSO_EVIDENCE_DIR"
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm exec playwright install --with-deps chromium)
make -C apps/backend build-dev e2e-plugin-package build-e2e-sso-fixture
make build-web-e2e
sso05_filter='@sso05-(policy|managed|connection|accessible|upgrade)\b'
(cd apps/web && PLAYWRIGHT_JSON_OUTPUT_FILE="$SSO_EVIDENCE_DIR/browser-desktop.json" \
  pnpm e2e:raw --project=auth e2e/tests/auth/team-sso.spec.ts \
  --grep "$sso05_filter" --retries=0 --reporter=json --output "$SSO_EVIDENCE_DIR/desktop")
(cd apps/web && PLAYWRIGHT_JSON_OUTPUT_FILE="$SSO_EVIDENCE_DIR/browser-phone.json" \
  pnpm e2e:raw --project=mobile-chrome e2e/tests/auth/mobile-team-sso.spec.ts \
  --grep "$sso05_filter" --retries=0 --reporter=json --output "$SSO_EVIDENCE_DIR/phone")
python3 .github/scripts/sso-test-results.py verify access-ui-browser \
  --desktop "$SSO_EVIDENCE_DIR/browser-desktop.json" --phone "$SSO_EVIDENCE_DIR/browser-phone.json"
```

### Populated upgrade and recovery

Proposed prior and control sources for 05 are both the unmodified #6084
`5292bb9219da4b7b86107cfe478bbc5736319ca3`. Build the historical
executable and control in separate source/output dirs, keep identities
distinct in reports and run them on separately restored copies with
matched startup counts. Pin the manifest, original fixture file hashes
and candidate workflow/ref/SHA. Reuse the deterministic editor timestamp
test overlay only after source guard passes. Reuse the harness from
`auth_plugin_bridge_test.go` with `upgrade-05-prior-1` and a dedicated
strict 05 comparison. Require ten populated cells per job (five SQLite,
five PostgreSQL). Use auth off/tenancy off, local auth off/on tenancy,
and legacy SSO off/on tenancy. Require the actual PostgreSQL 19 service and non-skipped database outcomes.

Run the [compatibility release gate](plan.md#compatibility-release-gate)
with the exact pre-05 table columns, indexes, constraints, content,
config, plugin bytes and credential/access probes. The proposed sole
schema delta is auth version 2→3 and the empty defaulted coverage field
on `auth_sso_binding_revisions`. Existing rows, mode, browser generation
and orgunit version 2 retain their expected values. Check column type,
default and nullability and forbid unexpected schema/table, row value,
auth mode, session and seed differences. In the deliberate draft probe
classify the exact persisted binding, revision and redacted audit rows only.
Assert new writes do not reach credential, grant or current rule target
tables. Compare before probes that write, or account for those writes
explicitly. Require baseline, matched independent control, upgrade,
two restarts, unsupported opt-in, interrupted startup, auth expansion
rollback and post-commit/pre-acknowledgment restart and replay, and matched
prior restore. Recheck identity, old cookies, PATs, legacy SSO and workspace
read/write matrix after each applicable checkpoint. Confirm startup and
setup in both layouts with the synthetic legacy adapter. The report
checker verifies roles/build identities, actual engine majors, cell names,
required checkpoint outcomes and content/probe digests. Reject undefined
deltas, malformed reports and missing/skipped cases. Escalate an unavoidable
compatibility failure to the parent for review before progressing.

```bash
set -euo pipefail
test "$KANDEV_SSO_UPGRADE_ORDER" = "05"
test "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" = "5292bb9219da4b7b86107cfe478bbc5736319ca3"
test -n "$KANDEV_TEST_POSTGRES_DSN"
test -d "$KANDEV_SSO_UPGRADE_PRIOR_SOURCE"
test -f "$KANDEV_SSO_EDITOR_OVERLAY_FILE"
test -n "$KANDEV_SSO_UPGRADE_REPORT"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 \
  -overlay="$KANDEV_SSO_EDITOR_OVERLAY_FILE" -timeout 120m -count=1 -json \
  -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp) > "$SSO_EVIDENCE_DIR/upgrade-05.jsonl"
python3 .github/scripts/sso-test-results.py verify upgrade --order 05 \
  --prior "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" --candidate "$(git rev-parse HEAD)" \
  --jsonl "$SSO_EVIDENCE_DIR/upgrade-05.jsonl" --report "$KANDEV_SSO_UPGRADE_REPORT"
```

### Evidence handoff

For each scenario record exact input digest, checkout and workflow SHA,
run/attempt/job/artifact IDs, engine and viewport, file hashes, the first
failure and subsequent result. Record `proof_kind: hosted` from the exact
producer. Keep private raw logs, fixture secrets, cookies, callback
queries and traces out of the committed package. Store sanitized report
and captures, with SHA-256 per evidence path and distinct simplicity
and visual-quality judgments for every required surface. The UI previews
in this order are design inputs.

When 05 verifies, run `python3 scripts/plan.py next docs/plans/team-sso --only 05-access-ui --json`
with current Results and eligible prerequisites, and report order-scoped
readiness. Use the full `handoff --phase implement` separately. It also
checks future 06 and 07, so an order-05 pass cannot stand in for package
completion or a workflow transition. Reconcile inherited receipts after
any change to shared inputs.

## Files likely touched

- Auth and boot: `internal/auth/{httpapi,store}/sso*.go`, auth service
  controls/cleanup/refresh/v2 and `internal/backendapp/boot_state.go`.
- Projection and fences: `internal/orgunit/{controller,store,sso_grants}.go`,
  the plugin config fence and the backendapp wiring. Keep auth as the
  source of authority. Use the persisted policy, unit and session stores.
- Web: `src/settings-routes.tsx`, settings menu/catalog, `components/settings/sso/`,
  account Security, unit membership and login, domain API/hooks and auth
  boot state. Reuse `PluginConfigForm` for UI-OIDC-01. Update only affected
  `auth`, `account` and `settings` catalog keys.
- Evidence: seeded v2 backendapp test helpers, E2E fixture build/selection
  and artifact packaging, the focused Go and E2E files named above, 05
  fixture manifest and comparison, plus the SSO Actions workflow and
  result checker. Future paths in Scenarios
  resolve during implementation. Reconcile the list with the actual diff
  before hashing Results.

## Dependencies

`04-refresh` is the direct start dependency. It supplies live config
suspension, ordered refresh and revocation, strict historic checks and the
seeded host fixture. Earlier 01–03 verify the typed contract, account
ownership, recovery and unit sources. The parent owns clearance of the
refresh batch. `06-official-oidc` consumes verified 05, the pinned
validation archive, settings expectations (UI-OIDC-01), and
`binding-coverage-05`. The external OIDC task can continue standalone work
under its existing authority. Integrated 06 follows 05 and precedes 07.

## Risks

- The combined effective row can give a manual edit the managed role's
  value. Assert independent manual readback and effective source reduction.
- A coverage checkbox or revision race can incorrectly re-open a binding
  after policy change. Assert durability, concurrent callbacks and
  credentials before and after suspension/reapproval.
- A raw callback redirect or conflict reload can disclose data or lose
  work. Exercise browser failure and stale edits with independent readback.
- Existing historical profiles do not have a 05 schema allowance. Review
  narrowly enumerated additions and preserve prior comparisons and pins.

## Parallelism

Sequential. Order 05 owns core changes. Authorization for the independent
adapter task comes from the existing sequence.

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md),
[design](../../specs/auth/system-design/team-sso.md),
[order 04](task-04-refresh.md) and [order 06](task-06-official-oidc.md).

## Results

Hosted run 51409243062 attempt 1 tested PR #6132 head `9011c43a4e0a5eece70318311c6e7de8c2179329`. The full prior Results are preserved at `~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/archive/05-access-ui-results-before.md` (SHA-256 `7959755849918a8072f4993d20740883e3649b6574790758814587d00842331c`). Some historical entries link to that archive for their original proof lists and hashes.


Final independent review on merged-equivalent head `395851b36f1aad89656dfd980de7ace8d8935ce2` passed simplicity and visual quality for all 18 required desktop and phone captures, including responsive editor retention and keyboard focus behavior. The reviewer also made a fresh no-cache fetch of `https://kandev.ai/docs/authentication#single-sign-on`, confirmed the live `h2 id="single-sign-on"` and current setup instructions, and found no remaining product UX blocker. The earlier stale-page observation is preserved in the evidence ledger.

```json
[{"id":"policy","attempt":1,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"af355f7a6197eef5ca46d694601be66269bc6cc9388b5cd0c60ac2ed323c160e","proof_kind":"hosted","verdict":"blocked","observed":"Hosted policy scenarios passed on both databases and browser profiles. Desktop draft and stale conflict captures are absent from this artifact.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-policy.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-policy.json":"5428e5fcec7b8f3f994cdb7dc975905466fa72822a35846997f89057b22606b5"}},{"id":"binding-coverage-05","attempt":1,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"af355f7a6197eef5ca46d694601be66269bc6cc9388b5cd0c60ac2ed323c160e","proof_kind":"hosted","verdict":"pass","observed":"Both jobs passed exact union, changed-set suspension, reapproval, stale Start and Finish, and same-set policy edit across SQLite and PostgreSQL.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-binding-coverage-05.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-binding-coverage-05.json":"5463b4077bc8161eb2f723e8a94e1964cdeacb250d6f60a2ab9dd2b98ac60559"}},{"id":"managed-05","attempt":1,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"af355f7a6197eef5ca46d694601be66269bc6cc9388b5cd0c60ac2ed323c160e","proof_kind":"hosted","verdict":"blocked","observed":"Hosted source, expiry and revoke assertions passed. The desktop result after revocation has no capture in this artifact.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-managed-05.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-managed-05.json":"b403b597ff9326341ff15b0b0d2a6887c824ceeb89143231dd6c5b50030780fa"}},{"id":"connection","attempt":1,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"af355f7a6197eef5ca46d694601be66269bc6cc9388b5cd0c60ac2ed323c160e","proof_kind":"hosted","verdict":"blocked","observed":"Hosted connection, cancellation and local recovery assertions passed. The desktop outage recovery state has no capture in this artifact.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-connection.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-connection.json":"20dccd2835a405eb5045643e084eafc64c11761b3feebfce073495aa10192e5b"}},{"id":"accessible-05","attempt":1,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"af355f7a6197eef5ca46d694601be66269bc6cc9388b5cd0c60ac2ed323c160e","proof_kind":"hosted","verdict":"blocked","observed":"Hosted i18n and keyboard, long-copy and phone geometry journeys passed. Independent review of the exact-head captures remains open.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-accessible-05.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-accessible-05.json":"a6fc95cc4fc12a943407078b9280c2c015b25e1635a45d699da4b57f9f69c98d"}},{"id":"upgrade-05","attempt":1,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"af355f7a6197eef5ca46d694601be66269bc6cc9388b5cd0c60ac2ed323c160e","proof_kind":"hosted","verdict":"pass","observed":"Ten populated upgrade and replay cells passed per PostgreSQL job, including SQLite controls. Strict negative selectors passed and zero matches were rejected. Both browser profiles kept legacy and local sign-in.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-upgrade-05.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/05-upgrade-05.json":"a02d6ee526c4c0457a28a0e6d62c8ffed0c02a2ac851c51e46f76f0dd7782060","~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/artifacts/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-65cdd-ed-login-keeps-legacy-entry-auth/desktop-unactivated-login.png":"4daa711585d2daf3e6317760cedc9bdf52329391985ddb0f35714c83f8c7a11d","~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/artifacts/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-249e2-d-login-keeps-password-path-mobile-chrome/phone-unactivated-login.png":"1a6b5315e0b9c438675b116cda42243b6f6a46425389692a89e78824262964af"},"review":{"desktop/unactivated-login":{"capture":"~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/artifacts/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-65cdd-ed-login-keeps-legacy-entry-auth/desktop-unactivated-login.png","simplicity_verdict":"pass","simplicity":"The local sign-in form remains the first path, with a separate legacy provider action below.","visual_verdict":"pass","visual":"The fields and both actions align in one centered card with a legible recovery note."},"phone/unactivated-login":{"capture":"~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/artifacts/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-249e2-d-login-keeps-password-path-mobile-chrome/phone-unactivated-login.png","simplicity_verdict":"pass","simplicity":"The stacked form and legacy provider action fit in one scroll flow.","visual_verdict":"pass","visual":"Full-width actions are distinct, and the recovery note wraps within the card."}}},{"id":"policy","attempt":2,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"96a51c8e10d93ffcc9fde29cc6a099991b3b1a771ac037633cf056a44a799127","proof_kind":"hosted","verdict":"pass","observed":"Hosted policy, conflict, preservation, authorization and changed-coverage selectors passed in both database jobs; all required capture simplicity and visual reviews passed.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-draft.png":"2e07ae14d6e1a641a14c46907f4293a492edb0732c0bcd2c74670c6104afbc1a","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-conflict.png":"a2627584cf782ecd0a798c28ea19d3a6b304d1a4a9aeaa6ec19498934cea80a2","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-suspended.png":"8fe095ac95022957abbdec001bb831341876e20493ace127a890ee1c85c52c6d","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-945c3-ll-owner-and-restores-focus-mobile-chrome/phone-rule-editor.png":"da5ddb04f06fee544ae7f816ec995065e33d4ed196619ecd5d9e8d21094c5c0a","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-945c3-ll-owner-and-restores-focus-mobile-chrome/phone-coverage-review.png":"d6da3f3d4eede007d39073735268995ddadb93dc5d636b54bf909e54c48b32f4"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63. Independent exact-head UX review agent-delivery-753e029b8d80170cf868f691e7c6b8f3 passed all required desktop and phone capture surfaces; the initial stale-page finding was later cleared by the final independent no-cache live-route check, which found the Single sign-on anchor and current setup content.","review":{"desktop/draft":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-draft.png","simplicity_verdict":"pass","simplicity":"The short draft summary makes the inactive state easy to understand.","visual_verdict":"pass","visual":"Compact form controls and the policy review panel align cleanly."},"desktop/conflict":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-conflict.png","simplicity_verdict":"pass","simplicity":"The stale conflict and next action are easy to identify.","visual_verdict":"pass","visual":"The review panel aligns with the form and the conflict copy remains legible."},"desktop/suspended":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-suspended.png","simplicity_verdict":"pass","simplicity":"Suspended approval clearly explains why access cannot start yet.","visual_verdict":"pass","visual":"Status and reapproval guidance are distinct and readable."},"phone/rule-editor":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-945c3-ll-owner-and-restores-focus-mobile-chrome/phone-rule-editor.png","simplicity_verdict":"pass","simplicity":"Back, Done and Cancel make editing and dismissal clear.","visual_verdict":"pass","visual":"The stacked editor stays readable; browser checks confirm focus containment and return."},"phone/coverage-review":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-945c3-ll-owner-and-restores-focus-mobile-chrome/phone-coverage-review.png","simplicity_verdict":"pass","simplicity":"The exact group set and approval step are clear.","visual_verdict":"pass","visual":"The review card stacks cleanly and remains readable in the phone viewport."}}},{"id":"binding-coverage-05","attempt":2,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"96a51c8e10d93ffcc9fde29cc6a099991b3b1a771ac037633cf056a44a799127","proof_kind":"hosted","verdict":"pass","observed":"Both database jobs passed exact union coverage, changed-set suspension, reapproval and stale Start/Finish fences.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63. Independent exact-head UX review agent-delivery-753e029b8d80170cf868f691e7c6b8f3 passed all required desktop and phone capture surfaces; the initial stale-page finding was later cleared by the final independent no-cache live-route check, which found the Single sign-on anchor and current setup content."},{"id":"managed-05","attempt":2,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"96a51c8e10d93ffcc9fde29cc6a099991b3b1a771ac037633cf056a44a799127","proof_kind":"hosted","verdict":"pass","observed":"Both database jobs passed independent manual/managed source, expiry and scoped revocation selectors; all required capture simplicity and visual reviews passed.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-54e4a-ources-and-revokes-one-link-auth/desktop-mixed-sources.png":"6ccdfe530ebbb5187e42ddf2ceea480e0f4d1ec591beab6a7980f3fe067f96eb","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-54e4a-ources-and-revokes-one-link-auth/desktop-revoked.png":"8a9eb7253e2eed2399d0db961b8fd1492a7b32aef658999158e28e843ec835e4","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-6e736-ws-manual-and-managed-roles-mobile-chrome/phone-expired-members.png":"43d4cf503f579973922df863834357fff82d74ac6101bb5748b2b0c9519c80d1","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-6e736-ws-manual-and-managed-roles-mobile-chrome/phone-revoke-confirmation.png":"e3782842c8bdefd17ed2ec602f587b4305ee256aaa0177d90f35513bc94cbcd6"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63. Independent exact-head UX review agent-delivery-753e029b8d80170cf868f691e7c6b8f3 passed all required desktop and phone capture surfaces; the initial stale-page finding was later cleared by the final independent no-cache live-route check, which found the Single sign-on anchor and current setup content.","review":{"desktop/mixed-sources":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-54e4a-ources-and-revokes-one-link-auth/desktop-mixed-sources.png","simplicity_verdict":"pass","simplicity":"Manual membership and provider-managed membership are clearly separate.","visual_verdict":"pass","visual":"Source, expiry and effective role are readable in the desktop view."},"desktop/revoked":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-54e4a-ources-and-revokes-one-link-auth/desktop-revoked.png","simplicity_verdict":"pass","simplicity":"The revoked managed access state is clear while manual access remains.","visual_verdict":"pass","visual":"The row separates the revoked managed grant from the retained manual role."},"phone/expired":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-6e736-ws-manual-and-managed-roles-mobile-chrome/phone-expired-members.png","simplicity_verdict":"pass","simplicity":"Expiry status and the independent role sources remain understandable.","visual_verdict":"pass","visual":"The compact phone detail view remains readable with normal scrolling."},"phone/revoke-confirmation":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-6e736-ws-manual-and-managed-roles-mobile-chrome/phone-revoke-confirmation.png","simplicity_verdict":"pass","simplicity":"The selected managed link and revocation action are clear.","visual_verdict":"pass","visual":"Confirmation copy and controls fit the phone flow and are distinguishable."}}},{"id":"connection","attempt":2,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"96a51c8e10d93ffcc9fde29cc6a099991b3b1a771ac037633cf056a44a799127","proof_kind":"hosted","verdict":"pass","observed":"Both database jobs passed explicit connect, cancellation and provider-outage/local-recovery selectors; all required capture simplicity and visual reviews passed.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-e581d-deliberately-and-can-cancel-auth/desktop-connected.png":"7f9d202bc947f178383fcf92cf6887dae1000b15825969bf91e8c9f9ba23c550","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-e581d-deliberately-and-can-cancel-auth/desktop-provider-outage.png":"ff06978d4732d1d3eced622805da7abf779f068f23bce112c1766bc2a24d855b","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-a25f8-connect-form-remains-usable-mobile-chrome/phone-connect-cancelled.png":"3d41e731f32ee054b5a04bcafc51f6f58f79e8cd3a05c66a6017a710f39e3c70","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-a25f8-connect-form-remains-usable-mobile-chrome/phone-password-recovery.png":"e167edba22015e7e2ca3b48fba78053b06488d1fd04f86fb7b14730938253e0a"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63. Independent exact-head UX review agent-delivery-753e029b8d80170cf868f691e7c6b8f3 passed all required desktop and phone capture surfaces; the initial stale-page finding was later cleared by the final independent no-cache live-route check, which found the Single sign-on anchor and current setup content.","review":{"desktop/connected":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-e581d-deliberately-and-can-cancel-auth/desktop-connected.png","simplicity_verdict":"pass","simplicity":"The connected state and refresh guidance are concise and appear once.","visual_verdict":"pass","visual":"The status uses neutral success styling and reads separately from errors."},"desktop/provider-outage":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-e581d-deliberately-and-can-cancel-auth/desktop-provider-outage.png","simplicity_verdict":"pass","simplicity":"The provider outage offers retry while local recovery remains available.","visual_verdict":"pass","visual":"The outage explanation and recovery actions have a clear hierarchy."},"phone/connect-cancelled":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-a25f8-connect-form-remains-usable-mobile-chrome/phone-connect-cancelled.png","simplicity_verdict":"pass","simplicity":"Cancellation returns to the local path without requiring provider credentials.","visual_verdict":"pass","visual":"The phone layout keeps the local sign-in recovery path visible."},"phone/password-recovery":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-a25f8-connect-form-remains-usable-mobile-chrome/phone-password-recovery.png","simplicity_verdict":"pass","simplicity":"Password recovery remains an obvious local option.","visual_verdict":"pass","visual":"The recovery prompt and controls wrap cleanly in the phone view."}}},{"id":"accessible-05","attempt":2,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"96a51c8e10d93ffcc9fde29cc6a099991b3b1a771ac037633cf056a44a799127","proof_kind":"hosted","verdict":"pass","observed":"Hosted desktop and phone suites passed all five tagged journeys with no skips, flakes or unexpected outcomes; independent review passed all required captures.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-004aa--and-error-focus-are-usable-auth/desktop-keyboard-error.png":"244349a86eb5e14bac8571bc7b77a3706d65f25e3765bb1c9168b9828a0c4548","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-d8e43-without-horizontal-overflow-mobile-chrome/phone-long-copy.png":"c392321896650b3046c2ab4b12e030d6b7e312cbe64f47264820ef2df150bedd","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-d8e43-without-horizontal-overflow-mobile-chrome/phone-short-landscape.png":"7c6b45f4f43a7ad00aa5c1e812356e1408cf65fc977a2bed1a8c0ffa0da2ad74"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63. Independent exact-head UX review agent-delivery-753e029b8d80170cf868f691e7c6b8f3 passed all required desktop and phone capture surfaces; the initial stale-page finding was later cleared by the final independent no-cache live-route check, which found the Single sign-on anchor and current setup content.","review":{"desktop/keyboard-error":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-004aa--and-error-focus-are-usable-auth/desktop-keyboard-error.png","simplicity_verdict":"pass","simplicity":"Keyboard error feedback explains the correction path.","visual_verdict":"pass","visual":"The error state remains legible; focus behavior was also verified in browser checks."},"phone/long-copy":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-d8e43-without-horizontal-overflow-mobile-chrome/phone-long-copy.png","simplicity_verdict":"pass","simplicity":"Long copy stays readable without adding horizontal navigation.","visual_verdict":"pass","visual":"Text wraps inside the viewport with no horizontal overflow."},"phone/short-landscape":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-d8e43-without-horizontal-overflow-mobile-chrome/phone-short-landscape.png","simplicity_verdict":"pass","simplicity":"The short landscape layout keeps the editor actions reachable.","visual_verdict":"pass","visual":"The viewport remains usable with scrolling and visible action controls."}}},{"id":"upgrade-05","attempt":2,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"96a51c8e10d93ffcc9fde29cc6a099991b3b1a771ac037633cf056a44a799127","proof_kind":"hosted","verdict":"pass","observed":"Both populated PostgreSQL 19 upgrade matrices and SQLite controls passed; strict negative checkers rejected zero matches; browser login checks passed.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-65cdd-ed-login-keeps-legacy-entry-auth/desktop-unactivated-login.png":"e38d1d4cce99b52d1c6b0580d2912a139dd863b482699c29ceea7e607eeb81d2","/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-249e2-d-login-keeps-password-path-mobile-chrome/phone-unactivated-login.png":"1a6b5315e0b9c438675b116cda42243b6f6a46425389692a89e78824262964af"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63. Independent exact-head UX review agent-delivery-753e029b8d80170cf868f691e7c6b8f3 passed all required desktop and phone capture surfaces; the initial stale-page finding was later cleared by the final independent no-cache live-route check, which found the Single sign-on anchor and current setup content.","review":{"desktop/unactivated-login":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/desktop/auth-team-sso-team-SSO-acc-65cdd-ed-login-keeps-legacy-entry-auth/desktop-unactivated-login.png","simplicity_verdict":"pass","simplicity":"Local sign-in stays primary and the legacy provider entry is distinct.","visual_verdict":"pass","visual":"The form and recovery note align in one readable card."},"phone/unactivated-login":{"capture":"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/browser/phone/auth-mobile-team-sso-mobil-249e2-d-login-keeps-password-path-mobile-chrome/phone-unactivated-login.png","simplicity_verdict":"pass","simplicity":"The stacked local form and legacy provider entry are easy to distinguish.","visual_verdict":"pass","visual":"Full-width actions and recovery guidance fit a normal phone scroll flow."}}},{"id":"policy","attempt":3,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"8b5ecf76ca82107cbdf3f8fcc6d642eb797a6ef4fbece34afd4f5299968927ab","proof_kind":"hosted","verdict":"pass","observed":"Hosted policy, conflict, preservation, authorization and changed-coverage selectors passed in both database jobs; all required capture simplicity and visual reviews passed.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-draft.png":"7c22d4fc98d89e14f2af0f3ccbcabe5f066a5e0864ec73454eb5a62099ab444a","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-conflict.png":"aab0350667425cc711ce85650142b036be7faa06c88f23aa92ed1c92f379e909","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-suspended.png":"694ce81b5d747c78e2787328a7e87f676b9d2f33a2009578a828a34921dfc3ec","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-945c3-ll-owner-and-restores-focus-mobile-chrome/phone-rule-editor.png":"da5ddb04f06fee544ae7f816ec995065e33d4ed196619ecd5d9e8d21094c5c0a","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-945c3-ll-owner-and-restores-focus-mobile-chrome/phone-coverage-review.png":"d6da3f3d4eede007d39073735268995ddadb93dc5d636b54bf909e54c48b32f4"},"review":{"desktop/draft":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The Draft badge and inactive explanation make the first decision clear. The callback has a Copy action and the policy box has a distinct Save draft action.","visual":"The callback and policy form fit within the main grid. Field labels and review panel remain aligned. The next coverage section begins below the fold.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-draft.png","sha256":"7c22d4fc98d89e14f2af0f3ccbcabe5f066a5e0864ec73454eb5a62099ab444a"},"desktop/conflict":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The conflict names the newer server revision and offers distinct Keep edits and reapply and Discard edits actions. The operator's draft remains visible.","visual":"A full-width bordered warning brings focus to recovery. Both actions and the saved input are readable. The right panel repeats the error but leaves the recovery actions visible.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-conflict.png","sha256":"aab0350667425cc711ce85650142b036be7faa06c88f23aa92ed1c92f379e909"},"desktop/suspended":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The Suspended badge and sentence explain why managed access stopped. The saved policy and required groups show what still needs coverage approval.","visual":"The status, group chips, and Policy saved message are distinct. The coverage heading and Review required badge are visible at the lower edge with the rest of the section in the page scroll.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-f71fb-proves-exact-group-coverage-auth/desktop-suspended.png","sha256":"694ce81b5d747c78e2787328a7e87f676b9d2f33a2009578a828a34921dfc3ec"},"phone/rule-editor":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The full-screen editor asks for the group, unit and role in order. Back, Done and Cancel have distinct roles and visible labels.","visual":"The focused group input has a clear outline. Labels and selects occupy one column. The footer keeps Done and Cancel clear of the content.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-945c3-ll-owner-and-restores-focus-mobile-chrome/phone-rule-editor.png","sha256":"da5ddb04f06fee544ae7f816ec995065e33d4ed196619ecd5d9e8d21094c5c0a"},"phone/coverage-review":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Policy save and coverage approval have distinct cards and labels. Exact groups, confirmation, and fresh local proof appear before Approve coverage.","visual":"Group chips wrap within the card. The review badge, checkbox label and approval action all fit. The password fields are empty in the capture.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-945c3-ll-owner-and-restores-focus-mobile-chrome/phone-coverage-review.png","sha256":"d6da3f3d4eede007d39073735268995ddadb93dc5d636b54bf909e54c48b32f4"}}},{"id":"binding-coverage-05","attempt":3,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"8b5ecf76ca82107cbdf3f8fcc6d642eb797a6ef4fbece34afd4f5299968927ab","proof_kind":"hosted","verdict":"pass","observed":"Both database jobs passed exact union coverage, changed-set suspension, reapproval and stale Start/Finish fences.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}},{"id":"managed-05","attempt":3,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"8b5ecf76ca82107cbdf3f8fcc6d642eb797a6ef4fbece34afd4f5299968927ab","proof_kind":"hosted","verdict":"pass","observed":"Both database jobs passed independent manual/managed source, expiry and scoped revocation selectors; all required capture simplicity and visual reviews passed.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-54e4a-ources-and-revokes-one-link-auth/desktop-mixed-sources.png":"818f985b70f733f0841181c80f763a3eedf185d322948e1c171e3c32438845e4","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-54e4a-ources-and-revokes-one-link-auth/desktop-revoked.png":"a60ba22e48aa7e26e96ab7ddb6e3d0cbfcf478dea844ad9fd6c4e20de6330a0f","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-6e736-ws-manual-and-managed-roles-mobile-chrome/phone-expired-members.png":"891979ff891629548da1827fbfab138a239f510a08021fd001511b8a57cfb709","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-6e736-ws-manual-and-managed-roles-mobile-chrome/phone-revoke-confirmation.png":"e3782842c8bdefd17ed2ec602f587b4305ee256aaa0177d90f35513bc94cbcd6"},"review":{"desktop/mixed-sources":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Manual Collaborator remains editable. The separate active managed Maintainer row explains the higher effective role and where managed rules can be edited.","visual":"The modal title, effective role, manual selector and managed audit details are readable at once. The dimmed unit tree sits behind the foreground panel.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-54e4a-ources-and-revokes-one-link-auth/desktop-mixed-sources.png","sha256":"818f985b70f733f0841181c80f763a3eedf185d322948e1c171e3c32438845e4"},"desktop/revoked":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The provider row says Revoked while both the manual selection and effective role read Collaborator. The remaining access is clear.","visual":"The element capture shows the complete member row. The manual selector, retained provider row and audit time lines fit in their respective groups.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-54e4a-ources-and-revokes-one-link-auth/desktop-revoked.png","sha256":"a60ba22e48aa7e26e96ab7ddb6e3d0cbfcf478dea844ad9fd6c4e20de6330a0f"},"phone/expired":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The result names Effective role: Viewer, keeps editable manual Viewer, and labels managed Maintainer as Expired. The role distinction needs no interaction to understand.","visual":"The dialog fits the Pixel 5 viewport. The managed status and two timestamp lines remain legible. Close, the manual selector, and the member controls fit with comfortable spacing.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-6e736-ws-manual-and-managed-roles-mobile-chrome/phone-expired-members.png","sha256":"891979ff891629548da1827fbfab138a239f510a08021fd001511b8a57cfb709"},"phone/revoke-confirmation":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The dialog names linked-member and explains the scope of revocation, including the retained independent manual role and connection. Cancel is clearly separate from the confirm action.","visual":"The focused password field, complete description, Close, Cancel and Revoke managed access are visible together. The dimmed policy action is outside the foreground dialog.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-6e736-ws-manual-and-managed-roles-mobile-chrome/phone-revoke-confirmation.png","sha256":"e3782842c8bdefd17ed2ec602f587b4305ee256aaa0177d90f35513bc94cbcd6"}}},{"id":"connection","attempt":3,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"8b5ecf76ca82107cbdf3f8fcc6d642eb797a6ef4fbece34afd4f5299968927ab","proof_kind":"hosted","verdict":"pass","observed":"Both database jobs passed explicit connect, cancellation and provider-outage/local-recovery selectors; all required capture simplicity and visual reviews passed.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-e581d-deliberately-and-can-cancel-auth/desktop-connected.png":"62962cd47340f60b2069469aca555a3f7d5e18444de66f9cd2bfca57d62e6cc4","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-e581d-deliberately-and-can-cancel-auth/desktop-provider-outage.png":"ff06978d4732d1d3eced622805da7abf779f068f23bce112c1766bc2a24d855b","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-a25f8-connect-form-remains-usable-mobile-chrome/phone-connect-cancelled.png":"3d41e731f32ee054b5a04bcafc51f6f58f79e8cd3a05c66a6017a710f39e3c70","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-a25f8-connect-form-remains-usable-mobile-chrome/phone-password-recovery.png":"e167edba22015e7e2ca3b48fba78053b06488d1fd04f86fb7b14730938253e0a"},"review":{"desktop/connected":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"A single Connected result in Security explains how to refresh managed access and offers one Sign in with SSO action.","visual":"The SSO card separates from password and session settings. The status, explanation and action are aligned and visible without scrolling.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-e581d-deliberately-and-can-cancel-auth/desktop-connected.png","sha256":"62962cd47340f60b2069469aca555a3f7d5e18444de66f9cd2bfca57d62e6cc4"},"desktop/provider-outage":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The outage notice gives a direct retry and leaves local email and password sign-in prominent.","visual":"The recovery notice and retry sit below the primary Sign in action inside the same card. The controls and explanatory copy fit.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-e581d-deliberately-and-can-cancel-auth/desktop-provider-outage.png","sha256":"ff06978d4732d1d3eced622805da7abf779f068f23bce112c1766bc2a24d855b"},"phone/connect-cancelled":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The message confirms cancellation and that the account is intact. Connect remains immediately available to retry.","visual":"The red text wraps inside the SSO card. The full-width Connect action fits on screen. Supplementary text continues in the normal scroll area.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-a25f8-connect-form-remains-usable-mobile-chrome/phone-connect-cancelled.png","sha256":"3d41e731f32ee054b5a04bcafc51f6f58f79e8cd3a05c66a6017a710f39e3c70"},"phone/password-recovery":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Password sign-in remains first. The outage message names the fallback and locates Try again beside that explanation.","visual":"Email, Password, Sign in, Try again and the secondary provider entry each have a visible touch target. Text wraps inside the card.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-a25f8-connect-form-remains-usable-mobile-chrome/phone-password-recovery.png","sha256":"e167edba22015e7e2ca3b48fba78053b06488d1fd04f86fb7b14730938253e0a"}}},{"id":"accessible-05","attempt":3,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"8b5ecf76ca82107cbdf3f8fcc6d642eb797a6ef4fbece34afd4f5299968927ab","proof_kind":"hosted","verdict":"pass","observed":"Hosted desktop and phone suites passed all five tagged journeys with no skips, flakes or unexpected outcomes; independent review passed all required captures.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-004aa--and-error-focus-are-usable-auth/desktop-keyboard-error.png":"244349a86eb5e14bac8571bc7b77a3706d65f25e3765bb1c9168b9828a0c4548","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-d8e43-without-horizontal-overflow-mobile-chrome/phone-long-copy.png":"c392321896650b3046c2ab4b12e030d6b7e312cbe64f47264820ef2df150bedd","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-d8e43-without-horizontal-overflow-mobile-chrome/phone-short-landscape.png":"71ddea87253d193b58763b92a28ddf42f9ca2ff847601076265c23c3c941e2ce"},"review":{"desktop/keyboard-error":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The visible Admission groups label and inline requirement identify how to recover from the empty-policy submission. The hosted assertion confirms focus on that field.","visual":"The focused groups control and error stay clear of the sticky header. In the captured scroll position the neighboring Admission domains label is partly under the header. Its input, the focused label, and the actionable error are visible.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-004aa--and-error-focus-are-usable-auth/desktop-keyboard-error.png","sha256":"244349a86eb5e14bac8571bc7b77a3706d65f25e3765bb1c9168b9828a0c4548"},"phone/long-copy":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Pseudolocalized field labels remain identifiable and the full-height editor preserves Back, Done and Cancel.","visual":"The translated-looking fixture text and diacritics fit within the label and select widths. The bottom actions are legible with no horizontal clipping in this state.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-d8e43-without-horizontal-overflow-mobile-chrome/phone-long-copy.png","sha256":"c392321896650b3046c2ab4b12e030d6b7e312cbe64f47264820ef2df150bedd"},"phone/short-landscape":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"After scrolling the editor, the selected unit and role remain obvious. Back and both footer actions remain available.","visual":"The 568 × 320 CSS viewport keeps the full selectors and footer visible with no sideways crop. The earlier capture uses another equally short seeded unit name.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-d8e43-without-horizontal-overflow-mobile-chrome/phone-short-landscape.png","sha256":"71ddea87253d193b58763b92a28ddf42f9ca2ff847601076265c23c3c941e2ce"}}},{"id":"upgrade-05","attempt":3,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"8b5ecf76ca82107cbdf3f8fcc6d642eb797a6ef4fbece34afd4f5299968927ab","proof_kind":"hosted","verdict":"pass","observed":"Both populated PostgreSQL 19 upgrade matrices and SQLite controls passed; strict negative checkers rejected zero matches; browser login checks passed.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-65cdd-ed-login-keeps-legacy-entry-auth/desktop-unactivated-login.png":"e38d1d4cce99b52d1c6b0580d2912a139dd863b482699c29ceea7e607eeb81d2","/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-249e2-d-login-keeps-password-path-mobile-chrome/phone-unactivated-login.png":"1a6b5315e0b9c438675b116cda42243b6f6a46425389692a89e78824262964af"},"review":{"desktop/unactivated-login":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Local sign-in and the Legacy OIDC entry are plainly separated. The operator recovery guidance is visible.","visual":"The centered login card has readable labels and distinct primary and secondary actions. The footer copy wraps within the card.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/desktop/auth-team-sso-team-SSO-acc-65cdd-ed-login-keeps-legacy-entry-auth/desktop-unactivated-login.png","sha256":"e38d1d4cce99b52d1c6b0580d2912a139dd863b482699c29ceea7e607eeb81d2"},"phone/unactivated-login":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The same password and Legacy OIDC choices appear in reading order with a clear primary local sign-in action.","visual":"Both actions span the available card width. Inputs, option divider and operator guidance fit without horizontal clipping.","capture":"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/sso-access-ui-browser-05/phone/auth-mobile-team-sso-mobil-249e2-d-login-keeps-password-path-mobile-chrome/phone-unactivated-login.png","sha256":"1a6b5315e0b9c438675b116cda42243b6f6a46425389692a89e78824262964af"}}},{"id":"accessible-05","attempt":4,"revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","tested_revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","digest":"7a19e36c7ababbe6ddd7b2b322ff900b152a14a9af6f589e1151a4e90b074797","proof_kind":"hosted","verdict":"pass","observed":"The browser job passed i18n:check and both browser projects; the 18-surface visual delta recheck passed.","resolution":"Fresh run 51711581871 attempt 1 on the exact c572 snapshot. The current feature checkout has a different input fingerprint; this attempt is retained as historical proof and does not satisfy its current gate.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json":"7e90b358abcc78a8cbc83ddb063dc1011da5373b15a3ec672fd35cd82a257eaa"}},{"id":"binding-coverage-05","attempt":4,"revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","tested_revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","digest":"7a19e36c7ababbe6ddd7b2b322ff900b152a14a9af6f589e1151a4e90b074797","proof_kind":"hosted","verdict":"pass","observed":"Exact binding-coverage selectors passed in PostgreSQL 19 and both browser projects.","resolution":"Fresh run 51711581871 attempt 1 on the exact c572 snapshot. The current feature checkout has a different input fingerprint; this attempt is retained as historical proof and does not satisfy its current gate.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json":"7e90b358abcc78a8cbc83ddb063dc1011da5373b15a3ec672fd35cd82a257eaa"}},{"id":"connection","attempt":4,"revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","tested_revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","digest":"7a19e36c7ababbe6ddd7b2b322ff900b152a14a9af6f589e1151a4e90b074797","proof_kind":"hosted","verdict":"pass","observed":"Connect, cancel and provider-outage selectors passed in PostgreSQL 19 and both browser projects.","resolution":"Fresh run 51711581871 attempt 1 on the exact c572 snapshot. The current feature checkout has a different input fingerprint; this attempt is retained as historical proof and does not satisfy its current gate.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json":"7e90b358abcc78a8cbc83ddb063dc1011da5373b15a3ec672fd35cd82a257eaa"}},{"id":"managed-05","attempt":4,"revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","tested_revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","digest":"7a19e36c7ababbe6ddd7b2b322ff900b152a14a9af6f589e1151a4e90b074797","proof_kind":"hosted","verdict":"pass","observed":"Managed source, expiry and revoke selectors passed in PostgreSQL 19 and both browser projects.","resolution":"Fresh run 51711581871 attempt 1 on the exact c572 snapshot. The current feature checkout has a different input fingerprint; this attempt is retained as historical proof and does not satisfy its current gate.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json":"7e90b358abcc78a8cbc83ddb063dc1011da5373b15a3ec672fd35cd82a257eaa"}},{"id":"policy","attempt":4,"revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","tested_revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","digest":"7a19e36c7ababbe6ddd7b2b322ff900b152a14a9af6f589e1151a4e90b074797","proof_kind":"hosted","verdict":"pass","observed":"Policy selectors passed in both PostgreSQL jobs and both browser projects.","resolution":"Fresh run 51711581871 attempt 1 on the exact c572 snapshot. The current feature checkout has a different input fingerprint; this attempt is retained as historical proof and does not satisfy its current gate.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json":"7e90b358abcc78a8cbc83ddb063dc1011da5373b15a3ec672fd35cd82a257eaa"}},{"id":"upgrade-05","attempt":4,"revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","tested_revision":"7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2","digest":"7a19e36c7ababbe6ddd7b2b322ff900b152a14a9af6f589e1151a4e90b074797","proof_kind":"hosted","verdict":"pass","observed":"Order 05 upgrade reports, comparator checks and zero-match rejection passed; both browser upgrade tags passed.","resolution":"Fresh run 51711581871 attempt 1 on the exact c572 snapshot. The current feature checkout has a different input fingerprint; this attempt is retained as historical proof and does not satisfy its current gate.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json":"7e90b358abcc78a8cbc83ddb063dc1011da5373b15a3ec672fd35cd82a257eaa"}},{"id":"binding-coverage-05","observed":"Exact hosted evidence passed; see the linked scenario proof ledger.","evidence":["/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-receipt-proof.json"],"revision":"58f4a30077aad7d7a2603b6036728ec318e3d6d3","attempt":5,"digest":"1e989c7c3e93d8b2fa668e394228322f2e2150d600cc4036632a41fc066a4f7d","verdict":"pass","proof_kind":"hosted","sha256":{"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-receipt-proof.json":"9fa45c9154801b187496872d9dc4c0211d61fe2b65f871c71aedc4d2e9b062db"},"resolution":"Run 52131154921 attempt 1 refreshed stale proof."},{"id":"managed-05","observed":"Hosted assertions and both independent layout verdicts passed.","review":{"desktop/mixed-sources":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Manual Collaborator, managed Maintainer and…","visual":"The modal groups the read-only managed row,…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/06.png"},"desktop/revoked":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Revoked beside the retained manual Collaborator and…","visual":"The cropped member row keeps source, status,…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/07.png"},"phone/expired":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Expired Maintainer is still shown as history.…","visual":"The separate managed row and both timestamps fit.…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/08.png"},"phone/revoke-confirmation":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The prompt names the member and explains which…","visual":"The dialog title, close icon, focused password…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/09.png"}},"evidence":["/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json"],"revision":"58f4a30077aad7d7a2603b6036728ec318e3d6d3","attempt":5,"digest":"1e989c7c3e93d8b2fa668e394228322f2e2150d600cc4036632a41fc066a4f7d","verdict":"pass","proof_kind":"hosted","sha256":{"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json":"50859c6a908c8d71b4d4cf22aab7ed84b0390d19640d395ce1ed6ce660c5c267","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/06.png":"5d9001f25dc80aaaf2c5754f44a181306a57f884b9949574cb21e10f64126baa","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/07.png":"8de1f4b147f6f8e7c3e46f9aa7b766a1ea26f4de691511658000b894b9c35175","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/08.png":"9cd70c033c3d6ac6e91dc630ef5ed364d7731a1faef9f41a86aa94412cdafb94","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/09.png":"e3782842c8bdefd17ed2ec602f587b4305ee256aaa0177d90f35513bc94cbcd6"},"resolution":"Run 52131154921 attempt 1 refreshed stale proof."},{"id":"connection","observed":"Hosted assertions and both independent layout verdicts passed.","review":{"desktop/connected":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Connected presents one SSO refresh action beside an…","visual":"The SSO heading, status and action align and stay…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/10.png"},"desktop/provider-outage":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The error offers retry and keeps password sign-in…","visual":"The outage panel and alternate provider option fit…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/11.png"},"phone/connect-cancelled":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The cancellation states that the account stayed…","visual":"The cancellation message wraps inside the SSO card,…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/12.png"},"phone/password-recovery":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The outage leaves the password action available and…","visual":"The login fields, inline status, retry and…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/13.png"}},"evidence":["/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json"],"revision":"58f4a30077aad7d7a2603b6036728ec318e3d6d3","attempt":5,"digest":"1e989c7c3e93d8b2fa668e394228322f2e2150d600cc4036632a41fc066a4f7d","verdict":"pass","proof_kind":"hosted","sha256":{"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json":"50859c6a908c8d71b4d4cf22aab7ed84b0390d19640d395ce1ed6ce660c5c267","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/10.png":"14f534d593f409b75a7a4ada321b36fa01587dbf6697fe6f14acba5d5b36e5d2","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/11.png":"ff06978d4732d1d3eced622805da7abf779f068f23bce112c1766bc2a24d855b","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/12.png":"3d41e731f32ee054b5a04bcafc51f6f58f79e8cd3a05c66a6017a710f39e3c70","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/13.png":"e167edba22015e7e2ca3b48fba78053b06488d1fd04f86fb7b14730938253e0a"},"resolution":"Run 52131154921 attempt 1 refreshed stale proof."},{"id":"accessible-05","observed":"Hosted assertions and both independent layout verdicts passed.","review":{"desktop/keyboard-error":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The inline message states that admission needs a…","visual":"The error treatment, focused field and corrective…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/14.png"},"phone/long-copy":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Pseudo-localized labels preserve the same field…","visual":"Accents, selectors and the focused input remain…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/15.png"},"phone/short-landscape":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The selected unit and role are visible after…","visual":"At 568 × 320 CSS px the two visible selects fit…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/16.png"}},"evidence":["/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json"],"revision":"58f4a30077aad7d7a2603b6036728ec318e3d6d3","attempt":5,"digest":"1e989c7c3e93d8b2fa668e394228322f2e2150d600cc4036632a41fc066a4f7d","verdict":"pass","proof_kind":"hosted","sha256":{"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json":"50859c6a908c8d71b4d4cf22aab7ed84b0390d19640d395ce1ed6ce660c5c267","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/14.png":"244349a86eb5e14bac8571bc7b77a3706d65f25e3765bb1c9168b9828a0c4548","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/15.png":"c392321896650b3046c2ab4b12e030d6b7e312cbe64f47264820ef2df150bedd","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/16.png":"0c661052ef18ab63e6818309d2e1a7f665fba12955c3d1ed8ca1d129eba530da"},"resolution":"Run 52131154921 attempt 1 refreshed stale proof."},{"id":"upgrade-05","observed":"Hosted assertions and both independent layout verdicts passed.","review":{"desktop/unactivated-login":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The local password form is primary and Legacy OIDC…","visual":"The centered panel fits the two actions and local…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/17.png"},"phone/unactivated-login":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Local password sign-in is primary, with Legacy OIDC…","visual":"Full-width actions and a cleanly wrapped recovery…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/18.png"}},"evidence":["/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json"],"revision":"58f4a30077aad7d7a2603b6036728ec318e3d6d3","attempt":5,"digest":"1e989c7c3e93d8b2fa668e394228322f2e2150d600cc4036632a41fc066a4f7d","verdict":"pass","proof_kind":"hosted","sha256":{"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json":"50859c6a908c8d71b4d4cf22aab7ed84b0390d19640d395ce1ed6ce660c5c267","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/17.png":"e38d1d4cce99b52d1c6b0580d2912a139dd863b482699c29ceea7e607eeb81d2","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/18.png":"1a6b5315e0b9c438675b116cda42243b6f6a46425389692a89e78824262964af"},"resolution":"Run 52131154921 attempt 1 refreshed stale proof."},{"id":"policy","verdict":"fail","observed":"Independent review found 4.065:1 warning badge contrast below 4.5:1 on three required surfaces.","review":{"desktop/draft":{"simplicity_verdict":"pass","visual_verdict":"fail","simplicity":"Draft and inactive copy explain the state. Callback…","visual":"The fields align and Save draft is visible. The…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/01.png"},"desktop/conflict":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Keep edits and reapply and Discard edits sit beside…","visual":"The bordered recovery panel stands out above the…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/02.png"},"desktop/suspended":{"simplicity_verdict":"pass","visual_verdict":"fail","simplicity":"The status explanation keeps suspension distinct…","visual":"The saved outcome and group chips have clear…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/03.png"},"phone/rule-editor":{"simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Back, Exact group ID, Unit and Role give the editor…","visual":"The full-height editor has a visible input focus…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/04.png"},"phone/coverage-review":{"simplicity_verdict":"pass","visual_verdict":"fail","simplicity":"Policy saved and the separate approval section…","visual":"The explanatory text, chips and approval control…","capture":"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/05.png"}},"evidence":["/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json"],"revision":"58f4a30077aad7d7a2603b6036728ec318e3d6d3","attempt":5,"digest":"1e989c7c3e93d8b2fa668e394228322f2e2150d600cc4036632a41fc066a4f7d","proof_kind":"hosted","sha256":{"/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/05-visual-proof.json":"50859c6a908c8d71b4d4cf22aab7ed84b0390d19640d395ce1ed6ce660c5c267","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/01.png":"3caea7cdaecc0a2ae9291477b706b745fc92b83c6c1a45f8474951005d9d4b13","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/02.png":"940980a3359455ccda19a3789aea90c3c98a99876f3e5da1a2c7e8905c5d7c96","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/03.png":"b2bb73cb16d48dbd63c7b12998ec7cd702c86dd11591ffeaa2a305be2f922728","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/04.png":"da5ddb04f06fee544ae7f816ec995065e33d4ed196619ecd5d9e8d21094c5c0a","/root/.cache/kdev-control/runs/team-sso-prereq-52131154921-nsq0hw/c/05.png":"d6da3f3d4eede007d39073735268995ddadb93dc5d636b54bf909e54c48b32f4"},"resolution":"Run 52131154921 attempt 1 refreshed stale proof."}]
```
