import { t } from "@/lib/i18n";
import type { RecentTaskEntry } from "@/lib/recent-tasks";
import type { KanbanState, WorkflowSnapshotData } from "@/lib/state/slices/kanban/types";
import type { Repository, TaskSessionState, TaskState } from "@/lib/types/http";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import { resolveTaskRepositorySlugs } from "@/lib/sidebar/sidebar-task-repositories";
import { repositorySlug } from "@/lib/repository-slug";

type KanbanTask = KanbanState["tasks"][number];

export type RecentTaskBuildContext = {
  activeTaskId: string | null;
  activeWorkspaceId?: string | null;
  kanbanWorkflowId: string | null;
  kanbanTasks: KanbanTask[];
  kanbanSteps: KanbanState["steps"];
  taskOverviewById?: Record<string, KanbanTask>;
  snapshots: Record<string, WorkflowSnapshotData>;
  workflows: Array<{ id: string; workspaceId: string; name: string }>;
  repositoriesByWorkspace: Record<string, Repository[]>;
  statusByTaskId?: Record<string, RecentTaskStatusSource | undefined>;
};

export type RecentTaskStatusSource = {
  taskState?: TaskState;
  summary?: TaskStatusSummary | null;
  primarySessionState?: TaskSessionState | null;
};

export type RecentTaskBadge = {
  /**
   * Catalog key, resolved by `TaskBadges` in `recent-task-switcher.tsx`.
   *
   * Held as a key rather than a resolved string because these tables are
   * module-scope: a `t()` here would run once at import and pin the badge copy
   * to the boot locale.
   */
  labelKey: string;
  variant: "default" | "secondary" | "outline" | "destructive";
};

export type RecentTaskDisplayItem = {
  taskId: string;
  title: string;
  visitedAt: string;
  isCurrent: boolean;
  repositoryPath?: string;
  /** Every repository of the task in attachment order, primary first. */
  repositories?: string[];
  workflowId?: string;
  workflowName?: string;
  workflowStepTitle?: string;
  statusBadge?: RecentTaskBadge;
};

type LiveTask = {
  task: KanbanTask;
  workflowId?: string;
  workflowName?: string;
};

type RecentTaskDisplayMaps = {
  repositoryById: Map<string, Repository>;
  stepTitleById: Map<string, string>;
};

type DisplayResolution = {
  live: LiveTask | null;
  task: KanbanTask | undefined;
  workflowId: string | undefined;
};

function getWorkflowName(workflowId: string | undefined, ctx: RecentTaskBuildContext) {
  if (!workflowId) return undefined;
  return ctx.workflows.find((workflow) => workflow.id === workflowId)?.name;
}

function findLiveTask(taskId: string, ctx: RecentTaskBuildContext): LiveTask | null {
  const kanbanTask = ctx.kanbanTasks.find((task) => task.id === taskId);
  if (kanbanTask) {
    return {
      task: kanbanTask,
      workflowId: ctx.kanbanWorkflowId ?? undefined,
      workflowName: getWorkflowName(ctx.kanbanWorkflowId ?? undefined, ctx),
    };
  }

  for (const snapshot of Object.values(ctx.snapshots)) {
    const task = snapshot.tasks.find((item) => item.id === taskId);
    if (task) {
      return { task, workflowId: snapshot.workflowId, workflowName: snapshot.workflowName };
    }
  }
  return null;
}

function buildStepTitleMap(ctx: RecentTaskBuildContext): Map<string, string> {
  const map = new Map<string, string>();
  for (const step of ctx.kanbanSteps) map.set(step.id, step.title);
  for (const snapshot of Object.values(ctx.snapshots)) {
    for (const step of snapshot.steps) map.set(step.id, step.title);
  }
  return map;
}

function buildRepositoryMap(ctx: RecentTaskBuildContext): Map<string, Repository> {
  const map = new Map<string, Repository>();
  for (const repositories of Object.values(ctx.repositoriesByWorkspace)) {
    for (const repository of repositories) map.set(repository.id, repository);
  }
  return map;
}

function getRepositorySlug(repositoryId: string | undefined, maps: RecentTaskDisplayMaps) {
  const repository = repositoryId ? maps.repositoryById.get(repositoryId) : undefined;
  return repository ? repositorySlug(repository) : undefined;
}

function resolveSessionState(source: RecentTaskStatusSource): TaskSessionState | undefined {
  const { summary, primarySessionState } = source;
  if (!summary) return primarySessionState ?? undefined;
  if (summary.has_running_session === true) return "RUNNING";
  const primaryState = summary.primary_session?.state;
  if (summary.has_running_session === false && primaryState === "RUNNING") return undefined;
  return primaryState;
}

function resolveStatusBadge(source?: RecentTaskStatusSource): RecentTaskBadge | undefined {
  if (!source) return undefined;
  const sessionState = resolveSessionState(source);
  if (!source.taskState && !sessionState) return undefined;
  return getTaskStatusBadge(source.taskState, sessionState);
}

