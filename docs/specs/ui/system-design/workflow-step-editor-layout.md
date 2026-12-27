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
Show connected steps in a horizontally scrollable row. Open the selected step's panel below the row, before workflow-wide fields. Keep step selection and edits in the workflow draft.
Show start behavior, agent, resizable instructions, completion and event rules, then advanced settings. Preserve the existing responsive rule editors and workflow validation.
Use saved workflow events and destinations for transition labels.

Retain the workflow card hash route, saved source revision, and existing settings save contributor.
Preserve retry, read-only sync labels, and workflow recreation errors.

## Related contracts

- [Compact workflow list](workflow-settings-compact-list.md)
- [Settings manual save](settings-manual-save.md)
- [Workflow settings header actions](settings-header-actions.md)
- [Workflow step behavior](../../tasks/README.md)
