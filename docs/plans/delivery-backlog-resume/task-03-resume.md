---
id: "03-resume"
specification_version: 1
title: "Restore the original session within the launch budget"
status: in_progress
wave: 3
depends_on: ["01-cursor-status","02-quiet-ack"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BACKLOG-RESUME-001
acceptance_criteria:
  - AC-PLATFORM-BACKLOG-RESUME-001.1
  - AC-PLATFORM-BACKLOG-RESUME-001.2
  - AC-PLATFORM-BACKLOG-RESUME-001.3
  - AC-PLATFORM-BACKLOG-RESUME-001.4
  - AC-PLATFORM-BACKLOG-RESUME-001.6
system_design:
  - ../../specs/platform/system-design/delivery-backlog-resume.md
---

# Task 03: Restore the original session within the launch budget

## Summary

Separate authenticated recovery from the socket deadline and propagate genuine timeouts through the existing startup cause. Prove that the user can continue the same conversation.

## In scope

Use the cursor view during preflight. Coordinate the launch context, pending socket and generation-specific completion for initial and restart callers. Check existing cause persistence through the executor and orchestrator. Extend the shared native resume fixture and desktop and phone specs.

Apply the [consumer table](../../specs/platform/system-design/delivery-backlog-resume.md#consumer-selection)
and [startup caller matrix](../../specs/platform/system-design/delivery-backlog-resume.md#startup).
Use one wait helper, keep full reads for adoption and proof, and verify
the existing full status paths without migrating identity or retirement callers.
Keep discovery limits unchanged.

## Out of scope

No changes to provider selection, fresh session semantics, scheduled recovery policy, remote deployment or card layout.

## Acceptance

- Recovery can exceed the old combined ten-second wait within the outer budget. Dial remains bounded and errors reach the matching caller.
- Cancellation or timeout cannot leave a late owner, monitor or prompt. A retry preserves the native session and canonical history.
- A real deadline maps to one localized timeout after reload on both layouts and successful retry enables sending.

## ASCII UI preview

[UI-01, Slim bar](plan.md#ascii-ui-preview) is the integrated target owned
by 05. This order verifies the typed cause, existing recovery action and
readiness on both layouts. Use stable action identifiers and the persisted
cause, independent of container, copy and editor visibility.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/journal/recovery.go",
    "apps/backend/internal/agentctl/journal/journal_operation.go",
    "apps/backend/internal/agentctl/journal/journal_recovery_scheduled_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack_replacement_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_journal_releaser.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_journal_releaser_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/internal/agentctl/journal/journal.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_stream_preflight.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_stream_preflight_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_startup_stream_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go",
    "apps/backend/internal/agent/runtime/lifecycle/agent_delivery_retention.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/common/constants/timeouts.go",
    "apps/backend/internal/orchestrator/executor/launch_failure.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/web/components/task/chat/session-bootstrap-cause-labels.ts",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/e2e/helpers/native-resume-notice.ts",
    "apps/web/e2e/helpers/interrupted-prompt-recovery.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/delivery-recovery-controls.ts",
    "apps/web/e2e/tests/session/durable-stream-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-durable-stream-recovery.spec.ts",
    "apps/backend/internal/agent/runtime/lifecycle/managed_runtime_event_generation.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_stream_bootstrap_replay_test.go",
    "apps/backend/internal/agentctl/journal/journal_test.go",
    "apps/backend/internal/agentctl/journal/journal_shutdown_test.go",
    "apps/backend/internal/agentctl/journal/disk_capacity_test.go",
    "apps/backend/internal/agentctl/journal/close_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone_reconnect.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_docker_reconnect_owner.go",
    "apps/backend/internal/agent/runtime/lifecycle/agent_process_group.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_delivery.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_proof.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_projection_wait.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_projection_wait_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_proof_status_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_delivery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/scheduled_turn_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_record_evidence.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_workspace_rebind.go",
    "apps/backend/internal/agent/runtime/lifecycle/live_adoption.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/orchestrator/session_native_delivery_recovery.go",
    "apps/backend/internal/agentctl/journal/stream_rollover.go",
    "apps/backend/internal/agentctl/journal/successor_stream.go",
    "apps/backend/internal/agentctl/journal/journal_operation_test.go",
    "apps/backend/internal/agentctl/journal/successor_stream_test.go",
    "docs/agent-observability.md"
  ],
  "scenarios": [
    {
      "id": "startup-race",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.3",
        "AC-PLATFORM-BACKLOG-RESUME-001.4"
      ],
      "owner": "03-resume",
      "setup": "Gate preflight, dial and connection installation separately for normal startup, fresh restart and native interrupt recovery.",
      "action": "Advance controlled deadlines, cancel and retry, then let the first connection finish late.",
      "expected": "Only the winning attempt can initialize. Cancelled work exits, the connected reader outlives startup and real deadlines produce typed timeouts.",
      "check": "Outstanding, not written in full: TestBacklogStartupDeadline in delivery_startup_stream_test.go",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "restart-backlog",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.1",
        "AC-PLATFORM-BACKLOG-RESUME-001.2",
        "AC-PLATFORM-BACKLOG-RESUME-001.3"
      ],
      "owner": "03-resume",
      "setup": "Reopen an isolated durable session with a projected prefix, unacknowledged journal and one unseen suffix event.",
      "action": "Resume through real status, SQL, stream and mock ACP paths. Deliver a duplicate, wait for a quiet ACK, reload and send one follow-up.",
      "expected": "Same native ID, one copy of each effect, no replayed prompt, one new dispatch, safe journal convergence and no failed startup.",
      "check": "Outstanding, not written in full: TestBacklogResumeAfterRestart in delivery_stream_preflight_test.go",
      "surfaces": [],
      "cadence": "integrated"
    },
    {
      "id": "desktop-retry",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.3",
        "AC-PLATFORM-BACKLOG-RESUME-001.4"
      ],
      "owner": "03-resume",
      "setup": "Open a resumable session with a persisted typed timeout using the existing recovery fixture.",
      "action": "Reload, inspect the cause, activate Resume and send a follow-up after sending is enabled.",
      "expected": "One persisted timeout cause and one actionable Resume. History survives and the follow-up appears once.",
      "check": "chromium durable-stream-recovery.spec.ts, check typed cause and explicit send",
      "surfaces": [
        "desktop/timeout",
        "desktop/restored"
      ],
      "cadence": "integrated"
    },
    {
      "id": "phone-retry",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.3",
        "AC-PLATFORM-BACKLOG-RESUME-001.4"
      ],
      "owner": "03-resume",
      "setup": "Open a resumable session with a persisted typed timeout using the existing recovery fixture.",
      "action": "Reload, inspect the cause, activate Resume and send a follow-up after sending is enabled.",
      "expected": "One persisted timeout cause and one actionable Resume. History survives and the follow-up appears once.",
      "check": "mobile-chrome mobile-durable-stream-recovery.spec.ts, check typed cause and explicit send",
      "surfaces": [
        "phone/timeout",
        "phone/restored"
      ],
      "cadence": "integrated"
    },
    {
      "id": "consumer-views",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.1",
        "AC-PLATFORM-BACKLOG-RESUME-001.3"
      ],
      "owner": "03-resume",
      "setup": "Use a recording peer with retained scheduled evidence and matching or foreign identities.",
      "action": "Drive standalone and Docker identity reads, process attribution, capability, expired replay, strict retirement, standalone discovery and native proof. Change scheduled evidence between proof reads.",
      "expected": "Only ACK and startup preflight use cursor reads. Other consumers retain full status. Full proof detects the change and rejected discovery never permits takeover.",
      "check": "Outstanding, not written in full: TestBacklogStatusConsumers in durable_adoption_test.go and TestBacklogNativeProof in native_resume_proof_status_test.go",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "caller-matrix",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.3",
        "AC-PLATFORM-BACKLOG-RESUME-001.4"
      ],
      "owner": "03-resume",
      "setup": "Run each of the seven startup callers with controlled ready, failure, cancellation and parent deadlines.",
      "action": "Close readiness with a recorded error, cancel before readiness, then test slow preflight and successful dial independently per caller.",
      "expected": "No initialization, replay or refresh on failure. Native reload preserves ID, fresh restart creates only on success, and passive reconnect preserves recovery behavior.",
      "check": "Outstanding, not written in full: TestBacklogStreamCallers in delivery_startup_stream_test.go with one subtest per design row",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "standalone-discovery",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.6"
      ],
      "owner": "03-resume",
      "setup": "Reopen the large covered journal with scheduled work and a surviving standalone owner.",
      "action": "Use discoverDeliveryStatus and restoreRecoveredDelivery with default budgets and count reads. Then exercise timeout controls.",
      "expected": "The first full read succeeds within two seconds, preserves scheduled evidence and reattaches without duplicate launch. Timeout remains a refusal.",
      "check": "TestBacklogStandaloneDiscovery in durable_adoption_test.go",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

