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
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/event_handlers_initial_prompt_dedup_test.go",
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
    "apps/backend/internal/agent/runtime/lifecycle/manager_passthrough.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_comment_files.go",
    "apps/backend/internal/agent/runtime/lifecycle/comment_attachments_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_profile.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_attachments_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_metadata_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/model_switch_delivery_test.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_mocks_test.go",
    "apps/backend/internal/orchestrator/executor/executor_start_ownership_test.go"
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
      "action": "Start fresh and retained replacements with mixed, text-only and attachment-only input. Exercise passthrough startup and ordinary resumed runtime reuse, then repeat passive resume after acceptance",
      "expected": "One complete provider request per switch or explicit reuse message, correct bytes and modes, no replay of old or accepted input",
      "check": "TestModelSwitchDeliveryStartup through backendapp, TestModelSwitchDeliveryResume, TestModelSwitchDeliveryPassthroughAdmission, TestModelSwitchDeliveryPassthroughPromptFlagAdmission, TestModelSwitchDeliveryPassthroughUsesTransientInput, TestModelSwitchDeliveryPassthroughLegacyPromptSkipsDurableAdmission, TestModelSwitchDeliveryPassthroughLegacyPromptFlagSkipsDurableAdmission, TestSSHPassthroughStartupUsesTransientAttachments, TestRetainedRuntimeReuseUsesCurrentAttachmentsOnly and TestWorkflowAutoStartAttachmentOnlyHandoffIsRecorded",
      "surfaces": []
    },
    {
      "id": "ownership",
      "ac": [
        "AC-TASKS-PROMPT-ATTACHMENTS-001.18",
        "AC-TASKS-PROMPT-ATTACHMENTS-001.19"
      ],
      "owner": "01-preserve-message",
      "setup": "Successful in-place change, paused queue drain and two fallback launches that target one retained execution",
      "action": "Send normally, cancel before admission and try to install an older callback after a replacement attempt owns the startup input",
      "expected": "One ordinary prompt without restart, zero cancelled sends, a different fallback attempt cannot bind or settle another attempt, and Office wake remains independent",
      "check": "TestModelSwitchDeliveryPromptTask, TestModelSwitchDeliveryAttemptOwnsInitialCallbacks, startup failure callback ownership and existing pause and Office tests",
      "surfaces": []
    },
    {
      "id": "failure",
      "ac": [
        "AC-TASKS-PROMPT-ATTACHMENTS-001.5",
        "AC-TASKS-PROMPT-ATTACHMENTS-001.19"
      ],
      "owner": "01-preserve-message",
      "setup": "Replacement with text, a valid claimed file and a second unreadable claimed file",
      "action": "Force materialization failure, observe terminal state and empty dispatch, restore attachment storage, then explicitly submit the complete message again",
      "expected": "No partial send or false active state, current delivery failure is durably visible, and an explicit resubmission after failed execution cleanup reaches the original persisted session once with all attachments in order",
      "check": "TestModelSwitchDeliveryFailure in backendapp using the original fixture after failed execution cleanup and storage recovery, TestModelSwitchDeliveryFailureUsesCurrentInitialPromptReservation in lifecycle, and TestModelSwitchDeliveryPromptTask",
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
Exercise a pre-dispatch retry and subsequent ordinary resume. The SSH
passthrough stop/resume E2E cases also verify that legacy metadata prompts do
not acquire an unresolved ACP delivery submission.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test(ModelSwitchDelivery|RetainedRuntimeReuseUsesCurrentAttachmentsOnly|SSHPassthroughStartupUsesTransientAttachments|SwitchModelFallback|PromptTask_.*ModelSwitch|ResumeAttempt_ModelSwitch|ResumedOfficeWake|GetTaskDescriptionFromMetadata|DispatchInitialPrompt|OfficeWakeRetained|ExistingWorkspaceStartBindsOnlyExplicitCurrentAttachments|WorkflowAutoStartAttachmentOnlyHandoffIsRecorded)' ./internal/orchestrator ./internal/orchestrator/executor ./internal/backendapp ./internal/agent/runtime/lifecycle)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project=containers e2e/tests/ssh/passthrough.spec.ts e2e/tests/ssh/mobile-passthrough.spec.ts -- --retries=0 --grep 'Stop ends the remote CLI and Resume preserves its workspace|phone input and reconnect use the same remote passthrough process'
git diff --check
```

## Files likely touched

The Scenarios inputs list exact source, fixture and test paths across lifecycle,
executor reuse, passthrough materialization and backendapp delivery.

## Dependencies

None.

## Risks

Distinct fallback attempts can share one session execution and callback slot.
Stale launch metadata can be returned by resumed startup when the current
message is not kept with that launch.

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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/prior-tdd-observations.md"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/prior-tdd-observations.md"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused.log"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log"
    ],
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
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261223-impl-a7766fed/focused-release-note.log": "2e37cbb40c4f725a0bbf63ad4e4bbf334dc5a3abe78b43e0ecbca39372fa5f47"
    },
    "verdict": "pass",
    "resolution": "Re-ran the exact selector against the updated work-order input digest."
  },
  {
    "id": "agent-input",
    "attempt": 3,
    "revision": "2a623e82-dirty",
    "digest": "17a920ba493422d452531bacee41601f073a309afc7620d67f86bd1780593dc6",
    "command": "The focused selector under Verification",
    "observed": "The combined command reached the passthrough startup regression; the assertion expected the submitted descriptor name, while claimed storage correctly supplied its authoritative filename.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-attempt-1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-attempt-1.log": "9dfa90ea946a41d5031d1e8e8313b384a612d30d43de5ca4770446e5fa751171"
    },
    "verdict": "fail",
    "resolution": "Updated the assertion to the authoritative stored filename and retained the SSH upload byte checks."
  },
  {
    "id": "ownership",
    "attempt": 3,
    "revision": "2a623e82-dirty",
    "digest": "17a920ba493422d452531bacee41601f073a309afc7620d67f86bd1780593dc6",
    "command": "The focused selector under Verification",
    "observed": "The lifecycle session guard rejected a second launch before the test reached attempt ownership, so this run did not exercise the intended overlap assertion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-attempt-1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-attempt-1.log": "9dfa90ea946a41d5031d1e8e8313b384a612d30d43de5ca4770446e5fa751171"
    },
    "verdict": "fail",
    "resolution": "Moved the regression to direct input binding and launch attempt validation while preserving the runtime ownership checks."
  },
  {
    "id": "failure",
    "attempt": 4,
    "revision": "2a623e82-dirty",
    "digest": "17a920ba493422d452531bacee41601f073a309afc7620d67f86bd1780593dc6",
    "command": "The focused selector under Verification",
    "observed": "The valid sibling reached the fake agentctl endpoint, which lacked multipart attachment materialization support; the test failed before the injected second-file read failure.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-attempt-1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-attempt-1.log": "9dfa90ea946a41d5031d1e8e8313b384a612d30d43de5ca4770446e5fa751171"
    },
    "verdict": "fail",
    "resolution": "Added materialization handling and byte capture to the managed agentctl fixture so the failure and resubmission paths are exercised end to end."
  },
  {
    "id": "restart",
    "attempt": 4,
    "revision": "2a623e82-dirty",
    "digest": "ad857968b7664e5329969d36f451c7384d0ad48e042c63b9f3ed8f16608eb288",
    "command": "The focused selector under Verification",
    "observed": "Direct and queued model-switch fallback and the authoritative Kubernetes path retained prompt text and ordered attachments; workspace-only promotion passed with and without a previous execution ID.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-passing.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-passing.log": "f921eee544e66500b0789a21efd552f3a50e3b1b777cbe557b22616aa4c23b96"
    },
    "verdict": "pass",
    "resolution": "Completed the focused combined candidate after repairing the included review regressions."
  },
  {
    "id": "agent-input",
    "attempt": 4,
    "revision": "2a623e82-dirty",
    "digest": "ad857968b7664e5329969d36f451c7384d0ad48e042c63b9f3ed8f16608eb288",
    "command": "The focused selector under Verification",
    "observed": "ACP startup, local and SSH passthrough, and ordinary retained-runtime reuse delivered the current input; passive resume and Office wake behavior passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-passing.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-passing.log": "f921eee544e66500b0789a21efd552f3a50e3b1b777cbe557b22616aa4c23b96"
    },
    "verdict": "pass",
    "resolution": "The combined focused candidate passed after correcting the stored filename expectation and exercising attachment materialization."
  },
  {
    "id": "ownership",
    "attempt": 4,
    "revision": "2a623e82-dirty",
    "digest": "ad857968b7664e5329969d36f451c7384d0ad48e042c63b9f3ed8f16608eb288",
    "command": "The focused selector under Verification",
    "observed": "Attempt-bound admission and settlement rejected stale callbacks, promotion cleared accepted transient input, cancellation remained silent, and Office wake tests passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-passing.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-passing.log": "f921eee544e66500b0789a21efd552f3a50e3b1b777cbe557b22616aa4c23b96"
    },
    "verdict": "pass",
    "resolution": "The combined focused candidate passed after moving the overlap regression past the earlier session guard."
  },
  {
    "id": "failure",
    "attempt": 5,
    "revision": "2a623e82-dirty",
    "digest": "ad857968b7664e5329969d36f451c7384d0ad48e042c63b9f3ed8f16608eb288",
    "command": "The focused selector under Verification",
    "observed": "A valid sibling was materialized before the second-file failure; no partial prompt or false active state occurred. After storage recovery, explicit resubmission materialized both byte payloads and delivered one complete prompt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-passing.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup-a7766fed/focused-passing.log": "f921eee544e66500b0789a21efd552f3a50e3b1b777cbe557b22616aa4c23b96"
    },
    "verdict": "pass",
    "resolution": "The fake agentctl fixture now accepts materialized files, and the complete failure plus resubmission scenario passed."
  },
  {
    "id": "restart",
    "attempt": 5,
    "revision": "69b9f782-dirty",
    "digest": "70c32ae027a4516bd1445605301938775f75cbe10106ad57a5692ff50e3ad0a7",
    "command": "The focused selector under Verification",
    "observed": "Direct and queued model-switch fallback, authoritative Kubernetes fallback, workspace-only promotion with and without a previous execution ID, and the in-place path passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup2-a7766fed/focused-final3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup2-a7766fed/focused-final3.log": "c9b3fffdb994df927ccfc2e19c65567381b6184ce894ba082a9e6f208ebf2c8a"
    },
    "verdict": "pass",
    "resolution": "The final integrated selector passed after callback ownership and passthrough admission repairs."
  },
  {
    "id": "agent-input",
    "attempt": 5,
    "revision": "69b9f782-dirty",
    "digest": "70c32ae027a4516bd1445605301938775f75cbe10106ad57a5692ff50e3ad0a7",
    "command": "The focused selector under Verification",
    "observed": "ACP startup, local and SSH passthrough, retained runtime reuse and passive resume passed. Passthrough stdin admission, prompt-flag admission, acceptance, refusal and write-failure callback cases passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup2-a7766fed/focused-final3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup2-a7766fed/focused-final3.log": "c9b3fffdb994df927ccfc2e19c65567381b6184ce894ba082a9e6f208ebf2c8a"
    },
    "verdict": "pass",
    "resolution": "Added actual passthrough write assertions and verified complete delivery through the final integrated selector."
  },
  {
    "id": "ownership",
    "attempt": 5,
    "revision": "69b9f782-dirty",
    "digest": "70c32ae027a4516bd1445605301938775f75cbe10106ad57a5692ff50e3ad0a7",
    "command": "The focused selector under Verification",
    "observed": "Stale startup failures cannot take successor callbacks; refused passthrough sends write no prompt bytes, accepted sends settle once, write failures invoke failure once, and Office wake and cancellation checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup2-a7766fed/focused-final3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup2-a7766fed/focused-final3.log": "c9b3fffdb994df927ccfc2e19c65567381b6184ce894ba082a9e6f208ebf2c8a"
    },
    "verdict": "pass",
    "resolution": "Keyed startup and passthrough settlement to the current input and exercised the valid owner paths."
  },
  {
    "id": "failure",
    "attempt": 6,
    "revision": "69b9f782-dirty",
    "digest": "70c32ae027a4516bd1445605301938775f75cbe10106ad57a5692ff50e3ad0a7",
    "command": "The focused selector under Verification",
    "observed": "A valid sibling was materialized before the later read failure, with no partial dispatch or false active state. After durable failure and execution cleanup, explicit resubmission on the same persisted session materialized both attachments in order and dispatched one complete message.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup2-a7766fed/focused-final3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-review-fixup2-a7766fed/focused-final3.log": "c9b3fffdb994df927ccfc2e19c65567381b6184ce894ba082a9e6f208ebf2c8a"
    },
    "verdict": "pass",
    "resolution": "Waited for failed execution cleanup, then resubmitted through the supported launch path using the original fixture and session."
  },
  {
    "id": "restart",
    "attempt": 6,
    "revision": "2dc08287-dirty",
    "digest": "05093a7b0095535cdc6d67c1053eb5b6a54fa8740367c6b8d9fb205ae946d33b",
    "command": "The integrated focused selector in the Verification section",
    "observed": "The integrated selector passed after the passthrough write-failure correction; direct and queued fallback, Kubernetes authority, promotion, and in-place cases passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.H1KVz51D.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.H1KVz51D.log": "949864c42971570d12d220140a750f748f09c5e6940d0e0192f201e666c28b41"
    },
    "verdict": "pass",
    "resolution": "Re-ran the integrated selector after the terminal passthrough write-failure correction."
  },
  {
    "id": "agent-input",
    "attempt": 6,
    "revision": "2dc08287-dirty",
    "digest": "05093a7b0095535cdc6d67c1053eb5b6a54fa8740367c6b8d9fb205ae946d33b",
    "command": "The integrated focused selector in the Verification section",
    "observed": "Current ACP, passthrough, SSH, retained-runtime, passive-resume and Office input cases passed; a fresh-start passthrough write failure records a terminal error.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.H1KVz51D.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.H1KVz51D.log": "949864c42971570d12d220140a750f748f09c5e6940d0e0192f201e666c28b41"
    },
    "verdict": "pass",
    "resolution": "Re-ran the integrated selector with the fresh-start error-state regression."
  },
  {
    "id": "ownership",
    "attempt": 6,
    "revision": "2dc08287-dirty",
    "digest": "05093a7b0095535cdc6d67c1053eb5b6a54fa8740367c6b8d9fb205ae946d33b",
    "command": "The integrated focused selector in the Verification section",
    "observed": "Passthrough refusal wrote no prompt bytes, accepted and failure callbacks settled once, and a terminal write failure published AgentFailed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.H1KVz51D.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.H1KVz51D.log": "949864c42971570d12d220140a750f748f09c5e6940d0e0192f201e666c28b41"
    },
    "verdict": "pass",
    "resolution": "Re-ran callback ownership and write-failure settlement cases on the corrected candidate."
  },
  {
    "id": "failure",
    "attempt": 7,
    "revision": "2dc08287-dirty",
    "digest": "05093a7b0095535cdc6d67c1053eb5b6a54fa8740367c6b8d9fb205ae946d33b",
    "command": "The integrated focused selector in the Verification section",
    "observed": "The partial-materialization failure, no-dispatch state, recovered storage, and explicit same-session resubmission cases passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.H1KVz51D.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.H1KVz51D.log": "949864c42971570d12d220140a750f748f09c5e6940d0e0192f201e666c28b41"
    },
    "verdict": "pass",
    "resolution": "Re-ran the full failure and recovery scenario with the integrated selector."
  },
  {
    "id": "restart",
    "attempt": 7,
    "revision": "222aa30-dirty",
    "digest": "a5fafa1120d5ad8a0ad86d495f88e8f1079ac16f10a78b5e36af8d9eeb828337",
    "command": "The integrated focused selector in the Verification section",
    "observed": "The integrated selector passed after the passthrough failure repair; model-switch fallback, Kubernetes authority, promotion and in-place delivery cases passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.JQdipCJ7.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.JQdipCJ7.log": "96f0843a71fdef38affc3f574e5be91b2ef26981919190227d96c6c799735578"
    },
    "verdict": "pass",
    "resolution": "Re-ran the complete selector after fencing terminal failure updates to the current passthrough process and launch input."
  },
  {
    "id": "agent-input",
    "attempt": 7,
    "revision": "222aa30-dirty",
    "digest": "a5fafa1120d5ad8a0ad86d495f88e8f1079ac16f10a78b5e36af8d9eeb828337",
    "command": "The integrated focused selector in the Verification section",
    "observed": "ACP startup, local and SSH passthrough, retained-runtime reuse, passive resume and Office wake cases passed; readiness timeout and passthrough write failures now settle visibly.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.JQdipCJ7.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.JQdipCJ7.log": "96f0843a71fdef38affc3f574e5be91b2ef26981919190227d96c6c799735578"
    },
    "verdict": "pass",
    "resolution": "Verified readiness timeout and write failure reporting with the complete startup and reuse selector."
  },
  {
    "id": "ownership",
    "attempt": 7,
    "revision": "222aa30-dirty",
    "digest": "a5fafa1120d5ad8a0ad86d495f88e8f1079ac16f10a78b5e36af8d9eeb828337",
    "command": "The integrated focused selector in the Verification section",
    "observed": "A late write from a replaced PTY did not fail the replacement execution; refused, accepted and failed delivery callbacks settled exactly once.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.JQdipCJ7.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.JQdipCJ7.log": "96f0843a71fdef38affc3f574e5be91b2ef26981919190227d96c6c799735578"
    },
    "verdict": "pass",
    "resolution": "Added the replacement-process late-write regression and confirmed failed delivery cannot claim replacement status."
  },
  {
    "id": "failure",
    "attempt": 8,
    "revision": "222aa30-dirty",
    "digest": "a5fafa1120d5ad8a0ad86d495f88e8f1079ac16f10a78b5e36af8d9eeb828337",
    "command": "The integrated focused selector in the Verification section",
    "observed": "The integrated materialization failure, no-partial-dispatch and same-session explicit resubmission cases passed alongside the new passthrough failure regressions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.JQdipCJ7.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/kandev-run.backend-test.JQdipCJ7.log": "96f0843a71fdef38affc3f574e5be91b2ef26981919190227d96c6c799735578"
    },
    "verdict": "pass",
    "resolution": "Re-ran the materialization and recovery scenario with the passthrough terminal-state regressions."
  },
  {
    "id": "restart",
    "attempt": 8,
    "revision": "1b0a4148-dirty",
    "digest": "fa7d515821d47b01b005edb11acb829ef7f0f7503a0dfeb3384304680138507c",
    "command": "The focused selector under Verification",
    "observed": "The selector passed for direct and queued fallback, authoritative Kubernetes fallback, workspace-only promotion, and in-place prompt dispatch.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/focused-fixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/focused-fixed.log": "ed2514ad997bea61cc5765dcaaebd9ceb85db6cef71d4345d70396203764740c"
    },
    "verdict": "pass",
    "resolution": "Re-ran the integrated selector after separating passive resume from current initial input."
  },
  {
    "id": "agent-input",
    "attempt": 8,
    "revision": "1b0a4148-dirty",
    "digest": "fa7d515821d47b01b005edb11acb829ef7f0f7503a0dfeb3384304680138507c",
    "command": "The focused selector under Verification",
    "observed": "Attachment-only reuse preserved current descriptors without stale task text; passive resume stayed empty; submitted text-only input and context continuation remained bound. The workflow attachment-only handoff assertion passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/focused-fixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/focused-fixed.log": "ed2514ad997bea61cc5765dcaaebd9ceb85db6cef71d4345d70396203764740c"
    },
    "verdict": "pass",
    "resolution": "Bound only current delivery submissions, explicit continuations, and current attachment descriptors on resumed runtimes."
  },
  {
    "id": "ownership",
    "attempt": 8,
    "revision": "1b0a4148-dirty",
    "digest": "fa7d515821d47b01b005edb11acb829ef7f0f7503a0dfeb3384304680138507c",
    "command": "The focused selector under Verification",
    "observed": "Switch-attempt callback ownership, cancellation, ordinary resume, passthrough admission and Office wake cases passed on the updated binding behavior.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/focused-fixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/focused-fixed.log": "ed2514ad997bea61cc5765dcaaebd9ceb85db6cef71d4345d70396203764740c"
    },
    "verdict": "pass",
    "resolution": "Rechecked current switch ownership together with passive resume and Office wake boundaries."
  },
  {
    "id": "failure",
    "attempt": 9,
    "revision": "1b0a4148-dirty",
    "digest": "fa7d515821d47b01b005edb11acb829ef7f0f7503a0dfeb3384304680138507c",
    "command": "The focused selector under Verification",
    "observed": "Materialization failure remained atomic and visible; the same-session resubmission path and durable error assertions passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/focused-fixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-fix-a7766fed/focused-fixed.log": "ed2514ad997bea61cc5765dcaaebd9ceb85db6cef71d4345d70396203764740c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the existing failure and resubmission behavior with the updated runtime reuse test."
  },
  {
    "id": "restart",
    "attempt": 9,
    "revision": "1b0a4148-dirty",
    "digest": "f8c7b74f13bb82b6059abdff2926010a718b85571e0e5a189803b074d27c6b1e",
    "command": "The focused selector under Verification",
    "observed": "The integrated selector passed across all four backend packages, including model-switch fallback, retained-runtime promotion and SSH passthrough startup coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/focused.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/focused.log": "e0ba2ae04e959513fe205437702c2248fecaf14cb5ba2aec7e424700f8a2e2f4"
    },
    "verdict": "pass",
    "resolution": "Revalidated direct and queued fallback, Kubernetes authority, promotion and in-place dispatch on the integrated candidate."
  },
  {
    "id": "agent-input",
    "attempt": 9,
    "revision": "1b0a4148-dirty",
    "digest": "f8c7b74f13bb82b6059abdff2926010a718b85571e0e5a189803b074d27c6b1e",
    "command": "The focused selector and targeted SSH passthrough resume E2E cases",
    "observed": "Both targeted SSH passthrough resume E2E cases passed. Metadata-backed legacy prompts skipped ACP durable admission while transient model-switch prompts kept their admission checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/focused.log",
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/passthrough-resume-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/focused.log": "e0ba2ae04e959513fe205437702c2248fecaf14cb5ba2aec7e424700f8a2e2f4",
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/passthrough-resume-e2e.log": "c72f52f64d0be1e74164fc62caef96904ee0fe4907690a14d270490b8aa60f83"
    },
    "verdict": "pass",
    "resolution": "Retained durable admission for the transient input owner and restored legacy passthrough stop/resume behavior."
  },
  {
    "id": "ownership",
    "attempt": 9,
    "revision": "1b0a4148-dirty",
    "digest": "f8c7b74f13bb82b6059abdff2926010a718b85571e0e5a189803b074d27c6b1e",
    "command": "The focused selector under Verification and targeted SSH passthrough resume E2E cases",
    "observed": "Transient model-switch callback admission and acceptance/failure ownership passed; legacy metadata startup still delivered and accepted the prompt without invoking ACP admission.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/focused.log",
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/passthrough-resume-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/focused.log": "e0ba2ae04e959513fe205437702c2248fecaf14cb5ba2aec7e424700f8a2e2f4",
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/passthrough-resume-e2e.log": "c72f52f64d0be1e74164fc62caef96904ee0fe4907690a14d270490b8aa60f83"
    },
    "verdict": "pass",
    "resolution": "Kept current switch callbacks bound to their transient input while preserving callback settlement for legacy startup."
  },
  {
    "id": "failure",
    "attempt": 10,
    "revision": "1b0a4148-dirty",
    "digest": "f8c7b74f13bb82b6059abdff2926010a718b85571e0e5a189803b074d27c6b1e",
    "command": "The focused selector under Verification and targeted SSH passthrough resume E2E cases",
    "observed": "Both passthrough stop/resume flows succeeded after the legacy path stopped persisting an unresolved ACP submission. The model-switch materialization failure and same-session resubmission checks also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/focused.log",
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/passthrough-resume-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/focused.log": "e0ba2ae04e959513fe205437702c2248fecaf14cb5ba2aec7e424700f8a2e2f4",
      "/root/.cache/kdev-control/runs/model-switch-delivery-20261224-delivery-late-fix-a7766fed/passthrough-resume-e2e.log": "c72f52f64d0be1e74164fc62caef96904ee0fe4907690a14d270490b8aa60f83"
    },
    "verdict": "pass",
    "resolution": "Rechecked failure recovery and ordinary passthrough resume on the repaired startup path."
  }
]
```
