---
id: "03-change-request-events"
specification_version: 1
title: "GitHub pull request events"
status: in_progress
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
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.7
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.8
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.9
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.10
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
  - ../../specs/tasks/system-design/agent-subscriptions-change-requests.md
---

# Task 03: GitHub pull request events

## Summary

Let an agent subscribe to a linked GitHub pull request and be woken when its
checks finish, when CI stalls, on new feedback, and when it is merged or
closed. Build the change-request path that GitLab reuses in Task 09.

## In scope

- URL parsing and resolution against `github_task_prs`, with a baseline at
  subscribe time. Detached counts as unlinked; merged, closed or locked is
  rejected.
- `Settlement` evidence in `CheckSummary` JSON, with `observed_at` persisted on
  every complete read and no extra published events.
- Evaluator on `github.task_pr.updated` and in the existing one-minute
  recheck: `checks_finished`, `checks_stalled`, `new_feedback`, `merged`,
  `closed`. A `checks_finished` subscription also receives `checks_stalled`.
- A bounded selected-read pass in the poller for every subscribed pull request,
  because batched polling returns only rollup counts.
- Unlink reconciliation on `TaskPRDeletedEvent` and at startup.
- `SubscribedPRProvider` in `syncInboxUnwatchedTargets`, feeding
  `refreshInboxAssociations` ahead of the bounded cursor.
- Response states, error codes and wake text from the
  [MCP contract](../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md),
  tool guidance within its byte budgets, and public docs.

## Out of scope

- GitLab (Task 09); a merge request URL keeps a clear "not available" error.
- Required-check lookups, diagnosing a stall, adding labels or approving runs.
- Changes to the five per-PR switches, auto-fix or auto-merge.
- Web components. The panel is owned by the watch-chip plan.

## Acceptance

- A label-gated pull request wakes its agent once after ten quiet minutes, then
  again on the same head when full CI finishes.
- Each finished check set and each feedback fingerprint wakes once.
- A subscribed URL-only pull request is refreshed.
- With a client that supports batched GraphQL, as the production clients do, a
  subscribed pull request still gets a settlement, watched or not.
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
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/check_summary.go",
    "apps/backend/internal/github/check_settlement.go",
    "apps/backend/internal/github/check_settlement_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_retry.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/github/service_inbox_refresh.go",
    "apps/backend/internal/github/service_task_pr_detach.go",
    "apps/backend/internal/github/service_pr_unwatched.go",
    "apps/backend/internal/github/service_pr_unwatched_test.go",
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
      "setup": "A linked GitHub PR with unfinished checks. An unlinked PR URL, a detached PR and a closed PR. A controlled clock.",
      "action": "Subscribe to each, and to the linked PR with mixed case and a /files suffix. Observe on one head: a failure while another check runs, a rollup-only failure, then all finished with one failure, then the same set one minute later and again after that. On new heads: all skipped, and all passed. Send evidence for an older head. Then a new review, a comment decrease, a merge. Separately delete a link through the PR delete event.",
      "expected": "Unlinked and detached URLs return not_linked with a link-first message; the closed PR returns target_ended. The linked PR returns checks_running with counts, and the mixed-case suffixed URL resolves to the same key. The failure with a running check, the rollup-only failure, stale heads, the first finished observation and repeats produce no wake. The confirmed set fires failed once with the failed check name. The later heads fire skipped and passed. One feedback wake per new fingerprint, none for a decrease. Merged delivers a final notice and ends the row. Link deletion ends it silently.",
      "check": "go test ./internal/orchestrator -run 'TestAgentSubscription(GitHubChecksFinished|NewFeedback|ChangeRequest(Terminal|Unlink))' and go test ./internal/mcp/handlers -run TestSubscribeKandevChangeRequest",
      "surfaces": []
    },
    {
      "id": "cr-stalled",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.8",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.9",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.10"
      ],
      "owner": "03-change-request-events",
      "setup": "A linked GitHub PR whose quick checks passed and whose Full CI Gate status is pending with a description asking for the run-full-ci label. A controlled clock. Variants: a check still in_progress for an hour, a check queued for ten minutes, a run in action_required, a head with no checks, and a poller that stops for an hour.",
      "action": "Subscribe, then observe each minute for eleven minutes. Restart the backend at minute five. Then simulate the label: new check runs start on the same head, run, and all finish. Re-run one job on that head until it fails. Run each variant.",
      "expected": "No wake before ten unchanged minutes, then one checks_stalled wake within 600 characters that quotes the gate description. Restart neither loses nor repeats it, and further observations stay silent. Subscribing again reports checks_stalled. The labelled run produces one passed wake on the same head and the re-run one failed wake. The in_progress check never stalls. The queued check, action_required and the empty head stall once. The stopped poller produces nothing.",
      "check": "go test ./internal/orchestrator -run 'TestAgentSubscriptionCI(Stalled|Cycle)', go test ./internal/github -run TestCheckSettlement and go test ./internal/mcp/handlers -run TestSubscribeKandevChangeRequest",
      "surfaces": []
    },
    {
      "id": "cr-observed",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-003.6"
      ],
      "owner": "03-change-request-events",
      "setup": "A URL-only GitHub PR with one active subscription placed after the 20-row cursor. A PR with existing switches. A subscription whose PR was merged and one whose PR was unlinked while the backend was stopped.",
      "action": "Run one GitHub unwatched pass, then startup reconciliation, then the existing per-PR automation suite",
      "expected": "The PR goes through refreshInboxAssociations in this pass, within its budget, and its check aggregates change. Reconciliation delivers the merged final notice and ends the unlinked row silently. Existing switch behavior is unchanged.",
      "check": "go test ./internal/github -run TestUnwatchedSubscribedPRUsesFullStatus and go test ./internal/orchestrator -run 'TestAgentSubscriptionReconcileChangeRequests|TaskPRLifecycle'",
      "surfaces": []
    }
  ]
}
```

## Verification

Three plausible failures: a failure fires while another job runs; a stall uses
up the head so the labelled run finishes silently; or a stopped poller is
reported as stalled CI. The scenarios cover each.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|TaskPRLifecycle')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/github -run 'TestUnwatched|TestCheck')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/... -run 'Subscri')
bash scripts/lint-go-changed <changed Go files>
node scripts/validate-public-docs.mjs
git diff --check
```

