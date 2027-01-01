"use client";

import { memo, type ReactNode } from "react";
import { IconChevronDown } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { computeRowIndent, resolveRowDepth } from "@/lib/sidebar/row-indent";
import { useTaskColor } from "@/hooks/use-task-color";
import {
  manualTaskColorPresentation,
  resolveTaskItemColor,
  type TaskMarkerPresentation,
} from "@/lib/task-color-presentation";
import type { TaskColor } from "@/lib/task-colors";
import type {
  ForegroundActivity,
  TaskPriority,
  TaskState,
  TaskSessionState,
} from "@/lib/types/http";
import type { WipQueueStatus } from "@/lib/kanban/wip-queue";
import type {
  TaskStatusSummaryLaunchQueue,
  TaskStatusSummaryQuotaWait,
} from "@/lib/types/task-status-summary";
import type { TaskWaitReason } from "@/lib/ui/waiting-reason";
import {
  resolveTaskRowPresentation,
  type ResolvedTaskRowPresentation,
} from "./task-row-presentation";
import { TaskItemTrailing, type DiffStats } from "./task-item-trailing";
import { getTaskStateIconLabelKey, TaskStateIcon } from "./task-state-icon";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { TaskItemContent } from "./task-item-content";

type TaskItemProps = {
  title: string;
  flag?: ReactNode;
  autopilot?: boolean;
  priority?: TaskPriority;
  state?: TaskState;
  sessionState?: TaskSessionState;
  /**
   * Task-level most-active-wins busy aggregate (ADR-0049) carried on the task
   * record. Drives the sidebar row's generating/background tiers so it agrees
   * with the board card and open-task header instead of re-deriving from a
   * single session's substate.
   */
  foregroundActivity?: ForegroundActivity | null;
  /**
   * True when the task is waiting on the operator to notice, not on the
   * operator to act — a settled session with a positively-sampled background
   * process still live (spec: docs/specs/disambiguate-waiting/spec.md).
   * Outranked by pending-input (permission/clarification) and by an active
   * foregroundActivity.
   */
  parkedOnBackgroundWork?: boolean;
  isArchived?: boolean;
  isPendingRemoval?: boolean;
  isSelected?: boolean;
  /** Whether this row is part of an active multi-selection (distinct from the active-task highlight). */
  isMultiSelected?: boolean;
  onClick?: () => void;
  /**
   * Modifier-aware activation handler. When provided, both mouse clicks and
   * keyboard Enter/Space delegate here (cmd/shift/plain dispatch lives in the
   * parent); `onClick` is the fallback when no selection handler is wired.
   */
  onSelect?: (e: React.MouseEvent | React.KeyboardEvent) => void;
  diffStats?: DiffStats;
  comparisonUnavailable?: boolean;
  isRemoteExecutor?: boolean;
  remoteExecutorId?: string;
  remoteExecutorType?: string;
  remoteExecutorName?: string;
  updatedAt?: string;
  lastActivityAt?: string;
  showActivityTime?: boolean;
  menuOpen?: boolean;
  archiveConfirmation?: ReactNode;
  isDeleting?: boolean;
  taskId?: string;
  /** Drives the `task-row-metadata` plugin slot's `workflowStepId`. */
  workflowStepId?: string | null;
  workflowStepTitle?: string;
  primarySessionId?: string | null;
  hasPendingClarification?: boolean;
  hasPendingPermission?: boolean;
  /** True when the task's session was mid-turn when the backend died. */
  interrupted?: boolean;
  parentTaskTitle?: string;
  isSubTask?: boolean;
  /** Whether the task is currently on the final ordered step of its workflow. */
  isOnLastWorkflowStep?: boolean;
  /**
   * Nesting depth in the sidebar tree (0 = root). Drives left indentation so
   * arbitrarily deep subtask trees read as a hierarchy. Falls back to
   * `isSubTask` (depth 1) when omitted.
   */
  depth?: number;
  /** Number of subtasks under this parent task. Only set for parent rows. */
  subtaskCount?: number;
  /** Number of subtasks with a running session; drives the group activity ring. */
  runningSubtaskCount?: number;
  /** Whether the subtasks of this parent are currently hidden. */
  subtasksCollapsed?: boolean;
  /** Toggles subtask visibility when the chevron is clicked. */
  onToggleSubtasks?: () => void;
  /**
   * The task's repository as a stable slug (or name). A multi-repository task
   * carries its primary repository here for compatibility.
   */
  repositoryPath?: string;
  /** Every repository of the task in attachment order, primary first. */
  repositories?: string[];
  /**
   * Whether this row should name its repository. False when the list is grouped
   * by repository, where the section header already says it.
   */
  showRepository?: boolean;
  prInfo?: { number: number; state: string; aggregateState?: string };
  /** Number of prompts currently en-queued for this task (mail badge). */
  queuedCount?: number;
  /** Destination-resident WIP queue status, separate from queued prompts. */
  wipQueue?: WipQueueStatus;
  launchQueue?: TaskStatusSummaryLaunchQueue | null;
  quotaWait?: TaskStatusSummaryQuotaWait | null;
  waitReason?: TaskWaitReason | null;
  issueInfo?: { url: string; number: number };
  isPinned?: boolean;
  agentErrorMessage?: string | null;
  /** Show the unread dot; the shared row resolves setting and selection. */
  hasUnreadMessages?: boolean;
  automaticColor?: TaskMarkerPresentation;
  taskRowPresentation?: import("@/lib/state/slices/ui/sidebar-task-row-presentation").SidebarTaskRowPresentation;
};

