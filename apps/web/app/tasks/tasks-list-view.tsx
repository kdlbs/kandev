"use client";

import type { TasksListArchiveMode } from "@/lib/tasks/tasks-list-query";
import type { DeleteTaskParams } from "@/lib/api/domains/kanban-api";

import { useMemo, useRef, useState } from "react";
import type { RefObject } from "react";
import type { PaginationState } from "@tanstack/react-table";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { IconArchive, IconArchiveOff, IconLoader, IconTrash } from "@tabler/icons-react";
import { TaskArchiveConfirmation } from "@/components/task/task-archive-confirmation";
import { cleanupSharesParentWorkspace } from "@/components/task/task-cleanup-summary";
import { TaskDeleteConfirmDialog } from "@/components/task/task-delete-confirm-dialog";
import { type Repository, type Task } from "@/lib/types/http";
import { isTaskInFlight } from "@/lib/ui/state-icons";
import { formatRelativeTime } from "@/lib/utils";
import { TasksPagination } from "./tasks-pagination";
import { TaskListRowPrimaryContent } from "./rich-task-list-row";
import { PullToRefresh } from "@/components/mobile/pull-to-refresh";
import { TasksListControls } from "./tasks-list-controls";
import type { TasksListFilterProps } from "./tasks-list-filters";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { TaskListFacetValue } from "@/lib/plugins/types";
import { workspaceModeFromMetadata } from "@/lib/kanban/map-task";

import {
  buildTaskSections,
  type TaskTreeNode,
  type TaskListSection,
  type TaskListStepPreviews,
  type TaskListWorkflow,
} from "@/lib/tasks/task-list-sections";

import {
  TaskListResultAnnouncement,
  TaskListResultBoundary,
  type TasksListReadFeedbackProps,
} from "./tasks-list-read-feedback";

export type { TasksListReadFeedbackProps } from "./tasks-list-read-feedback";

export type TasksListViewProps = TasksListReadFeedbackProps & {
  filters?: TasksListFilterProps;
  total: number;
  archiveMode: TasksListArchiveMode;
  setArchiveMode: (mode: TasksListArchiveMode) => void;
  tasksListSort: string;
  onTasksListSortChange: (sort: string) => void;
  tasksListGroup: string;
  onTasksListGroupChange: (group: string) => void;
  facetOptions?: ReadonlyArray<{ value: string; label: string }>;
  facetValues?: Record<string, readonly TaskListFacetValue[]>;
  workflowStepPreviews?: TaskListStepPreviews;
  tasks: Task[];
  workflows: TaskListWorkflow[];
  repositories: Repository[];
  showTaskDetails: boolean;
  pageCount: number;
  pagination: PaginationState;
  setPagination: (next: PaginationState | ((prev: PaginationState) => PaginationState)) => void;
  isLoading: boolean;
  handleRowClick: (task: Task) => void;
  deletingTaskId: string | null;
  unarchivingTaskIds?: ReadonlySet<string>;
  handleArchive: (taskId: string, opts?: { cascade?: boolean }) => Promise<void>;
  handleUnarchive: (taskId: string) => Promise<void>;
  handleDelete: (taskId: string, opts?: DeleteTaskParams) => Promise<void>;
  onRefresh?: () => void | Promise<void>;
};

