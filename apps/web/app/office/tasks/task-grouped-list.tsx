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
  const { t } = useTranslation();
  return (
    <div className="space-y-3" data-testid={`office-task-grouped-list-${groupBy}`}>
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
            className="overflow-hidden rounded-lg border border-border"
            data-testid={`office-task-group-${testGroupKey}`}
          >
            <button
              type="button"
              aria-expanded={!collapsed}
              aria-controls={`office-task-group-content-${testGroupKey}`}
              aria-label={`${t(collapsed ? "office:expandTaskGroup" : "office:collapseTaskGroup")}: ${group.label}`}
              data-testid={`office-task-group-toggle-${testGroupKey}`}
              className="flex min-h-11 w-full cursor-pointer items-center gap-2 bg-muted/40 px-3 text-left hover:bg-muted/70"
              onClick={() => onToggleGroup(group.key)}
            >
              <IconChevronDown
                className={cn("size-4 shrink-0 transition-transform", collapsed && "-rotate-90")}
                aria-hidden="true"
              />
              <span className="min-w-0 flex-1 truncate text-sm font-medium">{group.label}</span>
              <span
                className="shrink-0 text-xs text-muted-foreground"
                data-testid={`office-task-group-count-${testGroupKey}`}
              >
                {loadedCountLabel(group.count, hasMore, t)}
              </span>
            </button>
            {!collapsed && (
              <div id={`office-task-group-content-${testGroupKey}`}>
                <div className="divide-y divide-border">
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
                {canAdd && onAddTask && (
                  <Button
                    type="button"
                    variant="ghost"
                    className="min-h-11 w-full justify-start rounded-none border-t border-border px-4 text-muted-foreground"
                    data-testid={`office-task-group-add-${testGroupKey}`}
                    onClick={() => onAddTask(group)}
                  >
                    <IconPlus className="mr-1 size-4" aria-hidden="true" />
                    {t("office:newTask")}
                  </Button>
                )}
              </div>
            )}
          </section>
        );
      })}
    </div>
  );
}
