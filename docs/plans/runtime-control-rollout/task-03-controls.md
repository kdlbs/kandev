---
id: "03-controls"
specification_version: 1
title: "Separate permanent installation controls"
status: in_progress
wave: 3
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-ROLLOUT-003
acceptance_criteria:
  - AC-PLATFORM-ROLLOUT-003.1
  - AC-PLATFORM-ROLLOUT-003.2
  - AC-PLATFORM-ROLLOUT-003.3
  - AC-PLATFORM-ROLLOUT-003.4
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
---

# Separate permanent installation controls

## Summary

Graduate opt-in Authentication alongside SSH and Canvases, reuse the existing editor and add localized System navigation, search and breadcrumbs. Update public authentication, security, canvases, executors, SSH and configuration guides.

## In scope

REQ-PLATFORM-ROLLOUT-003 and affected contract tests. Extend existing fixtures, keep unrelated defaults intact.

Add /settings/system/installation-controls and a pointer from Feature Toggles. Retain the full dependency snapshot while scoping edits. Remove orderChangedFlags. Replace the single-save ordering assertions in organization-flags.spec.ts and mobile-organization-flags.spec.ts with two page visits and saves, Organizations off then Auth off, reverse for enabling. Assert one relevant PATCH per save, restart readback and bidirectional localized prerequisite links. Update auth-screenshots.spec.ts capture 04 to visit the new route and assert the Auth card. Follow the manifest ADR, skill, owner spec and public documentation assignments.

## Out of scope

Other controls, new permissions and plugin implementation.

## Acceptance

- AC-PLATFORM-ROLLOUT-003.1 Each control appears once, risks and lock visible, drafts survive failed save, unauthorized write rejected, unrelated choices unchanged.
- AC-PLATFORM-ROLLOUT-003.2 SSH and Canvases default on everywhere, locked choices win, disabled capability inaccessible, conversion works and the other control remains independent.

- AC-PLATFORM-ROLLOUT-003.3 Keep Auth opt-in and verify setup, ownership, upgrades and locks.
- AC-PLATFORM-ROLLOUT-003.4 Preserve Organizations prerequisites, SSO authority and reversible access changes.

## ASCII UI preview

### UI-03 — Separate permanent installation controls

AC-PLATFORM-ROLLOUT-003.1 through AC-PLATFORM-ROLLOUT-003.4. Settings > System on desktop and phone.

```text
Before: Feature Toggles > Authentication, SSH, Canvases
After:  Installation controls
Authentication & users   [Off] [Reset]
SSH Connection Manager   [On]  Locked by environment
Canvases     Running On   [Off] [Reset]
Save Auth changes > Review access risks
[Cancel] [Enable / Disable]
If blocked: Turn off Organizations first > Feature Toggles
[Save]    Restart required
Save failed            [Retry]
```