export function TasksListView({
  total,
  filters,
  readError,
  unavailableFilter,
  onRetry,
  archiveMode,
  setArchiveMode,
  tasksListSort,
  onTasksListSortChange,
  tasksListGroup,
  onTasksListGroupChange,
  tasks,
  workflows,
  repositories,
  showTaskDetails,
  pageCount,
  pagination,
  setPagination,
  isLoading,
  handleRowClick,
  deletingTaskId,
  unarchivingTaskIds = new Set(),
  handleArchive,
  handleUnarchive,
  handleDelete,
  onRefresh,
  facetOptions,
  facetValues = {},
  workflowStepPreviews = {},
}: TasksListViewProps) {
  const { t } = useTranslation();
  const hasFilters = hasListFilters(filters);
  const issue = readError || unavailableFilter;
  // Not a <main>: AppShell owns that landmark, one per page.
  const content = (
    <div className="flex-1 overflow-auto px-4 py-4 sm:px-6 sm:py-6" data-testid="tasks-list-view">
      <div className="space-y-4">
        <TaskListResultAnnouncement busy={isLoading} issue={Boolean(issue)} total={total} />
        <TasksListControls
          filters={filters}
          total={total}
          isLoading={isLoading || Boolean(issue)}
          archiveMode={archiveMode}
          onArchiveModeChange={setArchiveMode}
          tasksListSort={tasksListSort}
          onTasksListSortChange={onTasksListSortChange}
          tasksListGroup={tasksListGroup}
          onTasksListGroupChange={onTasksListGroupChange}
          facetOptions={facetOptions}
        />
        <TaskListResultBoundary
          readError={readError}
          unavailableFilter={unavailableFilter}
          onRetry={onRetry}
          onClearFilters={filters?.onClearFilters}
        >
          <TaskRows
            emptyMessage={listEmptyMessage(t, hasFilters, archiveMode)}
            onClearFilters={hasFilters ? filters?.onClearFilters : undefined}
            tasks={tasks}
            workflows={workflows}
            repositories={repositories}
            showTaskDetails={showTaskDetails}
            tasksListGroup={tasksListGroup}
            isLoading={isLoading}
            deletingTaskId={deletingTaskId}
            unarchivingTaskIds={unarchivingTaskIds}
            onArchive={handleArchive}
            onUnarchive={handleUnarchive}
            onDelete={handleDelete}
            onRowClick={handleRowClick}
            facetValues={facetValues}
            workflowStepPreviews={workflowStepPreviews}
          />
        </TaskListResultBoundary>
        {!isLoading && !issue && (
          <TasksPagination
            total={total}
            pageCount={pageCount}
            pagination={pagination}
            onPaginationChange={setPagination}
          />
        )}
      </div>
    </div>
  );
  return onRefresh ? <PullToRefresh onRefresh={onRefresh}>{content}</PullToRefresh> : content;
}

function hasListFilters(filters?: TasksListFilterProps) {
  return Boolean(
    filters &&
    (filters.searchQuery || filters.workflowIds.length > 0 || filters.repositoryIds.length > 0),
  );
}

function listEmptyMessage(t: TFunction, filtered: boolean, mode: TasksListArchiveMode) {
  if (filtered) return t("tasks:noMatchingTasks");
  return t(mode === "archived" ? "tasks:noArchivedTasks" : "tasks:noTasksFound");
}

function TaskRows({
  emptyMessage,
  onClearFilters,
  tasks,
  workflows,
  repositories,
  showTaskDetails,
  tasksListGroup,
  isLoading,
  deletingTaskId,
  unarchivingTaskIds,
  onArchive,
  onUnarchive,
  onDelete,
  onRowClick,
  facetValues = {},
  workflowStepPreviews = {},
}: {
  emptyMessage: string;
  onClearFilters?: () => void;
  tasks: Task[];
  workflows: TaskListWorkflow[];
  repositories: Repository[];
  showTaskDetails: boolean;
  tasksListGroup: string;
  isLoading: boolean;
  deletingTaskId: string | null;
  unarchivingTaskIds: ReadonlySet<string>;
  onArchive: (taskId: string, opts?: { cascade?: boolean }) => Promise<void>;
  onUnarchive: (taskId: string) => Promise<void>;
  onDelete: (taskId: string, opts?: DeleteTaskParams) => Promise<void>;
  onRowClick: (task: Task) => void;
  facetValues?: Record<string, readonly TaskListFacetValue[]>;
  workflowStepPreviews?: TaskListStepPreviews;
}) {
  const { t } = useTranslation();
  const sections = useTaskListSections({
    tasks,
    workflows,
    repositories,
    tasksListGroup,
    facetValues,
    workflowStepPreviews,
  });

  if (isLoading) {
    return (
      <div
        role="status"
        className="rounded-lg border border-border p-8 text-center text-sm text-muted-foreground"
      >
        {t("tasks:loadingTasks")}
      </div>
    );
  }
  if (tasks.length === 0) {
    return (
      <div
        role="status"
        className="rounded-lg border border-border p-8 text-center text-sm text-muted-foreground"
      >
        <p>{emptyMessage}</p>
        {onClearFilters && (
          <Button variant="ghost" className="mt-3 cursor-pointer" onClick={onClearFilters}>
            {t("tasks:clearFilters")}
          </Button>
        )}
      </div>
    );
  }

  return (
    <div className="space-y-5" data-testid="tasks-list">
      {sections.map((section) => (
        <TaskListSectionView
          key={section.key}
          section={section}
          deletingTaskId={deletingTaskId}
          unarchivingTaskIds={unarchivingTaskIds}
          onArchive={onArchive}
          onUnarchive={onUnarchive}
          onDelete={onDelete}
          onRowClick={onRowClick}
          repositories={repositories}
          parentTasks={tasks}
          showTaskDetails={showTaskDetails}
        />
      ))}
    </div>
  );
}

