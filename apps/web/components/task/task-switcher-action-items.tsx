"use client";

import {
  IconAlertCircleOff,
  IconArchive,
  IconArchiveOff,
  IconHierarchy3,
  IconLoader,
  IconPencil,
  IconAlertTriangle,
  IconSubtask,
  IconTrash,
  IconUnlink,
} from "@tabler/icons-react";
import { useOpenTaskGraph } from "@/hooks/domains/task/use-open-task-graph";
import { ContextMenuItem, ContextMenuSeparator } from "./task-action-sheet-items";
import { useTranslation } from "react-i18next";
import { useTaskTurnError } from "@/hooks/use-task-turn-error";
import { useTaskInterruption } from "@/hooks/use-task-interruption";
import { isInterruptedTaskWarningVisible } from "./task-state-icon";
import type { TaskSwitcherItem } from "./task-switcher-types";

export function TaskArchiveItem({
  taskId,
  actingIds,
  actingOnSelection,
  disabled,
  onArchiveTask,
  onBulkArchive,
}: {
  taskId: string;
  actingIds: string[];
  actingOnSelection: boolean;
  disabled?: boolean;
  onArchiveTask?: (taskId: string) => void;
  onBulkArchive?: (taskIds: string[]) => void;
}) {
  const { t } = useTranslation();
  if (actingOnSelection && onBulkArchive) {
    const count = actingIds.length;
    return (
      <ContextMenuItem disabled={disabled} onSelect={() => onBulkArchive(actingIds)}>
        <IconArchive className="mr-2 h-4 w-4" />
        {count > 1 ? t("task:archiveTasks", { count }) : t("task:archive")}
      </ContextMenuItem>
    );
  }
  if (!onArchiveTask) return null;
  return (
    <ContextMenuItem disabled={disabled} onSelect={() => onArchiveTask(taskId)}>
      <IconArchive className="mr-2 h-4 w-4" />
      {t("task:archive")}
    </ContextMenuItem>
  );
}

export function TaskUnarchiveItem({
  task,
  disabled,
  isUnarchiving,
  actingOnSelection,
  onUnarchiveTask,
}: {
  task: Pick<TaskSwitcherItem, "id" | "isArchived">;
  disabled?: boolean;
  isUnarchiving?: boolean;
  actingOnSelection: boolean;
  onUnarchiveTask?: (taskId: string) => void;
}) {
  const { t } = useTranslation();
  if (!task.isArchived || actingOnSelection || !onUnarchiveTask) return null;
  return (
    <ContextMenuItem
      data-testid="task-context-unarchive"
      disabled={disabled || isUnarchiving}
      onSelect={() => onUnarchiveTask(task.id)}
    >
      {isUnarchiving ? (
        <IconLoader className="mr-2 h-4 w-4 animate-spin" />
      ) : (
        <IconArchiveOff className="mr-2 h-4 w-4" />
      )}
      {t("task:unarchive")}
    </ContextMenuItem>
  );
}

