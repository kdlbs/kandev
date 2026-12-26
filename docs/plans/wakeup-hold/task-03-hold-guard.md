---
id: "03-hold-guard"
specification_version: 1
title: "Hold sessions after Stop and block wakeups"
status: done
wave: 2
depends_on: []
finishes_after: ["02-confirm-stop"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-001
  - REQ-AGENTS-WAKEUP-HOLD-002
acceptance_criteria:
  - AC-AGENTS-WAKEUP-HOLD-001.1
  - AC-AGENTS-WAKEUP-HOLD-001.2
  - AC-AGENTS-WAKEUP-HOLD-001.3
  - AC-AGENTS-WAKEUP-HOLD-001.4
  - AC-AGENTS-WAKEUP-HOLD-001.5
  - AC-AGENTS-WAKEUP-HOLD-001.6
  - AC-AGENTS-WAKEUP-HOLD-001.7
  - AC-AGENTS-WAKEUP-HOLD-002.1
  - AC-AGENTS-WAKEUP-HOLD-002.2
  - AC-AGENTS-WAKEUP-HOLD-002.5
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
---

# Task 03: Hold sessions after Stop and block wakeups

## Summary

Create the persisted hold on a user's Stop, enforce it in the lifecycle manager and
record blocked wakeups. After this order the reported session problem is fixed for
every managed agent, before any new UI.

## In scope

- Hold record, revisions, creation, release, and reading old `opencode_wakeups` pauses.
- Guard before the `Ready` to `Running` change, with bounded buffering and replay on failure.
- Queue drain rule, restart loading and idle suspension.
- Native block for OpenCode and for Claude scheduled prompts.
- Cause and first tool in the blocked record, plus `wakeup_holds_total`.

## Out of scope

- UI, Allow wakeups and Resume agent actions.
- Listing or ending commands.

## Acceptance

1. A shell exit after Stop leaves the session idle with no new turn for every adapter.
2. A restart at any step neither loses the hold nor blocks an accepted prompt.
3. If the process does not exit, its output is shown and Stop works. Explicit user
   Stop still follows the configured cancellation completion policy.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation.go","apps/backend/internal/agent/runtime/lifecycle/execution_store.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_recovery_test.go","apps/backend/internal/agent/runtime/lifecycle/manager.go","apps/backend/internal/agent/runtime/lifecycle/manager_boot_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_events.go","apps/backend/internal/agent/runtime/lifecycle/manager_execution.go","apps/backend/internal/agent/runtime/lifecycle/manager_idle_parking.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go","apps/backend/internal/agent/runtime/lifecycle/manager_ssh_delivery_recovery.go","apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold.go","apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold_retirement.go","apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold_scheduled_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold_test.go","apps/backend/internal/agent/runtime/lifecycle/metrics/metrics.go","apps/backend/internal/agent/runtime/lifecycle/metrics/metrics_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go","apps/backend/internal/agent/runtime/lifecycle/ssh_delivery_reattach_test.go","apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go","apps/backend/internal/agent/runtime/lifecycle/streams.go","apps/backend/internal/agent/runtime/lifecycle/streams_events.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/wakeup_hold_canonical_projection_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_wakeup_hold.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_wakeup_hold_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go","apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_scheduled_ownership_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/wakeup.go","apps/backend/internal/agentctl/server/adapter/transport/acp/wakeup_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_scheduled.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_scheduled_ownership_test.go","apps/backend/internal/agentctl/server/adapter/transport/shared/automatic_control.go","apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go","apps/backend/internal/agentctl/server/process/wakeup_hold_control_test.go","apps/backend/internal/agentctl/types/streams/agent.go","apps/backend/internal/agentctl/types/streams/background_work_contract.go","apps/backend/internal/backendapp/adapters.go","apps/backend/internal/backendapp/adapters_acp_session_test.go","apps/backend/internal/backendapp/main.go","apps/backend/internal/orchestrator/cancel_turn_test.go","apps/backend/internal/orchestrator/ceiling_boot_deadlock_test.go","apps/backend/internal/orchestrator/ceiling_replay.go","apps/backend/internal/orchestrator/dynamic_midturn_agent_turn_test.go","apps/backend/internal/orchestrator/dynamic_midturn_failover.go","apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go","apps/backend/internal/orchestrator/event_handlers_agent.go","apps/backend/internal/orchestrator/event_handlers_streaming.go","apps/backend/internal/orchestrator/event_handlers_wakeup_hold.go","apps/backend/internal/orchestrator/event_handlers_wakeup_hold_test.go","apps/backend/internal/orchestrator/event_handlers_workflow.go","apps/backend/internal/orchestrator/launch_failure_replay_test.go","apps/backend/internal/orchestrator/queue_auto_run_review_test.go","apps/backend/internal/orchestrator/queue_idle_drain.go","apps/backend/internal/orchestrator/queue_idle_drain_test.go","apps/backend/internal/orchestrator/service.go","apps/backend/internal/orchestrator/session_delivery_recovery.go","apps/backend/internal/orchestrator/session_delivery_retry_test.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/task_operations_cancellation_deadline_test.go","apps/backend/internal/orchestrator/task_operations_test.go","apps/backend/internal/orchestrator/task_operations_wakeup_hold.go","apps/backend/internal/orchestrator/wakeup_hold.go","apps/backend/internal/orchestrator/wakeup_hold_test.go","apps/backend/internal/orchestrator/watcher/watcher.go","apps/backend/internal/task/models/models.go","apps/backend/internal/task/models/wakeup_hold.go","apps/backend/internal/task/repository/sqlite/metadata_initial_prompt_submission_cas_test.go","apps/backend/internal/task/repository/sqlite/session.go","apps/backend/internal/task/repository/sqlite/session_manual_stop.go","docs/agent-observability.md","docs/decisions/2026-12-24-wakeup-hold-after-stop.md"],"scenarios":[{"id":"hold-wake","ac":["AC-AGENTS-WAKEUP-HOLD-001.1","AC-AGENTS-WAKEUP-HOLD-001.2","AC-AGENTS-WAKEUP-HOLD-001.6","AC-AGENTS-WAKEUP-HOLD-002.1"],"owner":"03-hold-guard","setup":"Custom ACP peer that reports no background work, with a running shell, plus merged mid-turn, deferred-prompt and SSH-recovery paths","action":"Stop, send late output from the stopped turn, settle cancellation, end the shell, then exercise agent-started failure, prompt_ensure replay and SSH stream recovery","expected":"Late output stays historical on the stopped turn; automatic completion, agent-started failover and deferred prompt_ensure cannot wake a held session; SSH recovery reattaches the accepted submission without resending it; only a user-accepted prompt releases the hold; sibling unaffected","check":"TestCancelAgent_TriggersConfiguredTurnComplete and TestWakeupHold_UserStopStillRunsConfiguredCompletion; TestWakeupHold_BlocksWakeup across orchestrator and lifecycle; TestWakeupHold_SuppressesCanonicalProjectionBeforePersistingHeldEvent and TestWakeupHold_DurableLateOutputDoesNotCreateTurnDuringRetirement; TestMidTurnFailover_AgentStartedTurn and TestMidTurnFailover_HoldAddedBeforeAdmissionDoesNotWakeSession; TestCeilingReplayPromptEnsureStaysDeferredWhileWakeupHeld; TestSSHStreamDropRecoversOriginalSubmission and TestSSHRecoveryReattachesRecordedRemoteProcessWithoutStartingWork","surfaces":[],"risk":"high","cadence":"early"},{"id":"hold-release","ac":["AC-AGENTS-WAKEUP-HOLD-001.3","AC-AGENTS-WAKEUP-HOLD-002.2"],"owner":"03-hold-guard","setup":"Held and blocked sessions with queued messages","action":"Drain the queue unattended, reject a prompt, then accept one while retirement is still running","expected":"Only the accepted prompt ends the hold; one delivery to the same conversation; a later wakeup is allowed","check":"TestWakeupHold_Release","surfaces":[]},{"id":"hold-scope","ac":["AC-AGENTS-WAKEUP-HOLD-001.5","AC-AGENTS-WAKEUP-HOLD-001.7"],"owner":"03-hold-guard","setup":"Running, idle and Send Now sessions, and a peer that rejects cancel","action":"Complete naturally, Send Now, stop while idle, fail a Stop","expected":"No hold in any case","check":"TestWakeupHold_NotCreated","surfaces":[]},{"id":"hold-restart","ac":["AC-AGENTS-WAKEUP-HOLD-001.4"],"owner":"03-hold-guard","setup":"Holds in arming, held and blocked state with retained wakeup events; one old OpenCode pause","action":"Restart the backend, reconnect and resume from idle suspension","expected":"Guard armed before replay; retained wakeup blocked once; old pause honoured","check":"TestWakeupHold_Restart on SQLite, and the metadata case on PostgreSQL in CI; ensureWakeupHoldLoaded runs before recovered SSH delivery replay","surfaces":[],"risk":"high","cadence":"early"},{"id":"hold-unconfirmed","ac":["AC-AGENTS-WAKEUP-HOLD-002.5"],"owner":"03-hold-guard","setup":"Peer that wakes and does not exit","action":"Let retirement time out, then select Stop","expected":"Buffered output appears in order, a status message says the wakeup was not blocked, hold removed, session running, second Stop works","check":"TestWakeupHold_UnconfirmedExit","surfaces":[]},{"id":"hold-native","ac":["AC-AGENTS-WAKEUP-HOLD-001.2"],"owner":"03-hold-guard","setup":"Claude adapter with a due schedule and OpenCode with a verified plugin","action":"Hold, reach the schedule, finish a job, reconnect the adapter","expected":"No scheduled prompt or model call; native state set again after reconnect","check":"TestWakeupHold_ScheduledPrompt and TestOpenCodeStopResume; TestWakeupHold_BlocksScheduledOpenCodeStartWhileHeld; TestOpenCodeWakeupHoldControlsAreSessionScoped; TestOpenCodeACPv2WakeupHoldControlsAreSessionScoped","surfaces":[]}]}
```

## Verification

The highest risk is a guard that blocks the user's own next prompt. Start with
`hold-wake`, then race release against a wakeup with barriers. Assert database turn
rows and peer prompt counts, not only in-memory state.

```bash
(cd apps/backend && go test -v -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/metrics ./internal/agentctl/server/process ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp -run 'WakeupHold|Wakeups|OpenCodeStopResume|OpenCodePausedReplay|IdleSuspension|CancelAgent|CancelTurn')
(cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/... -run 'Wakeup|OpenCodeAutomatic')
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/orchestrator ./internal/agent/runtime/lifecycle -run '^(TestMidTurnFailover_AgentStartedTurn|TestMidTurnFailover_HoldAddedBeforeAdmissionDoesNotWakeSession|TestCeilingReplayPromptEnsureStaysDeferredWhileWakeupHeld|TestSSHStreamDropRecoversOriginalSubmission|TestSSHRecoveryReattachesRecordedRemoteProcessWithoutStartingWork|TestWakeupHold_DurableLateOutputDoesNotCreateTurnDuringRetirement|TestWakeupHold_ReconcilesArmingStateOnRestart)$')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/orchestrator/wakeup_hold.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/queue_idle_drain.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`

## Dependencies

02-confirm-stop provides retirement and resume.

## Risks

- An agent can emit generation-zero text after a cancelled prompt. The guard would then stop an idle process, which costs a resume but loses no message.
- `manager_events.go` and `task_operations.go` are large and change often.

## Parallelism

`sequential`

## Inputs

- [Wakeup hold design](../../specs/agents/system-design/wakeup-hold.md)
- [Hold-after-Stop decision](../../decisions/2026-12-24-wakeup-hold-after-stop.md)
- `manager_idle_parking.go` for buffering and stop ownership.
- `docs/agent-observability.md` for the bounded wakeup-hold metric contract.

## Results

```json
[
  {
    "id": "hold-wake",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "608b7bad77989ef17518c4218f40661211b82ee39d2222230d9e1546f7551205",
    "command": "See Verification and linked evidence.",
    "observed": "The lifecycle and orchestrator checks passed: a held wakeup was retired and recorded without starting a turn or affecting a sibling session.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt": "dec0ae697df121971b7889c98ad2cf5d19b73e8578f3e4db397499534cdb492c"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-release",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "608b7bad77989ef17518c4218f40661211b82ee39d2222230d9e1546f7551205",
    "command": "See Verification and linked evidence.",
    "observed": "The accepted-prompt path released the hold only after prompt acceptance; unattended queue drain and rejected prompt cases retained it.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt": "dec0ae697df121971b7889c98ad2cf5d19b73e8578f3e4db397499534cdb492c"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-scope",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "608b7bad77989ef17518c4218f40661211b82ee39d2222230d9e1546f7551205",
    "command": "See Verification and linked evidence.",
    "observed": "Natural completion, Send Now, idle Stop, and failed cancellation did not create or retain a hold.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt": "dec0ae697df121971b7889c98ad2cf5d19b73e8578f3e4db397499534cdb492c"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-restart",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "608b7bad77989ef17518c4218f40661211b82ee39d2222230d9e1546f7551205",
    "command": "See Verification and linked evidence.",
    "observed": "SQLite restart recovery restored the hold guard before replay, honored retained wakeup events and preserved the legacy OpenCode pause behavior.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-adapters-attempt1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt": "dec0ae697df121971b7889c98ad2cf5d19b73e8578f3e4db397499534cdb492c",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-adapters-attempt1.txt": "e0a445e449149b461f4383eb1758646c6b23bf8daf25c63dea87a51df1c9ea8e"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "96d6c0f8ddc614089c0c0bacc8ca864fdfb5bfd949389a22b7eef2ebbb93c677",
    "command": "See Verification and linked evidence.",
    "observed": "The race detector found that the test polled execution.Status without the ExecutionStore lock while the retirement goroutine updated it.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt1.txt": "db0f83b9106bda3f5d4b3e61b7eca5c9fefdb68a9dd134d0eab4f2011526def1"
    },
    "verdict": "fail",
    "resolution": "The test now observes status through ExecutionStore.WithLock. An intermediate correction failed to compile because it used string instead of v1.AgentStatus; that was corrected before the passing rerun."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "608b7bad77989ef17518c4218f40661211b82ee39d2222230d9e1546f7551205",
    "command": "See Verification and linked evidence.",
    "observed": "The failing-stop path replayed buffered output in order, emitted the wakeup-block-failed notice, removed the hold, and left Stop available; all four lifecycle packages passed with the race detector.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt": "dec0ae697df121971b7889c98ad2cf5d19b73e8578f3e4db397499534cdb492c"
    },
    "verdict": "pass",
    "resolution": "Fixed the unsynchronized test observation and reran the complete lifecycle race check."
  },
  {
    "id": "hold-native",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "608b7bad77989ef17518c4218f40661211b82ee39d2222230d9e1546f7551205",
    "command": "See Verification and linked evidence.",
    "observed": "Lifecycle and adapter checks passed for the OpenCode and Claude scheduled-wakeup controls, including applying native control after reconnect.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-adapters-attempt1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-lifecycle-attempt3.txt": "dec0ae697df121971b7889c98ad2cf5d19b73e8578f3e4db397499534cdb492c",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-adapters-attempt1.txt": "e0a445e449149b461f4383eb1758646c6b23bf8daf25c63dea87a51df1c9ea8e"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-wake",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "53287d01da92291f2b1f6eed25deae9414db3517f0c4b3c552fd1751f4a723cf",
    "command": "See Verification and linked evidence.",
    "observed": "Late output from the stopped turn stayed in history; the retirement and blocked record were each emitted once, no new turn or workflow move occurred, and the sibling session was unaffected.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt": "45c839e796ed7eb3098240de7d4259a79b5000bc849ac3a2edde01343f46a965"
    },
    "verdict": "pass",
    "resolution": "Reran the wakeup-retirement scenario on the final Task 03 input digest after shared Stop-path changes."
  },
  {
    "id": "hold-release",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "53287d01da92291f2b1f6eed25deae9414db3517f0c4b3c552fd1751f4a723cf",
    "command": "See Verification and linked evidence.",
    "observed": "The accepted-prompt path released the hold only after acceptance; unattended queue drain and rejected prompts retained it, and cancellation cleanup removed a failed arming hold with a detached bounded context.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt": "45c839e796ed7eb3098240de7d4259a79b5000bc849ac3a2edde01343f46a965"
    },
    "verdict": "pass",
    "resolution": "Reran the prompt-release race scenario on the final Task 03 input digest after shared Stop-path changes."
  },
  {
    "id": "hold-scope",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "53287d01da92291f2b1f6eed25deae9414db3517f0c4b3c552fd1751f4a723cf",
    "command": "See Verification and linked evidence.",
    "observed": "Natural completion, Send Now, idle Stop, failed Stop and failed turn finalization did not leave a hold; request cancellation did not prevent hold cleanup.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt": "45c839e796ed7eb3098240de7d4259a79b5000bc849ac3a2edde01343f46a965"
    },
    "verdict": "pass",
    "resolution": "Reran the scope-exclusion and cleanup checks on the final Task 03 input digest."
  },
  {
    "id": "hold-restart",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "53287d01da92291f2b1f6eed25deae9414db3517f0c4b3c552fd1751f4a723cf",
    "command": "See Verification and linked evidence.",
    "observed": "SQLite restart recovery restored the hold before replay, honored retained wakeup events and preserved legacy OpenCode pause behavior.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-adapters.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt": "45c839e796ed7eb3098240de7d4259a79b5000bc849ac3a2edde01343f46a965",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-adapters.txt": "04089656fa09d9f383ac09c84c56928cd39146014f318bce904ab8f3e199ac22"
    },
    "verdict": "pass",
    "resolution": "Reran restart recovery on the final Task 03 input digest, including adapter-control coverage."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "53287d01da92291f2b1f6eed25deae9414db3517f0c4b3c552fd1751f4a723cf",
    "command": "See Verification and linked evidence.",
    "observed": "The unconfirmed-exit path replayed buffered output in order, emitted the wakeup-block-failed notice, removed the hold, left the session running and allowed a second Stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt": "45c839e796ed7eb3098240de7d4259a79b5000bc849ac3a2edde01343f46a965"
    },
    "verdict": "pass",
    "resolution": "Reran the unconfirmed-exit scenario on the final Task 03 input digest after later shared Stop-path changes; test synchronization and detached-context cleanup are covered."
  },
  {
    "id": "hold-native",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "53287d01da92291f2b1f6eed25deae9414db3517f0c4b3c552fd1751f4a723cf",
    "command": "See Verification and linked evidence.",
    "observed": "OpenCode and Claude scheduled-wakeup controls passed, including adapter reconnect; lifecycle manager tests confirmed scheduled prompts stay blocked while held.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-adapters.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle.txt": "45c839e796ed7eb3098240de7d4259a79b5000bc849ac3a2edde01343f46a965",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-adapters.txt": "04089656fa09d9f383ac09c84c56928cd39146014f318bce904ab8f3e199ac22"
    },
    "verdict": "pass",
    "resolution": "Reran the native-control and adapter reconnect checks on the final Task 03 input digest after shared Stop-path changes."
  },
  {
    "id": "hold-wake",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "4f03a6635d65bb88a2ddd2d69dcd6fbb6241e9e1ee681ec67112eb981e128c36",
    "command": "See Verification and linked evidence.",
    "observed": "The selected lifecycle, metrics, process, orchestrator, SQLite and backend-adapter tests passed with the race detector. The held wakeup was blocked and the sibling session remained unaffected.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt": "fcbbc12099bc3eaba63425c598e28da335cdb1f9e8142956591d46e7d14a8fa9"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after the process ownership design changed; verbose output confirms the metrics and native hold-control tests ran."
  },
  {
    "id": "hold-release",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "4f03a6635d65bb88a2ddd2d69dcd6fbb6241e9e1ee681ec67112eb981e128c36",
    "command": "See Verification and linked evidence.",
    "observed": "Accepted prompts released the hold only after acceptance; unattended queue drain and rejected prompt cases retained it.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt": "fcbbc12099bc3eaba63425c598e28da335cdb1f9e8142956591d46e7d14a8fa9"
    },
    "verdict": "pass",
    "resolution": "Refreshed prompt-release and queue-drain proof against the current shared design."
  },
  {
    "id": "hold-scope",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "4f03a6635d65bb88a2ddd2d69dcd6fbb6241e9e1ee681ec67112eb981e128c36",
    "command": "See Verification and linked evidence.",
    "observed": "Natural completion, Send Now, idle Stop, cancellation failure and turn-finalization failure did not leave an invalid hold.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt": "fcbbc12099bc3eaba63425c598e28da335cdb1f9e8142956591d46e7d14a8fa9"
    },
    "verdict": "pass",
    "resolution": "Reran scope exclusions and failed-cleanup cases on the current design digest."
  },
  {
    "id": "hold-restart",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "4f03a6635d65bb88a2ddd2d69dcd6fbb6241e9e1ee681ec67112eb981e128c36",
    "command": "See Verification and linked evidence.",
    "observed": "SQLite restart recovery restored the hold before replay, applied retained events and preserved the legacy OpenCode pause; adapter wakeup-control tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-adapters-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt": "fcbbc12099bc3eaba63425c598e28da335cdb1f9e8142956591d46e7d14a8fa9",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-adapters-20261224.txt": "4625d7c62b589b3debe5c057c93d91ac3b94484b0f036e28a6a7d2430519eee2"
    },
    "verdict": "pass",
    "resolution": "Reran restart recovery and adapter reconnect evidence after the design update."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 4,
    "revision": "fd3967e2fe62+dirty",
    "digest": "4f03a6635d65bb88a2ddd2d69dcd6fbb6241e9e1ee681ec67112eb981e128c36",
    "command": "See Verification and linked evidence.",
    "observed": "The unconfirmed-exit path replayed buffered output in order, emitted the failure notice, removed the hold, left the session running and allowed a second Stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt": "fcbbc12099bc3eaba63425c598e28da335cdb1f9e8142956591d46e7d14a8fa9"
    },
    "verdict": "pass",
    "resolution": "Refreshed the synchronized unconfirmed-exit and recovery proof."
  },
  {
    "id": "hold-native",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "4f03a6635d65bb88a2ddd2d69dcd6fbb6241e9e1ee681ec67112eb981e128c36",
    "command": "See Verification and linked evidence.",
    "observed": "OpenCode and Claude scheduled-wakeup controls passed, including adapter reconnect; lifecycle and process tests confirmed hold control remained active.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-adapters-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-lifecycle-20261224.txt": "fcbbc12099bc3eaba63425c598e28da335cdb1f9e8142956591d46e7d14a8fa9",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-refresh-adapters-20261224.txt": "4625d7c62b589b3debe5c057c93d91ac3b94484b0f036e28a6a7d2430519eee2"
    },
    "verdict": "pass",
    "resolution": "Refreshed native hold and reconnect coverage on the final Task 03 digest."
  },
  {
    "id": "hold-wake",
    "attempt": 4,
    "revision": "fd3967e2fe62+dirty",
    "digest": "49e4c2c15f95bcc2ff818259a76585d7b100bfdc6d507c9929a624f97707773b",
    "command": "See Verification and linked evidence.",
    "observed": "The selected lifecycle, metrics, process, orchestrator, SQLite and backend-adapter tests passed with the race detector. The held wakeup was blocked and the sibling session remained unaffected.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt": "fda8c6e22cc3769748809632615b9a43d982de38e2e1ddc43bee2a37cb1a5224"
    },
    "verdict": "pass",
    "resolution": "Reran all lifecycle and process-control checks after the final provider-marker ownership wording update."
  },
  {
    "id": "hold-release",
    "attempt": 4,
    "revision": "fd3967e2fe62+dirty",
    "digest": "49e4c2c15f95bcc2ff818259a76585d7b100bfdc6d507c9929a624f97707773b",
    "command": "See Verification and linked evidence.",
    "observed": "Accepted prompts released the hold only after acceptance; unattended queue drain and rejected prompt cases retained it.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt": "fda8c6e22cc3769748809632615b9a43d982de38e2e1ddc43bee2a37cb1a5224"
    },
    "verdict": "pass",
    "resolution": "Refreshed prompt-release and queue-drain proof against the final design digest."
  },
  {
    "id": "hold-scope",
    "attempt": 4,
    "revision": "fd3967e2fe62+dirty",
    "digest": "49e4c2c15f95bcc2ff818259a76585d7b100bfdc6d507c9929a624f97707773b",
    "command": "See Verification and linked evidence.",
    "observed": "Natural completion, Send Now, idle Stop, cancellation failure and turn-finalization failure did not leave an invalid hold.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt": "fda8c6e22cc3769748809632615b9a43d982de38e2e1ddc43bee2a37cb1a5224"
    },
    "verdict": "pass",
    "resolution": "Reran scope exclusions and failed-cleanup cases on the final design digest."
  },
  {
    "id": "hold-restart",
    "attempt": 4,
    "revision": "fd3967e2fe62+dirty",
    "digest": "49e4c2c15f95bcc2ff818259a76585d7b100bfdc6d507c9929a624f97707773b",
    "command": "See Verification and linked evidence.",
    "observed": "SQLite restart recovery restored the hold before replay, applied retained events and preserved the legacy OpenCode pause; adapter wakeup-control tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-adapters-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt": "fda8c6e22cc3769748809632615b9a43d982de38e2e1ddc43bee2a37cb1a5224",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-adapters-20261224.txt": "7a91dac4ec62fed0e675d0c507ad52ae717c5fa70c45f7a375f33c8c1d07e691"
    },
    "verdict": "pass",
    "resolution": "Reran restart recovery and adapter reconnect checks after final design wording."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 5,
    "revision": "fd3967e2fe62+dirty",
    "digest": "49e4c2c15f95bcc2ff818259a76585d7b100bfdc6d507c9929a624f97707773b",
    "command": "See Verification and linked evidence.",
    "observed": "The unconfirmed-exit path replayed buffered output in order, emitted the failure notice, removed the hold, left the session running and allowed a second Stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt": "fda8c6e22cc3769748809632615b9a43d982de38e2e1ddc43bee2a37cb1a5224"
    },
    "verdict": "pass",
    "resolution": "Refreshed synchronized unconfirmed-exit and recovery proof against final inputs."
  },
  {
    "id": "hold-native",
    "attempt": 4,
    "revision": "fd3967e2fe62+dirty",
    "digest": "49e4c2c15f95bcc2ff818259a76585d7b100bfdc6d507c9929a624f97707773b",
    "command": "See Verification and linked evidence.",
    "observed": "OpenCode and Claude scheduled-wakeup controls passed, including adapter reconnect; lifecycle and process hold-control tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-adapters-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-lifecycle-20261224.txt": "fda8c6e22cc3769748809632615b9a43d982de38e2e1ddc43bee2a37cb1a5224",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-final-adapters-20261224.txt": "7a91dac4ec62fed0e675d0c507ad52ae717c5fa70c45f7a375f33c8c1d07e691"
    },
    "verdict": "pass",
    "resolution": "Reran native hold and reconnect coverage with verbose output on the final Task 03 digest."
  },
  {
    "id": "hold-wake",
    "attempt": 5,
    "revision": "fd3967e2fe62+dirty",
    "digest": "243705ed59a36e7db115d74d1f3a549c853d9cdabec99aea74a684c20fdbf7da",
    "command": "See Verification and linked evidence.",
    "observed": "The selected lifecycle, metrics, process, orchestrator, SQLite and backend-adapter tests passed with the race detector. Held wakeups remained blocked.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log": "80d227d39df599237028e1a3e85388e91a8490a32fdc11f05ebd0d864c5420d5"
    },
    "verdict": "pass",
    "resolution": "Refreshed all selected lifecycle and process-control checks after the final lower-bound design update."
  },
  {
    "id": "hold-release",
    "attempt": 5,
    "revision": "fd3967e2fe62+dirty",
    "digest": "243705ed59a36e7db115d74d1f3a549c853d9cdabec99aea74a684c20fdbf7da",
    "command": "See Verification and linked evidence.",
    "observed": "Accepted prompts released the hold only after acceptance; unattended queue drain and rejected prompt cases retained it.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log": "80d227d39df599237028e1a3e85388e91a8490a32fdc11f05ebd0d864c5420d5"
    },
    "verdict": "pass",
    "resolution": "Refreshed prompt-release and queue-drain coverage after the design update."
  },
  {
    "id": "hold-scope",
    "attempt": 5,
    "revision": "fd3967e2fe62+dirty",
    "digest": "243705ed59a36e7db115d74d1f3a549c853d9cdabec99aea74a684c20fdbf7da",
    "command": "See Verification and linked evidence.",
    "observed": "Natural completion, Send Now, idle Stop, cancellation failure and turn-finalization failure did not leave an invalid hold.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log": "80d227d39df599237028e1a3e85388e91a8490a32fdc11f05ebd0d864c5420d5"
    },
    "verdict": "pass",
    "resolution": "Reran hold scope and failed-cleanup cases on the final design digest."
  },
  {
    "id": "hold-restart",
    "attempt": 5,
    "revision": "fd3967e2fe62+dirty",
    "digest": "243705ed59a36e7db115d74d1f3a549c853d9cdabec99aea74a684c20fdbf7da",
    "command": "See Verification and linked evidence.",
    "observed": "SQLite restart recovery restored the hold before replay, applied retained events and preserved the legacy OpenCode pause; adapter wakeup-control tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log",
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.tFIoiJJY.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log": "80d227d39df599237028e1a3e85388e91a8490a32fdc11f05ebd0d864c5420d5",
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.tFIoiJJY.log": "7bf5dbf7b22f43e310d4a24c032f954ac506db09b99404adcc8c706bbd056e99"
    },
    "verdict": "pass",
    "resolution": "Reran restart recovery and native-control adapter checks after the final design update."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 6,
    "revision": "fd3967e2fe62+dirty",
    "digest": "243705ed59a36e7db115d74d1f3a549c853d9cdabec99aea74a684c20fdbf7da",
    "command": "See Verification and linked evidence.",
    "observed": "The unconfirmed-exit path replayed buffered output in order, emitted the failure notice, removed the hold, left the session running and allowed a second Stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log": "80d227d39df599237028e1a3e85388e91a8490a32fdc11f05ebd0d864c5420d5"
    },
    "verdict": "pass",
    "resolution": "Refreshed synchronized unconfirmed-exit and recovery proof against the final design digest."
  },
  {
    "id": "hold-native",
    "attempt": 5,
    "revision": "fd3967e2fe62+dirty",
    "digest": "243705ed59a36e7db115d74d1f3a549c853d9cdabec99aea74a684c20fdbf7da",
    "command": "See Verification and linked evidence.",
    "observed": "OpenCode and Claude scheduled-wakeup controls passed, including adapter reconnect; lifecycle and process hold-control tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log",
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.tFIoiJJY.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.RNwLGdZQ.log": "80d227d39df599237028e1a3e85388e91a8490a32fdc11f05ebd0d864c5420d5",
      "~/.cache/kdev-control/runs/wakeup-hold/kandev-run.go-test.tFIoiJJY.log": "7bf5dbf7b22f43e310d4a24c032f954ac506db09b99404adcc8c706bbd056e99"
    },
    "verdict": "pass",
    "resolution": "Refreshed native hold and reconnect coverage with verbose output on the final Task 03 digest."
  },
  {
    "id": "hold-wake",
    "attempt": 6,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "44208d96544092aa50afbd65f331a370d1756cff3cbcc852cee2c5b45c19cd18",
    "command": "See Verification and linked evidence.",
    "observed": "A late wakeup stayed blocked without adding a turn or affecting a sibling. Confirmed retirement survived a blocked-metadata write failure, and Allow during retirement ended the hold while replaying buffered output.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-retry-replay-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log": "18f8aec77f30db070717771e8521151c5304cda3ec767cb1a66edf6848fe09e4",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-retry-replay-focused.log": "26d6971b5e48989f15232fb0616b96d8d2431d9f590a8286352aa62377a60a96"
    },
    "verdict": "pass",
    "resolution": "Refreshed wakeup blocking, confirmed-exit retry, and blocked-event projection proof after main was merged."
  },
  {
    "id": "hold-release",
    "attempt": 6,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "44208d96544092aa50afbd65f331a370d1756cff3cbcc852cee2c5b45c19cd18",
    "command": "See Verification and linked evidence.",
    "observed": "Only an accepted prompt released the hold. Allow during retirement ended the retiring state and replayed buffered output in order while the process remained live.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-retry-replay-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log": "18f8aec77f30db070717771e8521151c5304cda3ec767cb1a66edf6848fe09e4",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-retry-replay-focused.log": "26d6971b5e48989f15232fb0616b96d8d2431d9f590a8286352aa62377a60a96"
    },
    "verdict": "pass",
    "resolution": "Reran prompt-release and retirement replay races against the post-merge input digest."
  },
  {
    "id": "hold-scope",
    "attempt": 6,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "44208d96544092aa50afbd65f331a370d1756cff3cbcc852cee2c5b45c19cd18",
    "command": "See Verification and linked evidence.",
    "observed": "Natural completion, Send Now, idle Stop, cancellation failure, and turn-finalization failure did not leave an invalid hold; cancellation-driven workflow auto-advance was suppressed only while the hold existed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log": "18f8aec77f30db070717771e8521151c5304cda3ec767cb1a66edf6848fe09e4"
    },
    "verdict": "pass",
    "resolution": "Reran hold scope exclusions and the explicit-stop workflow regression after main was merged."
  },
  {
    "id": "hold-restart",
    "attempt": 6,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "44208d96544092aa50afbd65f331a370d1756cff3cbcc852cee2c5b45c19cd18",
    "command": "See Verification and linked evidence.",
    "observed": "Restart recovery restored the hold before replay, applied retained events and preserved the legacy OpenCode pause behavior; adapter reconnect controls passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log": "18f8aec77f30db070717771e8521151c5304cda3ec767cb1a66edf6848fe09e4",
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-adapters.log": "46713a2e49a99c44bfa462e9ed4bd9415960a547c70c3f207d622ee5cbeb014f"
    },
    "verdict": "pass",
    "resolution": "Reran restart recovery and scheduled native-control checks against the post-merge input digest."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 7,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "44208d96544092aa50afbd65f331a370d1756cff3cbcc852cee2c5b45c19cd18",
    "command": "See Verification and linked evidence.",
    "observed": "An unconfirmed exit replayed buffered output in order, emitted the failure notice, removed the hold, left the session running and allowed a second Stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-retry-replay-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log": "18f8aec77f30db070717771e8521151c5304cda3ec767cb1a66edf6848fe09e4",
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-retry-replay-focused.log": "26d6971b5e48989f15232fb0616b96d8d2431d9f590a8286352aa62377a60a96"
    },
    "verdict": "pass",
    "resolution": "Reran unconfirmed-exit replay and failure cleanup checks against the post-merge input digest."
  },
  {
    "id": "hold-native",
    "attempt": 6,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "44208d96544092aa50afbd65f331a370d1756cff3cbcc852cee2c5b45c19cd18",
    "command": "See Verification and linked evidence.",
    "observed": "OpenCode and Claude scheduled-wakeup controls passed, including adapter reconnect; scheduled wakeup prompts have their own message sentence and do not render as ordinary job titles.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-lifecycle.log": "18f8aec77f30db070717771e8521151c5304cda3ec767cb1a66edf6848fe09e4",
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-03-adapters.log": "46713a2e49a99c44bfa462e9ed4bd9415960a547c70c3f207d622ee5cbeb014f"
    },
    "verdict": "pass",
    "resolution": "Reran native scheduled-wakeup and adapter reconnect checks against the post-merge input digest."
  },
  {
    "id": "hold-wake",
    "attempt": 7,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "2862cde6b40156901d53c2896dd2ff83ea42ca54e8b1636530a56961d566f928",
    "command": "See Verification and linked evidence.",
    "observed": "Durable projection and orchestrator regressions passed: stopped-turn output remains attached to its turn, active prompt output projects before hold release, wakeup output adds no turn, and explicit Stop still performs configured workflow completion.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log": "5d0b64f653b69c1d35dee6c37fa1ffdc788ae7d18c8c8918301f2d0cfd8b57f5"
    },
    "verdict": "pass",
    "resolution": "Reran durable projection and explicit Stop completion regressions after the review corrections."
  },
  {
    "id": "hold-release",
    "attempt": 7,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "2862cde6b40156901d53c2896dd2ff83ea42ca54e8b1636530a56961d566f928",
    "command": "See Verification and linked evidence.",
    "observed": "Single, batched and combined durable projection tests passed for a new prompt before hold release and Resume after generation reset. Only accepted prompts release the hold.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log": "5d0b64f653b69c1d35dee6c37fa1ffdc788ae7d18c8c8918301f2d0cfd8b57f5"
    },
    "verdict": "pass",
    "resolution": "Reran active-prompt and Resume projection coverage before acceptance releases the hold."
  },
  {
    "id": "hold-scope",
    "attempt": 7,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "2862cde6b40156901d53c2896dd2ff83ea42ca54e8b1636530a56961d566f928",
    "command": "See Verification and linked evidence.",
    "observed": "Hold scope exclusions passed, including natural completion, Send Now, failed cancellation and retained output controls. Wakeup workflow completion is held while user cancellation still completes its configured transition.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log": "5d0b64f653b69c1d35dee6c37fa1ffdc788ae7d18c8c8918301f2d0cfd8b57f5"
    },
    "verdict": "pass",
    "resolution": "Reran hold scope controls against the final Stop and wakeup causes."
  },
  {
    "id": "hold-restart",
    "attempt": 7,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "2862cde6b40156901d53c2896dd2ff83ea42ca54e8b1636530a56961d566f928",
    "command": "See Verification and linked evidence.",
    "observed": "SQLite restart recovery restored the hold before replay, honored retained wakeup events and preserved the legacy OpenCode pause behavior; scheduled wakeup adapter controls passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log": "5d0b64f653b69c1d35dee6c37fa1ffdc788ae7d18c8c8918301f2d0cfd8b57f5",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-adapters.log": "f22fa2750b4967fd7c52b6fd446df76ac8ad5112708295edd96fa510bcc51630"
    },
    "verdict": "pass",
    "resolution": "Reran restart recovery and native-control adapter checks on the final code."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 8,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "2862cde6b40156901d53c2896dd2ff83ea42ca54e8b1636530a56961d566f928",
    "command": "See Verification and linked evidence.",
    "observed": "Unconfirmed retirement replayed buffered events in order, emitted the failure notice, removed the hold, left the session running and allowed a second Stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log": "5d0b64f653b69c1d35dee6c37fa1ffdc788ae7d18c8c8918301f2d0cfd8b57f5"
    },
    "verdict": "pass",
    "resolution": "Reran unconfirmed-exit replay and cleanup checks on the final code."
  },
  {
    "id": "hold-native",
    "attempt": 7,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "2862cde6b40156901d53c2896dd2ff83ea42ca54e8b1636530a56961d566f928",
    "command": "See Verification and linked evidence.",
    "observed": "Scheduled wakeup hold controls and adapter reconnect tests passed. Scheduled wakeup prompts retain their own localized transcript sentence.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-lifecycle.log": "5d0b64f653b69c1d35dee6c37fa1ffdc788ae7d18c8c8918301f2d0cfd8b57f5",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task03-adapters.log": "f22fa2750b4967fd7c52b6fd446df76ac8ad5112708295edd96fa510bcc51630"
    },
    "verdict": "pass",
    "resolution": "Reran scheduled-wakeup and adapter reconnect checks after the Stop-cause correction."
  },
  {
    "id": "hold-wake",
    "attempt": 8,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "e252c1bfc5537667fa14fe7c8bbb18ae45a5d148a7908f9ceeb61f3865556971",
    "command": "See Verification and linked evidence.",
    "observed": "Held wakeups stayed historical and created no turn; agent-started turns, deferred prompt_ensure and SSH recovery did not wake the held session.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log",
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-current-main-paths.7e0xcI4P.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log": "b648c1decadd19a8e9dacd1e6ba88deb8902daec98ee02d25d3d2713d418536e",
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-current-main-paths.7e0xcI4P.log": "4d57b6f25cdd4f8a3db6bf935a2542b3512127b269a3cd4328bf5fa16ce6322a"
    },
    "verdict": "pass",
    "resolution": "Refreshed hold and current-main agent-started, SSH-recovery, and deferred-prompt checks."
  },
  {
    "id": "hold-release",
    "attempt": 8,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "e252c1bfc5537667fa14fe7c8bbb18ae45a5d148a7908f9ceeb61f3865556971",
    "command": "See Verification and linked evidence.",
    "observed": "Only an accepted prompt released the hold; unattended queue drain and rejected prompts left it in place.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log": "b648c1decadd19a8e9dacd1e6ba88deb8902daec98ee02d25d3d2713d418536e"
    },
    "verdict": "pass",
    "resolution": "Refreshed prompt-release and queue-drain race evidence after rebasing."
  },
  {
    "id": "hold-scope",
    "attempt": 8,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "e252c1bfc5537667fa14fe7c8bbb18ae45a5d148a7908f9ceeb61f3865556971",
    "command": "See Verification and linked evidence.",
    "observed": "Natural completion, Send Now and failed Stop did not retain a hold; configured user-Stop completion remained enabled.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log": "b648c1decadd19a8e9dacd1e6ba88deb8902daec98ee02d25d3d2713d418536e"
    },
    "verdict": "pass",
    "resolution": "Refreshed hold scope exclusions and the explicit-Stop workflow regression after rebasing."
  },
  {
    "id": "hold-restart",
    "attempt": 8,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "e252c1bfc5537667fa14fe7c8bbb18ae45a5d148a7908f9ceeb61f3865556971",
    "command": "See Verification and linked evidence.",
    "observed": "Restart recovery restored holds before event replay and preserved legacy OpenCode pause behavior; native scheduled-wakeup adapter controls passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log",
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-adapters.CHT6Bycn.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log": "b648c1decadd19a8e9dacd1e6ba88deb8902daec98ee02d25d3d2713d418536e",
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-adapters.CHT6Bycn.log": "7b179d2fa71e5db28afe33cf6a53c888133b6287da6befe2c4f0c7638f908655"
    },
    "verdict": "pass",
    "resolution": "Refreshed SQLite restart and native adapter reconnect evidence after rebasing."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 9,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "e252c1bfc5537667fa14fe7c8bbb18ae45a5d148a7908f9ceeb61f3865556971",
    "command": "See Verification and linked evidence.",
    "observed": "Unconfirmed retirement replayed buffered events in order, emitted the failure notice, removed the hold and left Stop available.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log": "b648c1decadd19a8e9dacd1e6ba88deb8902daec98ee02d25d3d2713d418536e"
    },
    "verdict": "pass",
    "resolution": "Refreshed failure cleanup and buffered-event replay evidence after rebasing."
  },
  {
    "id": "hold-native",
    "attempt": 8,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "e252c1bfc5537667fa14fe7c8bbb18ae45a5d148a7908f9ceeb61f3865556971",
    "command": "See Verification and linked evidence.",
    "observed": "OpenCode and Claude scheduled-wakeup controls, including adapter reconnect, passed while held sessions remained blocked.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log",
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-adapters.CHT6Bycn.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-lifecycle.h0Yfd99K.log": "b648c1decadd19a8e9dacd1e6ba88deb8902daec98ee02d25d3d2713d418536e",
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task03-adapters.CHT6Bycn.log": "7b179d2fa71e5db28afe33cf6a53c888133b6287da6befe2c4f0c7638f908655"
    },
    "verdict": "pass",
    "resolution": "Refreshed native hold-control and reconnect evidence after rebasing."
  },
  {
    "id": "hold-wake",
    "attempt": 9,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "70c369b01c2a4a9e1ab00053e19e2bb2918afc443d12b99650813aada4919a2a",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/metrics ./internal/agentctl/server/process ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp -run 'WakeupHold|Wakeups|OpenCodeStopResume|OpenCodePausedReplay|IdleSuspension|CancelAgent|CancelTurn'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/orchestrator ./internal/agent/runtime/lifecycle -run '^(TestMidTurnFailover_AgentStartedTurn|TestMidTurnFailover_HoldAddedBeforeAdmissionDoesNotWakeSession|TestCeilingReplayPromptEnsureStaysDeferredWhileWakeupHeld|TestSSHStreamDropRecoversOriginalSubmission|TestSSHRecoveryReattachesRecordedRemoteProcessWithoutStartingWork|TestWakeupHold_DurableLateOutputDoesNotCreateTurnDuringRetirement|TestWakeupHold_ReconcilesArmingStateOnRestart)$'",
    "observed": "Held wakeups stayed historical and created no turn. Agent-started turns, deferred prompt_ensure and SSH recovery did not wake the held session.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-main-paths.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log": "6957a35bd4dbaa4f5aa63578d0beaed73f3ded3de26ba734a8cdc51114ae7e0e",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-main-paths.log": "61e4533450195a166b0e02391206f73615bc896a6b0d09f1f22fc4a3aa9401a3"
    },
    "verdict": "pass",
    "resolution": "Reran hold wakeup and merged-main recovery regressions against the finalized plan inputs."
  },
  {
    "id": "hold-release",
    "attempt": 9,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "70c369b01c2a4a9e1ab00053e19e2bb2918afc443d12b99650813aada4919a2a",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/metrics ./internal/agentctl/server/process ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp -run 'WakeupHold|Wakeups|OpenCodeStopResume|OpenCodePausedReplay|IdleSuspension|CancelAgent|CancelTurn'",
    "observed": "Only an accepted user prompt released the hold; unattended queue drain and rejected prompts left it in place.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log": "6957a35bd4dbaa4f5aa63578d0beaed73f3ded3de26ba734a8cdc51114ae7e0e"
    },
    "verdict": "pass",
    "resolution": "Reran prompt-release and queue-drain regressions against the finalized plan inputs."
  },
  {
    "id": "hold-scope",
    "attempt": 9,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "70c369b01c2a4a9e1ab00053e19e2bb2918afc443d12b99650813aada4919a2a",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/metrics ./internal/agentctl/server/process ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp -run 'WakeupHold|Wakeups|OpenCodeStopResume|OpenCodePausedReplay|IdleSuspension|CancelAgent|CancelTurn'",
    "observed": "Natural completion, Send Now and failed Stop did not retain a hold; configured user-Stop completion remained enabled.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log": "6957a35bd4dbaa4f5aa63578d0beaed73f3ded3de26ba734a8cdc51114ae7e0e"
    },
    "verdict": "pass",
    "resolution": "Reran hold scope exclusions and the configured Stop path against the finalized plan inputs."
  },
  {
    "id": "hold-restart",
    "attempt": 9,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "70c369b01c2a4a9e1ab00053e19e2bb2918afc443d12b99650813aada4919a2a",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/metrics ./internal/agentctl/server/process ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp -run 'WakeupHold|Wakeups|OpenCodeStopResume|OpenCodePausedReplay|IdleSuspension|CancelAgent|CancelTurn'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/... -run 'Wakeup|OpenCodeAutomatic'",
    "observed": "Restart recovery restored holds before event replay and preserved legacy OpenCode pause behavior; native scheduled-wakeup controls passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log": "6957a35bd4dbaa4f5aa63578d0beaed73f3ded3de26ba734a8cdc51114ae7e0e",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-adapters.log": "3f7243bbe34cfabed7b6132de9d52953d399dd2a7d71e2aa5d76154c7e6bcf4e"
    },
    "verdict": "pass",
    "resolution": "Reran restart recovery and native adapter reconnect checks against the finalized plan inputs."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 10,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "70c369b01c2a4a9e1ab00053e19e2bb2918afc443d12b99650813aada4919a2a",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/metrics ./internal/agentctl/server/process ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp -run 'WakeupHold|Wakeups|OpenCodeStopResume|OpenCodePausedReplay|IdleSuspension|CancelAgent|CancelTurn'",
    "observed": "Unconfirmed retirement replayed buffered events in order, emitted the failure notice, removed the hold and left Stop available.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log": "6957a35bd4dbaa4f5aa63578d0beaed73f3ded3de26ba734a8cdc51114ae7e0e"
    },
    "verdict": "pass",
    "resolution": "Reran failure cleanup and buffered-event replay against the finalized plan inputs."
  },
  {
    "id": "hold-native",
    "attempt": 9,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "70c369b01c2a4a9e1ab00053e19e2bb2918afc443d12b99650813aada4919a2a",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/metrics ./internal/agentctl/server/process ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp -run 'WakeupHold|Wakeups|OpenCodeStopResume|OpenCodePausedReplay|IdleSuspension|CancelAgent|CancelTurn'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/... -run 'Wakeup|OpenCodeAutomatic'",
    "observed": "OpenCode and Claude scheduled-wakeup controls, including reconnect, passed while held sessions remained blocked.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-lifecycle.log": "6957a35bd4dbaa4f5aa63578d0beaed73f3ded3de26ba734a8cdc51114ae7e0e",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task03-adapters.log": "3f7243bbe34cfabed7b6132de9d52953d399dd2a7d71e2aa5d76154c7e6bcf4e"
    },
    "verdict": "pass",
    "resolution": "Reran native scheduled-wakeup controls and adapter reconnect checks against the finalized plan inputs."
  },
  {
    "id": "hold-wake",
    "attempt": 10,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "fd9231a5ab5a51aeca547b0c17bf3fa25c215932a1ec91120021a851ec2fddc6",
    "command": "See Verification and linked evidence.",
    "observed": "Held wakeups stayed historical and created no turn. Agent-started turns, deferred prompt_ensure and SSH recovery did not wake the held session; the recovery regressions merged from #6201, #6198 and #5812 passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-6201-6198-5812.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log": "65d95dc8a8d21c054ad392d4013d4adcff6d44547885aabfcd39e9fd8c2710bf",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-6201-6198-5812.log": "d70163b368faa2d319dcc76862bbe4b48b241f0da17262b50fe3a092aa6393ba"
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-release",
    "attempt": 10,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "fd9231a5ab5a51aeca547b0c17bf3fa25c215932a1ec91120021a851ec2fddc6",
    "command": "See Verification and linked evidence.",
    "observed": "Only an accepted user prompt released the hold; unattended queue drain and rejected prompts left it in place.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log": "65d95dc8a8d21c054ad392d4013d4adcff6d44547885aabfcd39e9fd8c2710bf"
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-scope",
    "attempt": 10,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "fd9231a5ab5a51aeca547b0c17bf3fa25c215932a1ec91120021a851ec2fddc6",
    "command": "See Verification and linked evidence.",
    "observed": "Natural completion, Send Now and failed Stop did not retain a hold; configured user-Stop completion remained enabled.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log": "65d95dc8a8d21c054ad392d4013d4adcff6d44547885aabfcd39e9fd8c2710bf"
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-restart",
    "attempt": 10,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "fd9231a5ab5a51aeca547b0c17bf3fa25c215932a1ec91120021a851ec2fddc6",
    "command": "See Verification and linked evidence.",
    "observed": "Restart recovery restored holds before event replay and retained the legacy OpenCode pause behavior; all native adapter wakeup-control tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log": "65d95dc8a8d21c054ad392d4013d4adcff6d44547885aabfcd39e9fd8c2710bf",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-adapters.log": "21ce5b85640ac53472de13fc0775b3f6b5f5fb051766bcddf52dfc4a617244fa"
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 11,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "fd9231a5ab5a51aeca547b0c17bf3fa25c215932a1ec91120021a851ec2fddc6",
    "command": "See Verification and linked evidence.",
    "observed": "Unconfirmed retirement replayed buffered events in order, emitted the failure notice, removed the hold and left Stop available.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log": "65d95dc8a8d21c054ad392d4013d4adcff6d44547885aabfcd39e9fd8c2710bf"
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-native",
    "attempt": 10,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "fd9231a5ab5a51aeca547b0c17bf3fa25c215932a1ec91120021a851ec2fddc6",
    "command": "See Verification and linked evidence.",
    "observed": "OpenCode and Claude scheduled-wakeup controls, including reconnect, passed while held sessions remained blocked.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-core.log": "65d95dc8a8d21c054ad392d4013d4adcff6d44547885aabfcd39e9fd8c2710bf",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task03-adapters.log": "21ce5b85640ac53472de13fc0775b3f6b5f5fb051766bcddf52dfc4a617244fa"
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-wake",
    "attempt": 11,
    "revision": "5fedbf3404ec",
    "digest": "6fcec9152da17929066dc082447b288ce70281c1ac38b6ef44e0839a1e2b8dc6",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt": "2483dc020d99a09f5a4bc45d486e0705586940b6e705126fd3946981f6e1b521"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "hold-release",
    "attempt": 11,
    "revision": "5fedbf3404ec",
    "digest": "6fcec9152da17929066dc082447b288ce70281c1ac38b6ef44e0839a1e2b8dc6",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt": "2483dc020d99a09f5a4bc45d486e0705586940b6e705126fd3946981f6e1b521"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "hold-scope",
    "attempt": 11,
    "revision": "5fedbf3404ec",
    "digest": "6fcec9152da17929066dc082447b288ce70281c1ac38b6ef44e0839a1e2b8dc6",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt": "2483dc020d99a09f5a4bc45d486e0705586940b6e705126fd3946981f6e1b521"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "hold-restart",
    "attempt": 11,
    "revision": "5fedbf3404ec",
    "digest": "6fcec9152da17929066dc082447b288ce70281c1ac38b6ef44e0839a1e2b8dc6",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt": "2483dc020d99a09f5a4bc45d486e0705586940b6e705126fd3946981f6e1b521"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "hold-unconfirmed",
    "attempt": 12,
    "revision": "5fedbf3404ec",
    "digest": "6fcec9152da17929066dc082447b288ce70281c1ac38b6ef44e0839a1e2b8dc6",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt": "2483dc020d99a09f5a4bc45d486e0705586940b6e705126fd3946981f6e1b521"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "hold-native",
    "attempt": 11,
    "revision": "5fedbf3404ec",
    "digest": "6fcec9152da17929066dc082447b288ce70281c1ac38b6ef44e0839a1e2b8dc6",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-03-pr6251-fixup.txt": "2483dc020d99a09f5a4bc45d486e0705586940b6e705126fd3946981f6e1b521"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  }
]
```
