---
id: "01-entry-options-contract-and-overlay"
specification_version: 1
title: "Entry options contract, overlay, and profile precedence"
status: done
wave: 1
depends_on: []
finishes_after: []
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

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/mcp/handlers/config_task_handlers.go",
    "apps/backend/internal/mcp/handlers/move_task_session_overrides_test.go",
    "apps/backend/internal/orchestrator/deferred_start_move_options.go",
    "apps/backend/internal/orchestrator/deferred_start_move_options_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_move_override_findings_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_session_policy_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_prompt_claim_test.go",
    "apps/backend/internal/orchestrator/move_instructions_active_turn_test.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_move_auto_start_off_test.go",
    "apps/backend/internal/orchestrator/workflow_move_plan_mode_off_test.go",
    "apps/backend/internal/orchestrator/workflow_move_sessionless_preflight.go",
    "apps/backend/internal/orchestrator/workflow_move_sessionless_preflight_test.go",
    "apps/backend/internal/orchestrator/workflow_move_step_overrides_test.go",
    "apps/backend/internal/orchestrator/workflow_plan_mode_step_test.go",
    "apps/backend/internal/task/handlers/errors.go",
    "apps/backend/internal/task/handlers/move_entry_options_errors_test.go",
    "apps/backend/internal/task/handlers/task_move_entry_options_roundtrip_test.go",
    "apps/backend/internal/task/handlers/workflow_focus_disposition_test.go",
    "apps/backend/internal/task/service/service_workflow.go",
    "apps/backend/internal/task/service/service_workflow_entry_options.go",
    "apps/backend/internal/task/service/service_workflow_step_overrides_recipient_test.go",
    "apps/backend/internal/task/service/service_workflow_step_overrides_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/move/errors.go",
    "apps/backend/internal/workflow/move/normalization.go",
    "apps/backend/internal/workflow/move/original_overrides_test.go",
    "apps/backend/internal/workflow/move/overlay.go",
    "apps/backend/internal/workflow/move/recipient_test.go",
    "apps/backend/internal/workflow/move/session_overrides_test.go",
    "apps/backend/internal/workflow/move/types.go",
    "apps/backend/internal/workflow/move/types_test.go",
    "docs/decisions/2026-12-14-workflow-move-session-overrides.md",
    "docs/public/agent-communication.md",
    "docs/public/websocket-api.md",
    "docs/specs/workflow-step-move-overrides/spec.md"
  ],
  "scenarios": [
    {
      "id": "contract",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.2",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.3"
      ],
      "owner": "01-entry-options-contract-and-overlay",
      "setup": "Move payloads with each new field, explicit false values, and unknown fields",
      "action": "Decode and normalize them through the shared EntryOptions JSON used by HTTP and WebSocket moves",
      "expected": "All six fields round-trip, false stays distinct from omission, and unknown fields fail closed",
      "check": "move package normalization and JSON tests; HTTP preview round trip and WebSocket move focus test",
      "surfaces": []
    },
    {
      "id": "overlay",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.3",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.4",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.4"
      ],
      "owner": "01-entry-options-contract-and-overlay",
      "setup": "A durable step with profile, session mode, plan mode, and auto-start settings, and a pending move marker",
      "action": "Overlay the move options and admit the move directly, from the WIP queue, and as a deferred start",
      "expected": "The overlay is a copy that leaves the durable step unchanged, session mode replaces the step action, skip without instructions starts nothing, and the marker is consumed once",
      "check": "TestOverlayStep and TestEntryOptionsRequireRecipient; queue promotion, Office auto-start, and deferred start marker tests",
      "surfaces": []
    },
    {
      "id": "profile",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.2",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.3",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.5"
      ],
      "owner": "01-entry-options-contract-and-overlay",
      "setup": "A task with a workflow agent replacement and a step session target",
      "action": "Move with agent_profile_id into an auto-start step with and without a session",
      "expected": "The override profile wins routing, the fixed-profile session path creates or reuses its session, and a failed preparation does not fall back",
      "check": "Profile resolution, forced launch, and fixed-profile session preparation tests in the orchestrator",
      "surfaces": []
    },
    {
      "id": "validation",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.5",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.2"
      ],
      "owner": "01-entry-options-contract-and-overlay",
      "setup": "Unknown and disabled profiles, sessionless tasks, Office tasks, and MCP callers",
      "action": "Submit moves with session overrides",
      "expected": "Invalid moves are rejected before the task changes, preflight checks the overlaid profile, and MCP rejects human-only fields by name",
      "check": "TestService_MoveTaskStepOverrides_, TestPreflightWorkflowStepMove_, and the MCP session override test",
      "surfaces": []
    },
    {
      "id": "entry",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3"
      ],
      "owner": "01-entry-options-contract-and-overlay",
      "setup": "Steps with and without auto-start and plan mode, and a session with a running turn",
      "action": "Enter with plan_mode and auto_start overrides and instructions",
      "expected": "Plan mode turns on with planning instructions or off and clears inherited plan mode; auto_start starts or suppresses the step prompt; instructions queue for the session",
      "check": "Plan mode, launch dispatch, and instruction queue tests in the orchestrator",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Each scenario's log and capture are kept
