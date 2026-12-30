---
created: 2026-12-30
status: implemented
requirements:
  - REQ-TASKS-STEP-AUTHORITY-002
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
legacy_specs: []
---

# Fix plan for portable workflow completion

## Overview

Make import preview, import and workflow sync evaluate PR completion conditions using the same move targets as the saved workflow. The Tasks system owns this contract under [AC-TASKS-STEP-AUTHORITY-002.1](../../specs/tasks/requirements/workflow-completion.md#req-tasks-step-authority-002-persist-optional-completion-outcomes). The [configuration round-trip design](../../specs/tasks/system-design/workflow-completion.md#workflow-configuration-round-trip) defines when to resolve targets. One work order covers the shared validator and its callers.

## Findings

- The live preview returned HTTP 400 for `Feature2`, workflow 0 step 2 (`Implement & PR`). A focused reproduction using the six workflow stages also showed that fixing only this move exposes the same error at step 4 (`Delivery`). Replacing both moves with `move_to_next` passed validation with both policies intact. This workaround only preserves routing when the destination is already the next step.
- The portable validator invokes runtime completion eligibility on raw `StepEvents`. A named move has a `step_position` at this boundary. `AdvancesOnTurnComplete` expects `step_id` and needs the source ID for self-target checks. A separate YAML and JSON reproduction confirmed rejection of valid non-adjacent and backward moves, including a target at position `0`.
- An unconditional self-move ahead of `move_to_next` passes portable validation but fails after target resolution. If both keys are present, portable eligibility can also use a stale `step_id` even though persistence uses `step_position`. The reproductions confirmed both mismatches, and confirmed that a guarded self-move can fall through to a later move.
- Missing destination steps and string-valued positions can return a completion-conditions error before the existing reference checks identify the bad target.
- The MCP config import can partially save a document. In a reproduction with a valid workflow followed by a gated self-move that fails after resolution, the handler returned an error after saving the first workflow and its step. The rejection belongs in shared document validation.

## Scope

### In scope

- Validate named completion moves and malformed targets consistently for YAML and JSON across supported envelopes with completion conditions.
- Reject ineligible policies across the document before any workflow is written, including when a later workflow is invalid.
- Keep the exported action type, destination position, action order, guards, signal setting and PR policy portable.

### Out of scope

- Browser layout and copy changes, profile matching, session routing, execution order, relative-target reachability rules, provider verification and database migrations.
- Transactional guarantees for independent storage failures during multiple creates.

## Technical approach

In `apps/backend/internal/workflow/models/export.go`, keep envelope and version validation. Index step positions and check all `move_to_step` references before evaluating completion eligibility. Reuse `ConvertPositionToStepID` with a temporary, workflow-local position-to-ID map and supply the matching source ID to `validateWorkflowStepCompletionConditions`. Keep the resolved actions local to validation. A valid position overwrites any incidental `step_id` in this view, as it does when a workflow is saved. An invalid position produces a reference error with the step and trigger.

Keep `ValidateWorkflowStep` on the existing write paths. Reuse the current policy and move evaluators so ordered moves, guards, approval-only moves, other automatic triggers and `complete_task_on_enter` retain their existing semantics. The HTTP preview and import, MCP config import and sync file parser already use `WorkflowExport.Validate`. They need the same check at document preflight.

## Tests

All three checks cover `AC-TASKS-STEP-AUTHORITY-002.1`:

- `TestWorkflowConditions/portable_named_moves` in `apps/backend/internal/workflow/models/workflow_conditions_test.go` covers positions, move eligibility and repeatable v4/v5 round trips in YAML and JSON.
- `TestWorkflowCompletionImportHTTP` in `apps/backend/internal/workflow/handlers/workflow_completion_import_test.go` exercises preview and the browser's import request through the real routes, with readback from the workflow repository.
- `TestHandleImportWorkflow_RejectsInvalidCompletionMoveBeforeAnyCreate` in `apps/backend/internal/mcp/handlers/config_workflow_completion_import_test.go` proves an invalid later workflow cannot leave an earlier one saved. Existing sync tests exercise target remapping, policy changes and the handling of rejected files.

## E2E tests

Exercise the browser's existing HTTP contract through preview, submit and readback. The successful fixture uses a non-adjacent destination to expose any accidental conversion to a relative move. The failure fixture checks the same invalid input in preview and submit, then confirms saved state. The work order lists the exact commands and required evidence.

## Work orders

- [x] [Task 01: Validate portable completion moves](task-01-validate-completion-moves.md)

## Verification results

Design evidence comes from the live HTTP 400 and two temporary checks on the local Linux Go toolchain. `TestPortableCompletionEdgeAudit` in `./internal/workflow/models` reproduced the named-move, self-target and reference discrepancies in YAML and JSON. `TestPortableCompletionBatchAudit` in `./internal/mcp/handlers` verified partial persistence by reading the saved workflow and step after the error. Both used `go test -trimpath -overlay <temporary-overlay> -run <test-name> -count=1 -v <package>` from `apps/backend`. Temporary test sources were removed.

The existing focused tests in the work-order command passed across all six packages on the baseline. The plan handoff returned `action=ready`, the document catalog validated and specification lint passed.

The new regressions exposed the failure in the model, HTTP and MCP packages. After the fix, the complete focused command passed across all six packages. [Implementation evidence](evidence/implementation.md)

The MCP test now checks the validation message for the second workflow's completion policy. An unrelated validation error failed the new assertion, and the focused Go suite passed again. [Review follow-up evidence](evidence/review-follow-up.md)

## Risks

- A tempting type-only check would admit a self-target or bypass the logic for guards and action order. Reuse the runtime policy validator after mapping both the source and destinations.
- The current portable caller can inspect the same document multiple times. Test that validation does not replace positions or alter action configs before the subsequent import or sync pass.
- Keep compatibility with version 5 documents that also carry an initial-agent rule and with older policy-free exports. A stricter document-wide check is intended only for invalid move references or ineligible policies under the existing contract.
