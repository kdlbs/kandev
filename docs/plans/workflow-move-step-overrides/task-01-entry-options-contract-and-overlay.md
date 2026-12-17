---
id: "01-entry-options-contract-and-overlay"
title: "Entry options contract, overlay, and profile precedence"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.5
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.5
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.3
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 01: Entry options contract, overlay, and profile precedence

## Summary

Extend `EntryOptions` with the six new fields. Apply the profile, session mode,
plan mode, and auto-start through `OverlayStep`. Make an overlaid profile take
precedence over task replacements on every entry path. Accept the fields on
HTTP and WebSocket, and reject them on `move_task_kandev`.

## Scope

- Add the fields, an `isEmpty` helper, normalization, `HasSessionOverrides`,
  and `HumanOnlyFields` in `internal/workflow/move`.
- Add `StepEntryOverride` and the transient `WorkflowStep.EntryOverride` field
  (`json:"-" yaml:"-"`) in `internal/workflow/models`.
- Implement the overlay table from the system design, including auto-start
  precedence in `ShouldAutoStartAgent`.
- Change profile precedence in `resolveStepAgentProfileForTask`,
  `stepProfileInputs`, and `completingEntryKeepsCurrentSession`.
- Overlay before profile resolution on the session-less auto-start path
  (`autoStartTaskForLoadedStep` and `autoStartTaskForStep`).
- In the task service, base the recipient rule on effective auto-start, and
  pass the overlaid step to `workflowMovePreflight`.
- Reject session overrides in the preflight for passthrough recipients and
  Office tasks.
- Reject human-only fields in the MCP move handler with
  `ErrEntryOptionsHumanOnly`, and map the error.

## Exclusions

- Applying the model and agent options at entry (work order 02).
- The preview (work order 02).
- The frontend (work order 03).

## Implementation acceptance

1. An HTTP or WebSocket move with `agent_profile_id` into an auto-start step
   that has a task replacement routes to the overridden profile. The same move
   without the override still uses the replacement.
2. `auto_start: true` into a manual step starts a turn with the step prompt.
   `auto_start: false` into an auto-start step starts none and queues any
   instructions. Skip without instructions starts none.
3. `move_task_kandev` with any new field returns a validation error naming the
   field, and the task does not change.

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/workflow/move ./internal/workflow/models -count=1
cd apps/backend && go test -trimpath ./internal/orchestrator -run 'MoveOverride|MoveStepOverride|EntryOverride|StepAgentProfile|WorkflowAgentOverride' -count=1
cd apps/backend && go test -trimpath ./internal/task/service -run 'MoveTaskWithEntryOptions|MoveTaskWithOptions' -count=1
cd apps/backend && go test -trimpath ./internal/mcp/handlers -run 'TestHandleMoveTask|MoveTaskErrorMessage' -count=1
cd apps/backend && go test -trimpath ./internal/task/handlers -run 'Move|EntryOptions' -count=1
grep -rn '== (EntryOptions{})\|== (workflowmove.EntryOptions{})' apps/backend/internal && exit 1 || true
bash scripts/lint-go-changed $(git diff --name-only -- 'apps/backend/*.go')
```

## Likely files

- `apps/backend/internal/workflow/move/types.go`, `normalization.go`,
  `overlay.go`, `errors.go`, plus new `*_session_overrides_test.go` files
- `apps/backend/internal/workflow/models/models.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go` (profile
  resolution around lines 2266 and 3200 to 3330, and the overlay call sites)
- A new `apps/backend/internal/orchestrator/workflow_move_step_overrides_test.go`.
  Do not append to the existing large test files.
- `apps/backend/internal/task/service/service_workflow.go`, plus a new test file
- `apps/backend/internal/mcp/handlers/config_task_handlers.go`, plus tests
- `apps/backend/internal/task/handlers/errors.go`

## Risks

- The overlay call on the session-less auto-start path must not apply
  instructions twice. `StepCarriesMoveInstructions` remains the guard.
- `task/service` cannot import the orchestrator. The passthrough and Office
  check therefore stays in the orchestrator preflight implementation.

## Results

Legacy order with unknown evidence. Implemented in 11f9a190bf. The backend contract, overlay, profile precedence, and MCP rejection landed with unit and handler tests.
The work order's verification commands passed when it was committed.
