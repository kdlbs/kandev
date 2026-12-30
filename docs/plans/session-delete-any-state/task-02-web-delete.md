---
id: "02-web-delete"
specification_version: 1
title: "Offer delete everywhere and track the resumed agent"
status: done
wave: 2
depends_on: ["01-backend-delete"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
acceptance_criteria:
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.8
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.9
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
---

# Task 02: Offer delete everywhere and track the resumed agent

## Summary

Show Delete in every state, explain that a working agent will be stopped and keep the session row on the resumed execution.

## In scope

Execution identity in the store, delete and retry eligibility, confirmation copy in all locales and the integrated journeys.

## Out of scope

Hide-panel tabs, Quick Chat deletion and new layouts.

## Acceptance

- Delete and Stop work immediately after a resume without a reload.
- Every desktop and phone delete control is available in every state, with the stop sentence only for working or starting agents. The tab close button opens an anchored popover.
- A late event from an older execution does not replace the current identity.

## ASCII UI preview

UI-01: Desktop session tabs

```text
Before  [1 Sol  (running)  ] [2 Sonnet x]
After   [1 Sol  (running) x] [2 Sonnet x]
Pending [1 Sol  (running) o] [2 Sonnet x]
Done                         [1 Sonnet  ]
```

UI-02: Desktop confirmation under the close button, agent working or starting

```text
[1 Sonnet x] [2 Sol  (running) x]
   +------------------------------+
   | Delete session?              |
   | This will permanently delete |
   | the conversation.            |
   | The agent is still working.  |
   | It will be stopped first.    |
   |          [Cancel]  [Delete]  |
   +------------------------------+
```

UI-03: Phone session menu and confirmation

```text
| Sol  running      [:] |     | Delete session?         |
|   Stop                |     | Sol                     |
|   Restart session     | --> | The agent is still      |
|   Delete              |     | working. It will be     |
|                       |     | stopped first.          |
|                       |     | [ Delete ]  [ Cancel ]  |
```

[Full preview and structural requirements](plan.md#ascii-ui-preview), for AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/session_shutdown.go",
    "apps/backend/internal/orchestrator/session_shutdown_delete.go",
    "apps/backend/internal/orchestrator/handlers/session_cleanup_failure_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_session_removed_stop_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/handlers/session_shutdown.go",
    "apps/backend/internal/orchestrator/session_delete_any_state_test.go",
    "apps/backend/internal/orchestrator/session_shutdown_delete_test.go",
    "apps/backend/internal/orchestrator/session_shutdown_recovery_test.go",
    "apps/web/lib/ws/handlers/agent-session.ts",
    "apps/web/lib/ws/handlers/agent-session.test.ts",
    "apps/web/hooks/domains/session/use-session-resumption-operations.ts",
    "apps/web/hooks/domains/session/use-session-resumption.test.ts",
    "apps/web/hooks/domains/session/session-action-state.ts",
    "apps/web/hooks/domains/session/use-session-actions.ts",
    "apps/web/hooks/domains/session/session-shutdown-effects.ts",
    "apps/web/hooks/domains/session/session-shutdown-controller.ts",
    "apps/web/hooks/domains/session/use-session-actions.test.ts",
    "apps/web/components/task/session-tab.tsx",
    "apps/web/components/task/session-tab-menu.tsx",
    "apps/web/components/task/session-tab-menu.test.tsx",
    "apps/web/components/task/session-tab-close-action.tsx",
    "apps/web/components/task/use-session-tab-delete.ts",
    "apps/web/components/task/use-session-tab-delete.test.ts",
    "apps/web/components/task/session-tab-visibility.ts",
    "apps/web/components/task/session-tab-visibility.test.ts",
    "apps/web/components/task/session-delete-description.tsx",
    "apps/web/components/task/preview-session-tab-menu.tsx",
    "apps/web/components/task/sessions-dropdown.tsx",
    "apps/web/components/task/mobile/session-actions-menu.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.tsx",
    "apps/web/components/task/mobile/mobile-session-delete-confirmation.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/components/task/session-tab-close-action.test.tsx",
    "apps/web/components/task/session-delete-description.test.tsx",
    "apps/web/components/task/sessions-dropdown-delete-confirmation.tsx",
    "apps/web/components/task/sessions-dropdown-delete-confirmation.test.tsx",
    "apps/web/components/task/preview-session-tabs.tsx",
    "apps/web/components/task/preview-session-tabs.test.tsx",
    "apps/web/e2e/helpers/session-delete-any-state.ts",
    "apps/web/e2e/tests/task/session-delete-any-state.spec.ts",
    "apps/web/e2e/tests/task/mobile-session-delete-any-state.spec.ts",
    "apps/web/e2e/tests/session/session-tab-management.spec.ts",
    "apps/web/e2e/tests/task/session-shutdown.spec.ts",
    "apps/web/e2e/tests/task/mobile-session-shutdown.spec.ts",
    "apps/web/components/task/mobile/mobile-sessions-picker-activity.test.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section-shutdown.test.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.test.tsx"
  ],
  "scenarios": [
    {
      "id": "resumed-identity",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.8"],
      "owner": "02-web-delete",
      "setup": "Store row holding an old execution ID",
      "action": "Apply a resume response, current agentctl events and a late older event, then Stop and Delete",
      "expected": "Stop sends the resumed execution. Delete does not depend on it. The late event is ignored.",
      "check": "Vitest",
      "surfaces": []
    },
    {
      "id": "delete-any-state",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7", "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.8"],
      "owner": "02-web-delete",
      "cadence": "integrated",
      "setup": "Task with a sibling and a target that is running, or stopped then resumed by focusing it",
      "action": "Confirm Delete once without reloading, then reload",
      "expected": "Stop sentence shown only for a working agent. Progress appears, no changed error, only the target is gone after reload.",
      "check": "Playwright chromium and mobile-chrome",
      "surfaces": ["desktop/confirm", "desktop/pending", "phone/menu", "phone/confirm"]
    },
    {
      "id": "anchored-confirmation",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.9"],
      "owner": "02-web-delete",
      "setup": "Desktop tabs, including one near the viewport edge",
      "action": "Click the close button, dismiss with Escape and an outside click, then reopen",
      "expected": "Popover opens beside the button inside the viewport with Cancel focused and no overlay. Dismissal deletes nothing.",
      "check": "Playwright chromium bounding boxes",
      "surfaces": ["desktop/anchored"]
    }
  ]
}
```

## Verification

The highest-risk journey is focus, automatic resume, then delete without a reload. It reproduces the reported failure and must fail before the change.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/agent-session.test.ts hooks/domains/session/use-session-resumption.test.ts hooks/domains/session/use-session-actions.test.ts components/task/session-tab-visibility.test.ts components/task/session-tab-menu.test.tsx components/task/use-session-tab-delete.test.ts components/task/session-delete-description.test.tsx components/task/sessions-dropdown-delete-confirmation.test.tsx)
(cd apps/web && pnpm run typecheck)
(unset ${!KANDEV_FEATURES_@}; cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/session-delete-any-state.spec.ts tests/task/session-shutdown.spec.ts tests/session/session-tab-management.spec.ts)
(unset ${!KANDEV_FEATURES_@}; cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-session-delete-any-state.spec.ts tests/task/mobile-session-shutdown.spec.ts)
```

