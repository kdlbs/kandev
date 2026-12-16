---
created: 2026-12-12
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
system_design:
  - ../../specs/integrations/system-design/github-workflow-attention.md
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
legacy_specs: []
---

# Consistent GitHub PR indicators and combined CI badges

## Overview

For PR #5831 the compact summary stored `awaiting_review` and
`approval_required` together. The top bar prioritized the workflow. Replaying
the provider responses for run 48849048254 also reproduced a lock changing
to a triangle on refresh. Fix the two status decisions first, then improve
visibility of running checks in the shared glyph.

## Scope

Follow the existing [workflow attention](../../specs/integrations/requirements/github-workflow-attention.md)
and [CI bubble](../../specs/integrations/requirements/github-pr-ci-bubble.md)
contracts. Integrations owns how GitHub evidence becomes a task indicator.
Keep existing check counting, merge and automation rules, requests, navigation,
GitLab and provider configuration unchanged. Reuse existing JSON storage and add one optional compact display flag.

## Technical approach

Reconcile same-run evidence in `internal/github/workflow_attention.go`
and the feedback fetch path. Align `pullRequestAggregateState` in
`internal/task/statussummary/projector_pr.go` with `getPRStatusColor`.
Use the existing pending color and explicit CI state. Explain approval
in `PRWorkflowAttentionNotice`. Derive the optional `corner_has_progress` flag from the PR selected for the corner. Keep spinner geometry local to
`PRStatusGlyph` and its GitHub label spacing.

| GitHub input | Evidence | Display | Proof |
| --- | --- | --- | --- |
| GraphQL poll | Fork review suite, zero jobs, attempt unknown | Verified lock | Suite fixture |
| REST refresh | Same head and run, no association, first attempt | Keep verified reason | Feedback replay |
| REST ambiguity | No prior confirmation or distinct attempt | Generic warning | Rerun case |
| Either transport | Unavailable or definitive clear | Existing stale or clear behavior | Lifecycle cases |

## ASCII UI preview

### UI-01. Approval with passing checks

```text
Reported    Sidebar [blue PR !]     Top bar [yellow PR lock  #5831]
Proposed    Sidebar [yellow PR lock]         [yellow PR lock  #5831]

Desktop hover or focus              Phone PR chip -> drawer
  Claude Code                         Claude Code
  Awaiting maintainer approval        Awaiting maintainer approval
  Approval lets this workflow run.    Approval lets this workflow run.
  View workflow on GitHub             View workflow on GitHub
  Checks passed                       Checks passed
  Review requested                    Review requested
```

The same approval reason survives reload and refresh. A clear leaves a blue
review wait. Keep existing task-row summaries and the detailed workflow link
in the popover and chip drawer. Copy is illustrative and localized.
Covers workflow 001.11, 001.12 and 003.9 in the review-event and phone tests.

### UI-02. Running checks

```text
Before            PR o        PR (x)     6px closed ring
Sidebar           PR C        PR (X)     PR (!)     PR (lock)
Top bar         [ PR C  #5830 ]    [ PR (!)  2 PRs  v ]
Phone picker      PR (lock) -> existing drawer -> Running + awaiting approval
```

C is the earlier 8px open amber spinner. Parentheses represent a 12px
open arc around one fixed symbol in the same upper-right corner. Use a
red triangle for conflicts, a red cross for failure, an amber lock for
approval and an amber triangle for other workflow attention. Only the
arc rotates. Keep all other reasons in the existing disclosure. Preserve
button height, touch targets, scrolling and focus return. Spacing is
illustrative. Covers bubble 001.22–25 in the desktop and phone cases.

## Tests

- Workflow 001.11. Extend `TestTaskPRWorkflowAttentionAcrossRefresh` in
  `workflow_attention_unassociated_test.go` and the cached feedback test in
  `service_pr_feedback_sync_test.go` through the real reconciliation path.
- Workflow 003.9. Extend `TestPullRequestAggregateStatePrecedence` in
  `projector_pr_precedence_test.go` and `TestCIStateEventRebuildParity`
  in `projector_ci_state_test.go`. Compare with the full web renderer.
