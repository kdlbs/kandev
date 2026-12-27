---
id: "01-subscription-core"
specification_version: 1
title: "Subscription core and session events"
status: paused
pause_reason: "Both PostgreSQL tests passed on prior PR head 252c2d42d8 in Actions run 51766786562; test-level CI evidence is still required for the merged candidate."
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-002
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.6
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.6
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.7
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
---

# Task 01: Subscription core and session events

## Approved continuation

The [reliability package](../agent-subscription-reliability/plan.md) owns the
2026-12-26 mode, cycle, retry and coalescing changes. Revalidate this order's
affected scenarios against that contract before completion; existing Results
prove earlier inputs only. Preserve the existing deferred work and CI gates.

## Summary

Add the `agent_subscriptions` store with atomic admission, and an
orchestrator subscription service. The service evaluates settled as a
current-state predicate per activity cycle, records durable occurrences
before queueing, fences ended rows at dispatch and recovers after restart.

## In scope

- Model, SQLite and PostgreSQL store, canonical `target_key`, schema,
  indexes and the admission transaction with the workspace advisory lock.
  The table includes the plugin columns (`plugin_installation_id`,
  `target_label`, `target_ref`), the `(plugin_installation_id, status)`
  index, the `plugin` kind and the `source_removed` reason from the start,
  so task 07 needs no migration.
- Service methods used by task 02: admit, end, list.
- Session and task evaluator: settled predicate, blocker-clear re-checks,
  cycle keys, input, failure and terminal events.
- Occurrence recording, recipient resolution with pending-without-recipient,
  and the enqueue, mark, drain order. This splits `queueAndDrainLifecyclePrompt`
  into `queueLifecyclePrompt` and `drainLifecyclePrompt` without changing
  existing callers.
- Non-terminal and terminal ends, queued-entry removal, and the shared
  `guardAgentSubscriptionDispatch` in both
  `executeQueuedMessageWithReservation` and
  `executeQueuedPassthroughMessageWithReservation`.
- Cleanup on subscriber task archive (`task.updated` with `archived_at`) and
  delete, and the transfer end inside `Repository.TransferTask`.
- Startup reconciliation, except the change-request link reconciliation,
  which task 03 adds.
- The `agent_subscription.changed` bus event with `workspace_id` and
  `revision`. Task 04 forwards it to the web.
- Expvar metrics and the `docs/agent-observability.md` entry.

## Out of scope

- MCP tools (task 02), change-request targets (task 03), HTTP and UI
  (task 04).

## Acceptance

- Settled fires exactly once per activity cycle under any order of blocker
  clearing, and never for a superseded cycle.