## Dependencies

Uses the implemented Task 02 tools. It cannot finish before Task 02 does.

## Risks

- The GitHub unwatched pass is bounded. Subscribed rows share that budget.
  Follow `apps/backend/internal/github/AGENTS.md`.
- Persisting `observed_at` must not publish `github.task_pr.updated` or change
  `Display`, which other surfaces use.
- A subscriber that wakes on a stall may act on quoted provider text. Keep it
  bounded and quoted.

## Parallelism

`sequential`

## Inputs

- Requirement section 003. System design part 3, change requests.
- Patterns: `evalTaskPRLifecycle`, `agent_subscriptions_eval_session.go`.

## Results

Implemented the GitHub pull request subscription path and addressed the nine review findings. The work order remains `in_progress` for coordinator review.

1. Added a selected-read pass after batched poll work, including no-watch and no-due ticks. It groups provider targets, respects admission, rate, retry and circuit gates, reads at most ten oldest due PRs, and syncs each subscribed task row. `TestSubscribedPRCheckReadDue`, `TestSubscribedPRCheckPassUsesSelectedReadWithBatchedClient`, `TestSubscribedPRCheckPassCallCountsForDueStates`, `TestSubscribedPRCheckPassWithoutSubscriptionMakesNoStatusCall`, `TestCheckPRWatchesRunsSubscribedPassWithoutWatches`, `TestSubscribedPRCheckPassReadsOnceForSharedProviderTarget`, and `TestSubscribedPRCheckPassCapsOldestTargetsAtTen` cover the due table, URL-only and watched targets, batching, no-subscription call count, and cap.
2. Mapped `locked` from the existing REST evidence read in the gh client and from PAT JSON. `TestGHClient_GetPRMapsLockedFromExistingRESTRead` and `TestPATClient_GetPR_DecodesEveryField` verify both client paths; the gh test asserts the existing two-call read count.
3. Only `success` is passed; `skipped` and `neutral` are skipped; other completed conclusions fail and include their conclusion in the failed name. `TestCheckSettlementClassifiesCompletedConclusions` covers the table.
4. Older same-head settlements cannot replace newer evidence during summary resolution or transactional PR updates. `TestResolveTaskPRCheckSummaryKeepsNewerSameHeadSettlement` and `TestStoreUpdateTaskPRPreservesNewerSettlementUnderWriteLock` cover both paths.
5. Evaluation applies observation time and event baselines in one transaction, keeps `last_observed_at` monotonic, and does not revise an unchanged row. `TestAgentSubscriptionRepeatedObservationDoesNotBumpRevision` checks a repeated and older observation.
6. `new_feedback` compares with `LastKey` only, allowing an increase after a decrease to recur while a repeated observation stays silent. `TestAgentSubscriptionGitHubFeedbackFingerprintAndDecrease` covers that cycle.
7. Added batched GraphQL comment totals and persisted populated comment counts without overwriting on absent evidence. `TestBatchedPRQueryAndResultIncludeConversationCommentCount`, `TestSyncTaskPRPersistsObservedCommentCountAndPreservesAbsentCount`, and `TestAgentSubscriptionGitHubCommentIncreaseWakes` verify query, storage, and wake behavior. Wake text calls `ReviewCount` an approval; `TestAgentSubscriptionNewHeadFeedbackResetAndRefillDoesNotWake` covers a new-head reset/refill.
8. Updated the public documentation to list approvals, conversation comments, unresolved threads, and review-state changes, and to say cancelled checks count as failed. `node scripts/validate-public-docs.mjs` passed.
9. Corrected the `TestAgentSubscriptionGitHubChecksFinished` assertion to describe a distinct completed check set; that scenario has no stall.