function useTaskListSections({
  tasks,
  workflows,
  repositories,
  tasksListGroup,
  facetValues = {},
  workflowStepPreviews = {},
}: Pick<
  TasksListViewProps,
  "tasks" | "workflows" | "repositories" | "tasksListGroup" | "facetValues" | "workflowStepPreviews"
>) {
  const { i18n } = useTranslation();
  const workflowMap = useMemo(() => new Map(workflows.map((w) => [w.id, w.name])), [workflows]);
  const repoMap = useMemo(() => new Map(repositories.map((r) => [r.id, r.name])), [repositories]);
  // Section headings resolve from the active locale even when the tasks do not change.
  const sections = useMemo(
    () =>
      buildTaskSections(tasks, {
        groupBy: tasksListGroup,
        workflowMap,
        repoMap,
        facetValues,
        workflows,
        workflowStepPreviews,
      }),
    [
      facetValues,
      repoMap,
      tasks,
      tasksListGroup,
      workflowMap,
      workflows,
      workflowStepPreviews,
      i18n.language,
    ],
  );

  return sections;
}

function flattenTaskTree(nodes: TaskTreeNode[]): TaskTreeNode[] {
  return nodes.flatMap((node) => [node, ...flattenTaskTree(node.children)]);
}

function TaskListRow({
  task,
  level,
  repositories,
  parentTasks,
  showTaskDetails,
  deletingTaskId,
  unarchivingTaskIds,
  onArchive,
  onUnarchive,
  onDelete,
  onRowClick,
}: {
  task: Task;
  level: number;
  repositories: Repository[];
  parentTasks: Task[];
  showTaskDetails: boolean;
  deletingTaskId: string | null;
  unarchivingTaskIds: ReadonlySet<string>;
  onArchive: (taskId: string, opts?: { cascade?: boolean }) => Promise<void>;
  onUnarchive: (taskId: string) => Promise<void>;
  onDelete: (taskId: string, opts?: DeleteTaskParams) => Promise<void>;
  onRowClick: (task: Task) => void;
}) {
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  const [showArchiveConfirm, setShowArchiveConfirm] = useState(false);
  const isDeleting = deletingTaskId === task.id;
  const isArchived = !!task.archived_at;

  return (
    <div
      role="button"
      tabIndex={0}
      data-testid="tasks-list-row"
      data-level={level}
      className="grid min-h-12 grid-cols-[minmax(0,1fr)_auto] items-center gap-3 px-4 py-2 text-sm transition-colors hover:bg-muted/60 cursor-pointer"
      onClick={() => onRowClick(task)}
      onKeyDown={(event) => {
        if (event.target !== event.currentTarget) return;
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          onRowClick(task);
        }
      }}
    >
      <TaskListRowPrimaryContent
        task={task}
        level={level}
        repositories={repositories}
        parentTasks={parentTasks}
        showTaskDetails={showTaskDetails}
      />
      <div className="flex items-center justify-between gap-3 md:justify-end">
        <span className="hidden text-xs text-muted-foreground sm:inline">
          {formatRelativeTime(task.updated_at)}
        </span>
        <TaskRowActions
          task={task}
          isArchived={isArchived}
          isDeleting={isDeleting}
          showDeleteConfirm={showDeleteConfirm}
          showArchiveConfirm={showArchiveConfirm}
          onDeleteOpenChange={setShowDeleteConfirm}
          onArchiveOpenChange={setShowArchiveConfirm}
          onArchive={onArchive}
          onUnarchive={onUnarchive}
          unarchivingTaskIds={unarchivingTaskIds}
          onDelete={onDelete}
        />
      </div>
    </div>
  );
}

