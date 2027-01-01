---
id: "01-exclude-watcher"
specification_version: 1
title: "Exclude the watcher from own-task events"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.1
  - AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.2
  - AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.3
  - AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.4
system_design:
  - ../../specs/tasks/system-design/agent-subscription-own-task.md
---

# Task 01: Exclude the watcher from own-task events

## Summary

Evaluate an own-task watch without the watcher's session. Watches from other tasks
do not change.

## In scope

- Settled counts, the cycle key, the admission baseline, and `needs_input` and
  `failed` fan-out.

## Out of scope

- Session targets, change requests, delivery, and wake text.

## Acceptance

- A settled sibling wakes the watcher once. The watcher's following turns do not.
- A watch from another task still counts every session.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go","apps/backend/internal/orchestrator/agent_subscriptions_events.go","apps/backend/internal/orchestrator/agent_subscriptions_state.go","apps/backend/internal/orchestrator/agent_subscriptions.go","apps/backend/internal/orchestrator/agent_subscriptions_own_task_test.go","apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go","apps/backend/internal/orchestrator/agent_subscriptions_events_test.go"],"scenarios":[{"id":"no-self-wake","ac":["AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.1","AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.2","AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.4"],"owner":"01-exclude-watcher","setup":"One task with a watcher and a sibling; an observe watch on the own task and one from another task","action":"Settle the sibling, then complete two watcher turns, then a new sibling turn","expected":"The own-task watch wakes once, stays at one through the watcher turns, then wakes again; the other watch counts every cycle","check":"Focused Go tests in internal/orchestrator, first run failing on the old code","surfaces":[],"risk":"high","cadence":"early"},{"id":"own-events-ignored","ac":["AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.3"],"owner":"01-exclude-watcher","setup":"An own-task watch for needs_input and failed","action":"Raise a question and a failure in the watcher, then in the sibling","expected":"Only the sibling's events wake the watcher","check":"Focused Go tests in internal/orchestrator","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'AgentSubscription')
bash scripts/lint-go-changed apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go apps/backend/internal/orchestrator/agent_subscriptions_events.go
git diff --check
```

## Files likely touched

- The scenario inputs.

## Dependencies

None.

## Risks

- Sharing one computed result across all subscriptions hides the exclusion.

## Parallelism

`sequential`

## Inputs

- `agent_subscriptions_eval_session.go`: `evaluateSettledTaskSubscriptions`,
  `agentSubscriptionTaskSettled`.
- `agent_subscriptions_events.go`: `recordAgentSubscriptionEventForTargets`.
- `agent_subscriptions_state.go`: the admission baseline and current state. Find
  every other caller of `agentSubscriptionTaskSettled` before changing its signature.
- `agent_subscriptions_delivery_test.go`: `newLifecycleDeliveryFixture`, and
  `TestAgentSubscriptionTaskTargetSettledCyclesAndBlockers` as the pattern.

## Results

```json
[
  {
    "id": "no-self-wake",
    "attempt": 1,
    "revision": "a26fdb844b+dirty-worktree",
    "digest": "d77d100a0fdd11144267785d51024c9e178d597b364e3435b93155592bf07d02",
    "observed": "The focused race tests pass. Same-task watchers are omitted from settled-cycle keys and admission baselines. Watcher follow-up turns do not repeat a wake, a later sibling turn does, and the existing external watcher case still counts every target session.",
    "evidence": [
      "docs/plans/agent-subscription-own-task/evidence/implementation-results.md"
    ],
    "sha256": {
      "docs/plans/agent-subscription-own-task/evidence/implementation-results.md": "ab39f91d41df8d3c5a598d27585b87aa66f4213adfb11191691032abbfcc64d3"
    },
    "verdict": "pass"
  },
  {
    "id": "own-events-ignored",
    "attempt": 1,
    "revision": "a26fdb844b+dirty-worktree",
    "digest": "d77d100a0fdd11144267785d51024c9e178d597b364e3435b93155592bf07d02",
    "observed": "Same-task needs_input and failed events from the watcher are ignored, while sibling events are recorded and delivered.",
    "evidence": [
      "docs/plans/agent-subscription-own-task/evidence/implementation-results.md"
    ],
    "sha256": {
      "docs/plans/agent-subscription-own-task/evidence/implementation-results.md": "ab39f91d41df8d3c5a598d27585b87aa66f4213adfb11191691032abbfcc64d3"
    },
    "verdict": "pass"
  },
  {
    "id": "no-self-wake",
    "attempt": 2,
    "revision": "9acfe0cd3129e4e575b7b3029c9443cbc1807408",
    "digest": "8e7e62a0de64cf7c8965836bc5b6e510c6b34517fcc19c8d47bb580749887f41",
    "observed": "Watcher turns caused no wake, sibling cycles did, and another task's watch was unchanged.",
    "resolution": "Reran after the admission state fix changed the inputs.",
    "evidence": [
      "docs/plans/agent-subscription-own-task/evidence/02-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/agent-subscription-own-task/evidence/02-review-qa.txt": "caf9839951a7a75eb319b6b5dd857a948217e659790f612b664b1683eb6375fa"
    },
    "verdict": "pass"
  },
  {
    "id": "own-events-ignored",
    "attempt": 2,
    "revision": "9acfe0cd3129e4e575b7b3029c9443cbc1807408",
    "digest": "8e7e62a0de64cf7c8965836bc5b6e510c6b34517fcc19c8d47bb580749887f41",
    "observed": "Only the sibling's question and failure woke the watcher.",
    "resolution": "Reran after the admission state fix changed the inputs.",
    "evidence": [
      "docs/plans/agent-subscription-own-task/evidence/02-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/agent-subscription-own-task/evidence/02-review-qa.txt": "caf9839951a7a75eb319b6b5dd857a948217e659790f612b664b1683eb6375fa"
    },
    "verdict": "pass"
  }
]
```
