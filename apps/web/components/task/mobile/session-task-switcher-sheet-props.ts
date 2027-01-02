import type { TaskSwitcherProps } from "../task-switcher";
import type { MobileTaskListProps } from "./session-task-switcher-sheet";

/** Maps mobile view state and actions to the shared task switcher rows. */
export function buildMobileTaskSwitcherProps(
  props: MobileTaskListProps,
  helpers: {
    grouped: TaskSwitcherProps["grouped"];
    collapsedGroupKeys: string[];
    onToggleGroup: (groupKey: string) => void;
    collapsedSubtaskParentIds: string[];
    onToggleSubtasks: (parentTaskId: string) => void;
    onTogglePin: (taskId: string) => void;
    onReorderGroup?: (groupTaskIds: string[]) => void;
    onReorderSubtasks?: (parentTaskId: string, orderedSubtaskIds: string[]) => void;
    pinnedTaskIds: string[];
    showActivityTime: boolean;
    groupIndent: boolean;
    taskRowPresentation: TaskSwitcherProps["taskRowPresentation"];
    unreadMessagesEnabled: boolean;
    unreadDotHideDelayMs: number;
    displayedSessionId: string | null;
  },
): TaskSwitcherProps {
  return {
    grouped: helpers.grouped,
    nestHierarchyTasks: props.tasks,
    workflows: props.workflows,
    stepsByWorkflowId: props.stepsByWorkflowId,
    activeTaskId: props.activeTaskId,
    selectedTaskId: props.selectedTaskId,
    onMoveToStep: props.onMoveToStep,
    onRequestMoveOptions: props.onRequestMoveOptions,
    onBeforeMoveOptionsOpen: props.onBeforeMoveOptionsOpen,
    collapsedGroupKeys: helpers.collapsedGroupKeys,
    showActivityTime: helpers.showActivityTime,
    groupIndent: helpers.groupIndent,
    taskRowPresentation: helpers.taskRowPresentation,
    unreadMessagesEnabled: helpers.unreadMessagesEnabled,
    unreadDotHideDelayMs: helpers.unreadDotHideDelayMs,
    displayedSessionId: helpers.displayedSessionId,
    onToggleGroup: helpers.onToggleGroup,
    collapsedSubtaskParentIds: helpers.collapsedSubtaskParentIds,
    onToggleSubtasks: helpers.onToggleSubtasks,
    onSelectTask: props.onSelectTask,
    onEditTask: props.onEditTask,
    onRenameTask: props.onRenameTask,
    onCreateSubtask: props.onCreateSubtask,
    onArchiveTask: props.onArchiveTask,
    onUnarchiveTask: props.onUnarchiveTask,
    onDeleteTask: props.onDeleteTask,
    onDetachTask: props.onDetachTask,
    onNestTask: props.onNestTask,
    onLinkPullRequest: props.onLinkPullRequest,
    onLinkIssue: props.onLinkIssue,
    onLinkMergeRequest: props.onLinkMergeRequest,
    onLinkJiraTicket: props.onLinkJiraTicket,
    onLinkLinearIssue: props.onLinkLinearIssue,
    onLinkSentryIssue: props.onLinkSentryIssue,
    onTogglePin: helpers.onTogglePin,
    onReorderGroup: helpers.onReorderGroup,
    onReorderSubtasks: helpers.onReorderSubtasks,
    pinnedTaskIds: helpers.pinnedTaskIds,
    deletingTaskId: props.deletingTaskId,
    unarchivingTaskIds: props.unarchivingTaskIds,
    isLoading: props.isLoading,
    loadError: props.loadError,
    onRetryLoad: props.onRetryLoad,
    retryLabel: props.retryLabel,
    totalTaskCount: props.page?.total_tasks ?? props.tasks.length,
  };
}
