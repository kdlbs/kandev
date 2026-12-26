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
    "apps/backend/internal/orchestrator/watcher/watcher_test.go",
    "apps/backend/cmd/mock-agent/acp_preview_compaction.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/compaction_activity_test.go",
    "apps/backend/cmd/mock-agent/acp_preview_compaction_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/turn_outcome_completion_test.go"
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
      "action": "Send running, compaction in_progress, then completed, failed or cancelled, then idle twice. Repeat with a message, new completed tool, terminal-bound shell tool, root plan, statusless shell update or permission in the cycle. Also place other work before an idle boundary, while already idle, and before a repeated running frame in the next cycle.",
      "expected": "One synthetic completion per cycle. Only the compaction-only cycles carry the maintenance marker and excluded reply disposition; mixed cycles do not. Other-work classification clears at each idle boundary and before a new idle-to-running cycle, while repeated running frames preserve current-cycle work.",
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
      "action": "Queue a message during compaction after an explicit start signal, let it finish, then reload.",
      "expected": "The working timer ends, the queued message is answered once, no empty-reply notice appears live or after reload, and the composer sends directly afterwards.",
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
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire.*(Compaction|Unsolicited|Wake)' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'NativeAsync|Wakeup' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator/... -run 'NativeAsync|MaintenanceOnly|WakeRequest|CancelAgent|ExplicitCancellation' -count=1)
(cd apps/backend && go test -trimpath ./cmd/mock-agent -run 'Preview' -count=1)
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

Scoped unarmed other-work classification to one provider cycle without clearing armed activity on idle-to-live transitions: the idle boundary clears stale unarmed classification even when nothing settles, updates while idle cannot leak into the next cycle, armed activity survives frame reordering until an explicit idle settles it, and repeated live running frames preserve current-cycle work. Carried excluded reply disposition plus maintenance marker through synthetic completion, watcher and orchestrator no-workflow settlement, made rollback/cleanup turn completion exclude empty-reply notices, and replaced the mock compaction delay with explicit start/release signals that watch shutdown. Focused Go tests, race checks, Vitest, both Chromium projects and refreshed captures passed. Evidence is under `~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/` (adapter and lifecycle/orchestrator/mock reruns) and `~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/` (unchanged UI browser logs and captures).

