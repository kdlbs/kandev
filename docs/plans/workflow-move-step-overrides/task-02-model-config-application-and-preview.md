---
id: "02-model-config-application-and-preview"
title: "Model and agent option application, and preview prediction"
status: done
wave: 2
depends_on:
  - "01-entry-options-contract-and-overlay"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 02: Model and agent option application, and preview prediction

## Summary

Apply `EntryOverride.Model` and `EntryOverride.ConfigOptions` to the recipient
session before the entry prompt. For a new session this happens before launch;
for a live session it happens in place. Persist the values as durable session
runtime overrides, and warn about any setting that fails to apply. Make the
move preview predict the overridden profile, settings, and auto-start.

## Scope

- Add `applyMoveSessionConfig` in `internal/orchestrator/workflow_session_config.go`,
  reusing `persistWorkflowSessionConfigBeforeStart`,
  `applyLiveWorkflowSessionConfig`, and `warnWorkflowSessionConfig`.
- Call it from `finalizeStepEnter` and from the auto-start launch seam, at the
  point where `configure_session` applies today.
- In `workflow_move_preview.go`, overlay the destination before prediction.
- In `workflow_move_preview_settings.go`, add the `move_override` source
  branch.

## Exclusions

- Reverting the override on step exit.
- Any change to the original-configuration snapshot.

## Implementation acceptance

1. A move into an auto-start step with `model` set launches or prompts the
   recipient on that model. The session's persisted runtime override holds the
   model after a later move to a step with no rule.
2. A rejected option yields one session-configuration warning naming it. The
   step still enters, and Kandev retries nothing.
3. A preview request that includes overrides reports the overridden recipient
   profile, the model (with source `move_override`), and whether a turn
   starts.

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/orchestrator -run 'MoveSessionConfig|MoveStepOverride|WorkflowSessionConfig|WorkflowMovePreview' -count=1
cd apps/backend && go test -trimpath ./internal/task/handlers -run 'MovePreview' -count=1
bash scripts/lint-go-changed $(git diff --name-only -- 'apps/backend/*.go')
```

## Likely files

- `apps/backend/internal/orchestrator/workflow_session_config.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
  (`finalizeStepEnter` and the auto-start seam)
- `apps/backend/internal/orchestrator/workflow_move_preview.go` and
  `workflow_move_preview_settings.go`
- New test files: `workflow_move_session_config_test.go` and
  `workflow_move_preview_overrides_test.go`

## Risks

- The live-session apply path must finish before prompt dispatch. Reuse the
  ordering that `configure_session` already guarantees rather than adding a
  goroutine.

## Results

Legacy order with unknown evidence. Implemented in 11f9a190bf. Model and option application before the entry prompt and the preview prediction landed with orchestrator tests.
The work order's verification commands passed when it was committed.
