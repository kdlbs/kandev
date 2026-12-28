---
id: "02-step-choice"
specification_version: 1
title: "Save a step choice with a move"
status: done
wave: 2
depends_on:
  - "01-pin-profiles"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-PINNING-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.3
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.4
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.5
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.6
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.7
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.8
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-002.9
system_design:
  - ../../specs/tasks/system-design/workflow-step-profile-pinning.md
---

# Task 02: Save a step choice with a move

## Summary

Move and preview requests accept a profile for the destination step. A move
saves it with the transition, and later steps follow the resulting session.

## In scope

- `step_agent_profile_id` on HTTP and WebSocket move and preview requests.
- Validation, candidate preflight, atomic single-step edit, and clearing.
- A commit-time comparison of validated routing inputs and its stable error code.
- Preservation of the saved map by generic updates and step admission.
- The `step_agent` preview projection.

## Out of scope

- Web changes, MCP, bulk move, plugin, and next-step request schemas.
- Changes to `entry_options`.

## Acceptance

- A move with Haiku enters Implement with Haiku, and the step targeting
  Implement reuses that session.
- A rejected or conflicting choice changes neither the step nor the map.
- Preview returns the drafted result and writes nothing.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/workflow_move_preview.go","apps/backend/internal/orchestrator/workflow_step_agent_preview.go","apps/backend/internal/orchestrator/workflow_step_choice_test.go","apps/backend/internal/task/handlers/errors.go","apps/backend/internal/task/handlers/task_http_handlers.go","apps/backend/internal/task/handlers/task_move_preview_handlers.go","apps/backend/internal/task/handlers/task_ws_handlers.go","apps/backend/internal/task/handlers/workflow_step_choice_test.go","apps/backend/internal/task/models/workflow_agent_overrides.go","apps/backend/internal/task/models/workflow_step_choice.go","apps/backend/internal/task/models/workflow_step_choice_test.go","apps/backend/internal/task/repository/repoerrors/errors.go","apps/backend/internal/task/repository/sqlite/task.go","apps/backend/internal/task/repository/sqlite/workflow_step_choice.go","apps/backend/internal/task/repository/sqlite/workflow_step_choice_test.go","apps/backend/internal/task/service/service_workflow.go","apps/backend/internal/task/service/workflow_change.go","apps/backend/internal/task/service/workflow_step_choice.go","apps/backend/internal/task/service/workflow_step_choice_test.go","docs/decisions/2026-08-13-workflow-move-overrides.md","docs/specs/tasks/requirements/workflow-agent-overrides.md","docs/specs/tasks/requirements/workflow-move-preview.md","docs/specs/workflow-step-move-overrides/spec.md"],"scenarios":[{"id":"choice-routes-later-steps","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.3","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.4","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.9"],"owner":"02-step-choice","setup":"pinned and unpinned tasks; Implement baseline is profile A","action":"move to Implement with profile B, then enter the step targeting Implement","expected":"both entries use the profile B session; workflow and other tasks are unchanged","check":"service and orchestrator Go tests","surfaces":[]},{"id":"choice-persists-and-clears","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.5","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.6"],"owner":"02-step-choice","setup":"saved choices for two steps","action":"re-enter one with the field omitted, with the ID that now equals the baseline, then with an empty value","expected":"omission and the equal ID keep a saved choice; empty removes only that step's choice","check":"service and handler Go tests","surfaces":[]},{"id":"reject-atomically","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.7"],"owner":"02-step-choice","setup":"disabled, unauthorized, and incompatible profiles; targeted and completing steps; a combined workflow change","action":"submit each move","expected":"validation error with unchanged step and map","check":"service and handler Go tests","surfaces":[]},{"id":"preview-is-read-only","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.8"],"owner":"02-step-choice","setup":"task with a saved choice","action":"preview a different profile and an empty value","expected":"projection reports the drafted and baseline profiles; database is unchanged","check":"orchestrator and handler Go tests","surfaces":[]},{"id":"older-reader-compatibility","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.3","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.9"],"owner":"02-step-choice","setup":"a step with neither its own profile nor a workflow default","action":"save a choice, then load the stored map through a frozen copy of the shipped validation rules and through task get and list scans","expected":"the shipped rules accept the map and return the chosen replacement; no empty source is written","check":"models and repository Go tests","surfaces":[]},{"id":"settings-change-during-validation","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-002.6","AC-TASKS-WORKFLOW-PROFILE-PINNING-002.7"],"owner":"02-step-choice","setup":"unpinned task with choices on two steps; a barrier between preflight and commit; an immediate move and a capacity-queued move","action":"reset one step while its baseline changes from A to B at the barrier; repeat with a changed workflow default and session target, and with only the other step's choice changed","expected":"each changed routing input returns the conflict with unchanged step, queue, and map; the unrelated choice change commits and is preserved","check":"service and repository Go tests with a deterministic barrier on SQLite and PostgreSQL","surfaces":[]}]}
```

## Verification

PostgreSQL race coverage requires `KANDEV_TEST_POSTGRES_DSN`; report it as
blocked if unset. A skipped PostgreSQL case is not a pass.

```bash
(cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/service ./internal/task/handlers -run 'WorkflowStepChoice|WorkflowAgentOverrides|WorkflowChange|MoveTask' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'WorkflowStepChoice|WorkflowProfilePinning|WorkflowMovePreview' -count=1)
(cd apps/backend && test -n "$KANDEV_TEST_POSTGRES_DSN" && go test -trimpath ./internal/task/repository/sqlite -run 'WorkflowStepChoice|WorkflowAgentOverrides|WorkflowProfileSnapshot|StepCapacity' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
git diff --check
```

## Files likely touched

- The scenario inputs above.

## Dependencies

- [Task 01](task-01-pin-profiles.md) supplies the baseline and routing order.

## Risks

- Omitted and empty values must remain distinct through both transports.
- Capacity-queued moves take a different repository write; both must save the map.
- Creation still drops self-replacements; the move edit must keep them.
- Workflow-default edits must serialize with the commit check on PostgreSQL.

## Parallelism

`sequential`

## Inputs

- Design: Step choice, Move with a choice, and Preview contract.
- `prepareWorkflowChange` and `PreflightWorkflowStepChange` as patterns.

## Results

```json
[{"id":"choice-routes-later-steps","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"b676b027d6daff4f1af38c066317317c439630eea195158978f1ba52857deb97","observed":"Service tests save Profile B with a move and resolve later session-target entries to the chosen profile for pinned and unpinned tasks; orchestrator preview/continuation tests and desktop/mobile E2E passed.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-orchestrator.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-mobile.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log":"27975ab23555eb52fc5445ed2ce36443696ef98c46b30bea9ff5867e1463435c","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-orchestrator.log":"2cea9cdf00ac17eb054112d3d65b6dd735d29698973ad55d3cf65da41e4ef0bb","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log":"de500b6086812b75d7900200905c83408a7a421afeff3f2e5cddb66934291898","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-mobile.log":"a86f1c92fda4b347b2016529faed2cddac1db50cd5f169c060d2a5abeea3c052","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"choice-persists-and-clears","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"b676b027d6daff4f1af38c066317317c439630eea195158978f1ba52857deb97","observed":"Model/service/handler/repository tests confirm omitted, selected, equal-baseline, and cleared states persist correctly, clear only the destination step, and survive scans; desktop E2E reload/reset clears the saved choice.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-repo.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log":"27975ab23555eb52fc5445ed2ce36443696ef98c46b30bea9ff5867e1463435c","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-repo.log":"76b3962fd4889fc2db66cce80204e71931e48a45d62e1862e6e4e10e4c719d62","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log":"de500b6086812b75d7900200905c83408a7a421afeff3f2e5cddb66934291898","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"reject-atomically","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"b676b027d6daff4f1af38c066317317c439630eea195158978f1ba52857deb97","observed":"Validation tests reject disabled, missing, incompatible, session-target, completing, and same-step choices atomically; HTTP/WS tests map validation errors and routing conflicts to stable codes and leave task/map unchanged.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-repo.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log":"27975ab23555eb52fc5445ed2ce36443696ef98c46b30bea9ff5867e1463435c","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-repo.log":"76b3962fd4889fc2db66cce80204e71931e48a45d62e1862e6e4e10e4c719d62","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"preview-is-read-only","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"b676b027d6daff4f1af38c066317317c439630eea195158978f1ba52857deb97","observed":"Orchestrator tests project step_agent draft/saved/baseline/source-step state without persisting; HTTP handler tests forward omitted, selected, and cleared fields to the previewer with no task write.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-orchestrator.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-orchestrator.log":"2cea9cdf00ac17eb054112d3d65b6dd735d29698973ad55d3cf65da41e4ef0bb","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log":"27975ab23555eb52fc5445ed2ce36443696ef98c46b30bea9ff5867e1463435c","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"older-reader-compatibility","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"b676b027d6daff4f1af38c066317317c439630eea195158978f1ba52857deb97","observed":"Model tests verify equal source/replacement bindings and absent-baseline maps pass Validate/Decode and ReplacementFor; repository tests on SQLite and PostgreSQL confirm stored maps round-trip through GetTask, ListTasks, and generic UpdateTask.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-repo.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log":"27975ab23555eb52fc5445ed2ce36443696ef98c46b30bea9ff5867e1463435c","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-repo.log":"76b3962fd4889fc2db66cce80204e71931e48a45d62e1862e6e4e10e4c719d62","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"settings-change-during-validation","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"b676b027d6daff4f1af38c066317317c439630eea195158978f1ba52857deb97","observed":"Service barrier tests return ErrWorkflowStepChoiceConflict with unchanged step/map when routing inputs change, while an unrelated step choice edit commits and is preserved; SQLite/PostgreSQL repository commit and conflict tests passed.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-repo.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-service-handlers.log":"27975ab23555eb52fc5445ed2ce36443696ef98c46b30bea9ff5867e1463435c","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task02-repo.log":"76b3962fd4889fc2db66cce80204e71931e48a45d62e1862e6e4e10e4c719d62","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"}]
```
