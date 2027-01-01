import {
  repositoryId as toRepositoryId,
  type Repository,
  type TaskSessionState,
  type TaskState,
} from "@/lib/types/http";
import type { KanbanState } from "@/lib/state/slices";
import { resolveWaitReason } from "@/lib/ui/waiting-reason";
import {
  statusSummaryRowErrorPreview,
  statusSummaryTurnError,
  statusSummaryUnreadSessionIds,
} from "@/lib/task-status-summary";
import type { WipQueueStatus } from "@/lib/kanban/wip-queue";
import { resolveTaskRepositorySlugs } from "@/lib/sidebar/sidebar-task-repositories";
import { effectiveTaskPendingAction } from "../task-select-helpers";
import { taskPRInfoFromSummary } from "../task-pr-info";
import type { SidebarTaskColorAutomation } from "@/lib/task-color-automation-settings";
import { sidebarTaskColorDisplay } from "@/lib/sidebar/task-color-projection";
import type { TaskColor } from "@/lib/task-colors";

export type SheetItemCtx = {
  repositoryPathsById: Map<string, string | undefined>;
  workflowNameById: Map<string, string>;
  stepTitleById: Map<string, string>;
  wipQueueByTaskId?: Map<string, WipQueueStatus>;
  acknowledgedAgentErrors?: Record<string, string>;
  dismissedAgentErrors?: Record<string, string>;
  workspaceId?: string;
  repositoriesById?: ReadonlyMap<string, Repository>;
  stepColorById?: ReadonlyMap<string, string>;
  automaticColorSettings?: SidebarTaskColorAutomation;
  manualColors?: Record<string, TaskColor | null>;
  pendingRemovalTaskIds?: ReadonlySet<string>;
};

const EMPTY_REPOSITORIES_BY_ID = new Map<string, Repository>();
const EMPTY_STEP_COLORS = new Map<string, string>();

function sheetDiffStats(summary: KanbanState["tasks"][number]["statusSummary"]) {
  const git = summary?.git;
  if (!git || ((git.additions ?? 0) <= 0 && (git.deletions ?? 0) <= 0)) return undefined;
  return { additions: git.additions ?? 0, deletions: git.deletions ?? 0 };
}

function sheetRepositoryPath(
  task: KanbanState["tasks"][number],
  ctx: SheetItemCtx,
): string | undefined {
  return task.repositoryId
    ? ctx.repositoryPathsById.get(toRepositoryId(task.repositoryId))
    : undefined;
}

function sheetPendingFlags(task: KanbanState["tasks"][number]) {
  const action = effectiveTaskPendingAction(task);
  return {
    clarification: action === "clarification",
    permission: action === "permission",
  };
}

function sheetLaunchQueue(task: KanbanState["tasks"][number]) {
  return task.statusSummary?.launch_queue;
}

function sheetLastActivity(task: KanbanState["tasks"][number]) {
  return task.statusSummary?.last_activity_at ?? task.updatedAt ?? task.createdAt;
}

function sheetHasRunningSession(task: KanbanState["tasks"][number]) {
  return task.statusSummary?.has_running_session;
}

function sheetWaitStatus(task: KanbanState["tasks"][number]) {
  return {
    quotaWait: task.statusSummary?.quota_wait,
    waitReason: resolveWaitReason({
      wipAdmitted: task.wipAdmitted,
      queuedForStepId: task.queuedForStepId,
      launchQueue: sheetLaunchQueue(task),
      quotaWait: task.statusSummary?.quota_wait,
    }),
  };
}

