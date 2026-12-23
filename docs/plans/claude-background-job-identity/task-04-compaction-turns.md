---
id: "04-compaction-turns"
specification_version: 1
title: "End compaction-only turns"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
acceptance_criteria:
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.11
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
---

# Task 04: End compaction-only turns

## Summary

When Claude compacts an idle session, close the turn at its idle report. Release the session and queue without moving the task's workflow. Do this task first.

## In scope

- Arm unsolicited activity from live root compaction updates.
- Mark completions of cycles that contained only compaction, and carry the marker to `handleAgentReady`.
- Settle marked turns through the existing no-workflow branch.
- Prove that Stop releases a session with an open compaction turn, and that the next message is delivered.
- Add a compaction-only cycle to the v2 mock agent and the notification recovery browser flows.

## Out of scope

- The bridge's idle-compaction timer and threshold.
- Timers, sweeps or direct database repair for sessions that are already stuck.
- Workflow evaluation for turns with any other activity, and for Stop.
- The ACP v1 finalizer.

## Acceptance

1. Running, compaction and idle without a prompt settle one turn for completed, failed and cancelled compactions.
2. The session accepts messages, its queue drains once and its workflow step does not change.
3. Mixed cycles still evaluate the workflow, and stale, replayed or child compactions settle nothing.

## ASCII UI preview

