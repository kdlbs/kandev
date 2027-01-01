---
id: "02-align-todo-chip"
specification_version: 1
title: "Align the todo chip"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-AGENT-TODO-LIST-PANEL-002
acceptance_criteria:
  - AC-UI-AGENT-TODO-LIST-PANEL-002.1
  - AC-UI-AGENT-TODO-LIST-PANEL-002.2
  - AC-UI-AGENT-TODO-LIST-PANEL-002.3
  - AC-UI-AGENT-TODO-LIST-PANEL-002.4
  - AC-UI-AGENT-TODO-LIST-PANEL-002.5
  - AC-UI-AGENT-TODO-LIST-PANEL-002.6
  - AC-UI-AGENT-TODO-LIST-PANEL-002.7
  - AC-UI-AGENT-TODO-LIST-PANEL-002.8
system_design:
  - ../../specs/ui/system-design/agent-todo-list-panel.md
---

# Task 02: Align the todo chip

## Summary

Give the todo chip the same click, drawer, label and active-state behavior as the
background jobs chip, and make the checklist open at the current item.

## In scope

- Popover, drawer, current-item preview, header, open-panel action and focus return.
- `cancelled` display and shared count calculation on every todo surface.
- Localized copy and updates to tests that relied on hover.

## Out of scope

- Todo data transport, panel preference, and the queue and background jobs chips.

## Acceptance

- One click or tap opens the checklist on every device, and it stays open until dismissed.
- The chip, checklist, transcript card and Todos panel agree on counts and statuses.
- Rendered desktop and phone views match UI-01 and UI-02.

## ASCII UI preview

