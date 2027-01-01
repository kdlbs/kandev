---
id: "09-gitlab-merge-request-events"
specification_version: 1
title: "GitLab merge request events"
status: in_progress
wave: 4
depends_on:
  - "03-change-request-events"
finishes_after: []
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
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.7
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.8
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.9
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.10
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
  - ../../specs/tasks/system-design/agent-subscriptions-change-requests.md
---

# Task 09: GitLab merge request events

## Summary

Extend the change-request path from Task 03 to linked GitLab merge requests.

## In scope

- URL parsing and resolution against `gitlab_task_mrs`, with a baseline.
- Settlement from the jobs of the head pipeline: `manual`, `scheduled` and
  waiting states are unfinished, not running. `unchanged_since` and `observed_at` are kept
  with the MR's stored pipeline evidence.
- Evaluation on `gitlab.task_mr.updated` and in the one-minute recheck, and
  unlink reconciliation on `TaskMRDeletedEvent` and at startup.
- `SubscribedMRProvider` in `runMRLifecycleSync`. A merge request with a
  `new_feedback` subscription and no switches fetches
  `GetMRAutomationSnapshot` and stores its discussion count.
- Public docs.

## Out of scope

- A second evaluator. Provider differences stay behind the Task 03 types.
- Changes to the per-MR switches. Web components.

## Acceptance

- A merge request blocked on a manual job wakes its agent once after ten quiet
  minutes, then again when the pipeline finishes.
- A retried job that fails again wakes the agent again. Failed job names are in
  the wake.
- Discussions that existed before subscribing do not wake the agent.
- A subscribed merge request with no switches is refreshed.
- Existing MR automation tests pass unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/event_handlers_gitlab.go",
    "apps/backend/internal/orchestrator/event_handlers_gitlab_mr_ci_automation.go",
    "apps/backend/internal/orchestrator/event_handlers_gitlab_mr_automation.go",
    "apps/backend/internal/gitlab/models.go",
    "apps/backend/internal/gitlab/poller.go",
    "apps/backend/internal/gitlab/poller_lifecycle_test.go",
    "apps/backend/internal/gitlab/store.go",
    "apps/backend/internal/gitlab/store_mr_automation.go",
    "apps/backend/internal/gitlab/service_task_mr_link.go",
    "apps/backend/internal/gitlab/service_mr_automation_auth.go",
    "apps/backend/internal/orchestrator/agent_subscriptions.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_retry.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions_test.go",
    "apps/backend/internal/backendapp/gateway.go",
    "docs/public/agent-communication.md"
  ],
  "scenarios": [
    {
      "id": "gitlab-events",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.8",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.9",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.10"
      ],
      "owner": "09-gitlab-merge-request-events",
      "setup": "A linked GitLab MR with a running pipeline, an unlinked and a detached MR URL, and a controlled clock.",
      "action": "Subscribe to each. Observe a failed job while the pipeline runs, then a failed pipeline twice a minute apart. On a new head observe a manual pipeline for eleven minutes, start it, and finish it. Stop observations for an hour. Then an approval, a merge, and separately a link deletion.",
      "expected": "Unlinked and detached URLs return not_linked. Nothing fires while the pipeline runs. The confirmed failure fires once. The manual pipeline fires one stall after ten minutes and one passed wake on the same head after it finishes. The gap fires nothing. The approval fires one feedback wake. Merge ends with a final notice, link deletion silently.",
      "check": "go test ./internal/orchestrator -run 'TestAgentSubscriptionGitLab' and go test ./internal/mcp/handlers -run TestSubscribeKandevChangeRequest",
      "surfaces": []
    },
    {
      "id": "gitlab-observed",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.6"
      ],
      "owner": "09-gitlab-merge-request-events",
      "setup": "An MR with no switches, one unresolved discussion at admission of a new_feedback subscription, and a second one added later. Another whose MR was unlinked while the backend was stopped.",
      "action": "Run one GitLab lifecycle sync, then startup reconciliation, then the existing MR automation suite",
      "expected": "Admission stores a count of 1 without a wake. The count then becomes 2 and new_feedback fires once. Reconciliation ends the unlinked row silently. Existing switch behavior is unchanged.",
      "check": "go test ./internal/gitlab -run TestRunMRLifecycleSyncIncludesSubscribedMRs and go test ./internal/orchestrator -run 'TestAgentSubscriptionGitLabSwitchlessFeedback|TaskMRLifecycle'",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|TaskMRLifecycle')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/gitlab)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers -run 'Subscri')
