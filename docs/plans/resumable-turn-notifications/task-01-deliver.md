---
id: "01-deliver"
specification_version: 1
title: "Deliver resumable turn failures"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-NOTIFICATIONS-001
system_design:
  - ../../specs/platform/system-design/resumable-turn-notifications.md
acceptance_criteria:
  - AC-PLATFORM-NOTIFICATIONS-001.2
  - AC-PLATFORM-NOTIFICATIONS-001.19
  - AC-PLATFORM-NOTIFICATIONS-001.20
---

# Task 01: Deliver resumable turn failures

## Summary

Alert subscribed providers when an errored turn needs manual recovery.
Preserve separate occurrences across turns in the same session.

## In scope

Start with TestResumableTurnDelivery in notification_webpush_test.go using
the literal internal subject before declaring the constant. Expect zero
captured sends before wiring. Add TestResumableFailureSettlement to
turn_failure_notification_test.go and TestRetainedRetryFailureNotification
to event_handlers_transient_retained_runtime_test.go using existing fixtures.
Implement the design's settlement checks and post-lock publication, then
the subscriber, safe copy and native key selection. Preserve the failed turn ID
in the existing durable automatic route retry policy so a retry that stops
without a successor can publish the same alert after restart. Give Web Push a
turn-specific topic for resumable failures.

## Out of scope

No new retry scheduling, durable queue, settings, layout or error-text repair.

## Acceptance

