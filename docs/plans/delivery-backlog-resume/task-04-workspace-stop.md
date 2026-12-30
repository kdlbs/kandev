---
id: "04-workspace-stop"
specification_version: 1
title: "Confirm workspace shutdown before retry"
status: in_progress
wave: 4
depends_on: ["01-cursor-status","02-quiet-ack","03-resume"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002
acceptance_criteria:
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.1
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.10
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.11
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
  - ../../specs/platform/system-design/delivery-backlog-resume.md
---

# Task 04: Confirm workspace shutdown before retry

## Summary

A failed startup can leave a workspace-only runtime for the next Resume to
stop. Let that attempt continue after confirmed late cleanup while retaining
the current refusal when the outcome is unknown.

## In scope

First measure the real teardown path. Distinguish HTTP shutdown, admission
drain, the already-stopped provider branch including late goroutine drain,
project restoration, prepared owners, cleanup hooks, writer drain, journal
lock acquisition, database close and lease release. Compare idle and busy
runs on the same host, recording elapsed times, load and completion order.
Include four expired full reads forced onto the fallback path. Compare
reader drain with a clean stop after the cancellation fix. Keep diagnostic fields bounded and free of private payloads. If a repeatable
stage dominates, correct the measured contention within its ownership rules
and rerun the comparison. If unreproduced, record the remaining uncertainty.
A successful synthetic delay test proves the retry policy only. The reported
reader experiment does not establish the cause of the 78-second incident.

Under the existing Resume lock, reconcile an ambiguous standalone DELETE
timeout using the [retry design](../../specs/platform/system-design/delivery-backlog-resume.md#retry-after-a-failed-launch).
Preserve the caller's cancellation and distinguish the detached server stop.
Verify the exact control identity before and after the wait. Keep existing
localized cleanup failure feedback. No rendered change is required.

## Out of scope

No repeated destructive requests, changes to remote executors, automatic
takeover, longer global client timeouts or offline manipulation of user data.

## Acceptance

- Record the stage measurements before optimizing any teardown step.
- One confirmed late stop permits one retained-session launch. The first
  failed attempt and its workspace history remain inspectable.
- Unconfirmed cleanup preserves tracking, credentials, lease and retry
  eligibility. Cancellation or an owner change prevents late launch.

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
    "apps/backend/internal/agent/runtime/agentctl/control.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_retention.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone_test.go",
    "apps/backend/internal/agentctl/server/api/control_server.go",
    "apps/backend/internal/agentctl/server/instance/instance.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/instance/manager_shutdown_test.go",
    "apps/backend/internal/agentctl/server/process/provider_stop.go",
    "apps/backend/internal/agentctl/server/process/delivery_batch.go",
    "apps/backend/internal/agentctl/server/process/managed_runtime_test.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_cleanup.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_cleanup_failure_test.go",
    "apps/backend/internal/agentctl/journal/stream_rollover.go",
    "apps/backend/internal/agentctl/journal/successor_stream.go",
    "apps/backend/internal/agentctl/journal/journal_operation_test.go",
    "apps/backend/internal/agentctl/journal/successor_stream_test.go",
    "docs/agent-observability.md"
  ],
  "scenarios": [
    {
      "id": "teardown-cost",
      "ac": [
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.10",
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.11"
      ],
      "owner": "04-workspace-stop",
      "setup": "Small and incident-scale journals, idle, active status reader, then queued writer. Include a completed workspace process.",
      "action": "Time teardown stage boundaries through actual instance removal. Release a gated reader, then reopen the journal.",
      "expected": "Identify waits separately. Preserve committed records and release the lease exactly once only after cleanup.",
      "check": "Outstanding, not written in full: TestBacklogTeardownStages in managed_runtime_test.go",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "unconfirmed-stop",
      "ac": [
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.10",
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.11"
      ],
      "owner": "04-workspace-stop",
      "setup": "Authenticated standalone control peer and one tracked workspace. Control time independently of wall time.",
      "action": "Expire DELETE, then vary exact GET between stopping forever, wrong owner, generic 404, transport loss and replacement. Also test cancellation and explicit 500.",
      "expected": "No successor launch or destructive cleanup. Preserve the retry state and failure cause. A late stop cannot revive a cancelled attempt.",
      "check": "TestStandaloneResumeStopConfirmation in executor_standalone_test.go and TestResumeSessionCleanupFailure",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "workspace-retry",
      "ac": [
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.1",
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.10",
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.11"
      ],
      "owner": "04-workspace-stop",
      "setup": "Fail native startup, restore a workspace-only execution and retain its original native token.",
      "action": "Resume. Simulate a 30-second DELETE timeout, stopping through second 78, then authenticated exact absence. Race a second request and reload.",
      "expected": "No early replacement. Finish cleanup once, load the same native ID once, retain history and deliver only the new authorized follow-up once.",
      "check": "TestResumeAfterSlowWorkspaceStop in executor_resume_cleanup_failure_test.go",
      "surfaces": [],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

The main risk is mistaking an unreachable or replaced control server for a
stopped runtime. Verify a recognized absent-instance response on the pinned
epoch against an unrelated 404, lease reuse, unresponsive control, a shorter
parent deadline and an indefinitely stopping instance. Use controlled timers
to cover the 90-second total ceiling. Count DELETEs, cleanup callbacks, port
releases, native loads and prompt submissions. Check persisted identity and
inventory independently. Include a subsequent successful user retry following
refusal. Exercise the real control client and lifecycle in the integrated test,
using the existing mock ACP boundary. Check the existing cleanup cause rather
than the startup timeout on refusal. Recheck earlier orders affected by shared
inputs on the final candidate.

```bash
(cd apps/backend && KANDEV_TEST_LARGE_BACKLOG=1 go test -trimpath -tags fts5 -count=1 -v -run '^(TestJournalCloseDuringReplay|TestJournalShutdownLifecycle|TestStopInstance.*|TestStandaloneExecutorStopInstance|TestStandaloneResumeStopConfirmation|TestResumeSessionCleanupFailure|TestResumeAfterSlowWorkspaceStop)$' ./internal/agentctl/server/process ./internal/agentctl/journal ./internal/agentctl/server/instance ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/agentctl/control.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go`
- `apps/backend/internal/agent/runtime/lifecycle/workspace_retention.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_standalone_test.go`
- `apps/backend/internal/agentctl/server/api/control_server.go`
- `apps/backend/internal/agentctl/server/instance/instance.go`
- `apps/backend/internal/agentctl/server/instance/manager.go`
- `apps/backend/internal/agentctl/server/instance/manager_shutdown_test.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/provider_stop.go`
- `apps/backend/internal/agentctl/server/process/delivery_batch.go`
- `apps/backend/internal/agentctl/server/process/managed_runtime_test.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/executor/executor_resume_cleanup.go`
- `apps/backend/internal/orchestrator/executor/executor_resume_cleanup_failure_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agentctl/journal/journal.go`

## Dependencies

01-cursor-status, 02-quiet-ack and 03-resume supply the status reader,
journal behavior and native retry path exercised together.

## Risks

A server may retain a failed target marked stopping. Bound observation and
refuse on expiry. Do not log environment data from instance inspection.

## Parallelism

`sequential`

## Inputs

[Agents requirements](../../specs/agents/requirements/agent-resume-runtime-recovery.md),
[Agents design](../../specs/agents/system-design/agent-resume-runtime-recovery.md)
and [instance stop design](../../specs/platform/system-design/agentctl-instance-stop.md).

## Results

Focused control-client tests passed for late confirmed absence, a changed lease, a still-stopping instance and ambiguous HTTP response. Existing idle reclaim and Resume cleanup checks also passed. The journal cancellation test confirms close drains the cancelled reader. The original 78-second stop still lacks a teardown trace.

`TestResumeAfterSlowWorkspaceStop` (in `standalone_resume_stop_test.go`) covers
a stop request that outlives the first try. The next try confirms the same stop
without a second delete. `TestStartupRetryWaitsForPreviousWorkspace` covers the
retry round. `TestBacklogTeardownStages` was not added, so there are no teardown
stage measurements.
