---
id: "03-open-started-task"
specification_version: 1
title: "Open a started task"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CREATION-AUTO-FOCUS-002
acceptance_criteria:
  - AC-TASKS-CREATION-AUTO-FOCUS-002.1
  - AC-TASKS-CREATION-AUTO-FOCUS-002.2
  - AC-TASKS-CREATION-AUTO-FOCUS-002.3
system_design:
  - ../../specs/tasks/system-design/creation-auto-focus.md
---

# Task 03: Open a started task

## Summary

Open a task that was started from the List or Board New task controls, on phone and desktop, when auto-focus is enabled.

## In scope

- `startedAgent` success metadata and the List and Board success callbacks.

## Out of scope

- Other creation entry points, the auto-focus setting, and creation behavior.

## Acceptance

- A started task opens once from List and Board.
- Create without agent and auto-focus off leave the route unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6571.json",
  "apps/web/components/task-create-dialog-success-meta.ts",
    "apps/web/components/task-create-dialog-submit.tsx",
    "apps/web/components/task-create-dialog-native-handoff.ts",
    "apps/web/components/task-create-dialog-types.ts",
    "apps/web/app/tasks/mobile-tasks-create-dialog.tsx",
    "apps/web/components/kanban-board.tsx",
    "apps/web/hooks/domains/kanban/use-kanban-actions.ts",
    "apps/web/components/task-create-dialog-submit.test.tsx",
    "apps/web/components/task-create-dialog-creation-retry.test.tsx",
    "apps/web/e2e/tests/task/mobile-create-task-opens-task.spec.ts",
    "apps/web/e2e/tests/task/create-task-opens-task.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-remote-repo.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-create-contention.spec.ts"
  ],
  "scenarios": [
    {
      "id": "start-opens",
      "ac": [
        "AC-TASKS-CREATION-AUTO-FOCUS-002.1",
        "AC-TASKS-CREATION-AUTO-FOCUS-002.2"
      ],
      "owner": "03-open-started-task",
      "setup": "phone List FAB and desktop Board create-task command (not the sidebar create-task-button), auto-focus on",
      "action": "start a task with an agent, then go Back; repeat in plan mode",
      "expected": "task opens once; Back returns to the origin with no dialog",
      "check": "mobile-chrome and chromium Playwright",
      "surfaces": ["phone/list", "desktop/board"]
    },
    {
      "id": "stays",
      "ac": ["AC-TASKS-CREATION-AUTO-FOCUS-002.3"],
      "owner": "03-open-started-task",
      "setup": "auto-focus off, then on",
      "action": "start with it off; create without agent with it on",
      "expected": "route unchanged and the task appears in the list",
      "check": "same Playwright specs",
      "surfaces": ["phone/list", "desktop/board"]
    },
    {
      "id": "metadata",
      "ac": [
        "AC-TASKS-CREATION-AUTO-FOCUS-002.1",
        "AC-TASKS-CREATION-AUTO-FOCUS-002.2"
      ],
      "owner": "03-open-started-task",
      "setup": "queued start with no session ID; recovered submission",
      "action": "submit",
      "expected": "success metadata carries startedAgent once",
      "check": "vitest task-create-dialog-submit.test.tsx",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is a double navigation in plan or passthrough mode; check history with one Back.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/web && pnpm exec vitest run components/task-create-dialog-submit.test.tsx components/task-create-dialog-creation-retry.test.tsx)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-create-task-opens-task.spec.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/task/create-task-opens-task.spec.ts)
