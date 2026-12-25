---
id: "05-defaults-original-and-deferred"
specification_version: 1
title: "Predicted defaults, set as original, deferred starts, and sessionless preflight"
status: done
wave: 5
depends_on:
  - "04-e2e-docs-and-promotion"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.6
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 05: Predicted defaults, set as original, deferred starts, and sessionless preflight

## Summary

Make every Step settings control open on the value the entry would use, add
the `set_as_original` option, keep the recorded original free of startup
overrides, carry move options into deferred starts, and preflight a forced
first start before the move commits.

Testing reversed the `set_as_original` option and its **Make this the
original model** checkbox; work order 06 removes them.

## Scope

- Backend: `set_as_original` field and validation, config key collisions,
  `plan_mode: false` clearing inherited plan mode, preview `defaults`,
  `plan_mode`, and `recipient.is_original`, the lifecycle original capture,
  the original snapshot merge, deferred-start option consumption and marker
  replacement, and the session-less preflight.
- Frontend: draft holds only changes, controls render preview defaults,
  On/Off switches, and the **Make this the original model** checkbox.
- `scripts/dev-isolated` puts `apps/backend/bin` on `PATH` for the mock agent.
- Public docs and locales for the new copy and field.

## Exclusions

- A task-level model pin.
- Offering **Make this the original model** in the chat model picker.

## Acceptance conditions

1. Each control opens on the preview default, and a move that keeps every
   default sends the same payload as before.
2. A move with `set_as_original` changes what a later `restore_original`
   restores, and a startup override never becomes the original.
