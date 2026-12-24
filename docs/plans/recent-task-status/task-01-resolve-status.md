---
id: "01-resolve-status"
title: "Resolve current recent task status"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-RECENT-STATUS-001
acceptance_criteria:
  - AC-TASKS-RECENT-STATUS-001.1
  - AC-TASKS-RECENT-STATUS-001.2
  - AC-TASKS-RECENT-STATUS-001.3
system_design:
  - ../../specs/tasks/system-design/recent-task-status.md
---

# Task 01. Resolve current recent task status

## Summary

Resolve each recent row from current task state and the compact session
summary. Read missing status when the switcher opens and apply newer live
status while the switcher remains open.

## In scope

- Status resolution, scoped refresh, and compatibility with stored visits.
- Focused model and refresh tests. Browser coverage for shortcut and touch
  entry.

## Out of scope

Session lifecycle, task subscriptions beyond the existing workspace feed,
and changes to the layout or shortcuts.

## Acceptance

- A compact update clears a stale Running badge for a task the user left.
- Status survives a delayed older response without reverting. An uncovered
  row loads current status or omits its badge if its read fails.
- The row stays selectable while status loads. The shortcut and phone
  command flow show the same current badge.

## ASCII UI preview

**UI-01. Recent task row after a turn finishes**

```text
Fix import
[Turn Finished] [Repository]
```

The status badge is absent during an unverified read or after a failed read
without valid status. Desktop and phone use the same stacked row. See the
[full preview](plan.md#ascii-ui-preview). Covers
`AC-TASKS-RECENT-STATUS-001.1` through `.3`.

## Verification

Run the following commands from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/task/recent-task-switcher lib/recent-tasks.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --project chromium -- recent-task-switcher.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome -- mobile-recent-task-status.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Use the ordinary browser entry points. Arm the relevant task GET or summary
event wait before the action. Record the failing regression before changing
production code. Run the E2E commands in order within the configured limits.

## Files likely touched

- `apps/web/components/task/recent-task-switcher-model.ts` and its model test.
- `apps/web/components/task/recent-task-switcher-hooks.ts` and a focused
  refresh hook and test in the same directory if required by file size.
- `apps/web/components/task/recent-task-switcher.tsx` and
  `apps/web/lib/recent-tasks.ts`.
- `apps/web/e2e/tests/task/recent-task-switcher.spec.ts` and
  `apps/web/e2e/tests/task/mobile-recent-task-status.spec.ts`.

## Dependencies

None.

## Risks

Task timestamps and summary revisions advance independently. A later HTTP
response can contain older runtime data. Match it by task and compare
revisions before rendering it. A workspace change or dialog close can occur
before the response arrives.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/recent-task-status.md)
- [System design](../../specs/tasks/system-design/recent-task-status.md)
- `apps/web/components/task/mobile/session-task-switcher-sheet-item.ts`
  for summary-based status resolution.
- `apps/web/e2e/tests/layout/mobile-navigation-hierarchy.spec.ts`
  for touch navigation.

## Results

- The two model regressions reproduced stale Running before the fix.
- The focused Vitest run passed 32 tests across four files. Coverage includes
  stale local history, a newer live summary after cache eviction, cancellation
  on close, and rows added while the switcher is open.
- Web typecheck, scoped Oxlint, specification lint, and documentation coverage
  passed.
- The Chromium switcher suite passed all five tests. The Mobile Chrome
  command flow passed. Both new browser tests failed on the old build with
  Running where the completed task should show Done.
- The desktop test uses controlled compact WebSocket updates to check the
  open menu and the selected row. The real task read supplies its initial
  completed status.
- Browser runs used the managed runner and its strict WebSocket checks with
  a temporary preflight for the artifacts these tests use. The unrelated Send
  Now fixture build exceeded both the 8 GB and 10 GB systemd limits. The
  temporary preflight files were removed. All browser runs used the 8 GB
  limit.