const TASK_STATUS_BADGES: Partial<Record<TaskState, RecentTaskBadge>> = {
  REVIEW: { labelKey: "task:review", variant: "secondary" },
  COMPLETED: { labelKey: "task:statusDone", variant: "secondary" },
  IN_PROGRESS: { labelKey: "task:statusInProgress", variant: "default" },
  SCHEDULING: { labelKey: "task:statusInProgress", variant: "default" },
  BLOCKED: { labelKey: "task:statusBlocked", variant: "destructive" },
  TODO: { labelKey: "task:statusTodo", variant: "outline" },
  CREATED: { labelKey: "task:new", variant: "outline" },
};

const SESSION_STATUS_BADGES: Partial<Record<TaskSessionState, RecentTaskBadge>> = {
  RUNNING: { labelKey: "task:sessionStatusRunning", variant: "default" },
  STARTING: { labelKey: "task:sessionStatusStarting", variant: "default" },
  WAITING_FOR_INPUT: { labelKey: "task:sessionStatusTurnFinished", variant: "secondary" },
  COMPLETED: { labelKey: "task:statusDone", variant: "secondary" },
};

export function getTaskStatusBadge(
  taskState?: TaskState | null,
  sessionState?: TaskSessionState | null,
): RecentTaskBadge {
  if (sessionState === "FAILED" || taskState === "FAILED") {
    return { labelKey: "task:sessionStatusFailed", variant: "destructive" };
  }
  if (sessionState === "CANCELLED" || taskState === "CANCELLED") {
    return { labelKey: "task:sessionStatusCancelled", variant: "outline" };
  }
  const sessionBadge = sessionState ? SESSION_STATUS_BADGES[sessionState] : undefined;
  if (sessionBadge) return sessionBadge;
  const taskBadge = taskState ? TASK_STATUS_BADGES[taskState] : undefined;
  if (taskBadge) return taskBadge;
  return { labelKey: "task:statusBacklog", variant: "outline" };
}

function resolveDisplay(entry: RecentTaskEntry, ctx: RecentTaskBuildContext): DisplayResolution {
  const live = findLiveTask(entry.taskId, ctx);
  const task = live?.task;
  return {
    live,
    task,
    workflowId: live?.workflowId ?? entry.workflowId ?? undefined,
  };
}

function resolveRepositoryPath(
  entry: RecentTaskEntry,
  task: KanbanTask | undefined,
  canonicalTask: KanbanTask | undefined,
  maps: RecentTaskDisplayMaps,
): string | undefined {
  return (
    getRepositorySlug(canonicalTask?.repositoryId ?? task?.repositoryId, maps) ??
    entry.repositoryPath ??
    undefined
  );
}

function resolveRepositories(
  entry: RecentTaskEntry,
  task: KanbanTask | undefined,
  canonicalTask: KanbanTask | undefined,
  maps: RecentTaskDisplayMaps,
): string[] | undefined {
  const repositoryTask = canonicalTask?.repositories !== undefined ? canonicalTask : task;
  const names = resolveTaskRepositorySlugs(repositoryTask?.repositories, {
    get: (id) => getRepositorySlug(id, maps),
  });
  const hasNoRepositories = repositoryTask?.repositories?.length === 0;
  return names.length > 0 || hasNoRepositories ? names : entry.repositories;
}

function resolveWorkflowName(
  resolution: DisplayResolution,
  entry: RecentTaskEntry,
  ctx: RecentTaskBuildContext,
): string | undefined {
  return (
    resolution.live?.workflowName ??
    getWorkflowName(resolution.workflowId, ctx) ??
    entry.workflowName ??
    undefined
  );
}

function resolveWorkflowStepTitle(
  entry: RecentTaskEntry,
  task: KanbanTask | undefined,
  maps: RecentTaskDisplayMaps,
): string | undefined {
  return maps.stepTitleById.get(task?.workflowStepId ?? "") ?? entry.workflowStepTitle ?? undefined;
}

function buildDisplayItem(
  entry: RecentTaskEntry,
  ctx: RecentTaskBuildContext,
  maps: RecentTaskDisplayMaps,
): RecentTaskDisplayItem {
  const resolution = resolveDisplay(entry, ctx);
  const canonicalTask = ctx.taskOverviewById?.[entry.taskId];
  const repositories = resolveRepositories(entry, resolution.task, canonicalTask, maps);
  return {
    taskId: entry.taskId,
    title: resolution.task?.title ?? entry.title,
    visitedAt: entry.visitedAt,
    isCurrent: entry.taskId === ctx.activeTaskId,
    repositoryPath:
      repositories?.length === 0
        ? undefined
        : resolveRepositoryPath(entry, resolution.task, canonicalTask, maps),
    repositories,
    workflowId: resolution.workflowId,
    workflowName: resolveWorkflowName(resolution, entry, ctx),
    workflowStepTitle: resolveWorkflowStepTitle(entry, resolution.task, maps),
    statusBadge: resolveStatusBadge(ctx.statusByTaskId?.[entry.taskId]),
  };
}

