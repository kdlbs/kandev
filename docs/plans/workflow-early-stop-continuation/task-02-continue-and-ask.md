---
id: "02-continue-and-ask"
specification_version: 1
title: "Continue and ask for help"
status: done
wave: 2
depends_on:
  - "01-step-policy"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-EARLY-STOP-002
  - REQ-TASKS-WORKFLOW-EARLY-STOP-003
acceptance_criteria:
  - AC-TASKS-WORKFLOW-EARLY-STOP-002.1
  - AC-TASKS-WORKFLOW-EARLY-STOP-002.2
  - AC-TASKS-WORKFLOW-EARLY-STOP-002.3
  - AC-TASKS-WORKFLOW-EARLY-STOP-002.4
  - AC-TASKS-WORKFLOW-EARLY-STOP-002.5
  - AC-TASKS-WORKFLOW-EARLY-STOP-002.6
  - AC-TASKS-WORKFLOW-EARLY-STOP-003.1
  - AC-TASKS-WORKFLOW-EARLY-STOP-003.2
  - AC-TASKS-WORKFLOW-EARLY-STOP-003.3
  - AC-TASKS-WORKFLOW-EARLY-STOP-003.4
  - AC-TASKS-WORKFLOW-EARLY-STOP-003.5
system_design:
  - ../../specs/tasks/system-design/workflow-early-stop.md
---

# Task 02: Continue and ask for help

## Summary

Record early stops, continue the step agent when nothing is pending, and ask for help at
the limit.

## In scope

- The stop record, its evaluation, the queue write, the dispatch guard and startup recovery.
- The prompt, the request to the initial agent, and the limit message.

## Out of scope

- Settings UI and notifications.

## Acceptance

- An early stop causes one continuation, and each hold prevents it until it clears.
- Continuation never moves a task or records a signal.
- The limit leads to one request or one message.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/go.mod",
    "apps/backend/internal/externalagent/apiv1/early_stop_nullable_test.go",
    "apps/backend/internal/externalagent/apiv1/oapi-codegen.yaml",
    "apps/backend/internal/mcp/handlers/settings_handlers_test.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers_test.go",
    "apps/backend/internal/orchestrator/initial_submission_recovery.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_auto_merge_test.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite_test.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/messagequeue/types.go",
    "apps/backend/internal/orchestrator/task_create_prompt.go",
    "apps/backend/internal/orchestrator/task_create_prompt_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/task_operations_test.go",
    "apps/backend/internal/task/handlers/message_handlers_queue_on_runtime_unavailable_test.go",
    "apps/backend/internal/task/handlers/message_handlers_queue_suspended.go",
    "apps/backend/internal/orchestrator/early_stop_recipients_test.go",
    "apps/backend/internal/orchestrator/messagequeue/auto_merge.go",
    "apps/backend/internal/orchestrator/messagequeue/compaction_accumulator.go",
    "apps/backend/internal/orchestrator/messagequeue/compaction_scaling_test.go",
    "apps/backend/internal/orchestrator/messagequeue/merge.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_memory.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers_snapshot_test.go",
    "apps/backend/internal/orchestrator/early_stop.go",
    "apps/backend/internal/orchestrator/early_stop_prompt.go",
    "apps/backend/internal/orchestrator/early_stop_test.go",
    "apps/backend/internal/orchestrator/early_stop_worker.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/step_completion_receipt.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_events.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go",
    "apps/backend/internal/orchestrator/event_handlers_lifecycle_dispatch.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/message_meta.go",
    "apps/backend/internal/task/models/workflow_early_stop.go",
    "apps/backend/internal/task/models/workflow_early_stop_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/sqlite/session_early_stop.go",
    "apps/backend/internal/task/repository/sqlite/session_early_stop_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion.go",
    "apps/backend/internal/task/handlers/message_handlers.go"
  ],
  "scenarios": [
    {
      "id": "one-continuation",
      "ac": [
        "AC-TASKS-WORKFLOW-EARLY-STOP-002.1",
        "AC-TASKS-WORKFLOW-EARLY-STOP-002.5",
        "AC-TASKS-WORKFLOW-EARLY-STOP-002.6"
      ],
      "owner": "02-continue-and-ask",
      "setup": "A signal-gated step with a limit of 5, and a sibling session that does not own the step",
      "action": "End turns without a signal, repeat the events, restart before and after the record update, and send a user message first",
      "expected": "At most one prompt per stopped turn, none for the sibling, none after the user message, and no step change",
      "check": "Go orchestrator tests with a real repository and queue",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "holds",
      "ac": [
        "AC-TASKS-WORKFLOW-EARLY-STOP-002.2",
        "AC-TASKS-WORKFLOW-EARLY-STOP-002.3",
        "AC-TASKS-WORKFLOW-EARLY-STOP-002.4"
      ],
      "owner": "02-continue-and-ask",
      "setup": "One case each: question, permission, queued message, background work, registered wait, blocking subscription, message to a sibling, message to another task, cancel, failure, signal, pending completion checks, step change, paused queue",
      "action": "End the turn, then clear the condition where it can clear",
      "expected": "No prompt while held; one prompt after a clearable hold ends without a new turn; none for the others",
      "check": "Table-driven Go orchestrator tests",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "limit-and-help",
      "ac": [
        "AC-TASKS-WORKFLOW-EARLY-STOP-003.1",
        "AC-TASKS-WORKFLOW-EARLY-STOP-003.2",
        "AC-TASKS-WORKFLOW-EARLY-STOP-003.3",
        "AC-TASKS-WORKFLOW-EARLY-STOP-003.4",
        "AC-TASKS-WORKFLOW-EARLY-STOP-003.5"
      ],
      "owner": "02-continue-and-ask",
      "setup": "A limit of 2 with each recipient; an initial agent that is available, ended, or the step agent itself",
      "action": "Stop early three times, send a user message, stop again, and enter the step again",
      "expected": "Prompts are numbered, the third stop asks the right recipient once, and the count resets on the user message and on re-entry",
      "check": "Go orchestrator tests",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the two high-risk scenarios before writing the request for help.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'EarlyStop|MissingSignal|AgentSubscription')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/task/repository/sqlite -run 'EarlyStop')
