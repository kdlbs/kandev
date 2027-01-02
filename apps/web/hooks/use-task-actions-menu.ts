"use client";

import { useCallback, useEffect, useRef } from "react";
import type { KanbanPresentation } from "@/components/kanban-card";
import type { KanbanCardMoveTargets } from "@/components/kanban-card-menu-items";
import type { WorkflowStep } from "@/components/kanban-card";
import { useTaskActionsMenuMoveTargets } from "@/hooks/use-task-actions-menu-move-targets";
import { useTaskWorkflowMove } from "@/hooks/use-task-workflow-move";
import {
  useTaskMenuDialogState,
  useTaskMenuEditDialogState,
} from "@/hooks/use-task-menu-dialog-state";
import { useDetachTask } from "@/hooks/use-detach-task";
import { useUpdateTaskPriority } from "@/hooks/use-update-task-priority";
import { useTaskPluginLinkActions } from "@/components/task/task-session-sidebar-link-actions";
import { useKanbanExternalLinkAvailability } from "@/components/kanban-external-link-availability";
import { usePluginRegistry } from "@/lib/plugins/registry";
import type { PluginTaskMenuContext } from "@/lib/plugins/types";
import type { TaskPriority, TaskState } from "@/lib/types/http";
import { buildTaskActionsMenuEntries } from "@/lib/kanban/task-actions-menu-entries";
import { requestTaskWorkspaceMove } from "@/lib/kanban/task-workspace-move-request";
import { useAppStoreApi } from "@/components/state-provider";
import type { DeleteTaskParams } from "@/lib/api/domains/kanban-api";
import { useUnarchiveTask } from "@/hooks/use-unarchive-task";

export type TaskActionsMenuBoardRow = {
  id: string;
  title: string;
  description?: string;
  projection?: "full" | "summary" | "partial";
  descriptionTruncated?: boolean;
  workflowStepId?: string | null;
  state?: TaskState;
  priority?: TaskPriority;
  repositoryId?: string;
  repositories?: Array<{
    id: string;
    repository_id: string;
    position: number;
    base_branch?: string;
    checkout_branch?: string;
    branch_policy_id?: string;
    branch_policy_name?: string;
    branch_policy_base_branch?: string;
    branch_policy_branch_template?: string;
    branch_policy_pull_request_target?: string;
  }>;
  parentTaskId?: string | null;
  primaryExecutorType?: string | null;
  workspaceMode?: "inherit_parent" | "new_workspace" | "shared_group";
};

function resolveTaskActionsMenuTier(
  isArchived: boolean,
  boardRow: TaskActionsMenuBoardRow | null,
): "archived" | "normal" | "unresolved-row" {
  if (isArchived) return "archived";
  return boardRow ? "normal" : "unresolved-row";
}

function buildLinkHandlers(
  dialogs: ReturnType<typeof useTaskMenuDialogState>,
  availability: ReturnType<typeof useKanbanExternalLinkAvailability>,
) {
  return {
    onLinkPullRequest: () => dialogs.setShowPRDialog(true),
    onLinkIssue: () => dialogs.setShowIssueDialog(true),
    onLinkMergeRequest: availability.gitlab ? () => dialogs.setShowMRDialog(true) : undefined,
    onLinkJiraTicket: availability.jira ? () => dialogs.setExternalLinkProvider("jira") : undefined,
    onLinkLinearIssue: availability.linear
      ? () => dialogs.setExternalLinkProvider("linear")
      : undefined,
    onLinkSentryIssue: availability.sentry
      ? () => dialogs.setExternalLinkProvider("sentry")
      : undefined,
  };
}

