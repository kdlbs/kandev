---
status: active
system: tasks
created: 2026-12-17
owners:
  - kandev
---

# Plan implementation requirements

## Overview

When a user approves a plan, the task's workflow determines who starts work.
Tasks owns both workflow placement and delivery of the plan to an agent.

## Requirements

### REQ-TASKS-PLAN-IMPLEMENTATION-001: Start implementation from a plan

An eligible destination is the immediately following step in workflow order
when it starts an agent automatically and does not enable plan mode. Its title
and the selected board do not determine eligibility.

#### Acceptance criteria

- **AC-TASKS-PLAN-IMPLEMENTATION-001.1:** On a planning step with an eligible
  destination, the primary **Implement** action in chat and in the Plan panel
  shall move the task there once on desktop and phone. The workflow shall own
  agent startup. The action shall send no separate implementation instruction
  or independent session launch. Reloading shall show the committed step.
- **AC-TASKS-PLAN-IMPLEMENTATION-001.2:** When the task belongs to another
  workflow, both actions shall use that workflow even if its board has never
  opened. While placement or the current step is unresolved, an attempt shall
  leave the task and draft intact, give visible feedback and start no work.
  After the correct steps arrive the user shall be able to retry. Late details
  for a previous workflow shall have no effect.
- **AC-TASKS-PLAN-IMPLEMENTATION-001.3:** The Plan panel shall save outstanding
  edits before dispatch. A failed save, a changed destination during save or
  a rejected move shall leave implementation unmarked, preserve the plan for
  retry and start no alternate delivery. A rejected move shall show its error.
  After successful handoff of a saved plan, the panel shall retain its existing
  sent indication across reload. A workflow move shall preserve unsent chat text.
- **AC-TASKS-PLAN-IMPLEMENTATION-001.4:** For a resolved plan with no eligible
  successor, primary Implement shall keep direct session delivery. This includes
  a final step, a manual next step, another planning step and tasks without a
  workflow. Opening a saved plan outside planning shall not newly advance the
  task. Existing [attachment readiness](prompt-attachments.md) and
  [composer draft protection](../../ui/requirements/session-refresh-efficiency.md)
  continue to apply.

## Out of scope

Fresh-agent menu behavior, typed instructions, workflow definitions, automatic
completion rules and session selection policies remain unchanged.

## Implementation plan

[Plan implementation routing](../../../plans/plan-implementation-routing/plan.md)
