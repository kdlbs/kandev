---
id: "02-confirm-stop"
specification_version: 1
title: "Confirm Stop for every agent-started turn"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
acceptance_criteria:
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.12
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.13
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
---

# Task 02: Confirm Stop for every agent-started turn

## Summary

Make the Copilot-only retirement and resume path from #6152 provider-neutral. Stop on
a turn that any agent started itself succeeds only when the work has ended. This also
creates the retirement path that the hold uses.

## In scope

- Remove the Copilot checks from `cancelAgentExecution` and `captureCancelPromptSnapshot`.
- Rename the `copilotAsyncInterrupt*` symbols and `EnsureCopilotAsyncInterruptResumed` to neutral names, including the adapter interface in `backendapp`.
- Accept only turn-correlated native confirmation or explicit provider end evidence before preserving the process. A synthetic completion inferred from silence is not evidence.
- Send agents without native resume through the existing new-conversation path.

## Out of scope

- The hold itself, UI and job controls.
- Numbered and dispatch-only prompt cancellation.

## Acceptance

1. A custom ACP agent that ignores cancel stops working before Stop succeeds.
2. OpenCode with native confirmation keeps its process.
3. The next prompt and Send Now each deliver once.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async_cancel_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_agent_started_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_events.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/session.go","apps/backend/internal/agent/runtime/agentctl/agent.go","apps/backend/internal/agent/runtime/agentctl/agent_test.go","apps/backend/internal/agentctl/server/api/agent.go","apps/backend/internal/agentctl/server/api/agent_test.go","apps/backend/internal/agentctl/server/adapter/adapter.go","apps/backend/internal/agentctl/types/streams/agent.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates_prompt_generation_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_scheduled_ownership_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_scheduled_ownership_test.go","apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go","apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter_test.go","apps/backend/internal/backendapp/adapters.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/task_operations_cancellation_deadline_test.go","apps/backend/internal/orchestrator/wakeup_hold.go","apps/backend/internal/orchestrator/wakeup_hold_test.go","apps/backend/internal/orchestrator/queue_send_now_copilot_test.go","apps/backend/internal/task/repository/sqlite/metadata_initial_prompt_submission_cas_test.go","apps/backend/internal/task/repository/sqlite/session.go","apps/backend/internal/backendapp/adapters_acp_session_test.go","apps/backend/internal/orchestrator/queue_auto_run_review_test.go","apps/backend/internal/agent/runtime/lifecycle/session_test.go"],"scenarios":[{"id":"generic-stop","ac":["AC-TASKS-SESSION-TURN-SETTLEMENT-002.12"],"owner":"02-confirm-stop","setup":"Peers for Copilot, a custom ACP agent and an agent without native resume, each in a self-started turn that ignores cancel","action":"Stop, then send a prompt","expected":"Process exit before success; same conversation where resume is supported; one delivery","check":"TestAgentStartedCancel","surfaces":[],"risk":"high","cadence":"early"},{"id":"native-stop","ac":["AC-TASKS-SESSION-TURN-SETTLEMENT-002.12"],"owner":"02-confirm-stop","setup":"OpenCode peer with confirmed native interrupt, a peer that reports turn end after the captured cancel snapshot, a peer with only pre-snapshot evidence, and a silent peer whose synthetic completion arrives during Stop","action":"Stop each","expected":"Native and post-snapshot provider evidence keep the process; stale evidence and synthetic completion do not, so those processes are retired","check":"TestAgentStartedCancelKeepsOpenCodeProcessAfterNativeInterrupt; TestAgentStartedCancelKeepsOpenCodeProcessAfterTurnEnd; TestAgentStartedCancelRetiresAfterSyntheticCompletion","surfaces":[]},{"id":"replace-any","ac":["AC-TASKS-SESSION-TURN-SETTLEMENT-002.12","AC-TASKS-SESSION-TURN-SETTLEMENT-002.13"],"owner":"02-confirm-stop","setup":"Self-started turn with three queued messages, then an unconfirmed exit","action":"Send Now, then repeat with exit denied","expected":"One delivery after exit; on denial an error and a retained queue","check":"TestSendNowAgentStarted and TestCancelAgent controls","surfaces":[]}]}
```

## Verification

The highest risk is retiring a process that a new prompt already owns. Use channel
barriers for that race. Extend the #6152 tests instead of copying them.

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel')
(cd apps/backend && go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/orchestrator/task_operations.go`

