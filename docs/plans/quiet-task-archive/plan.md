---
created: 2026-12-15
status: done
requirements:
  - REQ-TASKS-REMOVAL-NAVIGATION-002
  - REQ-TASKS-REMOVAL-NAVIGATION-004
system_design:
  - ../../specs/tasks/system-design/removal-navigation.md
legacy_specs: []
---

# Implementation Plan: Quiet task archive and deletion

## Overview

Let users keep working while archives finish. The pending row and updated
list already communicate progress and completion.

## Scope

Cover single, rapid and bulk task archives and deletions, including the desktop Tasks page.
Preserve confirmation, navigation, failure feedback and accessibility.

## Technical approach

Remove the loading toast in the shared action, remove the shared archive and delete
success notifier and remove the listing's independent success message.
Keep the toast provider unchanged.

### Review of adjacent notifications

Preserve retained-file and pending cleanup notices because a removed row
does not show workspace state. Leave ordinary unarchive success unchanged. Unarchive can warn that a branch is
missing, and partial failures identify work left to retry. Preserve these
messages. No global notification policy or backend change is needed.

## ASCII UI preview

### Archive or delete in an active view

```text
Desktop sidebar     | Work area       Phone Tasks drawer
  (o) Design        | Review            (o) Design
      Review        |                         Review
```

For AC-TASKS-REMOVAL-NAVIGATION-002.4, 004.1 and 004.2, (o) represents the existing
disabled, dimmed row with spinner. Names and spacing are illustrative.
On success only Review remains here. Neither state adds a toast. On failure
Design becomes available again if still active and the existing error appears.
Check both surfaces in the deferred sidebar scenarios.

## Tests

Exercise promise settlement, cancellation, mixed batches and delete feedback.

## E2E tests

Hold archive and delete responses on desktop and phone. Observe toast activity throughout
the operation and verify row state, navigation and recovery.

## Work orders

- [x] [01 Quiet task archive and deletion](task-01-quiet-archive.md) (wave 1, no dependencies)

## Verification results

Implemented and verified on 2026-12-15 against base `be4b7e352d4f` with uncommitted changes in the workspace checkout.

Attempt 1 removed archive progress/success/toast wiring and refreshed unit, desktop, mobile and spec checks. Independent review found rejected phone picker archive/delete had no visible or accessible error; attempt 2 added the inline role=alert picker feedback and retry clearing.

Attempt 3 fixup (PR review/CI findings):

- `cd apps/web && pnpm exec vitest run hooks/use-task-actions.test.ts hooks/use-task-removal.test.ts hooks/use-sidebar-multi-select.test.ts` -> 49 passed.
- `cd apps/web && pnpm exec vitest run components/task/mobile/session-task-switcher-sheet-archive-actions.test.ts lib/tasks/task-removal-error.test.ts hooks/use-task-menu-actions.test.ts app/threads/threads-page-archive.test.tsx hooks/use-task-actions.test.ts hooks/use-task-removal.test.ts hooks/use-sidebar-multi-select.test.ts hooks/use-task-removal-coordinator.test.ts app/tasks/tasks-page-client.archive.test.tsx app/tasks/tasks-page-client.delete.test.tsx` -> 98 passed.
- `cd apps/web && pnpm exec vitest run hooks/use-task-actions.test.ts hooks/use-task-removal.test.ts hooks/use-sidebar-multi-select.test.ts components/task/mobile/session-task-switcher-sheet.test.tsx app/tasks/mobile-tasks-page-client.test.tsx` -> 64 passed.
- `cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm run lint` -> passed.
- `cd apps && pnpm --filter @kandev/web build:e2e` -> passed.
- `cd apps/web && pnpm e2e:run --host --no-build tests/task/sidebar-immediate-archive.spec.ts tests/task/threads-task-actions.spec.ts tests/task/sidebar-immediate-delete.spec.ts` -> 13 desktop passed.
- `cd apps/web && pnpm e2e:run --host --no-build tests/task/sidebar-immediate-archive.spec.ts tests/task/sidebar-immediate-delete.spec.ts` -> 5 targeted HTTP 409 desktop passed.
- `cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/task/mobile-sidebar-immediate-archive.spec.ts tests/task/mobile-threads-task-actions.spec.ts tests/task/mobile-sidebar-immediate-delete.spec.ts` -> 13 mobile passed (including late-failure-after-navigation archive/delete).
- `cd apps/web && pnpm e2e:run --host --no-build tests/task/sidebar-multi-select.spec.ts` -> 11 passed.
- `python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all` -> 498 decisions and 2305 specifications validated; all specification files passed.

Fixup changes: unmount-safe surfaceOpenRef fallback to toast for late failures after navigation, inline-collapsed alert moved outside hidden Tasks body, scoped toast assertions, rapid-test ordering fix, corrected public pending-spinner guidance, and complete Verification commands.

Evidence, hashes and per-scenario results live in [task 01 Results](task-01-quiet-archive.md#results) and under `~/.cache/kdev-control/runs/quiet-task-archive/`.
