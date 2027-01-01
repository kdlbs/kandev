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
- With an unloaded session list, saved tabs whose membership is unknown stay open; tabs known to belong to another task are removed.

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

The likeliest failure is fixing one switch path only. Saved layouts with several
Agent tabs use the slow path for any outgoing count. The fast path with one saved
session tab is covered in `dockview-env-switch.test.ts`, which stays in the command
list. Task 03 owns the browser journey.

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
    "revision": "502337021f plus uncommitted inputs",
    "digest": "099c79a2656d6e87dccf9202ad855495da93f191471ce4b5076ff15ea9fa9d1a",
    "observed": "The full web Vitest run on the final tree included these suites and they passed, covering saved order and split placement for several saved Agent tabs (slow path) and one saved session tab (fast path).",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/verify-test-web-stub3000-clean.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/verify-test-web-stub3000-clean.log": "7f9b4d8d3b640839f8888af0dd2c76bdaf993e2e195979d017e4724fe0df089b"
    },
    "verdict": "pass"
  },
  {
    "id": "order-membership",
    "attempt": 1,
    "revision": "502337021f plus uncommitted inputs",
    "digest": "099c79a2656d6e87dccf9202ad855495da93f191471ce4b5076ff15ea9fa9d1a",
    "observed": "In the same run, new sessions are appended, deleted, foreign and hidden ones stay absent, and an unloaded list keeps saved tabs whose membership is unknown while tabs known to belong to another task are removed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/verify-test-web-stub3000-clean.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/verify-test-web-stub3000-clean.log": "7f9b4d8d3b640839f8888af0dd2c76bdaf993e2e195979d017e4724fe0df089b"
    },
    "verdict": "pass"
  }
]
```
