---
id: 01-approve-observed-held-runs
title: Approve every observed held fork run
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.1
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.3
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.4
system_design:
  - ../../specs/integrations/system-design/github-fork-ci-auto-approval.md
---

# Task 01. Approve every observed held fork run

## Summary

Build approval candidates from the stored observation's `approval_required`
runs instead of the REST `head_sha` listing. Re-read each run by ID before
approval. Record an error when a hold cannot be verified, and wake the worker
whenever any unclaimed `approval_required` run exists.

## In scope

- Add an optional `WorkflowRunReader` interface in `client.go`:
  `GetWorkflowRun(ctx, owner, repo string, runID int64) (*WorkflowRun, error)`.
  Implement it on `GHClient` and `PATClient` with
  `GET /repos/{owner}/{repo}/actions/runs/{id}` and `convertRawWorkflowRun`,
  and on `MockClient` by run ID across stored runs.
- Add a `MockClient` switch that hides a run from `ListWorkflowRuns` but still
  returns it by ID. This reproduces the PR #5831 omission.
- Replace `forkCICandidatesForPR` with a per-run path:
  1. Take `approval_required` runs from `pr.WorkflowAttention` (already
     head-guarded by `forkCIApprovalHoldsForCurrentHead`).
  2. Read the run by ID, then read jobs for its current `RunAttempt`.
  3. Skip it silently if it is no longer `action_required` or now has jobs.
  4. Require completed, `action_required`, jobless, and the fresh PR head SHA.
     Extract the classifier's gate test into one shared predicate and reuse it.
  5. Run `verifyForkCIRunOwnership` unchanged, then claim and approve with the
     re-read attempt.
- When a candidate's read fails or is ineligible, return a
  `ForkCIApprovalError` for that run. A 404 maps to `rejected` and ineligible
  ownership to `ambiguous` through `forkCIApprovalErrorCode`. Keep processing
  the remaining candidates and return the first error, as today.
- In `service_pr_workflow_phase.go`, remove the
  `next.State != WorkflowAttentionApprovalRequired` guard so
  `hasUnclaimedForkCIApprovalRun` decides for every observation.

## Out of scope

- Review-event classification (task 02).
- Run-attempt identity in GraphQL observations, and claim lookup semantics.

## Acceptance

1. A held fork `pull_request` run in the observation but absent from
   `ListWorkflowRuns` is approved once and recorded as an approved claim.
2. A held run that cannot be re-read or verified records
   `fork_ci_approval_error_code` for that run and publishes CI options. It is
   never a silent success.
3. An unchanged observation with state `action_required` that holds an
   unclaimed `approval_required` run publishes, and so wakes the worker.

## Regression tests (write first, confirm they fail)

- `service_fork_ci_approval_listing_test.go` (new file; the existing test file
  is near the size limit):
  - `TestApproveForkCI_ApprovesObservedRunMissingFromListing`. Today it fails
    with zero `ForkApprovalCalls()`.
  - `TestApproveForkCI_RecordsErrorWhenObservedRunUnreadable`. Today it fails
    because no error code is recorded.
  - `TestApproveForkCI_SkipsObservedRunNoLongerHeld`.
- `fork_ci_approval_wake_test.go`: add a mixed-state case with one
  `action_required` run and one unclaimed `approval_required` run, expecting
  publication. Today it fails because the state guard returns false.
- `fork_ci_client_test.go`: add a route and decoding test for `GetWorkflowRun`
  on `PATClient`.

## Files likely touched

- `apps/backend/internal/github/client.go`
- `apps/backend/internal/github/pat_client.go`, `gh_client.go`, `mock_client.go`
- `apps/backend/internal/github/service_fork_ci_approval.go`
- `apps/backend/internal/github/workflow_attention.go` (shared gate predicate)
- `apps/backend/internal/github/service_pr_workflow_phase.go`
- Tests listed above.

## Dependencies and risks

- `ApproveForkWorkflowRun` is implemented only on `GHClient`, `PATClient`,
  and `MockClient`. Add `GetWorkflowRun` to the same three.
- Keep `verifyForkCIRunOwnership`, claims, and revalidation unchanged. This
  task changes only where candidates come from.

## Verification

```bash
go test -C apps/backend -trimpath ./internal/github/ -run 'ForkCI|WorkflowAttention|WorkflowPhase|GetWorkflowRun' -count=1
go test -C apps/backend -trimpath ./internal/orchestrator/ -run 'ForkCI|CIAutomation' -count=1
bash scripts/lint-go-changed $(git diff --name-only origin/main -- 'apps/backend/*.go')
```

## Results

Implemented.

- Added `WorkflowRunReader.GetWorkflowRun` on `GHClient`, `PATClient`, and
  `MockClient`. `MockClient.HideWorkflowRunFromListing` reproduces the head_sha
  listing omission while the by-ID read still returns the run.
- Approval candidates now come from the stored observation's
  `approval_required` runs. Each hold is re-read by ID, job-checked for the
  current run attempt, ownership-verified, and claimed with the re-read
  attempt. An unreadable or unverifiable hold records `rejected` or `ambiguous`
  instead of returning a silent empty candidate list.
- The workflow-phase wake gate is existential: any unclaimed
  `approval_required` run publishes, including a mixed observation whose
  overall state is `action_required`.
- Candidate-read deferrals and cancellation pass through without durable
  feedback, and the candidate loop stops on the first such error instead of
  recording a false failure for every remaining hold.

Verification passed:

```bash
go test -C apps/backend -trimpath ./internal/github/ -run 'ForkCI|WorkflowAttention|WorkflowPhase|GetWorkflowRun' -count=1
go test -C apps/backend -trimpath ./internal/orchestrator/ -run 'ForkCI|CIAutomation' -count=1
bash scripts/lint-go-changed <changed go files>
```

Review fixup added the attempt-0 cleanup regression, the later-stop-reason
regression, and the sibling workspace-ID regression. Targeted and full
`./internal/github` tests pass and `lint-go-changed` reports 0 issues.