UI-03 from the [full preview](plan.md#ascii-ui-preview), for 002.11. Text is illustrative:

```text
Before: Context compacted / Working... 2h 24m 51s / [Queue instructions...] [Stop]
After:  Context compacted /                         [Continue working... ] [Send]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_async_turn_identity_test.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/native_async_step_completion_test.go",
    "apps/backend/cmd/mock-agent/acp_preview.go",
    "apps/web/e2e/helpers/claude-notification-recovery.ts",
    "apps/web/e2e/tests/session/acp-v2-notification-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-acp-v2-notification-recovery.spec.ts",
    "apps/backend/internal/orchestrator/watcher/watcher_test.go"
  ],
  "scenarios": [
    {
      "id": "compaction-settles",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.11"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Attach a v2 wire session with no prompt.",
      "action": "Send running, compaction in_progress, then completed, failed or cancelled, then idle twice. Repeat with a message in the cycle.",
      "expected": "One synthetic completion per cycle. Only the compaction-only cycles carry the maintenance marker.",
      "check": "Go wire test",
      "surfaces": [],
      "owner": "04-compaction-turns"
    },
    {
      "id": "compaction-fences",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.11"
      ],
      "setup": "Use a replayed compaction, a child compaction, a late terminal update for a settled compaction, and a prompt sent during compaction.",
      "action": "Report idle.",
      "expected": "The first three settle nothing. The prompt keeps its own completion.",
      "check": "Go wire test",
      "surfaces": [],
      "owner": "04-compaction-turns"
    },
    {
      "id": "workflow-stays",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.11"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Put a session in a step whose on_turn_complete moves the task. Open a compaction turn, with and without a queued auto-run message.",
      "action": "Deliver the marked completion, then the same completion without the marker in a fresh fixture.",
      "expected": "Marked: the turn closes, the step stays, and the queued message is sent once. Unmarked: the task moves as before.",
      "check": "Go lifecycle payload test and orchestrator test with repository readback",
      "surfaces": [],
      "owner": "04-compaction-turns"
    },
    {
      "id": "stop-releases-stuck",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.11"
      ],
      "setup": "Store a RUNNING session with an open compaction turn, an idle agent and no live prompt.",
      "action": "Stop it, then send a message.",
      "expected": "The turn closes, the session waits for input, and the message is delivered once.",
      "check": "Go orchestrator test",
      "surfaces": [],
      "owner": "04-compaction-turns"
    },
    {
      "id": "idle-compaction-journey",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.11"
      ],
      "setup": "Finish a mock v2 turn, then release a compaction-only cycle.",
      "action": "Queue a message during compaction, let it finish, then reload.",
      "expected": "The working timer ends, the queued message is answered once, and the composer sends directly afterwards.",
      "check": "Managed Playwright, chromium and mobile-chrome, with session state readback",
      "surfaces": [
        "desktop/chat",
        "phone/chat"
      ],
      "owner": "04-compaction-turns"
    }
  ]
}
```

## Verification

Write `TestWireCompactionOnlyTurnSettles` first and confirm that it times out waiting for `complete`. The highest risk is an idle compaction moving a task, so run the workflow test before the browser work.

```bash
(cd apps/backend && go test ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire.*(Compaction|Unsolicited|Wake)' -count=1)
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'NativeAsync|Wakeup' -count=1)
(cd apps/backend && go test ./internal/orchestrator/... -run 'NativeAsync|MaintenanceOnly|WakeRequest|CancelAgent|ExplicitCancellation' -count=1)
(cd apps/backend && go test ./cmd/mock-agent -run 'Preview' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/session/acp-v2-notification-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-acp-v2-notification-recovery.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/types/streams/agent.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/event_types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_async_turn_identity_test.go`
- `apps/backend/internal/orchestrator/watcher/watcher.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/native_async_step_completion_test.go`
- `apps/backend/cmd/mock-agent/acp_preview.go`
- `apps/web/e2e/helpers/claude-notification-recovery.ts`
- `apps/web/e2e/tests/session/acp-v2-notification-recovery.spec.ts`
- `apps/web/e2e/tests/session/mobile-acp-v2-notification-recovery.spec.ts`

## Dependencies

None.

## Risks

A lost or wrong marker changes workflow behavior. Clear it on any other qualifying activity and default to current behavior when it is absent.

## Parallelism

`sequential`

## Inputs

- The linked system design and the plan's evidence section.
- Existing tests beside each listed source file.

## Results

Implemented maintenance-only compaction turn settlement through adapter marker, lifecycle payload, watcher field and orchestrator no-workflow branch, plus mock compaction cycle and desktop/mobile E2E. Fresh focused Go tests and both Chromium projects passed.

```json
[
  {
    "id": "compaction-settles",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "ACP v2 arms activity from live root compaction updates and emits one synthetic maintenance-only completion at idle for completed, failed and cancelled compaction, clears it on duplicate idle, and keeps a normal completion with message or permission activity.",
    "digest": "ed12d2a1d6e88a7df718e7e70a26d62a80ffe5c69568048cf6edb11f5dfc95d5",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-compaction.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/lifecycle-maintenance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-compaction.log": "569f1edbb2f433b8f32906026c66bdce8d698a539a5495142ff161a1d14f4cf7",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/lifecycle-maintenance.log": "7a52a983bdceeddb1a5c2feaf854958279a727edf366bb1fabc4698ba74d1e2e"
    }
  },
  {
    "id": "compaction-fences",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Replayed and child compactions and terminal updates for a known compaction do not arm or settle a turn; a prompt sent during compaction keeps its own numbered completion.",
    "digest": "ed12d2a1d6e88a7df718e7e70a26d62a80ffe5c69568048cf6edb11f5dfc95d5",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-compaction.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-compaction.log": "569f1edbb2f433b8f32906026c66bdce8d698a539a5495142ff161a1d14f4cf7"
    }
  },
  {
    "id": "workflow-stays",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Lifecycle carries the maintenance marker only on live synthetic async idle completions; orchestrator marked completions close the turn, keep the workflow step, make the session ready and drain a queued auto-run message once, while unmarked completions still advance the workflow and watcher preserves the marker.",
    "digest": "ed12d2a1d6e88a7df718e7e70a26d62a80ffe5c69568048cf6edb11f5dfc95d5",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/orchestrator-maintenance.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/orchestrator-settlement.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/lifecycle-maintenance.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/watcher-maintenance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/orchestrator-maintenance.log": "caae30328e0e908cbec9c1fd92f38c2e7a8704804b6fae75eaf3161e89ec2280",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/orchestrator-settlement.log": "917a26b7d03da0db9706fcab83e7f5dfd7ae5c4788a689fe8d08d03b92280f9b",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/lifecycle-maintenance.log": "7a52a983bdceeddb1a5c2feaf854958279a727edf366bb1fabc4698ba74d1e2e",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/watcher-maintenance.log": "70a4738384f5fc675b4b92b2f492a2b03a8bd2beaa7472d3d867dba54d757364"
    }
  },
  {
    "id": "stop-releases-stuck",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "CancelAgent on a RUNNING session with an open turn and idle agent closes the turn, moves the session to WAITING_FOR_INPUT and delivers the next message once.",
    "digest": "ed12d2a1d6e88a7df718e7e70a26d62a80ffe5c69568048cf6edb11f5dfc95d5",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/orchestrator-maintenance.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/orchestrator-settlement.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/orchestrator-maintenance.log": "caae30328e0e908cbec9c1fd92f38c2e7a8704804b6fae75eaf3161e89ec2280",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/orchestrator-settlement.log": "917a26b7d03da0db9706fcab83e7f5dfd7ae5c4788a689fe8d08d03b92280f9b"
    }
  },
  {
    "id": "idle-compaction-journey",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Desktop chromium and mobile-chrome ACP v2 notification recovery suites passed: idle compaction settled with Context compacted, a queued message was answered once, the composer sent directly after reload and the workflow did not stall.",
    "digest": "ed12d2a1d6e88a7df718e7e70a26d62a80ffe5c69568048cf6edb11f5dfc95d5",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-notification-desktop.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-notification-mobile.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/acp-v2-notification-recovery--desktop-compaction.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-acp-v2-notification-recovery--phone-compaction.png"
    ],
    "review": {
      "desktop/chat": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/acp-v2-notification-recovery--desktop-compaction.png",
        "simplicity": "The idle compaction settles without extra controls; the queued message is visible and answered once before the composer returns to direct input.",
        "visual": "Desktop chat shows Context compacted, the queued /e2e:simple-message bubble, one mock response and the idle Continue working composer cleanly.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/chat": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-acp-v2-notification-recovery--phone-compaction.png",
        "simplicity": "Phone chat uses the existing composer and message layout after compaction with no added controls.",
        "visual": "Mobile chat shows Context compacted, the queued message, one response and an editable Continue working composer inside the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-notification-desktop.log": "f0851d4920908086a55253f9d244964935e31e16c401f3412c4a81716fc9b4a5",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-notification-mobile.log": "3d684a19e41dc2a4929248e4f843034fbd06a464ffaf8db3fc3dc3dd0cbf569b",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/acp-v2-notification-recovery--desktop-compaction.png": "25c6b8d4f65f62d9f9b5b7176853602771721d4c7fcc60a5158ee67eab4db68c",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-acp-v2-notification-recovery--phone-compaction.png": "83a4b5ff1a6af1bacc2aacd42d3dc2b7a13f8e5a936f982eb60bf1cef1358aad"
    }
  }
]
```