- No wake of an ended row is dispatched, except its own terminal notice.
- Restart recovery delivers missed events, including terminal notices, with
  at most the single documented repeat. Running it twice sends nothing more.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/agent_subscription.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_queue.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_end_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_reconciliation_test.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_agent_subscriptions_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_state.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_no_runtime_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_admission_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_events.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_events_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_failure_paths_test.go",
    "apps/backend/internal/orchestrator/repo_double_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_lifecycle_dispatch.go",
    "apps/backend/internal/orchestrator/event_handlers_github_pr_automation.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/events/occurrence/notification.go",
    "apps/backend/internal/events/occurrence/notification_test.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/notification_webpush.go",
    "apps/backend/internal/task/repository/repoerrors/errors.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/requiredstores/catalog_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/orchestrator/parked_projection.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_metrics.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "docs/agent-observability.md"
  ],
  "scenarios": [
    {
      "id": "settled-cycles",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.6"
      ],
      "owner": "01-subscription-core",
      "risk": "high",
      "cadence": "early",
      "setup": "Real SQLite task, queue and subscription stores. Session A subscribes to session B settled and to B's task settled. The task has two sessions whose turn IDs sort in reverse of completion order.",
      "action": "Run repeated busy-to-settled cycles on both sessions. Block B with its own watch plus a queued message and clear them in each order. Block B with a pending clarification, a pending permission and parking on background work. Start a successor turn on B before the last blocker clears. End B's last watch with a terminal event, with and without an eligible recipient for its notice. End one turn with a recoverable failure. Cancel the task's last active session while the other has ended.",
      "expected": "One session settled wake and one task settled wake per activity cycle, including cycles ended by the lower-sorted turn. None while any blocker remains, including B's undelivered terminal notice; settled fires only after that notice is discarded or its turn has completed. None for the superseded cycle; the successor fires once. The recoverable failure yields failed only. Cancelling the last active session yields no task settled.",
      "check": "go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'",
      "surfaces": []
    },
    {
      "id": "admission-races",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-001.4"],
      "owner": "01-subscription-core",
      "risk": "high",
      "cadence": "early",
      "setup": "Real store on SQLite. A session with 19 active rows, and two sessions in different tasks.",
      "action": "Admit each target kind twice. Race the 20th and 21st admissions. Re-subscribe to an existing target at 20. Race reciprocal settled admissions between the two sessions, and between a session and the other session's task. Have A watch B for failed, B watch A for settled, then A re-subscribe to B adding settled.",
      "expected": "One active row per target key. Exactly 20 active rows. Re-subscribe at the cap updates events. Exactly one of each reciprocal pair is accepted. The upgrade adding settled is rejected and A's row keeps failed only.",
      "check": "go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'",
      "surfaces": []
    },
    {
      "id": "admission-postgres",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-001.4"],
      "owner": "01-subscription-core",
      "setup": "Real SQLite subscription store with sessions at the admission limit and reciprocal settled watches",
      "action": "Admit target rows concurrently, re-subscribe at the cap, and race reciprocal settled subscriptions",
      "expected": "Unique target keys, the active-subscription cap and reciprocal settled exclusion hold",
      "check": "go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$'",
      "surfaces": [],
      "ci": {
        "workflow": "backend-tests.yml",
        "job": "Backend Postgres (3)",
        "step": "Run fixed PostgreSQL 16 persistence gates",
        "approval": {
          "approved_by": "user",
          "scope": "delivery",
          "rationale": "The user explicitly requested exact-head PostgreSQL admission evidence before merge."
        },
        "go": {
          "artifact": "postgres-repository-3",
          "report": "results.jsonl",
          "package": "github.com/kandev/kandev/internal/task/repository/sqlite",
          "tests": ["TestAgentSubscriptionAdmissionPostgres"]
        }
      }
    },
    {
      "id": "store-postgres",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-001.4"],
      "owner": "01-subscription-core",
      "setup": "A fresh local SQLite database using the subscription schema",
      "action": "Construct the repository and inspect the subscription schema",
      "expected": "The schema initializes with the expected subscription table and indexes.",
      "check": "go test ./internal/task/repository/sqlite -run '^TestAgentSubscriptionSchemaFreshDB$'",
      "surfaces": [],
      "ci": {
        "workflow": "backend-tests.yml",
        "job": "Backend Postgres (1)",
        "step": "Run fixed PostgreSQL 16 persistence gates",
        "approval": {
          "approved_by": "user",
          "scope": "delivery",
          "rationale": "The user explicitly requested exact-head PostgreSQL store evidence before merge."
        },
        "go": {
          "artifact": "postgres-repository-1",
          "report": "results.jsonl",
          "package": "github.com/kandev/kandev/internal/task/repository/sqlite",
          "tests": ["TestAgentSubscriptionStorePostgres"]
        }
      }
    },
    {
      "id": "session-task-events",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.5"
      ],
      "owner": "01-subscription-core",
      "setup": "Session and task targets with all events requested, one row requesting only settled, and a terminal target session without a live runtime execution",
      "action": "Publish clarification, permission, turn-failed, completed, cancelled, session-removed, task-archived and task-deleted signals, repeating each once. Reconcile a needs_input subscription with no runtime, then settle a session whose permission lookup reports no runtime.",
      "expected": "One event per occurrence. Ended always fires as a terminal notice and ends the row. Missing runtime executions do not fail baseline permission checks or prevent a completed session from settling.",
      "check": "go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'",
      "surfaces": []
    },
    {
      "id": "delivery-fencing",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.7"
      ],
      "owner": "01-subscription-core",
      "risk": "high",
      "cadence": "early",
      "setup": "Real queue with a busy subscriber, run once with a structured session and once with a passthrough session. Variants with the subscriber completed, with no eligible session, with a wake already reserved for dispatch, and with a turn-complete drain racing the mark step.",
      "action": "Queue wakes while the subscriber is busy. Then unsubscribe, remove, archive the subscriber task, or transfer either task. Drain the queue. Separately end a target while a wake is queued.",
      "expected": "Running subscriber: queued only. Idle: next turn starts, and only after the mark commits. Same-kind event replaces the queued wake. Completed subscriber: fallback recipient is recorded. No eligible session: the wake stays pending and is delivered when one appears. After a non-terminal end, no stale wake is dispatched on either session kind, including the reserved one. The terminal ended notice is delivered. The racing drain delivers exactly once. Wake text matches the contract golden for settled, needs_input, failed and ended: a header with subscription, event and occurrence IDs, a label and detail line, the stop hint or Subscription ended, within 600 characters. Existing PR and MR lifecycle delivery tests pass unchanged.",
      "check": "go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions",
      "surfaces": []
    },
    {
      "id": "restart-recovery",
      "ac": ["AC-TASKS-AGENT-SUBSCRIPTIONS-004.6"],
      "owner": "01-subscription-core",
      "risk": "high",
      "cadence": "early",
      "setup": "Stop the service at each crash point: after record and before queue, and after queue and before mark, both with the entry still queued and with it already drained. Separately delete or archive a target task and session while stopped, and let a target settle or fail while stopped.",
      "action": "Start reconciliation, then run it a second time. Count the messages actually persisted in each recipient session.",
      "expected": "Missed events and ended notices are delivered through the normal path. Record-before-queue yields one message. Queue-before-mark yields one message if still queued, or at most one repeat with the same occurrence ID if already drained. The second run adds no messages.",
      "check": "go test ./internal/orchestrator -run TestAgentSubscriptionReconcile",
      "surfaces": []
    }
  ]
}
```

## Verification

The `settled-cycles`, `admission-races`, `delivery-fencing` and
`restart-recovery` scenarios are early checkpoints. Run them before task 02 starts. Apply the
[lifecycle evidence checklist](../../../.agents/skills/tdd/references/lifecycle-evidence.md)
and record its mapping in Results. Plausible failures:

- A task settled wake is skipped because the new cycle ended on a session
  with a lower turn ID.
- A removed subscription's wake is dispatched because it was already
  reserved.

Assert persisted messages, not only queue calls.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/task/repository/sqlite -run 'TestAgentSubscription')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestAgentSubscription|TestQueuedLifecycleDelivery')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/task/repository/sqlite -run 'TestTransferTask')
bash scripts/lint-go-changed apps/backend/internal/task/models/agent_subscription.go apps/backend/internal/task/repository/sqlite/agent_subscriptions.go apps/backend/internal/task/repository/sqlite/agent_subscriptions_queue.go apps/backend/internal/task/repository/sqlite/base_schema.go apps/backend/internal/task/repository/sqlite/base_migrations.go apps/backend/internal/task/repository/sqlite/task_transfer.go apps/backend/internal/orchestrator/agent_subscriptions.go apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go apps/backend/internal/orchestrator/agent_subscriptions_delivery.go apps/backend/internal/orchestrator/agent_subscriptions_events.go apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go apps/backend/internal/orchestrator/agent_subscriptions_metrics.go apps/backend/internal/orchestrator/event_handlers_agent.go apps/backend/internal/orchestrator/event_handlers_lifecycle_dispatch.go apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go
git diff --check
```

