---
created: 2026-12-31
status: implemented
requirements:
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003
  - REQ-UI-PERSISTENT-STATUS-MOTION-001
  - REQ-UI-MOBILE-TASK-NAVIGATION-002
  - REQ-UI-MOBILE-TASK-NAVIGATION-003
  - REQ-UI-MOBILE-TASK-NAVIGATION-004
  - REQ-UI-MOBILE-TASK-NAVIGATION-005
  - REQ-TASKS-CREATE-RECOVERY-001
system_design:
  - ../../specs/ui/system-design/task-agent-tab-reconciliation.md
  - ../../specs/ui/system-design/persistent-status-motion.md
  - ../../specs/ui/system-design/phone-task-feedback.md
  - ../../specs/tasks/system-design/task-create-recovery.md
legacy_specs: []
---

# Implementation Plan: Mobile UX fixes

## Overview

Fix the phone problems found in QA, the reported session focus first. Orders run
one at a time. Order 07 follows order 01; the others are independent.

## Scope

### In scope

- Per-device session memory with a last-active fallback, phone running and ready states, Back dismissal,
  board position after creation, creation error reasons, tap targets, compact actions and tidier phone chrome.

### Out of scope

- The unresponsive X on the creation dialog and the background flash. Both are
  reported on iPhone Safari and were not reproduced in Chromium emulation. They
  need a recording or an iOS reproduction before a fix is designed.
- Cross-device session sync and desktop indicator changes.
- Changes that also alter desktop: setup log content and strike-through, task
  state icon colors, and the single changed file shown beside its heading.

## Technical approach

Each work order names its files and design. No schema changes. Order 07 adds one
read-only field to the session summary.

## UI mocks

[mocks.html](mocks.html). Before states come from current phone screenshots.

- `ui-01` header and session row (001.6, 004.1).
- `ui-02` board after Start task (003.1).
- `ui-03` creation dialog reason and refusal (004.2, CREATE-RECOVERY-001.16).
- `ui-04` Back with a drawer open (002.1).
- `ui-05` compact actions (005.1).
- `ui-06` step navigator and headers (005.2 to 005.4).

## Tests

Listed per work order.

## E2E tests

Each work order names its `mobile-chrome` spec.

## Work orders

- [x] [Task 01: Remember the last focused session per device](task-01-session-memory.md)
- [x] [Task 07: Open the most recently active session](task-07-last-active-fallback.md)
- [x] [Task 02: Animate running and label ready sessions on phone](task-02-running-and-ready.md)
- [x] [Task 03: Back closes the open phone overlay](task-03-back-closes-overlays.md)
- [x] [Task 04: Show the new task on the phone board](task-04-board-follows-new-task.md)
- [x] [Task 05: Explain refused and disabled task creation](task-05-creation-errors.md)
- [x] [Task 06: Widen tiny phone tap areas](task-06-tap-targets.md)
- [x] [Task 08: Draw phone actions at compact size](task-08-compact-actions.md)
- [x] [Task 09: Tidy phone headers and toolbars](task-09-tidy-phone-chrome.md)

## Verification results

- Focused web Vitest run: 7 files, 79 tests passed. The added entry-session test also passed separately (4 tests).
- Targeted backend tests passed for session activity, boot selection, task creation rejection, and the task-create handler.
- `pnpm run typecheck`, `pnpm run i18n:pseudo && pnpm run i18n:check`, `make build-backend build-web-e2e`, and the final `pnpm run build:e2e` passed.
- Mobile Chrome E2E passed for remembered sessions in a same-context new tab, no-saved-choice board and direct-URL entry, Back dismissal, board follow-after-create, disabled creation reasons, compact tap targets, phone action geometry, and compact phone chrome. The tablet-boundary regression case passed in the final focused run.
- One combined E2E batch had a backend process exit before the multiline clarification test began; that test passed when rerun alone. The PostgreSQL session-summary test was skipped because `KANDEV_TEST_POSTGRES_DSN` was unset.
- Screenshots inspected at 320px and 393px in light and dark mode are saved under `apps/web/.pr-assets/mobile-ux-fixes/`.

## Risks

- Back dismissal touches shared history handling and is the riskiest order.
- QA used emulated Pixel 5 Chromium. iOS Safari behavior is unverified.