## Files likely touched

- `apps/web/lib/ws/handlers/agent-session.ts`
- `apps/web/hooks/domains/session/use-session-resumption-operations.ts`
- `apps/web/hooks/domains/session/session-shutdown-effects.ts`
- `apps/web/hooks/domains/session/session-shutdown-controller.ts`
- `apps/web/components/task/session-delete-description.tsx`
- `apps/web/components/task/session-tab-visibility.ts`
- `apps/web/components/task/mobile/session-actions-menu.tsx`
- `apps/web/src/locales/*/task.json`

## Dependencies

[Task 01](task-01-backend-delete.md)

## Risks

The close button now appears on working tabs. The confirmation is the protection against an accidental click, so no path may bypass it.

## Parallelism

sequential

## Inputs

[Deletion in any state](../../specs/tasks/system-design/session-shutdown-recovery.md#deletion-in-any-state-7-8) and the existing shutdown fixtures.

## Results

```json
[
  {
    "id": "resumed-identity",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "3b52fc1590caee0bf3c02a5ec880e7c6f29d9867139d17e2b09c5b66e5ca0c34",
    "observed": "The session row adopts the execution from the resume response and from starting and ready events. An older event is ignored. Delete ignores a changed execution and Stop still checks it.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/vitest.log": "3b77df6ffa193923018759013366d2464b15b4154a08acdb4a11e57fa1126c05"
    },
    "verdict": "pass"
  },
  {
    "id": "delete-any-state",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "3b52fc1590caee0bf3c02a5ec880e7c6f29d9867139d17e2b09c5b66e5ca0c34",
    "observed": "Desktop and phone deleted a session right after focus resumed it, and deleted a working session with one request and no Stop request. No error appeared and only the target was removed. The resumed journey failed on the previous code with a CONFLICT response.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d1.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-m1.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d2.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-m2.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d3.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d4.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d1.log": "eabd2a5ac5ce29310fefb4115870454c173af2f38694def7c070e530476670f5",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-m1.log": "d3d30b944f67e450be532db3e07a97ddff93ee05e5f419a9254c6eaad6dc6844",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d2.log": "6a824f2dfe1ea28934fb3cd3c250255dda9fbd4bbd6226ba2c40b4defd3e33d4",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-m2.log": "98d022d3dc2a1aab01e00d07c7765a5e46c06014b5b9efec944159e6b2618db7",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d3.log": "40f1c6a338998ebcf855fa3fa2a7fd582626fcad8514e66bcbf9d60ba001365e",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d4.log": "22d644c81566d0f3a312f02480b7dc144abc4f17a72933f888545b0e4d4fc23a",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-e2e.log": "9b0f73c63a1add2326e4d7da74b28853feb13e122d0d3897859575d8d27ad069",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/desktop-anchored-confirm.png": "6eafed04ee872b001d6f7174e34f843eabf84ceb33f5331f89947b00ae76ff76",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/desktop-running-pending.png": "6edc848940df49d200d693b407f886f8a387a533bc7c8564e207f7f9ae7f0ba7",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/phone-menu.png": "c484266386a9f4f05654cc97aa37707b784cf963d2c261964a8f4f7c8897e760",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/phone-confirm.png": "c39b2408054ee088cd16e91edb08dcbe48e712b67df7c8de68b872de1448b176"
    },
    "verdict": "pass",
    "review": {
      "desktop/confirm": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-20261230/desktop-anchored-confirm.png",
        "simplicity_verdict": "pass",
        "simplicity": "One confirmation explains the stop and the deletion together",
        "visual_verdict": "pass",
        "visual": "The text wraps cleanly and both actions are visible"
      },
      "desktop/pending": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-20261230/desktop-running-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress stays in the control that was pressed",
        "visual_verdict": "pass",
        "visual": "The spinner replaces the X without moving the tab; the popover is still fading out"
      },
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-20261230/phone-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Delete sits in the same menu as Stop",
        "visual_verdict": "pass",
        "visual": "The menu items keep touch size and the destructive color"
      },
      "phone/confirm": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-20261230/phone-confirm.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing sheet gains one sentence",
        "visual_verdict": "pass",
        "visual": "Copy and full-width actions fit without clipping"
      }
    }
  },
  {
    "id": "anchored-confirmation",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "3b52fc1590caee0bf3c02a5ec880e7c6f29d9867139d17e2b09c5b66e5ca0c34",
    "observed": "The popover opened beside the close button inside the viewport at 1280 and 1024 pixels, with Cancel focused and no overlay. Escape and an outside click closed it without a request.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d1.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/e2e-d1.log": "eabd2a5ac5ce29310fefb4115870454c173af2f38694def7c070e530476670f5",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/desktop-anchored-confirm.png": "6eafed04ee872b001d6f7174e34f843eabf84ceb33f5331f89947b00ae76ff76"
    },
    "verdict": "pass",
    "review": {
      "desktop/anchored": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-20261230/desktop-anchored-confirm.png",
        "simplicity_verdict": "pass",
        "simplicity": "The question appears where the click happened",
        "visual_verdict": "pass",
        "visual": "The popover aligns with the close button and leaves the page undimmed"
      }
    }
  },
  {
    "id": "resumed-identity",
    "attempt": 2,
    "revision": "d77a5c5e30",
    "digest": "8af657bdd57d592f626dccf4a1fb6d8eff814826a6bd366ba9026583879fadc2",
    "observed": "After the rebase, the full web unit suite passes (165 files, 1725 tests), including the resumed-execution identity tests in agent-session, use-session-resumption and use-session-actions.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/vitest.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/typecheck.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/vitest.log": "6cc9b00ce61110fafd8401b4c6a4ee145204e98ff332162bf020e9fe83a44d97",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/typecheck.log": "9eb2924465cb6b799b46fcc67997cc24094a61be28af1d0b919029096fd1beb3"
    },
    "verdict": "pass",
    "resolution": "Rechecked on the rebased commit after upstream changes to shared backend inputs changed the digest. Same assertions, fresh run."
  },
  {
    "id": "delete-any-state",
    "attempt": 2,
    "revision": "d77a5c5e30",
    "digest": "8af657bdd57d592f626dccf4a1fb6d8eff814826a6bd366ba9026583879fadc2",
    "observed": "After the rebase, desktop and phone each delete a session right after focus resumed it, and delete a working session with one request and no Stop request. Only the target is removed, with no error.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desk.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/mobile.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desk-captures.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/mobile-captures.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desk.log": "2d84ae246e9a42e42ade27ce81c412189e4556f47db83fdd036deb17f5c8c86e",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/mobile.log": "9e108027716272a478019f3bf05c4e5db28a22109ea5b6afd3b01f605cb53655",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desk-captures.log": "0eaaa663923e35da2b501358a9e0af8fd876bcc5db8b79670279e59ddb6d44fe",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/mobile-captures.log": "5a2dd57148b9ba380a8e287c2d0315c05080a3f108527c89f4ee37d6aae507e5",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desktop-anchored-confirm.png": "8a771161dfa33bb347e6ff79871c374e9f49453869cecb64f21a4e4b21565004",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desktop-running-pending.png": "875e9201ef0f0a1d2b385bb960c73a45f9409983781f5ca5507e814681ceefe3",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/phone-menu.png": "f390853a17e81ef06d13f28f0fc605b08b2c9e818d9b00950e920bb5031d2c45",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/phone-confirm.png": "c39b2408054ee088cd16e91edb08dcbe48e712b67df7c8de68b872de1448b176"
    },
    "verdict": "pass",
    "resolution": "Rechecked on the rebased commit after upstream changes to shared backend inputs changed the digest. Same assertions, fresh run.",
    "review": {
      "desktop/confirm": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desktop-anchored-confirm.png",
        "simplicity_verdict": "pass",
        "simplicity": "One confirmation explains the stop and the deletion together",
        "visual_verdict": "pass",
        "visual": "The text wraps cleanly and both actions are visible"
      },
      "desktop/pending": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desktop-running-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress stays in the control that was pressed",
        "visual_verdict": "pass",
        "visual": "The spinner replaces the X without moving the tab"
      },
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-rebased/phone-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Delete sits in the same menu as Stop",
        "visual_verdict": "pass",
        "visual": "The menu items keep touch size and the destructive color"
      },
      "phone/confirm": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-rebased/phone-confirm.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing sheet gains one sentence",
        "visual_verdict": "pass",
        "visual": "Copy and full-width actions fit without clipping"
      }
    }
  },
  {
    "id": "anchored-confirmation",
    "attempt": 2,
    "revision": "d77a5c5e30",
    "digest": "8af657bdd57d592f626dccf4a1fb6d8eff814826a6bd366ba9026583879fadc2",
    "observed": "After the rebase, the popover opens beside the close button inside the viewport at 1280 and 1024 pixels, with Cancel focused and no overlay. Escape and an outside click close it without a request.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desk-captures.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desk-captures.log": "0eaaa663923e35da2b501358a9e0af8fd876bcc5db8b79670279e59ddb6d44fe",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desktop-anchored-confirm.png": "8a771161dfa33bb347e6ff79871c374e9f49453869cecb64f21a4e4b21565004"
    },
    "verdict": "pass",
    "resolution": "Rechecked on the rebased commit after upstream changes to shared backend inputs changed the digest. Same assertions, fresh run.",
    "review": {
      "desktop/anchored": {
        "capture": "~/.cache/kdev-control/runs/session-delete-any-state-rebased/desktop-anchored-confirm.png",
        "simplicity_verdict": "pass",
        "simplicity": "The question appears where the click happened",
        "visual_verdict": "pass",
        "visual": "The popover aligns with the close button and leaves the page undimmed"
      }
    }
  }
]
```