function sheetStatus(task: KanbanState["tasks"][number], ctx: SheetItemCtx) {
  const summary = task.statusSummary;
  const hasSummary = summary != null;
  const pending = sheetPendingFlags(task);
  return {
    sessionState: hasSummary
      ? summary?.primary_session?.state
      : (task.primarySessionState as TaskSessionState | undefined),
    hasRunningSession: sheetHasRunningSession(task),
    foregroundActivity: hasSummary ? summary?.foreground_activity : task.foregroundActivity,
    parkedOnBackgroundWork: task.parkedOnBackgroundWork,
    repositoryPath: sheetRepositoryPath(task, ctx),
    repositories: resolveTaskRepositorySlugs(task.repositories, ctx.repositoryPathsById),
    diffStats: sheetDiffStats(summary),
    comparisonUnavailable: summary?.git?.comparison_unavailable === true,
    updatedAt: hasSummary ? summary?.updated_at : task.updatedAt,
    primarySessionId: hasSummary
      ? (summary?.primary_session?.id ?? null)
      : (task.primarySessionId ?? null),
    hasPendingClarification: pending.clarification,
    hasPendingPermission: pending.permission,
    prInfo: taskPRInfoFromSummary(summary),
    agentErrorMessage: statusSummaryRowErrorPreview(
      summary,
      ctx.acknowledgedAgentErrors,
      ctx.dismissedAgentErrors,
    ),
    turnError: sheetTurnError(summary),
    unreadSessionIds: statusSummaryUnreadSessionIds(summary),
  };
}

function sheetTurnError(summary: Parameters<typeof statusSummaryTurnError>[0]) {
  const value = statusSummaryTurnError(summary);
  if (!value) return null;
  return { stamp: value.stamp, preview: value.preview, sessionId: value.session_id };
}

export function toSheetItem(
  task: KanbanState["tasks"][number] & { _workflowId: string },
  ctx: SheetItemCtx,
) {
  const status = sheetStatus(task, ctx);
  const color = sidebarTaskColorDisplay(task, {
    workspaceId: ctx.workspaceId,
    repositoriesById: ctx.repositoriesById ?? EMPTY_REPOSITORIES_BY_ID,
    stepColorById: ctx.stepColorById ?? EMPTY_STEP_COLORS,
    settings: ctx.automaticColorSettings,
    manualColor: ctx.manualColors?.[task.id],
  });
  return {
    id: task.id,
    title: task.title,
    autopilot: task.autopilot,
    priority: task.priority,
    createdAt: task.createdAt,
    lastActivityAt: sheetLastActivity(task),
    parentTaskId: task.parentTaskId ?? undefined,
    workspaceMode: task.workspaceMode,
    state: task.state as TaskState | undefined,
    ...status,
    interrupted: task.interrupted,
    interruptionStamp: task.interruptionStamp,
    description: task.description,
    flagNote: task.flagNote,
    workflowId: task._workflowId,
    workflowName: ctx.workflowNameById.get(task._workflowId),
    workflowStepId: task.workflowStepId,
    workflowStepTitle: ctx.stepTitleById.get(task.workflowStepId),
    workspaceId: color.facts.workspaceId,
    origin: task.origin,
    primaryExecutorProfileId: task.primaryExecutorProfileId ?? undefined,
    workflowStepColor: color.facts.workflowStepColor,
    isArchived: task.isArchived === true,
    isPendingRemoval: ctx.pendingRemovalTaskIds?.has(task.id) === true,
    isFromOffice: task.isFromOffice,
    isRemoteExecutor: task.isRemoteExecutor,
    remoteExecutorId: task.primaryExecutorId ?? undefined,
    remoteExecutorType: task.primaryExecutorType ?? undefined,
    remoteExecutorName: task.primaryExecutorName ?? undefined,
    repositoryLinks: task.repositories,
    repositoryRuleIdentities: color.facts.repositories,
    automaticColor: color.automaticColor?.color,
    automaticColorSource: color.automaticColor?.source,
    effectiveColorToken: color.effectiveColorToken,
    queuedCount: task.statusSummary?.queued_prompt_count,
    launchQueue: sheetLaunchQueue(task),
    ...sheetWaitStatus(task),
    wipQueue: ctx.wipQueueByTaskId?.get(task.id),
  };
}
