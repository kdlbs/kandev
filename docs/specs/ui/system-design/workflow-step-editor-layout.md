---
status: current
system: ui
requirements:
  - REQ-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001
---

# Workflow settings layout

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001` | [Workflow list](#workflow-list) and [Step editing](#step-editing) |

## Workflow list

Keep `WorkspaceWorkflowsClient`, `WorkflowList`, and `WorkflowCard` as the workflow list and draft boundaries.
The compact row continues to open the existing workflow card. The card keeps sync, read-only, and unsaved state.
Use Add workflow as the page action. Move global import and export into its secondary menu.
Keep sync status visible when it affects editing and expose the existing sync controls.
Use the regular Tasks route with the owning workspace and its `workflow` query for View tasks.

## Step editing

`WorkflowPipelineEditor` owns the selected step and existing step order.
`WorkflowCard` places the step editor above the workflow-wide fields.
Keep `PipelineArea` as the overview and use `StepConfigPanel` for the selected step's controls.
At wide widths, show connected step cards in a dotted work area and place the selected step's panel below it. Both use the full width of the workflow card's content area. The connectors show step order. Inside the panel, show the step name, agent, instructions, then transitions.
Keep transitions in one column when the inspector content area is narrow so the selected values remain readable.
Keep advanced step behaviors reachable. Show validation summary and active field errors when advanced fields need attention.
Use the saved workflow event names and destinations as the source for transition labels.

On phones and narrow tablets, show a vertical list and open the step in a full-height settings surface.
The existing settings route owns one draft and the same Save and Discard actions in both layouts.
Back closes the step surface and restores its list position and focus.
Keep the selected step valid across reorder, refresh, viewport changes, and workflow navigation.
If the selected step disappears, return to its workflow and focus the nearest available step or Add step.

Retain the workflow card hash route, saved source revision, and existing settings save contributor.
Preserve retry, read-only sync labels, and workflow recreation errors.
When the layout branch changes, move focus into the equivalent active control or step entry.

## Related contracts

- [Compact workflow list](workflow-settings-compact-list.md)
- [Settings manual save](settings-manual-save.md)
- [Workflow settings header actions](settings-header-actions.md)
- [Workflow step behavior](../../tasks/README.md)
