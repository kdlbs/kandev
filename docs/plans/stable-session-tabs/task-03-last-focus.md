---
id: "03-last-focus"
specification_version: 1
title: "Return to the last focused session"
status: done
wave: 2
depends_on:
  - "02-tab-order"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003
acceptance_criteria:
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.3
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.4
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.5
system_design:
  - ../../specs/ui/system-design/task-agent-tab-reconciliation.md
---

# Task 03: Return to the last focused session

## Summary

Remember each task's last deliberately focused session for the browser tab's lifetime
and use it on every task entry path.

## In scope

- Per-task stored value, its cleanup and one shared reader.
- Sidebar, phone switcher, board preview and route selection.
- The selected Agent tab across built-in layout changes, and Plan staying selected
  when the sidebar restores a session through the URL.
- The combined return journey on desktop and phone.

## Out of scope

- Sharing the value between browser tabs, devices or users.
- Default session replacement rules.

## Acceptance

- Every in-app entry without a session opens the last focused one, also after reload.
- Explicit sessions, pending actions and workflow focus win. Invalid IDs fall back.
- Automatic selection never overwrites the stored value.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1, AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2, AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.3, AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.4, AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.5.

```text
UI-03: Leave a task with tab 1 focused, open another task, return
On leaving    [* 2 Sonnet 5.6] [3 6.2 Sol] [1 6 Luna (active)]
Before        [1 6 Luna (active)] [3 6.2 Sol] [* 2 Sonnet 5.6]      <- reordered
Before, after a reload elsewhere
              [* 2 Sonnet 5.6 (active)] [3 6.2 Sol] [1 6 Luna]      <- wrong tab
Fixed, both   [* 2 Sonnet 5.6] [3 6.2 Sol] [1 6 Luna (active)]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/ssr/session-page-state-remembered-session.test.ts",
    "apps/web/lib/state/slices/kanban/types.ts",
    "apps/web/lib/ssr/session-page-state.test.ts",
    "apps/web/components/task/task-select-races.test.ts",
    "apps/web/components/task/task-select-review-races.test.ts",
    "apps/web/components/task/task-select-helpers-session-selection.test.ts",
    "apps/web/lib/local-storage.ts",
    "apps/web/lib/state/slices/kanban/kanban-slice.ts",
    "apps/web/components/task/task-select-helpers.ts",
    "apps/web/components/task/mobile/session-task-switcher-sheet-selection.ts",
    "apps/web/lib/session/last-focused-session.ts",
    "apps/web/lib/routing/client-router.ts",
    "apps/web/lib/routing/client-router.test.ts",
    "apps/web/lib/state/task-navigation-selection.ts",
    "apps/web/hooks/domains/session/use-task-route-selection.ts",
    "apps/web/components/task/task-session-sidebar.tsx",
    "apps/web/lib/state/layout-manager/merger.ts",
    "apps/web/lib/state/layout-manager/merger.test.ts",
    "apps/web/components/kanban-with-preview.tsx",
    "apps/web/components/kanban-with-preview.session-ownership.test.tsx",
    "apps/web/src/task-detail-route.tsx",
    "apps/web/src/task-detail-route-recovery.ts",
    "apps/web/src/task-route-projection.ts",
    "apps/web/lib/ssr/session-page-state.ts",
    "apps/web/lib/state/dockview-env-switch.ts",
    "apps/web/lib/state/workflow-session-focus.ts",
    "apps/web/lib/state/workflow-session-focus.test.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/lib/local-storage.test.ts",
    "apps/web/lib/state/slices/kanban/kanban-slice.test.ts",
    "apps/web/components/task/task-select-helpers.test.ts",
    "apps/web/components/task/task-select-helpers-default-session.test.ts",
    "apps/web/components/task/task-select-helpers-archived.test.ts",
    "apps/web/components/task/mobile/session-task-switcher-sheet-hooks.test.ts",
    "apps/web/components/task/mobile/session-task-switcher-sheet-archived-selection.test.ts",
    "apps/web/e2e/helpers/multi-session-task.ts",
    "apps/web/src/task-detail-route-session-selection.test.tsx",
    "apps/web/src/task-detail-route-explicit-selection.test.tsx",
    "apps/web/e2e/tests/session/multi-session-ux.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-last-focused-session.spec.ts"
  ],
  "scenarios": [
    {
      "id": "focus-selection",
      "ac": [
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1",
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.3",
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.5"
      ],
      "owner": "03-last-focus",
      "setup": "A stored secondary session, empty in-memory state and an unloaded session list",
      "action": "Select the task by switcher and by route, then repeat with an explicit session, a pending action, workflow focus, a deleted ID, an unavailable list and blocked storage",
      "expected": "The secondary opens by default, each override wins, invalid IDs use the primary, automatic selection leaves storage unchanged and task deletion clears it",
      "check": "Vitest selection, store and storage assertions",
      "surfaces": []
    },
    {
      "id": "return-journey",
      "ac": [
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1",
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2",
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.4"
      ],
      "owner": "03-last-focus",
      "setup": "Task A with three sessions, reordered tabs and a secondary focused, and task B with one session",
      "action": "Open B, return by sidebar. Open B, reload, return by sidebar and by command panel. Repeat with Plan selected in A",
      "expected": "A shows the secondary session in the same tab order each time, and Plan stays selected when it was left selected",
      "check": "Chromium assertions on active tab, conversation and tab order with screenshots",
      "surfaces": [
        "desktop/returned",
        "desktop/returned-after-reload",
        "desktop/plan-selected"
      ]
    },
    {
      "id": "phone-return",
      "ac": [
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1"
      ],
      "owner": "03-last-focus",
      "setup": "Task A with a secondary session chosen in the phone drawer, and task B",
      "action": "Switch to B, reload, then return with the phone task switcher",
      "expected": "The secondary conversation and its label are shown",
      "check": "mobile-chrome assertion with screenshot",
      "surfaces": [
        "phone/returned"
      ]
    }
  ]
}
```

