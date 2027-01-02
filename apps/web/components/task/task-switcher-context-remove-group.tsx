import { TaskArchiveItem, TaskDeleteItem, TaskUnarchiveItem } from "./task-switcher-action-items";
import type { TaskSwitcherItem } from "./task-switcher-types";

export function SingleRemoveGroup({
  task,
  isDeleting,
  isArchiving,
  onArchiveTask,
  onUnarchiveTask,
  isUnarchiving,
  onDeleteTask,
  actingIds,
  actingOnSelection,
  onBulkArchive,
}: {
  task: TaskSwitcherItem;
  isDeleting?: boolean;
  isArchiving?: boolean;
  onArchiveTask?: (taskId: string, opts?: { cascade?: boolean }) => void;
  onUnarchiveTask?: (taskId: string) => void;
  isUnarchiving?: boolean;
  onDeleteTask?: (taskId: string) => void;
  actingIds: string[];
  actingOnSelection: boolean;
  onBulkArchive?: (taskIds: string[]) => void;
}) {
  return (
    <>
      <TaskArchiveItem
        taskId={task.id}
        actingIds={actingIds}
        actingOnSelection={actingOnSelection}
        disabled={isDeleting || isArchiving}
        onArchiveTask={onArchiveTask}
        onBulkArchive={onBulkArchive}
      />
      <TaskUnarchiveItem
        task={task}
        actingOnSelection={actingOnSelection}
        disabled={isDeleting || isArchiving}
        isUnarchiving={isUnarchiving}
        onUnarchiveTask={onUnarchiveTask}
      />
      <TaskDeleteItem
        taskId={task.id}
        disabled={isUnarchiving}
        isDeleting={isDeleting}
        onDeleteTask={onDeleteTask}
        showSeparator={false}
      />
    </>
  );
}
