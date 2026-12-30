---
id: "01-readiness-rule"
specification_version: 1
title: "Ignore background activity for readiness"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001
acceptance_criteria:
  - AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.13
system_design:
  - ../../specs/platform/system-design/prompt-completion-ownership.md
---

# Task 01: Ignore background activity for readiness

## Summary

Keep a READY execution READY until the main agent itself starts a turn.

## In scope

1. Add one predicate for content that starts a main-agent turn and use it for the
   READY to RUNNING transition in `recordActivityState`.
2. Keep activity timestamps, the activity epoch, publication, and storage unchanged.
3. Update the comments that describe the transition.

## Out of scope

Adapter changes, `isHeldWakeupTurnContent`, readiness timeouts, and restart recovery.

## Acceptance

- Every background event shape leaves a READY execution READY and prompt-ready.
- Main-agent text, reasoning, tool calls, plans, active foreground tool updates, and
  permission requests still move it to RUNNING, and the following completion still
  publishes AgentReady.
- Background events still advance the activity epoch.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/wakeup_simulated_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/wakeup_statusless_test.go"
  ],
  "scenarios": [
    {
      "id": "background-stays-ready",
      "owner": "01-readiness-rule",
      "ac": ["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.13"],
      "setup": "Create an initialized READY execution with a connected agent stream.",
      "action": "Deliver child text, reasoning, tool calls and permissions, subagent card and background shell updates, terminal updates, and marked background permissions.",
      "expected": "The execution stays READY, IsAgentReadyForPrompt returns true, no AgentRunning is published, and the activity epoch advances.",
      "check": "TestWakeup_BackgroundActivityKeepsExecutionReady fails before the change and passes after it.",
      "surfaces": []
    },
    {
      "id": "main-turn-still-runs",
      "owner": "01-readiness-rule",
      "ac": ["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.13"],
      "setup": "Create a READY execution that has already received background activity.",
      "action": "Deliver main-agent content, then a completion.",
      "expected": "AgentRunning and AgentReady are each published once for the turn.",
      "check": "TestWakeup_MainTurnAfterBackgroundActivity, the unmodified TestWakeup_TurnContentStillFlipsToRunning and the existing wakeup tests.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'Wakeup|RecordActivity|Stall|IdleActivity|PromptEvidence' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'Background|Wake|Subagent|PromptReady|EnsureSessionRunning' -count=1)
git diff --check
```

## Files likely touched

The files listed as scenario inputs.

## Dependencies

None.

## Risks

AC-TASKS-SESSION-TURN-SETTLEMENT-002.6 requires active foreground tool updates to start a
turn. Exclude only updates identified as background work.

## Parallelism

sequential

## Inputs

Read the linked design section, `recordActivityState`, and `wakeup_simulated_test.go`.

## Results

```json
[
  {
    "id": "background-stays-ready",
    "attempt": 1,
    "revision": "d4e3867497 with working tree inputs",
    "digest": "9532ec52a10887ec34d8820903a8077a92d0691446df84b0aa34c854b3ee2601",
    "observed": "All background event shapes left the execution READY and prompt-ready.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/background-readiness/lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-readiness/lifecycle.log": "46e811b57c6c91d6a03d8f4beabc9c83448190df4d69f3ec41c03b6d1e82f37d"
    }
  },
  {
    "id": "main-turn-still-runs",
    "attempt": 1,
    "revision": "d4e3867497 with working tree inputs",
    "digest": "9532ec52a10887ec34d8820903a8077a92d0691446df84b0aa34c854b3ee2601",
    "observed": "Main-agent content still published AgentRunning and AgentReady once. The existing wakeup tests passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/background-readiness/lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-readiness/lifecycle.log": "46e811b57c6c91d6a03d8f4beabc9c83448190df4d69f3ec41c03b6d1e82f37d"
    }
  }
]
```
