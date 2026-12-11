---
id: 02-approve-review-event-holds
title: Approve review-event holds on fork PRs
status: done
wave: 2
depends_on:
  - 01-approve-observed-held-runs
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.2
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.5
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.1
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.7
system_design:
  - ../../specs/integrations/system-design/github-fork-ci-auto-approval.md
  - ../../specs/integrations/system-design/github-workflow-attention.md
---

# Task 02. Approve review-event holds on fork PRs

## Summary

Classify jobless held `pull_request_review` and `pull_request_review_comment`
fork runs as `approval_required`, and let the task 01 approval path verify and
approve them. PR review replies then stop leaving "Workflow needs attention"
and an auto-merge blocker behind.

## In scope

- Define one event set (`pull_request`, `pull_request_review`,
  `pull_request_review_comment`) in `workflow_attention.go`. Use it in the
  shared gate predicate from task 01, which both the classifier and
  `workflowSuiteNeedsJobCount` in `graphql_workflow_suites.go` call. The
  existing `workflowEventPullRequestReview` constant actually holds
  `pull_request_review_comment`; rename it to match.
- The fork-source requirement (`isForkWorkflowRun`) stays. Real REST
  review-event payloads report the base repository, so they stay ambiguous
  there. Check-suite conversions carry the fork identity and qualify.
- In `verifyForkCIRunOwnership`, add a review-event branch:
  - The source is the base or fork repository
    (`workflowRunSourceMatchesPRRepository`).
  - Head SHA and branch equal the fresh PR's.
  - Any association it carries is this PR.
  - `verifyUnassociatedForkRun` maps it to exactly this PR.
  - `pull_request` runs keep the existing rules.

## Out of scope

- REST collector ambiguity handling and `.github/workflows/claude.yml`.
- New UI. The existing notice renders "Awaiting maintainer approval".

## Acceptance

1. A monitored-phase observation of a jobless held review-comment suite on a
   fork PR stores reason `approval_required`. The observation state is
   `approval_required` when it is the only held run.
2. With the workflow opt-in, that run is re-read by ID and approved once. A
   review-event run with a base-repository source that the fork-branch listing
   does not map uniquely to this PR records `ambiguous` and is not approved.
3. The desktop PR popover shows "Awaiting maintainer approval" for that run.

## Regression tests (write first, confirm they fail)

- `graphql_workflow_suites_test.go`: a review-comment suite with
  `action_required` and 0 jobs converts to an `approval_required` run, and its
  job count is requested. Today it is `action_required` with no job request.
- `workflow_attention_test.go`: a REST review-event run with a base-repository
  source and no association stays `action_required` (guard).
- `service_fork_ci_approval_review_event_test.go` (new): approves a
  base-sourced review-event run that maps uniquely, and rejects it as
  `ambiguous` when the listing maps it to two PRs or is incomplete.
- E2E `apps/web/e2e/tests/pr/pr-review-event-approval.spec.ts` (new; the
  existing badge spec is near its size limit): seed a fork PR with a jobless
  `pull_request_review_comment` run that has fork source and PR association.
  Assert the popover's `pr-workflow-attention` shows "Awaiting maintainer
  approval".

## Files likely touched

- `apps/backend/internal/github/workflow_attention.go`
- `apps/backend/internal/github/graphql_workflow_suites.go`
- `apps/backend/internal/github/service_fork_ci_approval.go`
- Tests listed above.

## Dependencies and risks

- Depends on task 01's by-ID candidate path. The old listing-based builder
  never matches base-sourced, unassociated review-event runs.
- GitHub may reject approval for review-event runs. Then the run records
  `rejected` or `permission` and manual approval stays available. Live
  confirmation needs explicit user approval (see the plan).

## Verification

```bash
go test -C apps/backend -trimpath ./internal/github/ -run 'ForkCI|WorkflowAttention|WorkflowSuite|ReviewEvent' -count=1
bash scripts/lint-go-changed $(git diff --name-only origin/main -- 'apps/backend/*.go')
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/pr/pr-review-event-approval.spec.ts
```

## Results

Implemented.

- Added the `pull_request`, `pull_request_review`, and
  `pull_request_review_comment` gate event set. The classifier and the
  check-suite job-count selection share `isForkApprovalGate`; the fork-source
  requirement stays on both.
- Review-event ownership accepts a base or fork source, requires the current
  PR head branch and SHA, and maps an unassociated run through the complete
  fork-branch listing. REST base-sourced unassociated runs still classify as
  generic workflow attention.
- Added approval-path regressions for a unique base-sourced review-event run
  and for ambiguous or incomplete fork-branch listings, plus the desktop
  popover E2E spec.

Verification passed:

```bash
go test -C apps/backend -trimpath ./internal/github/ -run 'ForkCI|WorkflowAttention|WorkflowSuite|ReviewEvent' -count=1
go test -C apps/backend -trimpath ./internal/github/ -count=1
bash scripts/lint-go-changed <changed go files>
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/pr/pr-review-event-approval.spec.ts
```

The E2E spec seeded a fork PR with a jobless held `pull_request_review_comment`
run and asserted the desktop popover shows "Awaiting maintainer approval".

### Review fixup

- Review-event runs that carry a PR association still require the complete
  fork-branch listing; a matching association alone is not ownership evidence.
- Feedback recorded before the by-ID read named an attempt (attempt 0) is
  cleared by the first successful approval for the same run and head, while
  feedback for other runs or newer attempts is preserved.
- A later cancellation or deferral is returned as the loop's stop reason instead
  of an earlier hold failure.
- Sibling workflow-phase rows carry the claim-lookup workspace ID.
- The step-2 design text now lists the review-event gate suites, and the
  requirement/design lifecycle statuses match the implemented plan.

Post-fixup verification: targeted and full `./internal/github` tests pass,
`lint-go-changed` reports 0 issues, spec validation/lint pass, and the Chromium
E2E spec passes with a causal `github.task_pr.sync` wait.
