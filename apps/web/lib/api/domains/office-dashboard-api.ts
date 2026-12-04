import type { DashboardData } from "@/lib/state/slices/office/types";
import { fetchJson, type ApiRequestOptions } from "../client";
import type { RawActivityEntry } from "./office-activity-normalize";

const BASE = "/api/v1/office/workspaces";

export type WorkspaceAggregateEntry = {
  workspace_id: string;
  name: string;
  task_count: number;
  open_tasks: number;
  in_progress_tasks: number;
  blocked_tasks: number;
  done_tasks: number;
  pending_approvals: number;
  agent_count: number;
  running_agents: number;
};

export type WorkspaceAggregateWire = {
  workspaces: WorkspaceAggregateEntry[];
  recent_activity: RawActivityEntry[];
};

export function getDashboard(workspaceId: string, options?: ApiRequestOptions) {
  return fetchJson<DashboardData>(`${BASE}/${workspaceId}/dashboard`, options);
}

export function getWorkspaceAggregate(options?: ApiRequestOptions) {
  return fetchJson<WorkspaceAggregateWire>(`${BASE}/aggregate`, options);
}
