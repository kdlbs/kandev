"use client";

import { memo, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";
import type { StepDef, TaskLinkHandler, TaskSwitcherItem } from "./task-switcher-types";
import { TaskFlagIndicator } from "./task-flag-indicator";
import { useOpenTaskFlag } from "./task-flag-editor-provider";
import { TaskItem } from "./task-item";
import { TaskItemWithContextMenu } from "./task-switcher-context-menu";
import { dispatchSidebarRowClick } from "./task-switcher-click";
import type { TaskMoveWorkflow } from "@/components/task/task-move-context-menu";
import type { SidebarTaskRowPresentation } from "@/lib/state/slices/ui/sidebar-task-row-presentation";
import { useUnreadDotLinger } from "./use-unread-dot-linger";
import { shouldShowUnreadDot } from "./task-unread-dot-visibility";
import { resolveTaskRowPresentation } from "./task-row-presentation";

export type SubtaskToggleInfo = {
  subtaskCount: number;
  subtasksCollapsed: boolean;
  onToggleSubtasks: () => void;
};

export type TaskRowProps = {
  task: TaskSwitcherItem;
  nestCandidateTasks?: TaskSwitcherItem[];
  getNestCandidateTasks?: () => TaskSwitcherItem[];
  getNestHierarchyTasks?: () => TaskSwitcherItem[] | undefined;
  isSubTask?: boolean;
  depth?: number;
  subtaskToggle?: SubtaskToggleInfo;
  workflows?: TaskMoveWorkflow[];
  stepsByWorkflowId?: Record<string, StepDef[]>;
  activeTaskId: string | null;
  selectedTaskId: string | null;
  showActivityTime?: boolean;
  /** False when the list is grouped by repository and the header already names it. */
  showRepository?: boolean;
  taskRowPresentation?: SidebarTaskRowPresentation;
  /** The unread task dot setting; unread dots show only while it is on. */
  unreadMessagesEnabled: boolean;
  /** How long the open task keeps its unread dot after it is selected; 0 hides it at once. */
  unreadDotHideDelayMs: number;
  /** The open task's displayed session, which never keeps that task's dot. */
  displayedSessionId: string | null;
  onSelectTask: (taskId: string) => void;
  onEditTask?: (task: TaskSwitcherItem) => void;
  onRenameTask?: (taskId: string, currentTitle: string) => void;
  onArchiveTask?: (taskId: string, opts?: { cascade?: boolean }) => void;
  onUnarchiveTask?: (taskId: string) => void;
  onCreateSubtask?: (taskId: string, taskTitle: string) => void;
  onDeleteTask?: (taskId: string) => void;
  onDetachTask?: (taskId: string) => void;
  onLinkPullRequest?: TaskLinkHandler;
  onLinkIssue?: TaskLinkHandler;
  onLinkMergeRequest?: TaskLinkHandler;
  onLinkJiraTicket?: TaskLinkHandler;
  onLinkLinearIssue?: TaskLinkHandler;
  onLinkSentryIssue?: TaskLinkHandler;
  onMoveToStep?: (taskId: string, workflowId: string, targetStepId: string) => void;
  onRequestMoveOptions?: (taskId: string, workflowId: string, targetStepId: string) => void;
  onBeforeMoveOptionsOpen?: () => void;
  onTogglePin?: (taskId: string) => void;
  isPinned?: boolean;
  pinnedTaskIds?: string[];
  deletingTaskId?: string | null;
  unarchivingTaskIds?: ReadonlySet<string>;
  selectedTaskIds?: Set<string>;
  onToggleSelectTask?: (taskId: string, occurrenceKey?: string) => void;
  onSelectTaskRange?: (taskId: string, occurrenceKey?: string) => void;
  onBulkArchive?: (taskIds: string[]) => void;
  onBulkDelete?: (taskIds: string[]) => void;
  onBulkPin?: (taskIds: string[]) => void;
  onBulkMove?: (taskIds: string[], targetWorkflowId: string, targetStepId: string) => void;
  onClearSelection?: () => void;
  isMixedWorkflowSelection?: boolean;
};

function archiveAware<T>(value: T | undefined, isArchived: boolean): T | undefined {
  return isArchived ? undefined : value;
}

type SelectedTaskRowProps = Omit<TaskRowProps, "activeTaskId" | "selectedTaskId"> & {
  isSelected: boolean;
};

/** The names behind the row's repository count, when the row shows one. */
function countedRepositories({
  task,
  showRepository = true,
  taskRowPresentation,
}: SelectedTaskRowProps): string[] | undefined {
  if (!task.repositories || task.repositories.length < 2) return undefined;
  return resolveTaskRowPresentation(taskRowPresentation, { showRepository }).showRepository
    ? task.repositories
    : undefined;
}

function getContextMenuProps(props: SelectedTaskRowProps, isArchived: boolean) {
  return {
    countedRepositories: countedRepositories(props),
    nestCandidateTasks: props.nestCandidateTasks,
    getNestCandidateTasks: props.getNestCandidateTasks,
    getNestHierarchyTasks: props.getNestHierarchyTasks,
    onEditTask: archiveAware(props.onEditTask, isArchived),
    onRenameTask: archiveAware(props.onRenameTask, isArchived),
    onArchiveTask: archiveAware(props.onArchiveTask, isArchived),
    onUnarchiveTask: isArchived ? props.onUnarchiveTask : undefined,
    isUnarchiving: props.unarchivingTaskIds?.has(props.task.id) ?? false,
    onCreateSubtask: archiveAware(props.onCreateSubtask, isArchived),
    onDeleteTask: props.onDeleteTask,
    onDetachTask: archiveAware(props.onDetachTask, isArchived),
    onLinkPullRequest: archiveAware(props.onLinkPullRequest, isArchived),
    onLinkIssue: archiveAware(props.onLinkIssue, isArchived),
    onLinkMergeRequest: archiveAware(props.onLinkMergeRequest, isArchived),
    onLinkJiraTicket: archiveAware(props.onLinkJiraTicket, isArchived),
    onLinkLinearIssue: archiveAware(props.onLinkLinearIssue, isArchived),
    onLinkSentryIssue: archiveAware(props.onLinkSentryIssue, isArchived),
    onMoveToStep: archiveAware(props.onMoveToStep, isArchived),
    onRequestMoveOptions: archiveAware(props.onRequestMoveOptions, isArchived),
    onBeforeMoveOptionsOpen: props.onBeforeMoveOptionsOpen,
    onTogglePin: archiveAware(props.onTogglePin, isArchived),
    isPinned: isArchived ? false : props.isPinned,
    pinnedTaskIds: props.pinnedTaskIds,
    isDeleting: props.deletingTaskId === props.task.id,
    selectedTaskIds: archiveAware(props.selectedTaskIds, isArchived),
    onBulkArchive: archiveAware(props.onBulkArchive, isArchived),
    onBulkDelete: props.onBulkDelete,
    onBulkPin: archiveAware(props.onBulkPin, isArchived),
    onBulkMove: archiveAware(props.onBulkMove, isArchived),
    onClearSelection: archiveAware(props.onClearSelection, isArchived),
    isMixedWorkflowSelection: props.isMixedWorkflowSelection,
  };
}

type TaskRowItemProps = Pick<
  SelectedTaskRowProps,
  | "task"
  | "isSubTask"
  | "depth"
  | "subtaskToggle"
  | "isSelected"
  | "showActivityTime"
  | "showRepository"
  | "taskRowPresentation"
  | "unreadMessagesEnabled"
  | "unreadDotHideDelayMs"
  | "displayedSessionId"
  | "onSelectTask"
  | "selectedTaskIds"
  | "onToggleSelectTask"
  | "onSelectTaskRange"
  | "deletingTaskId"
  | "unarchivingTaskIds"
  | "isPinned"
  | "stepsByWorkflowId"
> & { isArchived: boolean; archiveConfirmation?: ReactNode; flag?: ReactNode };

/** Applies the dot setting, open-task rule, and post-selection linger. */
function useTaskRowUnreadDot(
  unreadSessionIds: string[] | undefined,
  isSelected: boolean,
  enabled: boolean,
  hideDelayMs: number,
  displayedSessionId: string | null,
): boolean {
  const lingering = useUnreadDotLinger(
    isSelected,
    enabled && (unreadSessionIds?.length ?? 0) > 0,
    hideDelayMs,
  );
  return shouldShowUnreadDot({
    enabled,
    unreadSessionIds,
    isSelected,
    lingering,
    displayedSessionId,
  });
}

function selectTaskFromRow(
  event: MouseEvent | KeyboardEvent,
  taskId: string,
  isArchived: boolean,
  selectedTaskIds: Set<string> | undefined,
  handlers: Pick<SelectedTaskRowProps, "onSelectTask" | "onToggleSelectTask" | "onSelectTaskRange">,
) {
  dispatchSidebarRowClick(
    event,
    taskId,
    !isArchived && (selectedTaskIds?.size ?? 0) > 0,
    {
      onSelectTask: handlers.onSelectTask,
      onToggleSelectTask: archiveAware(handlers.onToggleSelectTask, isArchived),
      onSelectTaskRange: archiveAware(handlers.onSelectTaskRange, isArchived),
    },
    isArchived,
  );
}

function isOnLastWorkflowStep(
  { workflowId, workflowStepId }: TaskRowItemProps["task"],
  stepsByWorkflowId: TaskRowItemProps["stepsByWorkflowId"],
): boolean {
  const steps = workflowId ? stepsByWorkflowId?.[workflowId] : undefined;
  return !!workflowStepId && steps?.at(-1)?.id === workflowStepId;
}

function TaskRowItem({
  task,
  isSubTask,
  depth,
  subtaskToggle,
  isSelected,
  showActivityTime,
  showRepository,
  taskRowPresentation,
  unreadMessagesEnabled,
  unreadDotHideDelayMs,
  displayedSessionId,
  onSelectTask,
  selectedTaskIds,
  onToggleSelectTask,
  onSelectTaskRange,
  deletingTaskId,
  isPinned,
  stepsByWorkflowId,
  isArchived,
  archiveConfirmation,
  flag,
}: TaskRowItemProps) {
  const hasUnreadMessages = useTaskRowUnreadDot(
    task.unreadSessionIds,
    isSelected,
    unreadMessagesEnabled,
    unreadDotHideDelayMs,
    displayedSessionId,
  );
  return (
    <TaskItem
      flag={flag}
      isMultiSelected={!isArchived && (selectedTaskIds?.has(task.id) ?? false)}
      onSelect={(event) =>
        selectTaskFromRow(event, task.id, isArchived, selectedTaskIds, {
          onSelectTask,
          onToggleSelectTask,
          onSelectTaskRange,
        })
      }
      title={task.title}
      autopilot={task.autopilot}
      priority={task.priority}
      state={task.state}
      sessionState={task.sessionState}
      foregroundActivity={task.foregroundActivity}
      interrupted={task.interrupted}
      parkedOnBackgroundWork={task.parkedOnBackgroundWork}
      isArchived={task.isArchived}
      isPendingRemoval={task.isPendingRemoval}
      isSelected={isSelected}
      diffStats={task.diffStats}
      comparisonUnavailable={task.comparisonUnavailable}
      isRemoteExecutor={task.isRemoteExecutor}
      remoteExecutorId={task.remoteExecutorId}
      remoteExecutorType={task.remoteExecutorType}
      remoteExecutorName={task.remoteExecutorName}
      taskId={task.id}
      workflowStepId={task.workflowStepId}
      workflowStepTitle={task.workflowStepTitle}
      automaticColor={task.automaticColor}
      primarySessionId={task.primarySessionId ?? null}
      hasPendingClarification={task.hasPendingClarification}
      hasPendingPermission={task.hasPendingPermission}
      updatedAt={task.updatedAt}
      lastActivityAt={task.lastActivityAt}
      showActivityTime={showActivityTime}
      repositoryPath={task.repositoryPath}
      repositories={task.repositories}
      showRepository={showRepository}
      taskRowPresentation={taskRowPresentation}
      prInfo={task.prInfo}
      queuedCount={task.queuedCount}
      wipQueue={task.wipQueue}
      launchQueue={task.launchQueue}
      quotaWait={task.quotaWait}
      waitReason={task.waitReason}
      issueInfo={task.issueInfo}
      agentErrorMessage={task.agentErrorMessage}
      hasUnreadMessages={hasUnreadMessages}
      isSubTask={isSubTask}
      isOnLastWorkflowStep={isOnLastWorkflowStep(task, stepsByWorkflowId)}
      depth={depth}
      subtaskCount={subtaskToggle?.subtaskCount}
      runningSubtaskCount={task.runningSubtaskCount}
      subtasksCollapsed={subtaskToggle?.subtasksCollapsed}
      onToggleSubtasks={subtaskToggle?.onToggleSubtasks}
      onClick={() => onSelectTask(task.id)}
      isDeleting={deletingTaskId === task.id}
      isPinned={isArchived ? false : isPinned}
      archiveConfirmation={archiveConfirmation}
    />
  );
}

export const TaskRow = memo(function TaskRow({
  activeTaskId,
  selectedTaskId,
  displayedSessionId,
  ...props
}: TaskRowProps) {
  const isSelected = props.task.id === activeTaskId || props.task.id === selectedTaskId;
  return (
    <SelectedTaskRow
      {...props}
      isSelected={isSelected}
      displayedSessionId={isSelected ? displayedSessionId : null}
    />
  );
});

const SelectedTaskRow = memo(function SelectedTaskRow(props: SelectedTaskRowProps) {
  const { task, isSubTask, depth, subtaskToggle, workflows, stepsByWorkflowId } = props;
  const isArchived = task.isArchived === true;
  const openFlag = useOpenTaskFlag();
  const flag = task.flagNote ? (
    <TaskFlagIndicator
      note={task.flagNote}
      onOpen={openFlag && ((invoker) => openFlag(task, invoker, true))}
    />
  ) : undefined;
  return (
    <TaskItemWithContextMenu
      task={task}
      workflows={workflows}
      stepsByWorkflowId={stepsByWorkflowId}
      steps={task.workflowId ? stepsByWorkflowId?.[task.workflowId] : undefined}
      {...getContextMenuProps(props, isArchived)}
    >
      <TaskRowItem
        {...props}
        isArchived={isArchived}
        flag={flag}
        isSubTask={isSubTask}
        depth={depth}
        subtaskToggle={subtaskToggle}
      />
    </TaskItemWithContextMenu>
  );
});
