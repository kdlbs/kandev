---
id: "01-copilot-completion"
specification_version: 1
title: "Settle Copilot shells from native events"
status: pending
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

Subscribe to Copilot's `system.notification` event and settle the matching background
shell with its exit code, also after its turn ended. This is a separate pull request
on top of #6174.

## In scope

- Add the event to the subscription and the known native types.
- Decode only root `shell_completed` data for the active conversation.
- Settle through the `copilotShells` map and the settlement path from #6174.
- Add a sanitized fixture from the 1.0.129 probe, without prompts, paths or account data.

## Out of scope

- Holding or blocking wakeups.
- Other native events and other notification kinds.

## Acceptance

1. A report after cancellation settles one shell with its exit code and starts no turn.
2. A duplicate, unknown, child or malformed report changes nothing.
3. Shell-result recognition still works without the event.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_helpers.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_session_events.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_shell.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_background_shell_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_native_completion_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/copilot-shell-completed.jsonl", "docs/public/agents-and-profiles.md"],"scenarios":[
{"id": "native-settle", "ac": ["AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.1", "AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.2"], "owner": "01-copilot-completion", "setup": "One tracked shell whose turn was cancelled", "action": "Deliver the captured event, then the matching shell result", "expected": "One settlement with the exit code, running count zero, execution stays Ready, no turn", "check": "TestCopilotNativeShellCompletion through raw JSON-RPC and the lifecycle event path", "surfaces": []},
{"id": "native-reject", "ac": ["AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.3", "AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.4"], "owner": "01-copilot-completion", "setup": "Two tracked shells and a second conversation", "action": "Send missing ID, unknown ID, child, other-session, omitted-data and unknown-kind events, then a normal shell result", "expected": "No false settlement; the shell result still settles its shell", "check": "TestCopilotNativeShellCompletion_Rejects and existing TestCopilot cases", "surfaces": []}
]}
```

## Verification

The highest risk is that settlement counts as turn content and wakes the session.
Assert the execution status after the event, not only the job state.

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

No work order. Start after [#6174](https://github.com/kdlbs/kandev/pull/6174) merges,
or on its branch: `dialect_copilot_shell.go` does not exist on main yet.

## Risks

- #6174 can change its map or settlement helper before it merges.

## Parallelism

`parallel-safe`

## Inputs

- [Design](../../specs/agents/system-design/copilot-background-events.md)
- `copilot_native_compaction_test.go` for raw transport tests.

## Results

Pending.