The PostgreSQL gate runs in GitHub Actions on the exact PR head. Do not start a
local PostgreSQL or Docker container. The prior PR head `252c2d42d8` passed
both tests in run `51766786562`; this does not replace confirmation on the
merged candidate.

## Files likely touched

See the scenario inputs.

## Dependencies

None.

## Risks

- The dispatch guard sits on both shared queue consumers. It must leave other
  lifecycle origins untouched; run the existing queue lifecycle delivery
  tests.
- Splitting `queueAndDrainLifecyclePrompt` must keep the PR and MR callers'
  drain timing unchanged.
- The clarification and permission occurrence helpers live in `backendapp`.
  Move them to a shared package instead of copying them.
- Keep evaluator handlers non-blocking and never end a row on a transient
  read error.

## Parallelism

`sequential`

## Inputs

- Requirement sections 001.4, 002 and 004. System design sections Admission,
  Session and task evaluation, Occurrences and delivery, Ending and fencing,
  Failure and recovery, Persistence.
- Patterns: `dispatchTaskPRAgentPrompt`, `queueAndDrainLifecyclePrompt`,
  `DiscardLifecycleReservation` and
  `event_handlers_queue_lifecycle_delivery_test.go`.

## Review corrections (2026-12-26)

Review correction on 2026-12-26 (working tree over `6526f006f7`):
The existing lifecycle test reproduced subscriber deletion retaining the row
(`sql.ErrNoRows` expected, but the read succeeded). The task-deleted handler
now calls the existing store deletion method after ending outbound watches;
target deletion still retains terminal history for the surviving subscriber.
This restores the deletion behavior specified in the system design without
changing subscription ownership or settlement semantics. The focused
orchestrator and SQLite subscription/lifecycle suites passed again under
`-race -count=1`; existing restart, terminal-notice, transfer and dispatch
fencing cases remain green.

The red PostgreSQL 18 SSO job on head `6526f006f7` failed in
`TestOfflineRecoveryPostgresFence/exclusive-commit`: the fixture reported
"target database still has backend activity" before recovery. This is outside
the subscription store; it remains a CI blocker and was not silently retried
or changed. The full package implementation handoff remains blocked by its
existing deferred orders and evidence gaps.

## Results

The implementation was present at session resume. This continuation added a
stable occurrence key for a FAILED session without a turn and its regression
test after independent review. The test reproduced repeated wakes before the
fix: one pre-existing failure changed wake count from 0 to 1 after an unrelated
primary change, and one live failure changed from 1 to 2. Both remained stable
after switching the key to `CompletedAt`. The first changed-Go lint run
reported complexity, repeated-string, staticcheck and unused-code findings.
Refactoring those functions and removing unused helpers led to a final lint
result of `0 issues`.

The PostgreSQL gate is hosted on the exact PR head; no local database or
container was started. Both tests passed on prior PR head `252c2d42d8` in
Actions run `51766786562`: `TestAgentSubscriptionAdmissionPostgres` in
`postgres-repository-3` and `TestAgentSubscriptionStorePostgres` in
`postgres-repository-1`. That candidate predates the merge with `main`, so
the current scenario remains blocked until both tests pass on the merged PR
head. The five other local scenarios were rerun under the race detector
after the delivery and reconciliation fixes.

