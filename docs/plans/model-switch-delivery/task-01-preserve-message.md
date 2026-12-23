---
id: "01-preserve-message"
specification_version: 1
title: "Preserve the complete message across a model change"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-PROMPT-ATTACHMENTS-001
system_design:
  - ../../specs/tasks/system-design/model-switch-delivery.md
  - ../../specs/tasks/system-design/prompt-attachments.md
acceptance_criteria:
  - AC-TASKS-PROMPT-ATTACHMENTS-001.5
  - AC-TASKS-PROMPT-ATTACHMENTS-001.18
  - AC-TASKS-PROMPT-ATTACHMENTS-001.19
---

# Task 01: Preserve the complete message

## Summary

Keep one delivery owner when a model change restarts an agent. Verify the
selected agent receives the submitted message and observe errors after launch.

## In scope

1. Start with the queued pause fixture and authoritative Kubernetes test.
   Capture the request after a refused in-place switch. Demonstrate missing
   descriptors and independently demonstrate empty resumed startup text.
2. Pass the prompt and descriptors together through the service and executor.
   Preserve text-only callers, guidance composition and final admission.
   Forward the explicit switch marker through the launch adapter.
3. Bind the input on creation and retained execution refresh. Use the same
   snapshot for text and files through initialization and startup retry.
   Retire it on matching dispatch. Exercise cancellation and failure through
   existing handlers, including the case where startup skips initialization.

## Out of scope

No new upload flow, automatic replay after a backend crash, queue policy,
Office scheduling, terminal capabilities or presentation changes.

## Acceptance

- Fallback dispatches the complete direct or drained message once on fresh
  and reused workloads. In-place success dispatches once through the regular path.
- Ordinary resume stays silent. Old callbacks and cancelled attempts cannot
  deliver or consume a successor message.