function handleTaskItemKeyDown(
  e: React.KeyboardEvent<HTMLDivElement>,
  onSelect: ((e: React.KeyboardEvent) => void) | undefined,
  onClick: (() => void) | undefined,
  isPendingRemoval?: boolean,
): void {
  if (e.key !== "Enter" && e.key !== " ") return;
  if (e.target instanceof Element) {
    const button = e.target.closest("button");
    if (button && e.currentTarget.contains(button)) return;
  }
  e.preventDefault();
  if (isPendingRemoval) return;
  // Keyboard activation mirrors mouse: when a selection-aware handler is wired,
  // Enter/Space toggles/extends the selection just like a click would.
  if (onSelect) onSelect(e);
  else onClick?.();
}

/** State attributes for the row: active-task (`aria-current`) + multi-selected. */
function taskItemStateAttrs(isSelected: boolean, isMultiSelected: boolean) {
  return {
    "data-active": isSelected ? "true" : "false",
    "data-multiselected": isMultiSelected ? "true" : undefined,
    "aria-current": isSelected ? ("true" as const) : undefined,
    // Surface the multi-selected state to assistive tech.
    "aria-selected": isMultiSelected ? true : undefined,
  };
}

function taskItemRowClassName(
  isSelected: boolean,
  isMultiSelected: boolean,
  isRoot: boolean,
  hasDetails: boolean,
  isMobile: boolean,
): string {
  const rowSurfaceClass = isSelected
    ? "bg-primary/15 hover:bg-primary/20"
    : "bg-transparent hover:bg-foreground/[0.05]";

  return cn(
    isMobile
      ? "group relative my-0 flex w-full gap-2 rounded-none px-3 py-3 text-left text-sm outline-none cursor-pointer focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      : "group relative mx-2 my-0.5 flex w-[calc(100%-1rem)] gap-2 rounded-md py-2 pr-2 text-left text-sm outline-none cursor-pointer focus-visible:ring-2 focus-visible:ring-ring",
    hasDetails ? "items-start" : "items-center",
    "transition-colors duration-75",
    rowSurfaceClass,
    // When a row is multi-selected, keep the active background when applicable
    // and add only the existing selection ring for the multi-selection state.
    isMultiSelected && !isSelected && "bg-primary/5",
    isMultiSelected && "ring-1 ring-inset ring-primary/40",
    !isMobile && isRoot && "pl-2",
  );
}

