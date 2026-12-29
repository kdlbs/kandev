---
id: "02-tab-order"
specification_version: 1
title: "Keep Agent tab order across task switches"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003
acceptance_criteria:
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.4
system_design:
  - ../../specs/ui/system-design/task-agent-tab-reconciliation.md
---

# Task 02: Keep Agent tab order across task switches

## Summary

Stop treating the incoming task's own Agent tabs as stale, and restore saved layouts
that hold several of them in full.

## In scope

- Stale session filtering and fast-path eligibility.
- Session list readiness in `buildSwitchToSession`.

## Out of scope

- Choosing the active session.
- Initial order without a saved layout.

## Acceptance

- Saved order and split placement survive with equal and different outgoing tab counts.
- New sessions are appended. Deleted, foreign and hidden sessions stay absent.
- An unloaded session list does not close saved tabs.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2, AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.4.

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
    "apps/web/lib/state/dockview-session-slots.ts",
    "apps/web/lib/state/dockview-env-switch.ts",
    "apps/web/components/task/task-select-helpers.ts",
    "apps/web/lib/state/dockview-store.ts",
    "apps/web/lib/state/layout-manager/comparator.ts",
    "apps/web/lib/state/layout-manager/dockview-test-host.test-helpers.ts",
    "apps/web/lib/state/dockview-env-switch.session-order.test.ts",
    "apps/web/lib/state/dockview-env-switch.test.ts",
    "apps/web/lib/state/dockview-env-switch-active-views.test.ts",
    "apps/web/lib/state/dockview-env-switch-maximize-session-filter.test.ts",
    "apps/web/lib/state/dockview-env-switch.plugin-layout.test.ts",
    "apps/web/components/task/task-select-helpers.test.ts"
  ],
  "scenarios": [
    {
      "id": "order-restore",
      "ac": [
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2"
      ],
      "owner": "02-tab-order",
      "setup": "Real Dockview, saved tabs b3 b1 b2 and session list order b2 b3 b1",
      "action": "Switch in from tasks with one and three Agent tabs, with each session active in turn, and with tabs split across groups",
      "expected": "Order stays b3 b1 b2 and split placement is unchanged",
      "check": "Vitest with mounted Dockview",
      "surfaces": []
    },
    {
      "id": "order-membership",
      "ac": [
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2",
        "AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.4"
      ],
      "owner": "02-tab-order",
      "setup": "A saved layout with a hidden, a deleted and a foreign session, a new session, and Plan selected",
      "action": "Switch in with the session list loaded and unloaded",
      "expected": "The new session is last, removed and hidden ones are absent, Plan stays selected and valid tabs survive an unloaded list",
      "check": "Vitest with mounted Dockview",
      "surfaces": []
    }
  ]
}
```

## Verification

The likeliest failure is fixing one switch path only. Equal tab counts exercise the
fast path and different counts the slow one. Task 03 owns the browser journey.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/state/dockview-env-switch.session-order.test.ts lib/state/dockview-env-switch.test.ts lib/state/dockview-env-switch-active-views.test.ts lib/state/dockview-env-switch-maximize-session-filter.test.ts lib/state/dockview-env-switch.plugin-layout.test.ts components/task/task-select-helpers.test.ts)
(cd apps/web && pnpm exec oxlint --deny-warnings lib/state/dockview-env-switch.ts components/task/task-select-helpers.ts lib/state/dockview-env-switch.session-order.test.ts)
(cd apps/web && pnpm run typecheck)
git diff --check
```

## Files likely touched

- `apps/web/lib/state/dockview-env-switch.ts`
- `apps/web/lib/state/dockview-session-slots.ts`
- `apps/web/components/task/task-select-helpers.ts`
- `apps/web/lib/state/dockview-env-switch.session-order.test.ts`
- `apps/web/lib/state/dockview-env-switch.test.ts`
- `apps/web/components/task/task-select-helpers.test.ts`

## Dependencies

None

## Risks

- Existing fast-path tests with several sessions may need to expect `fromJSON`.
- Maximized restores share the stale filter and must keep their session filtering.

## Parallelism

`sequential`

## Inputs

- The linked requirement and system-design sections.
- Root cause and approach in [plan.md](plan.md).

## Results

```json
[
  {
    "id": "order-restore",
    "attempt": 1,
    "revision": "1373a115a3 plus uncommitted inputs",
    "digest": "7db2de9d00abfaebf539786da194add7b032218912cfa6cc86728db1543ae73c",
    "observed": "Dockview environment-switch and session-order tests passed in the 517-test recheck, covering saved order and split placement with equal and different outgoing tab counts.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/unit-recheck.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/unit-recheck.log": "8a690e96d777b762e0865ed68b84fdfa3e28d4fe281db4c85d02c2cd09d5f020"
    },
    "verdict": "pass"
  },
  {
    "id": "order-membership",
    "attempt": 1,
    "revision": "1373a115a3 plus uncommitted inputs",
    "digest": "7db2de9d00abfaebf539786da194add7b032218912cfa6cc86728db1543ae73c",
    "observed": "In the same recheck run, new sessions are appended, deleted, foreign and hidden ones stay absent, and an unloaded list closes no saved tab.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/unit-recheck.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/unit-recheck.log": "8a690e96d777b762e0865ed68b84fdfa3e28d4fe281db4c85d02c2cd09d5f020"
    },
    "verdict": "pass"
  }
]
```