in `~/.cache/kdev-control/runs/one-off-step-overrides/`.

```bash
(cd apps/backend && go test -trimpath -count=1 -v ./internal/workflow/move -run 'TestNormalizeEntryOptions|TestEntryOptionsJSON|TestValidateEntryOptions|TestHumanOnlyFields')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/task/handlers -run 'TestHTTPMoveTaskPreview|TestMoveEntryOptionsErrors|TestMoveTaskWorkflowFocusDisposition')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/workflow/move -run 'TestOverlayStep|TestEntryOptionsRequireRecipient')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestQueuePromotionExistingSessionAppliesAndClearsMoveMarker|TestOfficeAutoStart|TestDeferredStart_AppliesPendingMoveOptionsOnce')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestResolveStepAgentProfileForTask_MoveProfileOverride|TestHandleTaskMovedNoSession_ForcedAutoStartLaunchesOverrideProfile|TestPrepareWorkflowStepSession_')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/task/service -run 'TestService_MoveTaskStepOverrides_')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestPreflightWorkflowStepMove_')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/mcp/handlers -run 'TestHandleMoveTask_RejectsHumanOnlySessionOverrides')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestPrepareFreshTaskPrompt_PlanMode|TestProcessOnEnter_PlanModeOff|TestLaunchAfterOnEnterDispatch_|TestMoveInstructionsQueue|TestHandleTaskMovedNoSession_PlanModeOverrideRecordsStep|TestDispatchOnEnterActions_RecordsPlanModeStep')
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

```json
[
  {
    "id": "contract",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "6ce93d1a896ad0c235ab60184025cb537e7f1087a2c3994419eedeb3091529e3",
    "observed": "All six fields round-trip, false stays distinct from omission, and unknown fields fail closed. Every command exited 0: 32 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract.txt": "3601df8453add16d1e91ed6e6b20438b4330899b18de33c283dd9a9c29fa737e"
    },
    "verdict": "pass"
  },
  {
    "id": "overlay",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "6ce93d1a896ad0c235ab60184025cb537e7f1087a2c3994419eedeb3091529e3",
    "observed": "The overlay is a copy that leaves the durable step unchanged, session mode replaces the step action, skip without instructions starts nothing, and the marker is consumed once. Every command exited 0: 25 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay.txt": "b2c8968c90d543b98e19c08cc04579b9653df4387600dc64ded4bc5acb869511"
    },
    "verdict": "pass"
  },
  {
    "id": "profile",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "6ce93d1a896ad0c235ab60184025cb537e7f1087a2c3994419eedeb3091529e3",
    "observed": "The override profile wins routing, the fixed-profile session path creates or reuses its session, and a failed preparation does not fall back. Every command exited 0: 27 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile.txt": "c79a2888a9d12af8ae62d4b72b9a87dfd441fc1e34ddabe3c5d70aa2c16bdbbb"
    },
    "verdict": "pass"
  },
  {
    "id": "validation",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "6ce93d1a896ad0c235ab60184025cb537e7f1087a2c3994419eedeb3091529e3",
    "observed": "Invalid moves are rejected before the task changes, preflight checks the overlaid profile, and MCP rejects human-only fields by name. Every command exited 0: 26 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation.txt": "2ab70b180fa6ccbd1db034f4b111918853db1e756644d66e296ca0032877a907"
    },
    "verdict": "pass"
  },
  {
    "id": "entry",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "6ce93d1a896ad0c235ab60184025cb537e7f1087a2c3994419eedeb3091529e3",
    "observed": "Plan mode turns on with planning instructions or off and clears inherited plan mode; auto_start starts or suppresses the step prompt; instructions queue for the session. Every command exited 0: 16 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry.txt": "f9e47391febd851ec36d2719249cbc4b7b8c6c913376a7be685df93f27b23569"
    },
    "verdict": "pass"
  },
  {
    "id": "contract",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "6503d5539ca70462ef7cb759e438cffe6500bf3da0705a02a3bd5684dfb62701",
    "observed": "All six fields round-trip, false stays distinct from omission, and unknown fields fail closed. Every command exited 0: 32 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-r3.txt": "c2171dcc006900e526fd8e6fc62133da37344eee3ec8c7ed93d2266b6e3d626f"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "overlay",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "6503d5539ca70462ef7cb759e438cffe6500bf3da0705a02a3bd5684dfb62701",
    "observed": "The overlay is a copy that leaves the durable step unchanged, session mode replaces the step action, skip without instructions starts nothing, and the marker is consumed once. Every command exited 0: 25 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-r3.txt": "dc9fb01271ce99e4e37e70da74d80f1aebdb942b9de4232e5e52452dde5ca403"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "profile",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "6503d5539ca70462ef7cb759e438cffe6500bf3da0705a02a3bd5684dfb62701",
    "observed": "The override profile wins routing, the fixed-profile session path creates or reuses its session, and a failed preparation does not fall back. Every command exited 0: 27 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-r3.txt": "704d8782078c67c30e06aff845a7b1c9397d04c18658f55cec198698de6b3122"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "validation",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "6503d5539ca70462ef7cb759e438cffe6500bf3da0705a02a3bd5684dfb62701",
    "observed": "Invalid moves are rejected before the task changes, preflight checks the overlaid profile, and MCP rejects human-only fields by name. Every command exited 0: 27 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-r3.txt": "f7c62e865316810d714992c7fcdfe4c888babc9ad62b7910673e4bd26fce6f18"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "entry",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "6503d5539ca70462ef7cb759e438cffe6500bf3da0705a02a3bd5684dfb62701",
    "observed": "Plan mode turns on with planning instructions or off and clears inherited plan mode; auto_start starts or suppresses the step prompt; instructions queue for the session. Every command exited 0: 16 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-r3.txt": "37c645efa6525da6cbe385552220333ece4b3ddcc96f337ec9e6480d520b6243"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "contract",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "d297428191e9ae3ded295240ea56f2ba0518ce9c0613dc63cc93905e216ce574",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-r4.txt": "e6ea263d461cc3fa8c2a7465c69b3a5ff01377cfe8ed15636443804909b0605c"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "overlay",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "d297428191e9ae3ded295240ea56f2ba0518ce9c0613dc63cc93905e216ce574",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-r4.txt": "ea9f7ee8a5caafcb30da84a9659c9fa3a484d1a48ba7f0b943773de73646ed0c"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "profile",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "d297428191e9ae3ded295240ea56f2ba0518ce9c0613dc63cc93905e216ce574",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-r4.txt": "e1e1f51f4bcf2b78e2250189b6c1eab918eeaa7be56e753602c2c8e3d7ce720f"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "validation",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "d297428191e9ae3ded295240ea56f2ba0518ce9c0613dc63cc93905e216ce574",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-r4.txt": "8bdce2c53cf43657076990d2149f0e2757fa270fb5115dcc54e9517a85647dba"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "entry",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "d297428191e9ae3ded295240ea56f2ba0518ce9c0613dc63cc93905e216ce574",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-r4.txt": "f0db7d79371ca44ab8a9673c8a94aed40663d69d1f9663245da94fe792e5dbc5"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "contract",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "b933b22b1d4de77a841f8bdcd497182af141bdcfd94643bd65d5320762f762cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-merge1.txt": "2e26ca2bb8a5d9659c090adffb48119d9a672258fe20aff898c9e2d663ea7c18"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "overlay",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "b933b22b1d4de77a841f8bdcd497182af141bdcfd94643bd65d5320762f762cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-merge1.txt": "ea9f7ee8a5caafcb30da84a9659c9fa3a484d1a48ba7f0b943773de73646ed0c"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "profile",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "b933b22b1d4de77a841f8bdcd497182af141bdcfd94643bd65d5320762f762cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-merge1.txt": "23f8ccde5df6fdbb9883b8fa130ef5190bc4ed9e849fd213ab3e889bc9baa872"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "validation",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "b933b22b1d4de77a841f8bdcd497182af141bdcfd94643bd65d5320762f762cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-merge1.txt": "5f9190c7ea0efcb5ee21fd9088f8fd58c10d3c8621234e1365100322a1ce165d"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "entry",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "b933b22b1d4de77a841f8bdcd497182af141bdcfd94643bd65d5320762f762cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-merge1.txt": "1be9a1cac951be02d56c501db74abd0322d138b23217a35de45c622490644d1c"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "contract",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "52217a0809c7b73293b4b2160b6125723d49a5f5d7962bd614555034c4e220f8",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-fixup2.txt": "02e786623d4ed99436532136d44394544695a53f43f601c201f9b806ec9f0514"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "overlay",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "52217a0809c7b73293b4b2160b6125723d49a5f5d7962bd614555034c4e220f8",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-fixup2.txt": "d347f403a4928063961496f79b35e71c9bd98545b23352ea67cdb47542966479"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "profile",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "52217a0809c7b73293b4b2160b6125723d49a5f5d7962bd614555034c4e220f8",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-fixup2.txt": "213936f6a5863998dec6b2c89b5c9d673aced511a906f902e9f6866aa8cb66d1"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "validation",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "52217a0809c7b73293b4b2160b6125723d49a5f5d7962bd614555034c4e220f8",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-fixup2.txt": "b35418390ad49f14ca6ba65c3899cf2b84e245e780ca9a08449b7f9191e50603"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "entry",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "52217a0809c7b73293b4b2160b6125723d49a5f5d7962bd614555034c4e220f8",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-fixup2.txt": "971b5184937814dc39dd2ed8201ce0677208ba9eca9e18e20828556f3736efc2"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "contract",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "bc71922177e1cf9f89611c44a6dced2da2877baf8f589223239aedec56b86edc",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-fixup2-fixup3.txt": "e6ea263d461cc3fa8c2a7465c69b3a5ff01377cfe8ed15636443804909b0605c"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "overlay",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "bc71922177e1cf9f89611c44a6dced2da2877baf8f589223239aedec56b86edc",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-fixup2-fixup3.txt": "d347f403a4928063961496f79b35e71c9bd98545b23352ea67cdb47542966479"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "profile",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "bc71922177e1cf9f89611c44a6dced2da2877baf8f589223239aedec56b86edc",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-fixup2-fixup3.txt": "b7c9f1112924dc5467b450a5b385b99f6f55e13e22997d567c93621bcee34ff3"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "validation",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "bc71922177e1cf9f89611c44a6dced2da2877baf8f589223239aedec56b86edc",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-fixup2-fixup3.txt": "b27ebbd6a60f4ac3fe7a91d7e1cfa9ce9c9c41ff6ff5c2457605767d8198eb36"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "entry",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "bc71922177e1cf9f89611c44a6dced2da2877baf8f589223239aedec56b86edc",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-fixup2-fixup3.txt": "107801094fbf5e5bdb04d6a96621298bf38c15810c572d7d4f4ecdb306874f6f"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "contract",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "d2890e08882a17aa64c78eb410357245e23ff4b5671784ec03c14a3f2407aad9",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-fixup5.txt": "e6ea263d461cc3fa8c2a7465c69b3a5ff01377cfe8ed15636443804909b0605c"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "overlay",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "d2890e08882a17aa64c78eb410357245e23ff4b5671784ec03c14a3f2407aad9",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-fixup5.txt": "edc44a072e8da68982e33f43e80b62a6cf82b3cb85d76c3cc5ebe83f54245616"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "profile",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "d2890e08882a17aa64c78eb410357245e23ff4b5671784ec03c14a3f2407aad9",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-fixup5.txt": "55b0d8a99140ec031c47041e224969059df7b7d26d482fa75a1e4d3e4f83db23"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "validation",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "d2890e08882a17aa64c78eb410357245e23ff4b5671784ec03c14a3f2407aad9",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-fixup5.txt": "94a49a9125eb6018b3c21eb52bfb1c966a5d5539f359d9510cb4cba075ba8301"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "entry",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "d2890e08882a17aa64c78eb410357245e23ff4b5671784ec03c14a3f2407aad9",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-fixup5.txt": "26b9d4c8335a1bb845eafc3432583c85b214df507948821484f5c2bc9f9e3615"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "contract",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "ec3df2a5599a89d61eddc57206c72f53a1c7aa95ce9ed158810ff16fb8f79128",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-contract-fixup7.txt": "e6ea263d461cc3fa8c2a7465c69b3a5ff01377cfe8ed15636443804909b0605c"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "overlay",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "ec3df2a5599a89d61eddc57206c72f53a1c7aa95ce9ed158810ff16fb8f79128",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-overlay-fixup7.txt": "f350b322ca5bc04c3629ddd88295c345db93a700ad59d1a19d1165b20922b87c"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "profile",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "ec3df2a5599a89d61eddc57206c72f53a1c7aa95ce9ed158810ff16fb8f79128",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-profile-fixup7.txt": "6dadaa34cc948f27a5823e7f750539e7c7af692721d549dec9ab50b481a28c58"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "validation",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "ec3df2a5599a89d61eddc57206c72f53a1c7aa95ce9ed158810ff16fb8f79128",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-validation-fixup7.txt": "2da7a5e35b14cea5f8112ace40a1a05af6ff3d1aebde6eb18f72b071fa61b217"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "entry",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "ec3df2a5599a89d61eddc57206c72f53a1c7aa95ce9ed158810ff16fb8f79128",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/01-entry-fixup7.txt": "befdbaec597d50ef79fa74039ec03a03ff9df9700d1fcab4106f6180f0ab76e6"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  }
]
```
