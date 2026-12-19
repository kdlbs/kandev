---
id: "01-session-preferences"
specification_version: 1
title: "Restore starting values or manual choices in the active session"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001
  - REQ-TASKS-WORKFLOW-MOVE-PREVIEW-001
system_design:
  - ../../specs/tasks/system-design/workflow-session-settings.md
  - ../../specs/tasks/system-design/workflow-move-preview.md
acceptance_criteria:
  - AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4
  - AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.5
  - AC-TASKS-WORKFLOW-MOVE-PREVIEW-001.3
  - AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.6
---

# Task 01: Restore starting values or manual choices in the active session

## Summary

Start with TestWorkflowSessionSettingsRestoreUserChoices failing on the noninitial tab. Extend existing route and streaming cases. Implement write-once capture on new sessions, atomic manual-field persistence and shared runtime/preview resolution per design. Exercise initial, switched and handoff creation paths, stopped resume and live application.

## In scope

Add `restore_user_settings` to rule parsing and validation. Preserve `restore_original`. Test both import and export. Use `starting_config_capture_pending` for first-launch eligibility, independent of routing identity. Normalize model option writes and exclude mode. Replace the read and whole-key write in `persistWorkflowSessionConfigOverride` with `UpdateTaskSessionRuntimeConfigIfCurrentRoute` using the pre-application route owner and a merge of accepted fields against current metadata. Cover live and stopped paths.

In `workflow_move_preview.go` keep `previewOriginalTaskSessionFromTask` for initial routing only. Remove the conditional identity gate from `workflow_move_preview_settings.go`. Predict unchanged launch values without `missing_original_snapshot` for new sessions.

Restore starting values or manual choices in the active session using the files below.

## Out of scope

No profile routing, provider protocol, permission or schema changes.

## Acceptance

- Only accepted fields survive in B, starting Luna High stays immutable and A is unchanged.
- Keep and omission retain Sol Low. Both restores match preview and the next prompt, leaving A untouched.
- Silent fresh and equal cases, no unsafe writes, one actionable partial failure with valid model retained, prompt continues.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/service/service_runtime_config_route_test.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/workflow_session_config.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_session_config_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_settings.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_test.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/models/session_config_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_test.go"
  ],
  "scenarios": [
    {
      "id": "ownership",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4"
      ],
      "owner": "01-session-preferences",
      "setup": "Create A and handoff B with a Luna High initial seed and start-step Set. Capture pre-rule options via OriginalConfigCandidate.",
      "action": "Barrier-interleave a workflow Set of effort Low with a chat model edit to Mini in both commit orders. Repeat with model option alias, mode, empty input, stale owner, duplicate settle and restart.",
      "expected": "Effective B retains Mini and Low. Preferences contain only Mini. Starting values remain Luna High. Stale writes fail and A is unchanged.",
      "check": "TestWorkflowSessionSettingsConcurrentWrites with real guarded storage, route and streaming SessionSettings cases",
      "surfaces": []
    },
    {
      "id": "reuse",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.5",
        "AC-TASKS-WORKFLOW-MOVE-PREVIEW-001.3"
      ],
      "owner": "01-session-preferences",
      "setup": "B starts Luna High, user selects Mini, A differs",
      "action": "Set Sol Low, Keep, omit rules, switch A to B, preview and apply Restore original then Restore user settings before prompts. Repeat after a later manual edit.",
      "expected": "Sol Low survives Keep and omission. Original yields Luna High. User yields Mini High then latest choices. Preview equals each prompt. A stays unchanged.",
      "check": "TestWorkflowSessionSettingsRestoreUserChoices and workflow_move_preview_test.go for live and stopped ACP",
      "surfaces": []
    },
    {
      "id": "fallback",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.6",
        "AC-TASKS-WORKFLOW-MOVE-PREVIEW-001.3"
      ],
      "owner": "01-session-preferences",
      "setup": "Predicted new, fresh, already restored, legacy without snapshot with and without manual Mini, passthrough and unsupported option cases",
      "action": "Preview and execute both restore operations twice. Observe provider calls, overrides, notices and prompts.",
      "expected": "Fresh and equal cases are silent and unchanged. Legacy cases show missing_original_snapshot and one warning per attempt, no writes even to Mini. Unsupported option warns while valid model succeeds. Prompts continue.",
      "check": "TestWorkflowSessionSettingsRestoreUserChoices and workflow_move_preview_test.go table cases including no family match",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is restoring another tab’s model. Use distinct starting values and compare both sessions before and after the move. Capture named Go test output and provider calls with session IDs and field assertions. No rendered surface changes in this order.

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/workflow/models ./internal/agent/runtime/lifecycle -run 'ConfigureSession|PublishOriginalConfigOptions')
(cd apps/backend && go test -trimpath -count=1 ./internal/task/models ./internal/task/service ./internal/task/repository/sqlite ./internal/orchestrator -run 'SessionSettings|RuntimeConfig|WorkflowSession|ConfigureSession|OriginalEffective|WorkflowMovePreview')
```

## Files likely touched

- apps/backend/internal/workflow/models/session_config.go
- apps/backend/internal/workflow/models/session_config_test.go
- apps/backend/internal/orchestrator/workflow_move_preview.go
- apps/backend/internal/orchestrator/service.go
- apps/backend/internal/agent/runtime/lifecycle/session.go
- apps/backend/internal/agent/runtime/lifecycle/session_test.go
- apps/backend/internal/task/models/models.go
- apps/backend/internal/task/service/service_turns.go
- apps/backend/internal/task/service/service_runtime_config_route_test.go
- apps/backend/internal/task/repository/sqlite/session.go
- apps/backend/internal/orchestrator/event_handlers_streaming.go
- apps/backend/internal/orchestrator/event_handlers_streaming_test.go
- apps/backend/internal/orchestrator/workflow_session_config.go
- apps/backend/internal/orchestrator/event_handlers_workflow_session_config_test.go
- apps/backend/internal/orchestrator/workflow_move_preview_settings.go
- apps/backend/internal/orchestrator/workflow_move_preview_test.go

## Dependencies

None

## Risks

Mixed runtime state can hide lost manual choices. Check the restored option as well as the model.

## Parallelism

sequential

## Inputs

See the linked design and the existing tests in the scenario inputs.

## Results

Implemented per-session starting capture, sparse manual preferences, shared runtime/preview restoration resolution, route-guarded workflow override writes, and best-effort live validation with one warning per attempt. `restore_user_settings` validates and round-trips beside `restore_original`. Preview predicts unchanged launch values for new sessions, reports missing starting snapshots for existing sessions, and overlays manual choices with `step_rule` source.

Verification passed:

- `(cd apps/backend && go test -trimpath -count=1 ./internal/workflow/models ./internal/agent/runtime/lifecycle -run 'ConfigureSession|PublishOriginalConfigOptions')`
- `(cd apps/backend && go test -trimpath -count=1 ./internal/task/models ./internal/task/service ./internal/task/repository/sqlite ./internal/orchestrator -run 'SessionSettings|RuntimeConfig|WorkflowSession|ConfigureSession|OriginalEffective|WorkflowMovePreview')`
- Added focused coverage for seed capture, start-step Set exclusion, restore choices, preview fallbacks, live unsupported-option warnings, commit-order workflow/chat writes, explicit-target validation, legacy warnings, sparse preferences, model-alias normalization, and pending-marker retirement.