/** Mouse uses the modifier-aware `onSelect`; falls back to the plain `onClick`. */
function taskItemRowClick(
  onSelect: ((e: React.MouseEvent | React.KeyboardEvent) => void) | undefined,
  onClick: (() => void) | undefined,
  isPendingRemoval?: boolean,
): (e: React.MouseEvent) => void {
  return (e) => {
    if (isPendingRemoval) return;
    if (onSelect) onSelect(e);
    else onClick?.();
  };
}

function pendingRemovalRowProps(isPendingRemoval?: boolean) {
  if (!isPendingRemoval) return {};
  return {
    "aria-busy": true as const,
    "aria-disabled": true as const,
    className: "cursor-wait opacity-60",
  };
}

function TaskItemActions({
  archiveConfirmation,
  resolvedTaskRow,
  diffStats,
  menuOpen,
  effectiveMenuOpen,
  relativeTime,
  taskId,
  prInfo,
}: {
  archiveConfirmation?: ReactNode;
  resolvedTaskRow: ResolvedTaskRowPresentation;
  diffStats?: DiffStats;
  menuOpen: boolean;
  effectiveMenuOpen: boolean;
  relativeTime?: string;
  taskId?: string;
  prInfo?: { number: number; state: string; aggregateState?: string };
}) {
  if (archiveConfirmation) {
    return (
      <div className="min-w-0 basis-full flex items-center justify-end">{archiveConfirmation}</div>
    );
  }
  return (
    <TaskItemTrailing
      trailing={resolvedTaskRow.trailing}
      diffStats={diffStats}
      menuOpen={menuOpen}
      effectiveMenuOpen={effectiveMenuOpen}
      relativeTime={relativeTime}
      taskId={taskId}
      prInfo={prInfo}
    />
  );
}

type TaskItemStatusIconProps = Pick<
  TaskItemProps,
  | "sessionState"
  | "state"
  | "foregroundActivity"
  | "parkedOnBackgroundWork"
  | "waitReason"
  | "launchQueue"
  | "quotaWait"
  | "hasPendingClarification"
  | "hasPendingPermission"
  | "isPendingRemoval"
  | "interrupted"
  | "isOnLastWorkflowStep"
  | "runningSubtaskCount"
> & { isMobile: boolean };

function TaskItemStatusIcon({ isMobile, ...props }: TaskItemStatusIconProps) {
  const { t } = useTranslation();
  const accessibleLabel = isMobile
    ? t(
        getTaskStateIconLabelKey({
          sessionState: props.sessionState,
          state: props.state,
          foregroundActivity: props.foregroundActivity,
          parkedOnBackgroundWork: props.parkedOnBackgroundWork,
          waitReason: props.waitReason,
          hasPendingClarification: false,
          hasPendingPermission: false,
          suppressGenericPendingInput: true,
          isOnLastWorkflowStep: props.isOnLastWorkflowStep,
          interrupted: props.interrupted,
          launchQueue: props.launchQueue,
          quotaWait: props.quotaWait,
        }),
      )
    : undefined;
  return (
    <TaskStateIcon
      sessionState={props.sessionState}
      state={props.state}
      foregroundActivity={props.foregroundActivity}
      parkedOnBackgroundWork={props.parkedOnBackgroundWork}
      waitReason={props.waitReason}
      launchQueue={props.launchQueue}
      quotaWait={props.quotaWait}
      hasPendingClarification={isMobile ? false : props.hasPendingClarification}
      hasPendingPermission={isMobile ? false : props.hasPendingPermission}
      suppressGenericPendingInput={isMobile}
      greenRunning={isMobile}
      isPendingRemoval={props.isPendingRemoval}
      interrupted={props.interrupted}
      isOnLastWorkflowStep={props.isOnLastWorkflowStep}
      runningSubtaskCount={props.runningSubtaskCount}
      accessibleLabel={accessibleLabel}
      showBackgroundTooltip
    />
  );
}

