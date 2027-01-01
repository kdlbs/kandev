---
id: "02-running-rows"
specification_version: 1
title: "Quiet running rows"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-CHROME-002
acceptance_criteria:
  - AC-UI-MOBILE-TASK-CHROME-002.6
system_design:
  - ../../specs/ui/system-design/mobile-task-chrome.md
---

# Task 02: Quiet running rows

## Summary

Stop rendering the running icon and text under phone task titles. The green leading spinner remains the running indicator.

## In scope

- `TaskItemMobileContext` rendering for the `running` tone.
- Accessible name for the phone task row workflow icon when its session is idle.

## Out of scope

- Other status labels, desktop rows and state resolution.

## Acceptance

- A running row shows only its workflow step, with a green leading spinner that has an accessible running name.
- Question, Approval, background, wait and terminal labels still show.

## UI mocks

Reviewed the approved local UI-03 panel: a running row keeps the workflow step and green leading spinner without repeating the running status below the title. The mock artifacts remain in the workspace and are excluded from this PR.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/task-item-content.tsx",
    "apps/web/components/task/task-item.tsx",
    "apps/web/components/task/task-item-mobile-context.test.tsx",
    "apps/web/components/task/task-state-icon.tsx",
    "apps/web/components/task/task-state-icon.test.ts",
    "apps/web/e2e/tests/task/mobile-task-status-summary.spec.ts"
  ],
  "scenarios": [
    {
      "id": "running-row",
      "ac": ["AC-UI-MOBILE-TASK-CHROME-002.6"],
      "owner": "02-running-rows",
      "setup": "phone task item, generating and RUNNING with no foreground activity, plus a pending question",
      "action": "render",
      "expected": "no running text or separator; leading spinner green and named; no fallback to Idle; Question still shown",
      "check": "vitest task-item-mobile-context.test.tsx and mobile-chrome phone List fixture and visual check against ui-03",
      "surfaces": ["phone/list"]
    },
    {
      "id": "idle-in-progress-accessible-name",
      "ac": ["AC-UI-MOBILE-TASK-CHROME-002.6"],
      "owner": "02-running-rows",
      "setup": "phone task row with workflow state IN_PROGRESS and session state IDLE",
      "action": "resolve the task-state icon accessible label",
      "expected": "the icon is announced as In progress instead of Not started, while the separate session label remains Idle",
      "check": "vitest task-state-icon.test.ts and adjacent task row status tests",
      "surfaces": []
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, observable effect and check.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/web && pnpm exec vitest run components/task/task-item-mobile-context.test.tsx)
(cd apps/web && pnpm run lint && pnpm run typecheck)
```

## Files likely touched

- `apps/web/components/task/task-item-content.tsx`
- `apps/web/components/task/task-item.tsx`
- `apps/web/components/task/task-item-mobile-context.test.tsx`
- `apps/web/components/task/task-state-icon.tsx`
- `apps/web/components/task/task-state-icon.test.ts`
- `apps/web/e2e/tests/task/mobile-task-status-summary.spec.ts`

## Dependencies

None.

## Risks

- Returning no status from the resolver would fall through to Idle or To Do; hide at render time.

## Parallelism

`parallel-safe`

## Inputs

- [Chrome design](../../specs/ui/system-design/mobile-task-chrome.md#phone-row-running-state-6).
- `apps/web/components/task/task-item-content.tsx`: `resolveMobileActivityStatus`, `TaskItemMobileContext`.
- `apps/web/components/task/task-item-mobile-context.test.tsx`: update the generating-activity case.

## Results

```json
[
  {
    "id": "running-row",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d plus dirty worktree inputs",
    "digest": "c2db093e51a5c3f6f584fe88c41e959bbdeb365137c69258f5ba765a0d0b6165",
    "observed": "The focused render test shows only the workflow step under a running title, keeps the green leading spinner accessible as Running, and preserves question, background, wait and terminal labels. The four-file unit suite passed all 117 tests.",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json",
      "apps/web/.pr-assets/mobile-task-status-summary-keeps-running-task-rows-quiet-in-the-phone-list--mobile-list-running-task-row.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json": "7e7ffc4708f24b58272b3edb4600caa4e3b1b4a2fef2c820043633176930aaf3",
      "apps/web/.pr-assets/mobile-task-status-summary-keeps-running-task-rows-quiet-in-the-phone-list--mobile-list-running-task-row.png": "8fd1f8ea7692dd8f51c5bf0b7cb72ebe8f33ffffc486be4fb71bbccc0e452b1c"
    },
    "verdict": "pass",
    "review": {
      "phone/list": {
        "capture": "apps/web/.pr-assets/mobile-task-status-summary-keeps-running-task-rows-quiet-in-the-phone-list--mobile-list-running-task-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "A running task keeps its workflow step in the row, while the leading spinner carries the running state.",
        "visual_verdict": "pass",
        "visual": "Compared with UI-03, the green leading spinner and single workflow-context line retain the compact row hierarchy without a duplicate running label. This E2E workflow names its start step In Progress, so that visible text is the workflow step."
      }
    }
  },
  {
    "id": "running-row",
    "attempt": 2,
    "revision": "c38835660a4ecd3f036b9b73a4137ab6b87cfef9",
    "digest": "aee94fe16472331607fd435cc2de2e30b66ef155a30f6cb7d238f2eb65f79a69",
    "observed": "phone/list: Running row reads \"Review contributor PR impl | In Progress | just now\" with no activity line; spinner named \"In progress on <span role=img>\"",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json",
      "apps/web/.pr-assets/qa6571/running-row-phone-list.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json": "c16bb00be25a6dbe0ae9c868a9f9aa8ab07db14aeb25256d69036be4985f015b",
      "apps/web/.pr-assets/qa6571/running-row-phone-list.png": "2c532209f05991ba54cfb4c057a5133f95b792638d177e95a07b0f6fb0ff934b"
    },
    "verdict": "pass",
    "resolution": "Inputs changed; rechecked.",
    "review": {
      "phone/list": {
        "capture": "apps/web/.pr-assets/qa6571/running-row-phone-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      }
    }
  },
  {
    "id": "running-row",
    "attempt": 3,
    "revision": "80c43206a5a89bea7439dc6c2c409231d2d9f5f8",
    "digest": "4b653964ee87821d51f4f0f2619e2411b3d35a9a3ee245d38d63e43bf947e648",
    "observed": "The phone row remains visually unchanged with one workflow-step line and no running activity line; the focused 40-file suite passed all 296 tests, including task-row status cases.",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json",
      "apps/web/.pr-assets/qa6571/running-row-phone-list.png",
      "/home/worker/.kandev/tasks/the-new-task-dialog_aynm980a/.kandev-artifacts/runs/delivery-6571/idle-in-progress-accessible-name.json"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json": "c16bb00be25a6dbe0ae9c868a9f9aa8ab07db14aeb25256d69036be4985f015b",
      "apps/web/.pr-assets/qa6571/running-row-phone-list.png": "2c532209f05991ba54cfb4c057a5133f95b792638d177e95a07b0f6fb0ff934b",
      "/home/worker/.kandev/tasks/the-new-task-dialog_aynm980a/.kandev-artifacts/runs/delivery-6571/idle-in-progress-accessible-name.json": "34f28e4683a7cc8d9a427155c0d816f0d4fdcd13e704d5180111c5a15036b63b"
    },
    "verdict": "pass",
    "resolution": "The work order now also covers the idle in-progress icon label; reran the adjacent task and status tests with the expanded inputs.",
    "review": {
      "phone/list": {
        "capture": "apps/web/.pr-assets/qa6571/running-row-phone-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "A running task keeps its workflow step in the row, while the leading spinner carries the running state.",
        "visual_verdict": "pass",
        "visual": "The existing capture confirms the green leading spinner and single workflow-context line; the accessible-name fix does not change visible UI."
      }
    }
  },
  {
    "id": "idle-in-progress-accessible-name",
    "attempt": 1,
    "revision": "80c43206a5a89bea7439dc6c2c409231d2d9f5f8",
    "digest": "4b653964ee87821d51f4f0f2619e2411b3d35a9a3ee245d38d63e43bf947e648",
    "observed": "Before the fix, the task-state icon helper returned common:taskStateNotStarted for an IN_PROGRESS task with an IDLE session. After the fix, the accessible label is common:taskStateInProgress and the separate session label remains Idle. The 40-file focused suite passed all 296 tests.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-new-task-dialog_aynm980a/.kandev-artifacts/runs/delivery-6571/idle-in-progress-accessible-name.json"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-new-task-dialog_aynm980a/.kandev-artifacts/runs/delivery-6571/idle-in-progress-accessible-name.json": "34f28e4683a7cc8d9a427155c0d816f0d4fdcd13e704d5180111c5a15036b63b"
    },
    "verdict": "pass"
  }
]
```