```json
[
  {"id":"settled-cycles","attempt":1,"revision":"92c6d383c650 + working tree","digest":"b2a3c5bca1d6bf317d4d0dc856910f76dd7e59f2ea2e942fb3a5f7b73cc540bc","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go","apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go"],"sha256":{"apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go":"5e77348776744e04cab72c950b40bbdf3aa42dcaa428f7e5039f8e5cbb44b657","apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go":"504c6eee3cc4c3f18db657a1c5f1df538818d7fa800f77e9435f2f4d58ed6187"},"verdict":"pass"},
  {"id":"admission-races","attempt":1,"revision":"92c6d383c650 + working tree","digest":"b2a3c5bca1d6bf317d4d0dc856910f76dd7e59f2ea2e942fb3a5f7b73cc540bc","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go","apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go"],"sha256":{"apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go":"6fb75535cc722721754684f92997283c674fa92628e11b10beff7afaf2b7e893","apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go":"5e77348776744e04cab72c950b40bbdf3aa42dcaa428f7e5039f8e5cbb44b657"},"verdict":"pass"},
  {"id":"admission-postgres","attempt":1,"revision":"92c6d383c650 + working tree","digest":"b2a3c5bca1d6bf317d4d0dc856910f76dd7e59f2ea2e942fb3a5f7b73cc540bc","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$'","observed":"Blocked: KANDEV_TEST_POSTGRES_DSN is unset and no approved disposable DSN is available. Do not start a local container without user approval. The postgres-boot CI job explicitly runs ./internal/task/repository/sqlite; TestAgentSubscriptionAdmissionPostgres and TestAgentSubscriptionStorePostgres remain pending that job.","evidence":["apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",".github/workflows/backend-tests.yml"],"sha256":{"apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go":"6fb75535cc722721754684f92997283c674fa92628e11b10beff7afaf2b7e893",".github/workflows/backend-tests.yml":"c8b76e3bd9a07126183439a109c714fe5459299b309a3d4b9a6a90bf240f5af4"},"verdict":"blocked"},
  {"id":"session-task-events","attempt":1,"revision":"92c6d383c650 + working tree","digest":"b2a3c5bca1d6bf317d4d0dc856910f76dd7e59f2ea2e942fb3a5f7b73cc540bc","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/orchestrator/agent_subscriptions_events_test.go"],"sha256":{"apps/backend/internal/orchestrator/agent_subscriptions_events_test.go":"b0dea23b7662f571ae1e417ab8eb5e4b67104134722c2dadee0b6d5885bb778a"},"verdict":"pass"},
  {"id":"delivery-fencing","attempt":1,"revision":"92c6d383c650 + working tree","digest":"b2a3c5bca1d6bf317d4d0dc856910f76dd7e59f2ea2e942fb3a5f7b73cc540bc","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go","apps/backend/internal/task/repository/sqlite/task_transfer_agent_subscriptions_test.go"],"sha256":{"apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go":"504c6eee3cc4c3f18db657a1c5f1df538818d7fa800f77e9435f2f4d58ed6187","apps/backend/internal/task/repository/sqlite/task_transfer_agent_subscriptions_test.go":"1eeee213bef6bdbde51ca0f27245ca946da560c1c4241ad390847d60ee6aad18"},"verdict":"pass"},
  {"id":"restart-recovery","attempt":1,"revision":"92c6d383c650 + working tree","digest":"b2a3c5bca1d6bf317d4d0dc856910f76dd7e59f2ea2e942fb3a5f7b73cc540bc","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/orchestrator/agent_subscriptions_reconcile_test.go"],"sha256":{"apps/backend/internal/orchestrator/agent_subscriptions_reconcile_test.go":"8153d796b49a4a29b27fbdcc170c0ccc3c5a4e34b68f4307c01c50bad88d5eee"},"verdict":"pass"},
  {"id":"settled-cycles","attempt":2,"revision":"92c6d383c650 + working tree","digest":"e373c82b5659c2e805498dd13e784106ec30fb0ef21d845f5e121d68382262b9","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go","apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log"],"sha256":{"apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go":"69f3835d9fb15331f5066acb47bf5704f0eaece720f7cbdc4438f8070ed93cce","apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go":"53c6f375e4e2ddb0e928cd2c4b68f43aaabeb200b054d1156d9ae3581aeba7ec","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log":"70b0bc524481cfb459f39b654ec4547f7ce6e2da75c7f08b2edded956fd0e8c6"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":2,"revision":"92c6d383c650 + working tree","digest":"e373c82b5659c2e805498dd13e784106ec30fb0ef21d845f5e121d68382262b9","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go","apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log"],"sha256":{"apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go":"6fb75535cc722721754684f92997283c674fa92628e11b10beff7afaf2b7e893","apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go":"69f3835d9fb15331f5066acb47bf5704f0eaece720f7cbdc4438f8070ed93cce","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log":"70b0bc524481cfb459f39b654ec4547f7ce6e2da75c7f08b2edded956fd0e8c6"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-postgres","attempt":2,"revision":"92c6d383c650 + working tree","digest":"e373c82b5659c2e805498dd13e784106ec30fb0ef21d845f5e121d68382262b9","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$'","observed":"Blocked: KANDEV_TEST_POSTGRES_DSN is unset and no approved disposable DSN is available. The postgres-boot CI job covers both TestAgentSubscriptionAdmissionPostgres and TestAgentSubscriptionStorePostgres; no CI result exists for this working revision.","evidence":["apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",".github/workflows/backend-tests.yml"],"sha256":{"apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go":"6fb75535cc722721754684f92997283c674fa92628e11b10beff7afaf2b7e893",".github/workflows/backend-tests.yml":"c8b76e3bd9a07126183439a109c714fe5459299b309a3d4b9a6a90bf240f5af4"},"verdict":"blocked","resolution":"Still blocked locally; retain this scenario for the postgres-boot CI result on the PR head."},
  {"id":"session-task-events","attempt":2,"revision":"92c6d383c650 + working tree","digest":"e373c82b5659c2e805498dd13e784106ec30fb0ef21d845f5e121d68382262b9","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/orchestrator/agent_subscriptions_events_test.go","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log"],"sha256":{"apps/backend/internal/orchestrator/agent_subscriptions_events_test.go":"8525bf10a498493f5c92c4404f02a1b95d197848707075e6f4450dcaed537914","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log":"70b0bc524481cfb459f39b654ec4547f7ce6e2da75c7f08b2edded956fd0e8c6"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":2,"revision":"92c6d383c650 + working tree","digest":"e373c82b5659c2e805498dd13e784106ec30fb0ef21d845f5e121d68382262b9","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go","apps/backend/internal/task/repository/sqlite/task_transfer_agent_subscriptions_test.go","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log"],"sha256":{"apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go":"53c6f375e4e2ddb0e928cd2c4b68f43aaabeb200b054d1156d9ae3581aeba7ec","apps/backend/internal/task/repository/sqlite/task_transfer_agent_subscriptions_test.go":"a6d716ac8880e13cc6737b7164f9af9fef20b2ecf575af4234e0c56d3fa5ea98","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log":"70b0bc524481cfb459f39b654ec4547f7ce6e2da75c7f08b2edded956fd0e8c6"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":2,"revision":"92c6d383c650 + working tree","digest":"e373c82b5659c2e805498dd13e784106ec30fb0ef21d845f5e121d68382262b9","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["apps/backend/internal/orchestrator/agent_subscriptions_reconcile_test.go","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log"],"sha256":{"apps/backend/internal/orchestrator/agent_subscriptions_reconcile_test.go":"f4729f64022d7ebd5dd8828eb44916867d0ce7b8bf2eede75d108289ee74bccb","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-test.LkE1Y4rM.log":"70b0bc524481cfb459f39b654ec4547f7ce6e2da75c7f08b2edded956fd0e8c6"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":3,"revision":"92c6d383c650 + working tree","digest":"640e9f2f970a7ed274f409737ce298fd553d54b5dee7e83877ba07d804be5b00","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log":"87edb3a0bc6d8e84c429a35bd41aba4614951aead7dd5058a5ee5ad20ac877d0"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":3,"revision":"92c6d383c650 + working tree","digest":"640e9f2f970a7ed274f409737ce298fd553d54b5dee7e83877ba07d804be5b00","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log":"87edb3a0bc6d8e84c429a35bd41aba4614951aead7dd5058a5ee5ad20ac877d0"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-postgres","attempt":3,"revision":"92c6d383c650 + working tree","digest":"640e9f2f970a7ed274f409737ce298fd553d54b5dee7e83877ba07d804be5b00","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$'","observed":"Blocked: KANDEV_TEST_POSTGRES_DSN is unset and no approved disposable DSN is available. The postgres-boot CI job covers both TestAgentSubscriptionAdmissionPostgres and TestAgentSubscriptionStorePostgres; no CI result exists for this working revision.","evidence":["apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",".github/workflows/backend-tests.yml"],"sha256":{"apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go":"6fb75535cc722721754684f92997283c674fa92628e11b10beff7afaf2b7e893",".github/workflows/backend-tests.yml":"c8b76e3bd9a07126183439a109c714fe5459299b309a3d4b9a6a90bf240f5af4"},"verdict":"blocked","resolution":"Still blocked locally; wait for postgres-boot evidence on the PR head and do not start a local container without approval."},
  {"id":"session-task-events","attempt":3,"revision":"92c6d383c650 + working tree","digest":"640e9f2f970a7ed274f409737ce298fd553d54b5dee7e83877ba07d804be5b00","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log":"87edb3a0bc6d8e84c429a35bd41aba4614951aead7dd5058a5ee5ad20ac877d0"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":3,"revision":"92c6d383c650 + working tree","digest":"640e9f2f970a7ed274f409737ce298fd553d54b5dee7e83877ba07d804be5b00","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log":"87edb3a0bc6d8e84c429a35bd41aba4614951aead7dd5058a5ee5ad20ac877d0"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":3,"revision":"92c6d383c650 + working tree","digest":"640e9f2f970a7ed274f409737ce298fd553d54b5dee7e83877ba07d804be5b00","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log":"87edb3a0bc6d8e84c429a35bd41aba4614951aead7dd5058a5ee5ad20ac877d0"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":4,"revision":"92c6d383c650 + working tree","digest":"4643fec0677e1b3a5953283e9c3d4daeb175b9b35c83bdb528762698c92b5ce1","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":4,"revision":"92c6d383c650 + working tree","digest":"4643fec0677e1b3a5953283e9c3d4daeb175b9b35c83bdb528762698c92b5ce1","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-postgres","attempt":4,"revision":"92c6d383c650 + working tree","digest":"4643fec0677e1b3a5953283e9c3d4daeb175b9b35c83bdb528762698c92b5ce1","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$'","observed":"Blocked: KANDEV_TEST_POSTGRES_DSN is unset and no approved disposable DSN is available. The postgres-boot CI job covers both PostgreSQL scenarios; no CI result exists for this working revision.","evidence":["apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",".github/workflows/backend-tests.yml"],"sha256":{"apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go":"6fb75535cc722721754684f92997283c674fa92628e11b10beff7afaf2b7e893",".github/workflows/backend-tests.yml":"c8b76e3bd9a07126183439a109c714fe5459299b309a3d4b9a6a90bf240f5af4"},"verdict":"blocked","resolution":"Keep the gate open until the PR-head postgres-boot run proves both tests executed and passed."},
  {"id":"session-task-events","attempt":4,"revision":"92c6d383c650 + working tree","digest":"4643fec0677e1b3a5953283e9c3d4daeb175b9b35c83bdb528762698c92b5ce1","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":4,"revision":"92c6d383c650 + working tree","digest":"4643fec0677e1b3a5953283e9c3d4daeb175b9b35c83bdb528762698c92b5ce1","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":4,"revision":"92c6d383c650 + working tree","digest":"4643fec0677e1b3a5953283e9c3d4daeb175b9b35c83bdb528762698c92b5ce1","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":5,"revision":"92c6d383c650 + working tree","digest":"6ae9e3a60153c2270a2b7ceb77ee04262d5b6de509e1b61416779283d68178dd","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":5,"revision":"92c6d383c650 + working tree","digest":"6ae9e3a60153c2270a2b7ceb77ee04262d5b6de509e1b61416779283d68178dd","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-postgres","attempt":5,"revision":"92c6d383c650 + working tree","digest":"6ae9e3a60153c2270a2b7ceb77ee04262d5b6de509e1b61416779283d68178dd","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$'","observed":"Blocked: KANDEV_TEST_POSTGRES_DSN is unset and no approved disposable DSN is available. The PR-head postgres-boot run must prove both PostgreSQL tests ran and were not skipped.","evidence":["apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",".github/workflows/backend-tests.yml"],"sha256":{"apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go":"6fb75535cc722721754684f92997283c674fa92628e11b10beff7afaf2b7e893",".github/workflows/backend-tests.yml":"c8b76e3bd9a07126183439a109c714fe5459299b309a3d4b9a6a90bf240f5af4"},"verdict":"blocked","resolution":"Keep the gate open until PR CI supplies test-level PostgreSQL evidence."},
  {"id":"session-task-events","attempt":5,"revision":"92c6d383c650 + working tree","digest":"6ae9e3a60153c2270a2b7ceb77ee04262d5b6de509e1b61416779283d68178dd","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":5,"revision":"92c6d383c650 + working tree","digest":"6ae9e3a60153c2270a2b7ceb77ee04262d5b6de509e1b61416779283d68178dd","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":5,"revision":"92c6d383c650 + working tree","digest":"6ae9e3a60153c2270a2b7ceb77ee04262d5b6de509e1b61416779283d68178dd","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":6,"revision":"92c6d383c650 + working tree","digest":"570a9a0ae4e713cea4b57ec042e20cd11e4c770092dec49a8330c78c86fc8247","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":6,"revision":"92c6d383c650 + working tree","digest":"570a9a0ae4e713cea4b57ec042e20cd11e4c770092dec49a8330c78c86fc8247","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-postgres","attempt":6,"revision":"92c6d383c650 + working tree","digest":"570a9a0ae4e713cea4b57ec042e20cd11e4c770092dec49a8330c78c86fc8247","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$'","observed":"Blocked: KANDEV_TEST_POSTGRES_DSN is unset and no approved disposable DSN is available. PR-head postgres-boot must prove both PostgreSQL tests ran and were not skipped.","evidence":["apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",".github/workflows/backend-tests.yml"],"sha256":{"apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go":"6fb75535cc722721754684f92997283c674fa92628e11b10beff7afaf2b7e893",".github/workflows/backend-tests.yml":"c8b76e3bd9a07126183439a109c714fe5459299b309a3d4b9a6a90bf240f5af4"},"verdict":"blocked","resolution":"Keep the gate open until PR CI supplies test-level PostgreSQL evidence."},
  {"id":"session-task-events","attempt":6,"revision":"92c6d383c650 + working tree","digest":"570a9a0ae4e713cea4b57ec042e20cd11e4c770092dec49a8330c78c86fc8247","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":6,"revision":"92c6d383c650 + working tree","digest":"570a9a0ae4e713cea4b57ec042e20cd11e4c770092dec49a8330c78c86fc8247","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":6,"revision":"92c6d383c650 + working tree","digest":"570a9a0ae4e713cea4b57ec042e20cd11e4c770092dec49a8330c78c86fc8247","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.lTUsc75F.log":"5a28cadb53d5eedfa756e58961534f3a4718fbe42c5326a1012d8e828c66f482"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":7,"revision":"7788301f07 + working tree","digest":"4265a31f2d1e6ad85e93fe31ad327159c8a72de28b865c212b9e05f8c7798cac","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":7,"revision":"7788301f07 + working tree","digest":"4265a31f2d1e6ad85e93fe31ad327159c8a72de28b865c212b9e05f8c7798cac","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"session-task-events","attempt":7,"revision":"7788301f07 + working tree","digest":"4265a31f2d1e6ad85e93fe31ad327159c8a72de28b865c212b9e05f8c7798cac","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":7,"revision":"7788301f07 + working tree","digest":"4265a31f2d1e6ad85e93fe31ad327159c8a72de28b865c212b9e05f8c7798cac","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":7,"revision":"7788301f07 + working tree","digest":"4265a31f2d1e6ad85e93fe31ad327159c8a72de28b865c212b9e05f8c7798cac","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":8,"revision":"7788301f07 + working tree","digest":"c5ea215d7cbc55a725eab13dd19b8b2884c6c0b8f5c467332e1900bbd41629c7","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":8,"revision":"7788301f07 + working tree","digest":"c5ea215d7cbc55a725eab13dd19b8b2884c6c0b8f5c467332e1900bbd41629c7","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"session-task-events","attempt":8,"revision":"7788301f07 + working tree","digest":"c5ea215d7cbc55a725eab13dd19b8b2884c6c0b8f5c467332e1900bbd41629c7","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":8,"revision":"7788301f07 + working tree","digest":"c5ea215d7cbc55a725eab13dd19b8b2884c6c0b8f5c467332e1900bbd41629c7","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":8,"revision":"7788301f07 + working tree","digest":"c5ea215d7cbc55a725eab13dd19b8b2884c6c0b8f5c467332e1900bbd41629c7","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log":"e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":9,"revision":"7788301f07 + working tree","digest":"9c2463ae7690ab20031f6330b1dbd3aa6fdcab275a205af4f6017e1b2094efb0","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log":"5bf87d7c59213f9bc0ec10723766d268692349ac0234ebe5ccd0d8e0f73f75f5"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":9,"revision":"7788301f07 + working tree","digest":"9c2463ae7690ab20031f6330b1dbd3aa6fdcab275a205af4f6017e1b2094efb0","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log":"5bf87d7c59213f9bc0ec10723766d268692349ac0234ebe5ccd0d8e0f73f75f5"},"verdict":"pass","resolution":"Reran."},
  {"id":"session-task-events","attempt":9,"revision":"7788301f07 + working tree","digest":"9c2463ae7690ab20031f6330b1dbd3aa6fdcab275a205af4f6017e1b2094efb0","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log":"5bf87d7c59213f9bc0ec10723766d268692349ac0234ebe5ccd0d8e0f73f75f5"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":9,"revision":"7788301f07 + working tree","digest":"9c2463ae7690ab20031f6330b1dbd3aa6fdcab275a205af4f6017e1b2094efb0","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log":"5bf87d7c59213f9bc0ec10723766d268692349ac0234ebe5ccd0d8e0f73f75f5"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":9,"revision":"7788301f07 + working tree","digest":"9c2463ae7690ab20031f6330b1dbd3aa6fdcab275a205af4f6017e1b2094efb0","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-local-rerun-20261226.log":"5bf87d7c59213f9bc0ec10723766d268692349ac0234ebe5ccd0d8e0f73f75f5"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":10,"revision":"4082383d6319 + working tree","digest":"f45b5824d4767075ab59932458f7548a443f7a59652fe9b461848bae91ca62ad","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log":"2ac41c8f98580bb79241da3c4e3e5c6b6218572632fa67f189bbe036b1fa52fa"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":10,"revision":"4082383d6319 + working tree","digest":"f45b5824d4767075ab59932458f7548a443f7a59652fe9b461848bae91ca62ad","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-sqlite-final.log","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-sqlite-final.log":"66bf97a422fafbbc0467219337319885ba1eeb88b0a5c1266727879eaa676b49","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log":"2ac41c8f98580bb79241da3c4e3e5c6b6218572632fa67f189bbe036b1fa52fa"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-postgres","attempt":7,"revision":"4082383d6319 + working tree","digest":"f45b5824d4767075ab59932458f7548a443f7a59652fe9b461848bae91ca62ad","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-sqlite-final.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-sqlite-final.log":"66bf97a422fafbbc0467219337319885ba1eeb88b0a5c1266727879eaa676b49"},"verdict":"pass","resolution":"Reran."},
  {"id":"store-postgres","attempt":1,"revision":"4082383d6319 + working tree","digest":"f45b5824d4767075ab59932458f7548a443f7a59652fe9b461848bae91ca62ad","command":"go test ./internal/task/repository/sqlite -run '^TestAgentSubscriptionSchemaFreshDB$'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-sqlite-final.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-sqlite-final.log":"66bf97a422fafbbc0467219337319885ba1eeb88b0a5c1266727879eaa676b49"},"verdict":"pass"},
  {"id":"session-task-events","attempt":10,"revision":"4082383d6319 + working tree","digest":"f45b5824d4767075ab59932458f7548a443f7a59652fe9b461848bae91ca62ad","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log":"2ac41c8f98580bb79241da3c4e3e5c6b6218572632fa67f189bbe036b1fa52fa"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":10,"revision":"4082383d6319 + working tree","digest":"f45b5824d4767075ab59932458f7548a443f7a59652fe9b461848bae91ca62ad","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-sqlite-final.log","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-sqlite-final.log":"66bf97a422fafbbc0467219337319885ba1eeb88b0a5c1266727879eaa676b49","/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log":"2ac41c8f98580bb79241da3c4e3e5c6b6218572632fa67f189bbe036b1fa52fa"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":10,"revision":"4082383d6319 + working tree","digest":"f45b5824d4767075ab59932458f7548a443f7a59652fe9b461848bae91ca62ad","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task01-orchestrator-final.log":"2ac41c8f98580bb79241da3c4e3e5c6b6218572632fa67f189bbe036b1fa52fa"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":11,"revision":"5175adcfd769 + working tree","digest":"10b0d5d16b9936067e580b57fb93148c2682a91651a0a2d58ffb1a7d8e0f6125","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(SettledCycles|SettledWaitsForEveryBlocker|SettledSupersededTurnFiresOnlySuccessor|TaskTargetSettledCyclesAndBlockers|EventBusEvaluatesSessionAndTaskSettled)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log":"594026b7ecf7b8f74947b92b8679a5500865fc2bb89fb2267dca75cc94c140f1"},"verdict":"pass","resolution":"Reran."},
  {"id":"admission-races","attempt":11,"revision":"5175adcfd769 + working tree","digest":"10b0d5d16b9936067e580b57fb93148c2682a91651a0a2d58ffb1a7d8e0f6125","command":"go test -race ./internal/task/repository/sqlite -run '^TestAgentSubscriptionAdmission(UpsertsAtLimit|ConcurrentLimit|RejectsReciprocalSettled|ReciprocalSettledRaces)$' and go test -race ./internal/orchestrator -run '^TestAgentSubscriptionAdmission'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log":"594026b7ecf7b8f74947b92b8679a5500865fc2bb89fb2267dca75cc94c140f1"},"verdict":"pass","resolution":"Reran."},
  {"id":"session-task-events","attempt":11,"revision":"5175adcfd769 + working tree","digest":"10b0d5d16b9936067e580b57fb93148c2682a91651a0a2d58ffb1a7d8e0f6125","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(EventBusRecordsInputAndFailureOnce|EventBusEndsRowsForSessionAndTaskLifecycle|NeedsInputBaselineAllowsSessionWithoutRuntime|SettlesWhenPermissionReadHasNoRuntime)'","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log":"594026b7ecf7b8f74947b92b8679a5500865fc2bb89fb2267dca75cc94c140f1"},"verdict":"pass","resolution":"Reran."},
  {"id":"delivery-fencing","attempt":11,"revision":"5175adcfd769 + working tree","digest":"10b0d5d16b9936067e580b57fb93148c2682a91651a0a2d58ffb1a7d8e0f6125","command":"go test ./internal/orchestrator -run 'TestAgentSubscription(Delivery|Fencing|TaskTransfer|NoRecipient|WakeText)|TestQueuedLifecycleDelivery' and go test ./internal/task/repository/sqlite -run TestTransferTaskEndsAgentSubscriptions","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log":"594026b7ecf7b8f74947b92b8679a5500865fc2bb89fb2267dca75cc94c140f1"},"verdict":"pass","resolution":"Reran."},
  {"id":"restart-recovery","attempt":11,"revision":"5175adcfd769 + working tree","digest":"10b0d5d16b9936067e580b57fb93148c2682a91651a0a2d58ffb1a7d8e0f6125","command":"go test ./internal/orchestrator -run TestAgentSubscriptionReconcile","observed":"Scenario passed; see linked evidence.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.YW3KsY8d.log":"594026b7ecf7b8f74947b92b8679a5500865fc2bb89fb2267dca75cc94c140f1"},"verdict":"pass","resolution":"Reran."},
  {"id":"settled-cycles","attempt":12,"revision":"88a4019067 + working tree","digest":"1ed286bc043ef9d259ef4a582d603cd393318a688e337f2c4ad625b35ff949e8","command":"(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)","observed":"Settled-cycle ownership, blockers, stable failure keys, no-runtime permission reads and terminal notices passed in the focused race matrix.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log":"59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"},"verdict":"pass","resolution":"Reran on the updated candidate."},
  {"id":"admission-races","attempt":12,"revision":"88a4019067 + working tree","digest":"1ed286bc043ef9d259ef4a582d603cd393318a688e337f2c4ad625b35ff949e8","command":"(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)","observed":"SQLite target uniqueness, limits, upserts and reciprocal-settled races passed under the race detector.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log":"59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"},"verdict":"pass","resolution":"Reran on the updated candidate."},
  {"id":"admission-postgres","attempt":8,"revision":"88a4019067 + working tree","digest":"1ed286bc043ef9d259ef4a582d603cd393318a688e337f2c4ad625b35ff949e8","command":"(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)","observed":"Local SQLite admission regressions passed. The PostgreSQL test itself remains an exact-head CI obligation; no local database or container was started.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log":"59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"},"verdict":"blocked","resolution":"Reran on the updated candidate."},
  {"id":"session-task-events","attempt":12,"revision":"88a4019067 + working tree","digest":"1ed286bc043ef9d259ef4a582d603cd393318a688e337f2c4ad625b35ff949e8","command":"(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)","observed":"Input, failure, terminal, archive, delete, no-runtime permission and stable occurrence-key cases passed under the race detector.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log":"59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"},"verdict":"pass","resolution":"Reran on the updated candidate."},
  {"id":"delivery-fencing","attempt":12,"revision":"88a4019067 + working tree","digest":"1ed286bc043ef9d259ef4a582d603cd393318a688e337f2c4ad625b35ff949e8","command":"(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)","observed":"Reservation fencing, retained delivery, terminal notices, transfer cleanup and wake delivery passed under the race detector.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log":"59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"},"verdict":"pass","resolution":"Reran on the updated candidate."},
  {"id":"restart-recovery","attempt":12,"revision":"88a4019067 + working tree","digest":"1ed286bc043ef9d259ef4a582d603cd393318a688e337f2c4ad625b35ff949e8","command":"(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)","observed":"Reconciliation, no-turn failure handling, stable failure keys, no-runtime permission checks and repeated-run recovery passed under the race detector.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log":"59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"},"verdict":"pass","resolution":"Reran on the updated candidate."},
  {"id":"store-postgres","attempt":2,"revision":"88a4019067 + working tree","digest":"1ed286bc043ef9d259ef4a582d603cd393318a688e337f2c4ad625b35ff949e8","command":"(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)","observed":"The fresh SQLite schema test passed. The PostgreSQL store test remains an exact-head CI obligation; no local database or container was started.","evidence":["/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log":"59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"},"verdict":"blocked","resolution":"Reran on the updated candidate."}
]
```

