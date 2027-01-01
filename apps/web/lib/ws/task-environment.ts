import type { WebSocketClient } from "./client";
import {
  type RepositoryBindingDraft,
  type TaskEnvironmentConflict,
  type TaskEnvironmentPending,
  type TaskEnvironmentPreview,
} from "@/lib/types/task-environment";

/** Environment keys the session's next launch or reset would reject. */
export async function requestTaskEnvironmentConflicts(
  client: WebSocketClient,
  sessionId: string,
  draft?: RepositoryBindingDraft,
): Promise<TaskEnvironmentConflict[]> {
  const preview = await requestTaskEnvironmentPreview(client, sessionId, draft);
  return preview.conflicts;
}

/** Reads conflict and source selection metadata for the active session. */
export async function requestTaskEnvironmentPreview(
  client: WebSocketClient,
  sessionId: string,
  draft?: RepositoryBindingDraft,
): Promise<TaskEnvironmentPreview> {
  const response = await client.request<{
    conflicts?: TaskEnvironmentConflict[] | null;
    sources?: TaskEnvironmentPreview["sources"] | null;
  }>("task.environment.conflicts", { session_id: sessionId, ...(draft ? { draft } : {}) });
  return { conflicts: response.conflicts ?? [], sources: response.sources ?? [] };
}

/** Keys whose definition changed since the session launched. */
export async function requestTaskEnvironmentPending(
  client: WebSocketClient,
  sessionId: string,
): Promise<TaskEnvironmentPending> {
  const response = await client.request<Partial<TaskEnvironmentPending> | null>(
    "task.environment.pending",
    { session_id: sessionId },
  );
  return {
    environment: response?.environment !== false,
    recorded: Boolean(response?.recorded),
    untracked: Boolean(response?.untracked),
    keys: response?.keys ?? [],
  };
}
