import { fetchJson, type ApiRequestOptions } from "../client";

export type TaskArchivePreflightResponse = {
  repositories: Array<{
    repository_id: string;
    name: string;
    branch?: string;
    state: "dirty" | "unknown";
    changed_files: number;
  }>;
  blocked_subtasks: number;
};

export async function getTaskArchivePreflight(
  taskId: string,
  options?: ApiRequestOptions,
): Promise<TaskArchivePreflightResponse> {
  return fetchJson<TaskArchivePreflightResponse>(`/api/v1/tasks/${taskId}/archive-preflight`, {
    ...options,
    cache: "no-store",
  });
}
