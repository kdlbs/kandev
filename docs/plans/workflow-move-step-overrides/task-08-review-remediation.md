---
id: "08-review-remediation"
specification_version: 1
title: "Fix the review findings in moves, deferred starts, and the form"
status: done
wave: 8
depends_on:
  - "07-changed-markers-and-resets"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.5
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.6
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 08: Fix the review findings in moves, deferred starts, and the form

## Summary

Two independent reviews of the branch found defects. Fix each one with a
regression test that fails first, and record the changed criteria in the
requirements and system design.

## In scope

- Deferred starts: an idle move cancels the deferred start when the task
  unblocks. A launch uses and consumes only the move it snapshotted. A store
  error aborts the launch. A failed launch restores options only when no newer
  move replaced them.
- Instructions on a move with Start agent Off queue while a turn runs.
- The recipient check treats a skipped prompt without instructions as no
  start, and passthrough follows the routed recipient on the moved task.
- `session_mode` needs an existing session. The preview predicts no mode for a
  first start, and the form hides Mode there.
- The preview predicts dispatch from move instructions, and lists plan mode.
- The form drops a drafted model, options, or mode that a new profile's
  defaults already use.
- Profile and mode menu rows are 44 pixels tall on touch devices.
- HTTP and MCP round-trip tests for all six fields.
- Second review: a deferred launch claims its launch keys and the move marker
  in one transaction, and a failed launch restores the marker only when no
  later step transition happened. Validation and preview route a completing
  entry and a prepared primary that waits for its first start the same way the
  runtime does. HTTP and WebSocket moves carry all six fields to the marker.
  The form submits only after Step settings settle on the new defaults.

## Out of scope

- Converting work orders 01 to 07 to versioned evidence.
- New override fields or surfaces.

## Acceptance

- Each finding has a test that failed before its fix and passes after it.
- Requirements and system design describe the corrected behavior.
- Desktop and phone E2E cover the profile rebase and touch-sized menu rows.

## ASCII UI preview