Additional persistence checks passed: `go test -trimpath -tags fts5 -count=1 ./internal/persistence/storeconformance -run 'TestStoreConformance|TestPreviousStableUpgrade'` and `go run ./cmd/sqlguard ./internal`. Current race suites and changed-Go lint (`0 issues`) pass. PostgreSQL CI evidence remains pending.

## Resume

```json
{
  "progress": "The focused orchestrator and SQLite subscription race suites passed on merged candidate 5175adcfd7, including the stable no-turn failure-key regression. Exact-head PostgreSQL CI remains required. Task 06 is pending on feature/agent-subscription-plugin-sources.",
  "files": "apps/backend/internal/orchestrator/agent_subscriptions_state.go; apps/backend/internal/orchestrator/agent_subscriptions_events_test.go; apps/backend/internal/orchestrator/agent_subscriptions_delivery.go; apps/backend/internal/task/repository/sqlite/agent_subscriptions.go; docs/plans/agent-subscriptions/task-01-subscription-core.md",
  "evidence": "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log; /Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-m39rj6gg/log; apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go; apps/backend/internal/orchestrator/agent_subscriptions_events_test.go; .github/workflows/backend-tests.yml",
  "remaining": "Confirm both PostgreSQL tests in the PR-head GitHub Actions artifacts. Do not launch a local container.",
  "next": "After the new-head PostgreSQL results are recorded, rerun plan validation and next; complete Task 01 only if can_finish is true, then continue newly eligible work orders in dependency order."
}
```
