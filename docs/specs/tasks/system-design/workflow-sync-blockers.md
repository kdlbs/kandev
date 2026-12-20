---
status: draft
system: tasks
created: 2026-12-14
requirements:
  - REQ-TASKS-SYNC-BLOCKERS-001
owners:
  - kandev
---

# Workflow Sync blocker resolution

[REQ-TASKS-SYNC-BLOCKERS-001](../requirements/workflow-sync-blockers.md)
extends task workflow reconciliation for both provider adapters. Keep the
[separate sync services](../../../decisions/2026-09-15-reposync-extraction-declined.md).

## Identity and status (criterion 1)

Keep the count and deletion guard in workflow/service/sync_apply.go. For a
positive count add a reference to SyncApplyResult containing workflow ID,
source path, name and zero-based warning index. In workflowsync/service_host_binding.go
offset the index by the number of parse warnings before concatenation. Preserve
the full string array for existing clients. Ignore frozen files as today.

Store references alongside last_warnings in a default-empty JSON text column
on workflow_sync_configs using the existing SQLite and PostgreSQL schema
upgrade path. Write both in the same status update. Replace on each run and
clear together on failure or source reset. Legacy rows remain text-only until
sync. Persist no task titles or task snapshots.

After [workspace authorization](../requirements/workflow-sync-workspace-authz.md),
GetConfigForWorkspace supplies optional last_blocked_workflows on the config
returned by GET and forced sync. Resolve references against current workspace
workflows by ID and source. Fetch task ID and title in one ordered, workspace-
scoped query for those IDs using the exact CountTasksByWorkflow predicate
(archived_at IS NULL, is_ephemeral = 0 and andNotAutomationOrigin). Share that
predicate with count. Apply normal task visibility. Never substitute a board
page or name lookup. Return an empty tasks array for a resolved group. Invalid
references, unreadable data or query failure leave the original text warning
and no actions. A read failure never authorizes deletion.

## Settings and mutations (criteria 2 and 4)

Use the [settings lifetime](../../integrations/system-design/workflow-sync-settings-lifetime.md)
for reads, per-row pending state and refreshes. Pass a workflow-only renderer
to WarningsAlert keyed by validated index. Render other strings unchanged,
including all Prompt Sync warnings. Use task links by ID. Load current task
details through a hook before invoking existing actions. Reject stale source
membership, recheck after confirmation, and preserve archive permissions and
confirmation. Refresh config on success or stale state, preserving dirty
source drafts. If refresh fails after success, offer reload without resubmitting.
Show Sync now for an empty group. Only the normal sync removes a workflow.

### Conditional archive

Settings sends both `expected_workflow_id` and `expected_updated_at` on
`POST /api/v1/tasks/{id}/archive`. Preserve the timestamp returned by the
task read at RFC3339Nano precision. A missing partner, empty value or invalid
timestamp returns 400. Omitting both keeps ordinary archive behavior. A host
without the guarded handoff service returns 503 for conditional requests.

Check the root under the cascade lock, then condition the root write on the
authorized workspace, expected workflow, timestamp and active state. A stale
root returns 409 with `task_version_conflict`. Refresh the list without
archiving children or canceling their sessions. For `cascade=true` the
guarded root commits first. Its stored cascade ID identifies retries without
a preliminary metadata write that would change the expected timestamp.
Descendants retain deepest-first processing. Successful requests return 200.

## One-shot entry (criterion 3)

Reuse [Change workflow](change-workflow.md), including expected placement,
revision checks, profile choices, admission and WIP queue handling. In the
alert form default to moving without starting. Use the same entry options for
preview and submit alongside workflow_change. Send skip_step_prompt alone with
no instructions for every destination, including agentless destinations, so a
later auto-start edit cannot launch an agent. Accept that lone option for a
sessionless manual destination; only instructions and reset_context require a
recipient. Revalidate the selected step on submit and preserve idle intent when
the destination launch policy changes after the dialog opens.

The prompt flag alone cannot guarantee idle entry. Verify both OverlayStep
for existing sessions and ShouldAutoStartAgent for sessionless moves. In
event_handlers_workflow.go honor pending suppression before deferred launch,
preserving deferred intent for a later eligible entry. Carry the option through
queue promotion, consume once and retain unrelated entry effects. Guard any
independent launch path that could create a session or enqueue a run for this
entry. Reject incompatible launch intent before admission if it cannot be
preserved. Never mutate the shared step or cancel an existing run.

[Implementation plan](../../../plans/workflow-sync-blockers/plan.md)
