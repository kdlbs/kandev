import { fetchJson, type ApiRequestOptions } from "../client";

export const WAIT_REASONS = [
  "failed",
  "hold",
  "approval",
  "blocked",
  "wip_queue",
  "waiting_input",
  "queued_messages",
] as const;
export type WaitReason = (typeof WAIT_REASONS)[number];

export type OverviewCountRow =
  | {
      workspace_id: string;
      name: string;
      status: "ready";
      waiting_input_tasks: number;
      wip_waiting_tasks: number;
    }
  | { workspace_id: string; name: string; status: "unavailable" };

export type OverviewCounts = { workspaces: OverviewCountRow[]; partial: boolean };

export type OverviewWaitingTask = {
  task_id: string;
  title: string;
  wait_reason: WaitReason;
};

export type OverviewWaitingTasks = {
  tasks: OverviewWaitingTask[];
  total: number;
  truncated: boolean;
};

export type OverviewRunningTask = {
  task_id: string;
  title: string;
};

export type OverviewRunningTasks = {
  tasks: OverviewRunningTask[];
  total: number;
  truncated: boolean;
};

export class WorkspaceOverviewContractError extends Error {}

const record = (value: unknown): value is Record<string, unknown> =>
  value !== null && typeof value === "object" && !Array.isArray(value);
const count = (value: unknown): value is number =>
  typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
const id = (value: unknown): value is string => typeof value === "string" && value.length > 0;

function countRow(value: unknown): OverviewCountRow | null {
  if (!record(value) || !id(value.workspace_id) || typeof value.name !== "string") return null;
  const base = { workspace_id: value.workspace_id, name: value.name };
  if (value.status === "unavailable") return { ...base, status: "unavailable" };
  if (value.status !== "ready" || !count(value.waiting_input_tasks)) return null;
  // Older servers omit the WIP count; treat it as zero rather than failing the row.
  const wip = value.wip_waiting_tasks === undefined ? 0 : value.wip_waiting_tasks;
  if (!count(wip)) return null;
  return {
    ...base,
    status: "ready",
    waiting_input_tasks: value.waiting_input_tasks,
    wip_waiting_tasks: wip,
  };
}

/** Parses `GET /api/v1/workspaces/overview/counts`. */
export function parseOverviewCounts(value: unknown): OverviewCounts {
  if (!record(value) || !Array.isArray(value.workspaces) || typeof value.partial !== "boolean") {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new WorkspaceOverviewContractError("Unsupported workspace overview counts");
  }
  const rows = value.workspaces.map(countRow);
  if (rows.some((row) => row === null)) {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new WorkspaceOverviewContractError("Unsupported workspace overview count row");
  }
  return { workspaces: rows as OverviewCountRow[], partial: value.partial };
}

function waitingTask(value: unknown): value is OverviewWaitingTask {
  return (
    record(value) &&
    id(value.task_id) &&
    typeof value.title === "string" &&
    WAIT_REASONS.some((reason) => reason === value.wait_reason)
  );
}

function taskPage(
  value: unknown,
  filter: "waiting" | "running",
): { tasks: unknown[]; total: number; truncated: boolean } {
  if (
    !record(value) ||
    value.kind !== "tasks" ||
    value.filter !== filter ||
    !Array.isArray(value.tasks) ||
    !count(value.total) ||
    typeof value.truncated !== "boolean"
  ) {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new WorkspaceOverviewContractError("Unsupported workspace overview tasks");
  }
  return { tasks: value.tasks, total: value.total, truncated: value.truncated };
}

function runningTask(value: unknown): value is OverviewRunningTask {
  return record(value) && id(value.task_id) && typeof value.title === "string";
}

/** Parses `GET /api/v1/workspaces/:id/overview/tasks?filter=waiting`. */
export function parseOverviewWaitingTasks(value: unknown): OverviewWaitingTasks {
  const page = taskPage(value, "waiting");
  if (!page.tasks.every(waitingTask)) {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new WorkspaceOverviewContractError("Unsupported workspace overview tasks");
  }
  return {
    tasks: page.tasks as OverviewWaitingTasks["tasks"],
    total: page.total,
    truncated: page.truncated,
  };
}

/** Parses `GET /api/v1/workspaces/:id/overview/tasks?filter=running`. */
export function parseOverviewRunningTasks(value: unknown): OverviewRunningTasks {
  const page = taskPage(value, "running");
  if (!page.tasks.every(runningTask)) {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new WorkspaceOverviewContractError("Unsupported workspace overview tasks");
  }
  return {
    tasks: page.tasks as OverviewRunningTasks["tasks"],
    total: page.total,
    truncated: page.truncated,
  };
}

export async function readOverviewCounts(options?: ApiRequestOptions) {
  return parseOverviewCounts(
    await fetchJson<unknown>("/api/v1/workspaces/overview/counts", options),
  );
}

export const OVERVIEW_TASK_LIMIT = 5;
export const OVERVIEW_RUNNING_TASK_LIMIT = 20;

async function readOverviewTasks(
  workspaceId: string,
  filter: "waiting" | "running",
  limit: number,
  options?: ApiRequestOptions,
) {
  const path = `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/overview/tasks`;
  const query = new URLSearchParams({ filter, limit: String(limit) });
  return fetchJson<unknown>(`${path}?${query}`, options);
}

export async function readOverviewWaitingTasks(workspaceId: string, options?: ApiRequestOptions) {
  return parseOverviewWaitingTasks(
    await readOverviewTasks(workspaceId, "waiting", OVERVIEW_TASK_LIMIT, options),
  );
}

export async function readOverviewRunningTasks(workspaceId: string, options?: ApiRequestOptions) {
  return parseOverviewRunningTasks(
    await readOverviewTasks(workspaceId, "running", OVERVIEW_RUNNING_TASK_LIMIT, options),
  );
}
