---
created: 2026-12-04
status: complete
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001
system_design:
  - ../../specs/integrations/system-design/github-pr-check-results.md
  - ../../specs/integrations/system-design/github-workflow-attention.md
legacy_specs: []
---

# Stabilize GitHub PR check indicators

## Overview

The sidebar and focused task will use one display status for the current PR head.
First reconcile the check status. Then preserve verified workflow attention when a
refresh lacks the PR association. The integration owns these provider contracts.

## Confirmed defect

The investigation of [PR #5734](https://github.com/kdlbs/kandev/pull/5734)
used head `de61f141233b3e1b682f6b31460c556d5426b195`. GitHub returned a
`FAILURE` rollup. Its check contexts showed running jobs, one cancellation,
and zero failed jobs. The hover refresh returned `pending` from the selected
checks. Both paths wrote `checks_state`. The next poll made the icon red again.

The same PR had a jobless [Claude Code run](https://github.com/kdlbs/kandev/actions/runs/47418527394)
with `action_required`. The batched check-suite read linked the run to the PR.
REST reported an empty PR association and the base repository as the source.
The feedback reducer treated that shape as a clear result.

A temporary Go test used the real batch apply and feedback writers on one head.
It reproduced `failure/action_required`, `pending/none`, then
`failure/action_required`. The target behavior follows the cancellation,
failure, and unavailable-evidence requirements.

## Scope

### In scope

- Derive the task display state from check evidence for the current PR head.
- Share the display state across compact task rows, the topbar, and the composer.
- Keep the verified workflow warning when REST cannot determine its association.
- Cover a genuine failure, a new head, and the blocked merge case.

### Out of scope

- Changes to GitHub approval, repair, merge, or branch protection policy.
- New polling schedules, full background job scans, or a new database column.
- PR disclosure layout and interaction changes.

## Technical approach

The [check results design](../../specs/integrations/system-design/github-pr-check-results.md#display-reconciliation)
uses GitHub's zero-node context counts in the existing batch. A complete
observation of running checks and zero failures yields `pending` for display.
The existing `check_summary` JSON carries the head and the display state.
The merge path continues to require its provider and policy evidence.

The [workflow attention design](../../specs/integrations/system-design/github-workflow-attention.md#incomplete-pr-association-in-rest)
represents the ambiguous REST result as unavailable. The same-head resolver
keeps the warning with its existing last-known indication. A complete observation
can clear it.

| Transport | Evidence used for display | Fallback |
| --- | --- | --- |
| GitHub.com GraphQL watch or explicit sync | Valid same-head check and status context counts | Provider rollup when counts are incomplete |
| GitHub REST feedback and status | Selected checks and the cached Actions read | Existing unavailable or empty checks handling |
| GitHub Enterprise GraphQL | Existing rollup query | Existing Enterprise and REST paths |
| Legacy stored task PR | Existing `checks_state` until new evidence arrives | Existing task status projection |

## ASCII UI preview

### UI-01 Desktop task status

The fixture has one passing check, one running check, and one cancelled check.
Open the task and hover over the composer status. The amber check indicator
persists after the disclosure closes and the equivalent background refresh lands.

```text
Sidebar     Task with PR #42   [amber CI]
Composer                      [amber CI]
  Hover                      #42       [Open PR]
                             Workflow needs attention
                             Passed              1
                             In progress         1
```

### UI-02 Phone task status

The existing phone composer opens the PR drawer on tap. Use
`PRStatusChipDrawer` as the mobile exemplar. The GitHub action stays in the
header and the details use the existing scroll region.

```text
Composer                     [amber CI]
  Tap                        #42       [Open PR]
                             Workflow needs attention
                             Passed              1
                             In progress         1
```

The warning applies once the workflow observation arrives. The first work order
checks color and progress. The second checks that an ambiguous REST read keeps
the warning.

## Tests

| Behavior | Targeted evidence |
| --- | --- |
| Provider rollup disagrees with complete counters and running checks | `TestBatchedPRDisplayCheckObservation` and `TestTaskPRDisplayChecksAcrossRefresh` in `internal/github` |
| True failures, incomplete evidence, a new head, and legacy storage | Batch and reconciliation cases in `internal/github` |
| Live and rebuilt task summaries agree | `TestPullRequestDisplayChecksProjection` in `internal/task/statussummary` |
| Display progress or success cannot enable merge while the provider reports failure | Extend `TestCIAutomationReadyToMerge` and the PR icon readiness tests |
| Ambiguous workflow read, recovery, and a new head | `TestTaskPRWorkflowAttentionAcrossRefresh` in `internal/github` |

## E2E tests

Use the isolated GitHub fixture and the real task views. Add the same-head
refresh scenario to `pr-ci-bubble.spec.ts` in `chromium` and
`mobile-pr-ci-bubble.spec.ts` in `mobile-chrome`. Cover the initial indicator,
the detailed read, and a later same-head update. These cases cover
`AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.7` and `002.8`.

## Work orders

1. [Reconcile displayed check status](task-01-reconcile-displayed-check-status.md)
2. [Preserve verified workflow attention](task-02-preserve-workflow-attention.md)

## Verification results

Implementation completed on 2026-12-05.

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/task/statussummary ./internal/backendapp ./internal/orchestrator -count=1)`: passed.
- `(cd apps/backend && golangci-lint run ./internal/github ./internal/task/statussummary ./internal/backendapp ./internal/orchestrator)`: 0 issues.
- `(cd apps && pnpm --filter @kandev/web exec vitest run components/github/pr-ci-popover.test.ts components/github/pr-ci-popover.checks.test.tsx components/github/pr-task-icon.display-accessibility.test.ts components/github/pr-task-icon.display.test.ts components/github/pr-task-icon.test.ts components/github/pr-ci-state.test.ts components/github/pr-task-status-summary.test.ts components/github/pr-status-chip.ci-state.test.tsx)`: passed.
- `(cd apps/web && pnpm run typecheck)`: passed.
- `(CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/pr/pr-ci-bubble.spec.ts -- --grep 'PR check indicator stays stable' --retries=0)`: passed.
- `(CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/pr/mobile-pr-ci-bubble.spec.ts -- --grep 'PR check indicator stays stable' --retries=0)`: passed.
- `(python3 scripts/list-docs.py validate)`: passed.
- `(python3 scripts/lint-spec-files.py --all)`: passed.
- `(git diff --check)`: passed.

## Risks

- GraphQL counts lack job identity. A failure context can belong to a superseded
  execution. Use the zero-failure rule only when the counters prove it.
- The new counter query is verified on GitHub.com. The Enterprise query keeps
  its current fields and fallback.
- Commit, workspace, host, and credential changes can invalidate evidence.
  The existing status fences and the current-head validation cover those changes.