3. A blocked task's deferred start applies the latest move's options once, and
   a forced first start with a failing executor check leaves the task
   unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_model_options.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_original_model_test.go",
    "apps/backend/internal/orchestrator/deferred_start_move_options.go",
    "apps/backend/internal/orchestrator/deferred_start_move_options_test.go",
    "apps/backend/internal/orchestrator/deferred_start_move_suppression_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_move_plan_mode_off_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_defaults.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_defaults_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_settings.go",
    "apps/backend/internal/orchestrator/workflow_move_recipient.go",
    "apps/backend/internal/orchestrator/workflow_move_sessionless_preflight.go",
    "apps/backend/internal/orchestrator/workflow_move_sessionless_preflight_test.go",
    "apps/backend/internal/orchestrator/workflow_move_step_overrides_test.go",
    "apps/backend/internal/orchestrator/workflow_plan_mode_step_test.go",
    "apps/backend/internal/task/handlers/move_entry_options_errors_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/task_deferred_move_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_move_marker_cas.go",
    "apps/backend/internal/task/service/service_workflow.go",
    "apps/backend/internal/task/service/service_workflow_deferred_move_marker_test.go",
    "apps/backend/internal/task/service/service_workflow_entry_options.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/move/errors.go",
    "apps/backend/internal/workflow/move/normalization.go",
    "apps/backend/internal/workflow/move/original_overrides_test.go",
    "apps/backend/internal/workflow/move/overlay.go",
    "apps/backend/internal/workflow/move/types.go",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/task/chat/plan-mode-step.test.ts",
    "apps/web/components/task/chat/plan-mode-step.ts",
    "apps/web/components/task/chat/use-chat-panel-state.ts",
    "apps/web/components/task/workflow-move-options.tsx",
    "apps/web/components/task/workflow-move-preview-footer.tsx",
    "apps/web/components/task/workflow-move-preview.tsx",
    "apps/web/components/task/workflow-move-step-settings-fields.tsx",
    "apps/web/components/task/workflow-move-step-settings-model.test.ts",
    "apps/web/components/task/workflow-move-step-settings-model.ts",
    "apps/web/components/task/workflow-move-step-settings.test.tsx",
    "apps/web/components/task/workflow-move-step-settings.tsx",
    "apps/web/e2e/tests/workflow/workflow-step-move-overrides-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-defaults.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-entry.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-helpers.ts",
    "apps/web/lib/api/domains/workflow-move-preview-types.ts",
    "apps/web/lib/api/domains/workflow-move-session-overrides.ts",
    "docs/decisions/2026-12-15-move-set-as-original-configuration.md",
    "scripts/dev-isolated"
  ],
  "scenarios": [
    {
      "id": "preflight",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4"],
      "owner": "05-defaults-original-and-deferred",
      "setup": "A sessionless task whose entry will start an agent",
      "action": "Move with each session override",
      "expected": "Executor admission and managed credentials are checked before the task changes, and errors map to validation",
      "check": "TestPreflightWorkflowStepMove_ and TestMoveEntryOptionsErrorsMapToValidation",
      "surfaces": []
    },
    {
      "id": "option-keys",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.6"],
      "owner": "05-defaults-original-and-deferred",
      "setup": "config_options whose keys collide after trimming",
      "action": "Normalize the options",
      "expected": "Normalization rejects them",
      "check": "TestNormalizeEntryOptions_RejectsConfigKeysThatCollideAfterTrimming",
      "surfaces": []
    },
    {
      "id": "plan-mode",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2"],
      "owner": "05-defaults-original-and-deferred",
      "setup": "A step without enable_plan_mode and a session with inherited plan mode",
      "action": "Move with plan_mode on and off, then open the chat",
      "expected": "Plan mode on adds planning instructions and shows in the chat input; off clears inherited plan mode",
      "check": "Orchestrator plan mode tests, plan-mode-step vitest, and the desktop entry spec plan mode test",
      "surfaces": ["desktop"]
    },
    {
      "id": "deferred",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6"],
      "owner": "05-defaults-original-and-deferred",
      "setup": "A blocked task with a start-when-unblocked request and pending moves",
      "action": "Move it, move it again, and unblock it",
      "expected": "The latest move's options apply once to the deferred start, and an idle move cancels it",
      "check": "TestDeferredStart_, the deferred marker service test, and the deferred move repository tests",
      "surfaces": []
    },
    {
      "id": "defaults",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1"
      ],
      "owner": "05-defaults-original-and-deferred",
      "setup": "A task on a step with the seeded profile and model",
      "action": "Open Step settings, choose Mock Smart, and move",
      "expected": "Controls open on predicted defaults, only the model is sent, the runtime model changes, and the original model stays",
      "check": "TestPreviewWorkflowMove_DefaultsIgnoreTheirOwnOverrides, TestOriginalConfigurationSnapshot_RuntimeOverrideKeepsStartingModel, step settings vitest, and the desktop defaults spec",
      "surfaces": ["desktop"]
    }
  ]
}
```

## Verification

Run from the repository root. Each scenario's log and capture are kept
in `~/.cache/kdev-control/runs/one-off-step-overrides/`.

```bash
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestPreflightWorkflowStepMove_')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/task/handlers -run 'TestMoveEntryOptionsErrorsMapToValidation')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/workflow/move -run 'TestNormalizeEntryOptions_RejectsConfigKeysThatCollideAfterTrimming')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestPrepareFreshTaskPrompt_PlanMode|TestProcessOnEnter_PlanModeOff|TestHandleTaskMovedNoSession_PlanModeOverrideRecordsStep|TestDispatchOnEnterActions_RecordsPlanModeStep')
(cd apps/web && pnpm exec vitest run components/task/chat/plan-mode-step.test.ts)
(cd apps/web && pnpm run e2e:run --host -- --project=chromium --retries=0 tests/workflow/workflow-step-settings-move-entry.spec.ts)
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestDeferredStart_')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/task/service -run 'TestService_MoveTaskWithOptionsReplacesMarkerWhileStartWaits')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/task/repository/sqlite -run 'DeferredMove')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestPreviewWorkflowMove_DefaultsIgnoreTheirOwnOverrides')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/agent/runtime/lifecycle -run 'TestOriginalConfigurationSnapshot_RuntimeOverrideKeepsStartingModel')
(cd apps/web && pnpm exec vitest run components/task/workflow-move-step-settings.test.tsx components/task/workflow-move-step-settings-model.test.ts)
(cd apps/web && pnpm run e2e:run --host -- --project=chromium --retries=0 tests/workflow/workflow-step-settings-move-defaults.spec.ts)
```

## Likely files

- `apps/backend/internal/workflow/move/{types,normalization,overlay}.go`
- `apps/backend/internal/workflow/models/models.go`
- `apps/backend/internal/orchestrator/workflow_move_preview*.go`
- `apps/backend/internal/orchestrator/workflow_session_config.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/task/service/service_workflow.go`
- `apps/web/components/task/workflow-move-step-settings*.ts(x)`
- `apps/web/lib/api/domains/kanban-api.ts`, `workflow-move-session-overrides.ts`

## Risks

- The startup capture is shared with start-step session rules; a wrong
  fallback model would change what existing workflows restore.
- Replacing a pending marker races with an unblock that is claiming it.

## Results

```json
[
  {
    "id": "preflight",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "15c8889dac5098c90b2ddf78332236f4af0d3a0c5ed462d2782fa07d1746db5a",
    "observed": "Executor admission and managed credentials are checked before the task changes, and errors map to validation. Every command exited 0: 10 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight.txt": "6230dd5102bd8709181316c01123c28d9e1465fad7198d680c8925f558bbfe56"
    },
    "verdict": "pass"
  },
  {
    "id": "option-keys",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "15c8889dac5098c90b2ddf78332236f4af0d3a0c5ed462d2782fa07d1746db5a",
    "observed": "Normalization rejects them. Every command exited 0: 1 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys.txt": "882564d40be8e24aaede26413a6f05d47760e27fb01aff77c38b31dd168189c1"
    },
    "verdict": "pass"
  },
  {
    "id": "plan-mode",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "15c8889dac5098c90b2ddf78332236f4af0d3a0c5ed462d2782fa07d1746db5a",
    "observed": "Plan mode on adds planning instructions and shows in the chat input; off clears inherited plan mode. Every command exited 0: 7 Go tests and subtests passed, 3 Vitest tests passed, 6 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode.txt": "9c7f5a571bd1d739f6b89bc37a7ec755455d3b5298e075ff4da9d5796fc255b8",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png": "6dd9f0e83284d841701c01ce74f3131d61ef76a76db7df410fb82d76fa9662be"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows plan mode through the existing Plan badge, composer state, and Plan panel; no new control.",
        "visual": "Plan mode badge and composer state match a step that enables plan mode; the Plan panel's loading text briefly overlaps its intro, an existing loading state."
      }
    }
  },
  {
    "id": "deferred",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "15c8889dac5098c90b2ddf78332236f4af0d3a0c5ed462d2782fa07d1746db5a",
    "observed": "The latest move's options apply once to the deferred start, and an idle move cancels it. Every command exited 0: 16 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred.txt": "d9be2c3099f99144f3272e7f115fc3c6535eb43f9aa395c44bde857f058af4ec"
    },
    "verdict": "pass"
  },
  {
    "id": "defaults",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "15c8889dac5098c90b2ddf78332236f4af0d3a0c5ed462d2782fa07d1746db5a",
    "observed": "Controls open on predicted defaults, only the model is sent, the runtime model changes, and the original model stays. Every command exited 0: 7 Go tests and subtests passed, 26 Vitest tests passed, 30 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults.txt": "b4c51b34ce25230d50bf40887dfa61f7499488dd50a5b3c9ae01c1c05a4e132f",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png": "7d9edc7bcd50d6e7292b54d09f53bf54b99bd465047b1804524b92a2d357bc20"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Controls open on the predicted values with no change count.",
        "visual": "Profile, mode, and toggles show predicted values; the model picker was still loading its options when captured."
      }
    }
  },
  {
    "id": "preflight",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "b79c8d1bafcd96e62d63bad1c2318bc76ea0c6d07c4e7d160efaa85ab33acc9e",
    "observed": "Executor admission and managed credentials are checked before the task changes, and errors map to validation. Every command exited 0: 10 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-r3.txt": "4763e1824ab7447959b816f25a45005d3e88e02ded8c06f0275042282296c0de"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "option-keys",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "b79c8d1bafcd96e62d63bad1c2318bc76ea0c6d07c4e7d160efaa85ab33acc9e",
    "observed": "Normalization rejects them. Every command exited 0: 1 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-r3.txt": "750e248c96d9b20e64f326b6e927b222b2b20213c408dca7fa8f3adb444ae5c8"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "plan-mode",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "b79c8d1bafcd96e62d63bad1c2318bc76ea0c6d07c4e7d160efaa85ab33acc9e",
    "observed": "Plan mode on adds planning instructions and shows in the chat input; off clears inherited plan mode. Every command exited 0: 7 Go tests and subtests passed, 3 Vitest tests passed, 6 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-r3.txt": "dc75edc1f6506832a91280c6bb7a77377d5969ba1bd33681917ffe679f34b989",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png": "6dd9f0e83284d841701c01ce74f3131d61ef76a76db7df410fb82d76fa9662be"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows plan mode through the existing Plan badge, composer state, and Plan panel; no new control.",
        "visual": "Plan mode badge and composer state match a step that enables plan mode; the Plan panel's loading text briefly overlaps its intro, an existing loading state."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  },
  {
    "id": "deferred",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "b79c8d1bafcd96e62d63bad1c2318bc76ea0c6d07c4e7d160efaa85ab33acc9e",
    "observed": "The latest move's options apply once to the deferred start, and an idle move cancels it. Every command exited 0: 16 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-r3.txt": "aa5515b411dfbb50ac3b47a78a38fa5ae400d0eabfe0b284927271f831ba6b87"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "defaults",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "b79c8d1bafcd96e62d63bad1c2318bc76ea0c6d07c4e7d160efaa85ab33acc9e",
    "observed": "Controls open on predicted defaults, only the model is sent, the runtime model changes, and the original model stays. Every command exited 0: 7 Go tests and subtests passed, 30 Vitest tests passed, 34 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-r3.txt": "b9e0a18d4b8849dec5c9f1477d5a1a522a12b1818bf5c8c1cd09c4be332902e4",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png": "7d9edc7bcd50d6e7292b54d09f53bf54b99bd465047b1804524b92a2d357bc20"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Controls open on the predicted values with no change count.",
        "visual": "Profile, mode, and toggles show predicted values; the model picker was still loading its options when captured."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  },
  {
    "id": "preflight",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "e0145142c36bc8590fda996bd61b5082874e896562b95ac94621bd82832821cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-r4.txt": "af1de002e651a69bded1bc7d4c5e03eb3a704fbbfe3401e69a78b3e914894921"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "option-keys",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "e0145142c36bc8590fda996bd61b5082874e896562b95ac94621bd82832821cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-r4.txt": "22d22754899074103c88c58526c7bf0f3bc37d51e1a9f7d126c22efbeb6e2860"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "plan-mode",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "e0145142c36bc8590fda996bd61b5082874e896562b95ac94621bd82832821cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-r4.txt"
    ],
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows plan mode through the existing Plan badge, composer state, and Plan panel; no new control.",
        "visual": "Plan mode badge and composer state match a step that enables plan mode; the Plan panel's loading text briefly overlaps its intro, an existing loading state."
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-r4.txt": "6e011bd57de8f09ab854661ffefe81bba9731bcb1f501adb62014f7d80ba5772",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png": "6dd9f0e83284d841701c01ce74f3131d61ef76a76db7df410fb82d76fa9662be"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "deferred",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "e0145142c36bc8590fda996bd61b5082874e896562b95ac94621bd82832821cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-r4.txt": "2742dac67fde5922c46648ab3fbe1b9c5788ace001fbb6ebadad309720f4d70f"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "defaults",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "e0145142c36bc8590fda996bd61b5082874e896562b95ac94621bd82832821cd",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-r4.txt"
    ],
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Controls open on the predicted values with no change count.",
        "visual": "Profile, mode, and toggles show predicted values; the model picker was still loading its options when captured."
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-r4.txt": "5fe6a4ea9723c85d6cb6560310d52c68ef1d4e7c186b2f4d9687da19cd4a7ea5",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png": "7d9edc7bcd50d6e7292b54d09f53bf54b99bd465047b1804524b92a2d357bc20"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "preflight",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "17ede093f8015f9dc5e41daf4dc01819770d80c2f0dcf3d2caf703b7e136d9e1",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-merge1.txt": "ddb394905987298ac82ca71e00092864bec209dc607a58059458536543137318"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "option-keys",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "17ede093f8015f9dc5e41daf4dc01819770d80c2f0dcf3d2caf703b7e136d9e1",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-merge1.txt": "d11cb87d1f760e6fed5f59f1d7d8846704e3317ebf6fd118fae7294eddebbbae"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "plan-mode",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "17ede093f8015f9dc5e41daf4dc01819770d80c2f0dcf3d2caf703b7e136d9e1",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-merge1.txt": "4f88beb0a0e79183bfb66750e0d8170215b768257ab13798eaa947b18d28bb6e",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png": "6dd9f0e83284d841701c01ce74f3131d61ef76a76db7df410fb82d76fa9662be"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows plan mode through the existing Plan badge, composer state, and Plan panel; no new control.",
        "visual": "Plan mode badge and composer state match a step that enables plan mode; the Plan panel's loading text briefly overlaps its intro, an existing loading state."
      }
    },
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "deferred",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "17ede093f8015f9dc5e41daf4dc01819770d80c2f0dcf3d2caf703b7e136d9e1",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-merge1.txt": "69f05b7eb1bdbec764d0f332bdcbb0d94f3d3ff55a266c885cbecb4bdb2afe7d"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "defaults",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "17ede093f8015f9dc5e41daf4dc01819770d80c2f0dcf3d2caf703b7e136d9e1",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-merge1.txt": "be6cc3df08074b978b80774cb033448c51a1bc9e2214ebec6fa4a84338058642",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png": "7d9edc7bcd50d6e7292b54d09f53bf54b99bd465047b1804524b92a2d357bc20"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Controls open on the predicted values with no change count.",
        "visual": "Profile, mode, and toggles show predicted values; the model picker was still loading its options when captured."
      }
    },
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "preflight",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "170e6825e1cf3776fbc92557bbe68647752da3a709dec1af53b356d183c0824c",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-fixup2.txt": "d782a501e738e63bc7ea3d74d2ca03937aacf05f2c8a83f129c29cace0eb9437"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "option-keys",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "170e6825e1cf3776fbc92557bbe68647752da3a709dec1af53b356d183c0824c",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-fixup2.txt": "22d22754899074103c88c58526c7bf0f3bc37d51e1a9f7d126c22efbeb6e2860"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "plan-mode",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "170e6825e1cf3776fbc92557bbe68647752da3a709dec1af53b356d183c0824c",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-fixup2.txt": "250e854a75ea64aae6d0701869a3dc6e2abab11c46334100d4094c36771d7665",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png": "6dd9f0e83284d841701c01ce74f3131d61ef76a76db7df410fb82d76fa9662be"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows plan mode through the existing Plan badge, composer state, and Plan panel; no new control.",
        "visual": "Plan mode badge and composer state match a step that enables plan mode; the Plan panel's loading text briefly overlaps its intro, an existing loading state."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "deferred",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "170e6825e1cf3776fbc92557bbe68647752da3a709dec1af53b356d183c0824c",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-fixup2.txt": "ab5372c2eb7e903842468ba06d2b5cbe493445a8a751d86d98c6d5831964bc5b"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "defaults",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "170e6825e1cf3776fbc92557bbe68647752da3a709dec1af53b356d183c0824c",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-fixup2.txt": "404e1ccd6cc3dbc93f61cc46ad4b36b788297281b3bd2a04b6de285c3cefd624",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png": "7d9edc7bcd50d6e7292b54d09f53bf54b99bd465047b1804524b92a2d357bc20"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Controls open on the predicted values with no change count.",
        "visual": "Profile, mode, and toggles show predicted values; the model picker was still loading its options when captured."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "preflight",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "c3c55ea7f1b2c0b59ac897dbb56e9f454fc55a3cf9e7a162e8170e9c33e8a636",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-fixup2-fixup3.txt": "9c5ce94bcc042530d4d5909ef996fa6c169b1a24cd40dad07b951519529109f8"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "option-keys",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "c3c55ea7f1b2c0b59ac897dbb56e9f454fc55a3cf9e7a162e8170e9c33e8a636",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-fixup2-fixup3.txt": "22d22754899074103c88c58526c7bf0f3bc37d51e1a9f7d126c22efbeb6e2860"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "plan-mode",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "c3c55ea7f1b2c0b59ac897dbb56e9f454fc55a3cf9e7a162e8170e9c33e8a636",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-fixup2-fixup3.txt": "485af228d9c32cd3587afac135ca60b7e86d109625ec3aa3d55b6b8cace67eb6",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png": "6dd9f0e83284d841701c01ce74f3131d61ef76a76db7df410fb82d76fa9662be"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows plan mode through the existing Plan badge, composer state, and Plan panel; no new control.",
        "visual": "Plan mode badge and composer state match a step that enables plan mode; the Plan panel's loading text briefly overlaps its intro, an existing loading state."
      }
    },
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "deferred",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "c3c55ea7f1b2c0b59ac897dbb56e9f454fc55a3cf9e7a162e8170e9c33e8a636",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-fixup2-fixup3.txt": "7429a5ec5a04106bb07f35cbf3ef2f2c4b0cd4b6e9a5e45a6d8cb65bb8196e74"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "defaults",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "c3c55ea7f1b2c0b59ac897dbb56e9f454fc55a3cf9e7a162e8170e9c33e8a636",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-fixup2-fixup3.txt": "8c0d758745d9f23306f552a3e8329627ab4d4747b9a1036222b5b98f2a414015",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png": "7d9edc7bcd50d6e7292b54d09f53bf54b99bd465047b1804524b92a2d357bc20"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Controls open on the predicted values with no change count.",
        "visual": "Profile, mode, and toggles show predicted values; the model picker was still loading its options when captured."
      }
    },
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "preflight",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "537f94e97a9267673e18c45199af54cdc3cf4323421e02a230a293d62149d742",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-fixup5.txt": "6d5d1a036654107589f2fe6fd291135fb50236d9742ba09f18c18ba0a380818d"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "option-keys",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "537f94e97a9267673e18c45199af54cdc3cf4323421e02a230a293d62149d742",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-fixup5.txt": "22d22754899074103c88c58526c7bf0f3bc37d51e1a9f7d126c22efbeb6e2860"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "plan-mode",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "537f94e97a9267673e18c45199af54cdc3cf4323421e02a230a293d62149d742",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-fixup5.txt": "96ee2dfa8277ba58ab62598d055ed6df7dbcc75e852564353231767a341f67b3",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png": "6dd9f0e83284d841701c01ce74f3131d61ef76a76db7df410fb82d76fa9662be"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows plan mode through the existing Plan badge, composer state, and Plan panel; no new control.",
        "visual": "Plan mode badge and composer state match a step that enables plan mode; the Plan panel's loading text briefly overlaps its intro, an existing loading state."
      }
    },
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "deferred",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "537f94e97a9267673e18c45199af54cdc3cf4323421e02a230a293d62149d742",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-fixup5.txt": "bc5d6f2c7f6b02f7e2b7a353b4b5fd7c024d3a218c088ba45cb456aa3406ac78"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "defaults",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "537f94e97a9267673e18c45199af54cdc3cf4323421e02a230a293d62149d742",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-fixup5.txt": "af90d87521e4828ab30f2b62c38cc93548a9baba852a17b44e6adb4222996aa7",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png": "7d9edc7bcd50d6e7292b54d09f53bf54b99bd465047b1804524b92a2d357bc20"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Controls open on the predicted values with no change count.",
        "visual": "Profile, mode, and toggles show predicted values; the model picker was still loading its options when captured."
      }
    },
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "preflight",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "22441e5e83fb757295357c0317fd04bb507442d58bcf5b810d2914f749ea4926",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-preflight-fixup7.txt": "f2b0dde0b6a80f4d19ac2e2ec5f0ca1fe035573ec0f232556458d556069c842c"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "option-keys",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "22441e5e83fb757295357c0317fd04bb507442d58bcf5b810d2914f749ea4926",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-option-keys-fixup7.txt": "d11cb87d1f760e6fed5f59f1d7d8846704e3317ebf6fd118fae7294eddebbbae"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "plan-mode",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "22441e5e83fb757295357c0317fd04bb507442d58bcf5b810d2914f749ea4926",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-plan-mode-fixup7.txt": "b3340b15cfff1ce1d689656e5a63652e0a94314ff6745434407dfe5e246a3db1",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png": "6dd9f0e83284d841701c01ce74f3131d61ef76a76db7df410fb82d76fa9662be"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/plan-mode-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows plan mode through the existing Plan badge, composer state, and Plan panel; no new control.",
        "visual": "Plan mode badge and composer state match a step that enables plan mode; the Plan panel's loading text briefly overlaps its intro, an existing loading state."
      }
    },
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "deferred",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "22441e5e83fb757295357c0317fd04bb507442d58bcf5b810d2914f749ea4926",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-deferred-fixup7.txt": "8af7513afb504550483d27315ab77ad26122208c799f62d4793288a6db78be84"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "defaults",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "22441e5e83fb757295357c0317fd04bb507442d58bcf5b810d2914f749ea4926",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/05-defaults-fixup7.txt": "4747873fa9cb27b0f51092a0be1676e2977219892223de93704661be04493cc5",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png": "7d9edc7bcd50d6e7292b54d09f53bf54b99bd465047b1804524b92a2d357bc20"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/defaults-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Controls open on the predicted values with no change count.",
        "visual": "Profile, mode, and toggles show predicted values; the model picker was still loading its options when captured."
      }
    },
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  }
]
```
