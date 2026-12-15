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

Attempt 1 removed archive progress/success/toast wiring and refreshed unit, desktop, mobile and spec checks. Independent review found that rejected phone picker archive/delete actions had no visible or accessible error.

Attempt 2 correction:

- Added a localized visible `role="alert"` error inside the open phone picker and phone Tasks list for rejected archive/delete operations, clearing on retry start or dismissal; closed-picker rejection uses the existing page error toast. Dirty-worktree delete skips the generic notice to avoid duplicate feedback.
- Changed Vitest suites: 10 files, 98 tests passed; focused removal suites: 3 files, 49 tests passed. `typecheck`, `i18n:check` and `lint` passed.
- Production E2E web build passed. Full desktop suite: 13 passed; full mobile suite: 11 passed. Targeted HTTP 409 archive/delete suites: desktop 5 passed, mobile 4 passed (including visible alert proof and successful retry). Bulk-select suite: 11 passed.
- `list-docs.py validate` (498 decisions, 2305 specifications) and `lint-spec-files.py --all` passed.

Evidence, hashes and per-scenario results live in [task 01 Results](task-01-quiet-archive.md#results) and under `~/.cache/kdev-control/runs/quiet-task-archive/`.
