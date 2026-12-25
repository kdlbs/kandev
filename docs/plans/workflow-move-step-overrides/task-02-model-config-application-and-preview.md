---
id: "02-model-config-application-and-preview"
specification_version: 1
title: "Model and agent option application, and preview prediction"
status: done
wave: 2
depends_on:
  - "01-entry-options-contract-and-overlay"
finishes_after: []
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

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/deferred_start_move_options.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_defaults.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_defaults_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_overrides_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_settings.go",
    "apps/backend/internal/orchestrator/workflow_move_preview_switch_dispatch_test.go",
    "apps/backend/internal/orchestrator/workflow_move_recipient.go",
    "apps/backend/internal/orchestrator/workflow_move_recipient_passthrough_test.go",
    "apps/backend/internal/orchestrator/workflow_move_session_config_test.go",
    "apps/backend/internal/orchestrator/workflow_move_sessionless_preflight.go",
    "apps/backend/internal/orchestrator/workflow_session_config.go",
    "apps/backend/internal/task/handlers/task_move_entry_options_roundtrip_test.go",
    "apps/backend/internal/task/service/service_workflow.go",
    "apps/backend/internal/task/service/service_workflow_entry_options.go",
    "apps/backend/internal/task/service/service_workflow_step_overrides_recipient_test.go",
    "apps/backend/internal/task/service/service_workflow_step_overrides_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/move/errors.go",
    "apps/backend/internal/workflow/move/normalization.go",
    "apps/backend/internal/workflow/move/overlay.go",
    "apps/backend/internal/workflow/move/session_overrides_test.go",
    "apps/backend/internal/workflow/move/types.go"
  ],
  "scenarios": [
    {
      "id": "session-config",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.2",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.3",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.4"
      ],
      "owner": "02-model-config-application-and-preview",
      "setup": "A recipient session with and without a step configure_session rule",
      "action": "Move with model and config_options overrides, including a value the agent rejects",
      "expected": "The override replaces the step rule, applies before the entry prompt, stays as a runtime override, and a rejected value warns without rolling back",
      "check": "TestProcessOnEnter_MoveModelOverride, TestApplyWorkflowSessionConfigBeforeLaunchForStep_UsesMoveOverride, and TestOverlayStep_ModelOverrideReplacesConfigureSession",
      "surfaces": []
    },
    {
      "id": "recipient-preview",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3"
      ],
      "owner": "02-model-config-application-and-preview",
      "setup": "Passthrough and routed recipients, and preview requests with overrides",
      "action": "Validate session overrides and build the move preview",
      "expected": "Passthrough recipients reject model, options, and mode; the preview projects the overridden profile, model source, plan mode, and dispatch",
      "check": "Service recipient tests, orchestrator preview and passthrough tests, and the HTTP preview round trip",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Each scenario's log and capture are kept
in `~/.cache/kdev-control/runs/one-off-step-overrides/`.

