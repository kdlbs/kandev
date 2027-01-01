---
created: 2027-01-01
status: implemented
requirements:
  - REQ-PLATFORM-RESOURCES-003
  - REQ-PLATFORM-RESOURCES-004
system_design:
  - ../../specs/platform/system-design/session-resources.md
legacy_specs: []
---

# Implementation Plan: Readable process commands

## Overview

Command rows in the session popover and the Task Manager spend their width on folders. Show the program and short paths, and rank the process tree by subtree CPU. One frontend work order covers both, because the two surfaces share the formatter.

## Scope

### In scope

- Command display in the session popover and the Processes tree.
- Sibling order in the Processes tree.

### Out of scope

Backend command masking and length caps, the Tasks and Performance tabs, and which processes the popover picks. Publication is deferred to the assigned PR step.

## Technical approach

- New `apps/web/components/system-metrics/process-command.ts`: `displayProcessCommand(process)` returns `{ program, args, full }`. It replaces `splitProcessCommand` in `task-manager-inspect.tsx`.
- `session-resource-details.tsx`: `ProcessRow` renders program and dimmed arguments. The table's minimum width uses the displayed length.
- `task-manager-model.ts`: `orderProcessTree` compares subtree totals.

## UI mocks

Before is based on the user's screenshots and current source. Sample arguments are invented. The mock source is not committed.

- `ui-01`: popover command rows, desktop (AC-PLATFORM-RESOURCES-003.3).
- `ui-02`: Processes tree, desktop (AC-PLATFORM-RESOURCES-004.3).

The program comes first and is not dimmed. Arguments follow, dimmed, and clip at the end. Column order and controls do not change. Phone uses the same row composition, narrower.

## Tests

- `process-command.test.ts`: program naming, path shortening, URLs, fallback (003.3, 004.3).
- `task-manager.test.tsx`: subtree ordering and cycle safety (004.3).

## E2E tests

Update the command assertions in `apps/web/e2e/tests/task/session-resources.spec.ts` (`chromium`) and run `mobile-session-resources.spec.ts` (`mobile-chrome`).

## Work orders

- [x] [Task 01: Readable commands and CPU order](task-01-command-display.md)

## Verification results

Unit tests, typecheck, lint and desktop and phone E2E specs passed. See the work order results.

## Risks

- Rows can change order between samples as CPU moves. Sibling order already does this today.
- Splitting on whitespace misreads executable paths that contain spaces. The title keeps the full command.
