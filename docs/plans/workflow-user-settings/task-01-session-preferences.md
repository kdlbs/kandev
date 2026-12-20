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

Start with `TestSessionSettingsRestoreOriginalAndUserChoices` failing on the noninitial tab. Extend existing route and streaming cases. Implement write-once capture on new sessions, atomic manual-field persistence and shared runtime/preview resolution per design. Exercise initial, switched and handoff creation paths, stopped resume and live application.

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
    "apps/backend/internal/agent/runtime/lifecycle/manager_profile.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_original_snapshot_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/runtime.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/launch_retry.go",
    "apps/backend/internal/orchestrator/launch_retry_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_settings.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_test.go",
    "apps/backend/internal/orchestrator/workflow_session_config.go",
    "apps/backend/internal/orchestrator/workflow_session_config_capture.go",
    "apps/backend/internal/orchestrator/workflow_session_user_settings_restore_test.go",
    "apps/backend/internal/orchestrator/workflow_session_user_settings_test.go",
    "apps/backend/internal/task/handlers/process_handlers.go",
    "apps/backend/internal/task/handlers/process_handlers_configuration_feedback_test.go",
    "apps/backend/internal/task/handlers/process_handlers_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/service/service_runtime_config_route_test.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/service/session_user_settings_test.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/models/session_config_user_settings_test.go",
    "apps/web/components/task/model-selector-change-handlers.ts",
    "apps/web/components/task/model-selector-configuration-apply.ts",
    "apps/web/lib/api/domains/session-api.ts",
    "docs/decisions/2026-08-01-workflow-session-original-configuration.md",
    "docs/decisions/2026-12-19-workflow-user-settings.md",
    "docs/specs/tasks/system-design/workflow-step-fixed-profile-routing.md"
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
      "check": "TestWorkflowAndChatRuntimeWritesOverlapInBothCommitOrders with real guarded storage, route and streaming SessionSettings cases",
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
      "check": "TestSessionSettingsRestoreOriginalAndUserChoices and workflow_move_preview_test.go for live and stopped ACP",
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
      "check": "TestSessionSettingsRestoreOriginalAndUserChoices and workflow_move_preview_test.go table cases including no family match",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is restoring another tab’s model. Use distinct starting values and compare both sessions before and after the move. Capture named Go test output and provider calls with session IDs and field assertions. No rendered surface changes in this order.

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/workflow/models ./internal/agent/runtime/lifecycle -run 'ConfigureSession|PublishOriginalConfigOptions|OriginalConfigurationSnapshot')
(cd apps/backend && go test -trimpath -count=1 ./internal/task/models ./internal/task/service ./internal/task/repository/sqlite ./internal/orchestrator -run 'SessionSettings|RuntimeConfig|WorkflowSession|ConfigureSession|OriginalEffective|WorkflowMovePreview|WorkflowAndChatRuntimeWritesOverlap')
(cd apps/backend && go test -trimpath -count=1 ./internal/task/handlers -run TestSessionConfigurationFeedbackPickerHTTP)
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

Implemented per-session starting capture, sparse manual preferences, shared runtime and preview restoration, route-guarded workflow override writes, and model-switch option reapplication. Restore original returns to the immutable starting snapshot; Restore user settings overlays the latest manual model and options on starting fallback values; legacy sessions without a snapshot warn once and skip both restores. Live workflow setters persist only provider-confirmed target values, ignore display-only convergence catalogs, and leave stale pending-capture warnings visible after first launch. Real overlapping chat and workflow writes serialize in both commit orders, capture lookup failures leave the marker intact, rejected resume candidates keep it, and owned resume admission retires it. Starting snapshots never overlay the raw requested seed or pair a profile model with provider-default options. TDD red evidence for the model-switch bug is in `/root/.cache/kdev-control/runs/5945-workflow-user-settings/tdd-red-model-reset.log`; the focused orchestrator, task service, repository, model, lifecycle, backendapp, and handler suites pass as recorded below. New-head CI exposed session-key leakage of the launch-only seed and capture-retirement revision churn; the follow-up fix preserves cleanup-failure snapshots and transient retry identities and passes the full affected Go packages. Review renewal then found replacement-attempt adoption during retirement; the retry paths now preserve the original attempt and failure stamp, verify failed primary ownership on refresh, and fail closed when superseded, with real-SQLite replacement-race coverage passing three times and the full internal/orchestrator package green.