function TaskItemSubtaskToggle({
  taskId,
  subtaskCount,
  subtasksCollapsed,
  onToggleSubtasks,
}: Pick<TaskItemProps, "taskId" | "subtaskCount" | "subtasksCollapsed" | "onToggleSubtasks">) {
  if (!subtaskCount || !onToggleSubtasks) return null;
  return (
    <SubtaskToggle
      taskId={taskId}
      count={subtaskCount}
      collapsed={!!subtasksCollapsed}
      onToggle={onToggleSubtasks}
    />
  );
}

function taskItemIndentStyle(depth: number, paddingLeftPx: number, isMobile: boolean) {
  return depth > 0 ? { paddingLeft: paddingLeftPx + (isMobile ? 12 : 0) } : undefined;
}

// eslint-disable-next-line max-lines-per-function
export const TaskItem = memo(function TaskItem({
  title,
  flag,
  autopilot,
  priority,
  state,
  sessionState,
  foregroundActivity,
  parkedOnBackgroundWork,
  isArchived,
  isPendingRemoval,
  isSelected = false,
  isMultiSelected = false,
  onClick,
  onSelect,
  diffStats,
  archiveConfirmation,
  comparisonUnavailable,
  isRemoteExecutor,
  remoteExecutorId,
  remoteExecutorType,
  remoteExecutorName,
  updatedAt,
  lastActivityAt,
  showActivityTime = false,
  menuOpen = false,
  isDeleting,
  taskId,
  workflowStepId,
  workflowStepTitle,
  primarySessionId,
  hasPendingClarification,
  hasPendingPermission,
  interrupted,
  isSubTask,
  depth,
  subtaskCount,
  runningSubtaskCount,
  subtasksCollapsed,
  onToggleSubtasks,
  repositoryPath,
  repositories,
  showRepository = true,
  prInfo,
  queuedCount,
  wipQueue,
  launchQueue,
  issueInfo,
  isPinned,
  agentErrorMessage,
  hasUnreadMessages,
  automaticColor,
  quotaWait,
  waitReason,
  isOnLastWorkflowStep = false,
  taskRowPresentation,
}: TaskItemProps) {
  const { isMobile } = useResponsiveBreakpoint();
  const effectiveMenuOpen = menuOpen || isDeleting === true;
  const pendingProps = pendingRemovalRowProps(isPendingRemoval);
  const resolvedTaskRow = resolveTaskRowPresentation(taskRowPresentation, { showRepository });
  const relativeTime = showActivityTime ? (lastActivityAt ?? updatedAt) : updatedAt;
  const taskColor = useTaskColor(taskId);
  const manualColor = manualTaskColorPresentation(taskColor);
  const indent = computeRowIndent(resolveRowDepth(depth, isSubTask));

  return (
    <div
      role="button"
      tabIndex={0}
      data-testid="sidebar-task-item"
      data-task-row-id={taskId}
      {...pendingProps}
      {...taskItemStateAttrs(isSelected, isMultiSelected)}
      onClick={taskItemRowClick(onSelect, onClick, isPendingRemoval)}
      onKeyDown={(e) => handleTaskItemKeyDown(e, onSelect, onClick, isPendingRemoval)}
      style={taskItemIndentStyle(indent.depth, indent.paddingLeftPx, isMobile)}
      className={cn(
        taskItemRowClassName(
          isSelected,
          isMultiSelected,
          indent.depth === 0,
          resolvedTaskRow.detailsEnabled,
          isMobile,
        ),
        pendingProps.className,
        archiveConfirmation && "flex-wrap",
      )}
    >
      <SelectionBar
        isSelected={isSelected}
        color={resolveTaskItemColor(automaticColor, manualColor)}
      />
      <RowConnector depth={indent.depth} leftPx={indent.connectorLeftPx} />
      <TaskItemStatusIcon
        isMobile={isMobile}
        sessionState={sessionState}
        state={state}
        foregroundActivity={foregroundActivity}
        parkedOnBackgroundWork={parkedOnBackgroundWork}
        waitReason={waitReason}
        launchQueue={launchQueue}
        quotaWait={quotaWait}
        hasPendingClarification={hasPendingClarification}
        hasPendingPermission={hasPendingPermission}
        isPendingRemoval={isPendingRemoval}
        interrupted={interrupted}
        isOnLastWorkflowStep={isOnLastWorkflowStep}
        runningSubtaskCount={runningSubtaskCount}
      />
      <TaskItemContent
        title={title}
        flag={flag}
        autopilot={autopilot}
        priority={priority}
        taskId={taskId}
        workflowStepId={workflowStepId}
        workflowStepTitle={workflowStepTitle}
        isRemoteExecutor={isRemoteExecutor}
        remoteExecutorId={remoteExecutorId}
        remoteExecutorType={remoteExecutorType}
        remoteExecutorName={remoteExecutorName}
        primarySessionId={primarySessionId}
        isArchived={isArchived}
        isPinned={isPinned}
        repositoryPath={repositoryPath}
        repositories={repositories}
        prInfo={prInfo}
        queuedCount={queuedCount}
        wipQueue={wipQueue}
        launchQueue={launchQueue}
        issueInfo={issueInfo}
        agentErrorMessage={agentErrorMessage}
        hasUnreadMessages={hasUnreadMessages}
        comparisonUnavailable={comparisonUnavailable}
        resolvedTaskRow={resolvedTaskRow}
        relativeTime={relativeTime}
        isMobile={isMobile}
        state={state}
        sessionState={sessionState}
        foregroundActivity={foregroundActivity}
        parkedOnBackgroundWork={parkedOnBackgroundWork}
        waitReason={waitReason}
        hasPendingClarification={hasPendingClarification}
        hasPendingPermission={hasPendingPermission}
        isOnLastWorkflowStep={isOnLastWorkflowStep}
      />
      <TaskItemActions
        archiveConfirmation={archiveConfirmation}
        resolvedTaskRow={resolvedTaskRow}
        diffStats={diffStats}
        menuOpen={menuOpen}
        effectiveMenuOpen={effectiveMenuOpen}
        relativeTime={relativeTime}
        taskId={taskId}
        prInfo={prInfo}
      />
      <TaskItemSubtaskToggle
        taskId={taskId}
        subtaskCount={subtaskCount}
        subtasksCollapsed={subtasksCollapsed}
        onToggleSubtasks={onToggleSubtasks}
      />
    </div>
  );
});