Phone Drawer, Step settings expanded, for a task without an agent session. The
Mode row is absent, and the preview lists plan mode. See
[UI-02 in the plan](plan.md#ui-02-phone-touch-drawer).

```text
+--------------------------------------+
| Step settings              1 changed |
|  Agent profile  [ Move QA        v ] |
|  Model          [ Mock Fast      v ] |
|  Plan mode      ( On | Off )         |
|  Start agent    ( On | Off )         |
|--------------------------------------|
| Preview: New session * Plan mode: Off|
+--------------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/mcp/handlers/move_task_session_overrides_test.go",
    "apps/backend/internal/orchestrator/deferred_start_move_options.go",
    "apps/backend/internal/orchestrator/deferred_start_move_suppression_test.go",
    "apps/backend/internal/orchestrator/dependency_prepared_session_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_ceiling_test.go",
    "apps/backend/internal/orchestrator/move_instructions_active_turn_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/workflow_move_prepared_primary_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_settings.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_switch_dispatch_test.go",
    "apps/backend/internal/orchestrator/workflow_move_recipient.go",
    "apps/backend/internal/orchestrator/workflow_move_recipient_completing_test.go",
    "apps/backend/internal/orchestrator/workflow_move_recipient_passthrough_test.go",
    "apps/backend/internal/orchestrator/workflow_move_sessionless_preflight_test.go",
    "apps/backend/internal/task/handlers/task_move_entry_options_roundtrip_test.go",
    "apps/backend/internal/task/handlers/task_move_entry_options_transport_test.go",
    "apps/backend/internal/task/models/deferred_entry.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/sqlite/deferred_launch_cas.go",
    "apps/backend/internal/task/repository/sqlite/step_transition_writers_pin_test.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/testdata/pinfixtures/where_only_read.go.txt",
    "apps/backend/internal/task/repository/sqlite/workflow_move_marker_cas.go",
    "apps/backend/internal/task/repository/sqlite/workflow_move_marker_cas_test.go",
    "apps/backend/internal/task/service/service_workflow.go",
    "apps/backend/internal/task/service/service_workflow_entry_options.go",
    "apps/backend/internal/task/service/service_workflow_step_overrides_recipient_test.go",
    "apps/backend/internal/workflow/move/overlay.go",
    "apps/web/components/task/handoff-profile-menu-items.tsx",
    "apps/web/components/task/use-workflow-move-submit.test.ts",
    "apps/web/components/task/use-workflow-move-submit.ts",
    "apps/web/components/task/workflow-move-options.tsx",
    "apps/web/components/task/workflow-move-preview.test.tsx",
    "apps/web/components/task/workflow-move-preview.tsx",
    "apps/web/components/task/workflow-move-step-settings-model.test.ts",
    "apps/web/components/task/workflow-move-step-settings-model.ts",
    "apps/web/components/task/workflow-move-step-settings.test.tsx",
    "apps/web/components/task/workflow-move-step-settings.tsx",
    "apps/web/components/task/workflow-step-disclosure-move-controls.tsx",
    "apps/web/e2e/tests/workflow/mobile-workflow-step-settings-move.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-rebase.spec.ts"
  ],
  "scenarios": [
    {
      "id": "transport",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1"
      ],
      "owner": "08-review-remediation",
      "setup": "A task handler with enabled agent profiles over HTTP and WebSocket",
      "action": "Move with all six fields, including false values, and with an unknown field",
      "expected": "Every field reaches the move marker unchanged, and an unknown field leaves the step and marker untouched",
      "check": "go test ./internal/task/handlers -run TestMoveTaskEntryOptionsTransport",
      "surfaces": []
    },
    {
      "id": "deferred",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6"
      ],
      "owner": "08-review-remediation",
      "setup": "A blocked task with a start-when-unblocked record and a pending move marker",
      "action": "Unblock the task, race a second move, fail the marker claim, fail the launch, and move again before the restore",
      "expected": "An idle move cancels the start, a forced start launches at the destination, the launch keys and only the snapshotted move are claimed together, a claim error aborts, and a failed launch restores the marker only without a later transition",
      "check": "go test ./internal/orchestrator -run 'TestDeferredStart_|TestDependencyResolutionReusesPreparedPrimary|TestLaunchDeferredTask' and go test ./internal/task/repository/sqlite -run TestWorkflowMoveMarkerCAS",
      "surfaces": []
    },
    {
      "id": "instructions",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3"
      ],
      "owner": "08-review-remediation",
      "setup": "A session with a running turn",
      "action": "Move with instructions and Start agent Off, with and without another on-enter action",
      "expected": "The instructions are queued for the session in both cases",
      "check": "go test ./internal/orchestrator -run TestMoveInstructionsQueueDuringActiveTurnWithStartAgentOff",
      "surfaces": []
    },
    {
      "id": "recipient",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.5"
      ],
      "owner": "08-review-remediation",
      "setup": "Steps with an explicit session target, a CLI profile, a skipped prompt, a completing entry, a sessionless task, and a prepared primary waiting for its first start",
      "action": "Validate moves with model, options, and session mode overrides",
      "expected": "Passthrough follows the routed recipient on the overlaid step, a completing entry keeps the current session, a skipped prompt needs a session, session mode needs a started session, and preflight checks every override",
      "check": "go test ./internal/orchestrator -run 'TestMoveRecipientPassthrough|TestMoveEntryAwaitsFirstStart|TestPreflightWorkflowStepMove_SessionlessAutoStartChecksEachOverride' and go test ./internal/task/service -run TestService_MoveTaskStepOverrides_",
      "surfaces": []
    },
    {
      "id": "preview",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3"
      ],
      "owner": "08-review-remediation",
      "setup": "A destination with and without a prompt, with instructions and skip, and a sessionless task",
      "action": "Build the move preview and render its details",
      "expected": "Dispatch follows instructions, no mode is predicted for a first start, and plan mode is listed as On, Off, or unknown",
      "check": "go test ./internal/orchestrator -run TestBuildWorkflowMovePreview and vitest components/task/workflow-move-preview.test.tsx",
      "surfaces": []
    },
    {
      "id": "rebase",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4"
      ],
      "owner": "08-review-remediation",
      "setup": "A second profile on the same agent whose model is Mock Smart",
      "action": "Choose Mock Smart, switch to that profile, reset it, choose it again, and press Move before the new defaults load",
      "expected": "One change is counted, the model reset disappears, Move waits for the defaults, and the move sends only agent_profile_id",
      "check": "vitest workflow-move-step-settings-model.test.ts use-workflow-move-submit.test.ts and e2e chromium workflow-step-settings-move-rebase.spec.ts",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "touch",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.6"
      ],
      "owner": "08-review-remediation",
      "setup": "Phone viewport and a task with and without an agent session",
      "action": "Open Step settings in the Drawer and the profile menu, then tap a profile",
      "expected": "Every menu row is at least 44 pixels tall, the tap selects the profile, and Mode is hidden without a session",
      "check": "vitest workflow-move-step-settings.test.tsx and e2e mobile-chrome mobile-workflow-step-settings-move.spec.ts",
      "surfaces": [
        "phone"
      ]
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/workflow/... ./internal/task/... ./internal/orchestrator/... ./internal/mcp/handlers)
(cd apps/web && pnpm exec vitest run components/task/workflow-move-preview.test.tsx components/task/workflow-move-step-settings.test.tsx components/task/workflow-move-step-settings-model.test.ts components/task/use-workflow-move-submit.test.ts)
(cd apps/web && KDEV_PILOT_MEDIA=1 pnpm run e2e:run --host -- --project=chromium tests/workflow/workflow-step-settings-move-rebase.spec.ts)
(cd apps/web && KDEV_PILOT_MEDIA=1 pnpm run e2e:run --host -- --project=mobile-chrome tests/workflow/mobile-workflow-step-settings-move.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Likely files

The inputs listed in Scenarios.

## Risks

The marker claim and restore must stay compare-and-set, or a concurrent move
loses its options. The Mode control is hidden only when the preview reports no
source session, so a failed preview keeps it visible.

## Results

```json
[
  {
    "id": "deferred",
    "attempt": 1,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "f9b25b2574c94382e9a4bef449cc81f0a40be46b0bd470007b77140d5e7d6f0d",
    "observed": "An unblocked task with an idle move stays idle and loses its deferred record; a forced start launches at the destination; a launch consumes only its snapshotted move; a claim store error restores the deferred record without launching; a failed launch keeps a newer marker. Each test failed before its fix.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/deferred.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/deferred.txt": "96893902d43829e461045f1a051ac9f001115bc7dd22d98973749f6f0323e41e"
    },
    "verdict": "pass"
  },
  {
    "id": "deferred",
    "attempt": 2,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "707cf98183b8d6e12198803573486b1354908067dc4f6bcd4d701dcbba2dd771",
    "observed": "Same evidence as attempt 1. Between the runs only Prettier reformatted the linked system design and this order's body; every code and test input is byte-identical, so the recorded outcome still applies.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/deferred.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/deferred.txt": "96893902d43829e461045f1a051ac9f001115bc7dd22d98973749f6f0323e41e"
    },
    "verdict": "pass",
    "resolution": "Recorded against the reformatted documents without rerunning, because no executable input changed."
  },
  {
    "id": "deferred",
    "attempt": 3,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "6ce092a37fd3619cc106d57dda091b28167997daca81fbe219702e896d40d1c9",
    "observed": "Same outcome as the earlier attempts. The step-writer pin test and its WHERE-only fixture are now declared inputs; no executable input changed since the recorded runs. The pin tests pass and confirm the marker restore is not a step writer.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/deferred.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-pin.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/deferred.txt": "96893902d43829e461045f1a051ac9f001115bc7dd22d98973749f6f0323e41e",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-pin.txt": "9c06889999939939d7a5f3134ab6a54edc38417df52a504682085b83e22583ed"
    },
    "verdict": "pass",
    "resolution": "Declared the pin test files that the handoff check found undeclared."
  },
  {
    "id": "instructions",
    "attempt": 1,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "f9b25b2574c94382e9a4bef449cc81f0a40be46b0bd470007b77140d5e7d6f0d",
    "observed": "Instructions on a Start agent Off move are queued for the session while its turn runs, with and without another on-enter action. The test failed with 'not queued' before the fix.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/instructions.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/instructions.txt": "cc5c1aaf400abbf61cff22d8d88ad76d450e3738f707cb4aec14c384b0306bca"
    },
    "verdict": "pass"
  },
  {
    "id": "instructions",
    "attempt": 2,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "707cf98183b8d6e12198803573486b1354908067dc4f6bcd4d701dcbba2dd771",
    "observed": "Same evidence as attempt 1. Between the runs only Prettier reformatted the linked system design and this order's body; every code and test input is byte-identical, so the recorded outcome still applies.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/instructions.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/instructions.txt": "cc5c1aaf400abbf61cff22d8d88ad76d450e3738f707cb4aec14c384b0306bca"
    },
    "verdict": "pass",
    "resolution": "Recorded against the reformatted documents without rerunning, because no executable input changed."
  },
  {
    "id": "instructions",
    "attempt": 3,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "6ce092a37fd3619cc106d57dda091b28167997daca81fbe219702e896d40d1c9",
    "observed": "Same outcome as the earlier attempts. The step-writer pin test and its WHERE-only fixture are now declared inputs; no executable input changed since the recorded runs.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/instructions.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/instructions.txt": "cc5c1aaf400abbf61cff22d8d88ad76d450e3738f707cb4aec14c384b0306bca"
    },
    "verdict": "pass",
    "resolution": "Declared the pin test files that the handoff check found undeclared."
  },
  {
    "id": "recipient",
    "attempt": 1,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "f9b25b2574c94382e9a4bef449cc81f0a40be46b0bd470007b77140d5e7d6f0d",
    "observed": "Passthrough follows an explicit step session target in both directions and a sessionless CLI profile; a skipped prompt without instructions needs a session; session_mode without a session is rejected; sessionless preflight checks all six fields; HTTP and MCP round-trip all six fields.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/recipient.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/recipient.txt": "b77313a545e3719f7374a79cfbe8cb637d9d856fe357fae03c69c41f1cd08fe8"
    },
    "verdict": "pass"
  },
  {
    "id": "recipient",
    "attempt": 2,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "707cf98183b8d6e12198803573486b1354908067dc4f6bcd4d701dcbba2dd771",
    "observed": "Same evidence as attempt 1. Between the runs only Prettier reformatted the linked system design and this order's body; every code and test input is byte-identical, so the recorded outcome still applies.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/recipient.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/recipient.txt": "b77313a545e3719f7374a79cfbe8cb637d9d856fe357fae03c69c41f1cd08fe8"
    },
    "verdict": "pass",
    "resolution": "Recorded against the reformatted documents without rerunning, because no executable input changed."
  },
  {
    "id": "recipient",
    "attempt": 3,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "6ce092a37fd3619cc106d57dda091b28167997daca81fbe219702e896d40d1c9",
    "observed": "Same outcome as the earlier attempts. The step-writer pin test and its WHERE-only fixture are now declared inputs; no executable input changed since the recorded runs.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/recipient.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/recipient.txt": "b77313a545e3719f7374a79cfbe8cb637d9d856fe357fae03c69c41f1cd08fe8"
    },
    "verdict": "pass",
    "resolution": "Declared the pin test files that the handoff check found undeclared."
  },
  {
    "id": "preview",
    "attempt": 1,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "f9b25b2574c94382e9a4bef449cc81f0a40be46b0bd470007b77140d5e7d6f0d",
    "observed": "Dispatch follows move instructions and skip, a sessionless first start predicts no mode, and the details list Plan mode as On or unknown. The dispatch, mode, and plan-mode tests failed before their fixes.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/preview-backend.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/preview-backend.txt": "09a80a360fc80e070b22fbf5ecfc82ec6b38a4ef4f78efc675c50128ccc6f456",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a"
    },
    "verdict": "pass"
  },
  {
    "id": "preview",
    "attempt": 2,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "707cf98183b8d6e12198803573486b1354908067dc4f6bcd4d701dcbba2dd771",
    "observed": "Same evidence as attempt 1. Between the runs only Prettier reformatted the linked system design and this order's body; every code and test input is byte-identical, so the recorded outcome still applies.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/preview-backend.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/preview-backend.txt": "09a80a360fc80e070b22fbf5ecfc82ec6b38a4ef4f78efc675c50128ccc6f456",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a"
    },
    "verdict": "pass",
    "resolution": "Recorded against the reformatted documents without rerunning, because no executable input changed."
  },
  {
    "id": "preview",
    "attempt": 3,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "6ce092a37fd3619cc106d57dda091b28167997daca81fbe219702e896d40d1c9",
    "observed": "Same outcome as the earlier attempts. The step-writer pin test and its WHERE-only fixture are now declared inputs; no executable input changed since the recorded runs.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/preview-backend.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/preview-backend.txt": "09a80a360fc80e070b22fbf5ecfc82ec6b38a4ef4f78efc675c50128ccc6f456",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a"
    },
    "verdict": "pass",
    "resolution": "Declared the pin test files that the handoff check found undeclared."
  },
  {
    "id": "rebase",
    "attempt": 1,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "f9b25b2574c94382e9a4bef449cc81f0a40be46b0bd470007b77140d5e7d6f0d",
    "observed": "After choosing Mock Smart and switching to a profile whose model is Mock Smart, the header shows 1 changed, the model reset is hidden, and the move sends only agent_profile_id. The first run exposed a model picker render loop, fixed before this run; the existing defaults spec passes again.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-rebase.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-rebase.txt": "c704a7499ae3f5233506f83626881f4bf59640c07432894257e85e12b3c001cb",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png": "4ed4e1723bab091be8c72f9fc0391df81fab61316f9c9c290449984d1f1e7fee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One changed control and no extra hint; the model shows the new profile's default without a change marker.",
        "visual": "Amber marks only the profile; the model, mode, and toggles keep their normal styling and alignment."
      }
    }
  },
  {
    "id": "rebase",
    "attempt": 2,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "707cf98183b8d6e12198803573486b1354908067dc4f6bcd4d701dcbba2dd771",
    "observed": "Same evidence as attempt 1. Between the runs only Prettier reformatted the linked system design and this order's body; every code and test input is byte-identical, so the recorded outcome still applies.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-rebase.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-rebase.txt": "c704a7499ae3f5233506f83626881f4bf59640c07432894257e85e12b3c001cb",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png": "4ed4e1723bab091be8c72f9fc0391df81fab61316f9c9c290449984d1f1e7fee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One changed control and no extra hint; the model shows the new profile's default without a change marker.",
        "visual": "Amber marks only the profile; the model, mode, and toggles keep their normal styling and alignment."
      }
    },
    "resolution": "Recorded against the reformatted documents without rerunning, because no executable input changed."
  },
  {
    "id": "rebase",
    "attempt": 3,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "6ce092a37fd3619cc106d57dda091b28167997daca81fbe219702e896d40d1c9",
    "observed": "Same outcome as the earlier attempts. The step-writer pin test and its WHERE-only fixture are now declared inputs; no executable input changed since the recorded runs.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-rebase.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-rebase.txt": "c704a7499ae3f5233506f83626881f4bf59640c07432894257e85e12b3c001cb",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png": "4ed4e1723bab091be8c72f9fc0391df81fab61316f9c9c290449984d1f1e7fee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One changed control and no extra hint; the model shows the new profile's default without a change marker.",
        "visual": "Amber marks only the profile; the model, mode, and toggles keep their normal styling and alignment."
      }
    },
    "resolution": "Declared the pin test files that the handoff check found undeclared."
  },
  {
    "id": "touch",
    "attempt": 1,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "f9b25b2574c94382e9a4bef449cc81f0a40be46b0bd470007b77140d5e7d6f0d",
    "observed": "On a Pixel 5 viewport every profile menu row measures at least 44 pixels once the open animation settles, a tap selects Move QA, and the header shows 1 changed. Mode is hidden for a sessionless task in the component test. The first run measured 42.3 pixels mid-animation; the check now waits for the settled size.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-touch.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-menu-phone.png"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-touch.txt": "10dc7712d498423ed3f9088806caa0df978aba1c3d111461dc68bf0842d5ca1f",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-menu-phone.png": "5ef5927a536945cabad86bfac940bf5b01bea2e597ff95efec94c694909965a8",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png": "4a5c645ecbc56418d3a2796360243d3d304b7289fcc921f7fcfbfb77f5545c11"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column, the same controls as desktop, and a single changed marker.",
        "visual": "Rows are touch-sized with readable labels and no horizontal overflow."
      }
    }
  },
  {
    "id": "touch",
    "attempt": 2,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "707cf98183b8d6e12198803573486b1354908067dc4f6bcd4d701dcbba2dd771",
    "observed": "Same evidence as attempt 1. Between the runs only Prettier reformatted the linked system design and this order's body; every code and test input is byte-identical, so the recorded outcome still applies.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-touch.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-menu-phone.png"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-touch.txt": "10dc7712d498423ed3f9088806caa0df978aba1c3d111461dc68bf0842d5ca1f",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-menu-phone.png": "5ef5927a536945cabad86bfac940bf5b01bea2e597ff95efec94c694909965a8",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png": "4a5c645ecbc56418d3a2796360243d3d304b7289fcc921f7fcfbfb77f5545c11"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column, the same controls as desktop, and a single changed marker.",
        "visual": "Rows are touch-sized with readable labels and no horizontal overflow."
      }
    },
    "resolution": "Recorded against the reformatted documents without rerunning, because no executable input changed."
  },
  {
    "id": "touch",
    "attempt": 3,
    "revision": "0db0e26300eb plus uncommitted remediation inputs",
    "digest": "6ce092a37fd3619cc106d57dda091b28167997daca81fbe219702e896d40d1c9",
    "observed": "Same outcome as the earlier attempts. The step-writer pin test and its WHERE-only fixture are now declared inputs; no executable input changed since the recorded runs.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-touch.txt",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-menu-phone.png"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/vitest.txt": "2ee0733fc06b28899c0b6fc347d570ff1bacb786097076f4ed736ffd8b58a47a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/e2e-touch.txt": "10dc7712d498423ed3f9088806caa0df978aba1c3d111461dc68bf0842d5ca1f",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-menu-phone.png": "5ef5927a536945cabad86bfac940bf5b01bea2e597ff95efec94c694909965a8",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png": "4a5c645ecbc56418d3a2796360243d3d304b7289fcc921f7fcfbfb77f5545c11"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column, the same controls as desktop, and a single changed marker.",
        "visual": "Rows are touch-sized with readable labels and no horizontal overflow."
      }
    },
    "resolution": "Declared the pin test files that the handoff check found undeclared."
  },
  {
    "id": "transport",
    "attempt": 1,
    "revision": "29ddcc40ec7c",
    "digest": "c54cd2a54c5ed53fb9b2f000e93e31e71e996982d0e272b2d153c2b22515c32f",
    "observed": "Every field reaches the move marker unchanged, and an unknown field leaves the step and marker untouched. Every command exited 0: 5 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-r3.txt": "0de4b8be0d3b60392a60b0c9b93d8cc150a5dc093539b0ef687e70e4676dce0f"
    },
    "verdict": "pass"
  },
  {
    "id": "deferred",
    "attempt": 4,
    "revision": "29ddcc40ec7c",
    "digest": "c54cd2a54c5ed53fb9b2f000e93e31e71e996982d0e272b2d153c2b22515c32f",
    "observed": "An idle move cancels the start, a forced start launches at the destination, the launch keys and only the snapshotted move are claimed together, a claim error aborts, and a failed launch restores the marker only without a later transition. Every command exited 0: 35 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-r3.txt": "473c81788567d95844032b9c0d8133d44af9abb48b3946f64b7e1625f953f419"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "instructions",
    "attempt": 4,
    "revision": "29ddcc40ec7c",
    "digest": "c54cd2a54c5ed53fb9b2f000e93e31e71e996982d0e272b2d153c2b22515c32f",
    "observed": "The instructions are queued for the session in both cases. Every command exited 0: 3 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-r3.txt": "85d703f7f827cc644e9bc53319f76b4a2a7bd5b11e7673959d6be8594c7234cf"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "recipient",
    "attempt": 4,
    "revision": "29ddcc40ec7c",
    "digest": "c54cd2a54c5ed53fb9b2f000e93e31e71e996982d0e272b2d153c2b22515c32f",
    "observed": "Passthrough follows the routed recipient on the overlaid step, a completing entry keeps the current session, a skipped prompt needs a session, session mode needs a started session, and preflight checks every override. Every command exited 0: 24 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-r3.txt": "446f97b9b804f7cd896236e8acb576c5ff45dfefadef216dea75f7174eeb4cfb"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "preview",
    "attempt": 4,
    "revision": "29ddcc40ec7c",
    "digest": "c54cd2a54c5ed53fb9b2f000e93e31e71e996982d0e272b2d153c2b22515c32f",
    "observed": "Dispatch follows instructions, no mode is predicted for a first start, and plan mode is listed as On, Off, or unknown. Every command exited 0: 20 Go tests and subtests passed, 14 Vitest tests passed, 15 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-r3.txt": "8b614554d06cad7bedf79bc0ec7d70c5765d25a54e4593b61455d19364a735ef"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "rebase",
    "attempt": 4,
    "revision": "29ddcc40ec7c",
    "digest": "c54cd2a54c5ed53fb9b2f000e93e31e71e996982d0e272b2d153c2b22515c32f",
    "observed": "One change is counted, the model reset disappears, Move waits for the defaults, and the move sends only agent_profile_id. Every command exited 0: 15 Vitest tests passed, 18 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-r3.txt": "50e98357e0953071dce3917f5ed381f3dbad8cbb98652b6323cec56815276d50",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png": "4ed4e1723bab091be8c72f9fc0391df81fab61316f9c9c290449984d1f1e7fee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One changed control and no extra hint; the model shows the new profile's default without a change marker.",
        "visual": "Amber marks only the profile; the model, mode, and toggles keep their normal styling and alignment."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  },
  {
    "id": "touch",
    "attempt": 4,
    "revision": "29ddcc40ec7c",
    "digest": "c54cd2a54c5ed53fb9b2f000e93e31e71e996982d0e272b2d153c2b22515c32f",
    "observed": "Every menu row is at least 44 pixels tall, the tap selects the profile, and Mode is hidden without a session. Every command exited 0: 17 Vitest tests passed, 21 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-r3.txt": "1aa55d0eab70c643f83075ec24f30fabef2431f7fffc72d4ca023fa7b83b0b43",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png": "4a5c645ecbc56418d3a2796360243d3d304b7289fcc921f7fcfbfb77f5545c11"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column, the same controls as desktop, and a single changed marker.",
        "visual": "Rows are touch-sized with readable labels and no horizontal overflow."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  },
  {
    "id": "deferred",
    "attempt": 5,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "ebfd7ca21044a9c8828470e8d416d638a137ec76961f1943451a36a63321d938",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-r4.txt": "6730b9e89a6a44f8c7c92fb52e6e4dbe16fce62d95cbcc843d89910cdd8a3718"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "instructions",
    "attempt": 5,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "ebfd7ca21044a9c8828470e8d416d638a137ec76961f1943451a36a63321d938",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-r4.txt": "e0f6e03fd1211f824af7278861ad2937ecf0203705e407acecd3afe206ef88f4"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "recipient",
    "attempt": 5,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "ebfd7ca21044a9c8828470e8d416d638a137ec76961f1943451a36a63321d938",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-r4.txt": "03ab05c913e18fd135f9f0160001499b79097ca6eaf114e0d40b07354fd318ff"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "preview",
    "attempt": 5,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "ebfd7ca21044a9c8828470e8d416d638a137ec76961f1943451a36a63321d938",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-r4.txt": "6368618b24848e0a0195988f53c675d5f5b219c883b6e86711c1d221f1d488e3"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "rebase",
    "attempt": 5,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "ebfd7ca21044a9c8828470e8d416d638a137ec76961f1943451a36a63321d938",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-r4.txt"
    ],
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One changed control and no extra hint; the model shows the new profile's default without a change marker.",
        "visual": "Amber marks only the profile; the model, mode, and toggles keep their normal styling and alignment."
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-r4.txt": "8e3b307c3559e5baadd34bb8ed000f60093fff70b6d5beb8861fe6650acc2497",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png": "4ed4e1723bab091be8c72f9fc0391df81fab61316f9c9c290449984d1f1e7fee"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "touch",
    "attempt": 5,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "ebfd7ca21044a9c8828470e8d416d638a137ec76961f1943451a36a63321d938",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-r4.txt"
    ],
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column, the same controls as desktop, and a single changed marker.",
        "visual": "Rows are touch-sized with readable labels and no horizontal overflow."
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-r4.txt": "27172fea0fced68aac0b0ff489084440a12f359a466f7bfd26e16508b39646ea",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png": "4a5c645ecbc56418d3a2796360243d3d304b7289fcc921f7fcfbfb77f5545c11"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "transport",
    "attempt": 2,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "ebfd7ca21044a9c8828470e8d416d638a137ec76961f1943451a36a63321d938",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-r4.txt": "5831172194b5e79b3606a435ca54678e209dbb9bca6da92464e3a210d93dd7f4"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "deferred",
    "attempt": 6,
    "revision": "5c574d4a07",
    "digest": "b74a6e269feae13bedd3f08714f18855d158df6890d1bdc6e2f859a5f69f4916",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-merge1.txt": "b6b7092c585b0858b70b63cb5db4c1bf971a4dea82a1d0944741a90d80fb8033"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "instructions",
    "attempt": 6,
    "revision": "5c574d4a07",
    "digest": "b74a6e269feae13bedd3f08714f18855d158df6890d1bdc6e2f859a5f69f4916",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-merge1.txt": "39d44b598be768791d776fb7ddcbb5ab80f752c24954a33a4f8b334c9a4f52df"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "recipient",
    "attempt": 6,
    "revision": "5c574d4a07",
    "digest": "b74a6e269feae13bedd3f08714f18855d158df6890d1bdc6e2f859a5f69f4916",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-merge1.txt": "8219518339f98f862b4a24cfd912c7862752dcd7068c8b05bdd7e0df7363e223"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "preview",
    "attempt": 6,
    "revision": "5c574d4a07",
    "digest": "b74a6e269feae13bedd3f08714f18855d158df6890d1bdc6e2f859a5f69f4916",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-merge1.txt": "6368618b24848e0a0195988f53c675d5f5b219c883b6e86711c1d221f1d488e3"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "rebase",
    "attempt": 6,
    "revision": "5c574d4a07",
    "digest": "b74a6e269feae13bedd3f08714f18855d158df6890d1bdc6e2f859a5f69f4916",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-merge1.txt": "499e980fb81debc63c4cc294c6347734809833f17d3fc16ddcb952edbddff3d8",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png": "4ed4e1723bab091be8c72f9fc0391df81fab61316f9c9c290449984d1f1e7fee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One changed control and no extra hint; the model shows the new profile's default without a change marker.",
        "visual": "Amber marks only the profile; the model, mode, and toggles keep their normal styling and alignment."
      }
    },
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "touch",
    "attempt": 6,
    "revision": "5c574d4a07",
    "digest": "b74a6e269feae13bedd3f08714f18855d158df6890d1bdc6e2f859a5f69f4916",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-merge1.txt": "4bcc5554c8a1a67fe73adc660ed8f5ccd204ad0e09ccdca4367abaa7df0d6df8",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png": "4a5c645ecbc56418d3a2796360243d3d304b7289fcc921f7fcfbfb77f5545c11"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column, the same controls as desktop, and a single changed marker.",
        "visual": "Rows are touch-sized with readable labels and no horizontal overflow."
      }
    },
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "transport",
    "attempt": 3,
    "revision": "5c574d4a07",
    "digest": "b74a6e269feae13bedd3f08714f18855d158df6890d1bdc6e2f859a5f69f4916",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-merge1.txt": "f4f8cb228bf949a5253225dd9fc706134f106e110675c6fac41e270df40421fa"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "deferred",
    "attempt": 7,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "7631f21be5d79e31cad1a5b0fdb68cd4d510161620b18706f6250d59d70de094",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-fixup2.txt": "d5cdc8cb07e7aba574b6d477bff50df24ffeaf7d1790acf9b4020980cd436cc5"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "instructions",
    "attempt": 7,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "7631f21be5d79e31cad1a5b0fdb68cd4d510161620b18706f6250d59d70de094",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-fixup2.txt": "bcbe7b614427c0f937e422746faf2361639b13e073e7cc0aaf3af66d56561c89"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "recipient",
    "attempt": 7,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "7631f21be5d79e31cad1a5b0fdb68cd4d510161620b18706f6250d59d70de094",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-fixup2.txt": "523cc50c69d232cecffa4f12f24cf163cf89197ddf34f97f528454b43e93a9de"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "preview",
    "attempt": 7,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "7631f21be5d79e31cad1a5b0fdb68cd4d510161620b18706f6250d59d70de094",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-fixup2.txt": "3aa3bec85e19129a2c3de413b77a7df79cd3dd96838991e1b0e3980128bc0ce4"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "rebase",
    "attempt": 7,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "7631f21be5d79e31cad1a5b0fdb68cd4d510161620b18706f6250d59d70de094",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-fixup2.txt": "7e6ced70c44f94ef36937458cf7b74f006a051aedf8abd474582861e812741ec",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png": "4ed4e1723bab091be8c72f9fc0391df81fab61316f9c9c290449984d1f1e7fee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One changed control and no extra hint; the model shows the new profile's default without a change marker.",
        "visual": "Amber marks only the profile; the model, mode, and toggles keep their normal styling and alignment."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "touch",
    "attempt": 7,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "7631f21be5d79e31cad1a5b0fdb68cd4d510161620b18706f6250d59d70de094",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-fixup2.txt": "899eb8bf33633dde00b24c03d4576c5e826239474d04c225e1d9e5f6efcaf481",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png": "4a5c645ecbc56418d3a2796360243d3d304b7289fcc921f7fcfbfb77f5545c11"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column, the same controls as desktop, and a single changed marker.",
        "visual": "Rows are touch-sized with readable labels and no horizontal overflow."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "transport",
    "attempt": 4,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "7631f21be5d79e31cad1a5b0fdb68cd4d510161620b18706f6250d59d70de094",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-fixup2.txt": "9c8697fa2ebbd35d710f6e25a9df0b40a26b10a3fb711cfb6e9c79f76a0fb14e"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "deferred",
    "attempt": 8,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "17fbbc2da039ce795200629fca3e4f81215f24a68b2d3bc3f02f3c67ce3f4f91",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-deferred-fixup2-fixup3.txt": "ce65bef9b09b47670e475628bdc3d68f73c527ea2944e5da059acf8843ce07d5"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "instructions",
    "attempt": 8,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "17fbbc2da039ce795200629fca3e4f81215f24a68b2d3bc3f02f3c67ce3f4f91",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-instructions-fixup2-fixup3.txt": "2435b271d3a671e8d11b4aeb49b3b26996560f9a8ea30fd91fdd846721df9839"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "recipient",
    "attempt": 8,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "17fbbc2da039ce795200629fca3e4f81215f24a68b2d3bc3f02f3c67ce3f4f91",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-recipient-fixup2-fixup3.txt": "3dc2a85cb372aa0a6509e0b5f14466e037f3c2422c7f212e1d5c88f9776eb521"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "preview",
    "attempt": 8,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "17fbbc2da039ce795200629fca3e4f81215f24a68b2d3bc3f02f3c67ce3f4f91",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-preview-fixup2-fixup3.txt": "fa0cc9d4e7bc186aaab3902ce8ea8950618245dee97d056b2d594158e365d7ab"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "rebase",
    "attempt": 8,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "17fbbc2da039ce795200629fca3e4f81215f24a68b2d3bc3f02f3c67ce3f4f91",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-rebase-fixup2-fixup3.txt": "484ce8b98e35a477cded9aa3efde1dc3ba84a85b096a2f039ab6772a2865bf10",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png": "4ed4e1723bab091be8c72f9fc0391df81fab61316f9c9c290449984d1f1e7fee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/rebase-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One changed control and no extra hint; the model shows the new profile's default without a change marker.",
        "visual": "Amber marks only the profile; the model, mode, and toggles keep their normal styling and alignment."
      }
    },
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "touch",
    "attempt": 8,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "17fbbc2da039ce795200629fca3e4f81215f24a68b2d3bc3f02f3c67ce3f4f91",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-touch-fixup2-fixup3.txt": "3ed5cca82be2bb2d319641ffc85bf7de8b0b991af7ffb09ac09fe95e25881473",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png": "4a5c645ecbc56418d3a2796360243d3d304b7289fcc921f7fcfbfb77f5545c11"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/touch-selected-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column, the same controls as desktop, and a single changed marker.",
        "visual": "Rows are touch-sized with readable labels and no horizontal overflow."
      }
    },
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "transport",
    "attempt": 5,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "17fbbc2da039ce795200629fca3e4f81215f24a68b2d3bc3f02f3c67ce3f4f91",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/08-transport-fixup2-fixup3.txt": "f914d4ad2dd89527717fbc367be82dabe59ef37c8745b8241f2efb455294f6bb"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  }
]
```