## Dependencies

None.

## Risks

- Stop on a self-started turn can now end background jobs for agents other than Copilot.
- Codex app-server and ACP v2 need their own resume case; keep a failure visible if one cannot resume.

## Parallelism

`parallel-safe`

## Inputs

- [Turn settlement design](../../specs/tasks/system-design/session-turn-settlement.md)
- `docs/plans/copilot-async-cancel/task-01-interrupt.md`

## Results

```json
[
  {
    "id": "generic-stop",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "501a8150539e040ec33805bee867cf18e276025325cc2e771404428ceb44b1ab",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "TDD red: TestAgentStartedCancelRetiresCustomACPProcess did not issue agent-stop for a custom ACP agent. The passing run confirms Stop retires that process before success; the no-native-resume case creates a fresh conversation and delivers one prompt.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle.txt"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle.txt": "9ce64f20770c2b62657563e8a5febc13aa6930ee5c9062166fe8a26f94cfc778"
    },
    "verdict": "pass"
  },
  {
    "id": "native-stop",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "501a8150539e040ec33805bee867cf18e276025325cc2e771404428ceb44b1ab",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'; cd apps/backend && go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel'",
    "observed": "TDD red showed native confirmation and explicit provider turn-end evidence could still retire the process, while synthetic completion could incorrectly interfere with Stop ownership. The passing lifecycle and adapter checks confirm explicit evidence preserves the process; synthetic completion does not count as evidence and the unconfirmed process is retired.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-adapters.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle.txt": "9ce64f20770c2b62657563e8a5febc13aa6930ee5c9062166fe8a26f94cfc778",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-adapters.txt": "b788df92f0f3ca3ab391f9422ad3e9cf6a9165834bdaf44285ef5a8b228d6011"
    },
    "verdict": "pass"
  },
  {
    "id": "replace-any",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "501a8150539e040ec33805bee867cf18e276025325cc2e771404428ceb44b1ab",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "The integrated regression run passed TestSendNowAgentStarted and the cancel ownership controls: the queued prompt is delivered once after confirmed retirement, and an unconfirmed exit does not consume the queue.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle.txt"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle.txt": "9ce64f20770c2b62657563e8a5febc13aa6930ee5c9062166fe8a26f94cfc778"
    },
    "verdict": "pass"
  },
  {
    "id": "generic-stop",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "2d1164042576942041f01657cb73af4134fceb98709c06e4d1c596e210753338",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "Custom ACP Stop retires an unresponsive self-started process before success; the agent without native resume starts a fresh conversation and delivers one prompt.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle-attempt6.txt"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle-attempt6.txt": "4a330d739d52b5a7b3ada04cfef2e3ee2abb18c855293e5cb7f2cf120c321471"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale attempt-1 receipt against the expanded inputs and reran the exact lifecycle race check."
  },
  {
    "id": "native-stop",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "2d1164042576942041f01657cb73af4134fceb98709c06e4d1c596e210753338",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel'",
    "observed": "Turn-correlated native interrupt and explicit provider turn-end evidence preserve the process; stale or synthetic completion is not accepted. The adapter race checks pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle-attempt6.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-adapters-attempt4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle-attempt6.txt": "4a330d739d52b5a7b3ada04cfef2e3ee2abb18c855293e5cb7f2cf120c321471",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-adapters-attempt4.txt": "e357d54aa4f1e5e6f0b28eba0f2b1685670d2457249a6467e07772655c551b0b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale attempt-1 receipt and reran the required lifecycle and adapter checks after the stop-retry fix."
  },
  {
    "id": "replace-any",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "45c90ec36ac493905fa46e1b96aa24ac7b704905a4a3445ce80496b164037b89",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "The expanded lifecycle run exposed TestCancelAgent_GuardDeadlineSettlesOperation failing on a fresh Stop retry: SQLite could not compare a stored JSON null wakeup_hold value.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle-attempt5.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-wakeup-hold-null-red.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle-attempt5.txt": "3130e305bca5b737c7f8a904d69609237214b00a0cee6843f3bc67a1481bd255",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-wakeup-hold-null-red.txt": "21f9f4399c8003b0b97d44914b130c352168c132ab35ea21006f195b83f1b9cf"
    },
    "verdict": "fail",
    "resolution": "Fixed SQLite JSON-null comparison in the metadata CAS and added repository plus orchestrator regressions; the following attempt records focused and integrated passes."
  },
  {
    "id": "replace-any",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "2d1164042576942041f01657cb73af4134fceb98709c06e4d1c596e210753338",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 -run '^(TestSetSessionMetadataKeyIfJSONValueMatchesJSONNull|TestWakeupHold_RearmsAfterPreviousHoldWasCleared|TestCancelAgent_GuardDeadlineSettlesOperation)$' ./internal/task/repository/sqlite ./internal/orchestrator; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "SQLite JSON-null CAS, wakeup-hold rearming after failed Stop, cancellation deadline retry, and the complete lifecycle race batch all pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-cancel-deadline-green.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle-attempt6.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-cancel-deadline-green.txt": "0518e151c10ff852c7285142f559a075c0a7d33207b54e5f62befb186621bff7",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-lifecycle-attempt6.txt": "4a330d739d52b5a7b3ada04cfef2e3ee2abb18c855293e5cb7f2cf120c321471"
    },
    "verdict": "pass",
    "resolution": "SQLite now normalizes a missing extracted JSON value to JSON null for structural comparison; focused regressions and the exact lifecycle race check passed."
  },
  {
    "id": "generic-stop",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "5abc28aeb2ee4bed4772c9f80bd6427fc71cbbb17d3ff1dd2c4443b4b94c85bf",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "Custom ACP Stop retired an unresponsive self-started process before success; the agent without native resume started a fresh conversation and delivered one prompt.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/task-02-final-lifecycle.txt"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-final-lifecycle.txt": "de3cf14b425b3568ab8ad7b9441d65945252efb184127784fd6cd7f397dd4c8d"
    },
    "verdict": "pass",
    "resolution": "Reran the exact lifecycle race check on the frozen shared tree."
  },
  {
    "id": "native-stop",
    "attempt": 3,
    "revision": "fd3967e2fe62+dirty",
    "digest": "5abc28aeb2ee4bed4772c9f80bd6427fc71cbbb17d3ff1dd2c4443b4b94c85bf",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'; cd apps/backend && go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel'",
    "observed": "Turn-correlated native interrupt and explicit provider end evidence preserved the process; pre-snapshot and synthetic completion evidence did not. Lifecycle and adapter race checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-final-lifecycle.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-final-adapters.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-final-lifecycle.txt": "de3cf14b425b3568ab8ad7b9441d65945252efb184127784fd6cd7f397dd4c8d",
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-final-adapters.txt": "7be8786be06a8631709f15b14e89936b4271e4e39eb3680f7cf9f82f861cfbf1"
    },
    "verdict": "pass",
    "resolution": "Reran the lifecycle and transport adapter checks after the integrated Stop-path changes."
  },
  {
    "id": "replace-any",
    "attempt": 4,
    "revision": "fd3967e2fe62+dirty",
    "digest": "5abc28aeb2ee4bed4772c9f80bd6427fc71cbbb17d3ff1dd2c4443b4b94c85bf",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "The queued prompt was delivered once after confirmed process retirement; an unconfirmed exit retained the queue and reported failure.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/task-02-final-lifecycle.txt"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-final-lifecycle.txt": "de3cf14b425b3568ab8ad7b9441d65945252efb184127784fd6cd7f397dd4c8d"
    },
    "verdict": "pass",
    "resolution": "Reran the integrated lifecycle controls on the frozen shared tree."
  },
  {
    "id": "generic-stop",
    "attempt": 4,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "14bbbb2a24c39faffabf4a875b912ef52ddc9b09708e655d130bf4b58a6df510",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "Custom ACP Stop retired an unresponsive agent-started process before success; the agent without native resume started a fresh conversation and delivered one prompt.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/final/task-02-lifecycle.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-02-lifecycle.log": "fff93befd9c5b35695507d0a587c90efbc2a36e445df58c87bfd7e936cb13420"
    },
    "verdict": "pass",
    "resolution": "Reran the required lifecycle race check against the post-merge input digest."
  },
  {
    "id": "native-stop",
    "attempt": 4,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "14bbbb2a24c39faffabf4a875b912ef52ddc9b09708e655d130bf4b58a6df510",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel'",
    "observed": "Turn-correlated native interrupt and explicit provider end evidence preserved the process; stale and synthetic completion evidence did not. Lifecycle and adapter race checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-02-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-02-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-02-lifecycle.log": "fff93befd9c5b35695507d0a587c90efbc2a36e445df58c87bfd7e936cb13420",
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-02-adapters.log": "f77f3ce50d45ac7de84a011415ea3554993ca4fc2b78815816b3b5c77d116ba3"
    },
    "verdict": "pass",
    "resolution": "Reran lifecycle and adapter race checks against the post-merge input digest."
  },
  {
    "id": "replace-any",
    "attempt": 5,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "14bbbb2a24c39faffabf4a875b912ef52ddc9b09708e655d130bf4b58a6df510",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "A queued prompt was delivered once after confirmed process retirement; an unconfirmed exit retained the queue and reported failure.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/final/task-02-lifecycle.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/task-02-lifecycle.log": "fff93befd9c5b35695507d0a587c90efbc2a36e445df58c87bfd7e936cb13420"
    },
    "verdict": "pass",
    "resolution": "Reran the integrated lifecycle controls against the post-merge input digest."
  },
  {
    "id": "generic-stop",
    "attempt": 5,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "86c8f4084b0efb8a04ed76b6eb85c7be624901a9865fe9b0ff53d691743a17cd",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "The provider-neutral Stop lifecycle race suite passed. Custom ACP processes retire before Stop succeeds when native confirmation is absent, and the next prompt is delivered once.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task02-lifecycle.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task02-lifecycle.log": "ae6f118f940b65847f752d3818bca1bdcce659b64ad9e22bf36247afe7430cf2"
    },
    "verdict": "pass",
    "resolution": "Reran the exact lifecycle race verification on the merged final code."
  },
  {
    "id": "native-stop",
    "attempt": 5,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "86c8f4084b0efb8a04ed76b6eb85c7be624901a9865fe9b0ff53d691743a17cd",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel'",
    "observed": "Lifecycle and adapter race checks passed: turn-correlated native interrupt and explicit provider end evidence preserve the process; stale and synthetic completion evidence do not.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task02-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task02-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task02-lifecycle.log": "ae6f118f940b65847f752d3818bca1bdcce659b64ad9e22bf36247afe7430cf2",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task02-adapters.log": "efab2f3c54eb8607b69318ee6a0667900c635522858e3345e984ac686c2f02f7"
    },
    "verdict": "pass",
    "resolution": "Reran the required lifecycle and transport adapter checks on the merged final code."
  },
  {
    "id": "replace-any",
    "attempt": 6,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "86c8f4084b0efb8a04ed76b6eb85c7be624901a9865fe9b0ff53d691743a17cd",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "The Send Now and cancellation ownership regressions passed: a queued prompt is sent once after confirmed retirement, while an unconfirmed exit retains the queue and reports failure.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task02-lifecycle.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task02-lifecycle.log": "ae6f118f940b65847f752d3818bca1bdcce659b64ad9e22bf36247afe7430cf2"
    },
    "verdict": "pass",
    "resolution": "Reran the integrated lifecycle controls on the merged final code."
  },
  {
    "id": "generic-stop",
    "attempt": 6,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "9a2b7e2cea1f74fa7d817a2b47b5b09ad74b1ecdfeee5ecdb5d50d5ed17c4923",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "Custom ACP Stop retired an unresponsive agent-started process before success; the next prompt resumed with one delivery.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task02-lifecycle.EaPxXgmw.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task02-lifecycle.EaPxXgmw.log": "6e3bdb5f49811d3a662ca3ef1ceeb9f41b95424d65fc7dc70efcf8a449d2734c"
    },
    "verdict": "pass",
    "resolution": "Refreshed the lifecycle race evidence after rebasing onto current origin/main."
  },
  {
    "id": "native-stop",
    "attempt": 6,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "9a2b7e2cea1f74fa7d817a2b47b5b09ad74b1ecdfeee5ecdb5d50d5ed17c4923",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'; cd apps/backend && go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel'",
    "observed": "Turn-correlated native interrupt and explicit provider end evidence preserved the process; stale and synthetic completion evidence did not.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task02-lifecycle.EaPxXgmw.log",
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task02-adapters.aDxyf8Oz.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task02-lifecycle.EaPxXgmw.log": "6e3bdb5f49811d3a662ca3ef1ceeb9f41b95424d65fc7dc70efcf8a449d2734c",
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task02-adapters.aDxyf8Oz.log": "2571866be2c59169df43c8a455a0d949e7e1d6fbe7b78d655de3fabdaaa44cbb"
    },
    "verdict": "pass",
    "resolution": "Refreshed lifecycle and transport adapter race evidence after rebasing."
  },
  {
    "id": "replace-any",
    "attempt": 7,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "9a2b7e2cea1f74fa7d817a2b47b5b09ad74b1ecdfeee5ecdb5d50d5ed17c4923",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "Send Now delivered the queued prompt once after confirmed retirement; an unconfirmed exit retained the queue.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task02-lifecycle.EaPxXgmw.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/rebased-current-main/kandev-run.task02-lifecycle.EaPxXgmw.log": "6e3bdb5f49811d3a662ca3ef1ceeb9f41b95424d65fc7dc70efcf8a449d2734c"
    },
    "verdict": "pass",
    "resolution": "Refreshed the integrated cancellation and Send Now evidence after rebasing."
  },
  {
    "id": "generic-stop",
    "attempt": 7,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "04476a3a3ca94768decdfd8b59676f5b81542cedf50186f25344fb6ecc6fc641",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "The custom ACP Stop path retired its unresponsive agent-started process before success; the next prompt resumed with one delivery.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/final/backend/task02-lifecycle.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task02-lifecycle.log": "28bfae73212b6fa1deae71576ce338c61fcb73ca9630553165674dabcacab726"
    },
    "verdict": "pass",
    "resolution": "Reran the focused lifecycle race check against the finalized plan inputs."
  },
  {
    "id": "native-stop",
    "attempt": 7,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "04476a3a3ca94768decdfd8b59676f5b81542cedf50186f25344fb6ecc6fc641",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel'",
    "observed": "Turn-correlated native interrupt and explicit provider end evidence preserved the process; stale and synthetic completion evidence did not.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task02-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task02-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task02-lifecycle.log": "28bfae73212b6fa1deae71576ce338c61fcb73ca9630553165674dabcacab726",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task02-adapters.log": "37ee8633704ce8a957b2a220e59f3d8d5d64b52888619deaf485b6649594f631"
    },
    "verdict": "pass",
    "resolution": "Reran the lifecycle and transport adapter race checks against the finalized plan inputs."
  },
  {
    "id": "replace-any",
    "attempt": 8,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "04476a3a3ca94768decdfd8b59676f5b81542cedf50186f25344fb6ecc6fc641",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "Send Now delivered the queued prompt once after confirmed retirement; an unconfirmed exit retained the queue.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/final/backend/task02-lifecycle.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task02-lifecycle.log": "28bfae73212b6fa1deae71576ce338c61fcb73ca9630553165674dabcacab726"
    },
    "verdict": "pass",
    "resolution": "Reran Send Now and cancellation ownership regressions against the finalized plan inputs."
  },
  {
    "id": "generic-stop",
    "attempt": 8,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "f86e09531efb23aebc0db6ff99f1cc2a999e3bf030b2b441d70a077e9f7f885c",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "On the rebased code, custom ACP Stop retired its unresponsive agent-started process before success; the next prompt resumed with one delivery.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task02-lifecycle.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task02-lifecycle.log": "90bc7e0c97f130392aba21ab8c091896c1d8dd461f21d92bc5e09ad9d9ddb399"
    },
    "verdict": "pass",
    "resolution": "Refreshed lifecycle race evidence after rebasing onto origin/main 382d234e7f."
  },
  {
    "id": "native-stop",
    "attempt": 8,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "f86e09531efb23aebc0db6ff99f1cc2a999e3bf030b2b441d70a077e9f7f885c",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TurnEndEvidence|CancelEvidence|Cancel'",
    "observed": "Turn-correlated native interrupt and explicit provider end evidence preserved the process; stale and synthetic completion evidence did not. All selected transport adapter tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task02-lifecycle.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task02-adapters.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task02-lifecycle.log": "90bc7e0c97f130392aba21ab8c091896c1d8dd461f21d92bc5e09ad9d9ddb399",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task02-adapters.log": "7725852dadc455e4a5ea44c7cfba2fc1b9cbafeb57d534a0ecd1a1e42800a55b"
    },
    "verdict": "pass",
    "resolution": "Refreshed lifecycle and transport adapter race evidence on the rebased code."
  },
  {
    "id": "replace-any",
    "attempt": 9,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "f86e09531efb23aebc0db6ff99f1cc2a999e3bf030b2b441d70a077e9f7f885c",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp -run 'AgentStarted|CopilotAsync|CancelAgent|SendNow|OpenCodeAutomaticCancel'",
    "observed": "Send Now delivered the queued prompt once after confirmed retirement; an unconfirmed exit retained the queue.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task02-lifecycle.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task02-lifecycle.log": "90bc7e0c97f130392aba21ab8c091896c1d8dd461f21d92bc5e09ad9d9ddb399"
    },
    "verdict": "pass",
    "resolution": "Refreshed Send Now and cancellation ownership evidence on the rebased code."
  },
  {
    "id": "generic-stop",
    "attempt": 9,
    "revision": "5fedbf3404ec",
    "digest": "aedef2298bd768ea9b7554a7df484cfef72cb99da0b552fec6d9e62fd9594458",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-pr6251-fixup.txt": "6958f81e7547474d727fad1af398f7bdea13f221d847f99db2009160ecbe4624"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "native-stop",
    "attempt": 9,
    "revision": "5fedbf3404ec",
    "digest": "aedef2298bd768ea9b7554a7df484cfef72cb99da0b552fec6d9e62fd9594458",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-pr6251-fixup.txt": "6958f81e7547474d727fad1af398f7bdea13f221d847f99db2009160ecbe4624"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "replace-any",
    "attempt": 10,
    "revision": "5fedbf3404ec",
    "digest": "aedef2298bd768ea9b7554a7df484cfef72cb99da0b552fec6d9e62fd9594458",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-02-pr6251-fixup.txt": "6958f81e7547474d727fad1af398f7bdea13f221d847f99db2009160ecbe4624"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  }
]
```
