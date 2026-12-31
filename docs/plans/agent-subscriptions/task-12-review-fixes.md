---
id: "12-review-fixes"
specification_version: 1
title: "Code review fixes"
status: in_progress
wave: 6
depends_on:
  - "11-readable-wake-messages"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-003
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-003.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.15
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions-change-requests.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
  - ../../specs/tasks/system-design/agent-subscriptions.md
---

# Task 12: Code review fixes

## Summary

Fix four defects found in a code-only review. The design decisions are in the
linked documents: Stale snapshots, Wake text, and the panel row description.

## In scope

1. **Stale snapshots.** An older pull or merge request snapshot evaluated after
   a newer one rolls back the feedback baseline or replaces a pending
   occurrence. Fence the whole snapshot in the applying transaction with the
   row `updated_at`, for GitHub and GitLab, event and recheck paths, and the
   admission baseline. No schema change: store it in the occurrence JSON.
   A write that bumps the row must also update the in-memory snapshot it
   evaluates, such as the GitLab unresolved discussion count.
2. **Wake limit.** Real occurrence IDs and long project paths can leave no
   visible line and exceed 600 characters. Use the short occurrence reference,
   the reserved visible budget and the shortened project path.
3. **Deleted target names.** Parse the label admission really stores,
   `Session "<name>" in task "<title>"`, including escaped quotes. Never show
   an ID or a shortened ID as a name.
4. **Panel and summary links.** Task and session rows have no link, because
   production sends no `target_url` for them. Link them by ID.

## Out of scope

- Visual changes to rows, new copy, and unrelated cleanup.

## Acceptance

- Newer feedback, then older, then newer unchanged feedback gives one wake and
  no baseline rollback.
- A running new head, then a late finished snapshot of the old head, gives no
  wake and keeps the pending occurrence.
- Every wake is at most 600 characters with an intact block and a readable
  line, using keys produced by the real evaluator.
- No visible line shows an ID after the target is deleted.
- On desktop and phone, session, task and Watched by rows open the right task
  and session. Fixtures use a payload production can send.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_wake_text.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions.go",
    "apps/web/components/task/subscriptions/subscription-compact-row.tsx",
    "apps/web/components/task/subscriptions/subscription-row-details.tsx"
  ],
  "scenarios": [
    {
      "id": "stale-snapshots",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-003.5"],
      "owner": "12-review-fixes",
      "setup": "A GitHub PR and a GitLab MR subscription with checks and feedback events",
      "action": "Evaluate a newer row version, then an older one, then the newer one again",
      "expected": "The older version changes no baseline, wake or pending occurrence, and the repeat does not wake.",
      "check": "go test ./internal/orchestrator ./internal/task/repository/sqlite -run AgentSubscription",
      "surfaces": []
    },
    {
      "id": "bounded-named-wakes",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-004.2"],
      "owner": "12-review-fixes",
      "setup": "Occurrences created by the real evaluator, a long nested GitLab path, and deleted targets with labels from production admission",
      "action": "Render each wake",
      "expected": "At most 600 characters, an intact block, a readable line and no ID in it.",
      "check": "go test ./internal/orchestrator -run TestAgentSubscriptionWakeText",
      "surfaces": []
    },
    {
      "id": "target-links",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-005.15"],
      "owner": "12-review-fixes",
      "setup": "Session, task, PR and Watched by rows without a target_url on the session and task rows",
      "action": "Open the link of each row",
      "expected": "Task and session rows open the task with the session selected, Watched by opens the subscriber, and the PR opens its page.",
      "check": "tests/chat/subscriptions-panel.spec.ts and tests/chat/mobile-subscriptions-panel.spec.ts",
      "surfaces": ["desktop", "phone"]
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/handlers -run 'AgentSubscription|Subscription')
bash scripts/lint-go-changed <changed Go files>
(cd apps/web && pnpm exec vitest run components/task/subscriptions)
apps/web/e2e/scripts/run-e2e.sh --host -- tests/chat/subscriptions-panel.spec.ts tests/chat/agent-subscriptions.spec.ts
apps/web/e2e/scripts/run-e2e.sh --host --no-build --project mobile-chrome -- tests/chat/mobile-subscriptions-panel.spec.ts tests/chat/mobile-agent-subscriptions.spec.ts
git diff --check
```

## Risks

- PostgreSQL keeps microseconds, so an event snapshot and its reloaded row must
  still compare as equal.

## Parallelism

`sequential`

## Results

Implemented all four review fixes.

- **Stale snapshots:** persisted the source row `UpdatedAt` independently of
  check observation time and use it to fence evaluation writes, including
  observations with no event. GitHub and GitLab timestamps are normalized to
  database microsecond precision, and GitLab discussion updates now return the
  timestamp they persisted. Regression coverage includes
  `TestAgentSubscriptionEvaluationSourceVersionFence`,
  `TestAgentSubscriptionGitHubRejectsStaleFeedbackSnapshot`,
  `TestAgentSubscriptionGitHubStaleFinishedHeadCannotReplaceNewerRunningHead`,
  `TestAgentSubscriptionGitLabRejectsStaleFeedbackSnapshot`, and
  `TestAgentSubscriptionGitLabSwitchlessFeedbackStoresDiscussionCount`.
  `TestNormalizeTaskPRUpdatedAtMatchesDatabasePrecision`,
  `TestNormalizeTaskMRUpdatedAtMatchesDatabasePrecision`, and
  `TestServiceUpdateTaskMRUnresolvedDiscussionsPersistsFeedbackCount` cover
  timestamp precision and in-memory GitLab state.
- **Wake limit and deleted names:** bounded the visible occurrence reference
  while retaining the complete occurrence ID in metadata, reserved room for
  the visible line, and parse admission's quoted and shortened task/session
  labels. Coverage includes
  `TestAgentSubscriptionWakeTextPreservesSystemBlockWithinLimit`,
  `TestAgentSubscriptionCheckWakeShortensDescriptionsNamesThenCounts`,
  and the deleted/shortened target cases in
  `TestAgentSubscriptionWakeTextUsesCurrentTargetSubject`.
- **Panel links:** use one tested link selector with same-tab task/session
  navigation. Phone navigation closes the drawer; change-request links retain
  their external destination. `subscriptionDisplayLink` unit cases and the
  desktop/phone link journeys cover session switching, task navigation,
  Watched by navigation, and the external PR link.

Verification passed:

- `(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/handlers -run 'AgentSubscription|Subscription')` — all three packages passed.
- `bash scripts/lint-go-changed <all changed backend Go files>` — passed, 0 issues.
- `gofmt -l` on all changed backend Go files — no output.
- `(cd apps/web && pnpm exec vitest run components/task/subscriptions)` — 1 file, 20 tests passed.
- `(cd apps/web && pnpm run typecheck)` — passed.
- `(cd apps/web && pnpm run lint)` — passed.
- `apps/web/e2e/scripts/run-e2e.sh --host -- tests/chat/subscriptions-panel.spec.ts tests/chat/agent-subscriptions.spec.ts` — 7 passed.
- `apps/web/e2e/scripts/run-e2e.sh --host --no-build --project mobile-chrome -- tests/chat/mobile-subscriptions-panel.spec.ts tests/chat/mobile-agent-subscriptions.spec.ts` — 7 passed.
- `git diff --check` — passed.

All verification commands completed with no unresolved failures. The work order
remains `in_progress` for final QA.
