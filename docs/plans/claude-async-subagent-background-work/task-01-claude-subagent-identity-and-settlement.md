---
id: "01-claude-subagent-identity-and-settlement"
title: "Fix Claude subagent workload identity, handoff transfer check, and durable settlement"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-003
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-002.2
  - AC-AGENTS-BACKGROUND-WORK-002.5
  - AC-AGENTS-SUBAGENT-LIFECYCLE-003.1
  - AC-AGENTS-SUBAGENT-LIFECYCLE-003.2
  - AC-AGENTS-SUBAGENT-LIFECYCLE-003.6
  - AC-AGENTS-SUBAGENT-LIFECYCLE-003.7
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
---

# Task 01: Fix Claude subagent workload identity, handoff transfer check, and durable settlement

## Summary

Keep Claude subagent background work keyed to one stable launch `toolCallID` across `tool_call`, updates, and completion so neither async nor foreground Claude subagents create duplicate rows. Distinguish actual prompt-gate transfer from foreground-idle handoff eligibility so `settleClaudeSubagents` runs on un-transferred `end_turn` completion, and emit one typed terminal `WorkloadRunObservation` (`completed`, `finished_at` set) on initial async settlement while preserving in-memory `turnActivity` isolation and presentation-only resume updates.

## In scope

- Update `stampSubagentBackgroundWork` (`normalize.go`) so it preserves any existing `BackgroundWork.WorkID` instead of overwriting it with `subagent.AgentID` / `subagent.ChildSessionID`, and stamp `emittedToolCallID` onto new Claude/mock subagent `BackgroundWork` identities in `adapter_tools.go`.
- Add `transferred bool` on `promptTurnState` (`adapter.go`), set it in `tryTransferPromptTurn` (`adapter_prompt_cancel.go`), and return `turn.transferred` from `promptTurnWasHandedOff`.
- Add `backgroundWorkSettled bool` on `claudeSubagentRecord` (`adapter_claude_subagents.go`) and attach a typed terminal `*streams.WorkloadRunObservation` (`WorkID: record.toolCallID`, `SourceCallID: record.toolCallID`, `Kind: subagent`, `State: completed`, non-nil `FinishedAt`, populated `Title`, preserved capabilities) on `AgentEvent.BackgroundWork` for initial async settlement (`record.wasAsync && !record.backgroundWorkSettled`) without mutating `NormalizedPayload.BackgroundWork`.
- Update `buildObservationFromNormalized` (`event_handlers_background_work.go`) to derive a subagent title fallback (`Description` -> `Name` -> `SubagentType`) when `ToolTitle`/`ToolName` are empty and set `FinishedAt` when `state.IsTerminal()`.
- Add unit and durable orchestrator projection regression tests covering stable identity (async + foreground), `EventTypeForegroundIdle` without transfer vs actual transfer, initial async settlement + `SendMessage` resume + re-settlement, parallel/mixed-generation subagents, `finished_at`, and `turnActivity` / `ActiveSubagentCount` isolation.

## Out of scope

- Playwright E2E changes (owned by Task 02).
- AIR `asyncTasks`, native JSONL readers, `TaskStop` subagent handling, or database migrations.
- Frontend components, selectors, or localization.

## Acceptance

- An async Claude subagent lifecycle (`tool_call` -> `rawInput` update -> `async_launched` update -> `EventTypeForegroundIdle` -> un-transferred `end_turn`) creates exactly one `task_session_background_work` row (`id == source_call_id == toolCallID`) and settles it to `completed` with `finished_at` set and `revision > 1`, without reopening `ActiveSubagentCount` or mutating `turnActivity`.
- A foreground Claude subagent lifecycle (`tool_call` -> `completed` `tool_call_update` with `agentId`) creates exactly one `task_session_background_work` row (`id == source_call_id == toolCallID`) and settles it to `completed` with `finished_at` set.
- A prompt actually transferred to a successor (`tryTransferPromptTurn`), a cancelled or failed prompt, or a `SendMessage` resume / post-resume settlement neither prematurely settles an active subagent nor reopens/duplicates a settled `task_session_background_work` row.

## Verification

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp/... ./internal/orchestrator/...)
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_claude_subagents.go apps/backend/internal/agentctl/server/adapter/transport/acp/claude_subagent_settlement_test.go apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_handoff_test.go apps/backend/internal/orchestrator/event_handlers_background_work.go apps/backend/internal/orchestrator/claude_subagent_background_accounting_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_claude_subagents.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_subagent_settlement_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_handoff_test.go`
- `apps/backend/internal/orchestrator/event_handlers_background_work.go`
- `apps/backend/internal/orchestrator/claude_subagent_background_accounting_test.go`

## Dependencies

None.

## Risks

- Changing `buildObservationFromNormalized` to set `FinishedAt` for terminal normalized observations must preserve existing terminal-monotonicity and compatibility tests (`TestBackgroundWorkCompatibility`, `TestClaudePresentationUpdatesRecordNoBackgroundObservation`).
- Keep `completeClaudeSubagentSettlementsLocked` below backend function-length and complexity limits (`apps/backend/.golangci.yml`) by extracting a focused helper (`claudeSubagentSettlementObservation` and `claudeSubagentTitle`).

## Parallelism

`sequential`

## Inputs

- [Agent Background Work requirements](../../specs/agents/requirements/background-work.md) (`REQ-AGENTS-BACKGROUND-WORK-002`)
- [Subagent Provider Lifecycle requirements](../../specs/agents/requirements/subagent-provider-lifecycle.md) (`REQ-AGENTS-SUBAGENT-LIFECYCLE-003`)
- [Agent Background Work system design](../../specs/agents/system-design/background-work.md)
- [Subagent Provider Lifecycle system design](../../specs/agents/system-design/subagent-provider-lifecycle.md)
- [Lifecycle evidence checklist](../../../.agents/skills/tdd/references/lifecycle-evidence.md)

## Results

Implemented the stable-identity, actual-transfer, and durable-settlement fix.

- `stampSubagentBackgroundWork` now preserves the launch `toolCallID` workload identity, and `adapter_tools.go` anchors new Claude/mock subagent identities to `emittedToolCallID`. `SubagentTaskPayload.AgentID` still drives resume matching and card metadata.
- `promptTurnState.transferred` records an actual successor gate transfer in `tryTransferPromptTurn`; `promptTurnWasHandedOff` now reports that transfer instead of foreground-idle eligibility, so an un-transferred `end_turn` settles its async subagents.
- Initial async settlement emits one typed terminal `WorkloadRunObservation` (`completed`, `finished_at`, title, capabilities, parent and source call IDs) on `AgentEvent.BackgroundWork` while leaving `NormalizedPayload.BackgroundWork` unchanged. `SendMessage` resume and post-resume settlement remain presentation-only.
- `buildObservationFromNormalized` derives a subagent title fallback (`Description` -> `Name` -> `SubagentType`) and sets `finished_at` for terminal normalized observations, covering foreground Claude subagents.
- Added adapter lifecycle/handoff regressions plus durable orchestrator projection coverage for async settlement, resume idempotence, foreground completion, and parallel sibling isolation.

Verification:

- `go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp/... ./internal/orchestrator/...` passed.
- `bash scripts/lint-go-changed` on every changed Go file reported `0 issues`.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