- Eligible failed turns emit one scoped alert after recovery stops.
- A durable automatic route retry that stops without a successor publishes its failed turn, including after restart.
- Cancellation, stale ownership and recovery handoff stay silent. Terminal and successful outcomes retain their own paths.
- Provider replay, Web Push and native delivery preserve distinct failed turns.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/events/bus/memory.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure.go",
    "apps/backend/internal/orchestrator/event_handlers_transient_retained_runtime.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure_test.go",
    "apps/backend/internal/orchestrator/event_handlers_transient_retained_runtime_test.go",
    "apps/backend/internal/orchestrator/event_handlers_transient_test.go",
    "apps/backend/internal/orchestrator/provider_capacity_retry_policy.go",
    "apps/backend/internal/orchestrator/turn_failure_notification_test.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_failover.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/dynamic_failed_route_retry.go",
    "apps/backend/internal/orchestrator/dynamic_failed_route_retry_fixture_test.go",
    "apps/backend/internal/orchestrator/dynamic_failed_route_retry_test.go",
    "apps/backend/internal/orchestrator/dynamic_unclassified_workflow_fence_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/agent/runtime/dynamic/failed_route_retry.go",
    "apps/backend/internal/agent/runtime/dynamic/failed_route_retry_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_test.go",
    "apps/backend/internal/orchestrator/provider_interruption_ownership_test.go",
    "apps/backend/internal/orchestrator/event_handlers_transient_state.go",
    "apps/backend/internal/orchestrator/execution_failure_cleanup.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/gateway_git_association_test.go",
    "apps/backend/internal/backendapp/notification_webpush.go",
    "apps/backend/internal/backendapp/notification_webpush_test.go",
    "apps/backend/internal/notifications/webpush/provider.go",
    "apps/backend/internal/notifications/webpush/provider_test.go",
    "apps/backend/internal/notifications/service/service.go",
    "apps/backend/internal/notifications/service/webpush_events_test.go",
    "apps/backend/internal/notifications/providers/local.go",
    "apps/web/lib/ws/handlers/notifications.ts",
    "apps/web/lib/ws/handlers/notifications.test.ts"
  ],
  "scenarios": [
    {
      "id": "settlement",
      "ac": [
        "AC-PLATFORM-NOTIFICATIONS-001.2",
        "AC-PLATFORM-NOTIFICATIONS-001.19",
        "AC-PLATFORM-NOTIFICATIONS-001.20"
      ],
      "owner": "01-deliver",
      "setup": "Running session with an owned turn, direct and retained variants",
      "action": "Fail the turn, replay it, then repeat with Office, failed persistence and accepted failover",
      "expected": "One scoped event after durable waiting settlement, including a failed follow-up workflow receipt write, no success or extra terminal alert",
      "check": "TestResumableFailureSettlement, TestRetainedFailureAlertsAfterWorkflowReceiptWriteFailure, TestAgentTurnFailedSettlesDurableErrorWithoutStoppingRuntime, TestAgentTurnFailureStorageErrorKeepsSessionAdmissionClosed, TestAgentTurnFailedRoutesOfficeTasksToTerminalFailureOwner, TestFailedSessionOccurrenceFiresOnlyOnTransitionIntoFailed and TestErrorTerminatedTurnDoesNotNotify with bus and session readback",
      "surfaces": []
    },
    {
      "id": "retry",
      "ac": [
        "AC-PLATFORM-NOTIFICATIONS-001.19",
        "AC-PLATFORM-NOTIFICATIONS-001.20"
      ],
      "owner": "01-deliver",
      "setup": "Retained retry with current or superseded owner",
      "action": "Refuse, exhaust, expire, cancel, replace or complete recovery",
      "expected": "Only the current refused, exhausted or expired entry alerts once, successor remains intact; an automatic route retry that declines alerts the original failed turn and replays the same identity after restart",
      "check": "TestTransientReplayUsesRetainedRuntime, TestRetainedRetryFailureNotification and TestFailedRouteAutoRetryNotifiesWhenNoCandidateCanTakeOver with retry entry and event assertions",
      "surfaces": []
    },
    {
      "id": "delivery",
      "ac": [
        "AC-PLATFORM-NOTIFICATIONS-001.19",
        "AC-PLATFORM-NOTIFICATIONS-001.20"
      ],
      "owner": "01-deliver",
      "setup": "Memory bus, SQLite and recording provider subscribed to both events",
      "action": "Publish a failed turn twice, reopen service on same store and replay, then fail another turn. Include malformed, disabled, completion-only and send-error cases",
      "expected": "Two distinct successful failure deliveries with resumable copy, no sensitive text or success. Invalid and unselected cases send nothing. Failed send permits replay",
      "check": "TestResumableTurnDelivery with captured messages and notification_deliveries readback",
      "surfaces": [],
      "cadence": "focused"
    },
    {
      "id": "native",
      "ac": [
        "AC-PLATFORM-NOTIFICATIONS-001.19",
        "AC-PLATFORM-NOTIFICATIONS-001.20"
      ],
      "owner": "01-deliver",
      "setup": "Eligible Local client with native spy",
      "action": "Send two distinct turn failures then a terminal failure",
      "expected": "Two distinct native turn keys, distinct Web Push topics and original terminal session key",
      "check": "notifications.test.ts and TestTurnFailureTopicsPreserveTurnIdentity preserve failed turn identity",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is an alert from a replaced retry. Replace the entry before
finishing the old attempt and inspect both the successor and captured bus.
Run the focused Go cases before and after the change. Save test output with
the observed counts and IDs for each scenario. Run from repository root.

```bash
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run 'Test(MidTurnFailover_EnabledHandsOffOnceWithContinuation|FailedRouteAutoRetry_RetriesOnceAfterEarliestCircuitExpiry|FailedRouteAutoRetryNotifiesWhenNoCandidateCanTakeOver|FailedRouteRetryKeepsTurnIdentityWhenRetryIsDeclined|UnclassifiedWorkflowContextFencedBeforeDetachedLaunch|AgentTurnFailedSettlesDurableErrorWithoutStoppingRuntime|AgentTurnFailureStorageErrorKeepsSessionAdmissionClosed|AgentTurnFailedRoutesOfficeTasksToTerminalFailureOwner|RetainedFailureAlertsAfterWorkflowReceiptWriteFailure|TransientReplayUsesRetainedRuntime|ResumableTurnDelivery|ResumableFailureSettlement|RetainedRetryFailureNotification|TurnFailureTopicsPreserveTurnIdentity|FailedSessionOccurrenceFiresOnlyOnTransitionIntoFailed|ErrorTerminatedTurnDoesNotNotify|AttentionEventCopyIsShortStatusOnly)$' ./internal/backendapp ./internal/agent/runtime/dynamic ./internal/orchestrator ./internal/notifications/service ./internal/notifications/webpush)
bash scripts/lint-go-changed \
  apps/backend/internal/backendapp/notification_webpush.go \
  apps/backend/internal/backendapp/notification_webpush_test.go \
  apps/backend/internal/events/types.go \
  apps/backend/internal/notifications/service/service.go \
  apps/backend/internal/orchestrator/dynamic_launch.go \
  apps/backend/internal/orchestrator/dynamic_midturn_failover.go \
  apps/backend/internal/orchestrator/event_handlers_agent.go \
  apps/backend/internal/orchestrator/event_handlers_transient_retained_runtime.go \
  apps/backend/internal/orchestrator/event_handlers_transient_retained_runtime_test.go \
  apps/backend/internal/orchestrator/event_handlers_turn_failure.go \
  apps/backend/internal/orchestrator/event_handlers_turn_failure_test.go \
  apps/backend/internal/orchestrator/turn_failure_notification_test.go
(cd apps && pnpm install --frozen-lockfile && pnpm --dir web exec vitest run lib/ws/handlers/notifications.test.ts && pnpm --dir web exec oxlint lib/ws/handlers/notifications{,.test}.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Use backend-tests.yml for broad Go coverage. Record lifecycle results under
the scenario IDs. Restart covers committed delivery claims. No pending queue
or pause/resume mechanism changes. All entry paths converge on the same
settlement handlers. No viewport changes or device transport changes.

## Files likely touched

Production and test paths are listed in Scenarios. Keep gateway predicates,
memory bus, Local transport and retry policy as reference inputs.

## Dependencies

None.

## Risks

A synchronous subscriber can block settlement under a lock. Test publication
after guard release. Event-ID fallback cannot merge independently rebuilt
events when no turn identity exists.

## Parallelism

sequential

## Inputs

Use the linked design, the notification criteria above and existing
retainedTurnFailureData and newTransientTestService fixtures.

## Results

The Verification block passed on the working tree. The first provider regression
captured zero messages. The native regression collapsed three events to the
same session ID. After wiring the event and preserving turn identity, the
first combined Go run caught an unguarded failover fixture. The fixture now
uses the production session guard and turn service to serialize admission.
Earlier logs are in `~/.cache/kdev-control/runs/6117/{red,webred,go1}`.
The task runtime reconciliation warnings for t1 come from the separate mock
task store. Session readback and notification assertions passed.

```json
[
  {
    "id": "settlement",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + unstaged and untracked package inputs",
    "digest": "bc47924d467075b72d818698a6ba347e02ec480864cdaaafac05c3fbe31d4bbf",
    "observed": "Direct and retained failures alert once. Cancellation, storage failure, Office termination, accepted failover and scheduled retry produce no resumable alert. Errored completion stays silent.",
    "evidence": [
      "/root/.cache/kdev-control/runs/6117/go2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/6117/go2": "7ebdb7fbd312a03e38248ec265068e2a2eb5b23c9fc35d50a0c4e348da292763"
    },
    "verdict": "pass"
  },
  {
    "id": "retry",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + unstaged and untracked package inputs",
    "digest": "bc47924d467075b72d818698a6ba347e02ec480864cdaaafac05c3fbe31d4bbf",
    "observed": "Refusal, exhaustion and window expiry each publish once. Cancellation, accepted replay and a replaced entry stay silent. The successor remains installed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/6117/go2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/6117/go2": "7ebdb7fbd312a03e38248ec265068e2a2eb5b23c9fc35d50a0c4e348da292763"
    },
    "verdict": "pass"
  },
  {
    "id": "delivery",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + unstaged and untracked package inputs",
    "digest": "bc47924d467075b72d818698a6ba347e02ec480864cdaaafac05c3fbe31d4bbf",
    "observed": "SQLite retained s:turn_failed:a and s:turn_failed:b across service restart, replay and a failed send. An absent turn used its envelope ID and missing scope was ignored.",
    "evidence": [
      "/root/.cache/kdev-control/runs/6117/go2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/6117/go2": "7ebdb7fbd312a03e38248ec265068e2a2eb5b23c9fc35d50a0c4e348da292763"
    },
    "verdict": "pass"
  },
  {
    "id": "native",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + unstaged and untracked package inputs",
    "digest": "bc47924d467075b72d818698a6ba347e02ec480864cdaaafac05c3fbe31d4bbf",
    "observed": "Native calls used session-1:turn_failed:a and session-1:turn_failed:b with the session.failed prefix. Terminal failure kept its original session key.",
    "evidence": [
      "/root/.cache/kdev-control/runs/6117/webfinal"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/6117/webfinal": "e151e179393c5613a75968730d82a1c27996ec39c5bd56fe8b261d13215d9915"
    },
    "verdict": "pass"
  },
  {
    "id": "settlement",
    "attempt": 2,
    "revision": "working tree based on 5292bb9219da4b7b86107cfe478bbc5736319ca3",
    "digest": "cfed1804953e7b53a29071a0d37485cac8d88104c8683f712ca37d13f42f73ba",
    "observed": "Resumable direct and retained failures emitted one turn-scoped event after settlement. Cancellation, storage failure, Office terminal failure, accepted mid-turn failover, scheduled retry, and error completion stayed silent.",
    "evidence": [
      "/root/.cache/kdev-control/runs/6117/verification-final"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/6117/verification-final": "c49a9ca5bc6be352189d0fe2923c386871d51766b153ee195da8beaf170c71ea"
    },
    "verdict": "pass",
    "resolution": "Flattened retained failure settlement, then reran every work-order check on the current diff. The scoped Go lint now passes."
  },
  {
    "id": "retry",
    "attempt": 2,
    "revision": "working tree based on 5292bb9219da4b7b86107cfe478bbc5736319ca3",
    "digest": "cfed1804953e7b53a29071a0d37485cac8d88104c8683f712ca37d13f42f73ba",
    "observed": "Refusal, exhaustion and expired retry windows each notified once. Cancellation and replaced retry ownership stayed silent. Accepted mid-turn failover and scheduled retry suppressed the alert.",
    "evidence": [
      "/root/.cache/kdev-control/runs/6117/verification-final"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/6117/verification-final": "c49a9ca5bc6be352189d0fe2923c386871d51766b153ee195da8beaf170c71ea"
    },
    "verdict": "pass",
    "resolution": "Flattened retained failure settlement, then reran every work-order check on the current diff. The scoped Go lint now passes."
  },
  {
    "id": "delivery",
    "attempt": 2,
    "revision": "working tree based on 5292bb9219da4b7b86107cfe478bbc5736319ca3",
    "digest": "cfed1804953e7b53a29071a0d37485cac8d88104c8683f712ca37d13f42f73ba",
    "observed": "SQLite delivery recorded s:turn_failed:a and s:turn_failed:b once. Duplicate replay did not resend. A failed provider send released its claim for retry. Missing scope was ignored and a missing turn ID used its envelope ID.",
    "evidence": [
      "/root/.cache/kdev-control/runs/6117/verification-final"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/6117/verification-final": "c49a9ca5bc6be352189d0fe2923c386871d51766b153ee195da8beaf170c71ea"
    },
    "verdict": "pass",
    "resolution": "Flattened retained failure settlement, then reran every work-order check on the current diff. The scoped Go lint now passes."
  },
  {
    "id": "native",
    "attempt": 2,
    "revision": "working tree based on 5292bb9219da4b7b86107cfe478bbc5736319ca3",
    "digest": "cfed1804953e7b53a29071a0d37485cac8d88104c8683f712ca37d13f42f73ba",
    "observed": "The Local failure event kept session-1:turn_failed:a and session-1:turn_failed:b as separate native IDs. Terminal session failure kept its existing session ID.",
    "evidence": [
      "/root/.cache/kdev-control/runs/6117/verification-final"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/6117/verification-final": "c49a9ca5bc6be352189d0fe2923c386871d51766b153ee195da8beaf170c71ea"
    },
    "verdict": "pass",
    "resolution": "Flattened retained failure settlement, then reran every work-order check on the current diff. The scoped Go lint now passes."
  }
]
```