Use one scrolling column. On phones wrap labels and place actions below values. Preserve keyboard focus and accessible status text. Grouping and visibility are required, spacing and wording illustrative.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/runtimeflags/rollout_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_disabled_test.go",
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/runtimeflags/registry_test.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/service_test.go",
    "apps/web/components/settings/system/feature-toggles-settings.tsx",
    "apps/web/components/settings/system/feature-toggles-settings.test.tsx",
    "apps/web/lib/settings-discovery/catalog/system.ts",
    "apps/web/e2e/tests/settings/candidate-flags.spec.ts",
    "apps/web/e2e/tests/settings/ssh-connections-disabled.spec.ts",
    "apps/web/e2e/tests/canvas/plugin-canvas.spec.ts",
    "apps/web/e2e/tests/settings/mobile-feature-toggles-restart.spec.ts",
    "apps/backend/internal/runtimeflags/dependency_test.go",
    "apps/backend/internal/runtimeflags/service.go",
    "apps/web/e2e/tests/auth/auth-lifecycle.spec.ts",
    "apps/web/e2e/tests/auth/organization-flags.spec.ts",
    "apps/web/e2e/tests/auth/mobile-organization-flags.spec.ts",
    "apps/web/e2e/helpers/auth.ts",
    "apps/web/src/settings-routes.tsx",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts",
    "apps/web/components/settings/settings-breadcrumb-labels.ts",
    "apps/web/lib/settings-discovery/coverage-inventory.ts",
    "apps/web/components/app-sidebar/sections/settings/settings-tree.test.ts",
    "apps/web/components/settings/system/system-route-copy.test.ts",
    "apps/web/components/settings/system/feature-toggle-card.tsx",
    "apps/web/e2e/tests/system/sidebar-navigation.spec.ts",
    "apps/web/e2e/tests/auth/auth-screenshots.spec.ts",
    "apps/backend/internal/profiles/profiles_test.go",
    "apps/backend/internal/backendapp/ssh_connections_test.go",
    "apps/backend/internal/sshconnections/migration_test.go",
    "apps/web/e2e/tests/canvas/mobile-plugin-canvas.spec.ts",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/components/settings/system/installation-controls-settings.tsx",
    "apps/web/components/settings/system/installation-controls-settings.test.tsx",
    "apps/web/components/settings/system/installation-controls-route.tsx",
    "apps/web/components/settings/system/runtime-flag-groups.ts",
    "apps/web/lib/auth/org-config-manage.ts",
    "apps/web/lib/auth/org-config-manage.test.ts",
    "apps/web/hooks/domains/auth/use-org-config-manage.ts",
    "docs/decisions/2026-12-29-permanent-installation-controls.md"
  ],
  "scenarios": [
    {
      "id": "controls-default",
      "ac": [
        "AC-PLATFORM-ROLLOUT-003.1"
      ],
      "owner": "03-controls",
      "setup": "Admin and ordinary user, existing settings and forced SSH lock",
      "action": "Navigate both groups, stage one change, inject save failure, retry and attempt unauthorized PATCH",
      "expected": "Each control appears once, risks and lock visible, drafts survive failed save, unauthorized write rejected, unrelated choices unchanged",
      "check": "TestDefinitionsIncludeCanvasMetadata and TestCutoverSSHDefaults and TestInstallationControlsOverrides plus settings/candidate-flags.spec.ts and settings/mobile-feature-toggles-restart.spec.ts. Capture assertions and screenshots on both layouts.",
      "surfaces": [
        "desktop/locked",
        "desktop/save-error",
        "desktop/retry",
        "phone/locked",
        "phone/save-error",
        "phone/retry"
      ]
    },
    {
      "id": "controls-recovery",
      "ac": [
        "AC-PLATFORM-ROLLOUT-003.2"
      ],
      "owner": "03-controls",
      "setup": "Admin and ordinary user, existing settings and forced SSH lock",
      "action": "Upgrade with opposite saved values and environment locks, then reset and restart each combination. Invoke canvas tools and SSH launch, recovery and local conversion",
      "expected": "Default on everywhere, locked choices win, disabled capability inaccessible, conversion works and the other control remains independent",
      "check": "TestDefinitionsIncludeCanvasMetadata and TestCutoverSSHDefaults and TestInstallationControlsOverrides plus settings/candidate-flags.spec.ts and settings/mobile-feature-toggles-restart.spec.ts. Capture assertions and screenshots on both layouts.",
      "surfaces": [
        "desktop/disabled",
        "desktop/reset",
        "phone/disabled",
        "phone/reset"
      ]
    },
    {
      "id": "auth-setup",
      "ac": [
        "AC-PLATFORM-ROLLOUT-003.3"
      ],
      "owner": "03-controls",
      "setup": "Private disposable single-user installation with a workspace and secret, plus upgraded locked and saved variants",
      "action": "Confirm Auth on, restart, finish setup, restart again, inspect access as admin and signed-out visitor, repeat with environment locks",
      "expected": "Off in every clean profile, existing choices honored, setup once, original ownership assigned to first admin, sign-in required",
      "check": "Compare persisted and running flags, login state and workspace ownership in the auth and mobile suites below. Capture both layouts and redact secrets.",
      "surfaces": [
        "desktop/confirm",
        "desktop/setup",
        "desktop/login",
        "phone/confirm",
        "phone/setup",
        "phone/login"
      ]
    },
    {
      "id": "auth-dependency",
      "ac": [
        "AC-PLATFORM-ROLLOUT-003.4"
      ],
      "owner": "03-controls",
      "setup": "Existing admin with Organizations enabled, stale second tab and a separate SSO-restricted identity",
      "action": "Try disable and reset via UI and API, try enabling Organizations with Auth off, test SSO denial, then as authorized admin turn Organizations off, cancel and confirm Auth off, restart and re-enable",
      "expected": "No invalid or cancelled mutation. Guidance links across pages. Only authorized confirmed changes apply on restart and ownership survives",
      "check": "Compare persisted and running flags, login state and workspace ownership in the auth and mobile suites below. Capture both layouts and redact secrets.",
      "surfaces": [
        "desktop/blocked",
        "desktop/cancel",
        "desktop/restored",
        "phone/blocked",
        "phone/cancel",
        "phone/restored"
      ]
    },
    {
      "id": "auth-save",
      "ac": [
        "AC-PLATFORM-ROLLOUT-003.4"
      ],
      "owner": "03-controls",
      "setup": "Stage an unrelated edit alongside Auth, then repeat via effective Reset",
      "action": "Save, inspect direction-specific copy, cancel by Escape, retry and confirm",
      "expected": "No writes before confirmation. Cancel reverts only Auth, restores focus and keeps unrelated edits. Unchanged effective Reset needs no prompt",
      "check": "feature-toggles-settings.test.tsx and desktop and phone organization-flags specs",
      "surfaces": [
        "desktop/enable",
        "desktop/disable",
        "desktop/reset",
        "desktop/cancel",
        "phone/enable",
        "phone/disable",
        "phone/reset",
        "phone/cancel"
      ]
    },
    {
      "id": "ssh-off",
      "ac": [
        "AC-PLATFORM-ROLLOUT-003.2"
      ],
      "owner": "03-controls",
      "setup": "Disabled SSH manager and legacy profile on disposable store",
      "action": "Attempt remote launch and recovery with a recording dialer and run local conversion twice",
      "expected": "No remote dial or credential access. Local conversion succeeds once and is idempotent",
      "check": "Extend TestSSHConnectionsCompositionHonorsFeatureFlag with disabled-launch and disabled-recovery subtests through actual entry points and TestMigrationConvergesOffline with disabled conversion",
      "surfaces": []
    }
  ]
}
```

## Verification

Follow the [pilot and release gates](plan.md#release-gates-and-owner-documents) and record evidence in Results.

The highest risk is inadvertently removing sign-in protection. For AC-PLATFORM-ROLLOUT-003.3 and .4 run the setup and dependency scenarios above on isolated loopback fixtures. Compare saved choices before and after denied requests and check an anonymous browser after each restart. Verify the enabling warning covers first-admin ownership and shared host credentials. Verify the disabling warning describes open access.

Use an admin and ordinary user, existing settings and forced SSH lock. For AC-PLATFORM-ROLLOUT-003.1, navigate both groups, stage one change, inject save failure, retry and attempt unauthorized patch. For AC-PLATFORM-ROLLOUT-003.2, upgrade with opposite saved values and environment locks, then reset and restart each combination. Invoke canvas tools and SSH launch, recovery and local conversion. Record before and after values, relevant route responses and desktop and phone captures for each state. Use profile tests for real defaults and explicit matching overrides for E2E. Do not infer production behavior from E2E defaults. Run from root after manifest setup.

```bash
(cd apps/backend && go test -trimpath ./internal/profiles ./internal/runtimeflags ./internal/common/config -run 'InstallationControls|Profile|RuntimeFlag|DefinitionsIncludeCanvasMetadata|CutoverSSHDefaults|Organization|SSO')
(cd apps && pnpm --filter @kandev/web test -- components/settings/system/feature-toggles-settings.test.tsx components/app-sidebar/sections/settings/settings-tree.test.ts components/settings/system/system-route-copy.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/candidate-flags.spec.ts tests/settings/ssh-connections-disabled.spec.ts tests/canvas/plugin-canvas.spec.ts tests/system/sidebar-navigation.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-feature-toggles-restart.spec.ts tests/auth/mobile-organization-flags.spec.ts tests/canvas/mobile-plugin-canvas.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project auth tests/auth/auth-lifecycle.spec.ts tests/auth/organization-flags.spec.ts tests/auth/auth-screenshots.spec.ts)
(cd apps/backend && go test -trimpath ./internal/backendapp ./internal/sshconnections -run "SSHConnectionsCompositionHonorsFeatureFlag|MigrationConvergesOffline")
git diff --check
```

## Files likely touched

Extend TestDefinitionsIncludeCanvasMetadata and TestCutoverSSHDefaults in place for stable metadata and unchanged defaults. Update every system.json locale and any affected navigation catalog. See scenario inputs and docs/public/configuration.md. Update affected owner specs alongside the rollout.

## Dependencies

None. Serialize shared file edits in manifest order.

## Risks

A saved false becomes true or a hidden draft is submitted. Stop on mismatches and restore the prior override before retry.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/runtime-control-rollout.md), [design](../../specs/platform/system-design/runtime-control-rollout.md) and the scenario files above.

## Resume

```json
{
  "progress": "Completed the installation-controls route, scoped drafts/confirmation flow, ADR, skill and public-guide updates plus focused runtime-flag/UI checks. Linked browser specs now pass locally; release evidence is still open.",
  "files": "Installation-controls route/UI/component tests, runtime-flag groups and auth permission helpers, ADR/skill/spec/public docs and updated desktop/phone auth/settings specs recorded in Scenarios inputs.",
  "evidence": "Rebased onto origin/main 4efa800ddc on 2026-12-30 and reran the linked browser specs. Added TestInstallationControlsOverrides and the disabled SSH dial cases. A production-profile pilot confirmed the clean defaults. Receipt: ssh-off pass.",
  "remaining": "controls-default, controls-recovery, auth-setup, auth-dependency and auth-save: reviewed captures for every surface and the steps each action lists, including SSO-restricted and stale-tab cases.",
  "next": "Drive the five browser scenarios on a production-profile instance and record their receipts.",
  "code_complete": true
}
```

## Results

```json
[
  {
    "id": "ssh-off",
    "attempt": 1,
    "revision": "4efa800ddc8e2a7cbf1286cf26f51e173ace1690-dirty",
    "digest": "37355635a5806dd420763e44838e796c7e1739d1fcb61f6d5a540662bb30fcaa",
    "observed": "With no connection manager wired, managed launch and recovery fail with ErrDisabled and legacy launch with ErrInvalidRoute before any dial. TestMigrationConvergesOffline passed. The launch and recovery cases live in the lifecycle package rather than as subtests of TestSSHConnectionsCompositionHonorsFeatureFlag, which also passed.",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-ssh-inbox.txt",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-backendapp.txt"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-backendapp.txt": "de303b91c01bf44eccfde6f0e3cd41fbb44ad67175a32d17e4d26596f0c1356e",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-ssh-inbox.txt": "930909673741c44f6fb89f0d3937c287961d171db9de423b7f9987ca5dfbcb66"
    },
    "observed_at": "2026-12-30T12:27:47Z"
  }
]
```

## Notes

Added `/settings/system/installation-controls` for stable Authentication & users, SSH Connection Manager and Canvases with independent visible-group drafts, running/requested values, full-snapshot dependency checks, prerequisite links and Auth direction-specific confirmation. Kept auth off and SSH/Canvases on default with environment locks; retained permanent Canvases off switch. Added ADR, skill and public documentation updates plus registry/service/UI tests. Focused tests, typecheck, lint, i18n and docs validation passed. The linked browser suites passed locally on 2026-12-30.
