import { fetchJson } from "../client";

export type RepositoryUsage = {
  repository_id: string;
  task_count: number;
  last_used_at: string;
};

export async function getRepositoryUsage(workspaceId: string, signal: AbortSignal) {
  const { usage } = await fetchJson<{ usage: RepositoryUsage[] }>(
    `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/repositories/usage`,
    { init: { signal, cache: "no-store" } },
  );
  return usage;
}