// Nested-subtask connector glyph. Renders nothing at the top level (depth 0).
function RowConnector({ depth, leftPx }: { depth: number; leftPx: number }) {
  if (depth === 0) return null;
  return (
    <span
      aria-hidden="true"
      style={{ left: leftPx }}
      className="absolute top-[10px] select-none text-[11px] text-muted-foreground/60"
    >
      ↳
    </span>
  );
}

function SelectionBar({
  isSelected,
  color,
}: {
  isSelected: boolean;
  color: (TaskMarkerPresentation | { token: TaskColor; className: string }) | null;
}) {
  if (!color) return null;

  return (
    <div
      data-testid="task-item-color-marker"
      data-color-token={color.token}
      className={cn(
        "absolute left-0 top-0 bottom-0 w-[3px] transition-opacity",
        color.token === "custom" ? undefined : color.className,
        isSelected ? "opacity-100" : "opacity-60",
      )}
      style={color.token === "custom" ? color.style : undefined}
    />
  );
}

function SubtaskToggle({
  taskId,
  count,
  collapsed,
  onToggle,
}: {
  taskId?: string;
  count: number;
  collapsed: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      data-testid="sidebar-subtask-toggle"
      data-task-id={taskId}
      aria-label={collapsed ? t("task:expandSubtasks") : t("task:collapseSubtasks")}
      aria-expanded={!collapsed}
      onClick={(e) => {
        e.stopPropagation();
        onToggle();
      }}
      onKeyDown={(e) => e.stopPropagation()}
      className="self-center flex items-center gap-0.5 shrink-0 cursor-pointer text-[11px] text-muted-foreground/60 hover:text-foreground"
    >
      <IconChevronDown className={cn("h-3 w-3 transition-transform", collapsed && "-rotate-90")} />
      <span>{count}</span>
    </button>
  );
}
