---
id: "01-workflow-status"
title: "Align workflow status and approval details"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.5
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.7
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.11
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.12
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.7
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.9
system_design:
  - ../../specs/integrations/system-design/github-workflow-attention.md
---

# Align workflow status and approval details

## Summary

Keep one approval reason and color through the initial compact render,
feedback refresh, full PR hydration and reload. Preserve separate checks.

## In scope

- Extend the existing Go refresh fixture with GraphQL attempt zero followed
  by ambiguous REST attempt one on a fork review comment. Demonstrate the
  downgrade first. Reconcile verified evidence for storage and returned
  feedback, including a cache hit. Exercise a later attempt and a new head.
- Match the full status priority in compact rebuilds and events. Use the
  same current-head case for web and Go. Check aggregate siblings, draft,
  queue, failure, conflict, definitive clear and generic attention.
- Clarify what approval enables in the existing workflow notice. Use
  i18next for all locales and generate Traditional Chinese and pseudo.

## Out of scope

Check deduplication, approval actions, automation eligibility, cache TTLs,
additional GitHub reads and ring sizes.

## Acceptance

1. Confirmed approval survives the first-attempt refresh in the response
   and stored PR. Unverified runs, reruns and definitive clears stay independent.
2. One pending reviewer and passing CI produce matching yellow locks in
   both controls while held. Clearing the hold restores the blue review wait.
3. Desktop and phone details explain the held workflow, retain the link
   and passing results, and make no unsupported merge claim.

## ASCII UI preview

[UI-01. Approval with passing checks](plan.md#ascii-ui-preview), workflow 001.11–12 and 003.9.

```text
Sidebar [yellow PR lock]    Top bar [yellow PR lock  #5831]
Desktop popover             Phone PR chip -> drawer
  Claude Code                 Claude Code
  Approval lets it run.       Approval lets it run.
  View workflow on GitHub     View workflow on GitHub
  Checks passed               Checks passed
```

Text is illustrative. Keep the existing separate check and review sections.

## Verification

Run from the root. Extend the existing held review-event browser case with
a successful check and pending reviewer. Assert before hover, then after
refresh and reload. Use the mobile touch-indicators case for the drawer.

```bash
pnpm --dir apps install --frozen-lockfile
go test -C apps/backend -trimpath ./internal/github -run 'WorkflowAttention|WorkflowSuites|GetPRFeedbackForWorkspace|ForkCIApproval'
go test -C apps/backend -trimpath ./internal/task/statussummary -run 'PullRequestAggregateState|CIState|WorkflowApproval'
pnpm --dir apps/web exec vitest run --retry=0 components/github/pr-workflow-attention.test.ts components/github/pr-workflow-attention-icon.test.ts components/github/pr-workflow-attention-summary.test.ts components/github/pr-workflow-attention-chip.test.tsx components/github/pr-task-icon.workflow-approval.test.tsx components/github/pr-task-icon.compact-ci.test.tsx
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web e2e:run --host --project chromium tests/pr/pr-review-event-approval.spec.ts -- --retries=0
pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/pr/mobile-pr-sidebar-automation-indicators.spec.ts -- --retries=0
```

## Files likely touched

- Under `apps/backend/internal/github/`, `workflow_attention.go`,
  `service_pr.go`, `service_pr_feedback_sync.go`, `workflow_attention_unassociated_test.go`
  and `service_pr_feedback_sync_test.go`.
- Under `apps/backend/internal/task/statussummary/`, `projector_pr.go`,
  `projector_pr_precedence_test.go` and `projector_ci_state_test.go`.
- Under `apps/web/`, `components/github/pr-workflow-attention-notice.tsx`,
  `src/locales/*/github.json` and the relevant tests listed above.

## Dependencies

None. Execute sequentially.

## Inputs and risks

Use the workflow design sections on incomplete REST association and
presentation. The existing equal-attempt fixture misses the unknown attempt.
An unconditional match on run ID could mislabel a rerun. Keep the existing
head, scope and ordering guards. Do not mutate shared feedback objects.

## Results

Completed on 2026-12-13.

- `mergeAmbiguousWorkflowAttention` preserves a verified reason when the stored
  GraphQL attempt 0 meets the ambiguous REST first attempt for the same run and
  head; later attempts and new heads keep their own evidence.
- The feedback persist path resolves ambiguous runs against all scoped same-head
  task PR rows, returns an immutable resolved copy only when evidence agrees,
  and leaves cache hits write-free.
- Compact status uses the effective current-head display check state and maps
  approval or generic workflow attention to `pending` after lifecycle, queue,
  draft, failure, and conflict. Clearing the hold restores the review wait.
- The workflow notice and task-row disclosures explain that approval lets the
  workflow run, with localized copy in every shipped locale.

Verification passed: focused and full `internal/github` and
`internal/task/statussummary` Go tests; 298 affected Vitest tests; Chromium
approval and combined-badge Playwright tests; the phone drawer test; typecheck,
lint, and `i18n:check`.