```bash
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestProcessOnEnter_MoveModelOverride|TestApplyWorkflowSessionConfigBeforeLaunchForStep_UsesMoveOverride')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/workflow/move -run 'TestOverlayStep_ModelOverrideReplacesConfigureSession')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/task/service -run 'TestService_MoveTaskStepOverrides_(RejectsSessionConfigForPassthroughProfile|PassthroughFollowsRoutedRecipient|SessionModeNeedsAnExistingSession)')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/orchestrator -run 'TestPreviewWorkflowMove_|TestMoveRecipientPassthrough|TestBuildWorkflowMovePreview|TestPreviewDefaults_')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/task/handlers -run 'TestHTTPMoveTaskPreviewCarriesSessionOverrides')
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

```json
[
  {
    "id": "session-config",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "0551716519f423e15f6f8e4d0a132b9684d6b3ac96a731d50d94336433ba9e08",
    "observed": "The override replaces the step rule, applies before the entry prompt, stays as a runtime override, and a rejected value warns without rolling back. Every command exited 0: 5 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config.txt": "4fedcbfd17275278da8e4a956cdf83b98158821d3ad50e08d07d1f2a87a2440a"
    },
    "verdict": "pass"
  },
  {
    "id": "recipient-preview",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "0551716519f423e15f6f8e4d0a132b9684d6b3ac96a731d50d94336433ba9e08",
    "observed": "Passthrough recipients reject model, options, and mode; the preview projects the overridden profile, model source, plan mode, and dispatch. Every command exited 0: 40 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview.txt": "fad587d2b7632630864426c9794229136ea76de1ab49e3d48824cb056aefddf0"
    },
    "verdict": "pass"
  },
  {
    "id": "session-config",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "2aee0f13cc75bf9726a5f41c1860d6ea9032a3cc5d944f8d02e38ceeb83f4416",
    "observed": "The override replaces the step rule, applies before the entry prompt, stays as a runtime override, and a rejected value warns without rolling back. Every command exited 0: 5 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-r3.txt": "8d321851a6b060f64fcee644993bf49b201ce66597ff37b9a463090e4edbe659"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "recipient-preview",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "2aee0f13cc75bf9726a5f41c1860d6ea9032a3cc5d944f8d02e38ceeb83f4416",
    "observed": "Passthrough recipients reject model, options, and mode; the preview projects the overridden profile, model source, plan mode, and dispatch. Every command exited 0: 43 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-r3.txt": "de056ac870e353528253a9cbfa86dd6701d6d5e46a2ab2337282ac7d0c05fcb9"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "session-config",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "27cc4253bb769173c580ddaa314dc1bdc0a4f0b27530bf5bf7bcb3e8141e4286",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-r4.txt": "487ca1c4977e73ddf440433ed47824241367aabe6c4d9587da7eecb33e4a4d1b"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "recipient-preview",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "27cc4253bb769173c580ddaa314dc1bdc0a4f0b27530bf5bf7bcb3e8141e4286",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-r4.txt": "53a4a927957379c56806ea295b0f54ebc8d9d56ae5f5ab7d7232c91cd272327a"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "session-config",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "d8483a8194d2c8df8b13a0bcf063c922b0fb4057e5dd1b25fc352b1b406a6e89",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-merge1.txt": "f64c5d25b86401a81d9381cff93c1057a6fe7ad46ef1812757fefb3979fff07c"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "recipient-preview",
    "attempt": 4,
    "revision": "5c574d4a07",
    "digest": "d8483a8194d2c8df8b13a0bcf063c922b0fb4057e5dd1b25fc352b1b406a6e89",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after merging upstream main and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-merge1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-merge1.txt": "2ab2d4ba6dc00d7e26f702ff1802e233e66d2d812d47240c05082b82271e871d"
    },
    "verdict": "pass",
    "resolution": "Merging upstream main changed declared inputs of this work order (orchestrator service.go and task_operations.go, and the task locale catalogs). Every recorded check of this scenario was rerun on the merged tree. The merge changed no rendered move UI, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "session-config",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "6abcddcfba797ee87b55d338abca5fe121c041e5370500bb7413ec7977c6db58",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-fixup2.txt": "3c752802fc6fc53204db98b4544b11751748445ee48fc93dcc885fa49d10327f"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "recipient-preview",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "6abcddcfba797ee87b55d338abca5fe121c041e5370500bb7413ec7977c6db58",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-fixup2.txt": "87ec7744dcd93f81eee182befc1eb1f0ad75b605f52bbd8f7c87b554d83ea525"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "session-config",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "6c71dd7b1dd7be1f59462aad9b648bd26298ba50fa0343708544de405b568442",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-fixup2-fixup3.txt": "ab57661046ee0e01e69130903e2b22079765370cb751d203edd56e539ed065d2"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "recipient-preview",
    "attempt": 6,
    "revision": "0305543bbd plus the CodeRabbit fixes",
    "digest": "6c71dd7b1dd7be1f59462aad9b648bd26298ba50fa0343708544de405b568442",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the CodeRabbit fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-fixup2-fixup3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-fixup2-fixup3.txt": "d85a9fac0e23c4808bfe9cf1ec91ca99a488a040dd17ea06264b06750a1ebbd0"
    },
    "verdict": "pass",
    "resolution": "CodeRabbit review fixes changed declared inputs: a failed claim of an idle move's deferred start now keeps the move marker, and a profile lookup storage error keeps its cause instead of reporting the profile unavailable. Both have new regression tests inside this scenario's commands. Every recorded check of this scenario was rerun on the fixed tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "session-config",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "8b3eb7cc2fe51833b937e3008d6f87107eb16b533c2d81ae64ab17ed3b22c6eb",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-fixup5.txt": "dcc26a5e9353a5ab695f2316793507bee144c503b3c09eee2473edb44723d6b7"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "recipient-preview",
    "attempt": 7,
    "revision": "ce9ca82052",
    "digest": "8b3eb7cc2fe51833b937e3008d6f87107eb16b533c2d81ae64ab17ed3b22c6eb",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-fixup5.txt": "5a18a453f853292db5d54bd89b6f8161f6dad0b943fdda06406d1e0e4c859fa8"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "session-config",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "19ee322bab619481f448880e71f2410fa7ed41aae455bd7e7ef153023613fa6d",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-session-config-fixup7.txt": "dffdc6a03f0db9f6c8f45d02e337de65c624c8115b58307ac3e5bef33ad0382d"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "recipient-preview",
    "attempt": 8,
    "revision": "49984bcabe",
    "digest": "19ee322bab619481f448880e71f2410fa7ed41aae455bd7e7ef153023613fa6d",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/02-recipient-preview-fixup7.txt": "0287631861a19e0b950d3373ce64b6125d403ec2f2cc833d647db9f71f3f21f4"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  }
]
```
