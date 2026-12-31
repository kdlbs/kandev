---
id: "05-office"
specification_version: 1
title: "Office registration"
status: done
wave: 5
depends_on: ["04-settings"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-APPS-003
acceptance_criteria:
  - AC-UI-WORKSPACE-APPS-003.1
system_design:
  - ../../specs/ui/system-design/workspace-apps.md
---

# Task 05 · Office registration

## Summary

Office obeys the workspace switch within the existing runtime limit. Its binding and data survive.

## Declaration slice

Register the Office label, icon, Home route and Settings index metadata in
the existing app declaration. The install flag and Office workflow binding
determine eligibility together. The existing Office routes and service
ownership continue to drive runtime behavior. The published Settings
catalogue and workspace Apps controls contain Kanban only. Task 05 remains
open for the later switch and its acceptance scenarios.

The declaration slice replays Home, sidebar, phone menu, command, Office
route bootstrap, workspace data-loading and Settings search tests on both
sides of the registration change. The declaration table covers ordinary
workspaces, Office-bound workspaces, and the install flag when disabled.

## In scope

- Declare Office with the existing runtime ceiling and binding. Replace the legacy mode branch in navigation with resolved app ownership. Keep domain type checks for workflow identity, deletion and service calls.
- Gate addOfficeRouteState, OfficeRoutes, setup, workspace hooks and cross-links. Preserve authorized identifier lookup. Link from the host settings index to existing workspace forms.

## Off means off

User decision, 30 December 2026. It replaces the earlier rule that background
work continues. While Office is off for a workspace no new Office agent work
starts on a timer or trigger. Queued and running runs finish. Nothing is
deleted, disarmed or rewritten.

| Starter | While off | Why |
| --- | --- | --- |
| Scheduled routines | Stopped. The cursor moves to the next future slot | Missed runs are never caught up |
| Manual and webhook routine fires | Refused, 409 `office_off` | Nothing starts silently |
| Step heartbeat | Stopped for Office agents of the workspace | Periodic start |
| Parent wake sweep | Skipped. It repairs the wake after Office is on again | Periodic start |
| Unstarted task recovery | Skipped | Periodic start |
| Deferred assignment and blocker alert replay | Kept pending, not replayed | Periodic start of work that has no run yet |
| Budget check | Unchanged | It resolves no alert task today, so it starts nothing |
| Config sync | Unchanged | It starts no runs. The user's sync may still update saved definitions |
| Runs processor, retries, running work recovery, handoff outbox | Unchanged | They finish work that already exists |
| Event wakes (comment, assignment, child or blocker completion) | Unchanged | They follow a user action or finishing work, not a timer |

The gate reads `app_preferences` on the server. A read failure or unreadable
stored value starts nothing and leaves due slots in place. Switching on records
`office_resumed_at`, so a slot that came due while off is skipped even when the
backend was down. A tick reads each workspace with due routines once.

## Out of scope

Office service lifecycle beyond the gate above, workflow conversion and chat layout.

## Acceptance

- Preserve eligible Office setup and navigation. When switched off, prevent automatic Office reads and route authorized task identifiers to core detail.
- Preserve the recovery path and confirm it after reload on both form factors.

## ASCII UI preview

[Combined views](plan.md#ascii-ui-preview)

### UI-03 · Office registration

AC-UI-WORKSPACE-APPS-003.1

```text
Desktop sidebar | Phone menu -> Office [enabled] -> dashboard or setup
Off -> core Home | Task identifier -> core detail
```

Required layout states for desktop and phone include dashboard, setup, nested page, Off, runtime unavailable, stale task link and workspace switch.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/boot_state_office.go",
    "apps/backend/internal/backendapp/office_apps_test.go",
    "apps/web/src/office-routes.tsx",
    "apps/web/src/kanban-route.tsx",
    "apps/web/src/spa-routes.tsx",
    "apps/web/hooks/use-in-office.ts",
    "apps/web/hooks/use-office-workspace-data.ts",
    "apps/web/app/tasks/[id]/kanban-task-shell.tsx",
    "apps/web/app/office/tasks/[id]/task-identifier-redirect.tsx",
    "apps/web/components/app-sidebar/app-sidebar.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx",
    "apps/web/components/settings/app-settings.tsx",
    "apps/web/lib/navigation/workspace-home.ts",
    "apps/web/lib/navigation/workspace-apps.ts",
    "apps/web/lib/navigation/workspace-apps.test.ts",
    "apps/web/e2e/tests/settings/workspace-apps-office.spec.ts",
    "apps/web/e2e/tests/settings/mobile-workspace-apps-office.spec.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json"
  ],
  "scenarios": [
    {
      "id": "office",
      "ac": [
        "AC-UI-WORKSPACE-APPS-003.1"
      ],
      "owner": "05-office",
      "setup": "bound and ordinary workspaces with conflicting cookies",
      "action": "open setup and nested links, disable Office, follow UUID and identifier, enable again, repeat with runtime absent",
      "expected": "eligible dashboard and setup only, no off fetch or cross-link, core task survives, runtime wins and binding persists",
      "check": "Run office in both Playwright files below and review rendered states, focus and keyboard access. Compare with lib/navigation/workspace-apps.test.ts case office. TestOfficeApps verifies cold boot with a conflicting cookie.",
      "surfaces": [
        "desktop/setup",
        "desktop/nested",
        "desktop/off",
        "desktop/unavailable",
        "desktop/detail",
        "phone/setup",
        "phone/nested",
        "phone/off",
        "phone/unavailable",
        "phone/detail"
      ]
    }
  ]
}
```

## Verification

An Office cookie can silently select a different workspace. Compare explicit target, rendered ID and cookie after reload. TestOfficeApps must compare feature off, bound off and enabled boot including setup and explicit workspace precedence. Inspect network traffic for forbidden Office reads.
Run the scenario cases above on both projects. Record independent readback,
screens and keyboard review per state. Install dependencies once per fresh
worktree. Apply the package checks in [the plan](plan.md#tests).

```bash
set -e
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run TestOfficeApps)
pnpm --dir apps/web exec vitest run lib/navigation/workspace-apps.test.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/workspace-apps-office.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-workspace-apps-office.spec.ts
git diff --check
```

## Files likely touched

- `apps/backend/internal/backendapp/boot_state_office.go`
- `apps/backend/internal/backendapp/office_apps_test.go`
- `apps/web/src/office-routes.tsx`
- `apps/web/src/kanban-route.tsx`
- `apps/web/src/spa-routes.tsx`
- `apps/web/hooks/use-in-office.ts`
- `apps/web/hooks/use-office-workspace-data.ts`
- `apps/web/app/tasks/[id]/kanban-task-shell.tsx`
- `apps/web/app/office/tasks/[id]/task-identifier-redirect.tsx`
- `apps/web/components/app-sidebar/app-sidebar.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx`
- `apps/web/components/settings/app-settings.tsx`
- `apps/web/lib/navigation/workspace-home.ts`
- `apps/web/lib/navigation/workspace-apps.ts`
- `apps/web/lib/navigation/workspace-apps.test.ts`
- `apps/web/e2e/tests/settings/workspace-apps-office.spec.ts`
- `apps/web/e2e/tests/settings/mobile-workspace-apps-office.spec.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- All supported settings locale files listed in Scenarios.

## Dependencies

04-settings.

## Risks

An Office cookie can silently select a different workspace. Compare explicit target, rendered ID and cookie after reload.

## Parallelism

sequential

## Inputs

[Design](../../specs/ui/system-design/workspace-apps.md), REQ-UI-WORKSPACE-APPS-003, the source inventory above and the existing startup-page Playwright patterns.

## Results

Office registers as a workspace app with a per-workspace switch. When off, the
workspace uses core Home, Office routes redirect before mount (UUID and
identifier task links reach core detail through the authorized lookup), and
cold boot skips Office reads. Workspace Overview shows the Office switch with a
confirmation notice counting active routines; Settings > Apps > Office links to
existing workspace pages. Unit, Go, typecheck, i18n and focused Playwright
checks passed on desktop and phone; captures are in the workbench `office`
folder. The backend gate from Task 05's earlier commit remains unchanged.