function TaskListSectionView({
  section,
  repositories,
  parentTasks,
  showTaskDetails,
  deletingTaskId,
  unarchivingTaskIds,
  onArchive,
  onUnarchive,
  onDelete,
  onRowClick,
}: {
  section: TaskListSection;
  repositories: Repository[];
  parentTasks: Task[];
  showTaskDetails: boolean;
  deletingTaskId: string | null;
  unarchivingTaskIds: ReadonlySet<string>;
  onArchive: (taskId: string, opts?: { cascade?: boolean }) => Promise<void>;
  onUnarchive: (taskId: string) => Promise<void>;
  onDelete: (taskId: string, opts?: DeleteTaskParams) => Promise<void>;
  onRowClick: (task: Task) => void;
}) {
  const rows = flattenTaskTree(section.nodes);
  return (
    <section className="space-y-2" data-testid="tasks-list-section">
      {section.title && (
        <div className="flex items-center gap-2 px-1 text-xs font-semibold uppercase tracking-normal text-muted-foreground">
          {section.color && (
            <span
              className="h-2 w-2 shrink-0 rounded-full"
              style={{ backgroundColor: section.color }}
            />
          )}
          <span>{section.title}</span>
          <span className="text-muted-foreground/70">{rows.length}</span>
        </div>
      )}
      <div className="rounded-lg border border-border divide-y divide-border overflow-hidden">
        {rows.map(({ task, level }) => (
          <TaskListRow
            key={task.id}
            task={task}
            level={level}
            repositories={repositories}
            parentTasks={parentTasks}
            showTaskDetails={showTaskDetails}
            deletingTaskId={deletingTaskId}
            unarchivingTaskIds={unarchivingTaskIds}
            onArchive={onArchive}
            onUnarchive={onUnarchive}
            onDelete={onDelete}
            onRowClick={onRowClick}
          />
        ))}
      </div>
    </section>
  );
}

function UnarchiveRowAction({
  taskId,
  onUnarchive,
  pendingTaskIds,
}: {
  taskId: string;
  onUnarchive: (taskId: string) => Promise<void>;
  pendingTaskIds: ReadonlySet<string>;
}) {
  const { t } = useTranslation();
  const isPending = pendingTaskIds.has(taskId);
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span tabIndex={isPending ? 0 : -1} className="inline-flex">
          <Button
            variant="ghost"
            size="icon"
            className="cursor-pointer"
            data-testid="tasks-list-unarchive"
            disabled={isPending}
            onClick={() => void onUnarchive(taskId)}
          >
            {isPending ? (
              <IconLoader className="h-4 w-4 animate-spin" />
            ) : (
              <IconArchiveOff className="h-4 w-4 text-muted-foreground" />
            )}
            <span className="sr-only">{t("tasks:unarchiveTask")}</span>
          </Button>
        </span>
      </TooltipTrigger>
      <TooltipContent>{t("tasks:unarchive")}</TooltipContent>
    </Tooltip>
  );
}

