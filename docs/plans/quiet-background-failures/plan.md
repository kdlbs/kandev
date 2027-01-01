---
created: 2026-12-31
status: implemented
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-001
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/system-page/system-design/database-maintenance-progress.md
legacy_specs: []
---

# Implementation Plan: Quiet Background Failures

## Overview

The composer chip stops reporting failures that the agent handles itself. The
failures stay in history with neutral styling. Orders 01 and 02 change the
background-work chip and history independently; 01 is first because it removes
the misleading "1 failed" chip that opens an empty popover. Order 03 stabilizes
an existing mobile drawer test after a CI race; it does not change product
behavior or the existing acceptance criteria.

## Scope

### In scope

1. Remove the failed count from the chip for background jobs and agents.
2. Keep failed jobs in history, shown neutrally with their exit code.
3. Leave indicators for a failed session, permission or question unchanged.
4. Keep the result of a command wait in the chip and its popover.

### Out of scope

- Backend changes: what is recorded, its state and its retention.
- Deciding which commands count as background jobs.
- Agent rows in chat, the Agents list and agent details.
- Failed rows inside the command-wait popover, which keep their current icon.
- Publication is deferred to the assigned PR step.

## Decisions

- 2026-12-31, user decision (relayed by the reviewer): keep the mock source out
  of PR #6554. The previous plan linked and declared `mocks.html` as an input;
  the current plan keeps the `UI-01: Composer chip` and
  `UI-02: Background job history` names and their written view descriptions,
  without committing the source. This affects scenarios
  `failed-work-leaves-chip`, `wait-result-stays`, and `neutral-exit-history`
  for AC-AGENTS-SUBAGENT-NAVIGATION-001.6, 001.7, and
  AC-AGENTS-BACKGROUND-WORK-005.12. Repeat plan validation and the implementation
  handoff; the reviewer will refresh captures and approval for the new identity.
- 2027-01-01, user decision (relayed by the reviewer): include the CI-only
  mobile shrink-drawer test fix in PR #6554. Full CI run `53050992998` failed
  the drawer touch-target assertion; the same assertion failed once and passed
  on retry in run `53057319145`, and shard 22 passed on main in run
  `53047881315`. The feature's production changes do not use the database
  shrink drawer, so this is an intermittent viewport-entry race in the test.
  The test now waits for the drawer to be fully in view before measuring it.
  Product behavior and the existing acceptance criteria do not change.

## Technical approach

All paths are under `apps/web/components/task/chat/background-work/`.

**Cause.** `countRecentFailures` in `activity-summary.ts` counts every failed
job, but `summarizeBackgroundWork` in `command-wait-summary.ts` returns only
running jobs when there is no command wait. The chip can therefore say
"1 failed" while its popover has no rows.

**Chip (order 01).** In `activity-summary.ts`, delete `countRecentFailures`, its
time helpers, `failedWaitOutcomeIsCovered`, the `failed` segment kind and the
`failed` field. `summarizeBackgroundWork` already returns the wait result as its
label, so it needs no new state. Export `outcomeLabel` and use it in the existing
empty-segment fallback, which would otherwise show "0 background" for a wait
that covers only a failed subagent. In `background-work-chip.tsx`, delete the
failure icon branches.

**History (order 02).** `workloadStateBadgeVariant` returns `outline` for
`failed`. `WorkloadCard` shows `task:backgroundExitStatus` for a failed job with
a nonzero exit code. Details keep both badges. No new translation is needed.

**Mobile test (order 03).** The database shrink confirmation test waits for the
drawer to be fully in the viewport before reading geometry and checking touch
targets. The existing assertions remain unchanged.

This is the simplest sufficient approach: it removes a rule and reuses existing
labels. Listing failures in the popover would keep an alert for normal retries.

## UI views

`UI-01: Composer chip` shows no chip when only failures remain and the standard
activity icon for a wait result. `UI-02: Background job history` shows one
neutral badge per history row and separate state and exit-code badges in
details. The phone uses the same chip, rows and badges, so it has no separate
composition.

- A chip is absent when only failures remain. A command wait result uses the
  standard activity icon (AC-AGENTS-SUBAGENT-NAVIGATION-001.6 and 001.7).
- History rows use one neutral badge. Details keep the state and exit code as
  separate badges (AC-AGENTS-BACKGROUND-WORK-005.12).

Required structure: no chip when only failures remain; the standard activity
icon for a wait result; one neutral badge per history row; state and exit code
as two badges in details. Other details are illustrative.

## Tests

| Criterion                           | Evidence                                                                                                                                   |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| AC-AGENTS-SUBAGENT-NAVIGATION-001.6 | `activity-summary.test.ts`: replace "recent failures"; `background-work-combined.test.tsx`: failed work hides the chip and adds no segment |
| AC-AGENTS-SUBAGENT-NAVIGATION-001.7 | `activity-summary.test.ts`: "combined command wait labels", including a wait that covers only a subagent                                   |
| AC-AGENTS-BACKGROUND-WORK-005.12    | `background-work-panel.test.tsx`: row label with and without an exit code, neutral badge, both badges in details                           |

Item 3 needs no new test. The change does not touch those indicators, and the
command-wait journey already checks that a question stays visible.

## E2E tests

Existing journeys are updated. No new spec file is needed.

| Flow                                                            | Criterion | File under `apps/web/e2e/tests/`                                                              | Project           |
| --------------------------------------------------------------- | --------- | --------------------------------------------------------------------------------------------- | ----------------- |
| A Copilot shell exits 3 and the chip leaves                     | 001.6     | `session/copilot-background-shell.spec.ts`, `session/mobile-copilot-background-shell.spec.ts` | desktop and phone |
| A failed agent stays in chat and the Agents list without a chip | 001.6     | `chat/subagent-navigation.spec.ts`, `chat/mobile-subagent-navigation.spec.ts`                 | desktop and phone |
| A wait keeps "1 failed", then clears                            | 001.7     | `task/opencode-background-work.spec.ts`, `task/mobile-opencode-background-work.spec.ts`       | desktop and phone |
| History shows "Exit 2" after reload                             | 005.12    | `task/omp-background-work.spec.ts`, `task/mobile-opencode-background-work.spec.ts`            | desktop and phone |
| The database shrink confirmation checks a settled mobile drawer | 002.2     | `system/mobile-database-maintenance-progress.spec.ts`                                         | mobile-chrome     |

## Work orders

- [x] [Task 01: Show only running work in the chip](task-01-running-only-chip.md)
- [x] [Task 02: Show failed jobs neutrally in history](task-02-neutral-history.md)
- [x] [Task 03: Wait for the mobile shrink drawer to enter view](task-03-mobile-drawer-settlement.md)

## Verification results

The background work unit tests passed (14 files, 179 tests). Managed browser
journeys passed on desktop (9 tests) and phone (6 tests). They cover the failed
Copilot shell, a popover that is open when the job fails, a failed agent, the
command-wait result, and the failed history row and details. The command-wait
and history journeys also passed in the dark theme. Web typecheck, changed-file
formatting and lint, i18n checks and specification validation passed. The
CI-only mobile shrink-drawer test passed six times with retries disabled after
waiting for full viewport visibility before the existing geometry assertions.
Full CI has not yet run on the updated PR head.

## Risks

- Removing the count could also remove the result of a command wait. Order 01
  covers this with unit tests and the command-wait journey.
- A chip that leaves while its popover is open must return focus to the composer.
  Existing behavior handles this, and order 01 checks it.
- The [subagent navigation plan](../subagent-navigation/plan.md) recorded the
  failed count as delivered. Its orders stay as history; this package replaces
  that criterion.
