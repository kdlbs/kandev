---
created: 2026-12-23
status: implemented
requirements:
  - REQ-TASKS-PROMPT-ATTACHMENTS-001
system_design:
  - ../../specs/tasks/system-design/model-switch-delivery.md
  - ../../specs/tasks/system-design/prompt-attachments.md
legacy_specs: []
---

# Preserve messages across model changes

## Overview

[Issue #6138](https://github.com/kdlbs/kandev/issues/6138) affects the handoff
from a direct or queued prompt to agent startup. One work order follows the
message through both boundaries so launch success alone cannot close the repair.
See the [delivery requirements](../../specs/tasks/requirements/prompt-attachments.md)
and [switch design](../../specs/tasks/system-design/model-switch-delivery.md).

## Scope

Repair managed agent prompt delivery across supported executors. Preserve in-place
switches, admission, cancellation, Office wakes and ordinary resume. No new UI,
provider capability, terminal transport, durable retry mechanism or cluster changes.

## Technical approach

Read-only trace at `4852921e10`. Force an in-place refusal and send `continue`
with a file. In `orchestrator/task_operations.go`, `promptTask` omits attachments
at `resolveModelSwitchAttempt` and returns before `runPromptTurn` on restart.
In `orchestrator/executor/executor_interaction.go`, `buildSwitchModelRequest`
sets only text for the message. Recorded Kubernetes identity also makes
`resumesSession()` true in `agent/runtime/lifecycle/manager_launch.go`.
Without an Office wake, `acpStartupPrompt()` returns empty even for new text.

Carry the current message through the existing launch and admission callbacks.
Use explicit transient input for replacement startup, preserving workload
identity and resume filtering. Never send a second prompt from the caller.

## Tests and end-to-end evidence

Under `apps/backend/internal/`, criterion 001.18 starts with
`orchestrator/model_switch_delivery_test.go` (`TestModelSwitchDeliveryPromptTask`)
and `orchestrator/executor/executor_kubernetes_model_switch_test.go`
(`TestSwitchModelFallbackReusesAuthoritativeKubernetesRuntime`).
Extend the latter beyond its existing workload assertions.
In `backendapp/model_switch_delivery_test.go`, exercise the real adapter through
recorded agent input with `TestModelSwitchDeliveryStartup` (.18) and read back
failed session state with `TestModelSwitchDeliveryFailure` (.5, .19).
Cover stale callbacks and no replay in `agent/runtime/lifecycle/model_switch_delivery_test.go`
with `TestModelSwitchDeliveryResume` (.18, .19). These backend checks cover both
viewports without rendered changes. Kubernetes identity is simulated.

## Work orders

- [x] [Task 01: Preserve the complete message](task-01-preserve-message.md)

## Verification results

The focused implementation selector passed for orchestrator, executor,
backendapp, and lifecycle. The two targeted SSH passthrough stop/resume E2E
cases also passed. Specification validation, specification lint, format checks
for the changed Go files, and `git diff --check` passed. The tested candidate
is based on `4852921e10` with the current working tree changes recorded in the
work order.

## Risks

A generic resume exception could resubmit old work. A text-only exception
could pair a new prompt with stale files. A launch-only assertion misses both.
