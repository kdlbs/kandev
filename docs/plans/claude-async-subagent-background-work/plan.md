---
created: 2026-12-01
status: completed
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-010
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-003
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Fix Claude Async Subagent Background Work Duplication and Settlement

## Overview

Fixes [GitHub issue #5618](https://github.com/kdlbs/kandev/issues/5618): each async Claude subagent creates two `task_session_background_work` rows (`toolu_...` and `<agentId>`) and neither row is settled when the subagent completes, leaving the Background Jobs chip counting 2 running jobs per finished subagent until the owning agent process exits. Foreground Claude subagents also suffer from the same mid-flight identity split, leaving their initial `toolu_...` row stuck in `running`.

Implementation order:

1. **Task 01 (Backend identity, handoff transfer guard, and durable settlement):** Keep one stable `toolCallID` workload identity across Claude subagent launch, updates, and completion; distinguish actual prompt transfer (`tryTransferPromptTurn`) from foreground-idle handoff eligibility (`markPromptHandoff`) so `settleClaudeSubagents` executes on un-transferred `end_turn` completion; emit a typed terminal `WorkloadRunObservation` (`State: completed`, `FinishedAt` set) on initial async settlement while preserving in-memory `turnActivity` / prompt-admission isolation; and populate subagent fallback titles and terminal `FinishedAt` in `buildObservationFromNormalized`.
2. **Task 02 (Desktop and mobile E2E regression coverage):** Extend the existing Playwright subagent lifecycle specs (`chromium` and `mobile-chrome`) to assert single-row `task_session_background_work` projection, `completed` state with `finished_at` set, absent Background Jobs chip, History visibility after reload, and non-reopening on `SendMessage` resume.

Task 01 lands first because Task 02 drives the real Go backend and `mock-agent` end-to-end and requires the fixed adapter and orchestrator behavior.

## Incident and confirmed root cause

In Kandev `v0.105.0` (unchanged on `main`) running `@agentclientprotocol/claude-agent-acp` `0.113.0`, launching an async Claude subagent (`Agent` tool with `run_in_background: true`) produces two `running` rows (`revision=1`, `finished_at=NULL`) for the same `source_call_id` (`toolu_01AHs71KWYft49s95JeNHecD` and `ab6345327f4ec3258`) and zero tool updates after launch completion (`status: complete`).

Three interacting defects cause this behavior:

1. **Mid-flight workload identity change (`normalize.go:707-731`, `event_handlers_background_work.go:110-113`):**
   - On the initial `tool_call`, `normalizeSubagent` calls `stampSubagentBackgroundWork`, where `subagent.AgentID` and `subagent.ChildSessionID` are still empty, stamping `BackgroundWork.WorkID = ""`. `buildObservationFromNormalized` falls back to `payload.Data.ToolCallID` (`toolu_...`), creating row #1 (`id = toolu_...`, `state = running`).
   - When `_meta.claudeCode.toolResponse` arrives (`async_launched` for async subagents or `completed` for foreground subagents), `EnrichSubagentResult` populates `subagent.AgentID`, and `stampSubagentBackgroundWork` switches `BackgroundWork.WorkID` to `subagent.AgentID`. `buildObservationFromNormalized` then creates row #2 (`id = <agentId>`), permanently orphaning row #1 (`toolu_...`) as `running`.
2. **False handoff suppression of `settleClaudeSubagents` (`adapter_prompt.go:327`, `adapter_prompt_cancel.go:110-114, 203-213`):**
   - Inspected `@agentclientprotocol/claude-agent-acp` `v0.113.0` (`src/v1/acp-agent.ts`, `Turn.deferredSettle` and `case "result"`) confirms that on ACP v1 (without AIR `backgroundSubagents` or RFD subagent sessions), `claude-agent-acp` emits `usage_update` with `_meta._claude/origin.kind = "human"` when the foreground launch cycle finishes, then holds `session/prompt` open until all spawned subagents receive `task_notification` and finish, and finally resolves `session/prompt` with `stopReason = "end_turn"` without emitting another `tool_call_update` on the `Agent` call.
   - Because `claude-agent-acp` advertises `promptQueueing: true`, Kandev's `adapter_updates.go:390-391` handles that human-origin `EventTypeForegroundIdle` by calling `markPromptHandoff`, which sets `turn.handedOff = true` to mark the turn *eligible* for handoff while keeping `turn.gateOwned = true`.
   - When `session/prompt` finishes with `end_turn` and no successor prompt ever took over (`claimPromptTurnCompletion(turn) == true`), `adapter_prompt.go:327` calls `settleClaudeSubagents(..., a.promptTurnWasHandedOff(turn))`. Because `promptTurnWasHandedOff` reads `turn.handedOff` instead of whether a successor actually took the gate in `tryTransferPromptTurn`, it returns `true` and aborts `settleClaudeSubagents` on every real Claude async subagent turn. That is why the reporter's backend log had no `tool call message updated` entry when the subagent finished.
3. **Missing terminal `WorkloadRunObservation` on settlement (`adapter_claude_subagents.go:297-330`, `event_handlers_background_work.go:188-205`):**
   - Even when `settleClaudeSubagents` runs, `completeClaudeSubagentSettlementsLocked` leaves `AgentEvent.BackgroundWork == nil` and `record.payload.BackgroundWork()` as detached and not ended.
   - In the orchestrator, `recordBackgroundWorkObservationFromToolPayload` falls into `case payload.Data.Normalized != nil`, hits `isSubagentPresentationUpdate(payload)` (true for `status == "completed"`), and returns early without settling the durable row. Meanwhile `EventTypeBackgroundComplete` carries no tool identity and intentionally never settles durable rows.
   - Additionally, `buildObservationFromNormalized` leaves `FinishedAt` nil on terminal normalized updates (affecting foreground Claude subagents) and omits a subagent title fallback when `ToolTitle`/`ToolName` are empty on title-less `tool_call_update` frames.

## Scope

### In scope

- Keep one stable `WorkID = toolCallID` for Claude/mock subagent `BackgroundWork` identities across `tool_call`, incremental `tool_call_update`, `async_launched`, foreground completion, and prompt-end settlement.
- Track actual successor transfer on `promptTurnState` (`transferred bool`, set only in `tryTransferPromptTurn`) and return `turn.transferred` from `promptTurnWasHandedOff`.
- Emit a typed terminal `streams.WorkloadRunObservation` (`WorkID: record.toolCallID`, `SourceCallID: record.toolCallID`, `Kind: subagent`, `State: completed`, non-nil `FinishedAt`, populated `Title`, preserved capabilities) on `AgentEvent.BackgroundWork` during initial async settlement (`record.wasAsync && !record.backgroundWorkSettled`), while keeping `NormalizedPayload.BackgroundWork` unchanged so `isSubagentPresentationUpdate` continues isolating `turnActivity` / prompt admission and resume/re-settlement updates remain presentation-only.
- Populate subagent fallback titles (`Description` -> `Name` -> `SubagentType`) and terminal `FinishedAt` in `buildObservationFromNormalized`.
- Unit, durable orchestrator projection, and desktop/mobile Playwright E2E regression tests covering foreground subagents, async subagents with `foregroundIdle` + un-transferred `end_turn`, actual prompt handoff transfer, and `SendMessage` resume.

### Out of scope

- Adopting AIR `asyncTasks`, native RFD subagent sessions, or reading Claude Code's native JSONL `<task-notification>` records for async subagents.
- Per-child early settlement of parallel async Claude subagents before their launching prompt finishes (not exposed on ACP v1 wire; already out of scope in `subagent-provider-lifecycle.md`).
- Settling async subagents whose launching prompt was actually transferred to a successor prompt while the subagent remained live (existing verified owning-process termination under `AC-AGENTS-BACKGROUND-WORK-010.1` remains the fallback).
- `TaskStop` settlement for subagents (unverified wire shape; out of scope).
- Database backfill or migration of already-persisted stale rows from prior sessions.
- Frontend layout, component, copy, or localization changes (`selectRunningWorkloads` already excludes `completed` rows and renders History). No ASCII UI preview is needed.

## Technical approach

### 1. Stable launch-call identity (`normalize.go`, `adapter_tools.go`)

- In `apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go` (`stampSubagentBackgroundWork`), stop setting `workID` to `subagent.AgentID` / `subagent.ChildSessionID`; pass `""` to `payload.SetBackgroundWorkIdentity(...)` so any already-stamped `WorkID` is preserved and never switches mid-flight.
- In `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go` (`convertToolCallUpdateForGeneration` and `enrichSubagentResultLocked`), when a Claude/mock subagent payload has `BackgroundWork() != nil && BackgroundWork().Kind == streams.BackgroundWorkKindSubagent && BackgroundWork().WorkID == ""`, stamp `WorkID = emittedToolCallID` via `SetBackgroundWorkIdentity`.
- `SubagentTaskPayload.AgentID` is untouched and remains authoritative for `SendMessage` resume lookup (`byAgentID`), report basename validation (`<agentId>.output`), `task_session_subagents`, and card metadata.
- This mirrors how Claude detached shells already anchor `BackgroundWork.WorkID` to `toolCallID` (`adapter_tools.go:893-898`).

### 2. Actual-transfer handoff check (`adapter.go`, `adapter_prompt_cancel.go`)

- Add `transferred bool` to `promptTurnState` in `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`.
- In `tryTransferPromptTurn` (`adapter_prompt_cancel.go:73-95`), set `current.transferred = true` alongside `current.gateOwned = false` when a human successor actually claims the gate.
- Change `promptTurnWasHandedOff(turn)` (`adapter_prompt_cancel.go:110-114`) to return `turn != nil && turn.transferred`.
- Result: `EventTypeForegroundIdle` still arms `turn.handedOff = true` so a human follow-up prompt can hand off immediately, while a turn that completes normally with no successor (`ownsCompletion == true`, `turn.transferred == false`) reaches `settleClaudeSubagents` with `handedOff == false`. A turn that actually transferred to a successor exits early on `!ownsCompletion` (`adapter_prompt.go:237`) and also reports `promptTurnWasHandedOff(turn) == true`.

### 3. Terminal workload observation on initial async settlement (`adapter_claude_subagents.go`, `event_handlers_background_work.go`)

- Add `backgroundWorkSettled bool` to `claudeSubagentRecord` in `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_claude_subagents.go`.
- In `completeClaudeSubagentSettlementsLocked`, when `record.wasAsync && !record.backgroundWorkSettled`:
  - Mark `record.backgroundWorkSettled = true`.
  - Build a typed `*streams.WorkloadRunObservation` helper (`claudeSubagentSettlementObservation`) with:
    - `SessionID: sessionID`
    - `WorkID: record.toolCallID`
    - `Kind: streams.WorkloadKindSubagent`
    - `Title: claudeSubagentTitle(record.payload)` (`Description` -> `Name` -> `SubagentType`; an empty result preserves the launch row title)
    - `State: streams.RunStateCompleted`
    - `ParentWorkID: a.toolCallParents[record.toolCallID]`
    - `SourceCallID: record.toolCallID`
    - `FinishedAt: &finishedAt` (`time.Now().UTC()`)
    - `Capabilities`: copy from `record.payload.BackgroundWork().Capabilities` if non-nil, else `streams.InspectionOnlyWorkloadCapabilities()`.
  - Attach it to `AgentEvent.BackgroundWork`.
  - Leave `record.payload.BackgroundWork()` (`NormalizedPayload`) untouched so `isSubagentPresentationUpdate` keeps `trackBackgroundToolUpdate` from modifying in-memory `turnActivity` (`ActiveSubagentCount`, `foreground_activity`, prompt admission).
- On `SendMessage` resume (`claudeSubagentResumeUpdate`) and post-resume re-settlement (`backgroundWorkSettled == true` or `!record.wasAsync`), `AgentEvent.BackgroundWork` remains `nil`, so `isSubagentPresentationUpdate` keeps both presentation-only and avoids reopening or overwriting `finished_at` on the durable row.
- In `apps/backend/internal/orchestrator/event_handlers_background_work.go` (`buildObservationFromNormalized`):
  - When `title == ""` and `bw.Kind == streams.BackgroundWorkKindSubagent`, derive `title` from `SubagentTask()` (`Description` -> `Name` -> `SubagentType`).
  - When `state.IsTerminal()`, populate `obs.FinishedAt` with `time.Now().UTC()` so foreground Claude subagents (and any other terminal normalized tool update) also persist `finished_at`.

This is the simplest sufficient solution: it reuses `AgentEvent.BackgroundWork`, `recordBackgroundWorkObservationFromToolPayload`, `settleClaudeSubagents`, and existing SQLite/PostgreSQL upsert and websocket publication paths with zero schema, DTO, frontend, or protocol changes.

### Compatibility matrix

| Provider / transport | Identity / shape | Intended behavior | Verification evidence | Unsupported-shape fallback |
| --- | --- | --- | --- | --- |
| Claude ACP v1 (`claude-acp`, `mock-agent`) async `Agent` | `tool_call` (`toolCallId`) -> `tool_call_update` (`toolResponse.status = async_launched`, `isAsync = true`, `agentId`) -> `foregroundIdle` (no transfer) -> `end_turn` | Single durable row keyed by `toolCallId`; settles to `completed` with `finished_at` set at prompt end; chip clears and History retains it | Adapter unit tests (`claude_subagent_settlement_test.go`, `prompt_handoff_test.go`), orchestrator projection test (`claude_subagent_background_accounting_test.go`), desktop & mobile Playwright E2E (`subagent.spec.ts`, `mobile-subagent.spec.ts`) | If prompt is transferred to a successor, cancelled, or fails, settlement is skipped and existing process-end settlement (`010.1`) remains the fallback |
| Claude ACP v1 (`claude-acp`, `mock-agent`) foreground `Agent` | `tool_call` (`toolCallId`) -> `tool_call_update` (`status = completed`, `toolResponse.agentId`, `isAsync = false`) | Single durable row keyed by `toolCallId`; settles to `completed` with `finished_at` set on tool completion | Adapter + orchestrator projection test + desktop & mobile E2E `/e2e:subagent` | Unrecognized tool calls keep existing generic handling |
| Claude ACP v1 resumed subagent (`SendMessage`) | `SendMessage` with `rawInput.to = agentId` -> follow-up prompt `end_turn` | Card marks resumed and settles back to `completed`; durable row remains one `completed` row with original `finished_at`; `turnActivity` unchanged | Adapter unit test (`TestClaudeSubagentResumeIsIdempotentAndDoesNotChangeBackgroundWork`), orchestrator projection test, desktop & mobile E2E `/e2e:subagent-resume` | Unknown `agentId` changes neither card nor workload |
| Foreign ACP providers (Codex, Copilot, Cursor, OpenCode, Auggie) | Subagent `tool_call` / `tool_call_update` | Unaffected (`stampSubagentBackgroundWork` and `isClaudeSubagentLifecycleAgent` remain gated to Claude/mock) | Existing ACP adapter suite | Existing provider-specific paths unchanged |

### Lifecycle evidence checklist assessment

- **Pause and resume:** `SendMessage` resume and follow-up prompt completion keep the single durable row `completed` without duplicating or reopening it (`AC-AGENTS-BACKGROUND-WORK-002.2`, `AC-AGENTS-SUBAGENT-LIFECYCLE-003.4`, `003.6`, `003.7`).
- **Restart and recovery:** Persisted `completed` row and `finished_at` survive page reload in E2E; un-settled rows from interrupted/transferred prompts retain verified process-end settlement under `AC-AGENTS-BACKGROUND-WORK-010.1`.
- **Duplicate and stale delivery:** Launch `tool_call`, incremental `rawInput` updates, duplicate `async_launched` updates, and post-resume settlements all map to one `toolCallID` row; `backgroundWorkSettled` prevents repeat terminal observations after resume, and existing terminal monotonicity rejects delayed non-terminal frames (`AC-AGENTS-BACKGROUND-WORK-002.2`).
- **Ownership changes:** A prompt actually transferred to a successor (`tryTransferPromptTurn`) sets `transferred = true` and does not prematurely settle the still-running subagent; cancellation (`stopReason = cancelled`) and failure leave cards/workloads unsettled (`AC-AGENTS-SUBAGENT-LIFECYCLE-003.2`, `003.7`).
- **Concurrent or merged work:** Mixed-state regression with two parallel async Claude subagents in one prompt (and a foreground sibling or another generation's subagent) confirms each subagent has one row keyed by its own `toolCallID`, only the completing generation's async subagents settle, and other generations' subagents remain open (`AC-AGENTS-BACKGROUND-WORK-002.2`, `002.5`, `AC-AGENTS-SUBAGENT-LIFECYCLE-003.7`).
- **Entry paths:** Adapter (`ACP` / `mock-agent`) -> orchestrator `handleToolCallEvent` / `handleToolUpdateEvent` -> `taskservice.Service` durable SQLite projection -> `GET /api/v1/task-sessions/:sessionId/background-work` + websocket updates -> desktop and phone Background Jobs chip and History (`AC-AGENTS-BACKGROUND-WORK-005.1`, `010.5`).

## Tests

| Criteria | Regression evidence |
| --- | --- |
| `AC-AGENTS-BACKGROUND-WORK-002.2`, `AC-AGENTS-SUBAGENT-LIFECYCLE-003.7` | `TestClaudeSubagentKeepsStableToolCallWorkIDAcrossAsyncAndForegroundLifecycle` in `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_subagent_settlement_test.go` (fails before fix because `WorkID` switches from `""` to `agentId`) |
| `AC-AGENTS-SUBAGENT-LIFECYCLE-003.1`, `003.2`, `003.7` | `TestClaudePromptEndAfterForegroundIdleWithoutTransferSettlesAsyncSubagent` and `TestClaudeTransferredPromptDoesNotSettleAsyncSubagent` in `apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_handoff_test.go` (first fails before fix because `promptTurnWasHandedOff` returns `true` on `EventTypeForegroundIdle`) |
| `AC-AGENTS-BACKGROUND-WORK-002.2`, `002.5`, `AC-AGENTS-SUBAGENT-LIFECYCLE-003.6`, `003.7` | `TestClaudeSubagentSettlementEmitsTerminalBackgroundWorkOnce` in `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_subagent_settlement_test.go` (fails before fix because `AgentEvent.BackgroundWork` is nil) and `TestClaudeSubagentDurableProjectionSingleRowAndSettlement` in `apps/backend/internal/orchestrator/claude_subagent_background_accounting_test.go` (covers async launch + `async_launched` + settlement + resume + re-settlement, foreground launch + completion, mixed generations, `finished_at` non-nil, and `ActiveSubagentCount` isolation) |
| `AC-AGENTS-BACKGROUND-WORK-005.1`, `010.5`, `AC-AGENTS-SUBAGENT-LIFECYCLE-003.1`, `003.4`, `003.7` | Desktop `apps/web/e2e/tests/chat/subagent.spec.ts` (`chromium`) and mobile `apps/web/e2e/tests/chat/mobile-subagent.spec.ts` (`mobile-chrome`) |

## E2E tests

On a fresh worktree, run `(cd apps && pnpm install --frozen-lockfile)` once before the first Playwright command.

Extend existing scenarios in `apps/web/e2e/tests/chat/subagent.spec.ts` (`chromium`) and `apps/web/e2e/tests/chat/mobile-subagent.spec.ts` (`mobile-chrome`) (and add optional `finished_at?: string | null` to `listBackgroundWorkloads` in `apps/web/e2e/helpers/api-client.ts`):

- `/e2e:subagent` (foreground Claude subagent): assert `apiClient.listBackgroundWorkloads(sessionId)` contains exactly 1 subagent row with `state === "completed"`, `finished_at` truthy, and `work_id === source_call_id`; assert the Background Jobs composer chip is absent.
- `/e2e:subagent-resume-setup` (async Claude subagent with `e.foregroundIdle()` + un-transferred `end_turn`): immediately after prompt 1 settles, assert the subagent card shows `Completed`, `apiClient.listBackgroundWorkloads(sessionId)` contains exactly 1 subagent row with `state === "completed"`, `finished_at` truthy, and `work_id === source_call_id`, the Background Jobs composer chip is absent, and reloading preserves the single completed row.
- `/e2e:subagent-resume` (`SendMessage` resume + follow-up prompt completion): assert `listBackgroundWorkloads(sessionId)` still contains exactly 1 `completed` row (no duplicate, original completion preserved) and the Background Jobs composer chip stays absent.

## Work orders

- [x] [Task 01: Fix Claude subagent workload identity, handoff transfer check, and durable settlement](task-01-claude-subagent-identity-and-settlement.md)
- [x] [Task 02: Add desktop and mobile E2E assertions for Claude subagent background work](task-02-claude-subagent-background-work-e2e.md)

## Verification results

- `go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp/... ./internal/orchestrator/...` passed.
- `bash scripts/lint-go-changed` on every changed Go file reported `0 issues`.
- `(cd apps/web && pnpm run typecheck)` and `pnpm run lint` passed.
- Desktop (`chromium`) and mobile (`mobile-chrome`) focused Playwright specs passed; physical-device validation was unavailable and remains an issue-closure gate.
- Review remediation: terminal replays preserve the settled `finished_at` and existing title; the subagent settlement title omits the generic `Subagent` fallback.
- E2E fixture correction: `/detached-background` now launches a detached shell and emits the provider task-notification boundary, because an async subagent cannot outlive its launching prompt on ACP v1.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.

## Risks

- **Handed-off async subagents:** If a user sends a second prompt while an async Claude subagent is still running, prompt 1 transfers ownership (`transferred = true`) and leaves the subagent running while it is still live, so prompt 1 intentionally does not settle it. Because ACP v1 emits no per-subagent completion frame without AIR `asyncTasks` or native JSONL pinning, that handed-off subagent remains `running` until verified owning-process exit (`AC-AGENTS-BACKGROUND-WORK-010.1`).
- **Pre-existing stale rows:** Sessions created before this fix retain their existing duplicate `running` rows until their owning agent process exits (`AC-AGENTS-BACKGROUND-WORK-010.1`); no database backfill is included.
- **Test fixtures asserting `BackgroundWork.WorkID == agentID`:** Existing unit tests that directly call `SetBackgroundWorkIdentity` with a synthetic `agentID` remain unaffected; only `stampSubagentBackgroundWork` (Claude/mock normalizer path) changes to preserve `toolCallID`.
