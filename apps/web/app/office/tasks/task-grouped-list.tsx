"use client";

import {
  IconChevronDown,
  IconFlag3,
  IconFolder,
  IconHierarchy2,
  IconPlus,
  IconUser,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import type { OfficeTask, TaskGroupBy } from "@/lib/state/slices/office/types";
import type { OfficeTaskGroup } from "./task-grouping";
import type { FlatTaskNode } from "./use-tasks-tree";
import { TaskRow } from "./task-row";
import { useTranslation } from "react-i18next";
import { OFFICE_TASK_CREATION_STATUSES } from "../components/new-task-draft";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { PRIORITY_OPTIONS } from "@/components/task/simple/components/priority-picker";
import { StatusIcon } from "./status-icon";
import { TASK_ROW_WIDE_GRID_COLUMNS, TASK_ROW_WIDE_VISIBLE } from "./task-row-layout";

type GroupedTaskListProps = {
  groups: OfficeTaskGroup[];
  groupBy: Exclude<TaskGroupBy, "none">;
  collapsedGroupKeys: Set<string>;
  expandedTaskIds: Set<string>;
  hasMore: boolean;
  agentMap: Map<string, string>;
  selectedTaskId?: string | null;
  onOpenTask?: (taskId: string) => void;
  onToggleGroup: (groupKey: string) => void;
  onToggleTaskExpand: (taskId: string) => void;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
  onAddTask?: (group: OfficeTaskGroup) => void;
};

function nodeAgentName(node: FlatTaskNode, agentMap: Map<string, string>): string | undefined {
  const assigneeId = node.task.assigneeAgentProfileId;
  return assigneeId ? agentMap.get(assigneeId) : undefined;
}

function loadedCountLabel(
  count: number,
  hasMore: boolean,
  t: ReturnType<typeof useTranslation>["t"],
) {
  return hasMore ? t("office:taskGroupCountLoaded", { count }) : String(count);
}

function GroupFieldIcon({
  groupBy,
  value,
}: {
  groupBy: Exclude<TaskGroupBy, "none">;
  value: string;
}) {
  if (groupBy === "status") return <StatusIcon status={value} className="shrink-0" />;
  if (groupBy === "priority") {
    const priority = PRIORITY_OPTIONS.find((option) => option.value === value);
    if (priority) {
      const Icon = priority.icon;
      return (
        <span className="inline-flex shrink-0" aria-hidden="true">
          <Icon className={cn("size-4", priority.iconClass)} />
        </span>
      );
    }
    return <IconFlag3 className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />;
  }

  const className = "size-4 shrink-0 text-muted-foreground";
  switch (groupBy) {
    case "assignee":
      return <IconUser className={className} aria-hidden="true" />;
    case "project":
      return <IconFolder className={className} aria-hidden="true" />;
    case "parent":
      return <IconHierarchy2 className={className} aria-hidden="true" />;
  }
}

function TaskGroupColumnHeaders() {
  const { t } = useTranslation();
  return (
    <div
      className={cn(
        "hidden items-center gap-2 px-4 text-[10px] font-medium uppercase tracking-wide text-muted-foreground",
        TASK_ROW_WIDE_VISIBLE,
      )}
      data-testid="office-task-group-column-headers"
    >
      <span className="size-4 shrink-0" aria-hidden="true" />
      <div className={cn("grid min-w-0 flex-1 gap-2", TASK_ROW_WIDE_GRID_COLUMNS)}>
        <div className="min-w-0 pl-6">
          <span className="block truncate" data-testid="office-task-group-column-title">
            {t("common:title")}
          </span>
        </div>
        <span className="truncate" data-testid="office-task-group-column-priority">
          {t("office:priority")}
        </span>
        <span className="truncate" data-testid="office-task-group-column-project">
          {t("office:project")}
        </span>
        <span className="truncate" data-testid="office-task-group-column-labels">
          {t("task:labels")}
        </span>
        <span aria-hidden="true" />
      </div>
    </div>
  );
}

function TaskGroupHeader({
  group,
  groupBy,
  groupValue,
  testGroupKey,
  collapsed,
  hasMore,
  canAdd,
  onToggle,
  onAddTask,
}: {
  group: OfficeTaskGroup;
  groupBy: Exclude<TaskGroupBy, "none">;
  groupValue: string;
  testGroupKey: string;
  collapsed: boolean;
  hasMore: boolean;
  canAdd: boolean;
  onToggle: () => void;
  onAddTask?: (group: OfficeTaskGroup) => void;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touchSized = isMobile || !isFinePointer;
  const disclosureSlot = touchSized ? "size-11" : "size-4";
  return (
    <div
      data-testid={`office-task-group-header-${testGroupKey}`}
      className={cn(
        "flex min-h-10 items-center gap-2 rounded-sm bg-muted/75 px-2.5",
        touchSized && "min-h-12 px-1",
      )}
    >
      <button
        type="button"
        aria-expanded={!collapsed}
        aria-controls={`office-task-group-content-${testGroupKey}`}
        aria-label={`${t(collapsed ? "office:expandTaskGroup" : "office:collapseTaskGroup")}: ${group.label}`}
        data-testid={`office-task-group-toggle-${testGroupKey}`}
        className={cn(
          "flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left hover:text-foreground",
          touchSized ? "min-h-11" : "min-h-7",
        )}
        onClick={onToggle}
      >
        <span
          className={cn("inline-flex shrink-0 items-center justify-center", disclosureSlot)}
          data-testid={`office-task-group-chevron-hit-area-${testGroupKey}`}
        >
          <IconChevronDown
            className={cn("size-4 transition-transform", collapsed && "-rotate-90")}
            aria-hidden="true"
            data-testid={`office-task-group-chevron-${testGroupKey}`}
          />
        </span>
        <GroupFieldIcon groupBy={groupBy} value={groupValue} />
        <span
          className="min-w-0 truncate text-sm font-medium"
          data-testid={`office-task-group-name-${testGroupKey}`}
        >
          {group.label}
        </span>
        <span
          className="shrink-0 rounded-full bg-background/70 px-1.5 py-0.5 text-[10px] tabular-nums text-muted-foreground"
          data-testid={`office-task-group-count-${testGroupKey}`}
        >
          {loadedCountLabel(group.count, hasMore, t)}
        </span>
      </button>
      {canAdd && onAddTask && (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={cn("shrink-0 cursor-pointer", touchSized ? "size-11" : "size-7 min-h-7")}
          aria-label={`${t("office:newTask")}: ${group.label}`}
          title={`${t("office:newTask")}: ${group.label}`}
          data-testid={`office-task-group-add-${testGroupKey}`}
          onClick={() => onAddTask(group)}
        >
          <IconPlus className="size-4" aria-hidden="true" />
        </Button>
      )}
    </div>
  );
}

export function TaskGroupedList({
  groups,
  groupBy,
  collapsedGroupKeys,
  expandedTaskIds,
  hasMore,
  agentMap,
  selectedTaskId,
  onOpenTask,
  onToggleGroup,
  onToggleTaskExpand,
  onTaskPatch,
  onAddTask,
}: GroupedTaskListProps) {
  return (
    <div className="@container min-w-0 pt-4" data-testid={`office-task-grouped-list-${groupBy}`}>
      <TaskGroupColumnHeaders />
      <div className="space-y-3 @min-[64rem]:mt-3">
        {groups.map((group) => {
          const collapsed = collapsedGroupKeys.has(group.key);
          const testGroupKey = group.key.replace(/[^a-zA-Z0-9_-]/g, "-");
          const validCreationStatus = OFFICE_TASK_CREATION_STATUSES.some(
            (status) => status === group.value,
          );
          const canAdd =
            !group.key.includes("parent:unavailable") &&
            (groupBy !== "status" || validCreationStatus) &&
            (groupBy !== "priority" || group.value !== "none");
          return (
            <section
              key={group.key}
              className="min-w-0"
              data-testid={`office-task-group-${testGroupKey}`}
            >
              <TaskGroupHeader
                group={group}
                groupBy={groupBy}
                groupValue={group.value}
                testGroupKey={testGroupKey}
                collapsed={collapsed}
                hasMore={hasMore}
                canAdd={canAdd}
                onToggle={() => onToggleGroup(group.key)}
                onAddTask={onAddTask}
              />
              {!collapsed && (
                <div
                  id={`office-task-group-content-${testGroupKey}`}
                  className="divide-y divide-border/70"
                >
                  {group.nodes.map((node) => (
                    <TaskRow
                      key={node.task.id}
                      task={node.task}
                      level={node.level}
                      hasChildren={node.hasChildren}
                      expanded={expandedTaskIds.has(node.task.id)}
                      grouped
                      onToggleExpand={onToggleTaskExpand}
                      agentName={nodeAgentName(node, agentMap)}
                      selectedTaskId={selectedTaskId}
                      onOpenTask={onOpenTask}
                      onTaskPatch={onTaskPatch}
                    />
                  ))}
                </div>
              )}
            </section>
          );
        })}
      </div>
    </div>
  );
}
