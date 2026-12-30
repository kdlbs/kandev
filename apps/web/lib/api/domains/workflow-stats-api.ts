import { fetchJson } from "../client";
import type { WorkflowStats, WorkflowStatsTaskPage } from "@/lib/types/workflow-usage";

export type WorkflowStatsFilters = {
  range: "week" | "month" | "all";
  workflow?: string;
  repository?: string;
  agent?: string;
  model?: string;
};

function query(filters: WorkflowStatsFilters, offset?: number): string {
  const params = new URLSearchParams({ range: filters.range });
  if (filters.workflow) params.set("workflow_id", filters.workflow);
  if (filters.repository) params.set("repository_id", filters.repository);
  if (filters.agent) params.set("agent_profile_id", filters.agent);
  if (filters.model) params.set("model", filters.model);
  if (offset !== undefined) params.set("offset", String(offset));
  return params.toString();
}

function base(workspaceId: string) {
  return `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/stats/workflows`;
}

export function fetchWorkflowStats(workspaceId: string, filters: WorkflowStatsFilters) {
  return fetchJson<WorkflowStats>(`${base(workspaceId)}?${query(filters)}`, { cache: "no-store" });
}

export function fetchWorkflowStatsTasks(
  workspaceId: string,
  stepKey: string,
  filters: WorkflowStatsFilters,
  offset: number,
) {
  return fetchJson<WorkflowStatsTaskPage>(
    `${base(workspaceId)}/steps/${encodeURIComponent(stepKey)}/tasks?${query(filters, offset)}`,
    { cache: "no-store" },
  );
}
