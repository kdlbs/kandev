---
id: "01-copilot-completion"
specification_version: 1
title: "Settle Copilot shells from native events"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-COPILOT-BACKGROUND-EVENTS-001
acceptance_criteria:
  - AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.1
  - AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.2
  - AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.3
  - AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.4
system_design:
  - ../../specs/agents/system-design/copilot-background-events.md
---

# Task 01: Settle Copilot shells from native events

## Summary

Extend the shell tracking merged in [PR #6174](https://github.com/kdlbs/kandev/pull/6174)
with Copilot's `system.notification` event. Settle the matching tracked shell once,
including after its turn ended, without creating or waking a turn or releasing a
wakeup hold.

## In scope

- Add the event to the subscription and the known native types.
- Decode only root `shell_completed` data for the active conversation.
- Settle through the `copilotShells` map and the merged settlement path.
- Add a sanitized fixture from the 1.0.129 probe, without prompts, paths or account data.
- Keep lifecycle projection of this late result as historical settlement, including
  while the session is held.

## Out of scope

- Holding or blocking wakeups.
- Other native events and other notification kinds.

## Acceptance

1. A report after cancellation settles one shell with its exit code and starts or wakes
   no turn.
2. A duplicate, unknown, child or malformed report changes nothing.
3. Shell-result recognition still works without the event.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_helpers.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_client_capabilities_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_session_events.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_shell.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_background_shell_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_native_completion_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/copilot-shell-completed.jsonl", "apps/backend/internal/agent/runtime/lifecycle/copilot_native_completion_test.go", "docs/public/agents-and-profiles.md"],"scenarios":[
{"id": "native-settle", "ac": ["AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.1", "AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.2"], "owner": "01-copilot-completion", "setup": "One tracked shell whose turn was cancelled and whose session is held", "action": "Deliver the captured native event, then replay it", "expected": "One settlement with the exit code, running count zero, execution stays Ready, the hold remains, and no turn or wakeup starts", "check": "TestCopilotNativeShellCompletion through the Copilot native notification path and TestCopilotNativeShellCompletionSettlesCancelledTurnWithoutStartingNewTurn through lifecycle projection", "surfaces": []},
{"id": "native-reject", "ac": ["AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.3", "AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.4"], "owner": "01-copilot-completion", "setup": "Two tracked shells and a second conversation", "action": "Send missing ID, unknown ID, child, other-session, omitted-data and unknown-kind events, then a normal shell result", "expected": "No false settlement; the shell result still settles its shell", "check": "TestCopilotNativeShellCompletion_Rejects and existing TestCopilot cases", "surfaces": []}
]}
```

## Verification

The highest risk is that settlement counts as turn content and wakes the session.
Assert the execution status and held state after lifecycle projection, not only
the job state.

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/lifecycle -run 'Copilot')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_helpers.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_session_events.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_native_completion_test.go`

## Dependencies

PR #6174 is merged into the package base. Its `copilotShells` tracking and
settlement path are prerequisites; this order adds native notification delivery
and lifecycle proof on top of that implementation.

## Risks

- A shell result and native completion can race; deleting the tracked launch
  under the shared lock must keep settlement at most once.
- Untrusted or incomplete native payloads must not settle an untracked shell.

## Parallelism

`parallel-safe`

## Inputs

- [Design](../../specs/agents/system-design/copilot-background-events.md)
- `copilot_native_compaction_test.go` for raw transport tests.

## Results

```json
[
  {
    "id": "native-settle",
    "attempt": 1,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "0e5d3a752107368a125006b1d8a0cc51747624df963389bf867af8bdb373ba30",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/lifecycle -run Copilot",
    "observed": "TDD RED showed the captured shell_completed notification was rejected and the subscription omitted system.notification. GREEN settled the tracked shell once with its exit code; lifecycle projection kept the cancelled session Ready and held, with no turn or wakeup.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-red.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-red-integrated.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-green.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task01-copilot.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-red.log": "f1deb804a3ba49b60b60ac753b3756c24fc276d6c1cf9d11e72b6fb932f83313",
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-red-integrated.log": "34ec86aa1d0b75d08392f4708fde2acd27077df6db0e98d9dc260895f113f18a",
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-green.log": "e5e571a52af523b50d646aacac5b72c005dd83a3ecec2f02e6fff5db90651c06",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task01-copilot.log": "6e736aaa837787d241d88834d3721fc460ea0faa9850fee9c5760ab1388c6100"
    },
    "verdict": "pass"
  },
  {
    "id": "native-reject",
    "attempt": 1,
    "revision": "16cdb3f46f2e135d86965d3ab76727510c23efd2+dirty",
    "digest": "0e5d3a752107368a125006b1d8a0cc51747624df963389bf867af8bdb373ba30",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/lifecycle -run Copilot",
    "observed": "TDD RED exposed false settlement and missing native event coverage. GREEN rejected missing, unknown, child, other-session, omitted-data and unsupported-kind reports; malformed exit codes settled without an outcome, and shell-result fallback remained covered.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-red-integrated.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-green.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task01-copilot.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-red-integrated.log": "34ec86aa1d0b75d08392f4708fde2acd27077df6db0e98d9dc260895f113f18a",
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-green.log": "e5e571a52af523b50d646aacac5b72c005dd83a3ecec2f02e6fff5db90651c06",
      "~/.cache/kdev-control/runs/wakeup-hold/final/backend/task01-copilot.log": "6e736aaa837787d241d88834d3721fc460ea0faa9850fee9c5760ab1388c6100"
    },
    "verdict": "pass"
  },
  {
    "id": "native-settle",
    "attempt": 2,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "0e5d3a752107368a125006b1d8a0cc51747624df963389bf867af8bdb373ba30",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/lifecycle -run Copilot",
    "observed": "On the rebased code, a native shell_completed report settled the tracked shell once with its exit code; lifecycle projection kept the cancelled session Ready and held without starting a turn or wakeup.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-red-integrated.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-green.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task01-copilot.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-red-integrated.log": "34ec86aa1d0b75d08392f4708fde2acd27077df6db0e98d9dc260895f113f18a",
      "~/.cache/kdev-control/runs/wakeup-hold/task-01/copilot-native-green.log": "e5e571a52af523b50d646aacac5b72c005dd83a3ecec2f02e6fff5db90651c06",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task01-copilot.log": "b0529d7294265f8be7e00e98bc5b551e0645868f52f9ad98d52c6d62ce0ab2d7"
    },
    "verdict": "pass",
    "resolution": "Reran native completion transport and lifecycle checks against origin/main 382d234e7f; original TDD RED/GREEN evidence retained."
  },
  {
    "id": "native-reject",
    "attempt": 2,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "0e5d3a752107368a125006b1d8a0cc51747624df963389bf867af8bdb373ba30",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/lifecycle -run Copilot",
    "observed": "Native reports with missing, unknown, child-agent, foreign-session, omitted-data or unsupported event shapes were rejected; malformed exit codes settled without an outcome and shell-result fallback remained covered.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task01-copilot.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task01-copilot.log": "b0529d7294265f8be7e00e98bc5b551e0645868f52f9ad98d52c6d62ce0ab2d7"
    },
    "verdict": "pass",
    "resolution": "Reran invalid-event and shell-result fallback cases on the rebased code."
  }
]
```