bash scripts/lint-go-changed <changed Go files>
git diff --check
```

## Risks

- `UnresolvedDiscussions` stays 0 for rows refreshed only by the lifecycle sync.
- Extra discussion reads are bounded by 20 subscriptions per session.

## Parallelism

`sequential`

## Results

Implemented GitLab merge request subscriptions using the shared change-request
settlement evaluator. The production lifecycle poll runs every minute and reads
the MR's latest head pipeline with its jobs. Raw pipeline status and blocking
manual job data distinguish a manual wait from running and terminal states.
Settlement evidence is stored on the MR row on the first observation and on
later unchanged reads; `unchanged_since` remains fixed while `observed_at`
advances. Store writes preserve a newer settlement.

- `TestTaskMRCheckSettlementClassifiesPipelineAndBlockingJobs` covers manual,
  scheduled, pending, running, terminal and optional manual states. It now
  checks per-job counts and names, puts blocking manual jobs first with the
  `manual job` description, excludes optional manual jobs, counts allowed
  failures as skipped, and keeps a running pipeline unfinished after jobs end.
- `TestTaskMRCheckSettlementChangesWhenRetriedJobGetsNewID` proves the shared
  set digest changes when a retry has a new job ID.
- `TestStoreTaskMRCheckSettlementKeepsNewestObservation` covers stale-write
  protection.
- `TestPoller_RunMRLifecycleSyncIncludesSubscribedMRs` covers subscribed rows
  with and without automation switches, deduplication, and no provider read for
  an unsubscribed MR.
- `TestAgentSubscriptionGitLabManualPipelineStallsThenFinishesThroughSync`
  joins real `SyncTaskMR` persistence with the shared evaluator: one stall after
  ten observed quiet minutes, no duplicate, then one finish wake on the same
  head.
- `TestAgentSubscriptionGitLabResolutionAndProviderTargets`,
  `TestAgentSubscriptionGitLabMergeEndsAndUnlinkIsSilent`, and
  `TestSubscribeKandevGitLabMergeRequest` cover resolution, discussion feedback,
  lifecycle end/unlink, and URL admission. The wake label says “Merge request.”
- `TestAgentSubscriptionFallbackWakeReselectsWhenRecipientEndsBeforeDispatch`
  now asserts the single replacement queue path.
- `TestAgentSubscriptionGitLabRetriedJobFailureWakesAgainOnSameHead` joins
  real `SyncTaskMR` persistence with the evaluator: a failed job wakes after
  confirmation, then a retry with a new job ID wakes again on the same head.
- `TestAgentSubscriptionGitLabSwitchlessFeedbackStoresDiscussionCount` now
  proves the admission snapshot is stored before the baseline, existing
  discussions stay silent, and one later discussion increase wakes once.
- `TestServiceUpdateTaskMRUnresolvedDiscussionsPersistsFeedbackCount` checks
  persistence of the discussion count on the MR row.

Review fixes also format `internal/gitlab/mock_client.go` and
`internal/gitlab/poller.go`. `scripts/lint-go-changed` runs golangci-lint; the
backend `.golangci.yml` does not enable a gofmt linter, so whitespace errors
were not part of that earlier lint result. The separate `gofmt -l` check is
clean.

Final verification passed:

```text
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|TaskMRLifecycle') — PASS
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/gitlab) — PASS
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers -run 'Subscri') — PASS
gofmt -w apps/backend/internal/gitlab/mock_client.go apps/backend/internal/gitlab/poller.go apps/backend/internal/gitlab/task_mr_check_settlement.go apps/backend/internal/gitlab/task_mr_check_settlement_test.go apps/backend/internal/gitlab/models.go apps/backend/internal/gitlab/models_pipeline_jobs.go apps/backend/internal/orchestrator/agent_subscriptions_gitlab.go apps/backend/internal/orchestrator/agent_subscriptions_gitlab_test.go — PASS
gofmt -l apps/backend/internal/gitlab/mock_client.go apps/backend/internal/gitlab/poller.go apps/backend/internal/gitlab/task_mr_check_settlement.go apps/backend/internal/gitlab/task_mr_check_settlement_test.go apps/backend/internal/gitlab/models.go apps/backend/internal/gitlab/models_pipeline_jobs.go apps/backend/internal/orchestrator/agent_subscriptions_gitlab.go apps/backend/internal/orchestrator/agent_subscriptions_gitlab_test.go — PASS (no files listed)
mapfile -t changed_go < <(git status --short --untracked-files=all | awk 'substr($0,4) ~ /\.go$/ {print substr($0,4)}') && bash scripts/lint-go-changed "${changed_go[@]}" — PASS (0 issues)
git diff --check — PASS
```

Task status remains `in_progress` for final QA.

Final pipeline fallback correction: `taskMRCheckSettlement` now adds a
pipeline-level check when no counted jobs explain the pipeline, when all
counted jobs finished but the pipeline is still active, and when a terminal
failed or canceled pipeline has no counted failed job. This prevents optional
manual-only pipelines from appearing as an empty check set and downstream
pipeline failures from being reported as successful. The two fallback cases
are covered by `TestTaskMRCheckSettlementClassifiesPipelineAndBlockingJobs`.
`go test -trimpath -tags fts5 -race -count=1 ./internal/gitlab` passed after
the correction.