The greatest risk is a timed-out attempt installing a reader over the successor and dispatching twice. Hold the old dial until the retry connects, then check owner, lifecycle teardown and mock ACP call counts. Include a shorter parent deadline, manager shutdown, a closed ready channel with a recorded error and a slow legacy peer. Check a missing checkpoint, foreign owner and live-owner refusal before admitting any prompt. For the integrated case follow the scale protocol, check the stored cause from the failure path and query fresh SQL and journal handles after restart. For each caller assert cancellation and deliveryStreamFailureSnapshot()
separately, including readiness racing cancellation. Prove a deadline-free
caller receives the derived 15-minute default via controlled time, and
an earlier parent wins. Verify a recorded failure prevents session/new in
initializeACPSessionForRestart. Require session/load with the retained ID
in resumeACPSessionAfterAgentStartedInterrupt. Cover attachment before
live replay, workspace rebind, Cursor recovery and the ReconnectAll readiness
fallback, including no catalog refresh on failure. Run TestBacklogStandaloneDiscovery against the actual full HTTP endpoint
and a reopened incident-scale covered journal. Require discovery on the first
default two-second attempt and restore the original scheduled turn. Repeat
with a saturated or unproven index and an older peer forced past the deadline.
Verify bounded exhaustion without replacement. Check native proof rejects changed
scheduled evidence and preserves the separate projection cap.