type ComputeEntriesArgs = {
  taskId: string | null;
  tier: ReturnType<typeof resolveTaskActionsMenuTier>;
  boardRow: TaskActionsMenuBoardRow | null;
  moveTargets: KanbanCardMoveTargets;
  disabled: boolean;
  isDeleting?: boolean;
  isUnarchiving?: boolean;
  isArchiving?: boolean;
  isDetaching: boolean;
  editDialog: ReturnType<typeof useTaskMenuEditDialogState>;
  dialogs: ReturnType<typeof useTaskMenuDialogState>;
  requestArchiveConfirmation: () => void;
  onUnarchive?: () => void;
  requestDetachConfirmation: () => void;
  linkHandlers: ReturnType<typeof buildLinkHandlers>;
  pluginLinkActions: ReturnType<typeof useTaskPluginLinkActions>;
  onMoveToStep: (stepId: string) => void;
  onChangeWorkflow: () => void;
  onChangeWorkspace?: () => void;
  pluginMenuContext: PluginTaskMenuContext;
  onSelectPriority: (priority: TaskPriority) => void;
};

function useTaskPrioritySelector(taskId: string | null) {
  const updateTaskPriority = useUpdateTaskPriority();
  return useCallback(
    (priority: TaskPriority) => {
      if (!taskId) return;
      void updateTaskPriority(taskId, priority);
    },
    [taskId, updateTaskPriority],
  );
}

function taskActionPendingState(args: {
  taskId: string | null;
  pendingUnarchiveTaskIds: ReadonlySet<string>;
  isArchiving?: boolean;
  isDeleting?: boolean;
  isDetaching: boolean;
}) {
  const isUnarchiving = args.taskId !== null && args.pendingUnarchiveTaskIds.has(args.taskId);
  return {
    isUnarchiving,
    disabled: Boolean(args.isArchiving || args.isDeleting || args.isDetaching || isUnarchiving),
  };
}

function taskUnarchiveHandler(
  taskId: string | null,
  unarchive: ReturnType<typeof useUnarchiveTask>["unarchive"],
  onTaskUnarchived?: (taskId: string) => void,
) {
  if (!taskId) return undefined;
  return () =>
    void unarchive(taskId, (settledTaskId, isActive) => {
      if (isActive) onTaskUnarchived?.(settledTaskId);
    });
}

function useTaskActionHandlers(
  taskId: string | null,
  detachTask: ReturnType<typeof useDetachTask>["detachTask"],
  dialogs: ReturnType<typeof useTaskMenuDialogState>,
  moveTasks: ReturnType<typeof useTaskWorkflowMove>,
  workflowId: string | null,
) {
  const handleDetachConfirm = useCallback(async () => {
    if (!taskId) return;
    try {
      await detachTask(taskId);
      dialogs.setShowDetachConfirm(false);
    } catch (error) {
      console.error("Failed to detach task:", error);
    }
  }, [detachTask, dialogs, taskId]);

  const onMoveToStep = useCallback(
    (stepId: string) => {
      if (!taskId || !workflowId) return;
      void moveTasks([taskId], workflowId, stepId, "step").catch(() => {
        // useTaskWorkflowMove already shows the failure toast.
      });
    },
    [moveTasks, taskId, workflowId],
  );

  return { handleDetachConfirm, onMoveToStep };
}

function computeTaskActionsMenuEntries(args: ComputeEntriesArgs) {
  if (args.taskId == null) return [];
  const { boardRow, moveTargets, editDialog, dialogs } = args;
  return buildTaskActionsMenuEntries(args.tier, {
    currentWorkflowId: moveTargets.currentWorkflowId,
    currentStepId: boardRow?.workflowStepId ?? null,
    workflows: moveTargets.workflowItems,
    stepsByWorkflowId: moveTargets.stepsByWorkflowId,
    disabled: args.disabled,
    isDeleting: args.isDeleting,
    isArchiving: args.isArchiving,
    isUnarchiving: args.isUnarchiving,
    isDetaching: args.isDetaching,
    parentTaskId: boardRow?.parentTaskId,
    currentPriority: boardRow?.priority,
    onSelectPriority: args.onSelectPriority,
    onEdit: boardRow ? () => editDialog.setShowEditDialog(true) : undefined,
    onArchive: args.requestArchiveConfirmation,
    onUnarchive: args.onUnarchive,
    onDelete: () => dialogs.setShowDeleteConfirm(true),
    onDetach: boardRow?.parentTaskId ? args.requestDetachConfirmation : undefined,
    ...args.linkHandlers,
    pluginLinkActions: args.pluginLinkActions,
    onMoveToStep: args.onMoveToStep,
    onChangeWorkflow: args.onChangeWorkflow,
    onChangeWorkspace: args.onChangeWorkspace,
    pluginMenuContext: args.pluginMenuContext,
  });
}

