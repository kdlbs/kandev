---
id: "06-drop-set-as-original"
specification_version: 1
title: "Drop set as original and keep On/Off defaults current"
status: done
wave: 6
depends_on:
  - "05-defaults-original-and-deferred"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 06: Drop set as original and keep On/Off defaults current

## Summary

Remove the `set_as_original` move option and its checkbox so a move's model
override behaves like a chat model change. Clear an On/Off choice that a later
default change made equal to the default, so the form sends only real changes.

## Scope

- Backend: remove `set_as_original` from the entry options, overlay, and
  `StepEntryOverride`, the original snapshot merge, and the preview's
  `recipient.is_original`. Keep the lifecycle capture that records the
  profile's model when a startup override applies (AC-007.1).
- Frontend: remove the checkbox, the draft field, the payload field, the
  preview type, and its locale keys. Clear On/Off draft values that equal the
  settled default.
- Public docs drop the field.

## Exclusions

- Restoring the original on sessions other than the task's original session
  (kdlbs/kandev#5945).

## Acceptance conditions

1. `set_as_original` is no longer accepted, sent, or shown.
2. After a profile choice makes Start agent's default equal an earlier On/Off
   choice, the form shows no change for it and sends no `auto_start`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_original_model_test.go",
    "apps/backend/internal/task/handlers/task_move_entry_options_roundtrip_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/move/errors.go",
    "apps/backend/internal/workflow/move/normalization.go",
    "apps/backend/internal/workflow/move/original_overrides_test.go",
    "apps/backend/internal/workflow/move/overlay.go",
    "apps/backend/internal/workflow/move/types.go",
    "apps/web/components/task/workflow-move-step-settings-model.test.ts",
    "apps/web/components/task/workflow-move-step-settings-model.ts",
    "apps/web/lib/api/domains/kanban-api-move-overrides.test.ts",
    "apps/web/lib/api/domains/workflow-move-session-overrides.ts"
  ],
  "scenarios": [
    {
      "id": "no-set-as-original",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1"],
      "owner": "06-drop-set-as-original",
      "setup": "Move payloads that carry set_as_original",
      "action": "Decode them over JSON and HTTP and build the web payload",
      "expected": "The field is rejected as unknown and the web payload never sends it",
      "check": "TestEntryOptionsJSON_RejectsSetAsOriginal, TestHTTPMoveTaskPreviewRejectsUnknownEntryOption, and the API override vitest",
      "surfaces": []
    },
    {
      "id": "toggles",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4"],
      "owner": "06-drop-set-as-original",
      "setup": "A draft with Start agent On whose default becomes On after a profile choice",
      "action": "Reconcile the draft with the new defaults",
      "expected": "The toggle clears and no auto_start is sent",
      "check": "workflow-move-step-settings-model vitest",
      "surfaces": []
    },
    {
      "id": "original",
      "ac": ["AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1"],
      "owner": "06-drop-set-as-original",
      "setup": "A session that starts with a runtime model override",
      "action": "Record its original configuration",
      "expected": "The original holds the profile's model and options",
      "check": "TestOriginalConfigurationSnapshot_RuntimeOverrideKeepsStartingModel",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Each scenario's log and capture are kept
in `~/.cache/kdev-control/runs/one-off-step-overrides/`.

```bash
(cd apps/backend && go test -trimpath -count=1 -v ./internal/workflow/move -run 'TestEntryOptionsJSON_RejectsSetAsOriginal')
(cd apps/backend && go test -trimpath -count=1 -v ./internal/task/handlers -run 'TestHTTPMoveTaskPreviewRejectsUnknownEntryOption')
(cd apps/web && pnpm exec vitest run lib/api/domains/kanban-api-move-overrides.test.ts)
(cd apps/web && pnpm exec vitest run components/task/workflow-move-step-settings-model.test.ts)
(cd apps/backend && go test -trimpath -count=1 -v ./internal/agent/runtime/lifecycle -run 'TestOriginalConfigurationSnapshot_RuntimeOverrideKeepsStartingModel')
```

## Likely files

- `apps/backend/internal/workflow/move/{types,normalization,overlay}.go`
- `apps/backend/internal/workflow/models/models.go`
- `apps/backend/internal/orchestrator/workflow_move_set_as_original*.go`
- `apps/backend/internal/orchestrator/{workflow_session_config,event_handlers_streaming,workflow_move_preview*}.go`
- `apps/backend/internal/task/models/models.go`
- `apps/web/components/task/workflow-move-step-settings*.ts(x)`, `workflow-move-options.tsx`
- `apps/web/lib/api/domains/{workflow-move-session-overrides,workflow-move-preview-types,kanban-api}.ts`
- `apps/web/src/locales/*/task.json`

## Risks

- Clearing On/Off values from a render-driven update must converge; the
  model picker already showed a render loop when two writers disagreed.

## Results

```json
[
  {
    "id": "no-set-as-original",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "443536dc5376059db15b732a40e13dec30bc5125d12230b78f87fe86b68bee32",
    "observed": "The field is rejected as unknown and the web payload never sends it. Every command exited 0: 2 Go tests and subtests passed, 2 Vitest tests passed, 3 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original.txt": "d83afc3497f1e71fd7c08f83b130cbb7422c0e03ae62ee03ce00bbc4ba7c0b3e"
    },
    "verdict": "pass"
  },
  {
    "id": "toggles",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "443536dc5376059db15b732a40e13dec30bc5125d12230b78f87fe86b68bee32",
    "observed": "The toggle clears and no auto_start is sent. Every command exited 0: 9 Vitest tests passed, 10 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles.txt": "a2ffb08d71c60a3b6f8cab3fe9965b9513220e5c6fc952dc7ca68b195486f747"
    },
    "verdict": "pass"
  },
  {
    "id": "original",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "443536dc5376059db15b732a40e13dec30bc5125d12230b78f87fe86b68bee32",
    "observed": "The original holds the profile's model and options. Every command exited 0: 6 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original.txt": "529698ade2508437857c0e995d815a0fc8a481ae4dc5951161f5bab74f0f4bb8"
    },
    "verdict": "pass"
  },
  {
    "id": "no-set-as-original",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "66d6e1071091385d3c58b7bce6f8f17797f6017be01e30f6e72205a9559fbd7a",
    "observed": "The field is rejected as unknown and the web payload never sends it. Every command exited 0: 2 Go tests and subtests passed, 2 Vitest tests passed, 3 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-r3.txt": "45ee44f69af19ab487d45fe149c330fb6561d12614a924949b3d539a403209c8"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "toggles",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "66d6e1071091385d3c58b7bce6f8f17797f6017be01e30f6e72205a9559fbd7a",
    "observed": "The toggle clears and no auto_start is sent. Every command exited 0: 13 Vitest tests passed, 14 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-r3.txt": "b70e8307ae503464133abb3e1e1abfd278da27c2f0a61cc20538e072d9a78fe2"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "original",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "66d6e1071091385d3c58b7bce6f8f17797f6017be01e30f6e72205a9559fbd7a",
    "observed": "The original holds the profile's model and options. Every command exited 0: 6 Go tests and subtests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-r3.txt": "1240565b759b1fde42edba893a562b7bbd7d65c7fa8c7f409e458995cdf04920"
    },
    "verdict": "pass",
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c."
  },
  {
    "id": "no-set-as-original",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "6455e5d033ba2b0de8d70400d3fc438baa1624d6fc9aa563cd940316fd8865cf",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-r4.txt": "5f5939c2b323732c0ccc8928ae29f780fb45e98d88c4165af3c584fe55a39627"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "toggles",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "6455e5d033ba2b0de8d70400d3fc438baa1624d6fc9aa563cd940316fd8865cf",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-r4.txt": "5a8ff754585688fba95fe62a88d5bbee29ab1cd23430b2982637735c10d8e1a8"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "original",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "6455e5d033ba2b0de8d70400d3fc438baa1624d6fc9aa563cd940316fd8865cf",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-r4.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-r4.txt": "49e190a149ec925d0c95b4ba1a6d3305fb74d8f2601e7450172bcf89bb1154ec"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "no-set-as-original",
    "attempt": 4,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "178af54e309f9be8dfe548c7da5d7b175552c8237e75038f31524ba6c0e02eae",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-fixup2.txt": "fe95114b046a9df6a8f80b45d6c8d88ccbe043b34035d214741140643c2df2bc"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "toggles",
    "attempt": 4,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "178af54e309f9be8dfe548c7da5d7b175552c8237e75038f31524ba6c0e02eae",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-fixup2.txt": "7ae903e24eb66f7455bb3af8e25bfa58561d6ea8bb913c7f41b5b61613ccbeff"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "original",
    "attempt": 4,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "178af54e309f9be8dfe548c7da5d7b175552c8237e75038f31524ba6c0e02eae",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-fixup2.txt": "3037dc24e9eaa7c43c764153632b0e493f1a91be4a134b96f03866d8f18dcdee"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "no-set-as-original",
    "attempt": 5,
    "revision": "ce9ca82052",
    "digest": "609bd013d91ec9c6e9534b304cfbd80f3d0751e273b9cedca1173e27b84506ec",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-fixup5.txt": "6f91f36385ff751bf32fb3c41c6fb4703446aadb3b52fa00f73ee13599c70a96"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "toggles",
    "attempt": 5,
    "revision": "ce9ca82052",
    "digest": "609bd013d91ec9c6e9534b304cfbd80f3d0751e273b9cedca1173e27b84506ec",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-fixup5.txt": "68429854aabe239fb69f49f2650321b789c561a4d917f1cdf692c036a4f1e968"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "original",
    "attempt": 5,
    "revision": "ce9ca82052",
    "digest": "609bd013d91ec9c6e9534b304cfbd80f3d0751e273b9cedca1173e27b84506ec",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-fixup5.txt": "a96a374a261f66959e4e6a00e0c7a56ae689143e0aa09814b73ed08d3fb7fe09"
    },
    "verdict": "pass",
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "no-set-as-original",
    "attempt": 6,
    "revision": "49984bcabe",
    "digest": "ecbd3762f2338c8b411557533f14a5436b7d6904a95aa0c09f5de2456fe29d38",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-no-set-as-original-fixup7.txt": "6f91f36385ff751bf32fb3c41c6fb4703446aadb3b52fa00f73ee13599c70a96"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "toggles",
    "attempt": 6,
    "revision": "49984bcabe",
    "digest": "ecbd3762f2338c8b411557533f14a5436b7d6904a95aa0c09f5de2456fe29d38",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-toggles-fixup7.txt": "fe386839a92124623554939f8edfe72f86d08af19af07e3e6369386b0dda224b"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "original",
    "attempt": 6,
    "revision": "49984bcabe",
    "digest": "ecbd3762f2338c8b411557533f14a5436b7d6904a95aa0c09f5de2456fe29d38",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/06-original-fixup7.txt": "be641e0f947883bf8e07bca9676d4278a1f22bf7874d70704c70b316a61f9a88"
    },
    "verdict": "pass",
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  }
]
```
