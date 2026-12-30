---
id: "03-change-request-events"
specification_version: 1
title: "Change-request events on GitHub and GitLab"
status: pending
wave: 3
depends_on: []
finishes_after:
  - "02-mcp-tools"
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-003
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.6
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
---

# Task 03: Change-request events on GitHub and GitLab

## Summary

Accept PR and MR URL targets linked to the subscriber's task. Turn
GitHub and GitLab task PR and MR updates into `checks_finished`,
`new_feedback` and terminal notices. Make sure subscribed change requests are
observed even with no automation switch enabled.

## In scope

- URL parsing (subpaths ignored, lowercase keys) and target resolution
  against `github_task_prs` and `gitlab_task_mrs`, with a baseline at
  subscribe time. Detached counts as unlinked; merged, closed or locked is
  rejected.
- Change-request evaluator on `github.task_pr.updated` and
  `gitlab.task_mr.updated`, using `CheckSummary.Display` evidence for GitHub
  and terminal pipeline status for GitLab.
- Per-task unlink reconciliation on `TaskPRDeletedEvent` and
  `TaskMRDeletedEvent`, and the change-request link pass in startup
  reconciliation.
- `SubscribedMRProvider` in `runMRLifecycleSync`. For switchless MRs with a
  `new_feedback` subscription, fetch `GetMRAutomationSnapshot` and persist
  with `UpdateTaskMRUnresolvedDiscussions`.
- `SubscribedPRProvider` in `syncInboxUnwatchedTargets`, feeding
  `refreshInboxAssociations` ahead of the bounded cursor.
- The URL target form, change-request `state` and `detail`, the `not_linked`
  and `target_ended` codes, the `checks_finished`, `new_feedback`, `merged`
  and `closed` wake details from the
  [MCP contract](../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md),
  and the public docs update.

## Out of scope

- Any change to the five per-PR switches, auto-fix or auto-merge.
- Change requests not linked to the subscriber's task.

## Acceptance

- GitHub and GitLab each produce one `checks_finished` per head commit, one
  `new_feedback` per new fingerprint and a final notice on merge or close.
- A subscribed GitLab MR with no switch and a URL-only GitHub PR both get
  refreshed.