Use the same serialized cause in the browser fixture. Run managed Playwright once per project and verify the recovery action, readiness and transcript after reload. Keep screenshots private. Browser fixtures prove presentation separately from the real journal test.

```bash
(cd apps/backend && KANDEV_TEST_LARGE_BACKLOG=1 go test -trimpath -tags fts5 -count=1 -v -run '^(TestBacklogStandaloneDiscovery|TestStandaloneDeliveryDiscoveryRequiresPositiveLegacyEvidence|TestNativeResumeProofRejectsConcurrentStreamProgress|TestNativeResumeProjectionWait.*|TestDeliveryStartupStreamOrdering|TestDeliveryPreflightProjectsRealSQLInboxBeforeExpiredReplay|TestDeliveryPreflightRequiresPositiveCompatibilityEvidence)$' ./internal/agent/runtime/lifecycle)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --project chromium tests/session/durable-stream-recovery.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-durable-stream-recovery.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/streams.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_stream_preflight.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_stream_preflight_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_startup_stream_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go`
- `apps/backend/internal/agent/runtime/lifecycle/agent_delivery_retention.go`
- `apps/backend/internal/agent/runtime/agentctl/agent.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go`
- `apps/backend/internal/common/constants/timeouts.go`
- `apps/backend/internal/orchestrator/executor/launch_failure.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/web/e2e/helpers/native-resume-notice.ts`
- `apps/web/e2e/tests/session/{mobile-,}durable-stream-recovery.spec.ts`
- `apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_standalone_reconnect.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_docker_reconnect_owner.go`
- `apps/backend/internal/agent/runtime/lifecycle/agent_process_group.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_resume_delivery.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_resume_proof.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_resume_projection_wait.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_resume_projection_wait_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_resume_proof_status_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_resume_delivery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_adoption_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/scheduled_turn_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_record_evidence.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_workspace_rebind.go`
- `apps/backend/internal/agent/runtime/lifecycle/live_adoption.go`
- `apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/streams_events.go`
- `apps/backend/internal/orchestrator/session_native_delivery_recovery.go`

## Dependencies

01-cursor-status, 02-quiet-ack.

## Risks

A startup deadline inherited by an established socket can interrupt a healthy session.

## Parallelism

`sequential`

## Inputs

[Requirement](../../specs/platform/requirements/delivery-backlog-resume.md),
[design](../../specs/platform/system-design/delivery-backlog-resume.md) and the production and fixture paths in Scenarios.

## Results

Focused Go checks passed for the independent dial lifetime and reconnect paths. A deadline reached before dial leaves no active stream. Cancelling an accepted dial context keeps the reader attached. The desktop and mobile native-resume journeys passed across focused runs. The desktop test initially left recovery unresolved. It passed after routing existing delivery recovery through its specialized path before starting a retry round.

`TestBacklogStandaloneDiscovery` reads full status over HTTP from a newly
opened journal with 8,281 events. The first read took 8 ms and the second under
1 ms, within the two-second limit. `TestBacklogStreamCallers`,
`TestBacklogStartupDeadline`, `TestBacklogResumeAfterRestart`,
`TestBacklogStatusConsumers` and `TestBacklogNativeProof` were not added.