- Failed preparation sends nothing, settles visibly and allows resubmission.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6153.json",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/task_operations_model_switch_cancellation_test.go",
    "apps/backend/internal/orchestrator/task_operations_resumed_turn_cancellation_test.go",
    "apps/backend/internal/orchestrator/model_switch_delivery_test.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_builtin_mcp_test.go",
    "apps/backend/internal/orchestrator/executor/executor_interaction.go",
    "apps/backend/internal/orchestrator/executor/executor_kubernetes_model_switch_test.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/adapters_managed_go_cache_test.go",
    "apps/backend/internal/backendapp/adapters_test.go",
    "apps/backend/internal/backendapp/model_switch_delivery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_startup.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_profile.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_attachments_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_metadata_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/model_switch_delivery_test.go"
  ],
  "scenarios": [
    {
      "id": "restart",
      "ac": [
        "AC-TASKS-PROMPT-ATTACHMENTS-001.18"
      ],
      "owner": "01-preserve-message",
      "setup": "Running session with an old description and a provider refusing in-place change",
      "action": "Send continue with a PNG and path resource, then repeat with queued input and recorded Kubernetes execution",
      "expected": "One replacement launch carries the new text and ordered descriptors with recorded authority intact",
      "check": "TestModelSwitchDeliveryPromptTask and TestSwitchModelFallbackReusesAuthoritativeKubernetesRuntime",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "agent-input",
      "ac": [
        "AC-TASKS-PROMPT-ATTACHMENTS-001.18"
      ],
      "owner": "01-preserve-message",
      "setup": "Real launch conversion and ACP startup with a recording agentctl endpoint and claimed files",
      "action": "Start fresh and retained replacements with mixed, text-only and attachment-only input. Repeat ordinary resume after acceptance",
      "expected": "One complete provider request per switch, correct bytes and modes, no replay of old or accepted input",
      "check": "TestModelSwitchDeliveryStartup through backendapp, TestModelSwitchDeliveryResume and TestModelSwitchDeliveryCannotReattachWithoutDispatch in lifecycle",
      "surfaces": []
    },
    {
      "id": "ownership",
      "ac": [
        "AC-TASKS-PROMPT-ATTACHMENTS-001.18",
        "AC-TASKS-PROMPT-ATTACHMENTS-001.19"
      ],
      "owner": "01-preserve-message",
      "setup": "Successful in-place change, paused queue drain and two successive launch generations with identical text",
      "action": "Send normally, cancel before admission and run the older callback after replacement",
      "expected": "One ordinary prompt without restart, zero cancelled sends, newer input survives and Office wake remains independent",
      "check": "TestModelSwitchDeliveryPromptTask, TestModelSwitchDeliveryResume and existing pause and Office tests",
      "surfaces": []
    },
    {
      "id": "failure",
      "ac": [
        "AC-TASKS-PROMPT-ATTACHMENTS-001.5",
        "AC-TASKS-PROMPT-ATTACHMENTS-001.19"
      ],
      "owner": "01-preserve-message",
      "setup": "Replacement with text and one unreadable claimed file",
      "action": "Force materialization failure, observe terminal state, restore file and explicitly resubmit",
      "expected": "No partial send, current delivery failure is durably visible, and a later explicit submission can use the normal prompt path",
      "check": "TestModelSwitchDeliveryFailure in backendapp, TestModelSwitchDeliveryFailureUsesCurrentInitialPromptReservation in lifecycle, and TestModelSwitchDeliveryPromptTask",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the focused selector from the repository root before and after the fix.
Record the first failures separately. The highest risk is a successful launch
with zero agent requests on Kubernetes. Carry recorded execution identity
through real startup and wait for asynchronous dispatch or terminal failure.
Capture call counts, model, text, file contents, order, modes, callback identity
and persisted error state. Use deterministic barriers for stale callbacks.
Exercise a pre-dispatch retry and subsequent ordinary resume. No browser or
live cluster is required for these nonvisual dispatch boundaries.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test(ModelSwitchDelivery|SwitchModelFallback|PromptTask_.*ModelSwitch|ResumeAttempt_ModelSwitch|ResumedOfficeWake|GetTaskDescriptionFromMetadata|DispatchInitialPrompt|OfficeWakeRetained)' ./internal/orchestrator ./internal/orchestrator/executor ./internal/backendapp ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched

The Scenarios inputs list exact source, fixture and test paths. Add the three
`model_switch_delivery_test.go` files for the service, adapter and runtime.

## Dependencies

None.

## Risks

Clearing by text equality could consume a later identical message. Reading
attachments independently from retained metadata could replay a prior file.

## Parallelism

Sequential.

## Inputs

Use the linked designs, the existing queued model-switch cancellation fixture,
the Kubernetes authority fixture and Office wake dispatch tests.

## Results

```json
[
  {
    "id": "restart",
    "attempt": 1,
    "revision": "4852921e10 (prior-session dirty candidate; exact tree identity not retained)",
    "digest": "not recorded in the prior session",
    "observed": "The direct and queued regression cases reached the replacement launch request with no attachment descriptors, though both expected two ordered descriptors. The prior-session record is a summary; raw stdout was not retained.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/prior-tdd-observations.md"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/prior-tdd-observations.md": "7a82a89a3d077e4aec440d5622f69e8e3597074f26a73f27173b8149d49e6f33"
    },
    "verdict": "fail"
  },
  {
    "id": "restart",
    "attempt": 2,
    "revision": "4852921e10-dirty",
    "digest": "7aedbeb24324d7f98d94ef2cc075ea4aa7a60c50a127ea8b90e80030f1962328",
    "command": "The focused selector under Verification",
    "observed": "Direct and queued fallback plus authoritative Kubernetes fallback retained the complete input. The in-place path dispatched once through the regular prompt path. All four package results passed.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log": "e910e387aaaf66251763f75ed23598c2bddcfd0513a4ae00265cb581ead211ff"
    },
    "verdict": "pass",
    "resolution": "Threaded ordered attachments through model-switch fallback startup and added a one-dispatch in-place regression."
  },
  {
    "id": "agent-input",
    "attempt": 1,
    "revision": "4852921e10-dirty",
    "digest": "7aedbeb24324d7f98d94ef2cc075ea4aa7a60c50a127ea8b90e80030f1962328",
    "command": "The focused selector under Verification",
    "observed": "Real lifecycle adapter startup delivered text with ordered attachments, text only, and attachment only. Lifecycle checks passed for ordinary resume silence, retained pre-dispatch input, and fail-closed reattachment.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log": "e910e387aaaf66251763f75ed23598c2bddcfd0513a4ae00265cb581ead211ff"
    },
    "verdict": "pass"
  },
  {
    "id": "ownership",
    "attempt": 1,
    "revision": "4852921e10-dirty",
    "digest": "7aedbeb24324d7f98d94ef2cc075ea4aa7a60c50a127ea8b90e80030f1962328",
    "command": "The focused selector under Verification",
    "observed": "Current and stale acceptance callbacks, identical text on a successor message, queued cancellation, in-place delivery, ordinary resume, and Office wake dispatch checks passed.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log": "e910e387aaaf66251763f75ed23598c2bddcfd0513a4ae00265cb581ead211ff"
    },
    "verdict": "pass"
  },
  {
    "id": "failure",
    "attempt": 1,
    "revision": "4852921e10 (prior-session dirty candidate; exact tree identity not retained)",
    "digest": "not recorded in the prior session",
    "observed": "The asynchronous initial-prompt failure carried the Kandev session ID into lifecycle event validation, which compares the provider ACP session ID. The prior-session record is a summary; raw stdout was not retained.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/prior-tdd-observations.md"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/prior-tdd-observations.md": "7a82a89a3d077e4aec440d5622f69e8e3597074f26a73f27173b8149d49e6f33"
    },
    "verdict": "fail"
  },
  {
    "id": "failure",
    "attempt": 2,
    "revision": "4852921e10-dirty",
    "digest": "7aedbeb24324d7f98d94ef2cc075ea4aa7a60c50a127ea8b90e80030f1962328",
    "command": "The focused selector under Verification",
    "observed": "The failure callback settled against the current prompt reservation and provider session identity. Backendapp read back the durable LastAgentError and confirmed no partial prompt reached agentctl. The affected package result passed.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log": "e910e387aaaf66251763f75ed23598c2bddcfd0513a4ae00265cb581ead211ff"
    },
    "verdict": "pass",
    "resolution": "Validated the callback against the Kandev execution session and emitted lifecycle completion with the provider ACP session ID."
  },
  {
    "id": "restart",
    "attempt": 3,
    "revision": "0a8657a308-dirty",
    "digest": "a2e65509fe2ca4d34196895841ba29efb9fa6bb33d5170f7abae2bf277afe0d1",
    "command": "The focused selector under Verification",
    "observed": "The final focused selector passed for direct and queued fallback, Kubernetes fallback, and the in-place path after adding the PR release highlight to the declared inputs.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log": "2e37cbb40c4f725a0bbf63ad4e4bbf334dc5a3abe78b43e0ecbca39372fa5f47"
    },
    "verdict": "pass",
    "resolution": "Re-ran the exact selector against the updated work-order input digest."
  },
  {
    "id": "agent-input",
    "attempt": 2,
    "revision": "0a8657a308-dirty",
    "digest": "a2e65509fe2ca4d34196895841ba29efb9fa6bb33d5170f7abae2bf277afe0d1",
    "command": "The focused selector under Verification",
    "observed": "Mixed text and ordered attachments, text-only and attachment-only startup passed through the real lifecycle adapter; ordinary resume and reattachment protections passed.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log": "2e37cbb40c4f725a0bbf63ad4e4bbf334dc5a3abe78b43e0ecbca39372fa5f47"
    },
    "verdict": "pass",
    "resolution": "Re-ran the exact selector after updating the declared input set."
  },
  {
    "id": "ownership",
    "attempt": 2,
    "revision": "0a8657a308-dirty",
    "digest": "a2e65509fe2ca4d34196895841ba29efb9fa6bb33d5170f7abae2bf277afe0d1",
    "command": "The focused selector under Verification",
    "observed": "Stale acceptance callbacks, successor input ownership, in-place delivery, cancellation, ordinary resume, and Office wake checks passed.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log": "2e37cbb40c4f725a0bbf63ad4e4bbf334dc5a3abe78b43e0ecbca39372fa5f47"
    },
    "verdict": "pass",
    "resolution": "Re-ran the exact selector after updating the declared input set."
  },
  {
    "id": "failure",
    "attempt": 3,
    "revision": "0a8657a308-dirty",
    "digest": "a2e65509fe2ca4d34196895841ba29efb9fa6bb33d5170f7abae2bf277afe0d1",
    "command": "The focused selector under Verification",
    "observed": "The current failure reservation settled with the provider ACP identity. No partial prompt reached agentctl, and durable LastAgentError readback passed.",
    "evidence": ["/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log": "2e37cbb40c4f725a0bbf63ad4e4bbf334dc5a3abe78b43e0ecbca39372fa5f47"
    },
    "verdict": "pass",
    "resolution": "Re-ran the exact selector against the updated work-order input digest."
  }
]
```
