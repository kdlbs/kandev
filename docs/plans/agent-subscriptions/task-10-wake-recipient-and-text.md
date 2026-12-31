---
id: "10-wake-recipient-and-text"
specification_version: 1
title: "Wake recipient loop and message text"
status: in_progress
wave: 4
depends_on:
  - "03-change-request-events"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.4
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
---

# Task 10: Wake recipient loop and message text

## Summary

Stop a session from being woken by its own turns, and show only the readable
line of a wake in chat. Do this right after Task 03, before Task 09.

## Observed failure

Session A watched session B in the same task, and B was the task's primary
session. Each wake was queued for A, but
`validateLifecyclePromptSelection` moved it to the primary session: B. B
answered, settled, and produced the next wake, about four per minute. B could
not stop it because the subscription belongs to A. The recipient fallback for
an ended subscriber selects the primary session too, with the same result.

## In scope

- Keep a subscription wake on its recipient while that session is promptable.
  PR and MR lifecycle prompts keep the primary-session reselection.
- Fallback recipients exclude every watched session. With none left, the wake
  stays pending.
- Put the header, guidance and stop hint in a `kandev-system` block, with the
  readable line after it, within 600 characters.
- Label the chat and queued message "Subscription" in all locales.
- Update `apps/web/e2e/tests/chat/agent-subscriptions-helpers.ts`, which reads
  the header from visible content. Use `raw_content` or metadata.

## Out of scope

- Rewriting stored messages. Other lifecycle prompts.

## Acceptance

- A session watching its task's primary session receives each wake once, and
  the primary session receives none.
- Chat shows `Session "X" in task "Y": settled.` without IDs, on desktop and
  phone. The raw view still has them.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_recipient_test.go",
    "apps/web/components/task/chat/messages/workflow-step-message-badge.tsx",
    "apps/web/components/task/chat/messages/workflow-step-message-badge.test.tsx",
    "apps/web/e2e/tests/chat/agent-subscriptions-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "wake-recipient",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-004.4"],
      "owner": "10-wake-recipient-and-text",
      "setup": "One task with a subscriber session and a watched primary session, both waiting for input. Variants: the subscriber completed, a third session exists, and an observe subscription on the subscriber's own task.",
      "action": "Settle the watched session and dispatch the queued wake. Resolve the recipient for each variant.",
      "expected": "The subscriber gets one prompt and the watched session's queue stays empty. A completed subscriber falls back to the third session, or stays pending without one. An own-task watch has no fallback. A PR lifecycle prompt still moves to the primary session.",
      "check": "go test ./internal/orchestrator -run 'TestAgentSubscription(WakeStays|Fallback)|LifecycleReselects'",
      "surfaces": []
    },
    {
      "id": "wake-text",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-004.2"],
      "owner": "10-wake-recipient-and-text",
      "setup": "Two sessions with a settled subscription, on desktop and phone.",
      "action": "Settle the worker, then open the subscriber's chat and reload it.",
      "expected": "The stored wake has all IDs and the stop hint within 600 characters. Chat shows only the readable line and a Subscription label.",
      "check": "go test ./internal/orchestrator -run TestAgentSubscription.*WakeText and the agent subscription E2E journey on both projects",
      "surfaces": ["desktop", "phone"]
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'AgentSubscription|Lifecycle')
(cd apps/web && pnpm exec vitest run components/task/chat/messages && pnpm run typecheck && pnpm run i18n:check)
bash scripts/lint-go-changed <changed Go files>
git diff --check
```

Also run the agent subscription E2E journey on desktop and phone.

## Risks

- `task_operations.go` validates every lifecycle prompt. Only
  `origin=agent_subscription` may take the new path.

## Parallelism

`sequential`

## Results

Implemented recipient-aware subscription wake dispatch and the chat/raw-text
presentation.

- `agentSubscriptionRecipient` keeps a promptable subscriber session and picks
  only an eligible session not covered by the subscription as a fallback.
  Dispatch reselection uses that same rule, while PR/MR lifecycle prompts keep
  primary-session reselection.
- When the subscriber ends before dispatch and an unwatched fallback exists,
  the queued wake is requeued once and delivered there. When no eligible
  fallback exists, dispatch reopens the exact occurrence as pending before
  discarding the stale queue reservation.
- Subscription wake headers, guidance and stop hints are inside
  `kandev-system`; the readable line follows them. The chat badge says
  “Subscription” in every locale. The E2E helper reads `raw_content`, checks
  the clean visible line, and verifies the raw view still shows the IDs.

Scenario coverage:

- `TestAgentSubscriptionWakeStaysWithSubscriberWhenTargetIsPrimary` proves a
  promptable subscriber receives the wake while the watched primary queue stays
  empty.
- `TestAgentSubscriptionFallbackWakeReselectsWhenRecipientEndsBeforeDispatch`
  proves dispatch reselects an unwatched replacement and delivers exactly once.
- `TestAgentSubscriptionFallbackWakeReturnsToPendingWithoutEligibleRecipient`
  and `TestAgentSubscriptionFallbackNeverSelectsWatchedSession` prove the wake
  stays pending if only the watched session remains.
- `TestExecuteQueuedMessage_LifecycleReselectsReplacementSession` still covers
  PR/MR primary-session reselection.
- `TestAgentSubscriptionWakeTextNeedsInputGolden`,
  `TestAgentSubscriptionTaskSettledWakeTextGolden`, and the badge test cover
  the system block, readable text and “Subscription” label.
- Desktop and phone E2E journeys verify visible chat after reload, raw view
  IDs and stop hint, and one persisted wake.

The focused recipient regression was also run with only the subscription branch
in `selectLifecyclePromptSession` temporarily removed. It failed because the
watched primary received a queue entry. The branch was restored, and the final
race suite passed.

Verification:

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'AgentSubscription|Lifecycle')
(cd apps/web && pnpm exec vitest run components/task/chat/messages)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/task_operations.go apps/backend/internal/orchestrator/agent_subscriptions_delivery.go apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go apps/backend/internal/orchestrator/agent_subscriptions_recipient_test.go apps/backend/internal/orchestrator/event_handlers_agent.go apps/backend/internal/orchestrator/event_handlers_queue_lifecycle_delivery_test.go
gofmt -d apps/backend/internal/orchestrator/task_operations.go apps/backend/internal/orchestrator/agent_subscriptions_delivery.go apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go apps/backend/internal/orchestrator/agent_subscriptions_recipient_test.go apps/backend/internal/orchestrator/event_handlers_agent.go apps/backend/internal/orchestrator/event_handlers_queue_lifecycle_delivery_test.go
git diff --check
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/agent-subscriptions.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-agent-subscriptions.spec.ts)
```

Results: orchestrator race tests passed; chat-message tests passed (84 files,
929 tests); typecheck, locale integrity, Go lint (`0 issues`), gofmt and diff
check passed. Desktop E2E passed (1 test); phone E2E passed (1 test). The first
phone run timed out because its action row was hidden until the message was
tapped; the helper now reveals it with a touch tap and the rerun passed.
