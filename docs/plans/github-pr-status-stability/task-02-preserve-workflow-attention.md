---
id: "02-preserve-workflow-attention"
title: "Preserve verified workflow attention"
status: done
wave: 2
depends_on:
  - "01-reconcile-displayed-check-status"
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.5
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.6
  - AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.7
system_design:
  - ../../specs/integrations/system-design/github-workflow-attention.md
---

# Preserve verified workflow attention

## Summary

Handle the REST response with an unassociated review-comment workflow as
inconclusive. Keep the existing last-known workflow warning when prior evidence
verified that PR head.

## In scope

- Detect the current unassociated `pull_request_review_comment` candidate.
- Reuse workflow ordering and the existing unknown-evidence resolver.
- Verify the replay with the batch and REST write paths on one head.

## Out of scope

- Approval eligibility, workflow mutations, and new provider requests.

## Acceptance

- `TestTaskPRWorkflowAttentionAcrossRefresh` first reproduces the banner
  clearing. With the fix, the batch and feedback updates keep the verified run
  visible as workflow attention for the same head.
- A matching successful collection or head change clears the old reason.
  An unassociated observation without prior evidence yields generic workflow
  attention.
- A run on an unrelated head or branch does not retain the warning. A verified
  approval gate or independent check failure keeps its current classification.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run '^(TestTaskPRWorkflowAttentionAcrossRefresh|TestTaskPRDisplayChecksAcrossRefresh|TestWorkflowAttention_.*|TestWorkflowPhase_GraphQLRunAssociationCoversNonPullRequestEvents|TestPRStatusAndFeedbackShareOneCachedWorkflowSnapshot)$')
pnpm --dir apps --filter @kandev/web exec vitest run components/github/pr-task-icon.workflow-approval.test.tsx
```

## Files likely touched

- `apps/backend/internal/github/workflow_attention.go`
- `apps/backend/internal/github/workflow_attention_test.go`
- `apps/backend/internal/github/service_pr_feedback_sync_test.go`

## Dependencies

[Reconcile displayed check status](task-01-reconcile-displayed-check-status.md)
provides the display state for the combined replay.

## Risks

An unassociated run can share a commit with more than one PR. Require verified
association for a positive reason.

## Parallelism

`sequential`

## Inputs

- [Workflow attention requirements](../../specs/integrations/requirements/github-workflow-attention.md)
- [Incomplete PR association in REST](../../specs/integrations/system-design/github-workflow-attention.md#incomplete-pr-association-in-rest)
- Existing unit and service workflow fixtures.

## Results

Implemented on 2026-12-05.

- The REST classifier now treats a current, unassociated
  `pull_request_review_comment` run with `action_required` and a base or head
  repository source as generic workflow attention when its head SHA and branch
  match the PR. The storage resolver reconciles that run by identity and keeps
  its previously verified reason, while independently matched runs stay
  current.
- Existing run ordering decides which execution is current, so a newer success
  supersedes the candidate. A matched positive observation keeps priority, a
  run attributed to another PR cannot supersede the ambiguous candidate, and an
  unrelated head, branch, or repository cannot retain the warning.
- A complete observation clears the runs it covers, and a new head starts
  without prior positive evidence.
- `TestWorkflowAttention_UnassociatedReviewCommentIsGenericAttention`,
  `TestWorkflowAttention_AssociatedReviewCommentKeepsPositiveEvidence`,
  `TestResolveTaskPRWorkflowAttentionKeepsAmbiguousAndClearsOtherRun`,
  `TestTaskPRWorkflowAttentionAcrossRefresh`, and
  `TestTaskPRWorkflowAttentionMixedFeedbackPersists` cover ambiguity, mixed
  positives, clearance of a different run, the feedback writer, head changes,
  and the no-prior-evidence case.
- Verification passed:
  `(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run '^(TestTaskPRWorkflowAttentionAcrossRefresh|TestTaskPRDisplayChecksAcrossRefresh|TestWorkflowAttention_.*|TestWorkflowPhase_GraphQLRunAssociationCoversNonPullRequestEvents|TestPRStatusAndFeedbackShareOneCachedWorkflowSnapshot)$')`;
  `(cd apps && pnpm --filter @kandev/web exec vitest run components/github/pr-task-icon.workflow-approval.test.tsx)`;
  `(cd apps/backend && golangci-lint run ./internal/github)`: 0 issues.
