import { fetchJson, type ApiRequestOptions } from "../client";
import { normalizeTokenUsageResponse } from "./token-usage-amounts";
import type {
  ModelUsageDTO,
  CompletedTaskActivityDTO,
  DailyActivityDTO,
  GitStatsDTO,
  GlobalStatsDTO,
  RepositoryStatsDTO,
  TaskStatsDTO,
  TokenUsageResponse,
} from "@/lib/types/http";

export type StatsRange = "week" | "month" | "all";
export type TokenUsageGroup = "model" | "agent" | "day" | "month" | "task" | "session";
export type TokenUsageSplit = "model" | "agent" | "none";
export type TokenUsageSortDirection = "asc" | "desc";
export type TokenUsageQuery = {
  start?: string;
  end?: string;
  projectionGeneration?: string;
  provider?: string;
  agent?: string;
  model?: string;
  taskId?: string;
  sessionId?: string;
  split?: TokenUsageSplit;
  timezone?: string;
  sortBy?: string;
  sortDirection?: TokenUsageSortDirection;
  limit?: number;
  offset?: number;
  includeUndated?: boolean;
};

export type TaskStatsResponse = {
  task_stats: TaskStatsDTO[];
  task_stats_has_more: boolean;
};

function statsUrl(
  workspaceId: string,
  section: string,
  range?: StatsRange,
  queryOptions: { days?: number } = {},
): string {
  const query = new URLSearchParams();
  if (range) query.set("range", range);
  if (queryOptions.days !== undefined) query.set("days", String(queryOptions.days));
  const suffix = query.toString();
  return `/api/v1/workspaces/${workspaceId}/stats/${section}${suffix ? `?${suffix}` : ""}`;
}

export function fetchGlobalStats(
  workspaceId: string,
  options?: ApiRequestOptions,
  range?: StatsRange,
) {
  return fetchJson<GlobalStatsDTO>(statsUrl(workspaceId, "global", range), options);
}

export function fetchTaskStats(
  workspaceId: string,
  options?: ApiRequestOptions,
  range?: StatsRange,
) {
  return fetchJson<TaskStatsResponse>(statsUrl(workspaceId, "tasks", range), options);
}

export function fetchDailyActivity(
  workspaceId: string,
  options?: ApiRequestOptions,
  range?: StatsRange,
  days?: number,
) {
  return fetchJson<DailyActivityDTO[]>(
    statsUrl(workspaceId, "daily-activity", range, { days }),
    options,
  );
}

export function fetchCompletedActivity(
  workspaceId: string,
  options?: ApiRequestOptions,
  range?: StatsRange,
) {
  return fetchJson<CompletedTaskActivityDTO[]>(
    statsUrl(workspaceId, "completed-activity", range),
    options,
  );
}

export function fetchModelUsage(
  workspaceId: string,
  options?: ApiRequestOptions,
  range?: StatsRange,
) {
  return fetchJson<ModelUsageDTO[]>(statsUrl(workspaceId, "model-usage", range), options);
}

function tokenUsageQueryString(
  range: StatsRange | undefined,
  group: TokenUsageGroup | undefined,
  queryOptions: TokenUsageQuery = {},
): string {
  const query = new URLSearchParams();
  const entries: Array<[string, string | undefined]> = [
    ["range", range],
    ["start", queryOptions.start],
    ["end", queryOptions.end],
    ["projection_generation", queryOptions.projectionGeneration],
    ["group", group],
    ["include_undated", String(queryOptions.includeUndated ?? range === "all")],
    ["timezone", queryOptions.timezone],
    ["provider", queryOptions.provider],
    ["agent", queryOptions.agent],
    ["model", queryOptions.model],
    ["task_id", queryOptions.taskId],
    ["session_id", queryOptions.sessionId],
    ["split", queryOptions.split],
    ["sort", queryOptions.sortBy],
    ["direction", queryOptions.sortDirection],
    ["limit", queryOptions.limit === undefined ? undefined : String(queryOptions.limit)],
    ["offset", queryOptions.offset === undefined ? undefined : String(queryOptions.offset)],
  ];
  for (const [key, value] of entries) {
    if (value !== undefined && value !== "") query.set(key, value);
  }
  const suffix = query.toString();
  return suffix ? `?${suffix}` : "";
}

export function fetchTokenUsage(
  workspaceId: string,
  options?: ApiRequestOptions,
  range?: StatsRange,
  group?: TokenUsageGroup,
  queryOptions?: TokenUsageQuery,
) {
  return fetchJson<TokenUsageResponse>(
    `/api/v1/workspaces/${workspaceId}/stats/token-usage${tokenUsageQueryString(range, group, queryOptions)}`,
    options,
  ).then(normalizeTokenUsageResponse);
}

export function fetchRepositoryStats(
  workspaceId: string,
  options?: ApiRequestOptions,
  range?: StatsRange,
) {
  return fetchJson<RepositoryStatsDTO[]>(statsUrl(workspaceId, "repositories", range), options);
}

export function fetchGitStats(
  workspaceId: string,
  options?: ApiRequestOptions,
  range?: StatsRange,
) {
  return fetchJson<GitStatsDTO>(statsUrl(workspaceId, "git", range), options);
}
