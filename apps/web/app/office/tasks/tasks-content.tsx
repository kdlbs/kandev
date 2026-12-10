"use client";

import type { FlatTaskNode } from "./use-tasks-tree";
import type { TaskViewMode, TaskGroupBy, OfficeTask } from "@/lib/state/slices/office/types";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeProjects } from "@/lib/state/slices/office/selectors";
import { PRIORITY_LABEL_KEYS, STATUS_LABEL_KEYS } from "../lib/label-keys";
import { TaskRow } from "./task-row";
import { TaskBoard } from "./task-board";
import { EmptyState } from "../components/shared/empty-state";
import { useTranslation } from "react-i18next";

type IssuesContentProps = {
  viewMode: TaskViewMode;
  isLoading: boolean;
  groups: { key: string; nodes: FlatTaskNode[] }[];
  groupBy: TaskGroupBy;
  tasks: OfficeTask[];
  expandedIds: Set<string>;
  onToggleExpand: (id: string) => void;
  agentMap: Map<string, string>;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
};

function IssueListView({
  flatNodes,
  expandedIds,
  onToggleExpand,
  agentMap,
}: {
  flatNodes: FlatTaskNode[];
  expandedIds: Set<string>;
  onToggleExpand: (id: string) => void;
  agentMap: Map<string, string>;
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
  groups,
  groupBy,
  tasks,
  expandedIds,
  onToggleExpand,
  agentMap,
  onTaskPatch,
}: IssuesContentProps) {
  const { t } = useTranslation();
  const flatNodes = groups[0]?.nodes ?? [];
  if (isLoading) return <EmptyState message={t("office:loadingTasks")} />;

  if (viewMode === "board") {
    return <TaskBoard tasks={flatNodes.map((n) => n.task)} onTaskPatch={onTaskPatch} />;
  }

  const renderList = (nodes: FlatTaskNode[]) => (
    <IssueListView
      flatNodes={nodes}
      expandedIds={expandedIds}
      onToggleExpand={onToggleExpand}
      agentMap={agentMap}
    />
  );
  if (groupBy === "none" || groups.length === 0) return renderList(flatNodes);
  return (
    <GroupedLists
      groupBy={groupBy}
      groups={groups}
      tasks={tasks}
      agentMap={agentMap}
      renderList={renderList}
    />
  );
}

function GroupedLists({
  groupBy,
  groups,
  tasks,
  agentMap,
  renderList,
}: Pick<IssuesContentProps, "groupBy" | "groups" | "tasks" | "agentMap"> & {
  renderList: (nodes: FlatTaskNode[]) => React.ReactNode;
}) {
  const { t } = useTranslation();
  const projects = useAppStore(selectOfficeProjects);
  const meta = useAppStore((s) => s.office.meta);
  const lookup = () => {
    switch (groupBy) {
      case "project":
        return new Map(projects.map((p) => [p.id, p.name]));
      case "assignee":
        return agentMap;
      case "parent":
        return new Map(tasks.map((t) => [t.id, t.title]));
      case "priority":
        return metadataLabels(PRIORITY_LABEL_KEYS, meta?.priorities, t);
      case "status":
        return metadataLabels(STATUS_LABEL_KEYS, meta?.statuses, t);
      default:
        return new Map<string, string>();
    }
  };
  const labels = lookup();
  const emptyLabel = t(
    {
      project: "office:noProject",
      assignee: "office:unassigned",
      parent: "task:noParent",
      status: "office:none",
      priority: "office:none",
      none: "office:none",
    }[groupBy],
  );
  const labeled = groups.map((group) => ({
    ...group,
    label: labels.get(group.key) ?? (group.key ? t("common:unknown") : emptyLabel),
  }));
  if (groupBy !== "status" && groupBy !== "priority") {
    labeled.sort((a, b) => a.label.localeCompare(b.label));
  }
  return labeled.map((group) => (
    <section key={group.key}>
      <h2 className="mb-2 text-sm font-medium">{group.label}</h2>
      {renderList(group.nodes)}
    </section>
  ));
}

function metadataLabels(
  keys: Record<string, string>,
  metadata: { id: string; label: string }[] | undefined,
  translate: (key: string) => string,
) {
  const labels = new Map(Object.entries(keys).map(([id, key]) => [id, translate(key)]));
  for (const item of metadata ?? []) labels.set(item.id, item.label);
  return labels;
}
