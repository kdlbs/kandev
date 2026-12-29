---
id: "01-slim-notice-bar"
specification_version: 1
title: "Show application problems in one slim bar"
status: done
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
    "docs/public/operations.md",
    "apps/web/components/app-status-bar/connection-lost-notice.tsx",
    "apps/web/app/globals.css",
    "apps/web/components/right-side-panel.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/e2e/helpers/connection-issue.ts",
    "apps/web/e2e/helpers/agent-runtime-availability.ts",
    "apps/web/e2e/tests/task/mobile-confirmation-text-hierarchy.spec.ts",
    "apps/web/e2e/tests/terminal/quick-terminal-recovery.spec.ts",
    "apps/web/e2e/tests/search/plan-search.spec.ts",
    "apps/web/e2e/tests/chat/mobile-copilot-interrupted-tool-notice.spec.ts"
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
- `apps/web/components/app-status-bar/connection-lost-notice.tsx`
- `apps/web/app/globals.css`
- `apps/web/components/right-side-panel.tsx`
- `apps/web/components/task/mobile/session-mobile-layout.tsx`
- `apps/web/e2e/helpers/connection-issue.ts`
- `apps/web/e2e/helpers/agent-runtime-availability.ts`
- `apps/web/e2e/tests/task/mobile-confirmation-text-hierarchy.spec.ts`
- `apps/web/e2e/tests/terminal/quick-terminal-recovery.spec.ts`
- `apps/web/e2e/tests/search/plan-search.spec.ts`
- `apps/web/e2e/tests/chat/mobile-copilot-interrupted-tool-notice.spec.ts`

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

