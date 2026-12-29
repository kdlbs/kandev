---
id: "01-slim-notice-bar"
specification_version: 1
title: "Show application problems in one slim bar"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-APPLICATION-RECOVERY-NOTICES-001
  - REQ-UI-WS-CONNECTIVITY-WARNING-001
  - REQ-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001
acceptance_criteria:
  - AC-UI-APPLICATION-RECOVERY-NOTICES-001.1
  - AC-UI-APPLICATION-RECOVERY-NOTICES-001.2
  - AC-UI-APPLICATION-RECOVERY-NOTICES-001.3
  - AC-UI-APPLICATION-RECOVERY-NOTICES-001.4
  - AC-UI-APPLICATION-RECOVERY-NOTICES-001.5
  - AC-UI-APPLICATION-RECOVERY-NOTICES-001.6
  - AC-UI-WS-CONNECTIVITY-WARNING-001.9
  - AC-UI-WS-CONNECTIVITY-WARNING-001.10
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.5
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.6
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.12
system_design:
  - ../../specs/ui/system-design/application-recovery-notices.md
  - ../../specs/platform/system-design/backend-restart-page-recovery.md
---

# Task 01: Show application problems in one slim bar

## Summary

Replace the stacked alert boxes with one prioritized 40px bar. Restart, agent runtime, and lost connection problems share it.

## In scope

- Add `AppNoticeBar` and `AppNoticeRegion`, mounted in `AppStatusSurfaceProvider`.
- Convert the restart and agent runtime alerts to notice sources. Keep their hooks, permissions, and restart dialog.
- Add the lost-connection source. Keep the existing connection indicators.
- Localize the new copy, remove unused keys, and update the connectivity paragraph in `docs/public/operations.md`.

## Out of scope

- Automatic reload and full-page failures.
- Changes to the shared `Alert` component.

## Acceptance

- Every state in UI-01 renders with the stated tone, copy, and actions.
- Only one notice shows until the user expands the others.
- An active Kandev restart dialog survives a change of visible notice.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview). UI-01 covers AC-UI-APPLICATION-RECOVERY-NOTICES-001.1, .2, .4 and AC-UI-WS-CONNECTIVITY-WARNING-001.9. UI-02 covers .3. UI-03 covers .5.

```text
UI-01: One notice, desktop task route
+--------------------------------------------------------------------+
| (i) Kandev restarted  Reload to get live data. Unsaved...  [Reload] |
+--------------------------------------------------------------------+
| repo > Task title                                        2 PRs  ... |

UI-01: Other states, same bar
| (!) Agents are stopped  Your work is saved. [Restart Kandev][Retry] |
| (!) Agents are stopped  Restart Kandev from your terminal...        |
| (!) Agents are stopped  Ask a workspace admin to restart them...    |
| (!) Agents did not restart  Try again...    [Restart Kandev][Retry] |
| (o) Restarting agents...  Your work is saved.                       |
| (~) Connection lost  What you see may be out of date. Reconnecting..|

UI-02: Two notices, collapsed then expanded
| (!) Agents are stopped ...      [+1 more] [Restart Kandev] [Retry]  |
| (i) Kandev restarted ...                                  [Reload]  |

UI-03: Phone, 44px action beside the text
+--------------------------------------+
| (i) Kandev restarted       [ Reload ]|
|     Unsaved edits will be lost.      |
+--------------------------------------+
| = Task title                         |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/app-status-bar/app-notice-bar.tsx",
    "apps/web/components/app-status-bar/app-notice-region.tsx",
    "apps/web/components/app-status-bar/app-notice-region.test.tsx",
    "apps/web/components/app-status-bar/backend-reload-required-alert.tsx",
    "apps/web/components/app-status-bar/backend-reload-required-alert.test.tsx",
    "apps/web/components/app-status-bar/agent-runtime-unavailable-alert.tsx",
    "apps/web/components/app-status-bar/agent-runtime-unavailable-alert.test.tsx",
    "apps/web/components/app-status-bar/app-status-surface-provider.tsx",
    "apps/web/components/app-status-bar/app-status-surface-provider.test.tsx",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/e2e/tests/layout/backend-restart-page-recovery.spec.ts",
    "apps/web/e2e/tests/layout/mobile-backend-restart-page-recovery.spec.ts",
    "apps/web/e2e/tests/layout/agent-runtime-unavailable.spec.ts",
    "apps/web/e2e/tests/layout/mobile-agent-runtime-unavailable.spec.ts",
    "apps/web/e2e/tests/layout/ws-connectivity-warning.spec.ts",
    "apps/web/e2e/tests/layout/mobile-ws-connectivity-warning.spec.ts",
    "docs/public/operations.md"
  ],
  "scenarios": [
    {
      "id": "notice-states",
      "ac": [
        "AC-UI-APPLICATION-RECOVERY-NOTICES-001.1",
        "AC-UI-APPLICATION-RECOVERY-NOTICES-001.2",
        "AC-UI-APPLICATION-RECOVERY-NOTICES-001.4",
        "AC-UI-APPLICATION-RECOVERY-NOTICES-001.6",
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.5",
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.6"
      ],
      "setup": "Seed each runtime state for administrators and members. Restart a real backend under a touched page.",
      "action": "Open a task route and inspect each state. Activate Retry and Reload.",
      "expected": "One bar with the matching tone, copy, role, and actions. It is at most 40px tall when its text fits one line. Reload clears it.",
      "check": "Component tests, then the desktop backend-restart and agent-runtime Playwright specs with a bounding-box assertion.",
      "surfaces": [
        "desktop/restarted",
        "desktop/runtime-stopped",
        "desktop/runtime-recovering"
      ],
      "owner": "01-slim-notice-bar"
    },
    {
      "id": "notice-priority",
      "ac": [
        "AC-UI-APPLICATION-RECOVERY-NOTICES-001.3"
      ],
      "setup": "Combine a stopped runtime, a restarted backend, and a lost connection.",
      "action": "Expand the other notices by keyboard, start a restart, then clear each condition.",
      "expected": "Runtime shows first, then restart, then connection. The count is correct and the restart dialog stays open.",
      "check": "app-notice-region.test.tsx and the desktop agent-runtime Playwright spec.",
      "surfaces": [
        "desktop/collapsed",
        "desktop/expanded"
      ],
      "owner": "01-slim-notice-bar"
    },
    {
      "id": "connection-lost",
      "ac": [
        "AC-UI-WS-CONNECTIVITY-WARNING-001.9",
        "AC-UI-WS-CONNECTIVITY-WARNING-001.10"
      ],
      "setup": "Set severity to unstable, then lost, with reconnecting and exhausted statuses.",
      "action": "Observe the route, then reconnect.",
      "expected": "No bar while unstable. One warning bar while lost, with reconnecting text only while attempts continue. The indicator remains. Reconnect removes the bar.",
      "check": "Component tests and both connectivity Playwright specs.",
      "surfaces": [
        "desktop/lost",
        "phone/lost"
      ],
      "owner": "01-slim-notice-bar"
    },
    {
      "id": "phone-notices",
      "ac": [
        "AC-UI-APPLICATION-RECOVERY-NOTICES-001.5",
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.12"
      ],
      "setup": "Use the phone project and a 320px viewport with one-action and two-action notices.",
      "action": "Inspect the bar and tap its action.",
      "expected": "A 44px target, no horizontal overflow, and usable navigation. A single action sits beside the text.",
      "check": "The three mobile Playwright specs with bounding-box assertions.",
      "surfaces": [
        "phone/restarted",
        "phone/runtime-stopped",
        "phone/expanded"
      ],
      "owner": "01-slim-notice-bar"
    }
  ]
}
```

