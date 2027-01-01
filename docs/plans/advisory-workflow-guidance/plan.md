---
created: 2026-12-29
status: implemented
requirements:
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001
system_design:
  - ../../specs/tasks/system-design/workflow-explicit-completion-signal.md
legacy_specs: []
---

# Advisory workflow guidance

## Overview

An agent deferred an explicit implementation request because the generated
Analysis prompt told it to wait. Keep the current step useful as context
while letting users request work without moving the task.

## Scope

Change generated completion guidance and its tests only. Preserve routing,
tool eligibility, custom instructions, question barriers and task history.

## Technical approach

Apply the [requirement](../../specs/tasks/requirements/workflow-explicit-completion-signal.md)
through the [shared prompt renderer](../../specs/tasks/system-design/workflow-explicit-completion-signal.md#separate-work-from-progression).
Replace the manual example from the completed workflow-and-rich-output
package for future prompts. Leave that historical record intact.

## Tests

Extend the policy matrix and exercise manual Analysis with the captured
follow-up request. Check the owner and peer signal instructions separately.

## E2E tests

No rendered surface changes. The observable contract is the generated text.
A live model's individual decision is outside the deterministic test.

## Work orders

- [x] [01. Scope workflow guidance to progression](task-01-guidance.md)

## Verification results

The focused regression reproduced the refusal wording and passed after the fix. The full sysprompt package passed.

## Risks

A broad override could displace user instructions. Limit supersession to
earlier generated progression rules.

## Open questions

None.
