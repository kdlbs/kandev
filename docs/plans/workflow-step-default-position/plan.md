---
created: 2026-12-26
status: complete
requirements:
  - REQ-TASKS-WORKFLOW-STEP-ORDERING-002
system_design:
  - ../../specs/tasks/system-design/workflow-step-ordering.md
legacy_specs: []
---

# Implementation Plan: Workflow Step Default Position

## Overview

`create_workflow_step_kandev` documents that an omitted position defaults to the
end, but the new step is stored at position 0.

## Root cause

The MCP handler and `controller.CreateStepRequest` decode `position` into a
plain `int`, so an omitted value and an explicit 0 are the same. The same zero
makes session-target validation reject a new step that names an existing step.

## Approach

Make the position optional and let the repository assign the end position in the
insert transaction. The external management API uses the same path instead of
the step count, which is wrong when positions have a gap.

## Out of scope

- Shifting existing steps when an explicit position is already taken.
- Settings UI changes. The UI already sends a position.

## Work orders

- [x] [Task 01: Append steps without a position](task-01-append-without-position.md)