bash scripts/lint-go-changed apps/backend/internal/orchestrator/early_stop.go apps/backend/internal/task/repository/sqlite/session_early_stop.go
git diff --check
```

## Files likely touched

- The scenario inputs.

## Dependencies

- Task 01, for the policy.

## Risks

- `setSessionWaitingForInput` publishes the state change that triggers evaluation. Write
  the record first, or the stop is missed.
- Evaluation can run inside the completion lock. Follow the subscription delivery path,
  which already queues and drains there.
- A queued sibling message is stored with the queue until dispatch. Check both the queue
  and the messages.

## Parallelism

`sequential`

## Inputs

- `event_handlers_workflow.go`: `prepareEngineTurnCompletion`, `allowEngineSignalCompletion`.
- `step_completion_receipt.go`: `recordMissingSignalOutcome`, called at both points.
- `agent_subscriptions_events.go`: `onAgentSubscriptionSignal`.
- `agent_subscriptions_eval_session.go`: `agentSubscriptionSessionSettled`.
- `event_handlers_lifecycle_dispatch.go`: `queueLifecyclePrompt`, `drainLifecyclePrompt`.
- `step_completion_entry.go`: `committedWorkflowOwnerEntry`, for the step agent.
- `task/repository/sqlite`: `HasWorkflowWaitForTurn`, `GetCurrentWorkflowCompletionEvaluation`.
- `task/models/models.go`: `LoadWorkflowInitialSessionSnapshot`.
- `agent_delivery_missing_signal_test.go`: `TestMissingSignalSettlesTurn`, the test pattern.

## Results

```json
[
  {
    "id": "one-continuation",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty worktree)",
    "digest": "7e40e1e853475af823c6feb92de44aaab8d99e62341d17f3f30f556ecd1ae9d1",
    "observed": "A stopped turn claims one continuation; replayed recovery and subscription events do not queue another, and the task remains on its current step.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/02-one-continuation.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/02-one-continuation.txt": "19bf1fde339418922838847109834f8e7f4a3d627067b246fad017e912e6c87b"
    },
    "verdict": "pass"
  },
  {
    "id": "one-continuation",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf (dirty worktree)",
    "digest": "eb6e50cffbe0fef00e0162b85d67f7d1be45d6863e76007fe2b3b6f96ae14cae",
    "observed": "The refreshed race-enabled orchestrator and SQLite early-stop checks passed for the continuation claim and delivery path.",
    "resolution": "Reran both race suites after the completion-guard queue-drain fix and later shared task API changes.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/02-refresh-current-tree.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/02-refresh-current-tree.txt": "985feb43d2d249937581a8c5f79383355c909c92026e0a479dd74bca99807155"
    },
    "verdict": "pass"
  },
  {
    "id": "holds",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty worktree)",
    "digest": "7e40e1e853475af823c6feb92de44aaab8d99e62341d17f3f30f556ecd1ae9d1",
    "observed": "A paused queue, active wait subscription and queued sibling message hold continuation; a cross-task message cancels the stop, and a user message resets the count and invalidates queued help.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/02-holds.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/02-holds.txt": "db058eccba5cba3c855ab08086888394cf7f890652cbe94aec8ac74cc0003b37"
    },
    "verdict": "pass"
  },
  {
    "id": "holds",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf (dirty worktree)",
    "digest": "eb6e50cffbe0fef00e0162b85d67f7d1be45d6863e76007fe2b3b6f96ae14cae",
    "observed": "The refreshed race-enabled orchestrator and SQLite early-stop checks passed for blocked queues, active waits, queued sibling messages and user-message resets.",
    "resolution": "Reran both race suites after the completion-guard queue-drain fix and later shared task API changes.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/02-refresh-current-tree.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/02-refresh-current-tree.txt": "985feb43d2d249937581a8c5f79383355c909c92026e0a479dd74bca99807155"
    },
    "verdict": "pass"
  },
  {
    "id": "limit-and-help",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty worktree)",
    "digest": "7e40e1e853475af823c6feb92de44aaab8d99e62341d17f3f30f556ecd1ae9d1",
    "observed": "Continuations stop at the configured limit. One help request goes to an available initial agent; otherwise a status message asks the user. A user reply invalidates queued help.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/02-limit-and-help.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/02-limit-and-help.txt": "d3b9002f8881e8db9d742ed3f0fdc8ed697a8bb2a791973140f74d850f1a70f7"
    },
    "verdict": "pass"
  },
  {
    "id": "limit-and-help",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf (dirty worktree)",
    "digest": "eb6e50cffbe0fef00e0162b85d67f7d1be45d6863e76007fe2b3b6f96ae14cae",
    "observed": "The refreshed race-enabled orchestrator and SQLite early-stop checks passed for the continuation limit, initial-agent help routing and user help fallback.",
    "resolution": "Reran both race suites after the completion-guard queue-drain fix and later shared task API changes.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/02-refresh-current-tree.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/02-refresh-current-tree.txt": "985feb43d2d249937581a8c5f79383355c909c92026e0a479dd74bca99807155"
    },
    "verdict": "pass"
  },
  {
    "id": "one-continuation",
    "attempt": 3,
    "revision": "e43b69216cdf63404d865680ca625c67030ef376 (dirty worktree)",
    "digest": "1fa204a27a99f217c6b8c550457baa69f4c0a4c8a14c1664f13eb3cff08b3f6c",
    "observed": "One continuation per stopped turn, with step badge metadata, including repeated events and the race detector.",
    "resolution": "Reran after the review fixes changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt": "ed74106746f7c5d9046c1407bec6f3e6ed0f9ee7664e93936c5cfdfe0ec6ccc2"
    },
    "verdict": "pass"
  },
  {
    "id": "holds",
    "attempt": 3,
    "revision": "e43b69216cdf63404d865680ca625c67030ef376 (dirty worktree)",
    "digest": "1fa204a27a99f217c6b8c550457baa69f4c0a4c8a14c1664f13eb3cff08b3f6c",
    "observed": "Every hold passed, including a sibling message delivered after the stopped turn and a message still queued in another task.",
    "resolution": "Reran after the review fixes changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt": "ed74106746f7c5d9046c1407bec6f3e6ed0f9ee7664e93936c5cfdfe0ec6ccc2"
    },
    "verdict": "pass"
  },
  {
    "id": "limit-and-help",
    "attempt": 3,
    "revision": "e43b69216cdf63404d865680ca625c67030ef376 (dirty worktree)",
    "digest": "1fa204a27a99f217c6b8c550457baa69f4c0a4c8a14c1664f13eb3cff08b3f6c",
    "observed": "The limit message, initial-agent request and user fallback passed with the approved copy.",
    "resolution": "Reran after the review fixes changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt": "ed74106746f7c5d9046c1407bec6f3e6ed0f9ee7664e93936c5cfdfe0ec6ccc2"
    },
    "verdict": "pass"
  },
  {
    "id": "one-continuation",
    "attempt": 4,
    "revision": "f2565e2d31c8d6e8a652c9b1dd71ef0cf827d182 (dirty worktree)",
    "digest": "cbb0b36e903ec73601d9e3d893f0b93588ffddd77f79d91e4af7564210a7304d",
    "observed": "The orchestrator early-stop, missing-signal, and subscription race regression tests passed.",
    "resolution": "Reran all runtime early-stop scenario groups after the nullable schema and generated API test changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-02.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-02.txt": "d8548489355841b8c944015546a6a08af2f99c825fa6e11cc5e0636de2f9b2aa"
    }
  },
  {
    "id": "holds",
    "attempt": 4,
    "revision": "f2565e2d31c8d6e8a652c9b1dd71ef0cf827d182 (dirty worktree)",
    "digest": "cbb0b36e903ec73601d9e3d893f0b93588ffddd77f79d91e4af7564210a7304d",
    "observed": "The orchestrator hold-condition race tests and SQLite early-stop repository race tests passed.",
    "resolution": "Reran all runtime early-stop scenario groups after the nullable schema and generated API test changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-02.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-02.txt": "d8548489355841b8c944015546a6a08af2f99c825fa6e11cc5e0636de2f9b2aa"
    }
  },
  {
    "id": "limit-and-help",
    "attempt": 4,
    "revision": "f2565e2d31c8d6e8a652c9b1dd71ef0cf827d182 (dirty worktree)",
    "digest": "cbb0b36e903ec73601d9e3d893f0b93588ffddd77f79d91e4af7564210a7304d",
    "observed": "The orchestrator early-stop limit and help-routing regression tests passed.",
    "resolution": "Reran all runtime early-stop scenario groups after the nullable schema and generated API test changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-02.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-02.txt": "d8548489355841b8c944015546a6a08af2f99c825fa6e11cc5e0636de2f9b2aa"
    }
  }
]
```
