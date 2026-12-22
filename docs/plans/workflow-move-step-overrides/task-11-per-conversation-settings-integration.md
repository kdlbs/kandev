---
id: "11-per-conversation-settings-integration"
specification_version: 1
title: "Build move session settings on per-conversation starting and user settings"
status: done
wave: 11
depends_on:
  - "10-pr-review-findings"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.2
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 11: Build move session settings on per-conversation starting and user settings

## Summary

PR #6037 gave each conversation its own starting snapshot and recorded the
user's manual chat choices separately from workflow writes. It also replaced
the session-configuration resolver with one shared by runtime and preview.
This work order moves the one-off model and options onto that resolver. See the
2026-12-22 entry under Decisions in the plan.

## In scope

- Resolve a move's model and options as a `set` operation in one pure function
  that runtime application and move preview share.
- Drop this branch's original-model helper in favor of the merged starting
  snapshot, which already keeps the provider's pre-selection model.
- Keep a move's model out of the user's manual settings, and describe both
  restores in the public docs.

## Out of scope

- Changes to how starting snapshots or manual settings are captured.

## Acceptance

- A conversation started with a move's model records the profile model, or the
  provider's pre-selection model, as its starting model.
- After a move sets a model, **Restore user settings** returns to the user's
  latest manual choice.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_original_model_test.go",
    "apps/backend/internal/orchestrator/workflow_move_override_user_settings_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_settings.go",
    "apps/backend/internal/orchestrator/workflow_session_config.go",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "starting-snapshot",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1"],
      "owner": "11-per-conversation-settings-integration",
      "setup": "A conversation started with a runtime model, with and without a profile model",
      "action": "Record its starting configuration",
      "expected": "The starting model is the profile model, or the provider's pre-selection model when the profile names none",
      "check": "go test ./internal/agent/runtime/lifecycle -run TestOriginalConfigurationSnapshot_RuntimeOverrideKeepsStartingModel",
      "surfaces": []
    },
    {
      "id": "user-settings",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.2"],
      "owner": "11-per-conversation-settings-integration",
      "setup": "A conversation with a manual model choice",
      "action": "Move it with a one-off model, then enter a Restore user settings step",
      "expected": "The move applies its model without changing the manual settings, and the restore returns to the manual choice",
      "check": "go test ./internal/orchestrator -run TestMoveOverrideModelIsNotRestoredAsUserSetting",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator/... ./internal/agent/runtime/lifecycle/...)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Likely files

The inputs listed in Scenarios.

## Risks

A later change to the shared resolver's `set` handling changes move overrides
too, which is intended: both are workflow writes.

## Results

```json
[]
```