function ArchiveRowAction({
  anchorRef,
  onOpenChange,
}: {
  anchorRef: RefObject<HTMLButtonElement | null>;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          ref={anchorRef}
          variant="ghost"
          size="icon"
          className="cursor-pointer"
          onClick={() => onOpenChange(true)}
        >
          <IconArchive className="h-4 w-4 text-muted-foreground" />
          <span className="sr-only">{t("tasks:archiveTask")}</span>
        </Button>
      </TooltipTrigger>
      <TooltipContent>{t("tasks:archive")}</TooltipContent>
    </Tooltip>
  );
}

function TaskRowActions({
  task,
  isArchived,
  isDeleting,
  showDeleteConfirm,
  showArchiveConfirm,
  onDeleteOpenChange,
  onArchiveOpenChange,
  onArchive,
  onUnarchive,
  unarchivingTaskIds,
  onDelete,
}: {
  task: Task;
  isArchived: boolean;
  isDeleting: boolean;
  showDeleteConfirm: boolean;
  showArchiveConfirm: boolean;
  onDeleteOpenChange: (open: boolean) => void;
  onArchiveOpenChange: (open: boolean) => void;
  onArchive: (taskId: string, opts?: { cascade?: boolean }) => Promise<void>;
  onUnarchive: (taskId: string) => Promise<void>;
  unarchivingTaskIds: ReadonlySet<string>;
  onDelete: (taskId: string, opts?: DeleteTaskParams) => Promise<void>;
}) {
  const { t } = useTranslation();
  const workspaceMode = workspaceModeFromMetadata(task.metadata);
  const archiveAnchorRef = useRef<HTMLButtonElement>(null);
  const { isFinePointer } = useResponsiveBreakpoint();
  return (
    <div
      className={`flex items-center gap-1 ${showArchiveConfirm && !isFinePointer ? "flex-wrap" : ""}`}
      onClick={(event) => event.stopPropagation()}
    >
      {!isArchived && (!showArchiveConfirm || isFinePointer) && (
        <ArchiveRowAction anchorRef={archiveAnchorRef} onOpenChange={onArchiveOpenChange} />
      )}
      {isArchived && (
        <UnarchiveRowAction
          taskId={task.id}
          onUnarchive={onUnarchive}
          pendingTaskIds={unarchivingTaskIds}
        />
      )}
      <Tooltip>
        <TooltipTrigger asChild>
          <span tabIndex={isDeleting ? 0 : -1} className="inline-flex">
            <Button
              variant="ghost"
              size="icon"
              className="cursor-pointer"
              disabled={isDeleting}
              onClick={() => onDeleteOpenChange(true)}
            >
              {isDeleting ? (
                <IconLoader className="h-4 w-4 animate-spin" />
              ) : (
                <IconTrash className="h-4 w-4 text-destructive" />
              )}
              <span className="sr-only">{t("tasks:deleteTask")}</span>
            </Button>
          </span>
        </TooltipTrigger>
        <TooltipContent>{t("tasks:delete")}</TooltipContent>
      </Tooltip>
      <TaskDeleteConfirmDialog
        open={showDeleteConfirm}
        onOpenChange={onDeleteOpenChange}
        taskTitle={task.title}
        taskId={task.id}
        isInFlight={isTaskInFlight(task.foreground_activity)}
        executorType={task.primary_executor_type}
        sharesParentWorkspace={cleanupSharesParentWorkspace(workspaceMode)}
        isDeleting={isDeleting}
        onConfirm={(options) => onDelete(task.id, options)}
      />
      <TaskArchiveConfirmation
        open={showArchiveConfirm}
        anchorRef={archiveAnchorRef}
        onOpenChange={onArchiveOpenChange}
        taskTitle={task.title}
        taskId={task.id}
        isInFlight={isTaskInFlight(task.foreground_activity)}
        executorType={task.primary_executor_type}
        onConfirm={({ cascade }) => onArchive(task.id, { cascade })}
      />
    </div>
  );
}