export function buildRecentTaskDisplayItems(
  entries: RecentTaskEntry[],
  ctx: RecentTaskBuildContext,
): RecentTaskDisplayItem[] {
  const maps = {
    stepTitleById: buildStepTitleMap(ctx),
    repositoryById: buildRepositoryMap(ctx),
  };
  return entries.map((entry) => buildDisplayItem(entry, ctx, maps));
}

function fallbackRecentEntry(
  taskId: string,
  previous: RecentTaskEntry | undefined,
  visitedAt: string | undefined,
): RecentTaskEntry {
  return previous ?? { taskId, title: t("common:untitledTask"), visitedAt: visitedAt ?? nowIso() };
}

function nowIso(): string {
  return new Date().toISOString();
}

function pickNullable<T>(
  displayValue: T | undefined,
  previousValue: T | null | undefined,
): T | null {
  return displayValue ?? previousValue ?? null;
}

function resolveWorkspaceId(
  taskId: string,
  ctx: RecentTaskBuildContext,
  previous: RecentTaskEntry | undefined,
  repositoryById: Map<string, Repository>,
): string | null {
  return (
    previous?.workspaceId ??
    ctx.activeWorkspaceId ??
    findWorkspaceIdForTask(taskId, ctx, repositoryById) ??
    null
  );
}

function getDisplayItemForEntry(
  taskId: string,
  ctx: RecentTaskBuildContext,
  previous: RecentTaskEntry | undefined,
  visitedAt: string | undefined,
  maps?: RecentTaskDisplayMaps,
): RecentTaskDisplayItem | undefined {
  const entry = fallbackRecentEntry(taskId, previous, visitedAt);
  if (maps) return buildDisplayItem(entry, ctx, maps);
  return buildRecentTaskDisplayItems([entry], ctx)[0];
}

function buildEntryCore(
  taskId: string,
  displayItem: RecentTaskDisplayItem | undefined,
  previous: RecentTaskEntry | undefined,
  visitedAt: string | undefined,
) {
  return {
    taskId,
    title: displayItem?.title ?? previous?.title ?? t("common:untitledTask"),
    visitedAt: visitedAt ?? previous?.visitedAt ?? nowIso(),
  };
}

function buildEntryMetadata(
  displayItem: RecentTaskDisplayItem | undefined,
  previous: RecentTaskEntry | undefined,
) {
  return {
    repositoryPath: pickNullable(displayItem?.repositoryPath, previous?.repositoryPath),
    repositories: displayItem?.repositories ?? previous?.repositories,
    workflowId: pickNullable(displayItem?.workflowId, previous?.workflowId),
    workflowName: pickNullable(displayItem?.workflowName, previous?.workflowName),
    workflowStepTitle: pickNullable(displayItem?.workflowStepTitle, previous?.workflowStepTitle),
  };
}

export function buildRecentTaskEntry(
  taskId: string,
  ctx: RecentTaskBuildContext,
  previous?: RecentTaskEntry,
  visitedAt?: string,
): RecentTaskEntry {
  const maps = {
    stepTitleById: buildStepTitleMap(ctx),
    repositoryById: buildRepositoryMap(ctx),
  };
  const displayItem = getDisplayItemForEntry(taskId, ctx, previous, visitedAt, maps);

  return {
    ...buildEntryCore(taskId, displayItem, previous, visitedAt),
    ...buildEntryMetadata(displayItem, previous),
    workspaceId: resolveWorkspaceId(taskId, ctx, previous, maps.repositoryById),
  };
}

function findWorkspaceIdForTask(
  taskId: string,
  ctx: RecentTaskBuildContext,
  repositoryById: Map<string, Repository>,
): string | undefined {
  const live = findLiveTask(taskId, ctx);
  const repositoryId = live?.task.repositoryId;
  if (!repositoryId) return undefined;
  const repository = repositoryById.get(repositoryId);
  return repository?.workspace_id;
}

export function getInitialSelectionIndex(
  items: Array<{ taskId: string }>,
  currentTaskId: string | null,
): number {
  if (items.length === 0) return -1;
  const firstNonCurrent = items.findIndex((item) => item.taskId !== currentTaskId);
  return firstNonCurrent === -1 ? 0 : firstNonCurrent;
}

export function getInitialReverseSelectionIndex(
  items: Array<{ taskId: string }>,
  currentTaskId: string | null,
): number {
  if (items.length === 0) return -1;
  for (let index = items.length - 1; index >= 0; index--) {
    if (items[index].taskId !== currentTaskId) return index;
  }
  return items.length - 1;
}

export function getNextSelectionIndex(currentIndex: number, itemCount: number): number {
  if (itemCount === 0) return -1;
  if (currentIndex < 0) return 0;
  return (currentIndex + 1) % itemCount;
}

export function getPreviousSelectionIndex(currentIndex: number, itemCount: number): number {
  if (itemCount === 0) return -1;
  if (currentIndex <= 0) return itemCount - 1;
  return currentIndex - 1;
}