- Bubble 001.24–25. Extend `TestCIStateEventRebuildParity` and
  `TestCIStateProjectionAggregatesOpenPRsAndPrioritizes` in
  `projector_ci_state_test.go`. Mirror the cases in `pr-ci-state.test.ts`
  and `lib/task-pr-info.test.ts`. Check independent clears and distinct PRs.
- Workflow 001.12 and bubble 001.22–25 need rendered evidence below.

## E2E tests

Under `apps/web/e2e/tests/pr/`, extend Chromium's
`pr-review-event-approval.spec.ts` and mobile-chrome's
`mobile-pr-sidebar-automation-indicators.spec.ts` for UI-01.
For UI-02 extend the existing mixed CI transitions in Chromium's
`pr-ci-bubble.spec.ts` and mobile-chrome's `mobile-pr-ci-bubble.spec.ts`,
plus Chromium's `pr-multi-popover.spec.ts` for the count and arrow.

## Work orders

- [x] [01. Align workflow status and approval details](task-01-workflow-status.md)
- [x] [02. Combine CI progress and status symbols](task-02-progress-rings.md)

## Risks

A cached ambiguous response can undo a correct stored reason. A larger
halo can overlap a count even if the ring looks complete. Verify both
against the existing refresh and browser fixtures.

## Verification results

Implementation completed on 2026-12-13.

Code-only review remediation also landed: per-row feedback sync now uses the
unmodified ambiguous observation; conflict compact color matches full data;
explicit-empty selected checks no longer read as ready; the chip selects the
conflict center and progress together, including the independent conflict flag;
compact progress rows reconcile by PR identity and supersede stale outcomes; and
loading entry-status glyphs reserve the same halo clearance as hydrated ones.
A follow-up review moved the combined halo 5px beyond the top-bar glyph and
6px beyond the task glyph so it clears the PR glyph's right branch, with
matching 14px top-bar and 15px row/chip gaps. Geometry assertions now measure
the branch plus its stroke against the halo.

Provider reconciliation now carries a verified approval reason from GraphQL
attempt 0 to the ambiguous REST first attempt, and the feedback path returns a
resolved copy only when same-head evidence agrees. Compact aggregate status
uses the effective current-head check display state and maps approval or other
workflow attention to the existing pending color after failure and conflict.
Approval details explain that approval lets the workflow run in the desktop
tooltip, phone drawer, and PR popovers.

The shared corner now renders the restored 8px open spinner for progress alone
and a 12px open arc around a stationary 7px center symbol for combined states.
`corner_has_progress` is projected from the selected conflict or CI PR and its
current head only. Top-bar spacing reserves the halo overhang, and compact,
hydrated, reloaded, phone-picker, and multi-PR surfaces use the same winner.

Verification passed:

- `go test -C apps/backend -trimpath ./internal/github -count=1`
- `go test -C apps/backend -trimpath ./internal/task/statussummary -count=1`
- `go test -C apps/backend -trimpath ./internal/github -run 'WorkflowAttention|WorkflowSuites|GetPRFeedbackForWorkspace|ForkCIApproval' -count=1`
- `go test -C apps/backend -trimpath ./internal/task/statussummary -run 'PullRequestAggregateState|CIState|WorkflowApproval' -count=1`
- Changed-file Go lint: 0 issues.
- Web Vitest: 298 tests across 18 affected files; the full web suite passed
  33,896 tests (4 skipped).
- `pnpm --dir apps/web run typecheck`, `pnpm --dir apps/web run lint`, and
  `pnpm --dir apps/web run i18n:check` passed.
- Playwright Chromium: 20 tests passed across `pr-ci-bubble.spec.ts`,
  `pr-multi-popover.spec.ts`, and `pr-review-event-approval.spec.ts`.
- Playwright mobile-chrome: 9 tests passed across `mobile-pr-ci-bubble.spec.ts`
  and `mobile-pr-sidebar-automation-indicators.spec.ts`.
- `git diff --check` passed.