- The existing per-PR switch tests pass unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/agent_subscriptions.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github.go",
    "apps/backend/internal/orchestrator/event_handlers_gitlab.go",
    "apps/backend/internal/orchestrator/event_handlers_gitlab_mr_ci_automation.go",
    "apps/backend/internal/orchestrator/event_handlers_gitlab_mr_automation.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/check_summary.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/github/service_inbox_refresh.go",
    "apps/backend/internal/github/service_task_pr_detach.go",
    "apps/backend/internal/github/service_pr_unwatched.go",
    "apps/backend/internal/github/service_pr_unwatched_test.go",
    "apps/backend/internal/gitlab/models.go",
    "apps/backend/internal/gitlab/poller.go",
    "apps/backend/internal/gitlab/poller_lifecycle_test.go",
    "apps/backend/internal/gitlab/store.go",
    "apps/backend/internal/gitlab/store_mr_automation.go",
    "apps/backend/internal/gitlab/service_task_mr_link.go",
    "apps/backend/internal/gitlab/service_mr_automation_auth.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions_test.go",
    "apps/backend/internal/backendapp/gateway.go",
    "docs/public/agent-communication.md"
  ],
  "scenarios": [
    {
      "id": "cr-events",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.4"
      ],
      "owner": "03-change-request-events",
      "setup": "A linked GitHub PR and a linked GitLab MR with pending checks. An unlinked PR URL, a detached PR and a closed PR.",
      "action": "Subscribe to each, including the unlinked, detached and closed URLs, and the linked PR with mixed case and a /files suffix. Publish GitHub summaries on one head: a selected failure with active checks, a selected failure without active checks, a rollup-only failure, all checks skipped, and zero checks. Publish GitLab updates: a failed job while another runs, then all terminal. Send a summary for an older head and repeat an update. Then a new head with success, a new review or approval, a comment decrease, then merged. Separately delete one link through the PR and MR delete events.",
      "expected": "Unlinked and detached URLs return not_linked with a link-first message; the closed PR returns target_ended. A linked PR returns a change-request state such as checks_running with counts in detail. The mixed-case suffixed URL resolves to the same key as the canonical one. The selected failure with active checks, the rollup-only failure, zero checks, stale heads and repeats produce no wake and record no key. The selected failure without active checks fires failed; all skipped fires skipped. GitLab fires once when all jobs are terminal. One feedback wake per new fingerprint, none for repeats or decreases. Wake details list the head SHA, counts and at most 5 failed check names, and feedback increases only. Merged delivers a final notice saying merged and ends the row. Link deletion ends it silently.",
      "check": "go test ./internal/orchestrator -run 'TestAgentSubscription(GitHub|GitLab)ChecksFinished|TestAgentSubscriptionNewFeedback|TestAgentSubscriptionChangeRequest(Terminal|Unlink)' and go test ./internal/mcp/handlers -run TestSubscribeKandevChangeRequest",
      "surfaces": []
    },
    {
      "id": "cr-observed",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.6"
      ],
      "owner": "03-change-request-events",
      "setup": "A GitLab MR with no switches, two unresolved discussions and a new_feedback subscription. A URL-only GitHub PR with one active subscription placed after the 20-row cursor. A PR with existing switches. Separately, subscriptions whose PR was merged and whose MR was unlinked while the backend was stopped.",
      "action": "Run one GitLab lifecycle sync and one GitHub unwatched pass, then startup reconciliation, then the existing per-PR automation suites",
      "expected": "The MR's stored unresolved discussion count becomes 2 and new_feedback fires once. The GitHub PR goes through refreshInboxAssociations in this pass and its check aggregates change. Reconciliation delivers the merged final notice and ends the unlinked row silently. Existing switch behavior is unchanged.",
      "check": "go test ./internal/gitlab -run TestRunMRLifecycleSyncIncludesSubscribedMRs, go test ./internal/github -run TestUnwatchedSubscribedPRUsesFullStatus, go test ./internal/orchestrator -run 'TestAgentSubscriptionGitLabSwitchlessFeedback|TestAgentSubscriptionReconcileChangeRequests|TaskPRLifecycle|TaskMRLifecycle'",
      "surfaces": []
    }
  ]
}
```

## Verification

Two plausible failures:

- A GitHub failing rollup arrives while another job is still running and
  consumes the head key early. The `cr-events` scenario must show the key is
  unrecorded until all jobs are terminal, then exactly one wake.
- A URL-only GitHub PR never gets its check aggregates refreshed. The
  `cr-observed` scenario must assert that the refreshed row's aggregates
  changed.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription(GitHub|GitLab|NewFeedback|ChangeRequest)|TaskPRLifecycle|TaskMRLifecycle')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/gitlab -run 'TestRunMRLifecycleSync')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/github -run 'TestUnwatched')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers -run 'TestSubscribeKandev')
bash scripts/lint-go-changed apps/backend/internal/orchestrator/agent_subscriptions.go apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go apps/backend/internal/orchestrator/event_handlers_github.go apps/backend/internal/orchestrator/event_handlers_gitlab.go apps/backend/internal/github/service_pr_unwatched.go apps/backend/internal/github/poller.go apps/backend/internal/gitlab/poller.go apps/backend/internal/gitlab/store_mr_automation.go apps/backend/internal/mcp/handlers/agent_subscriptions.go apps/backend/internal/backendapp/gateway.go
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

See the scenario inputs.

## Dependencies

Finishes after `02-mcp-tools`: it
can start on task 02's
implemented code but cannot complete any phase before task 02 does.

## Risks

- The GitHub unwatched pass is bounded. Subscribed rows must share that
  budget, not bypass it. Follow `apps/backend/internal/github/AGENTS.md`.
- GitLab `UnresolvedDiscussions` stays 0 for lifecycle-only rows. Subscribed
  rows with `new_feedback` must fetch the automation snapshot.
- GitHub `CheckSummary` has no queued or running counters. Rules use
  `Display` (state, source, `HasActiveChecks`, failure records) only.

## Parallelism

`sequential`

## Inputs

- Requirement section 003. System design section Change-request evaluation.
- Patterns: `evalTaskPRLifecycle`, `runMRLifecycleSync`,
  `ListAutomationSubscribedTaskMRs`.

## Results

Pending.
