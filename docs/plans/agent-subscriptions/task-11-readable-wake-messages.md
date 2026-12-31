---
id: "11-readable-wake-messages"
specification_version: 1
title: "Readable wake messages"
status: in_progress
wave: 5
depends_on:
  - "09-gitlab-merge-request-events"
  - "10-wake-recipient-and-text"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.2
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
---

# Task 11: Readable wake messages

## Summary

Replace the internal wording of the visible wake line with one plain sentence
for the user. The user approved this copy. The design's Wake text section is
the exact text; do not reword it.

## In scope

- Subjects and event text from the design tables, for session, task, GitHub and
  GitLab targets.
- The `Target:` line, and the stall sentence, inside the `kandev-system` block.
  The short head SHA moves there from the visible line. Keep it on the pending
  occurrence as a separate optional JSON field, so a delayed wake reports the
  head it observed.
- Resolve the subject from the current session and task. Fall back to the
  stored label when the target is gone.
- Escape Markdown in names, titles, check names and descriptions.
- Update the E2E helper and public docs that quote the old text.

## Out of scope

- Rewriting stored or already queued messages. A pending occurrence written
  before this change must still deliver.
- Badge, panel and other web component changes.

## Acceptance

- No visible line contains an ID, a commit SHA or the word "settled".
- A pull request waiting on a label-gated check reads
  `**PR #482**: CI stuck for 10 min, waiting on Full CI Gate ("Add run-full-ci after review").`
