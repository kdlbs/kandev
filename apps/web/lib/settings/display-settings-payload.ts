import type { UserSettingsState } from "@/lib/state/slices/settings/types";
import { isSettingsSavePending } from "@/lib/settings/settings-save-queue";

/** The fields one display-settings save carries (and the echo guard protects). */
export function buildSettingsUpdatePayload(normalized: UserSettingsState): Record<string, unknown> {
  return {
    workspace_id: normalized.workspaceId ?? "",
    workflow_filter_ids: normalized.workflowFilterIds,
    workflow_filter_id:
      normalized.workflowFilterIds.length === 1 ? normalized.workflowFilterIds[0] : "",
    repository_ids: normalized.repositoryIds,
    enable_preview_on_click: normalized.enablePreviewOnClick,
    tasks_list_show_details: normalized.tasksListShowDetails,
    kanban_hidden_step_ids: normalized.hiddenWorkflowStepIds,
    workflow_ids_with_auto_hide_empty_steps: normalized.workflowIdsWithAutoHideEmptySteps,
    kanban_sort: normalized.kanbanSort,
    kanban_priority_filter_tokens: normalized.kanbanPriorityFilterTokens,
  };
}

/** The queued payload; null until settings have loaded so defaults never overwrite stored state. */
export function buildQueuedSettingsPayload(
  settings: UserSettingsState,
): Record<string, unknown> | null {
  return settings.loaded ? buildSettingsUpdatePayload(settings) : null;
}

/**
 * While a save is pending, server-originated settings must not overwrite the
 * fields that save carries: keep the local value of each.
 */
export function keepQueuedFields(
  incoming: UserSettingsState,
  local: UserSettingsState,
): UserSettingsState {
  return {
    ...incoming,
    workspaceId: local.workspaceId,
    workflowId: local.workflowId,
    workflowFilterIds: local.workflowFilterIds,
    selectionWorkspaceId: local.selectionWorkspaceId,
    repositoryIds: local.repositoryIds,
    enablePreviewOnClick: local.enablePreviewOnClick,
    tasksListShowDetails: local.tasksListShowDetails,
    hiddenWorkflowStepIds: local.hiddenWorkflowStepIds,
    workflowIdsWithAutoHideEmptySteps: local.workflowIdsWithAutoHideEmptySteps,
    kanbanSort: local.kanbanSort,
    kanbanPriorityFilterTokens: local.kanbanPriorityFilterTokens,
  };
}

/** Server-originated settings, with the queued fields held back while a save is pending. */
export function guardPendingSave(
  incoming: UserSettingsState,
  local: UserSettingsState,
): UserSettingsState {
  return isSettingsSavePending() ? keepQueuedFields(incoming, local) : incoming;
}