Verification commands:

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|TaskPRLifecycle')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/github -run 'TestUnwatched|TestCheck')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/... -run 'Subscri')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/github)
bash scripts/lint-go-changed apps/backend/internal/backendapp/main.go apps/backend/internal/github/check_summary.go apps/backend/internal/github/check_summary_test.go apps/backend/internal/github/client_helpers.go apps/backend/internal/github/gh_client.go apps/backend/internal/github/gh_client_reads_test.go apps/backend/internal/github/gh_client_test.go apps/backend/internal/github/graphql.go apps/backend/internal/github/graphql_test.go apps/backend/internal/github/models.go apps/backend/internal/github/pat_client.go apps/backend/internal/github/pat_client_reads_test.go apps/backend/internal/github/poller.go apps/backend/internal/github/service.go apps/backend/internal/github/service_inbox_attention.go apps/backend/internal/github/service_inbox_refresh_test.go apps/backend/internal/github/service_pr_unwatched.go apps/backend/internal/github/service_pr_watch.go apps/backend/internal/github/store.go apps/backend/internal/github/store_check_summary_test.go apps/backend/internal/github/check_settlement.go apps/backend/internal/github/check_settlement_test.go apps/backend/internal/github/service_subscribed_checks.go apps/backend/internal/github/service_subscribed_checks_test.go apps/backend/internal/mcp/handlers/agent_subscriptions.go apps/backend/internal/mcp/handlers/agent_subscriptions_test.go apps/backend/internal/mcp/server/server.go apps/backend/internal/orchestrator/agent_subscriptions.go apps/backend/internal/orchestrator/agent_subscriptions_delivery.go apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go apps/backend/internal/orchestrator/agent_subscriptions_events.go apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go apps/backend/internal/orchestrator/agent_subscriptions_state.go apps/backend/internal/orchestrator/task_operations.go apps/backend/internal/orchestrator/agent_subscriptions_change_request_test.go apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go apps/backend/internal/orchestrator/agent_subscriptions_github.go apps/backend/internal/orchestrator/agent_subscriptions_recipient_test.go apps/backend/internal/sysprompt/builtin_packages.go apps/backend/internal/task/handlers/agent_subscriptions_handlers.go apps/backend/internal/task/handlers/agent_subscriptions_handlers_test.go apps/backend/internal/task/models/agent_subscription.go apps/backend/internal/task/repository/repoerrors/errors.go apps/backend/internal/task/repository/sqlite/agent_subscriptions.go
node scripts/validate-public-docs.mjs
git diff --check
```

Results: orchestrator race suite passed; focused GitHub race suite passed; MCP subscription race suite passed; full GitHub race suite passed; Go lint reported `0 issues`; public-doc validation reported `Validated 63 published docs pages.`; `git diff --check` passed.

Second review corrections:

1. `chooseCheckSettlementObservation` now keeps a valid incoming settlement
   when no previous settlement exists. `TestSubscribedPRCheckPassPreservesSettlementAcrossBatchedDisplay`
   runs an actual GraphQL inbox batch that stores a display-only summary, then
   two selected reads one minute apart on the same head. It asserts the first
   read's `unchanged_since` and the second read's `observed_at` are persisted.
   The test failed before the fix with a nil settlement.
2. Selected-read scheduling uses the one-minute window only for a nonempty,
   fully finished set. Unfinished and empty sets use the shared ten-minute
   stall window; both confirmation and stall windows are shared with the
   orchestrator evaluator. `TestSubscribedPRCheckReadDue` covers every-tick
   reads before the unfinished/empty event window and five-minute reads after
   it. `TestAgentSubscriptionStallFromSyncedPendingStatusContext` proves that
   a pending `Full CI Gate` status context observed through two real
   `SyncTaskPR` calls reaches `checks_stalled` after ten minutes.
3. Removed the unused `ObserveAgentSubscription` interface method and SQLite
   implementation, along with `validAgentSubscriptionObservationIdentity` and
   `updateAgentSubscriptionEventBaseline`. A repository search for those names
   returned no references; the orchestrator and SQLite test builds passed.
4. Same-head settlement freshness remains enforced in both summary resolution
   and the transactional store write. `TestResolveTaskPRCheckSummaryKeepsNewerSameHeadSettlement`
   and `TestStoreUpdateTaskPRPreservesNewerSettlementUnderWriteLock` verify
   older observations cannot move `observed_at` backward.

Second review verification:

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|TaskPRLifecycle')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/github -run 'TestUnwatched|TestCheck')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/... -run 'Subscri')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/github)
bash scripts/lint-go-changed $(git status --short -- apps/backend | awk '{print $2}' | grep '\.go$')
node scripts/validate-public-docs.mjs
git diff --check
```

Results: orchestrator race tests passed (`6.546s`); focused GitHub race tests
passed (`5.066s`); MCP subscription tests passed; the full GitHub race suite
passed (`167.492s`); changed Go lint reported `0 issues`; public docs validated
63 pages; `git diff --check` passed.