- Every rendered wake is at most 600 characters with its block intact, using
  the longest IDs and a GitLab nested group path.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go",
    "apps/backend/internal/task/models/agent_subscription.go",
    "apps/web/e2e/tests/chat/agent-subscriptions-helpers.ts",
    "docs/public/agent-communication.md"
  ],
  "scenarios": [
    {
      "id": "readable-wakes",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-004.2"],
      "owner": "11-readable-wake-messages",
      "setup": "Session targets in the same and another task, an unnamed session, a deleted session, a task with three sessions, a GitHub PR and a GitLab MR. One session name and one check name contain Markdown characters. One pending occurrence has the old stored detail.",
      "action": "Render the wake for every supported event of each target",
      "expected": "Each visible line equals the design text. IDs and the head SHA appear only in the block. Markdown characters are escaped. No wake exceeds 600 characters and the block is never truncated. The old pending occurrence still renders.",
      "check": "go test ./internal/orchestrator -run TestAgentSubscriptionWakeText",
      "surfaces": []
    },
    {
      "id": "readable-wake-chat",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-004.2"],
      "owner": "11-readable-wake-messages",
      "setup": "A session watching a session of another task",
      "action": "Settle the watched session and read the delivered chat message",
      "expected": "The message is labelled Subscription and reads with the bold session name, the task title and finished its turn. The raw view has the block.",
      "check": "tests/chat/agent-subscriptions.spec.ts and tests/chat/mobile-agent-subscriptions.spec.ts",
      "surfaces": ["desktop", "phone"]
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|Lifecycle')
bash scripts/lint-go-changed <changed Go files>
apps/web/e2e/scripts/run-e2e.sh --host -- tests/chat/agent-subscriptions.spec.ts
apps/web/e2e/scripts/run-e2e.sh --host --no-build --project mobile-chrome -- tests/chat/mobile-agent-subscriptions.spec.ts
node scripts/validate-public-docs.mjs
git diff --check
```

## Risks

- Existing golden and E2E assertions quote the old text.

## Parallelism

`sequential`

## Results

- `TestAgentSubscriptionWakeTextUsesApprovedEventCopy` covers session, task,
  terminal, structured feedback, and check event copy, including singular counts
  and the exact Markdown escape set. `TestAgentSubscriptionWakeTextUnknownPluginUsesDefaultKindAndEvent`
  verifies an unshipped plugin kind uses the default renderer path.
  `TestAgentSubscriptionWakeTextUsesCurrentTargetSubject` covers current and
  fallback names. `TestAgentSubscriptionCheckWakePersistsObservedHeadForDelayedDelivery`
  verifies pending head and check data survive storage. These pass in the
  race-filtered orchestrator suite.
- `TestAgentSubscriptionCheckWakeShortensDescriptionsNamesThenCounts` verifies
  the documented shortening order. `TestAgentSubscriptionWakeTextPreservesSystemBlockWithinLimit`
  verifies longest IDs, a nested GitLab path, and an intact system block under
  600 characters.
- `(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|Lifecycle')`
  — passed.
- `bash scripts/lint-go-changed apps/backend/internal/orchestrator/agent_subscriptions_delivery.go apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go apps/backend/internal/orchestrator/agent_subscriptions_gitlab_test.go apps/backend/internal/orchestrator/agent_subscriptions_wake_text.go apps/backend/internal/orchestrator/agent_subscriptions_wake_text_test.go apps/backend/internal/task/models/agent_subscription.go`
  — passed with 0 issues.
- `apps/web/e2e/scripts/run-e2e.sh --host -- tests/chat/agent-subscriptions.spec.ts`
  — passed, 1 desktop test. The review run exposed raw-view selectors that
  stopped matching when the message switched from formatted to raw text; the
  helper now scopes both controls to the wake message wrapper.
- `apps/web/e2e/scripts/run-e2e.sh --host --no-build --project mobile-chrome -- tests/chat/mobile-agent-subscriptions.spec.ts`
  — passed, 1 phone test.
- `make -C apps/backend build-dev` completed for the E2E artifact. The first
  desktop command stopped at the stale-artifact check before tests started;
  after this build, both browser commands ran.
- `node scripts/validate-public-docs.mjs` — passed, 63 published pages.
- `git diff --check` — passed.
- Review-round verification:
  - The first desktop attempt hit the stale-backend-artifact guard after a Go
    edit. The next attempt exposed the raw-toggle locator issue above; the final
    desktop command rebuilt the backend and passed after the helper fix.
  - `(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/orchestrator -run 'TestAgentSubscriptionWakeText|TestAgentSubscriptionCheckWake|TestAgentSubscriptionGitHubFeedback|TestAgentSubscriptionGitLab')`
    — passed.
  - `(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|Lifecycle')`
    — passed after the final renderer refactor.
  - `bash scripts/lint-go-changed apps/backend/internal/orchestrator/agent_subscriptions_change_request_test.go apps/backend/internal/orchestrator/agent_subscriptions_delivery.go apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go apps/backend/internal/orchestrator/agent_subscriptions_github.go apps/backend/internal/orchestrator/agent_subscriptions_gitlab.go apps/backend/internal/orchestrator/agent_subscriptions_gitlab_test.go apps/backend/internal/orchestrator/agent_subscriptions_synced_settlement_test.go apps/backend/internal/orchestrator/agent_subscriptions_wake_text.go apps/backend/internal/orchestrator/agent_subscriptions_wake_text_test.go apps/backend/internal/task/models/agent_subscription.go apps/backend/internal/task/repository/sqlite/agent_subscriptions.go`
    — passed with 0 issues.
  - `apps/web/e2e/scripts/run-e2e.sh --host -- tests/chat/agent-subscriptions.spec.ts`
    — passed, 1 desktop test after the raw-view helper fix.
  - `apps/web/e2e/scripts/run-e2e.sh --host --no-build --project mobile-chrome -- tests/chat/mobile-agent-subscriptions.spec.ts`
    — passed, 1 phone test.
  - `node scripts/validate-public-docs.mjs` — passed, 63 published pages.
  - `git diff --check` — passed.
  - `pnpm exec prettier --check e2e/tests/chat/agent-subscriptions-helpers.ts`
    — passed.
- Structured feedback summaries now render state-only changes as `changes
  requested`, `approved`, or `review status changed`. Pending occurrences carry
  the counts and state directly; the renderer no longer parses English detail.
- Review round: removed unshipped legacy check-text parsing and the plugin wake
  special case. Change-request check events render persisted `CheckWake` data;
  unknown kinds and events use the default path. The head is a plain 12-character
  prefix, session names and task titles are capped at 60 characters before
  escaping, and unknown end reasons render ` ended.`.

Status remains `in_progress` for final QA.