## Verification

The likeliest failure is the page-load primary overwriting the stored choice before the
user returns. The reload step in both journeys exposes it.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/local-storage.test.ts lib/state/slices/kanban/kanban-slice.test.ts components/task/task-select-helpers.test.ts components/task/task-select-helpers-session-selection.test.ts components/task/task-select-helpers-default-session.test.ts components/task/task-select-helpers-archived.test.ts components/task/mobile/session-task-switcher-sheet-hooks.test.ts components/task/mobile/session-task-switcher-sheet-archived-selection.test.ts components/kanban-with-preview.session-ownership.test.tsx lib/routing/client-router.test.ts lib/state/layout-manager/merger.test.ts lib/state/workflow-session-focus.test.ts src/task-detail-route-session-selection.test.tsx src/task-detail-route-explicit-selection.test.tsx)
(cd apps/web && pnpm exec oxlint --deny-warnings lib/local-storage.ts lib/state/slices/kanban/kanban-slice.ts components/task/task-select-helpers.ts components/task/mobile/session-task-switcher-sheet-selection.ts src/task-detail-route.tsx src/task-route-projection.ts lib/ssr/session-page-state.ts)
(cd apps/web && pnpm run typecheck)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/multi-session-ux.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-task-last-focused-session.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/lib/local-storage.ts`
- `apps/web/lib/state/slices/kanban/kanban-slice.ts`
- `apps/web/components/task/task-select-helpers.ts`
- `apps/web/components/task/mobile/session-task-switcher-sheet-selection.ts`
- `apps/web/lib/session/last-focused-session.ts`
- `apps/web/lib/routing/client-router.ts`
- `apps/web/lib/routing/client-router.test.ts`
- `apps/web/lib/state/task-navigation-selection.ts`
- `apps/web/hooks/domains/session/use-task-route-selection.ts`
- `apps/web/components/task/task-session-sidebar.tsx`
- `apps/web/lib/state/layout-manager/merger.ts`
- `apps/web/lib/state/layout-manager/merger.test.ts`
- `apps/web/components/kanban-with-preview.tsx`
- `apps/web/components/kanban-with-preview.session-ownership.test.tsx`
- `apps/web/components/task/mobile/session-task-switcher-sheet-archived-selection.test.ts`
- `apps/web/e2e/helpers/multi-session-task.ts`
- `apps/web/src/task-detail-route-recovery.ts`
- `apps/web/src/task-detail-route.tsx`
- `apps/web/src/task-route-projection.ts`
- `apps/web/lib/ssr/session-page-state.ts`
- `apps/web/lib/local-storage.test.ts`
- `apps/web/lib/state/slices/kanban/kanban-slice.test.ts`
- `apps/web/components/task/task-select-helpers.test.ts`
- `apps/web/components/task/task-select-helpers-session-selection.test.ts`
- `apps/web/components/task/task-select-helpers-default-session.test.ts`
- `apps/web/components/task/task-select-helpers-archived.test.ts`
- `apps/web/components/task/mobile/session-task-switcher-sheet-hooks.test.ts`
- `apps/web/src/task-detail-route-session-selection.test.tsx`
- `apps/web/src/task-detail-route-explicit-selection.test.tsx`
- `apps/web/e2e/tests/session/multi-session-ux.spec.ts`
- `apps/web/e2e/tests/task/mobile-task-last-focused-session.spec.ts`

## Dependencies

02-tab-order

## Risks

- An unavailable session list currently accepts a requested ID without checking it.
  The stored preference must not use that path.
- Several lint-limited files are near their size limits. Extract helpers if needed.

## Parallelism

`sequential`

## Inputs

- The linked requirement and system-design sections.
- Root cause and approach in [plan.md](plan.md).

## Results

```json
[
  {
    "id": "focus-selection",
    "attempt": 1,
    "revision": "502337021f plus uncommitted inputs",
    "digest": "38d6a7bfa0fafeb970eaabf41e6e461ee28db3e3c6f2e7115cee1bb4ea503b8c",
    "observed": "The full web Vitest run on the final tree included these suites and they passed: the stored session is used on every entry path, explicit links win, unlisted IDs fall back, automatic selection is not stored, and a deliberate pick during a list load survives. The reload cases live in task-select-helpers-session-selection.test.ts.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/verify-test-web-stub3000-clean.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/verify-test-web-stub3000-clean.log": "7f9b4d8d3b640839f8888af0dd2c76bdaf993e2e195979d017e4724fe0df089b"
    },
    "verdict": "pass"
  },
  {
    "id": "return-journey",
    "attempt": 1,
    "revision": "502337021f plus uncommitted inputs",
    "digest": "38d6a7bfa0fafeb970eaabf41e6e461ee28db3e3c6f2e7115cee1bb4ea503b8c",
    "observed": "The desktop return journey passed on the final code: the focused session and tab order returned after a task switch and after a reload elsewhere, and Plan stayed selected.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/desktop-final2.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/desktop-final2.log": "169306953f32d77b07a2c0bf87519a3ee1dcc3acf497bae4fb17be274b3f293d",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/returned.png": "dbbe1d5c27afd430dfc5a66b4c9c4df416fb208dd288b6035470b4569fba1d0b",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/returned-after-reload.png": "96c2aab73b2f1a068c6cba298eafb01085bc2557246abd138256a77b0fdca45a",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/plan-selected.png": "a3f1b0cd922d17227994f536a7b1ff040e79d8f1538ecbd0c29cbb67648d19a2"
    },
    "verdict": "pass",
    "review": {
      "desktop/returned": {
        "capture": "/home/worker/.cache/kdev-control/runs/stable-session-tabs/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls or copy; the existing tab strip is unchanged.",
        "visual_verdict": "pass",
        "visual": "Tabs read 2, 1, 3 with tab 3 active and its own chat shown."
      },
      "desktop/returned-after-reload": {
        "capture": "/home/worker/.cache/kdev-control/runs/stable-session-tabs/returned-after-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls or copy; the existing tab strip is unchanged.",
        "visual_verdict": "pass",
        "visual": "The same 2, 1, 3 order with tab 3 active after the reload."
      },
      "desktop/plan-selected": {
        "capture": "/home/worker/.cache/kdev-control/runs/stable-session-tabs/plan-selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "Plan uses its existing layout.",
        "visual_verdict": "pass",
        "visual": "Plan is the active tab after returning; the session order is still 2, 1, 3."
      }
    }
  },
  {
    "id": "phone-return",
    "attempt": 1,
    "revision": "502337021f plus uncommitted inputs",
    "digest": "38d6a7bfa0fafeb970eaabf41e6e461ee28db3e3c6f2e7115cee1bb4ea503b8c",
    "observed": "The phone last-focused spec passed on the final code: after a reload on another task, returning opened session 2, the last one chosen.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/phone-final2.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/phone-final2.log": "35f519bc53f8ccc8f6ed0057f86d3219ce82aa70877fa046a6a08bc4b0f4c198",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/phone-returned.png": "cfc5bb057563d26c78416a663efdadd07da58ddeaf8a87d619eee24937a38749"
    },
    "verdict": "pass",
    "review": {
      "phone/returned": {
        "capture": "/home/worker/.cache/kdev-control/runs/stable-session-tabs/phone-returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "No phone controls were added.",
        "visual_verdict": "pass",
        "visual": "The picker shows 2/2 and the session 2 chat; the composer is fully visible."
      }
    }
  }
]
```