## Verification

The likely failure is a restart dialog that unmounts when another notice takes priority. `notice-priority` starts a restart before it changes the sources.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/app-status-bar/)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/layout/backend-restart-page-recovery.spec.ts tests/layout/agent-runtime-unavailable.spec.ts tests/layout/ws-connectivity-warning.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/layout/mobile-backend-restart-page-recovery.spec.ts tests/layout/mobile-agent-runtime-unavailable.spec.ts tests/layout/mobile-ws-connectivity-warning.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/components/app-status-bar/app-notice-bar.tsx`
- `apps/web/components/app-status-bar/app-notice-region.tsx`
- `apps/web/components/app-status-bar/app-notice-region.test.tsx`
- `apps/web/components/app-status-bar/backend-reload-required-alert.tsx`
- `apps/web/components/app-status-bar/backend-reload-required-alert.test.tsx`
- `apps/web/components/app-status-bar/agent-runtime-unavailable-alert.tsx`
- `apps/web/components/app-status-bar/agent-runtime-unavailable-alert.test.tsx`
- `apps/web/components/app-status-bar/app-status-surface-provider.tsx`
- `apps/web/components/app-status-bar/app-status-surface-provider.test.tsx`
- `apps/web/src/locales/en/system.json`
- `apps/web/src/locales/fr/system.json`
- `apps/web/src/locales/ja/system.json`
- `apps/web/src/locales/ko/system.json`
- `apps/web/src/locales/pseudo/system.json`
- `apps/web/src/locales/pt-pt/system.json`
- `apps/web/src/locales/zh-cn/system.json`
- `apps/web/src/locales/zh-hk/system.json`
- `apps/web/src/locales/zh-tw/system.json`
- `apps/web/e2e/tests/layout/backend-restart-page-recovery.spec.ts`
- `apps/web/e2e/tests/layout/mobile-backend-restart-page-recovery.spec.ts`
- `apps/web/e2e/tests/layout/agent-runtime-unavailable.spec.ts`
- `apps/web/e2e/tests/layout/mobile-agent-runtime-unavailable.spec.ts`
- `apps/web/e2e/tests/layout/ws-connectivity-warning.spec.ts`
- `apps/web/e2e/tests/layout/mobile-ws-connectivity-warning.spec.ts`
- `docs/public/operations.md`

## Dependencies

None.

## Risks

- Other browser tests match the old copy or test IDs. Keep the existing test IDs and search for the removed text.

## Parallelism

`sequential`

## Inputs

- The linked requirements and system designs.
- Existing tests beside each file listed above.

## Results

Pending.
