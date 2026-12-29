import { fetchJson, type ApiRequestOptions } from "../client";
import type { TaskWorkflowUsage } from "@/lib/types/workflow-usage";

export function fetchTaskWorkflowUsage(
  taskId: string,
  before?: string,
  options?: ApiRequestOptions,
): Promise<TaskWorkflowUsage> {
  const query = before ? `?before=${encodeURIComponent(before)}` : "";
  return fetchJson<TaskWorkflowUsage>(
    `/api/v1/tasks/${encodeURIComponent(taskId)}/usage/workflow${query}`,
    options,
  );
}