Full context: [plan preview](plan.md#ascii-ui-preview). UI-01 covers AC-002.3 and
.5 to .8. UI-02 covers AC-002.1, .2, .6 and .7.

### UI-01: Desktop, checklist open

```text
+----------------------------------------------+
| Todos              2/4 completed    Open [^] |  fixed header
| [==========----------]                       |
|----------------------------------------------|
| [x] Verify PR and CI state        (struck)   |  scrolls
| [x] Refresh evidence              (struck)   |
| [>] Commit and push corrections              |  scrolled into view
| [ ] Check current-head CI                    |
| [-] Update screenshots  (muted, cancelled)   |
+----------------------------------------------+
  [v 2/4 todos]*  [~ 1 background]  [= 1 queued]
  * active fill while open
```

### UI-02: Phone or coarse pointer, checklist open

```text
+--------------------------------+
|             ----               |
| Todos      2/4 completed   [X] |  fixed, 44px close
| [==========----------]         |
|--------------------------------|
| [x] Verify PR and CI state     |  scrolls
| [>] Commit and push correct... |
| [ ] Check current-head CI      |
|         (safe area)            |
+--------------------------------+
```

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/components/task/chat/todo-indicator.tsx", "apps/web/components/task/chat/todo-indicator.test.tsx", "apps/web/components/task/chat/todo-indicator-touch.test.tsx", "apps/web/components/task/chat/use-chat-panel-state.ts", "apps/web/components/task/chat/messages/todo-message.tsx", "apps/web/components/task/chat/messages/todo-message.test.tsx", "apps/web/components/task/todos-panel-content.tsx", "apps/web/src/locales/en/task.json", "apps/web/e2e/helpers/todo-disclosure.ts", "apps/web/e2e/tests/task/todo-indicator-touch.spec.ts", "apps/web/e2e/tests/task/mobile-todo-indicator-touch.spec.ts", "apps/web/e2e/tests/chat/conversation-first-journeys.ts", "apps/web/components/task/chat/todo-progress.ts", "apps/web/components/task/chat/chat-status-bar.tsx", "apps/web/src/locales/fr/task.json", "apps/web/src/locales/ja/task.json", "apps/web/src/locales/ko/task.json", "apps/web/src/locales/pseudo/task.json", "apps/web/src/locales/pt-pt/task.json", "apps/web/src/locales/zh-cn/task.json", "apps/web/src/locales/zh-hk/task.json", "apps/web/src/locales/zh-tw/task.json", "apps/web/components/task/dockview-todo-panel-sync.ts", "apps/web/components/task/dockview-todo-panel-sync.test.ts", "apps/web/components/task/dockview-panel-content.todos.test.tsx", ".changelog/pr-6329.json"], "scenarios": [{"id": "toggle", "ac": ["AC-UI-AGENT-TODO-LIST-PANEL-002.3", "AC-UI-AGENT-TODO-LIST-PANEL-002.5", "AC-UI-AGENT-TODO-LIST-PANEL-002.8"], "owner": "02-align-todo-chip", "setup": "mock-agent task with ten todos on a fine pointer", "action": "click the chip, move the pointer away, press Escape, reopen, choose open panel", "expected": "checklist stays open until dismissed; focus returns; Todos panel opens", "check": "managed Playwright chromium", "surfaces": ["desktop/closed", "desktop/open"]}, {"id": "drawer", "ac": ["AC-UI-AGENT-TODO-LIST-PANEL-002.1", "AC-UI-AGENT-TODO-LIST-PANEL-002.2"], "owner": "02-align-todo-chip", "setup": "same task on wide coarse pointer and phone", "action": "tap the chip, scroll, then close", "expected": "drawer opens within the viewport, targets are at least 44px, no horizontal overflow, focus returns", "check": "managed Playwright chromium and mobile-chrome", "surfaces": ["desktop-coarse/open", "phone/open"]}, {"id": "content", "ac": ["AC-UI-AGENT-TODO-LIST-PANEL-002.4", "AC-UI-AGENT-TODO-LIST-PANEL-002.5", "AC-UI-AGENT-TODO-LIST-PANEL-002.6", "AC-UI-AGENT-TODO-LIST-PANEL-002.7"], "owner": "02-align-todo-chip", "setup": "lists with in-progress, cancelled, all-cancelled and no items", "action": "render the chip and open the checklist", "expected": "current item is in view; the current item is highlighted; cancelled items are excluded from counts; empty and all-cancelled lists have no chip", "check": "vitest todo-indicator and todo-message tests", "surfaces": ["desktop/open", "phone/open"]}]}
```

## Verification

Write the regression first and confirm that it fails for the expected reason.
The most consequential failure is a checklist that cannot be opened or closed by
touch. The drawer case exposes it.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/todo-indicator.test.tsx components/task/chat/todo-indicator-touch.test.tsx components/task/chat/messages/todo-message.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm run i18n:parity)
make build-backend build-web
(cd apps/web && pnpm run e2e:run --project=chromium tests/task/todo-indicator-touch.spec.ts tests/chat/conversation-first.spec.ts)
(cd apps/web && pnpm run e2e:run --project=mobile-chrome tests/task/mobile-todo-indicator-touch.spec.ts tests/chat/mobile-chat-status-bar.spec.ts tests/pr/mobile-pr-ci-chip.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/todo-indicator.tsx`
- `apps/web/components/task/chat/todo-indicator.test.tsx`
- `apps/web/components/task/chat/todo-indicator-touch.test.tsx`
- `apps/web/components/task/chat/use-chat-panel-state.ts`
- `apps/web/components/task/chat/messages/todo-message.tsx`
- `apps/web/components/task/chat/messages/todo-message.test.tsx`
- `apps/web/components/task/todos-panel-content.tsx`
- `apps/web/src/locales/en/task.json`
- `apps/web/e2e/helpers/todo-disclosure.ts`
- `apps/web/e2e/tests/task/todo-indicator-touch.spec.ts`
- `apps/web/e2e/tests/task/mobile-todo-indicator-touch.spec.ts`
- `apps/web/e2e/tests/chat/conversation-first-journeys.ts`
- `apps/web/components/task/chat/todo-progress.ts`
- `apps/web/components/task/chat/chat-status-bar.tsx`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/components/task/dockview-todo-panel-sync.ts`
- `apps/web/components/task/dockview-todo-panel-sync.test.ts`
- `apps/web/components/task/dockview-panel-content.todos.test.tsx`
- `.changelog/pr-6329.json`

## Dependencies

None.

## Risks

- Specs that locate `todo-indicator-popover` must keep working with the drawer. Keep that test ID on the shared content.

## Parallelism

`parallel-safe`

## Inputs

- [Status chip disclosure design](../../specs/ui/system-design/agent-todo-list-panel.md#status-chip-disclosure).
- `background-work-chip.tsx` and `background-work-summary.tsx` as patterns.

## Results

PR review follow-up: the panel action is offered only when the setting is on and the chip shows the active session, and the labels have singular forms. Regressions failed first.

Review follow-up: an empty live list now counts as cleared in the chip, the Todos panel and the conditional pin, so an older persisted list cannot return. Screenshots are from attempt 1; this change does not alter a populated list.

The transport package tests that expect a send to be released on adapter close or shutdown hang on the base commit and were skipped with `-skip "Shutdown|AdapterClose"`.

Red: ten new or changed component assertions failed before the change. Green: component,
typecheck, i18n, desktop and phone checks pass. The first phone run measured the drawer
while it was still sliding in. The helper now waits for the animation.

Two adjacent failures also occur on the unmodified base commit `38849ea314`.
`conversation-first-cases.ts:10` (reload summary) failed 2 of 2 runs there.
`mobile-chat-status-bar.spec.ts:243` (auto-scroll toggle) failed 1 of 4 there, then passed
both later runs with this change. Neither is fixed here.

```json
[
 {
  "id": "toggle",
  "attempt": 1,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "e4cd79f7fd03084c0898048ea0ae1fc2a92fdedaae232237d22ea907105f19d9",
  "observed": "Click opened the list, it stayed open, Escape returned focus, and Open showed the Todos panel.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png": "1122b2874735f5de79903e5ce7761e12d753a289dd7a4d8403f7bcf670f056aa",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "cef118edd0b22e1c0668f0f0ca32e1773e1312f9239d47448bde08f8cd0b403c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "e56a79a04eaa416c8382f28281aeb2dbcd38fc7be2cb9224fe41f3dd45340e8e"
  },
  "review": {
   "desktop/closed": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One labelled chip; hover shows only the current item.",
    "visual": "Matches the height, weight and tone of the other status items."
   },
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   }
  }
 },
 {
  "id": "drawer",
  "attempt": 1,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "e4cd79f7fd03084c0898048ea0ae1fc2a92fdedaae232237d22ea907105f19d9",
  "observed": "Drawer opened, scrolled and closed on both touch layouts with 44px targets and focus return.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png": "4c48d42074a356aee4bf750faa6613042e3aa744a1d12d5b80bfa69328834570",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "cef118edd0b22e1c0668f0f0ca32e1773e1312f9239d47448bde08f8cd0b403c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log": "f48b68b2d674ae0a1bdc22dfcdf1d47953f014799499ea9cf8cd4cc04a8a6f9c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c"
  },
  "review": {
   "desktop-coarse/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Drawer is within the viewport with readable rows."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  }
 },
 {
  "id": "content",
  "attempt": 1,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "e4cd79f7fd03084c0898048ea0ae1fc2a92fdedaae232237d22ea907105f19d9",
  "observed": "Current item highlighted and in view; cancelled excluded; empty and all-cancelled lists had no chip.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log": "0b031d00666c69fb1a1d7029f97ca68e66d0304d1ba90f12bc5a9b39460ba799",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "e56a79a04eaa416c8382f28281aeb2dbcd38fc7be2cb9224fe41f3dd45340e8e"
  },
  "review": {
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  }
 },
 {
  "id": "toggle",
  "attempt": 2,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "85a8044f3c7e60a83c616ee45e30264d60be36ed07721cc0a6ff04e99d759277",
  "observed": "Click opened the list, it stayed open, Escape returned focus, and Open showed the Todos panel.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png": "1122b2874735f5de79903e5ce7761e12d753a289dd7a4d8403f7bcf670f056aa",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "52c8d2dc22b6bc7a6f3e5a663c98c10a181aa2c7efecc735dc385d9af65b273b",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "3f1226b27920c074a7f4a5b05f9a9cf1000e5a045b502936ab09eb133901bfb9"
  },
  "review": {
   "desktop/closed": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One labelled chip; hover shows only the current item.",
    "visual": "Matches the height, weight and tone of the other status items."
   },
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   }
  },
  "resolution": "Review follow-up: an empty live list now counts as cleared in the chip, the Todos panel and the conditional pin, so an older persisted list cannot return. Screenshots are from attempt 1; this change does not alter a populated list."
 },
 {
  "id": "drawer",
  "attempt": 2,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "85a8044f3c7e60a83c616ee45e30264d60be36ed07721cc0a6ff04e99d759277",
  "observed": "Drawer opened, scrolled and closed on both touch layouts with 44px targets and focus return.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png": "4c48d42074a356aee4bf750faa6613042e3aa744a1d12d5b80bfa69328834570",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "52c8d2dc22b6bc7a6f3e5a663c98c10a181aa2c7efecc735dc385d9af65b273b",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log": "f242c979a4153c1a1242dec015964fcc71f77cdbf6a58e8935c0e184bdb205b7",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c"
  },
  "review": {
   "desktop-coarse/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Drawer is within the viewport with readable rows."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  },
  "resolution": "Review follow-up: an empty live list now counts as cleared in the chip, the Todos panel and the conditional pin, so an older persisted list cannot return. Screenshots are from attempt 1; this change does not alter a populated list."
 },
 {
  "id": "content",
  "attempt": 2,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "85a8044f3c7e60a83c616ee45e30264d60be36ed07721cc0a6ff04e99d759277",
  "observed": "Current item highlighted and in view; cancelled excluded; empty and all-cancelled lists had no chip.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log": "0b031d00666c69fb1a1d7029f97ca68e66d0304d1ba90f12bc5a9b39460ba799",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "3f1226b27920c074a7f4a5b05f9a9cf1000e5a045b502936ab09eb133901bfb9"
  },
  "review": {
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  },
  "resolution": "Review follow-up: an empty live list now counts as cleared in the chip, the Todos panel and the conditional pin, so an older persisted list cannot return. Screenshots are from attempt 1; this change does not alter a populated list."
 },
 {
  "id": "toggle",
  "attempt": 3,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "4cb8b14f0b0b50e971b67dc976df54530699d8c9965029dda0201f36cadd2224",
  "observed": "Click opened the list, it stayed open, Escape returned focus, and Open showed the Todos panel.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png": "1122b2874735f5de79903e5ce7761e12d753a289dd7a4d8403f7bcf670f056aa",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "52c8d2dc22b6bc7a6f3e5a663c98c10a181aa2c7efecc735dc385d9af65b273b",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "d8375e5f9b987b85cbde291c6d61be7f8c78b82d8e471634a1e5237a9bb29390"
  },
  "review": {
   "desktop/closed": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One labelled chip; hover shows only the current item.",
    "visual": "Matches the height, weight and tone of the other status items."
   },
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   }
  },
  "resolution": "Test-only lint fix (shared constant in the panel test); component tests and typecheck rerun."
 },
 {
  "id": "drawer",
  "attempt": 3,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "4cb8b14f0b0b50e971b67dc976df54530699d8c9965029dda0201f36cadd2224",
  "observed": "Drawer opened, scrolled and closed on both touch layouts with 44px targets and focus return.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png": "4c48d42074a356aee4bf750faa6613042e3aa744a1d12d5b80bfa69328834570",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "52c8d2dc22b6bc7a6f3e5a663c98c10a181aa2c7efecc735dc385d9af65b273b",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log": "f242c979a4153c1a1242dec015964fcc71f77cdbf6a58e8935c0e184bdb205b7",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c"
  },
  "review": {
   "desktop-coarse/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Drawer is within the viewport with readable rows."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  },
  "resolution": "Test-only lint fix (shared constant in the panel test); component tests and typecheck rerun."
 },
 {
  "id": "content",
  "attempt": 3,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "4cb8b14f0b0b50e971b67dc976df54530699d8c9965029dda0201f36cadd2224",
  "observed": "Current item highlighted and in view; cancelled excluded; empty and all-cancelled lists had no chip.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log": "0923596b970cc041ac542fc316f58817bf80ef047053958bb1a95bddfc2d143b",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "d8375e5f9b987b85cbde291c6d61be7f8c78b82d8e471634a1e5237a9bb29390"
  },
  "review": {
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  },
  "resolution": "Test-only lint fix (shared constant in the panel test); component tests and typecheck rerun."
 },
 {
  "id": "toggle",
  "attempt": 4,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "b933f888d0195fa19d3dfe481c8d24981d4896394f8fb03ec89f157a3fe5068c",
  "observed": "Click opened the list, it stayed open, Escape returned focus, and Open showed the Todos panel.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png": "1122b2874735f5de79903e5ce7761e12d753a289dd7a4d8403f7bcf670f056aa",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "fb11540aa80421df7da11ac2fe5951b5ef46faab42b3ce0b87f3b47450f6e62c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "e0e52c3dc6073dd21ad073820785c5d9f961d1a07c686968d42fd37cdd3bd703"
  },
  "review": {
   "desktop/closed": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One labelled chip; hover shows only the current item.",
    "visual": "Matches the height, weight and tone of the other status items."
   },
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   }
  },
  "resolution": "PR review follow-up: the panel action is offered only when the setting is on and the chip shows the active session, and the labels have singular forms. Regressions failed first."
 },
 {
  "id": "drawer",
  "attempt": 4,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "b933f888d0195fa19d3dfe481c8d24981d4896394f8fb03ec89f157a3fe5068c",
  "observed": "Drawer opened, scrolled and closed on both touch layouts with 44px targets and focus return.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png": "4c48d42074a356aee4bf750faa6613042e3aa744a1d12d5b80bfa69328834570",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "fb11540aa80421df7da11ac2fe5951b5ef46faab42b3ce0b87f3b47450f6e62c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log": "b8010eb7fc618dce311e2031bc5bbb738a3e8644683910b9e5afc10393ffa999",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c"
  },
  "review": {
   "desktop-coarse/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Drawer is within the viewport with readable rows."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  },
  "resolution": "PR review follow-up: the panel action is offered only when the setting is on and the chip shows the active session, and the labels have singular forms. Regressions failed first."
 },
 {
  "id": "content",
  "attempt": 4,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "b933f888d0195fa19d3dfe481c8d24981d4896394f8fb03ec89f157a3fe5068c",
  "observed": "Current item highlighted and in view; cancelled excluded; empty and all-cancelled lists had no chip.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log": "0923596b970cc041ac542fc316f58817bf80ef047053958bb1a95bddfc2d143b",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "e0e52c3dc6073dd21ad073820785c5d9f961d1a07c686968d42fd37cdd3bd703"
  },
  "review": {
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  },
  "resolution": "PR review follow-up: the panel action is offered only when the setting is on and the chip shows the active session, and the labels have singular forms. Regressions failed first."
 },
 {
  "id": "toggle",
  "attempt": 5,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "f0c2bce6dafaeb0b212b20f554f39cd3f4c7ca2d7f78aed9991e5143bccedc69",
  "observed": "Click opened the list, it stayed open, Escape returned focus, and Open showed the Todos panel.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png": "1122b2874735f5de79903e5ce7761e12d753a289dd7a4d8403f7bcf670f056aa",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "fb11540aa80421df7da11ac2fe5951b5ef46faab42b3ce0b87f3b47450f6e62c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "e0e52c3dc6073dd21ad073820785c5d9f961d1a07c686968d42fd37cdd3bd703"
  },
  "review": {
   "desktop/closed": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop-closed.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One labelled chip; hover shows only the current item.",
    "visual": "Matches the height, weight and tone of the other status items."
   },
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   }
  },
  "resolution": "Declared the release note as an input; no code changed since the previous attempt."
 },
 {
  "id": "drawer",
  "attempt": 5,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "f0c2bce6dafaeb0b212b20f554f39cd3f4c7ca2d7f78aed9991e5143bccedc69",
  "observed": "Drawer opened, scrolled and closed on both touch layouts with 44px targets and focus return.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png": "4c48d42074a356aee4bf750faa6613042e3aa744a1d12d5b80bfa69328834570",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.log": "fb11540aa80421df7da11ac2fe5951b5ef46faab42b3ce0b87f3b47450f6e62c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.log": "b8010eb7fc618dce311e2031bc5bbb738a3e8644683910b9e5afc10393ffa999",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c"
  },
  "review": {
   "desktop-coarse/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/coarse.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Drawer is within the viewport with readable rows."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  },
  "resolution": "Declared the release note as an input; no code changed since the previous attempt."
 },
 {
  "id": "content",
  "attempt": 5,
  "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
  "digest": "f0c2bce6dafaeb0b212b20f554f39cd3f4c7ca2d7f78aed9991e5143bccedc69",
  "observed": "Current item highlighted and in view; cancelled excluded; empty and all-cancelled lists had no chip.",
  "evidence": [
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log"
  ],
  "verdict": "pass",
  "sha256": {
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png": "a05b9f0b8b2ac1406ed28f1e596b6dfa7b09a52d82bf2e5a1088d629e47821cb",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png": "80ac75324aa62f766c0446eca1ee3399142cee3e0c4c11df59dc06b176ca841c",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/typecheck.log": "0923596b970cc041ac542fc316f58817bf80ef047053958bb1a95bddfc2d143b",
   "~/.cache/kdev-control/runs/cursor-todos-and-chip/vitest.log": "e0e52c3dc6073dd21ad073820785c5d9f961d1a07c686968d42fd37cdd3bd703"
  },
  "review": {
   "desktop/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/desktop.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One click shows progress and the current item; one optional panel action.",
    "visual": "Matches UI-01; header fixed, current row highlighted."
   },
   "phone/open": {
    "capture": "~/.cache/kdev-control/runs/cursor-todos-and-chip/phone.png",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "simplicity": "One tap opens one list with one close control.",
    "visual": "Matches UI-02; no horizontal overflow, 44px rows."
   }
  },
  "resolution": "Declared the release note as an input; no code changed since the previous attempt."
 }
]
```
