"use client";

import type { FlatTaskNode } from "./use-tasks-tree";
import type {
  TaskViewMode,
  OfficeTask,
  OfficeTaskStatus,
  TaskGroupBy,
} from "@/lib/state/slices/office/types";
import { TaskRow } from "./task-row";
import { FALLBACK_COLUMNS, TaskBoard } from "./task-board";
import { MobileTaskBoard } from "./mobile-task-board";
import { TaskGroupedList } from "./task-grouped-list";
import type { OfficeTaskGroup } from "./task-grouping";
import { EmptyState } from "../components/shared/empty-state";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useAppStore } from "@/components/state-provider";

type IssuesContentProps = {
  viewMode: TaskViewMode;
  isLoading: boolean;
  flatNodes: FlatTaskNode[];
  filteredTasks: OfficeTask[];
  expandedIds: Set<string>;
  collapsedGroupKeys: Set<string>;
  groups: OfficeTaskGroup[];
  groupBy: TaskGroupBy;
  hasMore: boolean;
  onToggleExpand: (id: string) => void;
  onToggleGroup: (groupKey: string) => void;
  agentMap: Map<string, string>;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
  selectedTaskId?: string | null;
  onOpenTask?: (taskId: string) => void;
  onAddTask?: (group: OfficeTaskGroup) => void;
  onAddTaskForStatus?: (status: OfficeTaskStatus) => void;
};

function IssueListView({
  flatNodes,
  expandedIds,
  onToggleExpand,
  agentMap,
  selectedTaskId,
  onOpenTask,
  onTaskPatch,
}: {
  flatNodes: FlatTaskNode[];
  expandedIds: Set<string>;
  onToggleExpand: (id: string) => void;
  agentMap: Map<string, string>;
  selectedTaskId?: string | null;
  onOpenTask?: (taskId: string) => void;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
}) {
  const { t } = useTranslation();
  if (flatNodes.length === 0)
    return (
      <EmptyState
        message={t("office:noTasksFound")}
        description={t("office:createATaskOrLetAgents")}
      />
    );

  return (
    <div className="border border-border rounded-lg divide-y divide-border">
      {flatNodes.map((node) => (
        <TaskRow
          key={node.task.id}
          task={node.task}
          level={node.level}
          hasChildren={node.hasChildren}
          expanded={expandedIds.has(node.task.id)}
          onToggleExpand={onToggleExpand}
          agentName={resolveAgent(node.task, agentMap)}
          selectedTaskId={selectedTaskId}
          onOpenTask={onOpenTask}
          onTaskPatch={onTaskPatch}
        />
      ))}
    </div>
  );
}

function resolveAgent(task: OfficeTask, agentMap: Map<string, string>): string | undefined {
  if (!task.assigneeAgentProfileId) return undefined;
  return agentMap.get(task.assigneeAgentProfileId);
}

export function TasksContent({
  viewMode,
  isLoading,
  flatNodes,
  filteredTasks,
  expandedIds,
  collapsedGroupKeys,
  groups,
  groupBy,
  hasMore,
  onToggleExpand,
  onToggleGroup,
  agentMap,
  onTaskPatch,
  selectedTaskId,
  onOpenTask,
  onAddTask,
  onAddTaskForStatus,
}: IssuesContentProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const meta = useAppStore((state) => state.office.meta);
  const statusFilters = useAppStore((state) => state.office.tasks.filters.statuses);
  if (isLoading) return <EmptyState message={t("office:loadingTasks")} />;

  if (viewMode === "board") {
    const allColumns = meta
      ? meta.statuses.map((status) => ({
          status: status.id as OfficeTaskStatus,
          label: status.label,
        }))
      : FALLBACK_COLUMNS.map((column) => ({
          status: column.status,
          label: t(column.labelKey),
        }));
    const columns =
      statusFilters.length > 0
        ? allColumns.filter((column) => statusFilters.includes(column.status))
        : allColumns;

    if (isMobile) {
      return (
        <MobileTaskBoard
          columns={columns}
          tasks={filteredTasks}
          onOpenTask={(taskId) => onOpenTask?.(taskId)}
          onAddTask={onAddTaskForStatus}
          onTaskPatch={onTaskPatch}
        />
      );
    }
    return (
      <TaskBoard
        tasks={filteredTasks}
        onTaskPatch={onTaskPatch}
        selectedTaskId={selectedTaskId}
        onOpenTask={onOpenTask}
        onAddTask={onAddTaskForStatus}
      />
    );
  }

  if (groupBy !== "none") {
    if (flatNodes.length === 0) {
      return (
        <EmptyState
          message={t("office:noTasksFound")}
          description={t("office:createATaskOrLetAgents")}
        />
      );
    }
    return (
      <TaskGroupedList
        groups={groups}
        groupBy={groupBy}
        collapsedGroupKeys={collapsedGroupKeys}
        expandedTaskIds={expandedIds}
        hasMore={hasMore}
        agentMap={agentMap}
        selectedTaskId={selectedTaskId}
        onOpenTask={onOpenTask}
        onToggleGroup={onToggleGroup}
        onToggleTaskExpand={onToggleExpand}
        onTaskPatch={onTaskPatch}
        onAddTask={onAddTask}
      />
    );
  }

  return (
    <IssueListView
      flatNodes={flatNodes}
      expandedIds={expandedIds}
      onToggleExpand={onToggleExpand}
      agentMap={agentMap}
      selectedTaskId={selectedTaskId}
      onOpenTask={onOpenTask}
      onTaskPatch={onTaskPatch}
    />
  );
}