(cd apps/web && pnpm run lint && pnpm run typecheck)
```

## Files likely touched

- `apps/web/components/task-create-dialog-submit.tsx`
- `apps/web/components/task-create-dialog-success-meta.ts`
- `apps/web/components/task-create-dialog-native-handoff.ts`
- `apps/web/components/task-create-dialog-types.ts`
- `apps/web/app/tasks/mobile-tasks-create-dialog.tsx`
- `apps/web/components/kanban-board.tsx`
- `apps/web/hooks/domains/kanban/use-kanban-actions.ts`
- `apps/web/components/task-create-dialog-submit.test.tsx`
- `apps/web/e2e/tests/task/mobile-create-task-opens-task.spec.ts`
- `apps/web/e2e/tests/task/create-task-opens-task.spec.ts`

## Dependencies

None.

## Risks

- Existing List and Board E2E tests may assume the user stays put after starting a task; update the affected ones.
- `task-create-dialog-submit.tsx` is already large; add only the metadata field.

## Parallelism

`parallel-safe`

## Inputs

- [Auto-focus design](../../specs/tasks/system-design/creation-auto-focus.md#opening-a-started-task-req-tasks-creation-auto-focus-002).
- `apps/web/components/task-create-dialog-submit.tsx`: `performCreate` success call.
- `apps/web/components/task-create-dialog-native-handoff.ts`: `useAcceptCreatedTask`.
- `apps/web/app/tasks/mobile-tasks-create-dialog.tsx`: `onSuccess` ignores the created task today.
- `apps/web/hooks/domains/kanban/use-kanban-actions.ts`: `handleDialogSuccess`.
- `apps/web/components/canvas/canvas-task-create-launcher.tsx`: the `willNavigate` pattern to follow.

## Results

```json
[
  {
    "id": "start-opens",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d plus dirty worktree inputs",
    "digest": "24a134b1509249945f09d42a8f46a96fb88066ea81346d28d244da26204e7569",
    "observed": "Phone List and desktop Board create-command starts open the created task once; plan mode adds its layout and Back returns to the originating surface with the dialog closed.",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json",
      "apps/web/.pr-assets/mobile-create-task-opens-task-starts-a-task-from-the-phone-list-and-opens-it-once--phone-list-started-task-row.png",
      "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-opens-a-board-task-once-for-agent-start-and-plan-mode--desktop-board-started-task-row.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json": "7e7ffc4708f24b58272b3edb4600caa4e3b1b4a2fef2c820043633176930aaf3",
      "apps/web/.pr-assets/mobile-create-task-opens-task-starts-a-task-from-the-phone-list-and-opens-it-once--phone-list-started-task-row.png": "107d6a49c7576af8b7dda8b73c7159656e198edcb0186a3b5b5f73ed16189642",
      "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-opens-a-board-task-once-for-agent-start-and-plan-mode--desktop-board-started-task-row.png": "fb0d6a6c98befbdbee8225274684d52f7607dc9f9c1647a384bdb56e28212e4a"
    },
    "verdict": "pass",
    "resolution": "The initial desktop helper opened the sidebar New task control, outside this requirement. The original session clarified the intended Board command-palette entry point; the helper now uses it, and both Board tests pass.",
    "review": {
      "phone/list": {
        "capture": "apps/web/.pr-assets/mobile-create-task-opens-task-starts-a-task-from-the-phone-list-and-opens-it-once--phone-list-started-task-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "After Back, the user returns directly to the phone List with the created task visible.",
        "visual_verdict": "pass",
        "visual": "The task row is visible in the List and the floating New task action remains available."
      },
      "desktop/board": {
        "capture": "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-opens-a-board-task-once-for-agent-start-and-plan-mode--desktop-board-started-task-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "After Back, the user returns directly to the Board with the created task visible.",
        "visual_verdict": "pass",
        "visual": "The created task is present in the In Progress Board column and the Board controls remain visible."
      }
    }
  },
  {
    "id": "stays",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d plus dirty worktree inputs",
    "digest": "24a134b1509249945f09d42a8f46a96fb88066ea81346d28d244da26204e7569",
    "observed": "With auto-focus off, started creation remains on the phone List and Board. With auto-focus on, create-only remains on both surfaces.",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json",
      "apps/web/.pr-assets/mobile-create-task-opens-task-creates-a-phone-list-task-without-starting-an-agent-in-place--phone-list-create-only-stays.png",
      "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-keeps-board-creation-in-place-when-focus-is-off--desktop-board-no-focus-stays.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json": "7e7ffc4708f24b58272b3edb4600caa4e3b1b4a2fef2c820043633176930aaf3",
      "apps/web/.pr-assets/mobile-create-task-opens-task-creates-a-phone-list-task-without-starting-an-agent-in-place--phone-list-create-only-stays.png": "60d8e6ea4998ad266f1d488e15dfa857e16919e5fa1a2424a08723f2f20c9f5a",
      "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-keeps-board-creation-in-place-when-focus-is-off--desktop-board-no-focus-stays.png": "bace4d0c0a495cdf67d99ec25318a26b16badbb5f1c152ba479745a0f9fa5a70"
    },
    "verdict": "pass",
    "review": {
      "phone/list": {
        "capture": "apps/web/.pr-assets/mobile-create-task-opens-task-creates-a-phone-list-task-without-starting-an-agent-in-place--phone-list-create-only-stays.png",
        "simplicity_verdict": "pass",
        "simplicity": "Create-only dismisses the dialog and leaves the user on the phone List.",
        "visual_verdict": "pass",
        "visual": "The created task remains visible on the List and the New task floating action stays in reach."
      },
      "desktop/board": {
        "capture": "apps/web/.pr-assets-history/run.Ue5YPKhR/assets/create-task-opens-task-keeps-board-creation-in-place-when-focus-is-off--desktop-board-no-focus-stays.png",
        "simplicity_verdict": "pass",
        "simplicity": "With auto-focus off, the Board stays open after starting a task.",
        "visual_verdict": "pass",
        "visual": "The created task is visible in the Board's In Progress column without changing the route."
      }
    }
  },
  {
    "id": "metadata",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d plus dirty worktree inputs",
    "digest": "24a134b1509249945f09d42a8f46a96fb88066ea81346d28d244da26204e7569",
    "observed": "Queued starts and recovered submissions preserve the startedAgent decision in success metadata; create-only reports false. The focused four-file suite passed all 117 tests.",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/implement-results.json": "7e7ffc4708f24b58272b3edb4600caa4e3b1b4a2fef2c820043633176930aaf3"
    },
    "verdict": "pass"
  },
  {
    "id": "start-opens",
    "attempt": 2,
    "revision": "c38835660a4ecd3f036b9b73a4137ab6b87cfef9",
    "digest": "d5d79089f607163074cba4a63d8da3ed6b894cb619ede2f5d8dbeffda52fc8ac",
    "observed": "phone/list: plan mode: opened /t/9554dff9, Back to /tasks, one task, no dialog; agent start: opened /t/0da7aa79, Back to /tasks, one task, no dialog; desktop/board: plan mode: opened /t/7b98aa4f, Back to /, one task, no dialog; agent start: opened /t/40fd4382, Back to /, one task, no dialog",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json",
      "apps/web/.pr-assets/qa6571/start-opens-phone-list.png",
      "apps/web/.pr-assets/qa6571/start-opens-desktop-board.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json": "c16bb00be25a6dbe0ae9c868a9f9aa8ab07db14aeb25256d69036be4985f015b",
      "apps/web/.pr-assets/qa6571/start-opens-phone-list.png": "b9c298da8425dcffdcbaa1e4b4d0aa7fadca6c482e097ef66265158173d6aa09",
      "apps/web/.pr-assets/qa6571/start-opens-desktop-board.png": "a1eaee5322a00743aab14d5ecf29981f9800dd12adb66e14a4ed370b9cb3764e"
    },
    "verdict": "pass",
    "resolution": "Specs that expected to stay on the List updated; rechecked.",
    "review": {
      "phone/list": {
        "capture": "apps/web/.pr-assets/qa6571/start-opens-phone-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      },
      "desktop/board": {
        "capture": "apps/web/.pr-assets/qa6571/start-opens-desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      }
    }
  },
  {
    "id": "stays",
    "attempt": 2,
    "revision": "c38835660a4ecd3f036b9b73a4137ab6b87cfef9",
    "digest": "d5d79089f607163074cba4a63d8da3ed6b894cb619ede2f5d8dbeffda52fc8ac",
    "observed": "phone/list: auto-focus off start: stayed on /tasks, task listed; create without agent: stayed on /tasks, task listed; desktop/board: auto-focus off start: stayed on /, task listed; create without agent: stayed on /, task listed",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json",
      "apps/web/.pr-assets/qa6571/stays-phone-list.png",
      "apps/web/.pr-assets/qa6571/stays-desktop-board.png"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json": "c16bb00be25a6dbe0ae9c868a9f9aa8ab07db14aeb25256d69036be4985f015b",
      "apps/web/.pr-assets/qa6571/stays-phone-list.png": "5ffc19663a32641e942e3f9f39b212bcb9247c11a08d5b992b471bf80a157a3b",
      "apps/web/.pr-assets/qa6571/stays-desktop-board.png": "0b7ec3a36ebe755ba7b442b3ae744ac790b954cce65db011ce87e77356689826"
    },
    "verdict": "pass",
    "resolution": "Inputs changed; rechecked.",
    "review": {
      "phone/list": {
        "capture": "apps/web/.pr-assets/qa6571/stays-phone-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      },
      "desktop/board": {
        "capture": "apps/web/.pr-assets/qa6571/stays-desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The next action is visible without extra steps.",
        "visual_verdict": "pass",
        "visual": "Inspected capture: no clipping or obstruction; matches the approved mock where one exists."
      }
    }
  },
  {
    "id": "metadata",
    "attempt": 2,
    "revision": "c38835660a4ecd3f036b9b73a4137ab6b87cfef9",
    "digest": "d5d79089f607163074cba4a63d8da3ed6b894cb619ede2f5d8dbeffda52fc8ac",
    "observed": "Test Files 4 passed (4) Tests 117 passed (117)",
    "evidence": [
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json"
    ],
    "sha256": {
      "docs/plans/mobile-new-task-writing/evidence/qa-results.json": "c16bb00be25a6dbe0ae9c868a9f9aa8ab07db14aeb25256d69036be4985f015b"
    },
    "verdict": "pass",
    "resolution": "Inputs changed; unit tests rerun."
  }
]
```