```json
[
  {
    "id": "compaction-settles",
    "attempt": 1,
    "revision": "5d21b52d13bba1dd245899248b707df95274d8ff + working tree",
    "observed": "ACP v2 arms activity from live root compaction updates and emits one synthetic maintenance-only completion at idle for completed, failed and cancelled compaction, clears it on duplicate idle, and keeps a normal completion with message, permission, new completed tool, terminal-bound shell tool, root plan or statusless projected shell activity. Statusless non-shell activity and stale terminal updates do not arm, compaction updates stay maintenance, and synthetic notification completions carry an excluded reply disposition. Unarmed other-work classification clears at the idle boundary even when nothing settles and cannot leak from an update while idle or across a new cycle, while repeated running frames preserve current-cycle work. Armed activity survives message, compaction or running frame reordering and still settles at the next explicit idle.",
    "digest": "b5dd0302ae13bbdc6c6b46f9f8170fcd0e271a70420d9b03475109e93018a0c2",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-compaction.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-order-overlay.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-leak-overlay.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-race.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/lifecycle-maintenance.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/mock-agent-preview.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-compaction.log": "6e29da9b172a8e9a5f3d3351f67004049f1b584c5a3f5278c2023890f369378a",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-order-overlay.log": "fbeb3122c1594ed1be7cba1b0ff1084a22709d11bca6e2d722a5db9fddbd504f",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-leak-overlay.log": "ac370d309571a6e2838df9bd850798aeef7906c8f5cbe5d7bf549f9a047353dc",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-race.log": "42c0d0277e169c70cba8b8c5352954f7afbcc8eb6014d8448721417f0506a18a",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/lifecycle-maintenance.log": "4c5e53fe4be8ee1671389b638eaa9fd5895206db746ab822ff4005a282d6534f",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/mock-agent-preview.log": "4b512778986dbe01d5c0083748bb9018f61ee4a325bf4e97e965bbe48270d0e6"
    }
  },
  {
    "id": "compaction-fences",
    "attempt": 1,
    "revision": "5d21b52d13bba1dd245899248b707df95274d8ff + working tree",
    "observed": "Replayed and child compactions and terminal updates for a known compaction do not arm or settle a turn; stale terminal tool updates do not arm another cycle; a prompt sent during compaction keeps its own numbered completion; prior-cycle completed tools and root plans do not suppress a later compaction-only marker.",
    "digest": "b5dd0302ae13bbdc6c6b46f9f8170fcd0e271a70420d9b03475109e93018a0c2",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-compaction.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-full.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-leak-overlay.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-compaction.log": "6e29da9b172a8e9a5f3d3351f67004049f1b584c5a3f5278c2023890f369378a",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-full.log": "1c5bda818d653c4f9db5c0be010ab195cec463101e491050502f2a6d6066ea01",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/acpv2-leak-overlay.log": "ac370d309571a6e2838df9bd850798aeef7906c8f5cbe5d7bf549f9a047353dc"
    }
  },
  {
    "id": "workflow-stays",
    "attempt": 1,
    "revision": "5d21b52d13bba1dd245899248b707df95274d8ff + working tree",
    "observed": "Lifecycle carries the maintenance marker and excluded reply disposition only on live synthetic async idle completions; orchestrator marked completions close the turn, keep the workflow step, make the session ready and drain a queued auto-run message once, while unmarked completions still advance the workflow. Watcher preserves the marker and rollback/cleanup completion uses the excluded disposition so no empty-reply notice appears.",
    "digest": "b5dd0302ae13bbdc6c6b46f9f8170fcd0e271a70420d9b03475109e93018a0c2",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/orchestrator-maintenance.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/lifecycle-maintenance.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/watcher-maintenance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/orchestrator-maintenance.log": "4250b18725704b9f044684303a9c33b1699c3c7c06a49115b343cde63f418f59",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/lifecycle-maintenance.log": "4c5e53fe4be8ee1671389b638eaa9fd5895206db746ab822ff4005a282d6534f",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/watcher-maintenance.log": "e9cb3f8af47c3792a95424101b8da7eb8012a845ee7c876e4fa21227b15858f7"
    }
  },
  {
    "id": "stop-releases-stuck",
    "attempt": 1,
    "revision": "5d21b52d13bba1dd245899248b707df95274d8ff + working tree",
    "observed": "CancelAgent on a RUNNING session with an open turn and idle agent closes the turn, moves the session to WAITING_FOR_INPUT and delivers the next message once.",
    "digest": "b5dd0302ae13bbdc6c6b46f9f8170fcd0e271a70420d9b03475109e93018a0c2",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/orchestrator-maintenance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/orchestrator-maintenance.log": "4250b18725704b9f044684303a9c33b1699c3c7c06a49115b343cde63f418f59"
    }
  },
  {
    "id": "idle-compaction-journey",
    "attempt": 1,
    "revision": "5d21b52d13bba1dd245899248b707df95274d8ff + working tree",
    "observed": "Desktop chromium and mobile-chrome ACP v2 notification recovery suites passed on the final build with an explicit mock compaction start gate and observable started marker: idle compaction settled, the queued message was answered once, no empty-reply notice appeared live or after reload, the composer sent directly after reload and the workflow did not stall. Desktop and mobile empty-turn specs still showed the genuine empty-prompt notice.",
    "digest": "b5dd0302ae13bbdc6c6b46f9f8170fcd0e271a70420d9b03475109e93018a0c2",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-desktop.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-mobile.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/mock-agent-preview.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/acp-v2-notification-recovery--desktop-compaction.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-acp-v2-notification-recovery--phone-compaction.png"
    ],
    "review": {
      "desktop/chat": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/acp-v2-notification-recovery--desktop-compaction.png",
        "simplicity": "The idle compaction settles without extra controls; no empty-reply notice appears and the queued message is answered once before the composer returns to direct input.",
        "visual": "Desktop chat shows Context compacted, the queued /e2e:simple-message bubble, Thinking, one mock response and the idle Continue working composer cleanly.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/chat": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-acp-v2-notification-recovery--phone-compaction.png",
        "simplicity": "Phone chat uses the existing composer and message layout after compaction with no added controls and no empty-reply notice.",
        "visual": "Mobile chat shows Context compacted, the queued message, Thinking, one response and an editable Continue working composer inside the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-desktop.log": "dbdeee66dc616628206604a875aacb18135e8e04842652b7f052ee69288b13a8",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-mobile.log": "4e373d2365d12f87f2c716f04e0bc04ab493f6ac03cc7f4c4655b5d8063f9cfd",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/mock-agent-preview.log": "4b512778986dbe01d5c0083748bb9018f61ee4a325bf4e97e965bbe48270d0e6",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/acp-v2-notification-recovery--desktop-compaction.png": "57d5cb74e5b472c1b74fcb9e6aa78876a1e7e1033e149be8216c8079ef22a854",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-acp-v2-notification-recovery--phone-compaction.png": "9e9ef8c29fec2853a0ec139c8b3bc0d86818590ed24088647ba72c2b1c0de55d"
    }
  }
]
```