/**
 * Keeps every confirm/link dialog scoped to the subject that opened it
 * (AC-TASKS-TASK-ACTIONS-MENU-004.5a's no-retarget rule): resets them all on
 * a subject-identity change, and guards the two 300ms-delayed confirmations
 * so a subject swap during that window silently drops the request instead of
 * opening for the new subject.
 */
function useSubjectScopedDialogs(
  taskId: string | null,
  dialogs: ReturnType<typeof useTaskMenuDialogState>,
  editDialog: ReturnType<typeof useTaskMenuEditDialogState>,
) {
  const taskIdRef = useRef(taskId);
  taskIdRef.current = taskId;

  const closeDialogs = useCallback(() => {
    dialogs.closeAll();
    editDialog.closeAll();
  }, [dialogs, editDialog]);

  // The preview panel re-renders this hook with a new `task` prop without
  // unmounting, and the confirm/link popovers are non-modal, so nothing else
  // would close a dialog opened for the previous subject.
  useEffect(() => {
    closeDialogs();
    // Only the subject identity should trigger this; `closeDialogs` is stable.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [taskId]);

  const requestDetachConfirmation = useCallback(() => {
    // Let Radix finish the menu's pointer sequence before the non-modal
    // popover opens; otherwise the initiating menu event is an outside click.
    const requestedForTaskId = taskId;
    window.setTimeout(() => {
      if (taskIdRef.current !== requestedForTaskId) return;
      dialogs.setShowDetachConfirm(true);
    }, 300);
  }, [dialogs, taskId]);

  const requestArchiveConfirmation = useCallback(() => {
    const requestedForTaskId = taskId;
    window.setTimeout(() => {
      if (taskIdRef.current !== requestedForTaskId) return;
      dialogs.setShowArchiveConfirm(true);
    }, 300);
  }, [dialogs, taskId]);

  const requestChangeWorkflow = useCallback(() => {
    const requestedForTaskId = taskId;
    window.setTimeout(() => {
      if (taskIdRef.current !== requestedForTaskId) return;
      dialogs.setShowChangeWorkflow(true);
    }, 300);
  }, [dialogs.setShowChangeWorkflow, taskId]);

  return {
    closeDialogs,
    requestDetachConfirmation,
    requestArchiveConfirmation,
    requestChangeWorkflow,
  };
}

/** The form captures this subject; a later subject change cannot retarget it. */
function workspaceMoveRequest(store: object, taskId: string | null, workspaceId: string | null) {
  if (!taskId || !workspaceId) return undefined;
  return () => requestTaskWorkspaceMove(store, taskId, workspaceId);
}

type UseTaskActionsMenuArgs = {
  taskId: string | null;
  taskTitle: string;
  workspaceId: string | null;
  presentation?: KanbanPresentation;
  isArchived: boolean;
  /** The subject's board row, when resolvable. Null demotes to the identifier-only tier. */
  boardRow: TaskActionsMenuBoardRow | null;
  /** Current-workflow steps for the Move to submenu. */
  steps?: WorkflowStep[];
  isArchiving?: boolean;
  isDeleting?: boolean;
  onArchive: (opts: { cascade: boolean }) => void | Promise<void>;
  onDelete: (opts: DeleteTaskParams & { cascade: boolean }) => void | Promise<void>;
  onTaskUnarchived?: (taskId: string) => void;
  /** The subject's own workflow step, independent of `boardRow` (AC-002.4b's
   * plugin task-menu context must not go stale just because the board
   * excludes the subject, e.g. an archived task). Falls back to
   * `boardRow?.workflowStepId` for callers with no independent source. */
  subjectWorkflowStepId?: string | null;
};

export function useTaskActionsMenu({
  taskId,
  taskTitle,
  workspaceId,
  presentation = "desktop",
  isArchived,
  boardRow,
  steps,
  isArchiving,
  isDeleting,
  onArchive,
  onDelete,
  onTaskUnarchived,
  subjectWorkflowStepId,
}: UseTaskActionsMenuArgs) {
  const dialogs = useTaskMenuDialogState();
  const editDialog = useTaskMenuEditDialogState();
  const { detachTask, detachingTaskId } = useDetachTask();
  const onSelectPriority = useTaskPrioritySelector(taskId);
  const isDetaching = taskId != null && detachingTaskId === taskId;
  const externalLinkAvailability = useKanbanExternalLinkAvailability(workspaceId);
  const pluginLinkActions = useTaskPluginLinkActions(taskId ?? "", boardRow?.repositories ?? []);
  // Re-render on any registry mutation so a menu action a plugin registers or
  // disables at runtime appears/disappears in an already-open menu (AC-002.8).
  usePluginRegistry();
  const moveTargets = useTaskActionsMenuMoveTargets(taskId ?? "", steps);
  const moveTasks = useTaskWorkflowMove();
  const store = useAppStoreApi();
  const { pendingTaskIds: pendingUnarchiveTaskIds, unarchive } = useUnarchiveTask();
  const actionHandlers = useTaskActionHandlers(
    taskId,
    detachTask,
    dialogs,
    moveTasks,
    moveTargets.currentWorkflowId,
  );

  const triggerRef = useRef<HTMLButtonElement>(null);

  const { isUnarchiving, disabled } = taskActionPendingState({
    taskId,
    pendingUnarchiveTaskIds,
    isArchiving,
    isDeleting,
    isDetaching,
  });

  const {
    closeDialogs,
    requestDetachConfirmation,
    requestArchiveConfirmation,
    requestChangeWorkflow,
  } = useSubjectScopedDialogs(taskId, dialogs, editDialog);

  const pluginMenuContext: PluginTaskMenuContext = {
    workspaceId: workspaceId ?? "",
    taskId: taskId ?? "",
    taskTitle,
    workflowStepId: subjectWorkflowStepId ?? boardRow?.workflowStepId ?? null,
    presentation,
  };

  const tier = resolveTaskActionsMenuTier(Boolean(isArchived), boardRow);
  const linkHandlers = buildLinkHandlers(dialogs, externalLinkAvailability);

  const entries = computeTaskActionsMenuEntries({
    taskId,
    tier,
    boardRow,
    moveTargets,
    disabled,
    isDeleting,
    isArchiving,
    isUnarchiving,
    isDetaching,
    editDialog,
    dialogs,
    requestArchiveConfirmation,
    onUnarchive: taskUnarchiveHandler(taskId, unarchive, onTaskUnarchived),
    requestDetachConfirmation,
    linkHandlers,
    pluginLinkActions,
    onMoveToStep: actionHandlers.onMoveToStep,
    onChangeWorkflow: requestChangeWorkflow,
    onChangeWorkspace: workspaceMoveRequest(store, taskId, workspaceId),
    pluginMenuContext,
    onSelectPriority,
  });

  // Strip each state slice's own `closeAll` before spreading: `closeDialogs`
  // above is the single composed reset callers should use, and leaving both
  // `dialogs.closeAll`/`editDialog.closeAll` in the spread would collide under
  // one `closeAll` key that only resets the edit dialog (last spread wins).
  const { closeAll: _dialogsCloseAll, ...dialogsRest } = dialogs;
  const { closeAll: _editDialogCloseAll, ...editDialogRest } = editDialog;

  return {
    entries,
    ...dialogsRest,
    ...editDialogRest,
    isDetaching,
    handleDetachConfirm: actionHandlers.handleDetachConfirm,
    triggerRef,
    currentWorkflowId: moveTargets.currentWorkflowId,
    stepsByWorkflowId: moveTargets.stepsByWorkflowId,
    onConfirmArchive: onArchive,
    onConfirmDelete: onDelete,
    closeDialogs,
  };
}
