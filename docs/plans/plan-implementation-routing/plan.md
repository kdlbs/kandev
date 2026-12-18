---
created: 2026-12-17
status: implemented
requirements:
  - REQ-TASKS-PLAN-IMPLEMENTATION-001
system_design:
  - ../../specs/tasks/system-design/plan-implementation.md
legacy_specs: []
---

# Implementation plan for workflow-aware plan approval

## Overview

Make primary Implement use the task's next work step from either surface.
One work order covers the shared lookup and both callers so they cannot
ship with different routing rules. See the [requirement](../../specs/tasks/requirements/plan-implementation.md)
and [design](../../specs/tasks/system-design/plan-implementation.md).

## Scope and evidence

On July 10, 2026, `3cb965d0fd` added direct panel dispatch and `78d1339413`
routed eligible chat clicks through Proceed. On October 11, `add376a2af`
replaced full task-page snapshots with narrower metadata for the stepper.
The chat action still relied on board steps. Temporary component checks
using Plan & Build reproduced a direct message from the panel and from chat
with only step metadata. Chat with a loaded board requested the correct move.
These are reproducible conditions. The original click was not captured.

## Technical approach

Under `apps/web/hooks/domains/kanban/`, share raw steps from
`use-workflow-steps-by-id.ts` with `useNextWorkflowStep` in
`use-plan-actions.ts`. Preserve signal flags. Reuse the primary decision in
`apps/web/components/task/task-plan-panel-header.tsx` after guarded save.
Keep workflow moves and direct runner calls mutually exclusive. Preserve
explicit menu actions and ordinary Proceed. Update the Implement guidance in
`docs/public/tasks-and-workflows.md`. Exclude backend, template and layout changes.

## ASCII UI preview

UI-01 Desktop and UI-02 Phone, planning step, primary action (.1 to .3).
Each entry below is an alternative path for the same task.

```text
UI-01 Desktop
Plan panel header   [Implement v] [Download] [Revisions]
Chat toolbar        [Implement v]

UI-02 Phone
Plan view header    [Implement v] [Download] [Revisions]
Chat context        [Plan]        [Implement v]

Both
Before defect fix   Plan -> direct message -> still Plan
After success       Plan -> Implementation    [Implement disabled] in saved plan
Missing steps       Plan + workflow error     retry after steps load
Move refused        Plan + refusal reason     [Implement v] remains available
```

Preserve the existing controls, order and localized feedback. Labels and
spacing are illustrative. Use the existing phone Plan view and sticky
`PhonePlanRow` with More on overflow. Keep the editor as the scroll owner,
the header accessible and touch targets unobstructed. No new layout.

## Tests

The `usePlanActions` suite in `apps/web/hooks/domains/kanban/use-plan-actions.test.ts`
covers “routes primary Implement using only task workflow metadata” (.1, .2)
and “uses direct delivery for %s” (.4). The adjacent
`use-workflow-step-metadata-demand.test.tsx` covers stale responses and workspace changes.

In `apps/web/components/task/task-plan-panel-header.test.tsx`, the suite
“PlanPanelHeader Implement routes through the guarded save entry point”
covers “proceeds to implement once the guarded save succeeds” (.1, .3).
The separate “abandons a changed %s during save” cases cover destination
changes, session switches and unmounts (.3). “waits for workflow data before
accepting a panel retry” covers unresolved steps (.2).

## E2E tests

Under `apps/web/e2e/tests/task/`, extend `plan-toolbar-implement.spec.ts`
(chromium) and `mobile-plan-toolbar-implement.spec.ts` (mobile-chrome) with
“moves from Plan to Implementation” for panel and chat (.1, .3).
Exercise refusal and retry on desktop and phone (.3). Keep existing direct
delivery and fresh-agent controls (.4). Deferred metadata coverage (.2)
belongs at the component boundary where the selected board is controlled.

## Work orders

- [x] [Task 01. Route primary Implement through the task workflow](task-01-route-implement.md)

## Verification results

All five scenarios passed again on December 18, 2026 after the review fix for partial workflow snapshots. The checks covered 169 web
tests and 11 browser cases, including recovery from a refused move and
saved plan state after reload. See the [commands](task-01-route-implement.md#verification)
and [results](task-01-route-implement.md#results).

## Risks

A prompt can look like success while the task stays on Plan. Assert persisted
placement and the absence of duplicate sends. The existing marker is best
effort and can fail independently of a successful workflow move.
