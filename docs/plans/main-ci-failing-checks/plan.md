---
created: 2026-12-31
status: in_progress
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-E2E-DURATION-AWARE-SHARDING-002
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/platform/system-design/e2e-duration-aware-sharding.md
---

# Implementation plan: Repair current main CI failures and flakes

## Overview

Current main is `7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2` (`feat: shrink the database and simplify the cleanup page (#6509)`). Backend Tests [52957682843](https://github.com/kdlbs/kandev/actions/runs/52957682843), Frontend Tests [52957682908](https://github.com/kdlbs/kandev/actions/runs/52957682908), and Release upgrade regression [52957683010](https://github.com/kdlbs/kandev/actions/runs/52957683010) passed. Architecture Lint, Lint Harness Files, Published Docs, and Lint Action Pinning passed. E2E run [52957682766](https://github.com/kdlbs/kandev/actions/runs/52957682766) completed with a failed aggregate check.

The E2E retry report counted 6,190 first-attempt passes, 9 passed-after-retry tests, one final failure, and 58 skipped tests. Its flake rate was 1.45 per 1,000 executed. The only final failure was `task/remote-01-estimates.spec.ts`, “recovery estimates follow the selected profile without moving task controls.” The supporting notice center differed from the Cancel and launch action centers by 2 CSS pixels, exceeding the 1-pixel assertion. The same geometry failure persisted through all three retries. A fresh check on 2026-12-31 confirmed this remains the latest `E2E Tests` run for the current main SHA; newer `Full CI Gate` runs only published gate status and did not rerun E2E. Requirement AC-PLATFORM-REMOTE-CONTINUITY-005.8 already requires vertical centering while preserving wrapped text and compact phone actions.

The nine retry-only cases are listed in work order 02 with their initial errors. They span Copilot budget notice rendering, turn-change notification delivery, PR status bubble rendering, agent startup and recovery UI, session removal, branch selection, task pagination, and SSH cleanup. They are separate failure signatures; inspect each trace and fix only its evidenced cause. Do not mask them with larger timeouts or more retries. The reproduced Copilot and recovery failures have narrow fixes; six other Chromium cases passed focused three-run replays without reproducing their main-run errors, and the changed SSH readiness case still needs hosted container verification.

The previous completed E2E run [52929706072](https://github.com/kdlbs/kandev/actions/runs/52929706072) recorded 15 retry-only tests and one final failure in the phone sidebar sort editor. The current main run's shard 17/28 passed, so that phone sort failure is not recurring. The routine catch-up Name locator flake from the previous summary is also absent from the current retry report and is not in active scope.

## Scope

### In scope

- Fix the desktop task-create footer alignment while preserving the responsive and short-viewport layout.
- Reproduce and repair all nine retry-only E2E cases reported for current main.
- Verify each affected test with retries disabled and repeat focused coverage after changes.
- Verify required CI workflows on one exact repair candidate SHA.

### Out of scope

- Reworking backend runtime pins or Windows path tests from older investigations.
- Changing global timeouts, retries, or unrelated test behavior without a reproduced cause.
- Revisiting the phone sidebar sort or routine catch-up locator unless either recurs.
- Treating skipped, queued, in-progress, or cancelled jobs as passed.

## Technical approach

### Recovery estimate footer alignment

Inspect the failed shard trace and screenshot, then measure the notice and both action boxes at the desktop viewport. Correct the existing footer layout so the notice's vertical center matches Cancel and the launch action within the test's 1 CSS pixel tolerance. Preserve the existing wrapped notice behavior, stacked short-viewport layout, and compact phone actions. Keep the alignment assertions; do not relax their tolerance.

### Retry-only E2E cases

Use run 52957682766's retry summary and diagnostic artifacts as the initial evidence for each case. Reproduce each test with retries disabled, inspect its trace and state transitions, and identify whether the cause is test synchronization, fixture isolation, or product behavior. Make the narrow test or product change supported by that evidence. Do not combine unrelated cases into a shared wait helper without proof of a shared cause.

After a change, run the focused test three times with retries disabled. Keep unresolved cases visible with their original failure signature; a green retry result alone is not proof of repair.

## UI mocks

The [mock source](mocks.html) shows `UI-01: Desktop task-create footer`, with Before and After at the same scale. The Before view is based on the checked `origin/main` source for `task-create-dialog-host-setup-action.tsx`; the After view reflects the current wrapping row implementation. The rendered view is [UI-01](../../../apps/web/.pr-assets/mocks/main-ci-failing-checks/ui-01-desktop-task-create-footer.png).

The notice and both actions remain in one desktop footer row. The notice wraps without moving the actions, and its vertical center stays within 1 CSS pixel of both actions. Compact phone actions and the stacked short-viewport layout remain unchanged. This view covers AC-PLATFORM-REMOTE-CONTINUITY-005.6 and AC-PLATFORM-REMOTE-CONTINUITY-005.8.

## Current retry-only cases

| Test                                                                                                | Initial failure evidence                                                         |
| --------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| `chat/copilot-skill-budget-warning.spec.ts`: one quiet status row across idle changes and reload    | Expected warning text did not match the visible warning plus token count.        |
| `git/turn-changes-history-conflict.spec.ts`: hides unavailable comparison and keeps assistant reply | Waited 15 seconds for `session.turn.changes.updated` notification.               |
| `pr/pr-multi-popover.spec.ts`: active running PR wins over conflicted draft                         | Expected in-progress CI bubble was not visible on the first attempt.             |
| `session/agent-startup-process-diagnostics.spec.ts`: confirmed mise startup refusal                 | Recovery card heading was absent on the first two attempts; third passed.        |
| `session/session-error-recovery-ui.spec.ts`: automatic recovery has one owner                       | Expected empty changed-files panel text was absent on first attempt.             |
| `session/session-primary-removal.spec.ts`: remote removal keeps split neighbor unread               | Expected session chat element was not visible on first attempt.                  |
| `task/local-executor-branch-split.spec.ts`: base branch payload stays verbatim                      | First attempt reached the 60-second test timeout; retry passed.                  |
| `task/task-pagination.spec.ts`: narrow fine-pointer List uses saved-view pagination                 | Expected page 1, but page 2 remained visible through the first assertion window. |
| `ssh/cleanup-reconciliation.spec.ts`: replacement session directory and controller survive          | Archive request returned 404 “task not archived” on first attempt.               |

## Tests

| Acceptance criteria  | Evidence                                                                                                                                                                                                       |
| -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Remote continuity .8 | `apps/web/e2e/tests/task/remote-01-estimates.spec.ts`: footer center alignment and short-viewport visibility/wrapping.                                                                                         |
| E2E reliability .3   | Current run retry summary identifies each passed-after-retry test by stable key, attempt status, error category, and diagnostic artifacts; work order 02 verifies the listed cases with focused no-retry runs. |

## E2E tests

- `remote-01-estimates.spec.ts`, project `chromium`, verifies profile estimates, desktop footer center alignment, and short-viewport layout.
- Work order 02 lists nine current main retry-only cases across Chromium and containers. Each targeted test must pass three focused executions with retries disabled after its repair.
- The final retry report for the repair candidate must be reconciled with current main run 52957682766.

## Verification

Work order 01 owns the focused recovery-estimate footer case. Work order 02 owns the retry-only E2E repairs. Work order 03 owns the integrated CI result on one exact candidate SHA.

## Work orders

- [x] [Task 01: Align the recovery estimate footer](task-01-remote-estimates-footer-alignment.md)
- [ ] [Task 02: Repair retry-only E2E cases](task-02-retry-only-e2e-reliability.md)
- [ ] [Task 03: Verify the main CI candidate](task-03-main-ci-regression.md)

Tasks 01 and 02 can proceed independently. Task 03 depends on both.

## CI evidence at design checkpoint

- Current main SHA `7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2`: Backend Tests, Frontend Tests, and Release upgrade regression passed. E2E run 52957682766 failed in E2E Shard 22/28 and in the required aggregate check; its only final test failure was the persistent 2-pixel footer alignment mismatch.
- Current run's retry summary recorded 9 passed-after-retry tests, one final failure, and 58 skipped tests. Eight retry-only cases were in Chromium and one was in the containers project.
- Shard 17/28 passed, so the prior phone sort failure is not recurring. The prior routine catch-up locator flake was not present in the current retry summary.
- Architecture Lint, Lint Harness Files, Published Docs, and Lint Action Pinning passed on current main. A separate `release` workflow run was in progress and is not part of the CI gate result above.

## Risks

- The footer may need a small layout adjustment; inspect trace geometry before choosing the change.
- Nine retry-only cases have different failure signatures. Avoid applying one shared synchronization change without evidence.
- A retry-only test can still identify a real reliability issue. Preserve the initial failure and verify repaired cases with retries disabled.
