---
status: current
system: tasks
requirements:
  - REQ-TASKS-PLAN-IMPLEMENTATION-001
created: 2026-12-17
owners:
  - kandev
---

# Plan implementation system design

## Purpose and boundaries

Tasks owns the choice between a manual workflow move and an explicit agent
request. The existing workflow engine owns step entry, session selection and
startup. The same choice serves desktop, phone and passthrough chat.

## Requirement mapping

`REQ-TASKS-PLAN-IMPLEMENTATION-001` maps to workflow resolution (.1, .2, .4)
and dispatch and recovery (.1, .2, .3, .4).

## Workflow resolution

Share the ordered, unmapped step list underlying `useWorkflowStepsById` with
`useNextWorkflowStep`. Keep the stepper's display mapping separate because it
drops `auto_advance_requires_signal`. Retain the current
[Proceed visibility rules](workflow-signal-gated-manual-move-visibility.md).
Read task placement from `taskOverview.byId` with the existing
`resolveLatestTaskProjection` fallback. Match the task's workflow ID before
using active steps or a cached snapshot. Reject mismatched, failed and
placeholder snapshots. A step event can add a single step to a placeholder
without loading the rest. Use `useWorkflowStepMetadata` until complete steps
are available.
Preserve its workspace checks, shared reads, cancellation and late-result
guards. No board task fetch is needed.

Order by `sortWorkflowStepsByPosition` and locate the current step by ID.
Distinguish three outcomes for primary Implement.

- Missing task, incomplete placement or unresolved current step blocks dispatch.
  Use an existing localized workflow error on activation. Let the next render
  consume recovered metadata. Never replay a click automatically.
- In composer plan mode or on a step with `enable_plan_mode`, use the immediate
  successor when its `on_enter` includes `auto_start_agent` and excludes
  `enable_plan_mode`. A planning step remains identifiable with the panel open
  even if the session toggle is off.
- A known workflow-free task, a resolved ineligible or absent successor, or
  a plan opened outside planning uses the direct runner.

## Dispatch and recovery

Keep one primary decision in `use-plan-actions.ts`. Both `usePlanActions`
and `PlanPanelHeader` consume it. Keep the existing composer attachment guard,
busy checks and panel sent guard. The panel retains `attemptSave` and rechecks
the saved plan. Compare the initiating task, session, placement and proposed
route with the latest committed values after awaiting a save. Abort on
unmount, mismatch or save rejection. Do not send from a stale closure.

For a move, use the existing `proceed` path through `moveTask` and its localized
error handling. Only a successful move permits local plan-mode cleanup for
the initiating session. Never clear an unsent composer payload. Let workflow
events drive task placement and session focus. Never follow a move attempt
with `message.add` or `launchSession`, including on refusal or timeout.

After a confirmed move for a saved plan, reuse
`markPlanImplementationStartedBestEffort` with the initiating task and session
as the handoff source. The response need not identify the eventual agent.
Preserve [ADR 0033](../../../decisions/0033-durable-plan-implementation-start.md)
first-write semantics and existing best-effort failure reporting. A marker
failure cannot undo a move or trigger another delivery. Ordinary Proceed
remains independent of plan approval.

For direct delivery, keep `useImplementPlanRunner`, the panel's no-ref and
`clearPlanModeAfterSend: false` options, and the existing
[draft settlement policy](../../ui/system-design/session-refresh-efficiency.md).
Keep each surface's existing explicit fresh-agent menu handling separate from
the primary action. No API, permission, storage, workflow template or layout
change is required.