export function TaskShowInGraphItem({
  task,
  disabled,
}: {
  task: { id: string; isArchived?: boolean; workflowId?: string };
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const { showInGraph } = useOpenTaskGraph();
  if (task.isArchived) return null;
  return (
    <ContextMenuItem
      data-testid="task-context-show-in-graph"
      disabled={disabled}
      onSelect={() => showInGraph(task.id, task.workflowId)}
    >
      <IconHierarchy3 className="mr-2 h-4 w-4" />
      {t("task:taskGraphShowInGraph")}
    </ContextMenuItem>
  );
}

export function TaskCreateSubtaskItem({
  task,
  disabled,
  onCreateSubtask,
}: {
  task: { id: string; title: string };
  disabled?: boolean;
  onCreateSubtask?: (taskId: string, taskTitle: string) => void;
}) {
  const { t } = useTranslation();
  if (!onCreateSubtask) return null;
  return (
    <ContextMenuItem
      data-testid="task-context-create-subtask"
      disabled={disabled}
      onSelect={() => onCreateSubtask(task.id, task.title)}
    >
      <IconSubtask className="mr-2 h-4 w-4" />
      {t("task:createSubtask")}
    </ContextMenuItem>
  );
}

export function TaskDetachItem({
  task,
  disabled,
  onDetachTask,
}: {
  task: { id: string; parentTaskId?: string | null };
  disabled?: boolean;
  onDetachTask?: (taskId: string) => void;
}) {
  const { t } = useTranslation();
  if (!task.parentTaskId || !onDetachTask) return null;
  return (
    <ContextMenuItem
      data-testid="task-context-detach"
      disabled={disabled}
      onSelect={() => onDetachTask(task.id)}
    >
      <IconUnlink className="mr-2 h-4 w-4" />
      {t("task:detachFromParent")}
    </ContextMenuItem>
  );
}

// Dismisses only the durable failed-turn attention. A visible runtime error
// keeps its own separate recovery/dismissal affordance.
export function TaskTurnErrorDismissItem({
  task,
  disabled,
}: {
  task: { id: string; turnError?: { stamp: string } | null };
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const { dismiss, pendingStamp } = useTaskTurnError();
  if (!task.turnError?.stamp) return null;
  const stamp = task.turnError.stamp;
  return (
    <ContextMenuItem
      data-testid="task-context-dismiss-turn-error"
      disabled={disabled || pendingStamp === stamp}
      onSelect={() => void dismiss(task.id, stamp)}
    >
      <IconAlertCircleOff className="mr-2 h-4 w-4" />
      {t("task:dismissTurnError")}
    </ContextMenuItem>
  );
}

export function TaskInterruptionDismissItem({
  task,
  stamp,
  disabled,
}: {
  task: TaskSwitcherItem;
  stamp?: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const { dismiss, pendingStamp } = useTaskInterruption(task.id);
  if (task.isArchived || !stamp || !isInterruptedTaskWarningVisible(task)) {
    return null;
  }
  return (
    <ContextMenuItem
      data-testid="task-context-dismiss-interruption"
      disabled={disabled || pendingStamp !== null}
      onSelect={() => void dismiss(stamp)}
    >
      <IconAlertTriangle className="mr-2 h-4 w-4" aria-hidden="true" />
      {t("task:dismissInterruptionWarning")}
    </ContextMenuItem>
  );
}

export function TaskDeleteItem({
  taskId,
  disabled,
  isDeleting,
  onDeleteTask,
  showSeparator = true,
}: {
  taskId: string;
  disabled?: boolean;
  isDeleting?: boolean;
  onDeleteTask?: (taskId: string) => void;
  showSeparator?: boolean;
}) {
  const { t } = useTranslation();
  if (!onDeleteTask) return null;
  return (
    <>
      {showSeparator ? <ContextMenuSeparator /> : null}
      <ContextMenuItem
        variant="destructive"
        disabled={disabled || isDeleting}
        onSelect={() => onDeleteTask(taskId)}
      >
        {isDeleting ? (
          <IconLoader className="mr-2 h-4 w-4 animate-spin" />
        ) : (
          <IconTrash className="mr-2 h-4 w-4" />
        )}
        {t("task:delete")}
      </ContextMenuItem>
    </>
  );
}

export function TaskRenameItem({
  task,
  disabled,
  onRenameTask,
}: {
  task: TaskSwitcherItem;
  disabled?: boolean;
  onRenameTask?: (taskId: string, currentTitle: string) => void;
}) {
  const { t } = useTranslation();
  if (!onRenameTask) return null;
  return (
    <ContextMenuItem disabled={disabled} onSelect={() => onRenameTask(task.id, task.title)}>
      <IconPencil className="mr-2 h-4 w-4" />
      {t("task:rename")}
    </ContextMenuItem>
  );
}
