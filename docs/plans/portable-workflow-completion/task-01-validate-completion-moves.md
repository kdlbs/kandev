---
id: "01-validate-completion-moves"
specification_version: 1
title: "Validate portable completion moves"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-002
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-002.1
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
---

# Task 01 · Validate portable completion moves

## Summary

Resolve portable positions before evaluating whether a step can use PR completion conditions. Apply the result during whole-document preflight and preserve the portable inputs for preview, import and sync.

## In scope

- Separate existing reference checks from completion eligibility in `WorkflowExport.Validate`. Reuse `ConvertPositionToStepID` and `validateWorkflowStepCompletionConditions` on a temporary workflow-local view.
- Cover wrong-side acceptance and rejection, target diagnostics, and write behavior through both import entry points. Run existing sync and engine checks on the shared behavior.

## Out of scope

- Changes to the portable format, provider checks, stored data schema, trigger evaluation or UI rendering.

## Acceptance

- Supported YAML and JSON exports with eligible `move_to_step` actions validate repeatedly. Imported actions point to the intended saved steps, including position `0`, sparse positions and out-of-order declarations. PR policy, guards and explicit completion signals survive the round trip.
- A self-move with no possible later advance and approval-only actions fail eligibility. An unconditional self-move blocks subsequent moves, while a guarded self-move can fall through. Moves from other triggers and completion on entry stay incompatible with PR policy. Policy-free steps retain their behavior.
- Missing, mistyped and unresolved targets report a reference error before eligibility. A failing preview or import creates no workflow for a document containing an incompatible completion policy, including when the invalid workflow follows a valid one.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/export_agent_rules_test.go",
    "apps/backend/internal/workflow/models/workflow_conditions_test.go",
    "apps/backend/internal/workflow/engine/types_test.go",
    "apps/backend/internal/workflow/handlers/handlers.go",
    "apps/backend/internal/workflow/handlers/http_handlers_test.go",
    "apps/backend/internal/workflow/handlers/workflow_completion_import_test.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/import_profile_selection.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/service/sync_apply_test.go",
    "apps/backend/internal/workflowsync/service.go",
    "apps/backend/internal/workflowsync/service_test.go",
    "apps/backend/internal/mcp/handlers/config_workflow_handlers.go",
    "apps/backend/internal/mcp/handlers/config_workflow_handlers_test.go",
    "apps/backend/internal/mcp/handlers/config_workflow_completion_import_test.go"
  ],
  "scenarios": [
    {
      "id": "portable-move-eligibility",
      "ac": ["AC-TASKS-STEP-AUTHORITY-002.1"],
      "owner": "01-validate-completion-moves",
      "setup": "Build portable v4 and v5 fixtures with PR conditions and named moves, plus malformed and ineligible variants.",
      "action": "Decode YAML and JSON, validate twice, and compare each result with the resolved step. Check existing engine and sync behavior.",
      "expected": "Existing engine eligibility applies to position targets, target errors identify the reference, and validation preserves the document.",
      "check": "TestWorkflowConditions/portable_named_moves and existing engine and sync checks listed below.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "preview-and-commit",
      "ac": ["AC-TASKS-STEP-AUTHORITY-002.1"],
      "owner": "01-validate-completion-moves",
      "setup": "Use the HTTP test router and its workflow and step stores. Prepare an exported workflow with a gated named move and an invalid variant.",
      "action": "Preview the YAML, submit it using the browser's import contract and read back the steps. Repeat with the invalid variant.",
      "expected": "Preview accepts the valid workflow without creating it. Submit creates it with the original policy and a move to the new destination ID. Both requests reject the invalid workflow before any write.",
      "check": "TestWorkflowCompletionImportHTTP asserts response status, policy and target readback, and no writes on refusal.",
      "surfaces": []
    },
    {
      "id": "invalid-later-workflow",
      "ac": ["AC-TASKS-STEP-AUTHORITY-002.1"],
      "owner": "01-validate-completion-moves",
      "setup": "Create a portable document whose second workflow has PR conditions and an unconditional self-move ahead of a valid fallback.",
      "action": "Submit through MCP config import and independently list saved workflows and steps.",
      "expected": "Preflight reports invalid completion conditions on the second workflow's first step and the store contains no new workflows or steps.",
      "check": "TestHandleImportWorkflow_RejectsInvalidCompletionMoveBeforeAnyCreate through the real import service with SQLite readback.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the named model and MCP regressions on the baseline first. The model cases must show the valid named move failing and the invalid ordered self-move passing. The MCP case should show the earlier workflow created despite the later validation error. Retain the output, then run the same checks against the fix.

Test a reverse, non-adjacent move to position `0` with sparse, reordered declarations. Include a positive guard on an explicit destination and a guarded self-move followed by an eligible move. Cover the unconditional self-move, conflicting `step_id` and `step_position`, approval-only moves, a mixed automatic trigger, completion on entry, and missing, fractional, string and unknown positions. For v5, include an initial-agent rule that requires it. Check existing older policy-free cases separately through the current export tests. Use an HTTP fixture with a terminal destination to verify the source policy can be imported and the destination flag is retained.

```bash
(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestWorkflowConditions|TestWorkflowStepAdvancesOnTurnComplete|TestCompileStep_OnTurnCompleteMovesMatchAdvancesOnTurnComplete|TestValidate|TestBuildWorkflowExport|TestCompletionPolicyPortableContract|TestWorkflowCompletionImportHTTP|TestPreviewImportWorkflowsEndpoint|TestImportWorkflowsEndpoint|TestHandleImportWorkflow_RejectsInvalidCompletionMoveBeforeAnyCreate|TestHandleExportWorkflow_ResultCanBeImportedUnchanged|TestApplySyncedWorkflows_RemapsStepEventPositions|TestApplySyncedWorkflows_ClearsRemovedCompletionConditions|TestSyncWorkspace_BrokenFileBecomesWarningAndNilExport)$' ./internal/workflow/models ./internal/workflow/engine ./internal/workflow/handlers ./internal/workflow/service ./internal/workflowsync ./internal/mcp/handlers)
git diff --check
```

Use the Go output to confirm each named regression executes. The HTTP test is the end-to-end check for the changed import behavior. Backend Static Checks and the backend test workflow cover broader lint and suites at publication.

## Files likely touched

- `apps/backend/internal/workflow/models/export.go`
- `apps/backend/internal/workflow/models/workflow_conditions_test.go`
- `apps/backend/internal/workflow/handlers/workflow_completion_import_test.go`
- `apps/backend/internal/mcp/handlers/config_workflow_completion_import_test.go`

## Dependencies

None.

## Risks

Use the source position as well as the target when mapping. Preserve position `0`, ordered actions and portable config ownership. Test that valid positions take precedence over a stale ID and that an invalid position cannot fall back to an embedded ID.

## Parallelism

`sequential`

## Inputs

- [Completion policy acceptance](../../specs/tasks/requirements/workflow-completion.md#req-tasks-step-authority-002-persist-optional-completion-outcomes) and [round-trip design](../../specs/tasks/system-design/workflow-completion.md#workflow-configuration-round-trip).
- `models/export.go` contains `WorkflowExport.Validate`, `validateStepPositionRefs` and `ConvertPositionToStepID`. `models/session_config.go` and `models/models.go` own the shared policy and eligibility logic.
- `models/export_agent_rules_test.go` shows how `TestAgentRuleExport` builds a version 5 fixture.
- `handlers/http_handlers_test.go` has `setupStepRouter` and the existing import tests. `mcp/handlers/config_workflow_handlers_test.go` has `setupImportHandlers` for the MCP batch case.
- `service/import_profile_selection.go` validates before the HTTP prepare and persist phases. `service/service.go` validates before the legacy import loop. `workflowsync/service.go` validates in `parseExport` before reconciliation.

## Results

See the [implementation evidence](evidence/implementation.md) for the failing baseline and passing candidate.

The [review follow-up](evidence/review-follow-up.md) records the assertion check and rerun.

```json
[
  {
    "id": "portable-move-eligibility",
    "attempt": 1,
    "revision": "5dc044e8e5883a184edaacd4941d9cab61c4a9c7+worktree",
    "digest": "a097bd841b41e6ec6887b0bffa3b13f0699fa94e975fc0d299bb0542fb10301d",
    "observed": "Valid named destinations failed and an unconditional self-move ahead of a fallback passed. Some bad targets returned a policy error.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/implementation.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/implementation.md": "923a9dab4dfb3249256edbb7ad4b0585b63d2d6f82a04f3eaac4569b4896236a"
    },
    "verdict": "fail"
  },
  {
    "id": "portable-move-eligibility",
    "attempt": 2,
    "revision": "5dc044e8e5883a184edaacd4941d9cab61c4a9c7+worktree",
    "digest": "97dbd9bed51338bf6bbe124af1698a4321d751e2ca3fa6a4bb8eccea422d23c5",
    "observed": "YAML and JSON v4 and v5 round trips passed. An unconditional self-move blocks later moves, guarded fallback remains eligible, and bad targets get reference errors.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/implementation.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/implementation.md": "923a9dab4dfb3249256edbb7ad4b0585b63d2d6f82a04f3eaac4569b4896236a"
    },
    "verdict": "pass",
    "resolution": "Resolve validated move positions and the source ID before checking completion eligibility."
  },
  {
    "id": "preview-and-commit",
    "attempt": 1,
    "revision": "5dc044e8e5883a184edaacd4941d9cab61c4a9c7+worktree",
    "digest": "a097bd841b41e6ec6887b0bffa3b13f0699fa94e975fc0d299bb0542fb10301d",
    "observed": "Preview refused a valid named destination and accepted the invalid self-move fixture.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/implementation.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/implementation.md": "923a9dab4dfb3249256edbb7ad4b0585b63d2d6f82a04f3eaac4569b4896236a"
    },
    "verdict": "fail"
  },
  {
    "id": "preview-and-commit",
    "attempt": 2,
    "revision": "5dc044e8e5883a184edaacd4941d9cab61c4a9c7+worktree",
    "digest": "97dbd9bed51338bf6bbe124af1698a4321d751e2ca3fa6a4bb8eccea422d23c5",
    "observed": "Preview accepted the valid YAML without writing. Import persisted the PR checks, signal and named move to the new destination ID. Both requests rejected the invalid fixture.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/implementation.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/implementation.md": "923a9dab4dfb3249256edbb7ad4b0585b63d2d6f82a04f3eaac4569b4896236a"
    },
    "verdict": "pass",
    "resolution": "Resolve validated move positions and the source ID before checking completion eligibility."
  },
  {
    "id": "invalid-later-workflow",
    "attempt": 1,
    "revision": "5dc044e8e5883a184edaacd4941d9cab61c4a9c7+worktree",
    "digest": "a097bd841b41e6ec6887b0bffa3b13f0699fa94e975fc0d299bb0542fb10301d",
    "observed": "MCP returned an error after saving the earlier workflow and its step.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/implementation.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/implementation.md": "923a9dab4dfb3249256edbb7ad4b0585b63d2d6f82a04f3eaac4569b4896236a"
    },
    "verdict": "fail"
  },
  {
    "id": "invalid-later-workflow",
    "attempt": 2,
    "revision": "5dc044e8e5883a184edaacd4941d9cab61c4a9c7+worktree",
    "digest": "97dbd9bed51338bf6bbe124af1698a4321d751e2ca3fa6a4bb8eccea422d23c5",
    "observed": "MCP returned a validation error and independent workflow and step reads found no new rows.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/implementation.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/implementation.md": "923a9dab4dfb3249256edbb7ad4b0585b63d2d6f82a04f3eaac4569b4896236a"
    },
    "verdict": "pass",
    "resolution": "Resolve validated move positions and the source ID before checking completion eligibility."
  },
  {
    "id": "portable-move-eligibility",
    "attempt": 3,
    "revision": "c479c1055a1ef947cc7f44be7cf99d75ec1033d3+worktree",
    "digest": "717bf97dca64c846b1ecc63f63e4055b084b57ab6c88cb233039aea2aac05d92",
    "observed": "The YAML and JSON round-trip and eligibility checks passed on the updated worktree.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/review-follow-up.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/review-follow-up.md": "ace24c26e64faba55f033c5b3fc2fe25cc161d06b28fdc182bf3bc8e8a9d63df"
    },
    "verdict": "pass",
    "resolution": "Assert the specific MCP validation message and rerun the focused command."
  },
  {
    "id": "preview-and-commit",
    "attempt": 3,
    "revision": "c479c1055a1ef947cc7f44be7cf99d75ec1033d3+worktree",
    "digest": "717bf97dca64c846b1ecc63f63e4055b084b57ab6c88cb233039aea2aac05d92",
    "observed": "HTTP preview and import still agree. Readback confirmed the destination and completion policy.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/review-follow-up.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/review-follow-up.md": "ace24c26e64faba55f033c5b3fc2fe25cc161d06b28fdc182bf3bc8e8a9d63df"
    },
    "verdict": "pass",
    "resolution": "Assert the specific MCP validation message and rerun the focused command."
  },
  {
    "id": "invalid-later-workflow",
    "attempt": 3,
    "revision": "c479c1055a1ef947cc7f44be7cf99d75ec1033d3+worktree",
    "digest": "717bf97dca64c846b1ecc63f63e4055b084b57ab6c88cb233039aea2aac05d92",
    "observed": "MCP returned the second workflow's completion-policy error and saved no rows. The assertion failed for an unrelated error in the temporarily mutated fixture.",
    "evidence": [
      "docs/plans/portable-workflow-completion/evidence/review-follow-up.md"
    ],
    "sha256": {
      "docs/plans/portable-workflow-completion/evidence/review-follow-up.md": "ace24c26e64faba55f033c5b3fc2fe25cc161d06b28fdc182bf3bc8e8a9d63df"
    },
    "verdict": "pass",
    "resolution": "Assert the specific MCP validation message and rerun the focused command."
  }
]
```