```json
[
  {
    "review": {
      "desktop/restarted": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/backend-restart-page-recovery--backend-restart-page-recovery-desktop.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/runtime-stopped": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--agent-runtime-unavailable-desktop.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/runtime-recovering": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/zz-capture-temp--runtime-recovering.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host e2e",
    "id": "notice-states",
    "attempt": 1,
    "revision": "2bf76c4d58 plus uncommitted plan and spec status records",
    "digest": "11052d4fcae755d40095dfeb67f1dc7901a53fb7e8bf1538549f038ffc486162",
    "observed": "Component tests cover each runtime, restart and connection state with tone, copy, role and actions. Desktop specs showed the stopped-runtime and restarted bars at no more than 40px, and captures were inspected. Not every runtime state was rendered in a browser.",
    "evidence": [
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--agent-runtime-unavailable-desktop.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/backend-restart-page-recovery--backend-restart-page-recovery-desktop.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/i18n.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/zz-capture-temp--runtime-recovering.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log": "be4bef9432f6bfb6671d9c63f18e5c939786882d6cf3d047b3dd704ec01a613f",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log": "0572f13651e89c002bbd6f97810ea42f96f3f0e8d9090d040b69d61ab589ab4d",
      "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--agent-runtime-unavailable-desktop.png": "68cb1a19888805bba9ad566c73d20cd95d9ce5f563c027f6e3bcd87e90b8663b",
      "~/.cache/kdev-control/runs/app-recovery-notices/backend-restart-page-recovery--backend-restart-page-recovery-desktop.png": "3349e87b082a6d268d4f83f830beb86a3a58c0041b6c60c43abac4fac955a3da",
      "~/.cache/kdev-control/runs/app-recovery-notices/i18n.log": "2b0a3250979cb9301af3ec737048c13ee70226cdd819a75d74129672d04f9a97",
      "~/.cache/kdev-control/runs/app-recovery-notices/zz-capture-temp--runtime-recovering.png": "3e128bcd607f976ef1fc80df048e325013bc8de50b3b0e29b9cb6249adb6b18e"
    },
    "verdict": "pass"
  },
  {
    "review": {
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--agent-runtime-unavailable-desktop.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--app-notices-expanded-desktop.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host e2e",
    "id": "notice-priority",
    "attempt": 1,
    "revision": "2bf76c4d58 plus uncommitted plan and spec status records",
    "digest": "11052d4fcae755d40095dfeb67f1dc7901a53fb7e8bf1538549f038ffc486162",
    "observed": "Component test and desktop runtime spec showed runtime first, the hidden count, keyboard expansion, and an open restart dialog.",
    "evidence": [
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--app-notices-expanded-desktop.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--agent-runtime-unavailable-desktop.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log": "be4bef9432f6bfb6671d9c63f18e5c939786882d6cf3d047b3dd704ec01a613f",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log": "0572f13651e89c002bbd6f97810ea42f96f3f0e8d9090d040b69d61ab589ab4d",
      "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--app-notices-expanded-desktop.png": "6645357015384f710be17933c12dd9ef00fa71ea0849b1d99b38fe099f523f76",
      "~/.cache/kdev-control/runs/app-recovery-notices/agent-runtime-unavailable--agent-runtime-unavailable-desktop.png": "68cb1a19888805bba9ad566c73d20cd95d9ce5f563c027f6e3bcd87e90b8663b"
    },
    "verdict": "pass"
  },
  {
    "review": {
      "desktop/lost": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/ws-connectivity-warning--connection-lost-desktop.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/lost": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/mobile-ws-connectivity-warning--connection-lost-mobile.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host e2e",
    "id": "connection-lost",
    "attempt": 1,
    "revision": "2bf76c4d58 plus uncommitted plan and spec status records",
    "digest": "11052d4fcae755d40095dfeb67f1dc7901a53fb7e8bf1538549f038ffc486162",
    "observed": "No bar while unstable, one warning bar while lost, reconnecting text only while retrying, and removal on recovery.",
    "evidence": [
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-phone.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/ws-connectivity-warning--connection-lost-desktop.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-ws-connectivity-warning--connection-lost-mobile.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log": "be4bef9432f6bfb6671d9c63f18e5c939786882d6cf3d047b3dd704ec01a613f",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log": "0572f13651e89c002bbd6f97810ea42f96f3f0e8d9090d040b69d61ab589ab4d",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-phone.log": "a4ccdf816cf2522c0b05e351fff01e2732a7923cb27f9cde8e80b0a6c1e73e14",
      "~/.cache/kdev-control/runs/app-recovery-notices/ws-connectivity-warning--connection-lost-desktop.png": "b079371bc1ce765aa2a76d81903985162ea887458dc8b40bb5a8adc0ccec0660",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-ws-connectivity-warning--connection-lost-mobile.png": "811c0170447a41c36237d30a4a288c051febd6c13f931eff79bcc42c529d8e4a"
    },
    "verdict": "pass"
  },
  {
    "review": {
      "phone/restarted": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/mobile-backend-restart-page-recovery--mobile-backend-restart-page-recovery.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/runtime-stopped": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/mobile-zz-capture-temp--mobile-runtime-unavailable.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/mobile-agent-runtime-unavailable--app-notices-expanded-mobile.png",
        "simplicity": "One row, one tone and at most one primary action; the next step is clear.",
        "visual": "Aligned with the page chrome, readable tone, no clipping or obstruction.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host e2e",
    "id": "phone-notices",
    "attempt": 1,
    "revision": "2bf76c4d58 plus uncommitted plan and spec status records",
    "digest": "11052d4fcae755d40095dfeb67f1dc7901a53fb7e8bf1538549f038ffc486162",
    "observed": "44px actions, no overflow at 320px, navigation starts below the notice. An earlier run found the fixed phone task header covering the notice; the region height offset fixed it and these runs include the fix.",
    "evidence": [
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-phone.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-agent-runtime-unavailable--app-notices-expanded-mobile.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-backend-restart-page-recovery--mobile-backend-restart-page-recovery.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-zz-capture-temp--mobile-runtime-unavailable.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-phone.log": "a4ccdf816cf2522c0b05e351fff01e2732a7923cb27f9cde8e80b0a6c1e73e14",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-agent-runtime-unavailable--app-notices-expanded-mobile.png": "cbf7eba17742ce236c2a967665042e04619bc67eba381e7f9beeef7686c74873",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-backend-restart-page-recovery--mobile-backend-restart-page-recovery.png": "940eb954a86a4542746a29bff8f14d399c2b0c288beffcf9123a5a49b99fa976",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-zz-capture-temp--mobile-runtime-unavailable.png": "5b88eab4788a63b70cee82b07d88205061862670a32625197cc0ab075b18ca04"
    },
    "verdict": "pass"
  }
]
```