```json
[
  {
    "id": "ownership",
    "attempt": 1,
    "revision": "514408e3655f29abe793e8413a59651ab6b8c58c + working tree",
    "digest": "07d1205a56accc96ad0155c328bd39d1726b264fbfd93b1b19061856977efe9a",
    "observed": "Barrier-interleaved guarded workflow and chat writes pass in both commit orders: persisted overrides keep the chat model and workflow effort, manual preferences record only the chat model, starting values remain unchanged, stale route writes fail, and stale captures leave the pending marker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-task-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-task-handlers.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-workflow-models-lifecycle.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-session-settings.log": "87d4f0a8fed2f0cbc008da518faad85b5ba1fa2714d7f6666d7271c393387517",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-task-session-settings.log": "f696e51adb4c8171dabeaa85ea9e8f44418ef30b6489cdde828850f2a62e3b7a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-task-handlers.log": "49d9491b65b70ff68d89631097137a469b4509c62da1a79f653d392c20863498",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-workflow-models-lifecycle.log": "2b93fa4e9e7ee3f389cf4c1c88031a073be678fa7d81406e70fd4709499f4123"
    }
  },
  {
    "id": "reuse",
    "attempt": 1,
    "revision": "514408e3655f29abe793e8413a59651ab6b8c58c + working tree",
    "digest": "07d1205a56accc96ad0155c328bd39d1726b264fbfd93b1b19061856977efe9a",
    "observed": "A/B reuse leaves the original session metadata unchanged; stopped, restarted, and live paths apply and preview Luna/high for Restore original and Mini or latest manual choices for Restore user settings. Model switch resets now reapply target options for both restore operations, matching preview, live prompt-path state, persisted overrides, and sparse preferences.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-restore-preview.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-workflow-models-lifecycle.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/tdd-red-model-reset.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-session-settings.log": "87d4f0a8fed2f0cbc008da518faad85b5ba1fa2714d7f6666d7271c393387517",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-restore-preview.log": "137dc5b66402a6ac96c4c17f4ede3020a994de33cc87f80956ccf05772112c4a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-workflow-models-lifecycle.log": "2b93fa4e9e7ee3f389cf4c1c88031a073be678fa7d81406e70fd4709499f4123",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/tdd-red-model-reset.log": "f2dc4397cde1d7156a0d4b610ceda0971bd8b8dbb97c9a6e65116c129e92b532"
    }
  },
  {
    "id": "fallback",
    "attempt": 1,
    "revision": "514408e3655f29abe793e8413a59651ab6b8c58c + working tree",
    "digest": "07d1205a56accc96ad0155c328bd39d1726b264fbfd93b1b19061856977efe9a",
    "observed": "Fresh and equal restore cases stay silent and unchanged; legacy sessions without a snapshot emit one missing_original_snapshot warning per attempt and skip writes; unsupported live options warn once while the valid model and supported options apply; capture markers survive stale events and retire for duplicate or superseded steps.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-restore-preview.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-task-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-workflow-service-controller.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-session-settings.log": "87d4f0a8fed2f0cbc008da518faad85b5ba1fa2714d7f6666d7271c393387517",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-orchestrator-restore-preview.log": "137dc5b66402a6ac96c4c17f4ede3020a994de33cc87f80956ccf05772112c4a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-task-session-settings.log": "f696e51adb4c8171dabeaa85ea9e8f44418ef30b6489cdde828850f2a62e3b7a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/go-workflow-service-controller.log": "5021a14bdd5be888cfc5376bd09a89f85bdc8adaa7bef1f928a2b733f962d9ec"
    }
  },
  {
    "id": "ownership",
    "attempt": 2,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "b9a1500583c65c4af5f38035f5904d67fc390b8116679e733bd42b04d93a131b",
    "resolution": "Addressed review findings with pristine pre-rule snapshot handling, category-aware model preferences, confirmed-only persistence, display-only catalog handling, stale capture warnings, safer resume/capture guards, and refreshed evidence.",
    "observed": "Barrier-interleaved guarded workflow and chat writes pass in both commit orders: persisted overrides keep the chat model and workflow effort, manual preferences record only the chat model, starting values remain unchanged, stale route writes fail, and stale captures leave the pending marker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-task-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-task-handlers.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-workflow-models-lifecycle.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-session-settings.log": "88ce18f8a9488e3e6931d506191c8eb12f452a8eae375905f6d849728557eab9",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-task-session-settings.log": "0986ab23aa976c94b16d8ccb39e8dfaa1fcbc7e4d6a021c3f3203b580e37d4c4",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-task-handlers.log": "051df9df0a0b6a55fb3869c55aa40303301426b04d93cb65bdad83b701ea4c1f",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-workflow-models-lifecycle.log": "753fbfe00e0afbfaccad849ff20dcac50d0db4e13c89e684b7071f2fcbc303e4"
    }
  },
  {
    "id": "reuse",
    "attempt": 2,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "b9a1500583c65c4af5f38035f5904d67fc390b8116679e733bd42b04d93a131b",
    "resolution": "Addressed review findings with pristine pre-rule snapshot handling, category-aware model preferences, confirmed-only persistence, display-only catalog handling, stale capture warnings, safer resume/capture guards, and refreshed evidence.",
    "observed": "A/B reuse leaves the original session metadata unchanged; stopped, restarted, and live paths apply and preview Luna/high for Restore original and Mini or latest manual choices for Restore user settings. Model switch resets reapply target options for both restore operations, display-only catalogs do not reject supported options, and only provider-confirmed target fields persist, matching preview, live prompt-path state, persisted overrides, and sparse preferences.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-restore-preview.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-workflow-models-lifecycle.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/tdd-red-model-reset.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-session-settings.log": "88ce18f8a9488e3e6931d506191c8eb12f452a8eae375905f6d849728557eab9",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-restore-preview.log": "f4bbcf5f1994c8c31b42417b6fe91570b9449140f8ae468bc6d84387bf3db7dc",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-workflow-models-lifecycle.log": "753fbfe00e0afbfaccad849ff20dcac50d0db4e13c89e684b7071f2fcbc303e4",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/tdd-red-model-reset.log": "f2dc4397cde1d7156a0d4b610ceda0971bd8b8dbb97c9a6e65116c129e92b532"
    }
  },
  {
    "id": "fallback",
    "attempt": 2,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "b9a1500583c65c4af5f38035f5904d67fc390b8116679e733bd42b04d93a131b",
    "resolution": "Addressed review findings with pristine pre-rule snapshot handling, category-aware model preferences, confirmed-only persistence, display-only catalog handling, stale capture warnings, safer resume/capture guards, and refreshed evidence.",
    "observed": "Fresh and equal restore cases stay silent and unchanged; stale pending markers on later steps emit one missing_original_snapshot warning per attempt and skip writes; first-launch capture in progress stays silent; legacy sessions without a snapshot warn once; unsupported live options warn once while the valid model and supported options apply; unconfirmed setter results are excluded from persisted overrides; capture markers survive task lookup errors, stale events, and rejected resumes, then retire on capture, duplicate or superseded steps, and owned resume admission.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-restore-preview.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-task-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-workflow-service-controller.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-session-settings.log": "88ce18f8a9488e3e6931d506191c8eb12f452a8eae375905f6d849728557eab9",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-orchestrator-restore-preview.log": "f4bbcf5f1994c8c31b42417b6fe91570b9449140f8ae468bc6d84387bf3db7dc",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-task-session-settings.log": "0986ab23aa976c94b16d8ccb39e8dfaa1fcbc7e4d6a021c3f3203b580e37d4c4",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-1/go-workflow-service-controller.log": "7fb768c85e02a862b26585946992cc7d80f86aafdfbdd231241307266ec76b4f"
    }
  },
  {
    "id": "ownership",
    "attempt": 3,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "735c99cde84aaa4a2df1c6b4972bdcc7c2f6f0b46fdaf7b969692db6c436da79",
    "resolution": "Restored the public agent-runtime seam for confirmed setter results, addressed snapshot/capture/persistence findings, and refreshed backend and frontend evidence.",
    "observed": "Barrier-interleaved guarded workflow and chat writes pass in both commit orders: persisted overrides keep the chat model and workflow effort, manual preferences record only the chat model, starting values remain unchanged, stale route writes fail, and stale captures leave the pending marker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-task-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-task-handlers.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-workflow-models-lifecycle.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-session-settings.log": "3a4cf24adc6a3c217dcf17d479deb53d165047b09f3bf8d862439357a654c459",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-task-session-settings.log": "ce88b0faca9b63da0c8469fddf08def942ed6e478ae0b1a49ca7f1f1430a168a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-task-handlers.log": "892097523a65dbecc49307c32a087aa41777d9dd7d363456d5301cf558bab276",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-workflow-models-lifecycle.log": "84d76e70e89ac9dfe996bc21acb7d473adde5e615beb9b6c64c0e5b542a30adc"
    }
  },
  {
    "id": "reuse",
    "attempt": 3,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "735c99cde84aaa4a2df1c6b4972bdcc7c2f6f0b46fdaf7b969692db6c436da79",
    "resolution": "Restored the public agent-runtime seam for confirmed setter results, addressed snapshot/capture/persistence findings, and refreshed backend and frontend evidence.",
    "observed": "A/B reuse leaves the original session metadata unchanged; stopped, restarted, and live paths apply and preview Luna/high for Restore original and Mini or latest manual choices for Restore user settings. Model switch resets reapply target options for both restore operations, display-only catalogs do not reject supported options, and only provider-confirmed target fields persist, matching preview, live prompt-path state, persisted overrides, and sparse preferences.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-restore-preview.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-workflow-models-lifecycle.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/tdd-red-model-reset.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-session-settings.log": "3a4cf24adc6a3c217dcf17d479deb53d165047b09f3bf8d862439357a654c459",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-restore-preview.log": "c66f76b22a06b28965e1faae65f1fde5189568f48635e57e4ed1e340b6240c7a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-workflow-models-lifecycle.log": "84d76e70e89ac9dfe996bc21acb7d473adde5e615beb9b6c64c0e5b542a30adc",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/tdd-red-model-reset.log": "f2dc4397cde1d7156a0d4b610ceda0971bd8b8dbb97c9a6e65116c129e92b532"
    }
  },
  {
    "id": "fallback",
    "attempt": 3,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "735c99cde84aaa4a2df1c6b4972bdcc7c2f6f0b46fdaf7b969692db6c436da79",
    "resolution": "Restored the public agent-runtime seam for confirmed setter results, addressed snapshot/capture/persistence findings, and refreshed backend and frontend evidence.",
    "observed": "Fresh and equal restore cases stay silent and unchanged; stale pending markers on later steps emit one missing_original_snapshot warning per attempt and skip writes; first-launch capture in progress stays silent; legacy sessions without a snapshot warn once; unsupported live options warn once while the valid model and supported options apply; unconfirmed setter results are excluded from persisted overrides; capture markers survive task lookup errors, stale events, and rejected resumes, then retire on capture, duplicate or superseded steps, and owned resume admission.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-restore-preview.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-task-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-workflow-service-controller.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-session-settings.log": "3a4cf24adc6a3c217dcf17d479deb53d165047b09f3bf8d862439357a654c459",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-orchestrator-restore-preview.log": "c66f76b22a06b28965e1faae65f1fde5189568f48635e57e4ed1e340b6240c7a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-task-session-settings.log": "ce88b0faca9b63da0c8469fddf08def942ed6e478ae0b1a49ca7f1f1430a168a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-2/go-workflow-service-controller.log": "7fb768c85e02a862b26585946992cc7d80f86aafdfbdd231241307266ec76b4f"
    }
  },
  {
    "id": "ownership",
    "attempt": 4,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "59a3b0f550d693b84b9afadcc1e2795d4b7e23c08cb14bbfa54651734c9f702a",
    "resolution": "Fixed staticcheck selector findings in the new test wrapper and reran focused orchestrator tests with refreshed evidence.",
    "observed": "Barrier-interleaved guarded workflow and chat writes pass in both commit orders: persisted overrides keep the chat model and workflow effort, manual preferences record only the chat model, starting values remain unchanged, stale route writes fail, and stale captures leave the pending marker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-task-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-task-handlers.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-workflow-models-lifecycle.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-session-settings.log": "ae53252c990b26a79c9ec66476141387545a8d6322e32c009284a30ac5220bf6",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-task-session-settings.log": "ce88b0faca9b63da0c8469fddf08def942ed6e478ae0b1a49ca7f1f1430a168a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-task-handlers.log": "892097523a65dbecc49307c32a087aa41777d9dd7d363456d5301cf558bab276",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-workflow-models-lifecycle.log": "84d76e70e89ac9dfe996bc21acb7d473adde5e615beb9b6c64c0e5b542a30adc"
    }
  },
  {
    "id": "reuse",
    "attempt": 4,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "59a3b0f550d693b84b9afadcc1e2795d4b7e23c08cb14bbfa54651734c9f702a",
    "resolution": "Fixed staticcheck selector findings in the new test wrapper and reran focused orchestrator tests with refreshed evidence.",
    "observed": "A/B reuse leaves the original session metadata unchanged; stopped, restarted, and live paths apply and preview Luna/high for Restore original and Mini or latest manual choices for Restore user settings. Model switch resets reapply target options for both restore operations, display-only catalogs do not reject supported options, and only provider-confirmed target fields persist, matching preview, live prompt-path state, persisted overrides, and sparse preferences.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-restore-preview.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-workflow-models-lifecycle.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/tdd-red-model-reset.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-session-settings.log": "ae53252c990b26a79c9ec66476141387545a8d6322e32c009284a30ac5220bf6",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-restore-preview.log": "c66f76b22a06b28965e1faae65f1fde5189568f48635e57e4ed1e340b6240c7a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-workflow-models-lifecycle.log": "84d76e70e89ac9dfe996bc21acb7d473adde5e615beb9b6c64c0e5b542a30adc",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/tdd-red-model-reset.log": "f2dc4397cde1d7156a0d4b610ceda0971bd8b8dbb97c9a6e65116c129e92b532"
    }
  },
  {
    "id": "fallback",
    "attempt": 4,
    "revision": "892c13c15ea4b7fc268ea8b93aa453e67c237f09 + working tree",
    "digest": "59a3b0f550d693b84b9afadcc1e2795d4b7e23c08cb14bbfa54651734c9f702a",
    "resolution": "Fixed staticcheck selector findings in the new test wrapper and reran focused orchestrator tests with refreshed evidence.",
    "observed": "Fresh and equal restore cases stay silent and unchanged; stale pending markers on later steps emit one missing_original_snapshot warning per attempt and skip writes; first-launch capture in progress stays silent; legacy sessions without a snapshot warn once; unsupported live options warn once while the valid model and supported options apply; unconfirmed setter results are excluded from persisted overrides; capture markers survive task lookup errors, stale events, and rejected resumes, then retire on capture, duplicate or superseded steps, and owned resume admission.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-restore-preview.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-task-session-settings.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-workflow-service-controller.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-session-settings.log": "ae53252c990b26a79c9ec66476141387545a8d6322e32c009284a30ac5220bf6",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-orchestrator-restore-preview.log": "c66f76b22a06b28965e1faae65f1fde5189568f48635e57e4ed1e340b6240c7a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-task-session-settings.log": "ce88b0faca9b63da0c8469fddf08def942ed6e478ae0b1a49ca7f1f1430a168a",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/renewal-3/go-workflow-service-controller.log": "7fb768c85e02a862b26585946992cc7d80f86aafdfbdd231241307266ec76b4f"
    }
  },
  {
    "id": "ownership",
    "attempt": 5,
    "revision": "8837d9afa7589fa789e6504adb13bf6cf1359545 + working tree",
    "digest": "0e9e068b5ec9e04791c2e2ffe805d53ced1f677ba01a283c72288eaebd7c4f86",
    "resolution": "Fixed CI regressions from head 8837d9a: store the first-session new-task seed separately from the launch-only task key, do not mark terminal sessions for first-launch capture, make absent-key metadata removal a no-op, refresh admission/failure snapshots after retirement, and rerun full affected Go packages plus docs validation.",
    "observed": "Barrier-interleaved guarded workflow and chat writes pass in both commit orders: effective overrides keep the chat model and workflow effort, manual preferences record only the chat model, starting snapshots retain the settled new-task seed without leaking the launch-only task key, stale route writes fail, and stale captures leave the pending marker. Full affected Go packages pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r3/go-affected.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r3/go-affected.log": "c75c0dce6b8a2d5f6609a22b09ce2238634a7d85de6b4a05cfaa0a098a9799bf"
    }
  },
  {
    "id": "reuse",
    "attempt": 5,
    "revision": "8837d9afa7589fa789e6504adb13bf6cf1359545 + working tree",
    "digest": "0e9e068b5ec9e04791c2e2ffe805d53ced1f677ba01a283c72288eaebd7c4f86",
    "resolution": "Fixed CI regressions from head 8837d9a: store the first-session new-task seed separately from the launch-only task key, do not mark terminal sessions for first-launch capture, make absent-key metadata removal a no-op, refresh admission/failure snapshots after retirement, and rerun full affected Go packages plus docs validation.",
    "observed": "A/B reuse leaves the original session metadata unchanged; stopped, restarted, and live paths restore Luna/high for Restore original and Mini or latest manual choices for Restore user settings; model switches reapply target options; display-only catalogs do not reject supported options; only confirmed target fields persist; cleanup-failure metadata, transient retry identities, and terminal-session capture markers remain intact. Full affected Go packages pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r3/go-affected.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r3/go-affected.log": "c75c0dce6b8a2d5f6609a22b09ce2238634a7d85de6b4a05cfaa0a098a9799bf"
    }
  },
  {
    "id": "fallback",
    "attempt": 5,
    "revision": "8837d9afa7589fa789e6504adb13bf6cf1359545 + working tree",
    "digest": "0e9e068b5ec9e04791c2e2ffe805d53ced1f677ba01a283c72288eaebd7c4f86",
    "resolution": "Fixed CI regressions from head 8837d9a: store the first-session new-task seed separately from the launch-only task key, do not mark terminal sessions for first-launch capture, make absent-key metadata removal a no-op, refresh admission/failure snapshots after retirement, and rerun full affected Go packages plus docs validation.",
    "observed": "Fresh and equal restore cases stay silent; stale pending markers warn once and skip writes; legacy sessions without a snapshot warn once; unsupported options warn once while valid fields apply; task lookup errors, stale events, and rejected resumes preserve markers while capture, duplicate or superseded steps, owned admission, and failure paths retire them without revision churn; full affected Go packages pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r3/go-affected.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r3/go-affected.log": "c75c0dce6b8a2d5f6609a22b09ce2238634a7d85de6b4a05cfaa0a098a9799bf"
    }
  },
  {
    "id": "ownership",
    "attempt": 6,
    "revision": "35a9f8af3f32626ff64be2f197b76ef4d9f5e36c + working tree",
    "digest": "383c2cb9e761689a8538d5af895345fe44401340186a01ed793a8c52955d33fe",
    "resolution": "Fixed reviewer reproduction of replacement-attempt adoption during pending-capture retirement: preserve original attempt and failure stamp, verify failed primary ownership on refreshed rows, fail closed on supersession in handleRecordedLaunchFailure and recordSessionLaunchFailure, and added real-SQLite regression coverage for both paths.",
    "observed": "Barrier-interleaved guarded workflow and chat writes pass in both commit orders; a replacement attempt published with a non-transient failure during pending-capture retirement is rejected before retry scheduling, preserving attempt-a's attempt ID and failure stamp; targeted race coverage passes 3x and the full internal/orchestrator package passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-red-replacement-race.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-green-targeted.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-replacement-regression-count3.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-orchestrator-full.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-red-replacement-race.log": "5f57282d5c987bf1a5678dc8577d323f7f343baee389cab29de98c7e47f75a00",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-green-targeted.log": "344a54dc1d228ae1ba1ed696b3d5a220393225e393bef6b615061ea5b9aec775",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-replacement-regression-count3.log": "38cbbf15797ecfba6f6f77ba8c4b92e2d51aae4e523283af6de45bf5dfd6160e",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-orchestrator-full.log": "3357d8b6cbdc803c60f54da0d328c88a47acf0d700d0264a7cb1a7a44d185392"
    }
  },
  {
    "id": "reuse",
    "attempt": 6,
    "revision": "35a9f8af3f32626ff64be2f197b76ef4d9f5e36c + working tree",
    "digest": "383c2cb9e761689a8538d5af895345fe44401340186a01ed793a8c52955d33fe",
    "resolution": "Fixed reviewer reproduction of replacement-attempt adoption during pending-capture retirement: preserve original attempt and failure stamp, verify failed primary ownership on refreshed rows, fail closed on supersession in handleRecordedLaunchFailure and recordSessionLaunchFailure, and added real-SQLite regression coverage for both paths.",
    "observed": "A/B reuse and both restore paths retain their existing behavior; refreshed failure snapshots fail closed on replacement attempt, failure stamp, or ownership changes; targeted race coverage passes 3x and the full internal/orchestrator package passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-red-replacement-race.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-green-targeted.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-replacement-regression-count3.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-orchestrator-full.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-red-replacement-race.log": "5f57282d5c987bf1a5678dc8577d323f7f343baee389cab29de98c7e47f75a00",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-green-targeted.log": "344a54dc1d228ae1ba1ed696b3d5a220393225e393bef6b615061ea5b9aec775",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-replacement-regression-count3.log": "38cbbf15797ecfba6f6f77ba8c4b92e2d51aae4e523283af6de45bf5dfd6160e",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-orchestrator-full.log": "3357d8b6cbdc803c60f54da0d328c88a47acf0d700d0264a7cb1a7a44d185392"
    }
  },
  {
    "id": "fallback",
    "attempt": 6,
    "revision": "35a9f8af3f32626ff64be2f197b76ef4d9f5e36c + working tree",
    "digest": "383c2cb9e761689a8538d5af895345fe44401340186a01ed793a8c52955d33fe",
    "resolution": "Fixed reviewer reproduction of replacement-attempt adoption during pending-capture retirement: preserve original attempt and failure stamp, verify failed primary ownership on refreshed rows, fail closed on supersession in handleRecordedLaunchFailure and recordSessionLaunchFailure, and added real-SQLite regression coverage for both paths.",
    "observed": "Fresh, equal, legacy, and unsupported restore behavior remains unchanged; capture retirement preserves attempt/failure identity and never retries replacement attempts; targeted race coverage passes 3x and the full internal/orchestrator package passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-red-replacement-race.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-green-targeted.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-replacement-regression-count3.log",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-orchestrator-full.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-red-replacement-race.log": "5f57282d5c987bf1a5678dc8577d323f7f343baee389cab29de98c7e47f75a00",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-green-targeted.log": "344a54dc1d228ae1ba1ed696b3d5a220393225e393bef6b615061ea5b9aec775",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-replacement-regression-count3.log": "38cbbf15797ecfba6f6f77ba8c4b92e2d51aae4e523283af6de45bf5dfd6160e",
      "/root/.cache/kdev-control/runs/5945-workflow-user-settings/ci-fix-r4/go-orchestrator-full.log": "3357d8b6cbdc803c60f54da0d328c88a47acf0d700d0264a7cb1a7a44d185392"
    }
  }
]
```
