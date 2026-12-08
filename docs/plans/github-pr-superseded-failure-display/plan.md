---
created: 2026-12-08
status: completed
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
  - REQ-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001
system_design:
  - ../../specs/integrations/system-design/github-pr-check-results.md
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
  - ../../specs/integrations/system-design/github-pr-status-disclosure.md
legacy_specs: []
---

# Fix Plan: Superseded CI Failures Flip PR Status Red

## Defect

The sidebar, topbar, and composer PR indicators show a red failure bubble for a
PR whose current checks pass. Hovering the composer chip runs a detailed refresh
and turns them green. On the next background poll or reload they turn red again.
The PR disclosure then clips the Squash and merge button at the bottom.

Reproduction (live, PR #5786, head `3e475cb2`): GitHub reports three
`UI screenshots` runs from the same workflow in separate check suites. Two
failed at 18:14 and the latest (18:15) passed. The persisted row has
`checks_state=failure` and `check_summary.display = {state: failure}` stamped by the
batch poller, while the hover popover's selected checks show 66/66 passed.

## Root cause

Two writers produce competing `check_summary.display` observations for the same
head, and the newer timestamp always wins (`chooseCheckDisplayObservation`):

- Full status and feedback (`client_helpers.go`, `selectCurrentPRChecks`)
  exclude superseded workflow executions and yield `success`.
- The batched poller (`convertBatchedCheckDisplay` ->
  `displayCheckStateFromRollupCounts`) sees only per-state counters. The two
  superseded failures still count, so it yields `failure` and overwrites the
  selected observation on each poll.

The merge button is hidden while the PR displays red (`canAttemptPRMerge` ->
`hasExplicitPRChecksPassed`). The popover fixes its height at opening. When the
hover refresh turns the PR green during an opening, the button appears below
the fold of the scroll body.

## Requirements and design

- Violates `AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6` (task status must
  exclude the same superseded executions as feedback), and
  `AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.11`, `.12`, `.13` (consistent,
  reload-stable classification; an obsolete bubble must not return).
- Amends `AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.4`: an available merge
  action stays fully visible in a fixed row.
- System design:
  [Superseded failures in batch counters](../../specs/integrations/system-design/github-pr-check-results.md#superseded-failures-in-batch-counters),
  [Stable frame and scroll ownership](../../specs/integrations/system-design/github-pr-status-disclosure.md#stable-frame-and-scroll-ownership).

## Correction

1. Each display observation records `source` and `failure_records`. A rollup
   failure covered by a settled same-head selected observation never replaces
   it. Only a positive counter-derived rollup count can be covered; a detailed
   failure always wins, and a failure without counters is persisted without
   escalation.
2. An uncovered rollup failure on a watched PR escalates to the existing full
   status read before it is persisted. Escalation is bounded per cycle and
   throttled per watch, head, and failure count: a completed read holds for one
   hour and keeps its selected display when the same count returns, while a
   failed read retries after the freshness window. If it fails, the rollup
   failure is persisted, as now.
3. The popover renders `PRMergeButton` in a fixed action row outside the
   scroll body.

Unchanged: provider `checks_state`, merge and auto-fix eligibility, GitHub
Enterprise (no counters), frontend CI classification.

## Work orders

| # | Work order | Depends on |
| --- | --- | --- |
| 01 | [Selected failure evidence and coverage](task-01-selected-failure-evidence.md) | — |
| 02 | [Batched failure escalation](task-02-batched-failure-escalation.md) | 01 |
| 03 | [Pinned merge action in PR disclosure](task-03-pinned-merge-action.md) | — |

Sequential by default. 03 is independent of the backend work.

## UI preview

```text
Before (opened red, refresh turns green)    After
+--------------------------------------+    +--------------------------------------+
| #5786 fix(settings)...   [Open PR]   |    | #5786 fix(settings)...   [Open PR]   |
|--------------------------------------|    |--------------------------------------|
| Pass rate               66/66 (100%) |    | Pass rate               66/66 (100%) |
| ==================================== |    | ==================================== |
| Passed                            66 |    | Passed                            66 |
| Awaiting review                    0 |    | Awaiting review                    0 |
| Automation        None enabled    v  |    | Automation        None enabled    v  |
| [====== Squash and merge ======]     |    |--------------------------------------|
|  ^ cut off by scroll body            |    | [======= Squash and merge =======]   |
|                updated just now      |    |                updated just now      |
+--------------------------------------+    +--------------------------------------+
Phone drawer: same order. Fixed action row above the footer, 44px target.
```

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/github/ -run 'CheckDisplay|CheckSummary|SelectedFailure|BatchedFailureEscalation|BatchedBudget' -count=1
bash scripts/lint-go-changed <changed-go-files>
cd apps && pnpm --filter @kandev/web exec playwright test e2e/tests/pr/pr-status-popover-stability.spec.ts e2e/tests/pr/mobile-pr-ci-chip.spec.ts
cd apps/web && pnpm run typecheck && pnpm run lint
```

## Risks and exclusions

- The escalation adds REST reads only for uncovered failures with a known
  count. Coverage converges after one selected read per head and failure count;
  a completed read is held for one hour.
- A rollup failure without counters is persisted without a read, so it cannot
  erase a selected failure or escalate repeatedly.
- An overflowing PR (above the per-cycle cap) shows rollup failure until a
  later cycle or hover, which is the current behavior.
- `checks_total`/`checks_passing` drift between batch and selected paths is
  out of scope.
