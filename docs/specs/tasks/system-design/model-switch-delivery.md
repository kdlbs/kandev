---
status: current
system: tasks
requirements:
  - REQ-TASKS-PROMPT-ATTACHMENTS-001
created: 2026-12-23
owners:
  - Kandev team
---

# Message delivery across model changes

This companion to [prompt attachments](prompt-attachments.md) covers the transition
between an admitted task message and replacement agent startup. Tasks owns the
message. The executor retains authority over workload selection.

## Dispatch ownership

For AC-TASKS-PROMPT-ATTACHMENTS-001.18, carry the effective prompt and ordered
attachment descriptors together from `promptTask` through the switch helpers
and `SwitchModelWithAdmissionCallbacks`. In-place success leaves delivery with
`runPromptTurn`. Only fallback transfers delivery to startup. Preserve the
existing model and MCP guidance composition in `buildSwitchModelRequest`.
Set `LaunchAgentRequest.Attachments` and an internal model-switch input marker.
Forward both in `buildLifecycleLaunchRequest` using the existing descriptor
conversion. Keep the recorded Kubernetes `PreviousExecutionID` and all authority checks.

## Replacement startup

For a marked launch, bind the final text and a snapshot of the descriptors as
one transient input to the current launch attempt. Install it on both new and
retained executions. Select it before the ordinary resume filter in ACP startup.
Presence depends on either text or attachments. Take both from the same
snapshot, even for an empty list. Keep switch input out of replayable launch
metadata and clear stale input on replacement. Ordinary resumes stay silent.
Neither a model override nor saved execution identity authorizes dispatch.
Office wake prompts keep their separate run identity and consumption rules.

Use the existing initial prompt reservation, materialization, final admission
and dispatch callbacks. Retain the snapshot through eligible pre-dispatch startup
retries and retire only the matching snapshot on acceptance. A delayed callback
cannot clear a newer input, even with identical text. Reattachment without
initialization cannot report successful switch delivery for pending input.

## Failure and recovery

For AC-TASKS-PROMPT-ATTACHMENTS-001.5 and AC-TASKS-PROMPT-ATTACHMENTS-001.19,
return synchronous launch errors to the caller. Route asynchronous failures
through the existing initial prompt failure handler with execution and reservation
identity. The failure callback's session ID is the Kandev session ID; use the
execution's ACP session ID when the lifecycle completion event validates native
session identity. Preserve queue rollback and cancellation fences. Expose the existing
durable error for failed delivery and allow explicit resubmission. Never send
text alone after a file failure or automatically resend after uncertain acceptance.
No schema, protocol, UI, upload, or cross-restart replay changes are required.
Follow the [file-backed delivery decision](../../../decisions/2026-08-04-file-backed-prompt-attachments.md).
