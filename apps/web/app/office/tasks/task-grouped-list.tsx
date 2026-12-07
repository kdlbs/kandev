"use client";

import { IconChevronDown, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import type { OfficeTask, TaskGroupBy } from "@/lib/state/slices/office/types";
import type { OfficeTaskGroup } from "./task-grouping";
import type { FlatTaskNode } from "./use-tasks-tree";
import { TaskRow } from "./task-row";
import { useTranslation } from "react-i18next";
import { OFFICE_TASK_CREATION_STATUSES } from "../components/new-task-draft";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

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

function TaskGroupHeader({
  group,
  testGroupKey,
  collapsed,
  hasMore,
  canAdd,
  onToggle,
  onAddTask,
}: {
  group: OfficeTaskGroup;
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
      className={cn(
        "flex min-h-9 items-center gap-2 bg-muted/30 px-4",
        touchSized && "min-h-12 px-3",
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
        <span className={cn("inline-flex shrink-0 items-center justify-center", disclosureSlot)}>
          <IconChevronDown
            className={cn("size-4 transition-transform", collapsed && "-rotate-90")}
            aria-hidden="true"
          />
        </span>
        <span className="min-w-0 truncate text-sm font-medium">{group.label}</span>
        <span
          className="shrink-0 text-xs text-muted-foreground"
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
    <div className="divide-y divide-border/70" data-testid={`office-task-grouped-list-${groupBy}`}>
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
                className="divide-y divide-border border-t border-border/70"
              >
                {group.nodes.map((node) => (
                  <TaskRow
                    key={node.task.id}
                    task={node.task}
                    level={node.level}
                    hasChildren={node.hasChildren}
                    expanded={expandedTaskIds.has(node.task.id)}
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
  );
}
