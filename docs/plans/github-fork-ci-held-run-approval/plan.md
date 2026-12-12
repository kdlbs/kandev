---
created: 2026-12-11
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002
  - REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001
system_design:
  - ../../specs/integrations/system-design/github-fork-ci-auto-approval.md
  - ../../specs/integrations/system-design/github-workflow-attention.md
legacy_specs: []
---

# Fix plan for held fork CI runs that auto-approval misses

## Overview

Fork CI auto-approval leaves some held runs waiting on maintainer approval.
This fix approves every held run that the PR observation reports, reports a
reason when it cannot, and treats review-event holds on fork PRs as approval
holds. The [requirements](../../specs/integrations/requirements/github-fork-ci-auto-approval.md)
and [design](../../specs/integrations/system-design/github-fork-ci-auto-approval.md#evaluate-and-approve)
own the behavior.

## Evidence

[PR #5831](https://github.com/kdlbs/kandev/pull/5831) is a fork PR linked to a
task in the opted-in "Contributor PR Review" workflow. At head `11c1ca5`:

- Kandev approved 8 fork `pull_request` runs at 18:35:42 (claims recorded in
  `github_fork_ci_approval_claims`). That CI passed.
- [Run 48848938930](https://github.com/kdlbs/kandev/actions/runs/48848938930)
  ("Lint Harness Files") is still `action_required` with 0 jobs. The stored
  `workflow_attention` lists it as `approval_required`. It has no claim and no
  `fork_ci_approval_error_code`.
- `GET /repos/kdlbs/kandev/actions/runs?head_sha=11c1ca5…` returns 21 runs
  without 48848938930, and so does the per-workflow listing.
  `GET /actions/runs/48848938930` returns it with the same head SHA and branch.
- Six "Claude Code" runs (`pull_request_review` and
  `pull_request_review_comment`) are `action_required` with 0 jobs. Kandev's
  PR-review agent fired them by replying to review threads. GitHub reports the
  base repository as their source and no PR association. Kandev stores them
  as `action_required`, so the PR shows "Workflow needs attention" and
  `HasActiveWorkflowAttention` blocks auto-merge.

## Root cause

1. **Different evidence sources.** The monitored workflow phase finds held
   runs through GraphQL check suites. `forkCICandidatesForPR` in
   `apps/backend/internal/github/service_fork_ci_approval.go` rebuilds the
   candidate list from the REST `head_sha` run listing. A run missing from that
   listing never becomes a candidate, and `approveForkCIRunsForPR` returns `nil`
   with zero candidates. No claim and no error are written, every retry repeats
   the same listing, and the hold is permanent and silent. This violates
   `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.1` and `002.4`.
2. **Wrong wake quantifier.** `workflowAttentionPublicationNeeded` in
   `service_pr_workflow_phase.go` republishes an unchanged observation only
   when its overall state is `approval_required`. When any run is
   `action_required`, an unclaimed `approval_required` run in the same
   observation never wakes the worker again. The rule must be existential:
   at least one unclaimed `approval_required` run.
3. **Event allow-list.** Both the shared classifier (`workflow_attention.go`)
   and `workflowSuiteNeedsJobCount` (`graphql_workflow_suites.go`) accept only
   the `pull_request` event for the jobless approval gate. Review-event holds on
   fork PRs are the same GitHub gate. The new
   `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.5` now covers them.

## Scope

- Approval candidates come from the stored observation's
  `approval_required` runs. Each one is re-read by run ID and checked before
  approval.
- An observed hold that cannot be read or verified records an approval error.
- The wake gate checks for any unclaimed `approval_required` run.
- `pull_request_review` and `pull_request_review_comment` fork holds are
  classified as approval and approved under the same safety checks.

## Out of scope

- Changing `.github/workflows/claude.yml` or GitHub repository settings.
- The REST collector's ambiguous handling of review-event runs. It keeps
  showing generic attention when no check-suite evidence exists.
- Run-attempt identity for GraphQL observations (stored as `0`). Claims keep
  using the attempt from the by-ID re-read.
- UI changes. The existing notice already renders both reasons.

## Work orders

| Order | Work order | Depends on | Result |
| --- | --- | --- | --- |
| 1 | [Approve every observed held run](task-01-approve-observed-held-runs.md) | none | Runs missing from the REST listing are approved or report an error; mixed-state holds wake the worker. |
| 2 | [Approve review-event holds](task-02-approve-review-event-holds.md) | 01 | Review-event holds show "Awaiting maintainer approval" and are auto-approved. |

Run them sequentially. Each work order is a vertical slice with its own tests.

## Verification strategy

- Write each work order's regression tests first and confirm they fail for the
  stated reason.
- Backend: `go test -C apps/backend -trimpath ./internal/github/ ./internal/orchestrator/ -run '<work order pattern>' -count=1`
  and `bash scripts/lint-go-changed <changed go files>` from the repo root.
- E2E (work order 02): the jobless review-event fixture displays the approval
  reason on the desktop popover.
- Optional live confirmation, only with explicit user approval: approve the
  harmless held review-event run 48849048254 on PR #5831 through the new path
  and confirm GitHub accepts it. Every job in that run is skipped.

## Risks

- **GitHub may reject approval of review-event runs.** The endpoint is
  documented for fork pull request runs. A 403 or 422 maps to the existing
  `permission`/`rejected` error, and manual approval stays available. The live
  check above settles this.
- **Approval scope.** A review-event run at the PR's head SHA executes the same
  fork code the policy already approves for `pull_request` runs, with
  read-only tokens and no secrets. The fork-branch listing must map it to
  exactly this PR.
- **Extra provider reads.** One run read and one jobs read per held candidate
  per wake. Approved runs leave the observation and claims block repeat writes.
